// SPDX-License-Identifier: Apache-2.0

package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/apptest"
	"github.com/sonphfs/excubitorhq/internal/chat"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/slack"
	"github.com/sonphfs/excubitorhq/internal/notify/slack/fakeslack"
	"github.com/sonphfs/excubitorhq/internal/platform/db/dbtest"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const signingSecret = "made-up-signing-secret"

// slackScene is a server in HTTP mode that has paged U5.
func slackScene(t *testing.T) (*onSlack, *stage, *chat.Slack) {
	t.Helper()
	o, _ := newSlack(t).(*onSlack)
	s := &stage{app: o, provider: "slack", Cluster: apptest.NewWithChannels(t, map[string]notify.Channel{"slack": o.api})}
	s.users = s.EscalateOn(t, "slack", 0, "U5")
	s.Alert(t, "Disk is full")
	for range 3 {
		s.Tick(t, time.Second)
	}
	logger := slog.New(slog.NewTextHandler(t.Output(), nil))
	return o, s, &chat.Slack{API: o.api, Bot: chat.Bot{OrganizationID: org, Clock: s.Clock, Logger: logger}, Store: s.Store, Clock: s.Clock, Logger: logger, SigningSecret: signingSecret}
}

// post returns once the server has done everything.
func post(t *testing.T, h http.Handler, a fakeslack.Action, secret string, age time.Duration) *httptest.ResponseRecorder {
	t.Helper()
	r, err := a.Signed(t.Context(), "http://127.0.0.1"+chat.SlackPath, secret, clock.NewSystem().Now().Add(-age))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// AC-B6-12: what Slack has not signed in the last 5 minutes changes nothing.
func TestSlackOverHTTP(t *testing.T) {
	t.Parallel()
	o, s, h := slackScene(t)
	m := s.page(t)
	message, _ := m.raw.(fakeslack.Message)
	ack := o.fake.Press("U5", message, m.data(t, "Ack"))
	for name, w := range map[string]*httptest.ResponseRecorder{
		"another secret": post(t, h, ack, "other", 0),
		"an old request": post(t, h, ack, signingSecret, 6*time.Minute),
	} {
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, w.Code)
		}
	}
	if got := s.status(t, m); got.Status != "firing" {
		t.Fatalf("the alert is %+v", got)
	}

	if w := post(t, h, ack, signingSecret, 0); w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Errorf("status %d, body %q", w.Code, w.Body)
	}
	if got := s.status(t, m); got.Status != "acknowledged" || got.AcknowledgedBy != s.users[0] {
		t.Errorf("the alert is %+v", got)
	}
	if got := o.fake.Calls("chat.postEphemeral"); len(got) != 1 || got[0].Shown.Text != "Acknowledged." {
		t.Errorf("answers %+v", got)
	}

	w := post(t, h, fakeslack.Command("U9", "x", ""), signingSecret, 0)
	var reply struct{ Type, Text string }
	if err := json.Unmarshal([]byte(strings.Replace(w.Body.String(), "response_type", "type", 1)), &reply); err != nil {
		t.Fatal(err)
	}
	if w.Header().Get("Content-Type") != "application/json" || reply.Type != "ephemeral" ||
		reply.Text != "Get a one-time code from your Excubitor account and send /excubitor link followed by the code." {
		t.Errorf("the answer is %s", w.Body)
	}

	for body, want := range map[string]int{"payload=%7B": http.StatusBadRequest, strings.Repeat("a", 1<<20+1): http.StatusBadRequest, "ssl_check=1": http.StatusOK} {
		r := httptest.NewRequest(http.MethodPost, chat.SlackPath, strings.NewReader(body))
		fakeslack.Sign(r.Header, body, signingSecret, clock.NewSystem().Now())
		w := httptest.NewRecorder()
		if h.ServeHTTP(w, r); w.Code != want {
			t.Errorf("%.20s: status %d, want %d", body, w.Code, want)
		}
	}
}

// Slack does not send a request again, so the person has to do that.
func TestSlackLearnsAboutAFailure(t *testing.T) {
	t.Parallel()
	const failed = "The action failed and nothing was changed. Try again."
	o, s, h := slackScene(t)
	m := s.page(t)
	message, _ := m.raw.(fakeslack.Message)
	press, command := o.fake.Press("U5", message, m.data(t, "Ack")), fakeslack.Command("U5", "x", "unlink")
	pool := dbtest.Pool(t)
	pool.Close()
	for name, breakIt := range map[string]func(*chat.Slack){
		"no database": func(h *chat.Slack) { h.Store = store.New(pool) },
		"a panic":     func(h *chat.Slack) { h.Bot.Clock = nil },
	} {
		h := &chat.Slack{API: h.API, Bot: h.Bot, Store: h.Store, Clock: h.Clock, Logger: h.Logger, SigningSecret: h.SigningSecret}
		breakIt(h)
		before := len(o.fake.Calls("chat.postEphemeral"))
		if w := post(t, h, command, signingSecret, 0); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), failed) {
			t.Errorf("%s: status %d, answer %s", name, w.Code, w.Body)
		}
		if w := post(t, h, press, signingSecret, 0); w.Code != http.StatusOK {
			t.Errorf("%s: status %d", name, w.Code)
		}
		if got := o.fake.Calls("chat.postEphemeral"); len(got) != before+1 || got[before].Shown.Text != failed {
			t.Errorf("%s: answers %+v", name, got)
		}
	}
	if got := s.status(t, m); got.Status != "firing" {
		t.Errorf("the alert is %+v", got)
	}
}

type listener struct {
	*slack.Channel
	listen func(ctx context.Context, connected func(bool, error)) error
}

func (l listener) Listen(ctx context.Context, _ slack.Handler, connected func(bool, error)) error {
	return l.listen(ctx, connected)
}

func TestSlackListensAgainAfterARefusal(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	fake := clock.NewFake(apptest.Start)
	var states []bool
	tries := 0
	h := &chat.Slack{
		Clock: fake, Logger: slog.New(slog.NewTextHandler(t.Output(), nil)), Connected: func(on bool) { states = append(states, on) },
		API: listener{listen: func(_ context.Context, connected func(bool, error)) error {
			if tries++; tries == 1 {
				return errors.New("slack: invalid_auth")
			}
			connected(true, nil)
			connected(false, errors.New("lost"))
			cancel()
			return context.Canceled
		}},
	}
	ended := make(chan error)
	go func() { ended <- h.Run(ctx) }()
	fake.BlockUntil(1)
	fake.Advance(time.Minute)
	if err := <-ended; !errors.Is(err, context.Canceled) || tries != 2 || len(states) != 4 || !states[1] || states[3] {
		t.Errorf("%d tries, states %v, error %v", tries, states, err)
	}
}
