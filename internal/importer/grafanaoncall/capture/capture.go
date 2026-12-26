// SPDX-License-Identifier: Apache-2.0

// Package capture writes the configuration of a Grafana OnCall installation
// to a file, by docs/specs/import-grafana-oncall.md. It only sends GET
// requests, and only to the address that it is given.
package capture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/importer/grafanaoncall"
)

const (
	maxPages        = 10_000
	maxResponseSize = 64 << 20
	maxAttempts     = 8
	maxWait         = 5 * time.Minute
	requestTimeout  = time.Minute
	finalDays       = 30
)

// lists are the parts of the API that the file has.
var lists = []string{
	"users", "teams", "schedules", "on_call_shifts", "escalation_chains", "escalation_policies", "integrations",
	"routes", "webhooks", "personal_notification_rules", "shift_swaps", "user_groups",
}

// Options controls one capture.
type Options struct {
	URL   *url.URL // of the installation, without /api/v1
	Token string   // sent to the API and written nowhere
	Clock clock.Clock
	Logf  func(format string, args ...any) // never receives the token
}

// errRejected means that no request can succeed.
var errRejected = errors.New("the API rejects the token")

type statusError int

func (e statusError) Error() string {
	return fmt.Sprintf("the API answered %d %s", int(e), http.StatusText(int(e)))
}

