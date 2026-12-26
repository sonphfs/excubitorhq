// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptrace"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/importer/grafanaoncall"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/load"
)

const defaultIngestURL = "http://127.0.0.1:8080"

// sources are the systems that a file can come from (docs/specs/import.md).
var sources = map[string]struct {
	file string // what the user has to give
	read func(content []byte) (importer.Model, []importer.Mistake)
}{
	"opsgenie":       {"the neutral JSON that \"excubitor opsgenie convert\" writes", load.Model},
	"grafana-oncall": {"the file that \"excubitor grafana-oncall capture\" writes", grafanaoncall.Model},
}

// importRun is one run of the command.
type importRun struct {
	client         *apiclient.ClientWithResponses
	path, ingest   string
	dry            bool
	stdout, stderr io.Writer
}

func importUsage() string {
	text := "Usage: excubitor import <source> -in <file> [flags]\n\nSources:\n"
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		text += fmt.Sprintf("  %-15s Takes %s\n", name, sources[name].file)
	}
	return text + "\nRun \"excubitor import <source> -h\" for the flags.\n"
}

func runImport(ctx context.Context, args []string, getenv func(string) string, now clock.Clock, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, importUsage())
		return exitUsage
	}
	source, found := sources[args[0]]
	switch {
	case slices.Contains([]string{"help", "--help", "-h"}, args[0]):
		fmt.Fprint(stdout, importUsage())
		return exitOK
	case !found:
		fmt.Fprintf(stderr, "excubitor import: unknown source %q\n\n%s", args[0], importUsage())
		return exitUsage
	}

	r := importRun{stdout: stdout, stderr: stderr}
	flags := flag.NewFlagSet("excubitor import "+args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&r.path, "in", "", "`file` to import (required)")
	flags.BoolVar(&r.dry, "dry-run", false, "do everything, with every check of the server, and change nothing")
	team := flags.String("team", "Imported", "`name` of the team for objects that have no team in the source")
	flags.StringVar(&r.ingest, "ingest-url", cmp.Or(getenv(apiURLVariable), defaultIngestURL), "`address` at which alert sources reach this server, for the new webhook URLs")
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s=<token> excubitor import %s -in <file> [flags]\n\n", apiTokenVariable, args[0])
		fmt.Fprintf(stderr, "Imports all that can be imported in one step, or nothing if there is a mistake, and says what is missing.\n"+
			"Takes %s, and never calls the other system.\n"+
			"The token must belong to an admin and is read from %s only. The server is at %s,\nby default %s. "+
			"The report holds secrets: the new webhook URLs.\n\nFlags:\n", source.file, apiTokenVariable, apiURLVariable, defaultAPIURL)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if flags.NArg() > 0 || r.path == "" || strings.TrimSpace(*team) == "" {
		flags.Usage()
		return exitUsage
	}
	ingest, ok := address(r.ingest)
	if !ok {
		fmt.Fprintf(stderr, "excubitor: -ingest-url must be an address like %s\n", defaultIngestURL)
		return exitUsage
	}
	r.ingest = ingest.JoinPath("v1", "ingest").String()
	client, _, code := connect(getenv, stderr)
	if client == nil {
		return code
	}
	r.client = client

	content, err := os.ReadFile(r.path)
	if err != nil {
		fmt.Fprintf(stderr, "excubitor: %v\n", err)
		return exitFailure
	}
	model, mistakes := source.read(content)
	if len(mistakes) > 0 {
		for _, m := range mistakes {
			fmt.Fprintf(stderr, "%s: error: %s\n", r.path, m)
		}
		fmt.Fprintf(stderr, "Nothing was imported: %s.\n", count(len(mistakes), "error"))
		return exitFailure
	}
	return r.run(ctx, importer.Convert(model, *team, now.Now()))
}

