// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/app/ingest"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/configfile"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var updateGolden = flag.Bool("update", false, "write the golden files of the examples")

var printedToken = regexp.MustCompile(`(?m)^    exc_int_\S+$`)

// AC-N24-05 and AC-F1-09: every file in examples/ works on a new
// installation, and testdata/examples has what the command prints.
func TestEveryExample(t *testing.T) {
	t.Parallel()
	paths, err := filepath.Glob("../../examples/*")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no examples: %v", err)
	}
	for _, path := range paths {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, telegramURL := startTelegram(t)
			databaseURL := dbtest.New(t)
			s := startServer(t, databaseURL, telegramURL, "api")
			proxy := record(t, "http://"+s.api)
			token := firstToken(t, databaseURL, s.api, path)

			output := "$ excubitor apply -file " + name + " -preview\n" + applyExample(t, path, proxy.url, token, "-preview")
			first := applyExample(t, path, proxy.url, token)
			output += "\n$ excubitor apply -file " + name + "\n" + printedToken.ReplaceAllString(first, "    exc_int_...")
			second := applyExample(t, path, proxy.url, token)
			output += "\n$ excubitor apply -file " + name + "\n" + second
			if !strings.Contains(second, "\nApplied: 0 created, 0 changed, ") {
				t.Errorf("the second time has changed something:\n%s", second)
			}
			matchSpec(t, proxy.sent(), 3)

			golden := filepath.Join("testdata", "examples", strings.TrimSuffix(name, filepath.Ext(name))+".golden")
			if *updateGolden {
				if err := os.WriteFile(golden, []byte(output), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			wantText(t, "the output (-update writes it)", output, string(want))
		})
	}
}

// The specification shows the example as a whole.
func TestTheExampleInTheSpecification(t *testing.T) {
	t.Parallel()
	example, err := os.ReadFile("../../examples/small-team.yaml")
	if err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile("../../docs/specs/yaml-config.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "```yaml\n"+string(example)+"```\n") {
		t.Error("docs/specs/yaml-config.md does not have the text of examples/small-team.yaml")
	}
}

// EXC-242: the example is a working configuration. An alert of Alertmanager
// pages the person who is on call.
func TestTheExampleOfASmallTeamPages(t *testing.T) {
	t.Parallel()
	const path = "../../examples/small-team.yaml"
	payload, err := os.ReadFile("../../internal/expr/presets/alertmanager/firing.payload.json")
	if err != nil {
		t.Fatal(err)
	}
	fake, telegramURL := startTelegram(t)
	databaseURL := dbtest.New(t)
	s := startServer(t, databaseURL, telegramURL, "ingest,engine,notifier,api")
	token := firstToken(t, databaseURL, s.api, path)
	output := applyExample(t, path, "http://"+s.api, token)
	source := strings.TrimSpace(printedToken.FindString(output))

	// Everybody links a Telegram account.
	data, now := store.New(dbtest.Open(t, databaseURL)), clock.NewSystem().Now()
	client, err := apiclient.NewClientWithResponses("http://"+s.api+"/v1", withHeader("Authorization", "Bearer "+token))
	if err != nil {
		t.Fatal(err)
	}
	users, err := client.ListUsersWithResponse(t.Context(), nil)
	if err != nil || users.JSON200 == nil || len(users.JSON200.Items) != 5 {
		t.Fatalf("the users: %+v, %v", users, err)
	}
	chats := map[uuid.UUID]string{}
	for i, user := range users.JSON200.Items {
		code, err := data.CreateLinkCode(t.Context(), store.Default.OrganizationID, user.Id.String(), "telegram", now, now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		chat := int64(101 + i)
		fake.Write(chat, "somebody", code)
		chats[user.Id] = strconv.FormatInt(chat, 10)
	}
	waitForMessages(t, fake, len(chats))
	if again := applyExample(t, path, "http://"+s.api, token); !strings.HasSuffix(again, ", 0 warnings.\n") {
		t.Errorf("everybody can be paged, but:\n%s", again)
	}

	schedules, err := client.ListSchedulesWithResponse(t.Context(), nil)
	if err != nil || schedules.JSON200 == nil || len(schedules.JSON200.Items) != 1 {
		t.Fatalf("the schedules: %+v, %v", schedules, err)
	}
	onCall := func() string {
		answer, err := client.GetOnCallWithResponse(t.Context(), schedules.JSON200.Items[0].Id, nil)
		if err != nil || answer.JSON200 == nil || answer.JSON200.UserId == nil {
			t.Fatalf("nobody is on call: %v", err)
		}
		return chats[*answer.JSON200.UserId]
	}
	expected := []string{onCall()}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+s.address+ingest.Path+"alertmanager", strings.NewReader(string(payload)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+source)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("the alert: status %d", response.StatusCode)
	}

	isPage := func(r faketelegram.Request) bool { return strings.Contains(string(r.Body), "Disk /var on node-1:9100") }
	waitUntil(t, "somebody is paged", func() bool { return slices.ContainsFunc(requestsOf(fake, "sendMessage"), isPage) })
	page := requestsOf(fake, "sendMessage")
	page = page[slices.IndexFunc(page, isPage):]
	var body struct {
		ChatID string `json:"chat_id"`
	}
	if err := json.Unmarshal(page[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	// The shift can have changed since the first question.
	if expected = append(expected, onCall()); !slices.Contains(expected, body.ChatID) {
		t.Errorf("the chat %s was paged, want that of the person on call, %s", body.ChatID, expected[0])
	}
}

func withHeader(pairs ...string) apiclient.ClientOption {
	return apiclient.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
		for i := 0; i < len(pairs); i += 2 {
			r.Header.Set(pairs[i], pairs[i+1])
		}
		return nil
	})
}

