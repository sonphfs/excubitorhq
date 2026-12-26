// SPDX-License-Identifier: Apache-2.0

package telegram

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
)

const token = "1:made-up"

func setup(t *testing.T) (*faketelegram.Server, *Channel) {
	t.Helper()
	fake := faketelegram.New(clock.NewSystem())
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, New(server.URL+"/", token, outbound.Policy{Loopback: true})
}

func TestSend(t *testing.T) {
	fake, channel := setup(t)
	id, err := channel.Send(t.Context(), notify.Message{Recipient: "42", Content: notify.Plain("<b>Disk</b> & more")})
	if err != nil || id != "1" {
		t.Fatalf("id %q, error %v", id, err)
	}
	got := fake.Requests()
	var body map[string]any
	if len(got) != 1 || got[0].Token != token || json.Unmarshal(got[0].Body, &body) != nil {
		t.Fatalf("requests = %+v", got)
	}
	if body["chat_id"] != "42" || body["text"] != "&lt;b&gt;Disk&lt;/b&gt; &amp; more" || body["parse_mode"] != "HTML" {
		t.Errorf("body = %v", body)
	}
}

func TestErrorsSayHowToGoOn(t *testing.T) {
	for _, tt := range []struct {
		fault     faketelegram.Fault
		permanent bool
		wait      time.Duration
		outcome   notify.Outcome
	}{
		{faketelegram.Fault{Status: 429, RetryAfterSeconds: 7}, false, 7 * time.Second, notify.RateLimited},
		{faketelegram.Fault{Status: 502}, false, 0, notify.TemporaryFailure},
		{faketelegram.Fault{Status: 401}, false, 0, notify.TemporaryFailure},
		{faketelegram.Fault{Status: 400}, true, 0, notify.PermanentFailure},
		{faketelegram.Fault{Status: 403}, true, 0, notify.PermanentFailure},
	} {
		fake, channel := setup(t)
		fake.Inject(tt.fault)
		_, err := channel.Send(t.Context(), notify.Message{Recipient: "42", Content: notify.Plain("x")})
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
	fake.Inject(faketelegram.Fault{NoAnswer: true})
	slow.client.Timeout = 50 * time.Millisecond

	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/stolen", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(elsewhere.Close)

	for name, channel := range map[string]*Channel{
		"timeout":        slow,
		"nobody listens": New("http://127.0.0.1:1", token, outbound.Policy{Loopback: true}),
		"bad address":    New("http://bad host", token, outbound.Policy{Loopback: true}),
		"redirect":       New(elsewhere.URL, token, outbound.Policy{Loopback: true}),
	} {
		_, err := channel.Send(t.Context(), notify.Message{Recipient: "42", Content: notify.Plain("x")})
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
			t.Errorf("%s: outcome %s", name, notify.OutcomeOf(err))
		}
	}
}

// AC-N17-01 and AC-N17-02 for Telegram: people see a hostile text as it is,
// in the places where it belongs, and Telegram makes nothing out of it.
func TestHostilePayloads(t *testing.T) {
	fake, channel := setup(t)
	if len(notifytest.Hostile) != 30 {
		t.Errorf("%d hostile texts, want 30", len(notifytest.Hostile))
	}
	for _, text := range notifytest.Hostile {
		content := notifytest.HostileContent(text)
		if _, err := channel.Send(t.Context(), notify.Message{Recipient: "42", Content: content}); err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		requests := fake.Requests()
		shown := requests[len(requests)-1].Shown
		if want := content.Fit(maxText, func(notify.Content) int { return 0 }).Text(); shown.Text != want {
			t.Errorf("%q: people see\n%s\nwant\n%s", text, shown.Text, want)
		}
		if lines := strings.Split(shown.Text, "\n"); len(lines) != 6 || lines[5] != "Alert group: g1" {
			t.Errorf("%q: the lines are %q", text, lines)
		}
		var types []string
		for _, e := range shown.Entities {
			types = append(types, e.Type)
		}
		if got := strings.Join(types, " "); got != "bold code code code" {
			t.Errorf("%q: Telegram shows %+v", text, shown.Entities)
		}
	}
}

func TestLongMessagesAreCut(t *testing.T) {
	fire := strings.Repeat("🔥", 600) // two UTF-16 units each
	labels := map[string]string{}
	for i := range 20 {
		labels[fmt.Sprint(i, fire)] = fire
	}
	got := render(notify.Content{Head: "FIRING", Title: fire, Labels: notify.Labels(labels)})
	if n := len(utf16.Encode([]rune(got))); n > maxText+200 || n < maxText-400 {
		t.Errorf("%d UTF-16 units, want about %d", n, maxText)
	}
	if !strings.HasSuffix(got, "</code>, and 12 more") {
		t.Errorf("the end is %q", got[len(got)-40:])
	}
}

// AC-B6-10.
func TestTheContractOfAChannel(t *testing.T) {
	notifytest.Contract(t, func(t *testing.T) notifytest.Provider {
		t.Helper()
		fake, channel := setup(t)
		return notifytest.Provider{
			Channel: channel, Recipient: "42", Secret: token,
			Delivered: func() (all []notifytest.Delivered) {
				for _, request := range fake.Requests() {
					var body struct {
						ChatID string `json:"chat_id"`
					}
					if request.Status != http.StatusOK {
						continue
					}
					if err := json.Unmarshal(request.Body, &body); err != nil {
						t.Error(err)
					}
					all = append(all, notifytest.Delivered{Recipient: body.ChatID, Text: request.Shown.Text})
				}
				return all
			},
			Fail: func(f notifytest.Failure) {
				fake.Inject(map[notifytest.Failure]faketelegram.Fault{
					notifytest.Unavailable: {Status: http.StatusBadGateway},
					notifytest.Refused:     {Status: http.StatusForbidden},
					notifytest.Throttled:   {Status: http.StatusTooManyRequests, RetryAfterSeconds: int(notifytest.ThrottledFor.Seconds())},
					notifytest.Silent:      {NoAnswer: true},
				}[f])
			},
		}
	})
}

// Telegram allows 20 messages a minute in a group.
func TestPace(t *testing.T) {
	for _, group := range []string{"-100123", "@channel"} {
		if p := Pace(group); p.Burst+int(time.Minute/p.Every) != 20 {
			t.Errorf("%s: %+v", group, p)
		}
	}
	if p := Pace("42"); p != (notify.Pace{Every: time.Second, Burst: 10}) {
		t.Errorf("a person: %+v", p)
	}
}
