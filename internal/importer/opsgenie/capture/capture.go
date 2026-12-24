// SPDX-License-Identifier: Apache-2.0

// Package capture saves the configuration of an Opsgenie account to a local
// directory as unmodified API responses (backlog task EXC-137). It follows
// docs/opsgenie/export-threat-model.md: it only sends GET requests, only to
// the Opsgenie API, and the files it writes are readable by their owner only.
package capture

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	pathpkg "path"
	"regexp"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
)

const (
	pageSize = 100
	maxPages = 10_000
	// MaxHistoryMonths limits how much on-call history one capture asks for.
	MaxHistoryMonths = 60
)

// ErrIncomplete means the capture ended, but parts of the account are
// missing. The manifest lists them.
var ErrIncomplete = errors.New("the capture is incomplete")

// Options controls one capture.
type Options struct {
	// Region is "us" or "eu".
	Region string
	// APIKey is sent to the API and appears nowhere else.
	APIKey string
	// Dir is the directory to create. It must not exist.
	Dir string
	// HistoryMonths is how many months of on-call history to save, counted
	// back from the current month. Zero saves none.
	HistoryMonths int
	// ToolVersion goes into the manifest.
	ToolVersion string
	Clock       clock.Clock
	// Logf reports progress. It never receives the API key.
	Logf func(format string, args ...any)
}

// Run captures one account. It returns the manifest it wrote, also when the
// error is ErrIncomplete or the context ended before the capture did.
func Run(ctx context.Context, o Options) (*opsgenie.Manifest, error) {
	base, ok := regions[o.Region]
	if !ok {
		return nil, fmt.Errorf("unknown region %q: use us or eu", o.Region)
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	return run(ctx, u, o)
}

func run(ctx context.Context, base *url.URL, o Options) (*opsgenie.Manifest, error) {
	key := strings.TrimSpace(o.APIKey)
	if key == "" {
		return nil, errors.New("the API key is empty")
	}
	if strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return nil, errors.New("the API key holds a space or a character that is not printable ASCII")
	}
	if o.HistoryMonths < 0 || o.HistoryMonths > MaxHistoryMonths {
		return nil, fmt.Errorf("the history must be between 0 and %d months", MaxHistoryMonths)
	}

	// Mkdir fails if the directory exists, so a capture never mixes with
	// older files, and the directory is private from the start.
	if err := os.Mkdir(o.Dir, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("%s already exists; name a new directory", o.Dir)
		}
		return nil, err
	}
	root, err := os.OpenRoot(o.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	c := &capturer{
		client: newClient(base, secret(key), o.Clock, o.Logf),
		root:   root,
		clock:  o.Clock,
		logf:   o.Logf,
		manifest: &opsgenie.Manifest{
			FormatVersion: opsgenie.ManifestVersion,
			Warning:       opsgenie.PersonalDataWarning,
			Tool:          opsgenie.Tool{Name: "excubitor", Version: o.ToolVersion},
			APIBaseURL:    base.String(),
			StartedAt:     o.Clock.Now(),
			Files:         []opsgenie.File{},
			Failures:      []opsgenie.Failure{},
		},
	}
	captureErr := c.all(ctx, o.HistoryMonths)

	m := c.manifest
	m.FinishedAt = o.Clock.Now()
	m.Complete = captureErr == nil && len(m.Failures) == 0
	if err := c.writeManifest(); err != nil {
		return m, errors.Join(captureErr, err)
	}
	if captureErr == nil && !m.Complete {
		return m, ErrIncomplete
	}
	return m, captureErr
}

type capturer struct {
	client   *client
	root     *os.Root
	clock    clock.Clock
	logf     func(string, ...any)
	manifest *opsgenie.Manifest
}

// envelope is the part of a response that the capture itself reads.
type envelope struct {
	Data       json.RawMessage `json:"data"`
	TotalCount *int            `json:"totalCount"`
	Paging     struct {
		Next string `json:"next"`
	} `json:"paging"`
}