// firstToken does what docs/running.md says about a new installation. The
// first admin is the first one of the example.
func firstToken(t *testing.T, databaseURL, api, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file, mistakes := configfile.Read(content)
	if len(mistakes) > 0 {
		t.Fatalf("%s: %+v", path, mistakes)
	}
	users := *file.Configuration.Users
	admin := users[slices.IndexFunc(users, func(u apiclient.ConfigurationUser) bool { return u.Role == "admin" })]
	var out strings.Builder
	getenv := func(name string) string { return map[string]string{config.DatabaseURL: databaseURL}[name] }
	if code := run(t.Context(), []string{"admin", "create", "-email", admin.Email, "-name", admin.Name, "-time-zone", admin.TimeZone}, getenv, &out, io.Discard); code != exitOK {
		t.Fatalf("admin create: exit code %d", code)
	}
	client, err := apiclient.NewClientWithResponses("http://" + api + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.CreateSessionWithResponse(t.Context(), apiclient.SessionCreate{Email: admin.Email, Password: strings.Fields(out.String())[3]})
	if err != nil || session.JSON201 == nil {
		t.Fatalf("sign in: %v", err)
	}
	cookie, _, _ := strings.Cut(session.HTTPResponse.Header.Get("Set-Cookie"), ";")
	signedIn, err := apiclient.NewClientWithResponses("http://"+api+"/v1", withHeader("Cookie", cookie, "X-CSRF-Token", session.JSON201.CsrfToken))
	if err != nil {
		t.Fatal(err)
	}
	created, err := signedIn.CreateApiTokenWithResponse(t.Context(), apiclient.ApiTokenCreate{Name: "setup"})
	if err != nil || created.JSON201 == nil {
		t.Fatalf("create a token: %v", err)
	}
	return created.JSON201.Token
}

// applyExample runs the command, which must succeed, and returns its output.
func applyExample(t *testing.T, path, url, token string, flags ...string) string {
	t.Helper()
	var out, problems strings.Builder
	getenv := func(name string) string {
		return map[string]string{"EXCUBITOR_API_URL": url, "EXCUBITOR_API_TOKEN": token}[name]
	}
	if code := run(t.Context(), append([]string{"apply", "-file", path}, flags...), getenv, &out, &problems); code != exitOK {
		t.Fatalf("%s: exit code %d\n%s%s", path, code, out.String(), problems.String())
	}
	return strings.ReplaceAll(out.String(), path, filepath.Base(path))
}
