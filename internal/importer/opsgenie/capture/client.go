// SPDX-License-Identifier: Apache-2.0

package capture

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// The only two hosts the tool talks to.
var regions = map[string]string{
	"us": "https://api.opsgenie.com",
	"eu": "https://api.eu.opsgenie.com",
}

const (
	maxAttempts     = 8
	firstRetryWait  = 200 * time.Millisecond
	maxRetryWait    = 60 * time.Second
	requestTimeout  = 60 * time.Second
	maxResponseSize = 64 << 20
)

// secret is a string that does not print itself.
type secret string

func (secret) String() string   { return "[redacted]" }
func (secret) GoString() string { return "[redacted]" }

// statusError is an answer other than 200. It names no header and no body,
// because either could repeat the API key or personal data.
type statusError struct{ code int }

func (e *statusError) Error() string {
	return fmt.Sprintf("the API answered %d %s", e.code, http.StatusText(e.code))
}

// errForeignHost stops a request that would leave the Opsgenie API.
var errForeignHost = errors.New("refused to send a request to a host other than the Opsgenie API")

// client sends GET requests to one Opsgenie API host and to no other.
type client struct {
	base  *url.URL
	key   secret
	http  *http.Client
	clock clock.Clock
	logf  func(format string, args ...any)
}

func newClient(base *url.URL, key secret, c clock.Clock, logf func(string, ...any)) *client {
	transport := &http.Transport{
		// No Proxy: a proxy taken from the environment would be another
		// destination. Certificates are always verified; there is no option.
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: requestTimeout,
		MaxIdleConnsPerHost:   1,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &client{
		base: base,
		key:  key,
		http: &http.Client{
			Transport: &onlyHost{base: base, next: transport},
			Timeout:   requestTimeout,
			// A redirect is returned as it is and fails as an unexpected
			// status, so the key never follows it.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		clock: c,
		logf:  logf,
	}
}

// onlyHost is the last check before the network: it refuses every request
// that is not a GET to the API host.
type onlyHost struct {
	base *url.URL
	next http.RoundTripper
}

func (t *onlyHost) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != t.base.Scheme || r.URL.Host != t.base.Host {
		return nil, errForeignHost
	}
	if r.Method != http.MethodGet {
		return nil, fmt.Errorf("refused to send a %s request: the tool only reads", r.Method)
	}
	return t.next.RoundTrip(r)
}

// get returns the unmodified body of a successful response. It retries when
// the API throttles, when it fails with 5xx and when the network fails, with
// a limit on the number of attempts.
func (c *client) get(ctx context.Context, path string) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		body, wait, err := c.try(ctx, path)
		if err == nil {
			return body, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if wait < 0 {
			return nil, err
		}
		if attempt == maxAttempts-1 {
			return nil, fmt.Errorf("gave up after %d attempts: %w", maxAttempts, err)
		}
		wait = max(wait, backoff(attempt))
		c.logf("%v; next attempt in %v", err, wait.Round(time.Millisecond))
		if err := c.clock.Sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
}

// try sends one request. When it fails, wait is the shortest time to wait
// before the next attempt, or negative if another attempt cannot help.
func (c *client) try(ctx context.Context, path string) (body []byte, wait time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.String()+path, nil)
	if err != nil {
		return nil, -1, errors.New("cannot build the request")
	}
	req.Header.Set("Authorization", "GenieKey "+string(c.key))
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		var certErr *tls.CertificateVerificationError
		if errors.Is(err, errForeignHost) || errors.As(err, &certErr) {
			return nil, -1, err
		}
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		err := &statusError{code: resp.StatusCode}
		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			return nil, throttleWait(resp.Header), err
		case resp.StatusCode >= 500:
			return nil, 0, err
		}
		return nil, -1, err
	}

	body, err = io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return nil, 0, fmt.Errorf("reading the response: %w", err)
	}
	if len(body) > maxResponseSize {
		return nil, -1, fmt.Errorf("the response is larger than %d bytes", maxResponseSize)
	}
	return body, 0, nil
}

// throttleWait reads how long the exceeded limit lasts: 1 second or 60.
func throttleWait(h http.Header) time.Duration {
	seconds, err := strconv.Atoi(h.Get("X-RateLimit-Period-In-Sec"))
	if err != nil || seconds < 0 {
		return 0
	}
	return min(time.Duration(seconds)*time.Second, maxRetryWait)
}

// backoff doubles the wait with every attempt and adds up to a quarter, so
// that several captures of one account do not retry in step.
func backoff(attempt int) time.Duration {
	wait := min(firstRetryWait<<attempt, maxRetryWait)
	return wait + rand.N(wait/4) //nolint:gosec // spreads retries, protects nothing
}
