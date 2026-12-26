// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
)

const (
	apiURLVariable = "EXCUBITOR_API_URL"
	// apiTokenVariable is the only way to pass the token. A flag would leave
	// it in the shell history and in the process list.
	apiTokenVariable = "EXCUBITOR_API_TOKEN" //nolint:gosec // the name of the variable, not a token

	defaultAPIURL = "http://127.0.0.1:8082"
	applyTimeout  = time.Minute
)

// connect returns a client for the server and its address, by the
// environment. Without a client, code is the exit code of the command.
func connect(getenv func(string) string, stderr io.Writer) (client *apiclient.ClientWithResponses, server *url.URL, code int) {
	token := getenv(apiTokenVariable)
	if token == "" {
		fmt.Fprintf(stderr, "excubitor: set the environment variable %s to the API token of an admin\n", apiTokenVariable)
		return nil, nil, exitUsage
	}
	server, ok := address(cmp.Or(getenv(apiURLVariable), defaultAPIURL))
	if !ok {
		// The value is not printed: it could hold a password.
		fmt.Fprintf(stderr, "excubitor: %s must be an address like %s\n", apiURLVariable, defaultAPIURL)
		return nil, nil, exitUsage
	}
	client, err := apiclient.NewClientWithResponses(server.JoinPath("v1").String(),
		apiclient.WithHTTPClient(&http.Client{
			Timeout: applyTimeout,
			// The token is for this server only.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}),
		apiclient.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
			r.Header.Set("Authorization", "Bearer "+token)
			return nil
		}))
	if err != nil {
		fmt.Fprintf(stderr, "excubitor: %v\n", err)
		return nil, nil, exitFailure
	}
	return client, server, exitOK
}

// address reads the address of a server.
func address(text string) (*url.URL, bool) {
	u, err := url.Parse(text)
	return u, err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && u.RawQuery == ""
}
