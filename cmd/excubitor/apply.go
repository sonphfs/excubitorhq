// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/configfile"
)

const (
	apiURLVariable = "EXCUBITOR_API_URL"
	// apiTokenVariable is the only way to pass the token. A flag would leave
	// it in the shell history and in the process list.
	apiTokenVariable = "EXCUBITOR_API_TOKEN" //nolint:gosec // the name of the variable, not a token

	defaultAPIURL = "http://127.0.0.1:8082"
	applyTimeout  = time.Minute
)

// applier runs one apply command.
type applier struct {
	path           string
	preview        bool
	stdout, stderr io.Writer
}

func runApply(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	a := applier{stdout: stdout, stderr: stderr}
	flags := flag.NewFlagSet("excubitor apply", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&a.path, "file", "", "YAML `file` to apply, or - for the standard input (required)")
	flags.BoolVar(&a.preview, "preview", false, "show what would change, and change nothing")
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s=<token> excubitor apply -file <file> [-preview]\n\n", apiTokenVariable)
		fmt.Fprintf(stderr, "Makes the server agree with a configuration file: all of it, or nothing if there is a mistake.\n"+
			"Objects that are not in the file stay as they are. The token must belong to an admin and is read\n"+
			"from %s only. The server is at %s, by default %s.\n\nFlags:\n", apiTokenVariable, apiURLVariable, defaultAPIURL)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if flags.NArg() > 0 || a.path == "" {
		flags.Usage()
		return exitUsage
	}
	token := getenv(apiTokenVariable)
	if token == "" {
		fmt.Fprintf(stderr, "excubitor: set the environment variable %s to the API token of an admin\n", apiTokenVariable)
		return exitUsage
	}
	server, err := url.Parse(cmp.Or(getenv(apiURLVariable), defaultAPIURL))
	if err != nil || server.Scheme != "http" && server.Scheme != "https" || server.Host == "" || server.User != nil || server.RawQuery != "" {
		// The value is not printed: it could hold a password.
		fmt.Fprintf(stderr, "excubitor: %s must be an address like %s\n", apiURLVariable, defaultAPIURL)
		return exitUsage
	}

	content, err := a.read(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "excubitor: %v\n", err)
		return exitFailure
	}
	file, mistakes := configfile.Read(content)
	if len(mistakes) > 0 {
		return a.reject(mistakes)
	}
	return a.send(ctx, server.JoinPath("v1").String(), token, file)
}

// read reads one byte more than a file can have, so that a larger one is
// noticed.
func (a *applier) read(stdin io.Reader) ([]byte, error) {
	from := stdin
	if a.path != "-" {
		f, err := os.Open(a.path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		from = f
	}
	return io.ReadAll(io.LimitReader(from, configfile.MaxSize+1))
}

// send makes the one request. Unless the server says what it did, the user
// has to know whether it can have done anything.
func (a *applier) send(ctx context.Context, server, token string, file *configfile.File) int {
	client, err := apiclient.NewClientWithResponses(server,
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
		fmt.Fprintf(a.stderr, "excubitor: %v\n", err)
		return exitFailure
	}
	sent := false
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteHeaders: func() { sent = true }})
	answer, err := client.ApplyConfigurationWithResponse(ctx, apiclient.ConfigurationChange{Configuration: file.Configuration, Preview: &a.preview})
	switch {
	case err != nil:
		return a.fail(sent, "no answer from the server: "+err.Error())
	case answer.JSON200 != nil:
		a.report(file, answer.JSON200)
		return exitOK
	case answer.ApplicationproblemJSON422 != nil && errorsOf(answer.ApplicationproblemJSON422) != nil:
		var mistakes []configfile.Mistake
		for _, e := range errorsOf(answer.ApplicationproblemJSON422) {
			mistakes = append(mistakes, locate(file, e.Pointer, e.Detail))
		}
		configfile.Sort(mistakes)
		return a.reject(mistakes)
	}
	status := answer.StatusCode()
	refused := status >= 300 && status < 500
	return a.fail(!refused, fmt.Sprintf("the server answered with %d %s%s", status, http.StatusText(status), reason(answer)))
}

