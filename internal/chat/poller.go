// SPDX-License-Identifier: Apache-2.0

// Package chat acts on what people send to the bot (ADR-0018).
package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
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

	// leaseTime bounds how long updates wait when a process disappears or
	// loses the database. The reader extends the lease all the time, also
	// while it waits for Telegram.
	leaseTime     = 6 * time.Second
	renewInterval = 2 * time.Second

	// leaseTimeout bounds one statement about the lease.
	leaseTimeout = 3 * time.Second
)

var errLeaseLost = errors.New("the lease for chat updates is lost")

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
	Handle func(ctx context.Context, tx *store.Store, u telegram.Update) (after func(context.Context) error, err error)
	// Held hears whether this process has the lease. It may be nil.
	Held func(held bool)

	reader store.ChatReader
	again  chan struct{}
}

// Run works until ctx ends.
func (p *Poller) Run(ctx context.Context) error {
	p.start()
	defer func() {
		p.report(false)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), leaseTimeout)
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

func (p *Poller) report(held bool) {
	if p.Held != nil {
		p.Held(held)
	}
}

func (p *Poller) tick(ctx context.Context, now time.Time) error {
	next, held, err := p.claim(ctx, now)
	p.report(held)
	if err != nil || !held {
		return err
	}
	holding, stop := p.hold(ctx, now)
	defer stop()
	updates, err := p.Source.Updates(holding, next)
	if errors.Is(context.Cause(holding), errLeaseLost) {
		return errLeaseLost // what has arrived is for the next reader
	}
	if err != nil {
		_ = p.Clock.Sleep(holding, failurePause)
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

// claim finishes also when ctx ends, so that it cannot take effect after Run
// has given the lease back.
func (p *Poller) claim(ctx context.Context, now time.Time) (next int64, held bool, err error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), leaseTimeout)
	defer cancel()
	return p.Store.ClaimChatUpdates(ctx, p.reader, now, now.Add(leaseTime))
}

// hold extends the lease, claimed at now, until stop is called. The context
// ends with errLeaseLost before another process can have the lease.
func (p *Poller) hold(ctx context.Context, now time.Time) (holding context.Context, stop func()) {
	holding, cancel := context.WithCancelCause(ctx)
	lost := func() {
		p.report(false)
		cancel(errLeaseLost)
	}
	var mu sync.Mutex
	expires := now.Add(leaseTime)
	extend := func() {
		// As in claim. But a lease that is lost need not be waited for.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), leaseTimeout)
		defer cancel()
		defer context.AfterFunc(holding, func() {
			if errors.Is(context.Cause(holding), errLeaseLost) {
				cancel()
			}
		})()
		now := p.Clock.Now()
		held, err := p.Store.ExtendChatUpdates(ctx, p.reader, now.Add(leaseTime))
		switch {
		case err != nil: // the next try may work
		case !held:
			lost()
		default:
			mu.Lock()
			defer mu.Unlock()
			expires = now.Add(leaseTime)
		}
	}
	var running sync.WaitGroup
	running.Go(func() {
		for p.Clock.Sleep(holding, renewInterval) == nil {
			extend()
		}
	})
	running.Go(func() {
		for {
			mu.Lock()
			left := expires.Sub(p.Clock.Now())
			mu.Unlock()
			if left <= 0 {
				lost()
				return
			}
			if p.Clock.Sleep(holding, left) != nil {
				return
			}
		}
	})
	return holding, func() { cancel(nil); running.Wait() }
}

// handle returns false if this process is not the reader any more.
func (p *Poller) handle(ctx context.Context, update telegram.Update) (bool, error) {
	var after func(context.Context) error
	now := p.Clock.Now()
	accepted, err := p.Store.AcceptChatUpdate(ctx, p.reader, update.ID, now, now.Add(leaseTime), func(tx *store.Store) (err error) {
		after, err = p.Handle(ctx, tx, update)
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
