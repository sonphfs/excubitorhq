// SPDX-License-Identifier: Apache-2.0

package slack

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/slack/fakeslack"
)

const signingSecret = "made-up-signing-secret"

// sent puts a page into a channel and returns it as people see it.
func sent(t *testing.T, fake *fakeslack.Server, channel *Channel) fakeslack.Message {
	t.Helper()
	if _, err := channel.Send(t.Context(), notify.Message{Recipient: "C1", Content: page(), Buttons: keyboard}); err != nil {
		t.Fatal(err)
	}
	all := fake.Messages()
	return all[len(all)-1]
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for range 5000 {
		if done() {
			return
		}
		if clock.NewSystem().Sleep(t.Context(), time.Millisecond) != nil {
			break
		}
	}
	t.Fatal(what)
}

// AC-B6-11 needs this way in: Socket Mode works without a public address.
func TestSocketMode(t *testing.T) {
	fake, channel := setup(t)
	var connected atomic.Int32
	got := make(chan Request, 10)
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error)
	go func() {
		ended <- channel.Listen(ctx, func(_ context.Context, r Request) (*Reply, func()) {
			got <- r
			if r.Command == nil {
				return nil, nil
			}
			return NewReply("You said <!channel> " + r.Command.Text), func() { got <- Request{} }
		}, func(on bool, err error) {
			if err != nil {
				t.Log(err)
			}
			if on {
				connected.Add(1)
			}
		})
	}()
	eventually(t, "there is no connection", func() bool { return fake.Connections() == 1 && connected.Load() == 1 })

	message := sent(t, fake, channel)
	answer, err := fake.Deliver(t.Context(), fake.Press("U5", message, "a"))
	if err != nil || answer != nil {
		t.Fatalf("answer %+v, error %v", answer, err)
	}
	press := (<-got).Press
	if press == nil || press.From != "U5" || press.Data != "a" || press.Channel != "C1" {
		t.Fatalf("received %+v", press)
	}

	answer, err = fake.Deliver(t.Context(), fakeslack.Command("U6", "ann", "link 123"))
	if err != nil || answer == nil || answer.Text != "You said <!channel> link 123" || answer.Alert != answer.Text || len(answer.Entities) != 0 {
		t.Errorf("answer %+v, error %v", answer, err)
	}
	if r := <-got; r.Command == nil || *r.Command != (Command{"U6", "ann", "link 123"}) {
		t.Errorf("received %+v", r.Command)
	}

	// A person must not see an error only because nobody cares.
	if _, err := fake.Deliver(t.Context(), fakeslack.Interaction(map[string]any{"type": "shortcut", "user": map[string]any{"id": "U5"}})); err != nil {
		t.Error(err)
	}
	if r := <-got; r.Press != nil || r.Command != nil {
		t.Errorf("received %+v", r)
	}

	fake.Refresh()
	eventually(t, "there is no second connection", func() bool { return connected.Load() == 2 && fake.Connections() == 1 })
	if _, err := fake.Deliver(t.Context(), fake.Press("U5", message, "r")); err != nil {
		t.Error("after a new connection:", err)
	}
	stop()
	if err := <-ended; err == nil {
		t.Error("it ended without an error")
	}
	eventually(t, "the connection stays", func() bool { return fake.Connections() == 0 })
}

func TestAWrongAppTokenEndsSocketMode(t *testing.T) {
	fake, channel := setup(t)
	fake.Inject(fakeslack.Fault{Error: "invalid_auth"})
	var reported error
	err := channel.Listen(t.Context(), nil, func(on bool, err error) { reported = err })
	if err == nil || err.Error() != "slack: invalid_auth" || reported == nil {
		t.Errorf("error %v, reported %v", err, reported)
	}
}

