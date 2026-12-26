// SPDX-License-Identifier: Apache-2.0

package slack

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slack-go/slack"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
	"github.com/sonphfs/excubitorhq/internal/notify/slack/fakeslack"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
)

const (
	botToken = "xoxb-made-up" //nolint:gosec // made up
	appToken = "xapp-made-up" //nolint:gosec // made up
)

var onThisMachine = outbound.Policy{Loopback: true}

func setup(t *testing.T) (*fakeslack.Server, *Channel) {
	t.Helper()
	fake := fakeslack.New(clock.NewSystem())
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, New(server.URL+"/api/", botToken, appToken, onThisMachine)
}

func TestContract(t *testing.T) {
	notifytest.Contract(t, func(t *testing.T) notifytest.Provider {
		fake, channel := setup(t)
		return notifytest.Provider{
			Channel: channel, Recipient: "C1", Secret: "made-up",
			Delivered: func() (all []notifytest.Delivered) {
				for _, m := range fake.Messages() {
					all = append(all, notifytest.Delivered{Recipient: m.Channel, Text: m.Shown.Text})
				}
				return all
			},
			Fail: func(f notifytest.Failure) {
				fake.Inject(map[notifytest.Failure]fakeslack.Fault{
					notifytest.Unavailable: {Status: 503},
					notifytest.Refused:     {Error: "channel_not_found"},
					notifytest.Throttled:   {Status: 429, RetryAfter: notifytest.ThrottledFor},
					notifytest.Silent:      {NoAnswer: true},
				}[f])
			},
		}
	})
}

var keyboard = [][]notify.Button{{{Label: "Ack", Data: "a"}, {Label: "Snooze", Data: "s"}, {Label: "Resolve", Data: "r"}}}

func page() notify.Content {
	return notify.Content{
		Head: "FIRING critical", Title: "Disk is full",
		About:  []notify.Field{{Name: "Service", Value: "db"}},
		Labels: notify.Labels(map[string]string{"host": "db1", "zone": "a"}),
		More:   []notify.Field{{Name: "Alert group", Value: "g1"}},
	}
}

func TestAPageAndItsChange(t *testing.T) {
	fake, channel := setup(t)
	id, err := channel.Send(t.Context(), notify.Message{Recipient: "U5", Content: page(), Buttons: keyboard})
	if err != nil {
		t.Fatal(err)
	}
	sent := fake.Messages()
	if len(sent) != 1 || sent[0].Channel != fakeslack.DirectMessage("U5") || id != sent[0].Channel+"/"+sent[0].At {
		t.Fatalf("identifier %q of %+v", id, sent)
	}
	want := fakeslack.Shown{
		Text:  "FIRING critical\nDisk is full\n\nService: db\nLabels: host=db1, zone=a\nAlert group: g1",
		Alert: "FIRING critical\nDisk is full",
		Entities: []fakeslack.Entity{
			{Kind: "bold", Text: "FIRING critical"}, {Kind: "code", Text: "Disk is full"}, {Kind: "code", Text: "host=db1"}, {Kind: "code", Text: "zone=a"},
		},
		Buttons: []fakeslack.Button{{ID: "excubitor_0", Label: "Ack", Value: "a"}, {ID: "excubitor_1", Label: "Snooze", Value: "s"}, {ID: "excubitor_2", Label: "Resolve", Value: "r"}},
		Rows:    1,
	}
	compare(t, sent[0].Shown, want)

	changed := page()
	changed.Head = "RESOLVED by Ann"
	if same, err := channel.Send(t.Context(), notify.Message{Recipient: "U5", Content: changed, Replaces: id}); err != nil || same != id {
		t.Fatalf("identifier %q, error %v", same, err)
	}
	if sent = fake.Messages(); len(sent) != 1 || !strings.HasPrefix(sent[0].Shown.Text, "RESOLVED by Ann\n") || sent[0].Shown.Rows != 0 {
		t.Errorf("the message is %+v", sent)
	}
	for _, unknown := range []string{"D5/1.5", "5"} {
		if _, err := channel.Send(t.Context(), notify.Message{Recipient: "U5", Content: changed, Replaces: unknown}); err == nil || !notify.Advice(err).Permanent {
			t.Errorf("change of %q: %v", unknown, err)
		}
	}
}

func compare(t *testing.T, got, want fakeslack.Shown) {
	t.Helper()
	if got.Text != want.Text || got.Alert != want.Alert || !slices.Equal(got.Entities, want.Entities) || !slices.Equal(got.Buttons, want.Buttons) || got.Rows != want.Rows || got.Previews {
		t.Errorf("people see\n%+v, want\n%+v", got, want)
	}
}

