// SPDX-License-Identifier: Apache-2.0

package chat_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/chat"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify/slack/fakeslack"
)

// AC-B6-12: whoever knows the address of the endpoint, but not the signing
// secret, cannot press a button in the name of another person.
func TestOnlySlackReachesTheEndpoint(t *testing.T) {
	t.Parallel()
	o, s, h := slackScene(t)
	m := s.page(t)
	message, _ := m.raw.(fakeslack.Message)
	ack, now := o.fake.Press("U5", message, m.data(t, "Ack")), clock.NewSystem().Now()
	send := func(t *testing.T, serverSecret, added string, sign func(http.Header, string)) int {
		t.Helper()
		signed, err := ack.Signed(t.Context(), "http://127.0.0.1"+chat.SlackPath, signingSecret, now)
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(signed.Body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, chat.SlackPath, strings.NewReader(string(content)+added))
		sign(r.Header, string(content))
		h := &chat.Slack{API: h.API, Bot: h.Bot, Store: h.Store, Clock: h.Clock, Logger: h.Logger, SigningSecret: serverSecret}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	signedAt := func(secret string, age time.Duration) func(http.Header, string) {
		return func(header http.Header, body string) { fakeslack.Sign(header, body, secret, now.Add(-age)) }
	}
	for name, c := range map[string]struct {
		server, added string
		sign          func(http.Header, string)
	}{
		"no signature":   {signingSecret, "", func(http.Header, string) {}},
		"another secret": {signingSecret, "", signedAt("other", 0)},
		"a changed body": {signingSecret, "&x=1", signedAt(signingSecret, 0)},
		"too old":        {signingSecret, "", signedAt(signingSecret, 6*time.Minute)},
		"from later":     {signingSecret, "", signedAt(signingSecret, -6*time.Minute)},
		"an old signature with a new time": {signingSecret, "", func(header http.Header, body string) {
			signedAt(signingSecret, 6*time.Minute)(header, body)
			header.Set("X-Slack-Request-Timestamp", strconv.FormatInt(now.Unix(), 10))
		}},
		"a server without a secret":  {"", "", signedAt("", 0)},
		"no secret and no signature": {"", "", func(http.Header, string) {}},
	} {
		if status := send(t, c.server, c.added, c.sign); status != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, status)
		}
	}
	if got := s.status(t, m); got.Status != "firing" {
		t.Errorf("the alert is %+v", got)
	}
	// The same request is good when Slack has signed it.
	if status := send(t, signingSecret, "", signedAt(signingSecret, 0)); status != http.StatusOK {
		t.Errorf("a signed request: status %d", status)
	}
	if got := s.status(t, m); got.Status != "acknowledged" {
		t.Errorf("after a signed request the alert is %+v", got)
	}
}
