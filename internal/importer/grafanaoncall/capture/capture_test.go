// SPDX-License-Identifier: Apache-2.0

package capture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/importer/grafanaoncall"
)

const testToken = "key-that-must-never-appear-0123456789" //nolint:gosec // made up

// jumpClock is a fake clock whose Sleep moves time forward at once.
type jumpClock struct {
	*clock.Fake
	slept []time.Duration
}

func (c *jumpClock) Sleep(ctx context.Context, d time.Duration) error {
	c.slept = append(c.slept, d)
	c.Advance(d)
	return ctx.Err()
}

// installation is a Grafana OnCall with one object of most kinds. A test can
// replace the answer to a path.
type installation struct {
	*httptest.Server
	mu       sync.Mutex
	requests []string
	handlers map[string]http.HandlerFunc
}

func answer(text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, text) }
}

func install(t *testing.T) *installation {
	t.Helper()
	i := &installation{handlers: map[string]http.HandlerFunc{}}
	for _, list := range lists {
		i.handlers["/api/v1/"+list+"/"] = answer(`{"next": null, "results": []}`)
	}
	for path, text := range map[string]string{
		"schedules/":                `{"next": null, "results": [{"id": "S1", "name": "Primary", "type": "web", "team_id": null, "time_zone": "UTC", "shifts": []}]}`,
		"schedules/S1/final_shifts": `{"next": null, "results": [{"user_email": "two@example.com", "shift_start": "2027-01-31T12:00:00Z", "shift_end": "2027-02-01T12:00:00Z"}]}`,
		"webhooks/":                 `{"next": null, "results": [{"id": "W1", "name": "Ticket", "url": "https://hooks.example.com/hidden", "password": "hidden", "authorization_header": "hidden"}]}`,
		"shift_swaps/": `{"next": null, "results": [
			{"id": "X1", "schedule": "S1", "status": "taken", "swap_start": "2027-02-01T00:00:00Z", "swap_end": "2027-02-02T00:00:00Z", "beneficiary": "U1", "benefactor": "U2"},
			{"id": "X2", "schedule": "S1", "status": "open", "swap_start": "2027-02-01T00:00:00Z", "swap_end": "2027-02-02T00:00:00Z", "beneficiary": "U1", "benefactor": null}]}`,
		"shift_swaps/X1/": `{"id": "X1", "schedule": "S1", "status": "taken", "swap_start": "2027-02-01T00:00:00Z", "swap_end": "2027-02-02T00:00:00Z", "beneficiary": "U1", "benefactor": "U2",
			"shifts": [{"start": "2027-02-01T09:00:00Z", "end": "2027-02-01T17:00:00Z", "priority_level": 1}]}`,
	} {
		i.handlers["/api/v1/"+path] = answer(text)
	}
	i.handlers["/api/v1/users/"] = func(w http.ResponseWriter, r *http.Request) {
		// The link names another host on purpose. The capture does not use it.
		next := map[string]string{"1": `"https://elsewhere.example.com/api/v1/users/?page=2"`, "2": "null"}[r.URL.Query().Get("page")]
		n := map[string]string{"1": "one", "2": "two"}[r.URL.Query().Get("page")]
		fmt.Fprintf(w, `{"next": %s, "results": [{"id": "U-%s", "email": "%s@example.com", "username": "%s", "timezone": "UTC", "teams": []}]}`, next, n, n, n)
	}
	i.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i.mu.Lock()
		i.requests = append(i.requests, r.Method+" "+r.URL.RequestURI())
		i.mu.Unlock()
		h, ok := i.handlers[r.URL.Path]
		switch {
		case r.Header.Get("Authorization") != testToken:
			w.WriteHeader(http.StatusForbidden) // as the real one does
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		default:
			h(w, r)
		}
	}))
	t.Cleanup(i.Close)
	return i
}

type result struct {
	content []byte
	failed  int
	err     error
	log     string
	slept   []time.Duration
}

func (i *installation) capture(t *testing.T, token string) result {
	t.Helper()
	base, err := url.Parse(i.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := &jumpClock{Fake: clock.NewFake(time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC))}
	var log strings.Builder
	var r result
	r.content, r.failed, r.err = Run(t.Context(), Options{URL: base, Token: token, Clock: c, Logf: func(format string, args ...any) { fmt.Fprintf(&log, format+"\n", args...) }})
	r.log, r.slept = log.String(), c.slept
	if len(token) > 1 && (strings.Contains(r.log+fmt.Sprint(r.err), token) || bytes.Contains(r.content, []byte(token))) {
		t.Error("the token is in the file, the log or the error")
	}
	return r
}