// Run returns the file, and how many of its lists could not be read.
func Run(ctx context.Context, o Options) (file []byte, failed int, err error) {
	token := strings.TrimSpace(o.Token)
	if token == "" || strings.ContainsFunc(token, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return nil, 0, errors.New("the token is empty or has a character that a token cannot have")
	}
	c := &client{base: o.URL.JoinPath("api", "v1"), token: token, clock: o.Clock, logf: o.Logf, http: &http.Client{
		Transport: &http.Transport{Proxy: nil, ResponseHeaderTimeout: requestTimeout, ForceAttemptHTTP2: true},
		Timeout:   requestTimeout,
		// The token does not follow a redirect.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	now := o.Clock.Now().UTC().Truncate(time.Minute)
	document := map[string]any{"format": grafanaoncall.Format, "captured_at": now.Format(time.RFC3339)}
	failures := []grafanaoncall.Failure{}
	fail := func(list string, err error) {
		o.Logf("FAILED %s: %v", list, err)
		failures = append(failures, grafanaoncall.Failure{List: list, Reason: err.Error()})
	}
	for _, list := range lists {
		query := url.Values{}
		if list == "shift_swaps" { // or else the ones that have begun are missing
			query.Set("starting_after", now.AddDate(-1, 0, 0).Format(time.RFC3339))
		}
		objects, err := c.list(ctx, list, query)
		switch {
		case ctx.Err() != nil:
			return nil, 0, ctx.Err()
		case errors.Is(err, errRejected):
			return nil, 0, err
		case err != nil:
			fail(list, err)
			objects = []json.RawMessage{}
		default:
			o.Logf("%s: %d", list, len(objects))
		}
		if list == "webhooks" {
			objects = onlyNames(objects)
		}
		if list == "shift_swaps" {
			if objects, err = c.swaps(ctx, objects, query, now); err != nil {
				if ctx.Err() != nil {
					return nil, 0, ctx.Err()
				}
				fail(list, err)
			}
		}
		document[list] = objects
	}
	schedules, _ := document["schedules"].([]json.RawMessage)
	final := map[string]json.RawMessage{}
	for _, raw := range schedules {
		var schedule struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &schedule); err != nil || schedule.ID == "" {
			continue // the import says what is wrong with it
		}
		answer, err := c.page(ctx, c.base.JoinPath("schedules", url.PathEscape(schedule.ID), "final_shifts"), url.Values{
			"start_date": {now.Format("2006-01-02T15:04")}, "end_date": {now.AddDate(0, 0, finalDays).Format("2006-01-02T15:04")},
		})
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		if err != nil {
			fail("final_shifts of "+schedule.ID, err)
			continue
		}
		final[schedule.ID] = answer.Results
	}
	document["final_shifts"], document["failed"] = final, failures
	var content bytes.Buffer
	encoder := json.NewEncoder(&content)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", " ")
	if err := encoder.Encode(document); err != nil {
		return nil, 0, err
	}
	return content.Bytes(), len(failures), nil
}

// onlyNames drops all but the names of webhooks. They can hold passwords,
// and none of them is imported.
func onlyNames(webhooks []json.RawMessage) []json.RawMessage {
	names := []json.RawMessage{}
	for _, raw := range webhooks {
		var webhook grafanaoncall.Named
		if json.Unmarshal(raw, &webhook) != nil {
			continue
		}
		if one, err := json.Marshal(webhook); err == nil {
			names = append(names, one)
		}
	}
	return names
}

type client struct {
	base  *url.URL
	token string
	http  *http.Client
	clock clock.Clock
	logf  func(string, ...any)

	accepted bool // the token, once. A 403 is then about one list
}

type page struct {
	Next    *string         `json:"next"`
	Results json.RawMessage `json:"results"`
}

// list reads all pages. It counts them itself, because the link to the next
// one is a full address that could name another host.
func (c *client) list(ctx context.Context, name string, query url.Values) ([]json.RawMessage, error) {
	all := []json.RawMessage{}
	for n := 1; n <= maxPages; n++ {
		query.Set("page", strconv.Itoa(n))
		answer, err := c.page(ctx, c.base.JoinPath(url.PathEscape(name), "/"), query)
		if err != nil {
			return nil, err
		}
		var objects []json.RawMessage
		if err := json.Unmarshal(answer.Results, &objects); err != nil {
			return nil, errors.New("the answer is not a list")
		}
		all = append(all, objects...)
		if answer.Next == nil || len(objects) == 0 {
			return all, nil
		}
	}
	return nil, fmt.Errorf("it has more than %d pages", maxPages)
}

// swaps reads the swaps that are taken and not over one by one, because the
// list does not have their shifts.
func (c *client) swaps(ctx context.Context, objects []json.RawMessage, query url.Values, now time.Time) ([]json.RawMessage, error) {
	query.Del("page")
	all := []json.RawMessage{}
	for _, raw := range objects {
		var swap struct {
			ID         string    `json:"id"`
			End        time.Time `json:"swap_end"`
			Benefactor *string   `json:"benefactor"`
		}
		if err := json.Unmarshal(raw, &swap); err != nil {
			return all, errors.New("a swap does not have the documented form")
		}
		if swap.Benefactor != nil && swap.End.After(now) {
			whole, err := c.get(ctx, c.base.JoinPath("shift_swaps", url.PathEscape(swap.ID), "/"), query)
			if err != nil {
				return all, fmt.Errorf("the swap %s: %w", swap.ID, err)
			}
			raw = whole
		}
		all = append(all, raw)
	}
	return all, nil
}

func (c *client) page(ctx context.Context, address *url.URL, query url.Values) (answer page, err error) {
	body, err := c.get(ctx, address, query)
	if err != nil {
		return page{}, err
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Results == nil {
		return page{}, errors.New("the answer does not have the documented form")
	}
	return answer, nil
}

// get tries again when the API is busy or does not answer.
func (c *client) get(ctx context.Context, address *url.URL, query url.Values) ([]byte, error) {
	at := *address
	at.RawQuery = query.Encode()
	for attempt := 0; ; attempt++ {
		answer, wait, err := c.try(ctx, at.String())
		if err == nil || wait < 0 || ctx.Err() != nil {
			return answer, err
		}
		if attempt == maxAttempts-1 {
			return nil, fmt.Errorf("gave up after %d attempts: %w", maxAttempts, err)
		}
		wait = min(max(wait, time.Second<<attempt), maxWait)
		c.logf("%v; next attempt in %v", err, wait)
		if err := c.clock.Sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
}

// try sends one request. Wait is negative if another attempt cannot help.
func (c *client) try(ctx context.Context, address string) (body []byte, wait time.Duration, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, -1, errors.New("cannot build the request")
	}
	request.Header.Set("Authorization", c.token)
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	switch status := response.StatusCode; {
	case status == http.StatusUnauthorized || status == http.StatusForbidden && !c.accepted:
		return nil, -1, fmt.Errorf("%w: %w", errRejected, statusError(status))
	case status == http.StatusTooManyRequests:
		seconds, _ := strconv.Atoi(response.Header.Get("RateLimit-Reset"))
		return nil, time.Duration(max(seconds, 0)) * time.Second, statusError(status)
	case status >= 500:
		return nil, 0, statusError(status)
	case status != http.StatusOK:
		return nil, -1, statusError(status)
	}
	body, err = io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return nil, 0, fmt.Errorf("reading the answer: %w", err)
	}
	if len(body) > maxResponseSize {
		return nil, -1, fmt.Errorf("the answer is larger than %d bytes", maxResponseSize)
	}
	if !json.Valid(body) {
		return nil, -1, errors.New("the answer is not a JSON document")
	}
	c.accepted = true
	return body, 0, nil
}