func (c *capturer) all(ctx context.Context, historyMonths int) error {
	users, err := c.users(ctx)
	if err != nil {
		return err
	}
	if err := c.each(ctx, opsgenie.KindUser, "users", users, "?expand=contact"); err != nil {
		return err
	}

	teams, err := c.list(ctx, opsgenie.KindTeamList, "teams", "")
	if err != nil {
		return err
	}
	if err := c.each(ctx, opsgenie.KindTeam, "teams", teams, ""); err != nil {
		return err
	}

	schedules, err := c.list(ctx, opsgenie.KindScheduleList, "schedules", "?expand=rotation")
	if err != nil {
		return err
	}
	if err := c.each(ctx, opsgenie.KindSchedule, "schedules", schedules, ""); err != nil {
		return err
	}
	if err := c.overrides(ctx, schedules); err != nil {
		return err
	}

	escalations, err := c.list(ctx, opsgenie.KindEscalationList, "escalations", "")
	if err != nil {
		return err
	}
	if err := c.each(ctx, opsgenie.KindEscalation, "escalations", escalations, ""); err != nil {
		return err
	}

	integrations, err := c.list(ctx, opsgenie.KindIntegrationList, "integrations", "")
	if err != nil {
		return err
	}
	if err := c.each(ctx, opsgenie.KindIntegration, "integrations", integrations, ""); err != nil {
		return err
	}

	return c.history(ctx, schedules, historyMonths)
}

