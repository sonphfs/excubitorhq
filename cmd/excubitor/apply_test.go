// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/httpapi"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const teamFile = `version: 1
users:
  - email: ann@example.com
    name: Ann
    role: admin
    time_zone: UTC
  - email: bob@example.com
    name: Bob
    role: user
    time_zone: Europe/Berlin
teams:
  - name: Core
    members:
      - user: ann@example.com
        role: manager
      - user: bob@example.com
        role: member
schedules:
  - name: Primary
    team: Core
    time_zone: Europe/Berlin
    rotation:
      type: weekly
      handover_time: 09:00
      handover_weekday: monday
      start_date: 2027-01-04
      participants:
        - bob@example.com
escalation_policies:
  - name: Default
    team: Core
    steps:
      - wait_minutes: 5
        target:
          schedule: Primary
services:
  - name: Checkout
    team: Core
integrations:
  - name: Prometheus
    service: Checkout
    escalation_policy: Default
    source_type: alertmanager
    mapping_expression: |
      Alert{
        title: payload.receiver
      }
`

const bobIsNotReachable = "Bob (bob@example.com) is on call, but has no verified paging channel. Email does not count.\n"

var noon = time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC) // a Monday

// installation is an API with an admin and no other configuration, behind a
// recorder.
type installation struct {
	*recorder
	store *store.Store
	dump  func() string // every row of every table
	token string
}

// recorder is a proxy that keeps the requests.
type recorder struct {
	url       string
	mu        sync.Mutex
	requests  []recorded
	lose      atomic.Bool // the answers
	losePosts atomic.Bool // the answers to POST requests
}

type recorded struct {
	*http.Request
	body []byte
}

func install(t *testing.T) *installation {
	t.Helper()
	now := clock.NewFake(noon)
	pool := dbtest.Pool(t)
	i := &installation{store: store.New(pool), dump: func() string { return dbtest.Dump(t, pool) }}
	if err := i.store.EnsureDefault(t.Context(), "generic", now.Now()); err != nil {
		t.Fatal(err)
	}
	i.token = i.newToken(t, "ann", auth.Admin)
	api := httptest.NewServer(httpapi.New(httpapi.Config{
		Store: i.store, Clock: now, Logger: slog.New(slog.DiscardHandler), Authenticate: httpapi.Authenticate(i.store, now),
	}))
	t.Cleanup(api.Close)
	i.recorder = record(t, api.URL)
	return i
}

// sent returns the requests so far.
func (r *recorder) sent() []recorded {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.requests)
}

func record(t *testing.T, server string) *recorder {
	t.Helper()
	p := &recorder{}
	target, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	forward := httputil.NewSingleHostReverseProxy(target)
	forward.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	forward.ModifyResponse = func(answer *http.Response) error {
		if p.lose.Load() || p.losePosts.Load() && answer.Request.Method == http.MethodPost {
			panic(http.ErrAbortHandler)
		}
		return nil
	}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		p.mu.Lock()
		p.requests = append(p.requests, recorded{r.Clone(r.Context()), body})
		p.mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(body))
		forward.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)
	p.url = proxy.URL
	return p
}

func (i *installation) newToken(t *testing.T, name, role string) string {
	t.Helper()
	user, err := i.store.CreateUser(t.Context(), store.Default.OrganizationID, store.User{Email: name + "@example.com", Name: name, Role: role, TimeZone: "UTC"}, noon)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := i.store.CreateAPIToken(t.Context(), store.Default.OrganizationID, user.ID, "apply", noon)
	if err != nil {
		t.Fatal(err)
	}
	// The first use is written down. That is no change by the command.
	if _, err := i.store.UserOfAPIToken(t.Context(), token, noon); err != nil {
		t.Fatal(err)
	}
	return token
}

// apply runs the command with a file of this content. Its name in the output
// is replaced by config.yaml.
func (i *installation) apply(t *testing.T, want int, content string, flags ...string) (stdout, stderr string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	getenv := func(name string) string {
		return map[string]string{"EXCUBITOR_API_URL": i.url, "EXCUBITOR_API_TOKEN": i.token}[name]
	}
	var out, problems strings.Builder
	code := run(t.Context(), append([]string{"apply", "-file", path}, flags...), getenv, &out, &problems)
	stdout, stderr = strings.ReplaceAll(out.String(), path, "config.yaml"), strings.ReplaceAll(problems.String(), path, "config.yaml")
	if code != want {
		t.Fatalf("exit code %d, want %d\n%s%s", code, want, stdout, stderr)
	}
	if strings.Contains(stdout+stderr, i.token) {
		t.Error("the API token was printed")
	}
	return stdout, stderr
}

func wantText(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", what, got, want)
	}
}

func replace(t *testing.T, text string, pairs ...string) string {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(text, pairs[i]) {
			t.Fatalf("no %q in the file", pairs[i])
		}
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	return text
}

// AC-N24-01, AC-N24-04 and AC-N9-08.
//
// AC-B1-06.
func TestApplyAFileTwice(t *testing.T) {
	t.Parallel()
	i := install(t)
	const changes = "~ user ann@example.com\n    name: \"ann\" -> \"Ann\"\n" +
		"+ user bob@example.com\n+ team Core\n+ schedule Primary (Core)\n+ escalation policy Default\n+ service Checkout\n+ integration Prometheus\n"
	const warning = "config.yaml:28:11: warning: schedules[0].rotation.participants[0]: " + bobIsNotReachable

	before := i.dump()
	stdout, stderr := i.apply(t, exitOK, teamFile, "-preview")
	wantText(t, "a preview", stdout+stderr, changes+warning+"Preview: 6 to create, 1 to change, 0 unchanged, 0 not in the file, 1 warning. Nothing was applied.\n")
	if i.dump() != before {
		t.Error("the preview has changed the database")
	}

	stdout, stderr = i.apply(t, exitOK, teamFile)
	token := regexp.MustCompile(`(?m)^    (\S{20,})$`).FindStringSubmatch(stdout)
	if token == nil {
		t.Fatalf("no token in the output:\n%s", stdout)
	}
	wantText(t, "the first time", stdout+stderr, changes+warning+
		"Token of the integration Prometheus, for /v1/ingest/alertmanager. It is not shown again:\n    "+token[1]+"\n"+
		"Applied: 6 created, 1 changed, 0 unchanged, 0 not in the file, 1 warning.\n")
	if found, err := i.store.IntegrationOfToken(t.Context(), token[1], noon); err != nil || found.ID == "" {
		t.Errorf("the token does not work: %+v, %v", found, err)
	}

	before = i.dump()
	stdout, stderr = i.apply(t, exitOK, teamFile)
	wantText(t, "the second time", stdout+stderr, warning+"Applied: 0 created, 0 changed, 7 unchanged, 0 not in the file, 1 warning.\n")
	if i.dump() != before {
		t.Error("the second time has changed the database")
	}

	// Somebody with only an email address cannot be paged either, not even with a verified one.
	users, err := i.store.Users(t.Context(), store.Default.OrganizationID, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range users {
		if _, err := i.store.AddEmail(t.Context(), store.Default.OrganizationID, user.ID, user.Email, true, noon); err != nil {
			t.Fatal(err)
		}
	}
	if stdout, _ = i.apply(t, exitOK, teamFile); !strings.Contains(stdout, warning) {
		t.Errorf("only email:\n%s", stdout)
	}
}

// AC-N24-02.
func TestPreviewOfOneChange(t *testing.T) {
	t.Parallel()
	i := install(t)
	i.apply(t, exitOK, teamFile)
	before := i.dump()
	stdout, _ := i.apply(t, exitOK, replace(t, teamFile, "wait_minutes: 5", "wait_minutes: 7"), "-preview")
	wantText(t, "a preview", stdout, "~ escalation policy Default\n    steps: \"schedule Primary (Core), wait 5 min\" -> \"schedule Primary (Core), wait 7 min\"\n"+
		"config.yaml:28:11: warning: schedules[0].rotation.participants[0]: "+bobIsNotReachable+
		"Preview: 0 to create, 1 to change, 6 unchanged, 0 not in the file, 1 warning. Nothing was applied.\n")
	if i.dump() != before {
		t.Error("the preview has changed the database")
	}
	stdout, _ = i.apply(t, exitOK, "version: 1\n")
	if !strings.Contains(stdout, "! integration Prometheus: not in the file, kept\n") || !strings.Contains(stdout, "0 unchanged, 7 not in the file, 0 warnings.") {
		t.Errorf("an empty file:\n%s", stdout)
	}
	if i.dump() != before {
		t.Error("an empty file has changed the database")
	}
}

// AC-N24-03.
func TestAFileWithMistakes(t *testing.T) {
	t.Parallel()
	i := install(t)
	before := i.dump()
	for _, tt := range []struct {
		name string
		file string
		want string
		sent bool
	}{
		{"not YAML", teamFile + "a: b: c\n", "48:1: error: not valid YAML: mapping values are not allowed in this context\nNothing was applied: 1 error.\n", false},
		{
			"an unknown key", replace(t, teamFile, "source_type:", "preset:"),
			"40:5: error: integrations[0].source_type: is missing\nconfig.yaml:43:5: error: integrations[0].preset: unknown key\nNothing was applied: 2 errors.\n", false,
		},
		{
			"one wrong value in the last block", replace(t, teamFile, "source_type: alertmanager", "source_type: nagios"),
			"43:18: error: integrations[0].source_type: must be one of: alertmanager, generic, grafana\nNothing was applied: 1 error.\n", true,
		},
		{
			"a mistake in a mapping", replace(t, teamFile, "payload.receiver", "payload.reciever.size(1, 2)"),
			"46:37: error: integrations[0].mapping_expression: found no matching overload for 'size' applied to 'dyn.(int, int)'\nNothing was applied: 1 error.\n", true,
		},
		{
			"several, in the order of the file", replace(t, teamFile, "handover_time: 09:00", "handover_time: 25:00", "schedule: Primary", "schedule: Secondary", "name: Bob", "name: \"\""),
			"8:11: error: users[1].name: must not be empty\nconfig.yaml:24:22: error: schedules[0].rotation.handover_time: must be a time like 09:30\nconfig.yaml:35:21: error: escalation_policies[0].steps[0].target.schedule: no schedule has the name \"Secondary\"\nNothing was applied: 3 errors.\n", true,
		},
	} {
		sent := len(i.sent())
		stdout, stderr := i.apply(t, exitFailure, tt.file)
		wantText(t, tt.name, stdout+stderr, "config.yaml:"+tt.want)
		if (len(i.sent()) > sent) != tt.sent {
			t.Errorf("%s: sent to the server: %t", tt.name, !tt.sent)
		}
	}
	if i.dump() != before {
		t.Error("a file with mistakes has changed the database")
	}
}

func TestTheServerDoesNotApplyAFile(t *testing.T) {
	t.Parallel()
	i := install(t)
	admin := i.token
	before := i.dump()

	i.token = "made-up"
	_, stderr := i.apply(t, exitFailure, teamFile)
	if !strings.Contains(stderr, "the server answered with 401 Unauthorized: ") || !strings.HasSuffix(stderr, "\nNothing was applied.\n") {
		t.Errorf("a wrong token:\n%s", stderr)
	}
	if i.dump() != before {
		t.Error("a wrong token has changed the database")
	}
	i.token = i.newToken(t, "cid", "user")
	before = i.dump()
	if _, stderr = i.apply(t, exitFailure, teamFile); !strings.Contains(stderr, "the server answered with 403 Forbidden: ") {
		t.Errorf("not an admin:\n%s", stderr)
	}
	if i.dump() != before {
		t.Error("somebody who is not an admin has changed the database")
	}

	i.token = admin
	i.lose.Store(true)
	_, stderr = i.apply(t, exitFailure, teamFile)
	if !strings.Contains(stderr, "It is not known whether the file was applied. Either all of it was, or nothing.\n") {
		t.Errorf("a lost answer:\n%s", stderr)
	}
	if _, stderr = i.apply(t, exitFailure, teamFile, "-preview"); !strings.HasSuffix(stderr, "\nNothing was applied.\n") {
		t.Errorf("a lost answer to a preview:\n%s", stderr)
	}
	i.lose.Store(false)
	if stdout, _ := i.apply(t, exitOK, teamFile, "-preview"); !strings.Contains(stdout, "Preview: 0 to create, 0 to change, 7 unchanged") {
		t.Errorf("the next preview does not show that everything was applied:\n%s", stdout)
	}

	for _, answer := range []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"a broken proxy", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }, "It is not known"},
		{"not our server", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") }, "It is not known"},
		{"a redirect", func(w http.ResponseWriter, r *http.Request) {
			if r.Host != "elsewhere.example.com" {
				http.Redirect(w, r, "http://elsewhere.example.com/", http.StatusTemporaryRedirect)
			}
		}, "307 Temporary Redirect\nNothing was applied.\n"},
	} {
		other := httptest.NewServer(answer.handler)
		i.url = other.URL
		if _, stderr := i.apply(t, exitFailure, teamFile); !strings.Contains(stderr, answer.want) {
			t.Errorf("%s:\n%s", answer.name, stderr)
		}
		other.Close()
	}
	// The last server is gone, so nothing was sent.
	if _, stderr = i.apply(t, exitFailure, teamFile); !strings.HasSuffix(stderr, "\nNothing was applied.\n") {
		t.Errorf("no server:\n%s", stderr)
	}
}

func TestApplyFromTheStandardInput(t *testing.T) {
	t.Parallel()
	i := install(t)
	for _, address := range []string{i.url, i.url + "/"} {
		var out, problems strings.Builder
		getenv := func(name string) string {
			return map[string]string{"EXCUBITOR_API_URL": address, "EXCUBITOR_API_TOKEN": i.token}[name]
		}
		if code := runApply(t.Context(), []string{"-file", "-", "-preview"}, getenv, strings.NewReader(teamFile), &out, &problems); code != exitOK || !strings.Contains(out.String(), "<stdin>:28:11: warning: ") {
			t.Errorf("exit code %d\n%s%s", code, out.String(), problems.String())
		}
	}
	for _, address := range []string{"localhost:8082", "ftp://example.com", "http://ann:secret@example.com", "http://", ":"} {
		var problems strings.Builder
		getenv := func(name string) string {
			return map[string]string{"EXCUBITOR_API_URL": address, "EXCUBITOR_API_TOKEN": "x"}[name]
		}
		code := runApply(t.Context(), []string{"-file", "-"}, getenv, strings.NewReader(teamFile), io.Discard, &problems)
		if code != exitUsage || strings.Contains(problems.String(), "secret") {
			t.Errorf("%s: exit code %d: %s", address, code, problems.String())
		}
	}
}

// AC-F1-09: whatever apply sends is an operation of the spec.
func TestApplySendsWhatTheSpecHas(t *testing.T) {
	t.Parallel()
	i := install(t)
	i.apply(t, exitOK, teamFile)
	i.apply(t, exitOK, teamFile, "-preview")
	matchSpec(t, i.sent(), 2)
}

func matchSpec(t *testing.T, requests []recorded, count int) {
	t.Helper()
	content, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]yaml.Node // the operations, and the parameters of a path
	}
	if err := yaml.Unmarshal(content, &spec); err != nil {
		t.Fatal(err)
	}
	if len(requests) != count {
		t.Errorf("%d requests, want %d", len(requests), count)
	}
	for _, r := range requests {
		path, found := strings.CutPrefix(r.URL.Path, "/v1")
		var operation struct {
			OperationID string                           `yaml:"operationId"`
			RequestBody struct{ Content map[string]any } `yaml:"requestBody"`
		}
		node := spec.Paths[path][strings.ToLower(r.Method)]
		if err := node.Decode(&operation); err != nil {
			t.Fatal(err)
		}
		if !found || operation.OperationID != "applyConfiguration" || r.URL.RawQuery != "" {
			t.Errorf("the spec has no %s %s", r.Method, r.URL)
			continue
		}
		if _, known := operation.RequestBody.Content[r.Header.Get("Content-Type")]; !known {
			t.Errorf("the spec has no body of the type %q", r.Header.Get("Content-Type"))
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Error("a request without an API token")
		}
		body := json.NewDecoder(bytes.NewReader(r.body))
		body.DisallowUnknownFields()
		if err := body.Decode(&apiclient.ConfigurationChange{}); err != nil {
			t.Errorf("the body does not match the spec: %v", err)
		}
		if slices.Contains([]string{"", "{}"}, string(r.body)) {
			t.Error("an empty body")
		}
	}
}
