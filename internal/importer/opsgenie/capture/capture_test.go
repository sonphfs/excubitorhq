// SPDX-License-Identifier: Apache-2.0

package capture

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/convert"
)

const testKey = "key-that-must-never-appear-0123456789"

// jumpClock is a fake clock whose Sleep moves time forward at once.
type jumpClock struct {
	*clock.Fake
	slept []time.Duration
}

func newJumpClock() *jumpClock {
	return &jumpClock{Fake: clock.NewFake(time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC))}
}

func (c *jumpClock) Sleep(ctx context.Context, d time.Duration) error {
	c.slept = append(c.slept, d)
	c.Advance(d)
	return ctx.Err()
}

// fakeAPI answers the requests of a capture. A test can replace the answer
// to a path.
type fakeAPI struct {
	*httptest.Server
	mu       sync.Mutex
	requests []string
	handlers map[string]http.HandlerFunc
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	api := &fakeAPI{handlers: map[string]http.HandlerFunc{}}
	answers := map[string]string{
		"/v2/users":                  `{"totalCount":2,"data":[{"id":"u1"},{"id":"u2"}],"paging":{"first":"x"},"took":0.1}`,
		"/v2/users/u1":               `{"data": {"id":"u1","username":"one@example.com"} }`,
		"/v2/users/u2":               `{"data":{"id":"u2","username":"two@example.com"}}`,
		"/v2/teams":                  `{"data":[{"id":"t1","name":"team"}]}`,
		"/v2/teams/t1":               `{"data":{"id":"t1","members":[]}}`,
		"/v2/schedules":              `{"data":[{"id":"s1"}]}`,
		"/v2/schedules/s1":           `{"data":{"id":"s1"}}`,
		"/v2/schedules/s1/overrides": `{"data":[]}`,
		"/v2/schedules/s1/timeline":  `{"data":{"finalTimeline":{}}}`,
		"/v2/escalations":            `{"data":[{"id":"e1"}]}`,
		"/v2/escalations/e1":         `{"data":{"id":"e1"}}`,
		"/v2/integrations":           `{"data":[{"id":"i1"}]}`,
		"/v2/integrations/i1":        `{"data":{"name":"n"}}`,
	}
	for path, answer := range answers {
		api.handlers[path] = func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, answer) }
	}
	api.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		api.requests = append(api.requests, r.Method+" "+r.URL.RequestURI())
		api.mu.Unlock()
		if r.Header.Get("Authorization") != "GenieKey "+testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		h, ok := api.handlers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h(w, r)
	}))
	t.Cleanup(api.Close)
	return api
}

// result is everything a capture leaves behind.
type result struct {
	manifest *opsgenie.Manifest
	err      error
	dir      string
	log      string
	clock    *jumpClock
}

func capture(t *testing.T, serverURL string, change func(*Options)) result {
	t.Helper()
	base, err := url.Parse(serverURL)
	if err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	c := newJumpClock()
	o := Options{
		APIKey:        testKey,
		Dir:           filepath.Join(t.TempDir(), "capture"),
		HistoryMonths: 2,
		ToolVersion:   "v0.0.0-test",
		Clock:         c,
		Logf:          func(format string, args ...any) { fmt.Fprintf(&log, format+"\n", args...) },
	}
	if change != nil {
		change(&o)
	}
	m, err := run(t.Context(), base, o)
	return result{manifest: m, err: err, dir: o.Dir, log: log.String(), clock: c}
}

