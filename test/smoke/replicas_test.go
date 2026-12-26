// SPDX-License-Identifier: Apache-2.0

package smoke

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/apiclient"
)

// chats is over how many chats the alerts are spread: one chat takes only ten
// messages at once and then one a second.
const chats = 100

// installation is a new installation with a policy and an integration for each
// chat.
type installation struct {
	fake   telegram
	tokens []string // of the integration that pages the chat with this index
	// psql reads from the database.
	psql func(t *testing.T, query string) string
}

func chatID(i int) string { return fmt.Sprint(5000 + i) }

// setUp uses the API at an address.
func setUp(t *testing.T, address string, psql func(t *testing.T, query string) string) installation {
	t.Helper()
	in := installation{fake: telegram{"http://" + docker(t, "port", "fake-telegram", "8081")}, psql: psql}
	c, _ := signIn(t, "http://"+address+"/v1", "ann@example.com", password(t, "create", "-email", "ann@example.com", "-name", "Ann"))
	ctx := t.Context()
	team := must[apiclient.Team](t)(c.CreateTeamWithResponse(ctx, nil, apiclient.TeamCreate{Name: "Core"}))
	service := must[apiclient.Service](t)(c.CreateServiceWithResponse(ctx, nil, apiclient.ServiceCreate{Name: "Database", TeamId: team.Id}))
	for i := range chats {
		name := "Chat " + chatID(i)
		chat := must[apiclient.ChatChannel](t)(c.CreateChatChannelWithResponse(ctx, nil, apiclient.ChatChannelCreate{Provider: apiclient.ChatChannelCreateProviderTelegram, ExternalChatId: chatID(i), Title: name}))
		policy := must[apiclient.EscalationPolicy](t)(c.CreateEscalationPolicyWithResponse(ctx, nil, apiclient.EscalationPolicyCreate{Name: name, TeamId: team.Id, Steps: []apiclient.EscalationStep{
			{TargetType: apiclient.EscalationStepTargetTypeChatChannel, TargetId: chat.Id, WaitMinutes: 60},
		}}))
		integration := must[apiclient.Integration](t)(c.CreateIntegrationWithResponse(ctx, nil, apiclient.IntegrationCreate{Name: name, SourceType: "generic", ServiceId: service.Id, EscalationPolicyId: policy.Id}))
		in.tokens = append(in.tokens, must[apiclient.NewIntegrationToken](t)(c.CreateIntegrationTokenWithResponse(ctx, integration.Id, apiclient.IntegrationTokenCreate{})).Token)
	}
	return in
}

// psql reads from the database of an installation that has one.
func psql(t *testing.T, query string) string {
	t.Helper()
	return docker(t, "exec", "--no-TTY", "postgres", "psql", "--username=excubitor", "--tuples-only", "--no-align", "--command="+query)
}

// send sends an alert to a server, or to the proxy.
func (in installation) send(t *testing.T, server string, alert int) error {
	t.Helper()
	token := in.tokens[alert%chats]
	_, err := call(t.Context(), http.MethodPost, server+"/v1/ingest/generic/"+token, map[string]string{"title": fmt.Sprintf("Alert %05d", alert)})
	if err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), token, "<token>"))
	}
	return nil
}

// place names an alert and its chat.
func place(alert int) string { return fmt.Sprintf("Alert %05d to %s", alert, chatID(alert%chats)) }

func placeOf(m message) string {
	_, title, _ := strings.Cut(m.text, "Alert ")
	return "Alert " + title[:min(5, len(title))] + " to " + m.chat
}

// sent counts the messages of each alert, by place, and those of each replica.
func (in installation) sent(t *testing.T) (alerts, replicas map[string]int) {
	t.Helper()
	alerts, replicas = map[string]int{}, map[string]int{}
	for _, m := range in.fake.messages(t, "sendMessage") {
		alerts[placeOf(m)]++
		replicas[m.from]++
	}
	return alerts, replicas
}