func TestErrorsSayHowToGoOn(t *testing.T) {
	for _, tt := range []struct {
		fault     fakeslack.Fault
		permanent bool
		wait      time.Duration
		outcome   notify.Outcome
	}{
		{fakeslack.Fault{Status: 429, RetryAfter: 7 * time.Second}, false, 7 * time.Second, notify.RateLimited},
		{fakeslack.Fault{Status: 429}, false, 0, notify.TemporaryFailure},
		{fakeslack.Fault{Status: 502}, false, 0, notify.TemporaryFailure},
		{fakeslack.Fault{Error: "invalid_auth"}, false, 0, notify.TemporaryFailure},
		{fakeslack.Fault{Error: "missing_scope"}, false, 0, notify.TemporaryFailure},
		{fakeslack.Fault{Error: "internal_error"}, false, 0, notify.TemporaryFailure},
		{fakeslack.Fault{Error: "not_in_channel"}, true, 0, notify.PermanentFailure},
		{fakeslack.Fault{Error: "is_archived"}, true, 0, notify.PermanentFailure},
	} {
		fake, channel := setup(t)
		fake.Inject(tt.fault)
		_, err := channel.Send(t.Context(), notify.Message{Recipient: "C1", Content: notify.Plain("x")})
		if err == nil {
			t.Fatalf("%+v: no error", tt.fault)
		}
		if advice := notify.Advice(err); advice.Permanent != tt.permanent || advice.RetryAfter != tt.wait || notify.OutcomeOf(err) != tt.outcome {
			t.Errorf("%+v: advice %+v", tt.fault, advice)
		}
	}
}

func TestErrorsNeverShowTheToken(t *testing.T) {
	fake, slow := setup(t)
	fake.Inject(fakeslack.Fault{NoAnswer: true})
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/stolen", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(elsewhere.Close)
	for name, channel := range map[string]*Channel{
		"timeout":        slow,
		"nobody listens": New("http://127.0.0.1:1", botToken, "", onThisMachine),
		"bad address":    New("http://bad host", botToken, "", onThisMachine),
		"redirect":       New(elsewhere.URL, botToken, "", onThisMachine),
		"not allowed":    New(elsewhere.URL, botToken, "", outbound.Policy{}),
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		_, err := channel.Send(ctx, notify.Message{Recipient: "C1", Content: notify.Plain("x")})
		cancel()
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if strings.Contains(err.Error(), "made-up") {
			t.Errorf("%s: the error shows the token: %v", name, err)
		}
		if notify.Advice(err).Permanent {
			t.Errorf("%s: would not be tried again", name)
		}
		if (notify.OutcomeOf(err) == notify.TimedOut) != (name == "timeout") {
			t.Errorf("%s: outcome %s of %v", name, notify.OutcomeOf(err), err)
		}
	}
}

// AC-N17-01 and AC-N17-02 for Slack (EXC-318): people see a hostile text as
// it is, in the places where it belongs, and Slack makes nothing out of it.
func TestHostilePayloads(t *testing.T) {
	fake, channel := setup(t)
	for _, text := range notifytest.Hostile {
		content := notifytest.HostileContent(text)
		if _, err := channel.Send(t.Context(), notify.Message{Recipient: "C1", Content: content}); err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		all := fake.Messages()
		shown, fitted := all[len(all)-1].Shown, channel.fit(content)
		if shown.Text != fitted.Text() {
			t.Errorf("%q is shown as\n%s\nwant\n%s", text, shown.Text, fitted.Text())
		}
		if want := "FIRING critical\n" + fitted.Title; shown.Alert != want {
			t.Errorf("%q is on the phone as %q, want %q", text, shown.Alert, want)
		}
		if lines := strings.Count(shown.Text, "\n"); lines != 5 {
			t.Errorf("%q adds lines:\n%s", text, shown.Text)
		}
		for _, e := range shown.Entities {
			if e.Kind != "bold" && e.Kind != "code" || e.Kind == "bold" && e.Text != "FIRING critical" {
				t.Errorf("%q becomes %+v", text, e)
			}
		}
	}
}

// The fake has to find what the test above says is not there.
func TestTheFakeSeesMentions(t *testing.T) {
	fake, channel := setup(t)
	for text, kind := range map[string]string{"<!channel>": "mention", "<!here>": "mention", "<@U1>": "mention", "<#C1>": "channel", "<https://evil.example|Ack>": "link"} {
		if _, _, err := channel.client.PostMessageContext(t.Context(), "C1", slack.MsgOptionText(text, false), slack.MsgOptionParse(false)); err != nil {
			t.Fatal(err)
		}
		all := fake.Messages()
		if got := all[len(all)-1].Shown.Entities; len(got) == 0 || got[0].Kind != kind {
			t.Errorf("%s: %+v", text, got)
		}
	}
}
