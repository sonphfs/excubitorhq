// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/config"
)

const healthTimeout = 3 * time.Second

// runHealthcheck asks the server next to it for its state. It is the health
// check of the container image, which has no shell and no curl.
func runHealthcheck(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor healthcheck", flag.ContinueOnError)
	flags.SetOutput(stderr)
	live := flags.Bool("live", false, "ask only whether the process answers (/healthz)")
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: excubitor healthcheck [flags]\n\n"+
			"Asks the server on this machine whether every role does its work (/readyz).\n"+
			"Exits with 0 if so and with 1 if not. It finds the server through\n"+
			"%s, as \"excubitor serve\" does.\n\n"+
			"Use -live where a failed check restarts the server: a restart does not bring\n"+
			"back a database that is away.\n\nFlags:\n", config.InternalAddress)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "excubitor healthcheck: unexpected argument %q\n", flags.Arg(0))
		return exitUsage
	}
	address, err := localAddress(getenv(config.InternalAddress))
	if err != nil {
		fmt.Fprintf(stderr, "excubitor healthcheck: %s: %v\n", config.InternalAddress, err)
		return exitUsage
	}
	path := "/readyz"
	if *live {
		path = "/healthz"
	}

	answer, err := askHealth(ctx, "http://"+address+path)
	if err != nil {
		fmt.Fprintf(stderr, "excubitor healthcheck: %v\n", err)
		return exitFailure
	}
	fmt.Fprintln(stdout, answer)
	return exitOK
}

func askHealth(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	// Not the default client: that one follows the proxy settings.
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<10))
	if err != nil {
		return "", err
	}
	answer := strings.TrimSpace(string(body))
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the server answers %d: %s", response.StatusCode, answer)
	}
	return answer, nil
}

// localAddress turns the address the server listens on into one to connect
// to: a server that listens on every address is reached over loopback.
func localAddress(listen string) (string, error) {
	if listen == "" {
		listen = config.DefaultInternalAddress
	}
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", err
	}
	if host == "" {
		host = "127.0.0.1"
	} else if ip, err := netip.ParseAddr(host); err == nil && ip.IsUnspecified() {
		host = "127.0.0.1"
		if ip.Is6() {
			host = "::1"
		}
	}
	return net.JoinHostPort(host, port), nil
}