func (r *importRun) run(ctx context.Context, result importer.Result) int {
	known, code := r.leaveOutUsers(ctx, &result.Change.Configuration)
	if code != exitOK {
		return code
	}
	result.Change.Preview = r.dry
	body, err := json.Marshal(result.Change)
	if err != nil {
		return r.fail(false, err.Error())
	}
	sent := false
	traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteHeaders: func() { sent = true }})
	answer, err := r.client.ApplyConfigurationWithBodyWithResponse(traced, "application/json", bytes.NewReader(body))
	switch {
	case err != nil:
		return r.fail(sent, "no answer from the server: "+err.Error())
	case answer.JSON200 != nil:
		prefixes, err := r.prefixes(ctx, result.Report.URLs, answer.JSON200)
		r.report(result, answer.JSON200, known, prefixes)
		if err != nil {
			fmt.Fprintf(r.stderr, "excubitor: the table lacks the tokens of integrations that were there before: %v\n", err)
		}
		return exitOK
	case answer.ApplicationproblemJSON422 != nil && errorsOf(answer.ApplicationproblemJSON422) != nil:
		for _, e := range errorsOf(answer.ApplicationproblemJSON422) {
			fmt.Fprintf(r.stderr, "excubitor: the server refuses %s: %s\n", e.Pointer, e.Detail)
		}
		return r.fail(false, "the configuration does not fit to what the server has")
	case answer.StatusCode() == http.StatusRequestEntityTooLarge:
		return r.fail(false, fmt.Sprintf("the import has %d bytes, which is more than the server takes in one step", len(body)))
	}
	status := answer.StatusCode()
	return r.fail(status < 300 || status >= 500, fmt.Sprintf("the server answered with %d %s%s", status, http.StatusText(status), reason(answer)))
}

// leaveOutUsers takes the users who are on the server out of a configuration
// and returns how many there were. An import never changes their role, name
// or time zone, above all not those of the admin who runs it.
func (r *importRun) leaveOutUsers(ctx context.Context, c *importer.Configuration) (known, code int) {
	present := map[string]bool{}
	params := apiclient.ListUsersParams{}
	for {
		page, err := r.client.ListUsersWithResponse(ctx, &params)
		if err != nil {
			return 0, r.fail(false, "no answer from the server: "+err.Error())
		}
		if page.JSON200 == nil {
			return 0, r.fail(false, fmt.Sprintf("the server answered with %d %s", page.StatusCode(), http.StatusText(page.StatusCode())))
		}
		for _, u := range page.JSON200.Items {
			present[strings.ToLower(u.Email)] = true
		}
		if page.JSON200.NextCursor == nil {
			break
		}
		params.Cursor = page.JSON200.NextCursor
	}
	before := len(c.Users)
	c.Users = slices.DeleteFunc(c.Users, func(u importer.NewUser) bool { return present[u.Email] })
	return before - len(c.Users), exitOK
}

// prefixes returns how the tokens of the integrations begin that were there
// before the import. Nobody can read the rest again.
func (r *importRun) prefixes(ctx context.Context, urls []importer.URL, result *apiclient.ConfigurationResult) (map[string]string, error) {
	wanted, found := map[string]bool{}, map[string]string{}
	for _, o := range result.Objects {
		if o.Type == apiclient.ConfigurationObjectTypeIntegration && o.Action != apiclient.Created {
			wanted[o.Name] = slices.ContainsFunc(urls, func(u importer.URL) bool { return u.Integration == o.Name })
		}
	}
	params := apiclient.ListIntegrationsParams{}
	for {
		page, err := r.client.ListIntegrationsWithResponse(ctx, &params)
		if err != nil {
			return found, err
		}
		if page.JSON200 == nil {
			return found, fmt.Errorf("the server answered with %d", page.StatusCode())
		}
		for _, v := range page.JSON200.Items {
			if !wanted[v.Name] {
				continue
			}
			if found[v.Name], err = r.prefix(ctx, v.Id); err != nil {
				return found, err
			}
		}
		if page.JSON200.NextCursor == nil {
			return found, nil
		}
		params.Cursor = page.JSON200.NextCursor
	}
}

func (r *importRun) prefix(ctx context.Context, integration uuid.UUID) (string, error) {
	tokens, err := r.client.ListIntegrationTokensWithResponse(ctx, integration, nil)
	if err != nil {
		return "", err
	}
	if tokens.JSON200 == nil {
		return "", fmt.Errorf("the server answered with %d", tokens.StatusCode())
	}
	for _, t := range slices.Backward(tokens.JSON200.Items) {
		if t.ExpiresAt == nil {
			return t.Prefix, nil
		}
	}
	return "", nil
}

func (r *importRun) fail(unknown bool, message string) int {
	fmt.Fprintf(r.stderr, "excubitor: %s\n", message)
	if r.dry || !unknown {
		fmt.Fprintln(r.stderr, "Nothing was imported.")
		return exitFailure
	}
	fmt.Fprint(r.stderr, "It is not known whether the import has happened. Either all of it has, or nothing.\n"+
		"Run the command again with -dry-run to see. The tokens of integrations that were created are lost:\n"+
		"create new ones through the API.\n")
	return exitFailure
}