func (r result) read(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestCaptureSavesUnmodifiedResponses(t *testing.T) {
	api := newFakeAPI(t)
	r := capture(t, api.URL, nil)
	if r.err != nil {
		t.Fatalf("run() = %v\n%s", r.err, r.log)
	}

	var paths []string
	for _, f := range r.manifest.Files {
		paths = append(paths, f.Path)
		content := r.read(t, f.Path)
		sum := sha256.Sum256(content)
		if f.SHA256 != hex.EncodeToString(sum[:]) || f.Bytes != len(content) {
			t.Errorf("the manifest entry of %s does not match the file", f.Path)
		}
	}
	want := []string{
		"users/list-0001.json", "users/u1.json", "users/u2.json",
		"teams/list.json", "teams/t1.json",
		"schedules/list.json", "schedules/s1.json", "overrides/s1.json",
		"escalations/list.json", "escalations/e1.json",
		"integrations/list.json", "integrations/i1.json",
		"history/s1/2026-11.json", "history/s1/2026-12.json", "history/s1/2027-01.json", "history/s1/2027-02.json",
	}
	if !slices.Equal(paths, want) {
		t.Errorf("files = %q\nwant    %q", paths, want)
	}
	// The odd spacing of the answer survives.
	if got := string(r.read(t, "users/u1.json")); got != `{"data": {"id":"u1","username":"one@example.com"} }` {
		t.Errorf("users/u1.json = %s, want the response unchanged", got)
	}

	var stored opsgenie.Manifest
	if err := json.Unmarshal(r.read(t, opsgenie.ManifestName), &stored); err != nil {
		t.Fatal(err)
	}
	if !stored.Complete || len(stored.Files) != len(want) || stored.APIBaseURL != api.URL || stored.Warning == "" {
		t.Errorf("stored manifest = %+v", stored)
	}
}

func TestCaptureOnlySendsGetRequestsToTheAPI(t *testing.T) {
	var strayed []string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		strayed = append(strayed, r.URL.String())
	}))
	defer other.Close()

	// Go ignores proxy variables for local addresses, so the transport is
	// checked directly as well, below.
	t.Setenv("HTTP_PROXY", other.URL)
	t.Setenv("HTTPS_PROXY", other.URL)

	api := newFakeAPI(t)
	api.handlers["/v2/users"] = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("offset") == "0" {
			fmt.Fprintf(w, `{"totalCount":2,"data":[{"id":"u1"}],"paging":{"next":"%s/v2/users?offset=1"}}`, other.URL)
			return
		}
		fmt.Fprint(w, `{"totalCount":2,"data":[{"id":"u2"}]}`)
	}
	api.handlers["/v2/teams/t1"] = func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
	}

	r := capture(t, api.URL, nil)

	if len(strayed) != 0 {
		t.Errorf("requests reached another host: %q", strayed)
	}
	for _, request := range api.requests {
		if !strings.HasPrefix(request, "GET /v2/") {
			t.Errorf("unexpected request %q", request)
		}
	}
	if !errors.Is(r.err, ErrIncomplete) || len(r.manifest.Failures) != 1 || r.manifest.Failures[0].ObjectID != "t1" {
		t.Errorf("err = %v, failures = %+v, want the redirected team recorded", r.err, r.manifest.Failures)
	}

	c := newClient(&url.URL{Scheme: "https", Host: "api.example.com"}, testKey, newJumpClock(), t.Logf)
	inner := c.http.Transport.(*onlyHost).next.(*http.Transport)
	if inner.Proxy != nil {
		t.Error("the transport uses a proxy")
	}
	if inner.TLSClientConfig.InsecureSkipVerify {
		t.Error("the transport does not verify certificates")
	}
}

func TestTransportRefusesOtherHostsAndMethods(t *testing.T) {
	c := newClient(&url.URL{Scheme: "https", Host: "api.example.com"}, testKey, newJumpClock(), t.Logf)
	requests := map[string]*http.Request{
		"other host":   httptest.NewRequest(http.MethodGet, "https://other.example.com/v2/users", nil),
		"plain http":   httptest.NewRequest(http.MethodGet, "http://api.example.com/v2/users", nil),
		"write method": httptest.NewRequest(http.MethodPost, "https://api.example.com/v2/users", nil),
	}
	for name, request := range requests {
		if resp, err := c.http.Transport.RoundTrip(request); err == nil {
			resp.Body.Close()
			t.Errorf("%s: the request was sent", name)
		}
	}
}

func TestRegionsAreTheDocumentedHosts(t *testing.T) {
	want := map[string]string{"us": "https://api.opsgenie.com", "eu": "https://api.eu.opsgenie.com"}
	if fmt.Sprint(regions) != fmt.Sprint(want) {
		t.Errorf("regions = %v, want %v", regions, want)
	}
}

func TestCaptureRejectsAnUntrustedCertificate(t *testing.T) {
	served := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served = true }))
	defer server.Close()
	server.Config.ErrorLog = nil

	r := capture(t, server.URL, nil)

	if r.err == nil || served {
		t.Fatalf("err = %v, served = %v, want a certificate error before any request", r.err, served)
	}
	if !strings.Contains(r.log, "certificate") {
		t.Errorf("log = %q, want it to name the certificate", r.log)
	}
	if len(r.clock.slept) != 0 {
		t.Errorf("a certificate error was retried %d times", len(r.clock.slept))
	}
}