func TestCapture(t *testing.T) {
	t.Parallel()
	i := install(t)
	r := i.capture(t, testToken)
	if r.err != nil || r.failed != 0 {
		t.Fatalf("%v, %d lists failed\n%s", r.err, r.failed, r.log)
	}
	model, mistakes := grafanaoncall.Model(r.content)
	if len(mistakes) > 0 || len(model.Users) != 2 || len(model.Schedules) != 1 {
		t.Errorf("the importer reads %d users and %d schedules, and says %v", len(model.Users), len(model.Schedules), mistakes)
	}
	var file struct {
		At       string                       `json:"captured_at"`
		Webhooks []map[string]any             `json:"webhooks"`
		Swaps    []map[string]any             `json:"shift_swaps"`
		Final    map[string][]json.RawMessage `json:"final_shifts"`
	}
	if err := json.Unmarshal(r.content, &file); err != nil {
		t.Fatal(err)
	}
	if file.At != "2027-01-31T12:00:00Z" || len(file.Final["S1"]) != 1 {
		t.Errorf("captured at %s with the final shifts %v", file.At, file.Final)
	}
	if bytes.Contains(r.content, []byte("hidden")) || len(file.Webhooks) != 1 || file.Webhooks[0]["name"] != "Ticket" {
		t.Errorf("the file has more than the names of webhooks: %v", file.Webhooks)
	}
	if len(file.Swaps) != 2 || file.Swaps[0]["shifts"] == nil {
		t.Errorf("the swap that is taken has no shifts: %v", file.Swaps)
	}
	for _, request := range i.requests {
		if !strings.HasPrefix(request, "GET /api/v1/") {
			t.Errorf("a request that is not a GET of the API: %s", request)
		}
	}
	for _, want := range []string{
		"GET /api/v1/shift_swaps/?page=1&starting_after=2026-01-31T12%3A00%3A00Z", // or else running ones are missing
		"GET /api/v1/schedules/S1/final_shifts?end_date=2027-03-02T12%3A00&start_date=2027-01-31T12%3A00",
	} {
		if !slices.Contains(i.requests, want) {
			t.Errorf("no request %s in\n%s", want, strings.Join(i.requests, "\n"))
		}
	}
}

func TestARejectedToken(t *testing.T) {
	t.Parallel()
	i := install(t)
	if r := i.capture(t, "another-token"); !errors.Is(r.err, errRejected) || len(i.requests) != 1 || r.content != nil {
		t.Errorf("%v after %d requests", r.err, len(i.requests))
	}
	for _, token := range []string{"", " ", "two words", "line\nbreak"} {
		if r := i.capture(t, token); r.err == nil || len(i.requests) != 1 {
			t.Errorf("the token %q was sent", token)
		}
	}
}

// One list that cannot be read does not stop the others, and the file says
// what is missing.
func TestAListThatCannotBeRead(t *testing.T) {
	t.Parallel()
	for name, h := range map[string]http.HandlerFunc{
		"forbidden":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
		"not found":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
		"not JSON":       answer("<html>"),
		"another form":   answer(`{"results": {"a": 1}}`),
		"always failing": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) },
	} {
		i := install(t)
		i.handlers["/api/v1/teams/"] = h
		r := i.capture(t, testToken)
		if r.err != nil || r.failed != 1 {
			t.Errorf("%s: %v, %d lists failed", name, r.err, r.failed)
			continue
		}
		model, mistakes := grafanaoncall.Model(r.content)
		if len(mistakes) > 0 || len(model.Report.Skipped) != 3 { // with the webhook and the swap that nobody took
			t.Errorf("%s: the import does not say that the list is missing: %v", name, mistakes)
		}
	}
}

func TestTheAPIIsBusy(t *testing.T) {
	t.Parallel()
	i := install(t)
	good, calls := i.handlers["/api/v1/teams/"], 0
	i.handlers["/api/v1/teams/"] = func(w http.ResponseWriter, r *http.Request) {
		if calls++; calls == 1 {
			w.Header().Set("RateLimit-Reset", "42")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		good(w, r)
	}
	if r := i.capture(t, testToken); r.err != nil || r.failed != 0 || !slices.Equal(r.slept, []time.Duration{42 * time.Second}) {
		t.Errorf("%v, %d lists failed, slept %v", r.err, r.failed, r.slept)
	}
}

// The token must not reach another host.
func TestARedirectIsNotFollowed(t *testing.T) {
	t.Parallel()
	reached := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()
	i := install(t)
	i.handlers["/api/v1/teams/"] = func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}
	if r := i.capture(t, testToken); r.failed != 1 || reached {
		t.Errorf("%d lists failed, and the other host was reached: %v", r.failed, reached)
	}
}

// An identifier cannot lead to another part of the installation.
func TestAStrangeIdentifier(t *testing.T) {
	t.Parallel()
	i := install(t)
	i.handlers["/api/v1/schedules/"] = answer(`{"next": null, "results": [{"id": "../../admin", "name": "x", "type": "web", "shifts": []}]}`)
	if r := i.capture(t, testToken); r.err != nil || r.failed != 1 {
		t.Errorf("%v, %d lists failed", r.err, r.failed)
	}
	if last := i.requests[len(i.requests)-1]; !strings.HasPrefix(last, "GET /api/v1/schedules/..%2F..%2Fadmin/final_shifts?") {
		t.Errorf("the request was %s", last)
	}
}
