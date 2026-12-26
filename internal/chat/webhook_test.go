// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const hookSecret = "made-up-secret-of-a-webhook-0123"

func newWebhook(t *testing.T, s *store.Store, c clock.Clock, r *record) *Webhook {
	t.Helper()
	return &Webhook{Secret: hookSecret, Store: s, Clock: c, Logger: slog.New(slog.NewTextHandler(t.Output(), nil)), OrganizationID: store.Default.OrganizationID, BotID: telegram.BotID(token), Handle: r.handle}
}

func post(h http.Handler, secret, body string) (status int) {
	request := httptest.NewRequest(http.MethodPost, WebhookPath, strings.NewReader(body))
	if secret != "" {
		request.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	}
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	return response.Code
}

func message(id int) string {
	return fmt.Sprintf(`{"update_id":%d,"message":{"from":{"id":5},"chat":{"type":"private"},"text":"%d"}}`, id, id)
}

func TestOnlyTelegramReachesTheWebhook(t *testing.T) {
	t.Parallel()
	var got record
	h := newWebhook(t, newStore(t), clock.NewFake(start), &got)
	for _, secret := range []string{"", "x", hookSecret + "x", hookSecret[1:]} {
		if status := post(h, secret, message(1)); status != http.StatusUnauthorized {
			t.Errorf("secret %q: status %d, want 401", secret, status)
		}
	}
	for name, body := range map[string]string{"no JSON": "hello", "no text": "", "too large": strings.Repeat(" ", maxUpdate) + message(1)} {
		if status := post(h, hookSecret, body); status != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, status)
		}
	}
	h.Secret = ""
	if status := post(h, "", message(1)); status != http.StatusUnauthorized {
		t.Errorf("a webhook without a secret: status %d, want 401", status)
	}
	if len(got.all()) != 0 {
		t.Errorf("handled %q", got.all())
	}
}

// Telegram delivers an update again if it gets no answer, and two replicas
// can have the same one at the same time.
func TestTheWebhookHandlesEachUpdateOnce(t *testing.T) {
	t.Parallel()
	s, c := newStore(t), clock.NewFake(start)
	var got record
	// Number 9 was read before the webhook was turned on.
	poller := newPoller(t, s, c, source(func(int64) ([]telegram.Update, error) { return updates(9), nil }), &got)
	if err := poller.tick(t.Context(), start); err != nil {
		t.Fatal(err)
	}
	replicas := []*Webhook{newWebhook(t, s, c, &got), newWebhook(t, s, c, &got)}
	var wg sync.WaitGroup
	for _, id := range []int{12, 10, 11, 9} { // in any order
		for i := range 6 {
			wg.Go(func() {
				if status := post(replicas[i%2], hookSecret, message(id)); status != http.StatusOK {
					t.Errorf("update %d: status %d", id, status)
				}
			})
		}
	}
	wg.Wait()
	texts := got.all()
	if slices.Sort(texts); !slices.Equal(texts, []string{"10", "11", "12", "9"}) {
		t.Errorf("handled %q", texts)
	}

	// After a quiet week Telegram can count from a lower number.
	c.Advance(8 * 24 * time.Hour)
	for _, id := range []int{20, 9, 10} { // 20 makes the server forget the old ones
		post(replicas[0], hookSecret, message(id))
	}
	if texts := got.all(); len(texts) != 7 {
		t.Errorf("after a quiet week: handled %q", texts)
	}
}

func TestAWebhookThatFailsIsCalledAgain(t *testing.T) {
	t.Parallel()
	var got record
	h := newWebhook(t, newStore(t), clock.NewFake(start), &got)
	broken := errors.New("broken")
	h.Handle = func(context.Context, *store.Store, telegram.Update) (func(context.Context) error, error) {
		return nil, broken
	}
	if status := post(h, hookSecret, message(1)); status != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", status)
	}
	// An answer to the person that does not arrive changes nothing.
	h.Handle = func(ctx context.Context, tx *store.Store, u telegram.Update) (func(context.Context) error, error) {
		_, _ = got.handle(ctx, tx, u)
		return func(context.Context) error { return broken }, nil
	}
	for range 2 {
		if status := post(h, hookSecret, message(1)); status != http.StatusOK {
			t.Errorf("status %d, want 200", status)
		}
	}
	if !slices.Equal(got.all(), []string{"1"}) {
		t.Errorf("handled %q, want it once", got.all())
	}
}

func TestTheWebhookIsRegistered(t *testing.T) {
	t.Parallel()
	fake := faketelegram.New(clock.NewSystem())
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	bot := telegram.New(server.URL, token, outbound.Policy{Loopback: true})
	fake.Inject(faketelegram.Fault{Status: http.StatusBadGateway})
	fake.Inject(faketelegram.Fault{Status: http.StatusBadRequest})
	c := clock.NewFake(start)
	h := newWebhook(t, nil, c, &record{})
	h.Bot, h.Address = bot, "https://pager.example"+WebhookPath
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- h.Run(ctx) }()
	system := clock.NewSystem()
	deadline := system.Now().Add(20 * time.Second)
	for len(fake.Requests()) < 3 {
		if system.Now().After(deadline) {
			t.Fatalf("requests %+v, want three", fake.Requests())
		}
		c.Advance(time.Second)
		_ = system.Sleep(ctx, time.Millisecond)
	}
	if passed := c.Now().Sub(start); passed < registerPause+refusedPause {
		t.Errorf("tried again after %s", passed)
	}
	last := fake.Requests()[2]
	if last.Method != "setWebhook" || last.Status != http.StatusOK || !strings.Contains(string(last.Body), hookSecret) || !strings.Contains(string(last.Body), h.Address) {
		t.Errorf("request %+v", last)
	}
	if _, err := bot.Updates(ctx, 0); err == nil {
		t.Error("Telegram has a webhook and still answers getUpdates")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("Run returned %v", err)
	}
}