func errorsOf(p *apiclient.Problem) []apiclient.FieldError {
	if p.Errors == nil {
		return nil
	}
	return *p.Errors
}

// reason returns what the server says about a refusal, if it does.
func reason(answer *apiclient.ApplyConfigurationResponse) string {
	for _, p := range []*apiclient.Problem{
		answer.ApplicationproblemJSON400, answer.ApplicationproblemJSON401, answer.ApplicationproblemJSON403,
		answer.ApplicationproblemJSON409, answer.ApplicationproblemJSON413, answer.ApplicationproblemJSON422,
		answer.ApplicationproblemJSON429, answer.ApplicationproblemJSON503,
	} {
		if p != nil && p.Detail != nil {
			return ": " + *p.Detail
		}
	}
	return ""
}

func locate(file *configfile.File, pointer, message string) configfile.Mistake {
	return file.Locate(strings.TrimPrefix(pointer, "/configuration"), message)
}

// place writes a message with its place in the file, as compilers do.
func (a *applier) place(to io.Writer, level string, m configfile.Mistake) {
	path := a.path
	if path == "-" {
		path = "<stdin>"
	}
	fmt.Fprintf(to, "%s:%d:%d: %s: %s\n", path, m.Line, m.Column, level, m)
}

func (a *applier) reject(mistakes []configfile.Mistake) int {
	for _, m := range mistakes {
		a.place(a.stderr, "error", m)
	}
	fmt.Fprintf(a.stderr, "Nothing was applied: %s.\n", count(len(mistakes), "error"))
	return exitFailure
}

func (a *applier) fail(unknown bool, message string) int {
	fmt.Fprintf(a.stderr, "excubitor: %s\n", message)
	if a.preview || !unknown {
		fmt.Fprintln(a.stderr, "Nothing was applied.")
		return exitFailure
	}
	fmt.Fprint(a.stderr, "It is not known whether the file was applied. Either all of it was, or nothing.\n"+
		"Run the command again with -preview to see. The tokens of integrations that were created are lost:\n"+
		"create new ones through the API.\n")
	return exitFailure
}

func count(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

// report prints what the server has done, or would do.
func (a *applier) report(file *configfile.File, result *apiclient.ConfigurationResult) {
	counts := map[apiclient.ConfigurationObjectAction]int{}
	for _, o := range result.Objects {
		counts[o.Action]++
		name := strings.ReplaceAll(string(o.Type), "_", " ") + " " + o.Name
		switch o.Action {
		case apiclient.Created:
			fmt.Fprintf(a.stdout, "+ %s\n", name)
		case apiclient.Updated:
			fmt.Fprintf(a.stdout, "~ %s\n", name)
			for _, c := range o.Changes {
				fmt.Fprintf(a.stdout, "    %s: %q -> %q\n", c.Field, c.Before, c.After)
			}
		case apiclient.Kept:
			fmt.Fprintf(a.stdout, "! %s: not in the file, kept\n", name)
		case apiclient.Unchanged:
		}
	}
	for _, w := range result.Warnings {
		a.place(a.stdout, "warning", locate(file, w.Pointer, w.Detail))
	}
	for _, t := range result.Tokens {
		fmt.Fprintf(a.stdout, "Token of the integration %s, for /v1/ingest/%s. It is not shown again:\n    %s\n", t.Integration, t.SourceType, t.Token)
	}
	words, end := "Applied: %d created, %d changed", "\n"
	if a.preview {
		words, end = "Preview: %d to create, %d to change", " Nothing was applied.\n"
	}
	fmt.Fprintf(a.stdout, words+", %d unchanged, %d not in the file, %s."+end,
		counts[apiclient.Created], counts[apiclient.Updated], counts[apiclient.Unchanged], counts[apiclient.Kept], count(len(result.Warnings), "warning"))
}
