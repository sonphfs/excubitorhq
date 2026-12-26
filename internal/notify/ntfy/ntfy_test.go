// SPDX-License-Identifier: Apache-2.0

package ntfy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
	"github.com/sonphfs/excubitorhq/internal/notify/ntfy/fakentfy"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
)

const (
	token = "tk_made_up"
	topic = "excubitor-ann"
)

func setup(t *testing.T) (*fakentfy.Server, *Channel) {
	t.Helper()
	fake := &fakentfy.Server{Token: token}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, New(server.URL, token, outbound.Policy{Loopback: true})
}

func TestContract(t *testing.T) {
	notifytest.Contract(t, func(t *testing.T) notifytest.Provider {
		fake, channel := setup(t)
		return notifytest.Provider{
			Channel: channel, Recipient: topic, Secret: token,
			Delivered: func() (all []notifytest.Delivered) {
				for _, m := range fake.Messages() {
					all = append(all, notifytest.Delivered{Recipient: m.Topic, Text: m.Shown()})
				}
				return all
			},
			Fail: func(f notifytest.Failure) {
				fake.Inject(map[notifytest.Failure]fakentfy.Fault{
					notifytest.Unavailable: {Status: http.StatusServiceUnavailable},
					notifytest.Refused:     {Status: http.StatusBadRequest},
					notifytest.Throttled:   {Status: http.StatusTooManyRequests, RetryAfter: notifytest.ThrottledFor},
					notifytest.Silent:      {NoAnswer: true},
				}[f])
			},
		}
	})
}

// A page is loud and has one button. Its change afterwards takes its place on
// the phone and makes no sound.
func TestAPageAndItsChange(t *testing.T) {
	fake, channel := setup(t)
	page := notify.Message{Recipient: topic, Content: notify.Content{Head: "FIRING critical", Title: "Disk is full"}, AckURL: "https://excubitor.example/ack/x"}
	id, err := channel.Send(t.Context(), page)
	if err != nil {
		t.Fatal(err)
	}
	again, err := channel.Send(t.Context(), notify.Message{Recipient: topic, Content: notify.Content{Head: "RESOLVED by Ann"}, Replaces: id})
	if err != nil || again != id {
		t.Fatalf("the identifier of the change is %q, not %q; %v", again, id, err)
	}
	got := fake.Messages()
	if m := got[0]; m.Priority != 5 || m.Title != "FIRING critical" || m.Message != "Disk is full" || m.Sequence != "" ||
		len(m.Actions) != 1 || m.Actions[0] != (fakentfy.Action{Action: "view", Label: "Acknowledge", URL: page.AckURL}) {
		t.Errorf("the page is %+v", m)
	}
	if m := got[1]; m.Priority != 2 || m.Shown() != "RESOLVED by Ann" || m.Sequence != id || len(m.Actions) != 0 {
		t.Errorf("the change is %+v", m)
	}
}

func TestErrorsSayHowToGoOn(t *testing.T) {
	for _, tt := range []struct {
		fault   fakentfy.Fault
		wait    time.Duration
		outcome notify.Outcome
	}{
		{fakentfy.Fault{Status: 429, RetryAfter: 7 * time.Second}, 7 * time.Second, notify.RateLimited},
		{fakentfy.Fault{Status: 429}, 5 * time.Second, notify.RateLimited},
		{fakentfy.Fault{Status: 507}, 0, notify.TemporaryFailure},
		{fakentfy.Fault{Status: 401}, 0, notify.TemporaryFailure},
		{fakentfy.Fault{Status: 403}, 0, notify.TemporaryFailure},
		{fakentfy.Fault{Status: 404}, 0, notify.TemporaryFailure},
		{fakentfy.Fault{Status: 400}, 0, notify.PermanentFailure},
		{fakentfy.Fault{Status: 413}, 0, notify.PermanentFailure},
	} {
		fake, channel := setup(t)
		fake.Inject(tt.fault)
		_, err := channel.Send(t.Context(), notify.Message{Recipient: topic, Content: notify.Plain("x")})
		if err == nil || notify.Advice(err).RetryAfter != tt.wait || notify.OutcomeOf(err) != tt.outcome {
			t.Errorf("%+v: %v, %+v", tt.fault, err, notify.Advice(err))
		}
	}
}

func TestErrorsShowNeitherTheTokenNorTheAddress(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) }))
	t.Cleanup(page.Close)
	loopback := outbound.Policy{Loopback: true}
	for name, channel := range map[string]*Channel{
		"nobody listens":     New("http://127.0.0.1:1", token, loopback),
		"bad address":        New("http://bad host", token, loopback),
		"blocked":            New("http://127.0.0.1:1", token, outbound.Policy{}),
		"another web server": New(page.URL, token, loopback),
	} {
		_, err := channel.Send(t.Context(), notify.Message{Recipient: topic, Content: notify.Plain("x")})
		if err == nil || notify.Advice(err).Permanent {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, secret := range []string{token, topic, "127.0.0.1", "bad host"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: the error shows %s: %v", name, secret, err)
			}
		}
	}
}

// AC-N17-01 for ntfy: a hostile text stays a text on its own line, and brings
// no button.
func TestHostilePayloads(t *testing.T) {
	fake, channel := setup(t)
	for i, text := range notifytest.Hostile {
		content := notifytest.HostileContent(text)
		if _, err := channel.Send(t.Context(), notify.Message{Recipient: topic, Content: content}); err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		m := fake.Messages()[i]
		if want := content.Fit(maxText, func(notify.Content) int { return 0 }).Text(); m.Shown() != want {
			t.Errorf("%q: people see\n%s\nwant\n%s", text, m.Shown(), want)
		}
		if m.Title != "FIRING critical" || len(m.Actions) != 0 || strings.Count(m.Message, "\n") != 4 {
			t.Errorf("%q: the message is %+v", text, m)
		}
	}
}