// users reads every page of the user list. The next request is built from
// the offset; the paging links in the response are never followed, because
// they are full URLs that could name another host.
func (c *capturer) users(ctx context.Context) ([]string, error) {
	const kind = opsgenie.KindUserList
	var ids []string
	seen := make(map[string]bool)
	offset := 0
	for page := range maxPages {
		request := fmt.Sprintf("/v2/users?limit=%d&offset=%d&sort=createdAt&order=asc", pageSize, offset)
		body, err := c.fetch(ctx, kind, "", request, fmt.Sprintf("users/list-%04d.json", page+1))
		if body == nil {
			return ids, err
		}
		env, pageIDs, count := c.parseList(kind, request, body)
		for _, id := range pageIDs {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		offset += count

		more := env.Paging.Next != ""
		if env.TotalCount != nil {
			more = more || offset < *env.TotalCount
		}
		if count > 0 && more {
			continue
		}
		if env.TotalCount != nil && len(ids) < *env.TotalCount {
			c.fail(kind, "", request, fmt.Errorf("the API counts %d users but listed %d", *env.TotalCount, len(ids)))
		}
		return ids, nil
	}
	return ids, fmt.Errorf("the user list has more than %d pages", maxPages)
}

// list reads a list that the API documents as a single response.
func (c *capturer) list(ctx context.Context, kind opsgenie.Kind, collection, query string) ([]string, error) {
	request := "/v2/" + collection + query
	body, err := c.fetch(ctx, kind, "", request, collection+"/list.json")
	if body == nil {
		return nil, err
	}
	env, ids, count := c.parseList(kind, request, body)
	c.checkWhole(kind, "", request, env, count)
	return ids, nil
}

// checkWhole records a failure when a list that should be whole is not.
func (c *capturer) checkWhole(kind opsgenie.Kind, id, request string, env envelope, count int) {
	if env.Paging.Next != "" || (env.TotalCount != nil && *env.TotalCount > count) {
		c.fail(kind, id, request, fmt.Errorf("the API returned %d entries and says there are more", count))
	}
}

// each reads the objects of a collection one by one.
func (c *capturer) each(ctx context.Context, kind opsgenie.Kind, collection string, ids []string, query string) error {
	for _, id := range ids {
		request := "/v2/" + collection + "/" + url.PathEscape(id) + query
		if _, err := c.fetch(ctx, kind, id, request, collection+"/"+fileName(id)+".json"); err != nil {
			return err
		}
	}
	c.logf("%s: %d", collection, len(ids))
	return nil
}

func (c *capturer) overrides(ctx context.Context, schedules []string) error {
	const kind = opsgenie.KindOverrideList
	for _, id := range schedules {
		request := "/v2/schedules/" + url.PathEscape(id) + "/overrides"
		body, err := c.fetch(ctx, kind, id, request, "overrides/"+fileName(id)+".json")
		if err != nil {
			return err
		}
		if body == nil {
			continue
		}
		var env envelope
		var entries []json.RawMessage
		if err := unmarshalData(body, &env, &entries); err != nil {
			c.fail(kind, id, request, err)
			continue
		}
		c.checkWhole(kind, id, request, env, len(entries))
	}
	return nil
}

// history saves one timeline per schedule and calendar month. The API does
// not say whether a month-long timeline starts at the requested date or at
// the start of that month in the schedule's time zone, so the capture also
// asks for the month after the current one. Either way no gap is left, and
// the planned shifts of the coming weeks are saved too.
func (c *capturer) history(ctx context.Context, schedules []string, months int) error {
	if months == 0 {
		return nil
	}
	now := c.clock.Now()
	for _, id := range schedules {
		for m := -months; m <= 1; m++ {
			start := time.Date(now.Year(), now.Month()+time.Month(m), 1, 0, 0, 0, 0, time.UTC)
			query := url.Values{
				"date":         {start.Format("2006-01-02T15:04:05-07:00")},
				"interval":     {"1"},
				"intervalUnit": {"months"},
				"expand":       {"base,forwarding,override"},
			}
			request := "/v2/schedules/" + url.PathEscape(id) + "/timeline?" + query.Encode()
			path := "history/" + fileName(id) + "/" + start.Format("2006-01") + ".json"
			if _, err := c.fetch(ctx, opsgenie.KindTimeline, id, request, path); err != nil {
				return err
			}
		}
	}
	c.logf("on-call history: %d schedules, %d months back", len(schedules), months)
	return nil
}

// fetch sends one request and stores the response unchanged. A request that
// fails is recorded and returns a nil body with a nil error, so that one
// forbidden object does not cost the rest of the account. The error is not
// nil only when the capture cannot go on.
func (c *capturer) fetch(ctx context.Context, kind opsgenie.Kind, id, request, path string) ([]byte, error) {
	body, err := c.client.get(ctx, request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		c.fail(kind, id, request, err)
		if status := (*statusError)(nil); errors.As(err, &status) && c.keyRejected(status.code) {
			return nil, fmt.Errorf("the API rejected the key (%d); check the key and the region", status.code)
		}
		return nil, nil
	}
	if !json.Valid(body) {
		c.fail(kind, id, request, errors.New("the response is not valid JSON"))
		return nil, nil
	}
	if err := c.write(path, body); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	c.manifest.Files = append(c.manifest.Files, opsgenie.File{
		Path:      path,
		Kind:      kind,
		ObjectID:  id,
		Request:   request,
		FetchedAt: c.clock.Now(),
		Bytes:     len(body),
		SHA256:    hex.EncodeToString(sum[:]),
	})
	return body, nil
}

// keyRejected reports whether an answer means that no request can succeed.
// The API answers 401 to an unknown key and 422 to a value that is not a key
// at all (observed on 2026-12-24, not documented). After a success, 422 is
// about the request.
func (c *capturer) keyRejected(code int) bool {
	return code == http.StatusUnauthorized ||
		(code == http.StatusUnprocessableEntity && len(c.manifest.Files) == 0)
}

func (c *capturer) fail(kind opsgenie.Kind, id, request string, err error) {
	c.logf("FAILED %s: %v", request, err)
	c.manifest.Failures = append(c.manifest.Failures, opsgenie.Failure{
		Kind: kind, ObjectID: id, Request: request, Error: err.Error(),
	})
}

// write creates a new file that only its owner can read. The mode is set
// when the file is created, not tightened afterwards.
func (c *capturer) write(path string, content []byte) (err error) {
	if err := c.root.MkdirAll(pathpkg.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := c.root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if _, err := f.Write(content); err != nil {
		return err
	}
	return f.Sync()
}

func (c *capturer) writeManifest() error {
	var content bytes.Buffer
	enc := json.NewEncoder(&content)
	enc.SetEscapeHTML(false) // keep "&" readable in the requests
	enc.SetIndent("", "  ")
	if err := enc.Encode(c.manifest); err != nil {
		return err
	}
	return c.write(opsgenie.ManifestName, content.Bytes())
}

func unmarshalData(body []byte, env *envelope, data any) error {
	if err := json.Unmarshal(body, env); err != nil {
		return errors.New("the response does not have the documented shape")
	}
	if err := json.Unmarshal(env.Data, data); err != nil {
		return errors.New(`the "data" field of the response does not have the documented shape`)
	}
	return nil
}

// parseList returns the identifiers in a list response and the number of its
// entries. What it cannot read it records as a failure; the raw response is
// already stored.
func (c *capturer) parseList(kind opsgenie.Kind, request string, body []byte) (env envelope, ids []string, count int) {
	var entries []struct {
		ID string `json:"id"`
	}
	if err := unmarshalData(body, &env, &entries); err != nil {
		c.fail(kind, "", request, err)
		return envelope{}, nil, 0
	}
	for i, e := range entries {
		if e.ID == "" {
			c.fail(kind, "", request, fmt.Errorf("entry %d of the list has no id", i))
			continue
		}
		ids = append(ids, e.ID)
	}
	return env, ids, len(entries)
}

var plainID = regexp.MustCompile(`^[a-z0-9_-]{1,100}$`)

// fileName turns an identifier from the API into a safe file name. Anything
// but the usual lowercase identifiers is hashed, so that a response cannot
// choose a path and two identifiers cannot collide on a file system that
// ignores case. The manifest maps the file back to the identifier. The word
// "list" is taken by the lists.
func fileName(id string) string {
	if plainID.MatchString(id) && !strings.HasPrefix(id, "list") && !strings.HasPrefix(id, "sha256-") {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return "sha256-" + hex.EncodeToString(sum[:])
}
