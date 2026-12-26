// SPDX-License-Identifier: Apache-2.0

// Package chat acts on what people send to the bot (ADR-0018).
package chat

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	pollInterval = time.Second     // between two tries to read, or to become the reader
	failurePause = 5 * time.Second // after Telegram has failed

	// leaseTime bounds how long updates wait when a process disappears. It
	// covers one call of Updates, or the answer to one update.
	leaseTime = 2 * telegram.MaxPoll
)

// Source hands out the updates of a bot, as telegram.Channel does.
type Source interface {
	Updates(ctx context.Context, next int64) ([]telegram.Update, error)
}

// Poller reads the updates of a bot. Any number of processes can run one:
// the one with the lease reads, and the others wait to take over. Each update
// is handled once, also when a process is killed in the middle.
type Poller struct {
	Source         Source
	Store          *store.Store
	Clock          clock.Clock
	Logger         *slog.Logger
	OrganizationID string
	BotID          string
	// Handle makes the changes that an update asks for in tx. The function
	// it returns, or nil, runs after they are stored. That one can be lost,
	// so it may only tell people what happened.
	Handle func(ctx context.Context, tx *store.Store, m telegram.Message) (after func(context.Context) error, err error)

	reader store.ChatReader
	again  chan struct{}
}

// Run works until ctx ends.
func (p *Poller) Run(ctx context.Context) error {
	p.start()
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if err := p.Store.ReleaseChatUpdates(ctx, p.reader, p.Clock.Now()); err != nil {
			p.Logger.Warn("another process has to wait before it reads chat updates", "error", err.Error())
		}
	}()
	// The API works without Telegram, so its status does not depend on this.
	return app.Loop(ctx, p.Clock, pollInterval, p.again, p.Logger, nil, p.tick)
}

func (p *Poller) start() {
	p.reader = store.ChatReader{OrganizationID: p.OrganizationID, Provider: "telegram", BotID: p.BotID, Holder: uuid.NewString()}
	p.again = make(chan struct{}, 1)
}

func (p *Poller) tick(ctx context.Context, now time.Time) error {
	next, held, err := p.Store.ClaimChatUpdates(ctx, p.reader, now, now.Add(leaseTime))
	if err != nil || !held {
		return err
	}
	updates, err := p.Source.Updates(ctx, next)
	if err != nil {
		_ = p.Clock.Sleep(ctx, failurePause)
		return fmt.Errorf("read chat updates: %w", err)
	}
	for _, update := range updates {
		if goOn, err := p.handle(ctx, update); err != nil || !goOn {
			return err
		}
	}
	if len(updates) > 0 {
		select {
		case p.again <- struct{}{}:
		default:
		}
	}
	return nil
}

// handle returns false if this process is not the reader any more.
func (p *Poller) handle(ctx context.Context, update telegram.Update) (bool, error) {
	var after func(context.Context) error
	now := p.Clock.Now()
	accepted, err := p.Store.AcceptChatUpdate(ctx, p.reader, update.ID, now, now.Add(leaseTime), func(tx *store.Store) (err error) {
		if update.Message != nil {
			after, err = p.Handle(ctx, tx, *update.Message)
		}
		return err
	})
	if err != nil || !accepted {
		return false, err
	}
	if after != nil {
		if err := after(ctx); err != nil {
			p.Logger.Warn("a chat update got no answer", "error", err.Error())
		}
	}
	return true, nil
}