// AC-B6-12: only Slack can send a request, and nobody can send it again
// later.
func TestSignedRequests(t *testing.T) {
	fake, channel := setup(t)
	message := sent(t, fake, channel)
	now := clock.NewSystem().Now()
	press := fake.Press("U5", message, "a")
	read := func(a fakeslack.Action, secret string, at time.Time, change func(http.Header, []byte) []byte) (Request, error) {
		t.Helper()
		r, err := a.Signed(t.Context(), "http://127.0.0.1/", secret, at)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if change != nil {
			body = change(r.Header, body)
		}
		return ReadRequest(r.Header, body, signingSecret)
	}

	for _, at := range []time.Time{now, now.Add(-4 * time.Minute)} {
		r, err := read(press, signingSecret, at, nil)
		if err != nil || r.Press == nil || r.Press.From != "U5" || r.Press.Data != "a" || r.Press.Channel != "C1" {
			t.Errorf("a press of %v: %+v, %v", at, r.Press, err)
		}
	}
	if r, err := read(fakeslack.Command("U5", "ann", "unlink"), signingSecret, now, nil); err != nil || r.Command == nil || *r.Command != (Command{"U5", "ann", "unlink"}) {
		t.Errorf("a command: %+v, %v", r.Command, err)
	}

	for name, tt := range map[string]struct {
		secret string
		at     time.Time
		change func(http.Header, []byte) []byte
	}{
		"another secret": {"other", now, nil},
		"no secret":      {"", now, nil},
		"too old":        {signingSecret, now.Add(-5*time.Minute - 2*time.Second), nil},
		"from later":     {signingSecret, now.Add(5*time.Minute + 5*time.Second), nil},
		"another body":   {signingSecret, now, func(_ http.Header, b []byte) []byte { return append(b, "&x=1"...) }},
		"another time": {signingSecret, now.Add(-time.Hour), func(h http.Header, b []byte) []byte {
			h.Set("X-Slack-Request-Timestamp", "1"+h.Get("X-Slack-Request-Timestamp")[1:9]+"9")
			return b
		}},
		"no signature": {signingSecret, now, func(h http.Header, b []byte) []byte { h.Del("X-Slack-Signature"); return b }},
		"no time":      {signingSecret, now, func(h http.Header, b []byte) []byte { h.Del("X-Slack-Request-Timestamp"); return b }},
		"half a signature": {signingSecret, now, func(h http.Header, b []byte) []byte {
			h.Set("X-Slack-Signature", h.Get("X-Slack-Signature")[:20])
			return b
		}},
	} {
		if r, err := read(press, tt.secret, tt.at, tt.change); !errors.Is(err, ErrSignature) || r.Press != nil {
			t.Errorf("%s: %+v, %v", name, r.Press, err)
		}
	}
	if _, err := ReadRequest(http.Header{}, nil, ""); !errors.Is(err, ErrSignature) {
		t.Errorf("without a secret of our own: %v", err)
	}
}

func TestAnswersAndButtons(t *testing.T) {
	fake, channel := setup(t)
	message := sent(t, fake, channel)
	r, err := fake.Press("U5", message, "s").Signed(t.Context(), "http://127.0.0.1/", signingSecret, clock.NewSystem().Now())
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := ReadRequest(r.Header, body, signingSecret)
	if err != nil || request.Press == nil {
		t.Fatal(request, err)
	}

	if err := channel.Answer(t.Context(), *request.Press, "Snoozed by <!here> *Ann*."); err != nil {
		t.Fatal(err)
	}
	if got := fake.Calls("chat.postEphemeral"); len(got) != 1 || got[0].Form.Get("user") != "U5" || got[0].Form.Get("channel") != "C1" ||
		got[0].Shown.Text != "Snoozed by <!here> *Ann*." || len(got[0].Shown.Entities) != 0 {
		t.Errorf("answers %+v", got)
	}

	// The rest of the message stays as it was.
	choices := [][]notify.Button{{{Label: "30 min", Data: "x"}, {Label: "Back", Data: "y"}}}
	if err := channel.SetButtons(t.Context(), *request.Press, choices); err != nil {
		t.Fatal(err)
	}
	want := message.Shown
	want.Buttons = []fakeslack.Button{{ID: "excubitor_0", Label: "30 min", Value: "x"}, {ID: "excubitor_1", Label: "Back", Value: "y"}}
	compare(t, fake.Messages()[0].Shown, want)
	if err := channel.SetButtons(t.Context(), *request.Press, nil); err != nil {
		t.Fatal(err)
	}
	want.Buttons, want.Rows = nil, 0
	compare(t, fake.Messages()[0].Shown, want)
}

func TestMalformedRequests(t *testing.T) {
	for body, ok := range map[string]bool{
		"payload=%7B": false, "%zz": false, "": true, "payload=%7B%7D": true, "command=%2Fexcubitor": true,
		"payload=" + strings.Repeat("%5B", 20_000):                                                           false,
		`payload={"type":"block_actions","actions":[{"type":"button","action_id":"other_app","value":"a"}]}`: true,
	} {
		header := sign(t, body)
		r, err := ReadRequest(header, []byte(body), signingSecret)
		if (err == nil) != ok || errors.Is(err, ErrSignature) || r.Press != nil {
			t.Errorf("%.40s: %+v, %v", body, r, err)
		}
	}
}

func sign(t *testing.T, body string) http.Header {
	t.Helper()
	header := httptest.NewRequest(http.MethodPost, "/", nil).Header
	fakeslack.Sign(header, body, signingSecret, clock.NewSystem().Now())
	return header
}