func (r *importRun) report(result importer.Result, answer *apiclient.ConfigurationResult, known int, prefixes map[string]string) {
	out := r.stdout
	dry := ""
	if r.dry {
		dry = " (dry run)"
	}
	fmt.Fprintf(out, "Import from %s, captured %s%s\n\n", result.System, result.CapturedAt.UTC().Format(time.RFC3339), dry)

	counts := map[apiclient.ConfigurationObjectType]map[apiclient.ConfigurationObjectAction]int{}
	for _, o := range answer.Objects {
		if counts[o.Type] == nil {
			counts[o.Type] = map[apiclient.ConfigurationObjectAction]int{}
		}
		counts[o.Type][o.Action]++
	}
	fmt.Fprintf(out, "%-24s%7s%9s%11s\n", "Imported", "new", "changed", "unchanged")
	for _, line := range []struct {
		name string
		kind apiclient.ConfigurationObjectType
		more int
	}{
		{"users", apiclient.ConfigurationObjectTypeUser, known},
		{"teams", apiclient.ConfigurationObjectTypeTeam, 0},
		{"schedules", apiclient.ConfigurationObjectTypeSchedule, 0},
		{"overrides", apiclient.ConfigurationObjectTypeOverride, 0},
		{"escalation policies", apiclient.ConfigurationObjectTypeEscalationPolicy, 0},
		{"services", apiclient.ConfigurationObjectTypeService, 0},
		{"integrations", apiclient.ConfigurationObjectTypeIntegration, 0},
	} {
		n := counts[line.kind]
		fmt.Fprintf(out, "  %-22s%7d%9d%11d\n", line.name, n[apiclient.Created], n[apiclient.Updated], n[apiclient.Unchanged]+line.more)
	}
	r.differences(answer.Objects)

	changed := result.Report.Changed
	if n := counts[apiclient.ConfigurationObjectTypeUser][apiclient.Created]; n > 0 {
		changed = append(slices.Clone(changed), importer.Line{Kind: "user", Text: fmt.Sprintf("new users have the role user, whatever they were in the source: %d", n)})
	}
	r.lines("Changed by the import", "~", changed)
	r.lines("Not imported", "-", result.Report.Skipped)
	r.urls(result.Report.URLs, answer.Tokens, prefixes)

	fmt.Fprintf(out, "\nOn call without a verified paging channel: %d\n", len(answer.Warnings))
	for _, w := range answer.Warnings {
		fmt.Fprintf(out, "! %s\n", w.Detail)
	}
	if r.dry {
		fmt.Fprint(out, "\nDry run. Nothing was written.\n")
	}
}

// differences shows what the import overwrites here.
func (r *importRun) differences(objects []apiclient.ConfigurationObject) {
	first := true
	for _, o := range objects {
		if o.Action != apiclient.Updated {
			continue
		}
		if first {
			fmt.Fprint(r.stdout, "\nChanged on this server\n")
			first = false
		}
		fmt.Fprintf(r.stdout, "~ %s %s\n", strings.ReplaceAll(string(o.Type), "_", " "), o.Name)
		for _, c := range o.Changes {
			fmt.Fprintf(r.stdout, "    %s: %q -> %q\n", c.Field, c.Before, c.After)
		}
	}
}

func (r *importRun) lines(title, mark string, lines []importer.Line) {
	fmt.Fprintf(r.stdout, "\n%s: %d\n", title, len(lines))
	for _, l := range lines {
		fmt.Fprintf(r.stdout, "%s %s\n", mark, l)
	}
}

func (r *importRun) urls(urls []importer.URL, tokens []apiclient.ConfigurationToken, prefixes map[string]string) {
	fmt.Fprintf(r.stdout, "\nWebhook URLs: %d\n", len(urls))
	if len(urls) == 0 {
		return
	}
	table := tabwriter.NewWriter(r.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "  integration\told\tnew")
	for _, u := range urls {
		path := r.ingest + "/" + u.SourceType + "/"
		end := "(the import makes the token)"
		for _, t := range tokens {
			if t.Integration == u.Integration {
				end = t.Token
			}
		}
		if prefix := prefixes[u.Integration]; prefix != "" {
			end = prefix + "... (made before)"
		}
		fmt.Fprintf(table, "  %s\t%s\t%s\n", u.Integration, u.Old, path+end)
	}
	_ = table.Flush()
}
