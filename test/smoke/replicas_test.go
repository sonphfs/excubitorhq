// SPDX-License-Identifier: Apache-2.0

package smoke

import (
	"fmt"
	"net/http"
	"os"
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
	servers []string // the address of the ingest listener of each replica
	fake    telegram
	tokens  []string // of the integration that pages the chat with this index
}

func chatID(i int) string { return fmt.Sprint(5000 + i) }

func setUp(t *testing.T) installation {
	t.Helper()
	in := installation{fake: telegram{"http://" + docker(t, "port", "fake-telegram", "8081")}}
	for _, index := range []string{"1", "2"} {
		in.servers = append(in.servers, "http://"+docker(t, "port", "--index", index, "server", "8080"))
	}
	api := "http://" + docker(t, "port", "--index", "1", "server", "8082") + "/v1"
	c, _ := signIn(t, api, "ann@example.com", password(t, "create", "-email", "ann@example.com", "-name", "Ann"))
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

// psql reads from the database of the installation.
func psql(t *testing.T, query string) string {
	t.Helper()
	return docker(t, "exec", "--no-TTY", "postgres", "psql", "--username=excubitor", "--tuples-only", "--no-align", "--command="+query)
}

// The test of EXC-410: each of 1,000 alerts comes to both replicas at once, as
// from a pair of monitoring servers, and each is one message to its chat.
func TestTwoReplicasSendEachPageOnce(t *testing.T) {
	if os.Getenv("EXCUBITOR_SMOKE") != "replicas" {
		t.Skip("run it with: make replicas")
	}
	const alerts = 1000
	in := setUp(t)

	began := system.Now()
	numbers := make(chan int)
	var senders sync.WaitGroup
	for range 20 {
		senders.Go(func() {
			for i := range numbers {
				var both sync.WaitGroup
				for _, server := range in.servers {
					both.Go(func() {
						body := map[string]string{"title": fmt.Sprintf("Alert %04d", i)}
						request := fmt.Sprintf("%s/v1/ingest/generic/%s", server, in.tokens[i%chats])
						if _, err := call(t.Context(), http.MethodPost, request, body); err != nil {
							t.Error(strings.ReplaceAll(err.Error(), in.tokens[i%chats], "<token>"))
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

	// When every event is processed and every message is sent, nothing is left
	// that could send one more. The next step is an hour away.
	want := fmt.Sprintf("0|%d|%d", alerts, alerts)
	state := ""
	waitUntil(t, "every message is sent", 2*time.Minute, func() bool {
		state = psql(t, `SELECT (SELECT count(*) FROM alert_event WHERE processed_at IS NULL),
			count(*), count(*) FILTER (WHERE status = 'sent') FROM notification`)
		return state == want || t.Failed()
	})
	if got := psql(t, "SELECT count(*), sum(event_count) FROM alert_group"); got != fmt.Sprintf("%d|%d", alerts, 2*alerts) {
		t.Errorf("groups and events: %s, want %d of 2 events", got, alerts)
	}

	sent := map[string]int{} // by title and chat
	replicas := map[string]int{}
	for _, m := range in.fake.messages(t, "sendMessage") {
		_, title, _ := strings.Cut(m.text, "Alert ")
		sent["Alert "+title[:min(4, len(title))]+" to "+m.chat]++
		replicas[m.from]++
	}
	for i := range alerts {
		key := fmt.Sprintf("Alert %04d to %s", i, chatID(i%chats))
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
}