// check waits until the servers have nothing left to do. Then each alert below
// count has to be one message to its chat, and nothing else was sent. It
// returns the number of events that the groups have together.
func (in installation) check(t *testing.T, count int) (events int) {
	t.Helper()
	// When every event is processed and every message is sent, nothing is left
	// that could send one more. The next step is an hour away.
	want := fmt.Sprintf("0|%d|%d", count, count)
	state := ""
	waitUntil(t, "every message is sent", 3*time.Minute, func() bool {
		state = in.psql(t, `SELECT (SELECT count(*) FROM alert_event WHERE processed_at IS NULL),
			count(*), count(*) FILTER (WHERE status = 'sent') FROM notification`)
		return state == want || t.Failed()
	})
	sent, replicas := in.sent(t)
	for i := range count {
		key := place(i)
		if sent[key] != 1 {
			t.Errorf("%s: %d messages, want 1", key, sent[key])
		}
		delete(sent, key)
	}
	if len(sent) != 0 {
		t.Errorf("messages that nobody expects: %v", sent)
	}
	t.Logf("messages by replica: %v", replicas)
	if len(replicas) != 2 {
		t.Errorf("%d replicas have sent messages, want 2", len(replicas))
	}
	groups, sum, _ := strings.Cut(in.psql(t, "SELECT count(*), sum(event_count) FROM alert_group"), "|")
	if groups != strconv.Itoa(count) {
		t.Errorf("%s groups, want %d", groups, count)
	}
	events, err := strconv.Atoi(sum)
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestTwoReplicas(t *testing.T) {
	if os.Getenv("EXCUBITOR_SMOKE") != "replicas" {
		t.Skip("run it with: make replicas")
	}
	in := setUp(t, docker(t, "port", "--index", "1", "server", "8082"), psql)
	const alerts = 1000
	if !t.Run("each page is sent once", func(t *testing.T) { testStorm(t, in, alerts) }) {
		return // the next test counts on it
	}
	t.Run("a rolling restart loses nothing", func(t *testing.T) { testRollingRestart(t, in, alerts) })
}

// The test of EXC-410: each of 1,000 alerts comes to both replicas at once, as
// from a pair of monitoring servers, and each is one message to its chat.
func testStorm(t *testing.T, in installation, alerts int) {
	var servers []string // the ingest listener of each replica
	for _, index := range []string{"1", "2"} {
		servers = append(servers, "http://"+docker(t, "port", "--index", index, "server", "8080"))
	}
	began := system.Now()
	numbers := make(chan int)
	var senders sync.WaitGroup
	for range 20 {
		senders.Go(func() {
			for i := range numbers {
				var both sync.WaitGroup
				for _, server := range servers {
					both.Go(func() {
						if err := in.send(t, server, i); err != nil {
							t.Error(err)
						}
					})
				}
				both.Wait()
			}
		})
	}
	for i := range alerts {
		numbers <- i
	}
	close(numbers)
	senders.Wait()
	t.Logf("%6.2f s: %d events are accepted", system.Now().Sub(began).Seconds(), 2*alerts)
	if events := in.check(t, alerts); events != 2*alerts {
		t.Errorf("%d events in the groups, want %d", events, 2*alerts)
	}
}

// The test of EXC-412: under load, one replica after the other stops and
// starts again. The proxy in front gives no error, and each alert is still one
// message. The alerts before first are those of the test before.
func testRollingRestart(t *testing.T, in installation, first int) {
	const (
		every  = 20 * time.Millisecond // 50 new alerts a second
		copies = 4                     // 200 requests a second
		drain  = 25 * time.Second      // app.DrainLimit
	)
	// A slow provider, so that a replica has to stop in the middle of a send.
	if _, err := call(t.Context(), http.MethodPost, in.fake.url+"/_control/faults", map[string]int{"times": 1000, "delay_ms": 300}); err != nil {
		t.Fatal(err)
	}
	proxy := "http://" + docker(t, "port", "proxy", "8080")
	last := first
	var requests sync.WaitGroup
	restarted := make(chan struct{})
	loaded := make(chan struct{})
	go func() {
		defer close(loaded)
		for {
			select {
			case <-restarted:
				return
			default:
			}
			alert := last
			last++
			for range copies {
				requests.Go(func() {
					if err := in.send(t, proxy, alert); err != nil {
						t.Error(err)
					}
				})
			}
			_ = system.Sleep(t.Context(), every)
		}
	}()
	func() {
		defer func() { close(restarted); <-loaded; requests.Wait() }()
		for _, id := range strings.Fields(docker(t, "ps", "--quiet", "server")) {
			_ = system.Sleep(t.Context(), 2*time.Second) // under load
			began := system.Now()
			run(t, "stop", id)
			took := system.Now().Sub(began)
			t.Logf("%6.2f s: a replica has stopped", took.Seconds())
			if code := run(t, "inspect", "--format={{.State.ExitCode}}", id); code != "0" || took > drain {
				t.Errorf("the replica stopped after %v with exit code %s, want 0 within %v", took, code, drain)
			}
			_ = system.Sleep(t.Context(), 2*time.Second) // the other one has all the load
			run(t, "start", id)
			waitUntil(t, "the replica is healthy again", time.Minute, func() bool {
				return run(t, "inspect", "--format={{.State.Health.Status}}", id) == "healthy"
			})
		}
		_ = system.Sleep(t.Context(), 2*time.Second)
	}()
	t.Logf("%d alerts in %d requests during the restarts", last-first, copies*(last-first))
	// More events are no mistake: the proxy sends a request again when a
	// replica goes away in the middle of it.
	if events, want := in.check(t, last), 2*first+copies*(last-first); events < want {
		t.Errorf("%d events in the groups, want at least %d", events, want)
	}
}
