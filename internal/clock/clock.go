// SPDX-License-Identifier: Apache-2.0

// Package clock is the only place that reads the time or waits. Business
// code receives a Clock, so a test can move time forward without waiting
// (ADR-0012, backlog task EXC-116).
package clock

import (
	"context"
	"sync"
	"time"
)

// Clock is the only way business code learns the time or waits.
type Clock interface {
	// Sync reads the time source once and returns the reading. Loops call
	// it at the start of every tick.
	Sync(ctx context.Context) (time.Time, error)
	// Now returns the last reading, carried forward by the monotonic clock
	// of the process. It never calls the time source.
	Now() time.Time
	// Sleep waits for d, or returns the context's error if ctx ends first.
	Sleep(ctx context.Context, d time.Duration) error
	// NewTicker returns a Ticker that fires every d. It panics if d is not
	// positive, like time.NewTicker.
	NewTicker(d time.Duration) Ticker
}

// Ticker delivers ticks until it is stopped. Like time.Ticker, it drops
// ticks for a slow receiver.
type Ticker interface {
	C() <-chan time.Time
	Stop()
}

// Source reads the authoritative time, for example the PostgreSQL clock.
type Source func(ctx context.Context) (time.Time, error)

// PostgresQuery is the only statement that reads the clock of the database.
// Every other query receives the time as an argument.
const PostgresQuery = "SELECT clock_timestamp()"

// Real is a Clock that follows a Source.
type Real struct {
	source Source

	mu      sync.RWMutex
	reading time.Time // last value of the source, in UTC
	local   time.Time // process time at which the reading was valid
}

// New returns a clock that follows source. It reads the source once, so
// that Now is correct from the first call.
func New(ctx context.Context, source Source) (*Real, error) {
	c := &Real{source: source}
	if _, err := c.Sync(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// NewSystem returns a clock that follows the wall clock of the machine. It
// is for command-line tools that run without a database; the roles of the
// server use New with a source that reads PostgreSQL.
func NewSystem() *Real {
	now := time.Now()
	return &Real{
		source:  func(context.Context) (time.Time, error) { return time.Now(), nil },
		reading: now.UTC(),
		local:   now,
	}
}

// Sync implements Clock. The reading is placed at the midpoint of the round
// trip to the source. If the source fails, the previous reading stays.
func (c *Real) Sync(ctx context.Context) (time.Time, error) {
	before := time.Now()
	reading, err := c.source(ctx)
	if err != nil {
		return time.Time{}, err
	}
	reading = reading.UTC()
	local := before.Add(time.Since(before) / 2)

	c.mu.Lock()
	defer c.mu.Unlock()
	c.reading, c.local = reading, local
	return reading, nil
}

// Now implements Clock.
func (c *Real) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.reading.Add(time.Since(c.local))
}

// Sleep implements Clock.
func (c *Real) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// NewTicker implements Clock.
func (c *Real) NewTicker(d time.Duration) Ticker {
	return realTicker{time.NewTicker(d)}
}

type realTicker struct{ t *time.Ticker }

func (t realTicker) C() <-chan time.Time { return t.t.C }
func (t realTicker) Stop()               { t.t.Stop() }
