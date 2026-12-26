// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// WebhookPath is where the server takes updates from Telegram.
const WebhookPath = "/telegram/webhook"

const (
	maxUpdate     = 1 << 20 // bytes; Telegram sends a few thousand
	handleTime    = 20 * time.Second
	registerPause = 5 * time.Second
	refusedPause  = time.Minute // after an answer that will not change soon
)

// Webhook takes the updates that Telegram delivers, in place of a Poller.
// Any number of processes can run one. Each update is handled once.
type Webhook struct {
	Bot interface {
		SetWebhook(ctx context.Context, address, secret string) error
	}
	Address        string // the public address of WebhookPath
	Secret         string // Telegram sends it with every update
	Store          *store.Store
	Clock          clock.Clock
	Logger         *slog.Logger
	OrganizationID string
	BotID          string
	Handle         func(ctx context.Context, tx *store.Store, u telegram.Update) (after func(context.Context) error, err error) // as in Poller

	mu sync.Mutex // Handle runs for one update at a time
}

// Run tells Telegram where to deliver updates, and tries until that works.
// It returns when ctx ends.
func (h *Webhook) Run(ctx context.Context) error {
	for {
		err := h.Bot.SetWebhook(ctx, h.Address, h.Secret)
		if err == nil {
			h.Logger.Info("Telegram delivers updates to the webhook")
			<-ctx.Done()
			return ctx.Err()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		pause := registerPause
		advice := notify.Advice(err)
		if advice.Permanent {
			pause = refusedPause
		}
		pause = max(pause, advice.RetryAfter)
		h.Logger.Error("the webhook is not registered, retrying", "error", advice.Reason, "retry_in_seconds", pause.Seconds())
		if err := h.Clock.Sleep(ctx, pause); err != nil {
			return err
		}
	}
}

// ServeHTTP answers 200 when the update is stored or was before. After
// anything else Telegram delivers it again.
func (h *Webhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Hashes have the same length, so the time tells nothing about the secret.
	got, want := sha256.Sum256([]byte(r.Header.Get("X-Telegram-Bot-Api-Secret-Token"))), sha256.Sum256([]byte(h.Secret))
	if h.Secret == "" || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		http.Error(w, "wrong secret token", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpdate))
	if err != nil {
		http.Error(w, "the update cannot be read", http.StatusBadRequest)
		return
	}
	update, err := telegram.ReadUpdate(body)
	if err != nil {
		http.Error(w, "this is not an update", http.StatusBadRequest)
		return
	}

	// What has begun is finished, even if Telegram hangs up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), handleTime)
	defer cancel()
	after, err := h.accept(ctx, update)
	if err != nil {
		h.Logger.Error("a chat update was not handled; Telegram delivers it again", "error", err.Error())
		http.Error(w, "try again", http.StatusServiceUnavailable)
		return
	}
	// Telegram need not wait for the answer to the person.
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush() // then it waits after all
	if after != nil {
		if err := after(ctx); err != nil {
			h.Logger.Warn("a chat update got no answer", "error", err.Error())
		}
	}
}

func (h *Webhook) accept(ctx context.Context, update telegram.Update) (after func(context.Context) error, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	reader := store.ChatReader{OrganizationID: h.OrganizationID, Provider: "telegram", BotID: h.BotID}
	accepted, err := h.Store.AcceptDeliveredUpdate(ctx, reader, update.ID, h.Clock.Now(), func(tx *store.Store) (err error) {
		after, err = h.Handle(ctx, tx, update)
		return err
	})
	if err != nil || !accepted {
		return nil, err
	}
	return after, nil
}