func TestTheKeyAppearsNowhere(t *testing.T) {
	api := newFakeAPI(t)
	api.handlers["/v2/teams/t1"] = func(w http.ResponseWriter, r *http.Request) {
		// An error answer that repeats the credentials.
		http.Error(w, r.Header.Get("Authorization"), http.StatusForbidden)
	}
	r := capture(t, api.URL, nil)

	if strings.Contains(r.log, testKey) || strings.Contains(fmt.Sprint(r.err), testKey) {
		t.Error("the log or the error holds the API key")
	}
	err := filepath.WalkDir(r.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if strings.Contains(string(content), testKey) {
			t.Errorf("%s holds the API key", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"%v", "%s", "%+v", "%#v", "%q"} {
		if printed := fmt.Sprintf(format, secret(testKey)); strings.Contains(printed, testKey) {
			t.Errorf("format %s prints the key", format)
		}
	}
}

func TestCaptureFilesAreReadableByTheOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such permission bits")
	}
	r := capture(t, newFakeAPI(t).URL, nil)
	err := filepath.WalkDir(r.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has mode %v", path, info.Mode())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCaptureReadsEveryPageOfUsers(t *testing.T) {
	const total = 250
	api := newFakeAPI(t)
	api.handlers["/v2/users"] = func(w http.ResponseWriter, r *http.Request) {
		offset, errOffset := strconv.Atoi(r.URL.Query().Get("offset"))
		limit, errLimit := strconv.Atoi(r.URL.Query().Get("limit"))
		if errOffset != nil || errLimit != nil {
			http.Error(w, "bad paging", http.StatusBadRequest)
			return
		}
		data := []string{}
		for i := offset; i < min(offset+limit, total); i++ {
			id := fmt.Sprintf("user-%d", i)
			data = append(data, fmt.Sprintf(`{"id":%q}`, id))
		}
		fmt.Fprintf(w, `{"totalCount":%d,"data":[%s]}`, total, strings.Join(data, ","))
	}
	for i := range total {
		path := fmt.Sprintf("/v2/users/user-%d", i)
		api.handlers[path] = func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"data":{}}`) }
	}

	r := capture(t, api.URL, nil)

	if r.err != nil {
		t.Fatalf("run() = %v", r.err)
	}
	pages, users := 0, map[string]bool{}
	for _, f := range r.manifest.Files {
		switch f.Kind {
		case opsgenie.KindUserList:
			pages++
		case opsgenie.KindUser:
			users[f.ObjectID] = true
		}
	}
	if pages != 3 || len(users) != total {
		t.Errorf("saved %d pages and %d users, want 3 and %d", pages, len(users), total)
	}
}

func TestCaptureReportsListsThatAreNotWhole(t *testing.T) {
	tests := map[string]struct{ path, answer string }{
		"fewer users than counted": {"/v2/users", `{"totalCount":3,"data":[]}`},
		"entry without an id":      {"/v2/teams", `{"data":[{"id":"t1"},{"name":"nameless"}]}`},
		"unexpected paging":        {"/v2/escalations", `{"data":[{"id":"e1"}],"paging":{"next":"more"}}`},
		"wrong shape":              {"/v2/integrations", `{"data":"nope"}`},
		"more overrides":           {"/v2/schedules/s1/overrides", `{"data":[],"totalCount":4}`},
		"not JSON":                 {"/v2/schedules/s1", `<html>`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			api := newFakeAPI(t)
			api.handlers[tt.path] = func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, tt.answer) }
			r := capture(t, api.URL, nil)
			if !errors.Is(r.err, ErrIncomplete) || r.manifest.Complete || len(r.manifest.Failures) != 1 {
				t.Fatalf("err = %v, failures = %+v, want exactly one", r.err, r.manifest.Failures)
			}
		})
	}
}

func TestCaptureRetries(t *testing.T) {
	failTimes := func(times int, header string, code int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			if times > 0 {
				times--
				if header != "" {
					w.Header().Set("X-RateLimit-Period-In-Sec", header)
				}
				w.WriteHeader(code)
				return
			}
			fmt.Fprint(w, `{"data":{}}`)
		}
	}
	tests := []struct {
		name         string
		handler      http.HandlerFunc
		wantSleeps   int
		wantFirst    time.Duration
		wantFailures int
	}{
		{"throttled for a minute", failTimes(1, "60", 429), 1, 60 * time.Second, 0},
		{"throttled for a second", failTimes(2, "1", 429), 2, time.Second, 0},
		{"throttled without a period", failTimes(1, "", 429), 1, firstRetryWait, 0},
		{"server error", failTimes(3, "", 503), 3, firstRetryWait, 0},
		{"server error that stays", failTimes(1000, "", 500), maxAttempts - 1, firstRetryWait, 1},
		{"forbidden is not retried", failTimes(1000, "", 403), 0, 0, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newFakeAPI(t)
			api.handlers["/v2/teams/t1"] = tt.handler
			r := capture(t, api.URL, nil)
			if len(r.clock.slept) != tt.wantSleeps || len(r.manifest.Failures) != tt.wantFailures {
				t.Fatalf("slept %v, failures %+v", r.clock.slept, r.manifest.Failures)
			}
			if tt.wantSleeps > 0 && (r.clock.slept[0] < tt.wantFirst || r.clock.slept[0] > 2*tt.wantFirst) {
				t.Errorf("first wait = %v, want about %v", r.clock.slept[0], tt.wantFirst)
			}
			// The rest of the account is saved either way.
			if last := r.manifest.Files[len(r.manifest.Files)-1]; last.Kind != opsgenie.KindTimeline {
				t.Errorf("last file = %+v, want the history", last)
			}
		})
	}
}

func TestCaptureStopsWhenTheKeyIsRejected(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusUnprocessableEntity} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			api := newFakeAPI(t)
			api.handlers["/v2/users"] = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
			r := capture(t, api.URL, nil)
			if r.err == nil || !strings.Contains(r.err.Error(), fmt.Sprintf("rejected the key (%d)", code)) {
				t.Fatalf("err = %v, want it to say that the key was rejected with %d", r.err, code)
			}
			if len(api.requests) != 1 {
				t.Errorf("sent %d requests with a rejected key, want 1", len(api.requests))
			}
			r.read(t, opsgenie.ManifestName)
		})
	}
}

func TestCaptureGoesOnWhenOneRequestIsUnprocessable(t *testing.T) {
	api := newFakeAPI(t)
	api.handlers["/v2/teams/t1"] = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	r := capture(t, api.URL, nil)
	if !errors.Is(r.err, ErrIncomplete) || len(r.manifest.Failures) != 1 {
		t.Fatalf("err = %v, failures = %+v, want one recorded failure", r.err, r.manifest.Failures)
	}
}

func TestCaptureStopsWhenTheContextEnds(t *testing.T) {
	api := newFakeAPI(t)
	base, _ := url.Parse(api.URL)
	ctx, cancel := context.WithCancel(t.Context())
	api.handlers["/v2/teams"] = func(http.ResponseWriter, *http.Request) { cancel() }
	dir := filepath.Join(t.TempDir(), "capture")

	m, err := run(ctx, base, Options{APIKey: testKey, Dir: dir, Clock: newJumpClock(), Logf: t.Logf})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("run() = %v, want %v", err, context.Canceled)
	}
	if m.Complete || len(m.Files) != 3 {
		t.Errorf("manifest = %+v, want the three user responses and complete = false", m)
	}
	if _, err := os.Stat(filepath.Join(dir, opsgenie.ManifestName)); err != nil {
		t.Error(err)
	}
}

func TestCaptureChecksItsOptions(t *testing.T) {
	existing := t.TempDir()
	tests := map[string]struct {
		change func(*Options)
		want   string
	}{
		"directory exists": {func(o *Options) { o.Dir = existing }, "already exists"},
		"empty key":        {func(o *Options) { o.APIKey = " \n" }, "is empty"},
		"key with newline": {func(o *Options) { o.APIKey = "a\nb" }, "not printable"},
		"negative history": {func(o *Options) { o.HistoryMonths = -1 }, "between 0 and"},
		"too much history": {func(o *Options) { o.HistoryMonths = MaxHistoryMonths + 1 }, "between 0 and"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			api := newFakeAPI(t)
			r := capture(t, api.URL, tt.change)
			if r.err == nil || !strings.Contains(r.err.Error(), tt.want) {
				t.Errorf("err = %v, want it to contain %q", r.err, tt.want)
			}
			if len(api.requests) != 0 {
				t.Errorf("sent %d requests", len(api.requests))
			}
		})
	}
	if _, err := Run(t.Context(), Options{Region: "mars"}); err == nil {
		t.Error("Run accepted an unknown region")
	}
}

func TestFileName(t *testing.T) {
	const plain = "4513b7ea-3b91-438f-b7e4-e3e54af9147c"
	if got := fileName(plain); got != plain {
		t.Errorf("fileName(%q) = %q", plain, got)
	}
	seen := map[string]string{}
	for _, id := range []string{"../../etc/passwd", "a/b", `a\b`, "", ".", "..", "ABC", "abc", "list", "list-0001", "sha256-x", strings.Repeat("a", 300)} {
		name := fileName(id)
		if !plainID.MatchString(name) {
			t.Errorf("fileName(%q) = %q is not a plain name", id, name)
		}
		if previous, ok := seen[name]; ok {
			t.Errorf("%q and %q share the file name %q", previous, id, name)
		}
		seen[name] = id
	}
}

func TestACaptureCanBeConverted(t *testing.T) {
	api := newFakeAPI(t)
	r := capture(t, api.URL, nil)
	doc, err := convert.Convert(convert.Options{Dir: r.dir, ExportedAt: r.clock.Now(), ToolVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Users) != 2 || len(doc.Teams) != 1 || doc.Source.APIBaseURL != api.URL {
		t.Errorf("document = %+v", doc)
	}
}
