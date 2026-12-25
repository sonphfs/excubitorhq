// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

func TestAttempts(t *testing.T) {
	t.Parallel()
	c := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	a := NewAttempts(c)
	var passed atomic.Int32
	var all sync.WaitGroup
	for range 50 {
		all.Go(func() {
			if a.Take("10.0.0.1", "ann") == 0 {
				passed.Add(1)
			}
		})
	}
	all.Wait()
	if passed.Load() != 5 {
		t.Errorf("%d of 50 attempts at the same time passed, want 5", passed.Load())
	}
	if a.Take("10.0.0.1", "bob") != 0 || a.Take("10.0.0.2", "ann") != 0 || a.Take("10.0.0.1ann") != 0 {
		t.Error("somebody else was refused")
	}
	c.Advance(10 * time.Minute)
	if wait := a.Take("10.0.0.1", "ann"); wait != 5*time.Minute {
		t.Errorf("wait %v, want the rest of the 15 minutes: refused attempts do not count", wait)
	}
	c.Advance(5 * time.Minute)
	for range 3 {
		for range 5 {
			if a.Take("10.0.0.1", "ann") != 0 {
				t.Fatal("refused after the wait, or after a success")
			}
		}
		a.Forget("10.0.0.1", "ann")
	}
}

func TestAttemptsTakeLimitedMemory(t *testing.T) {
	t.Parallel()
	c := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	a := NewAttempts(c)
	for i := range maxEntries + 10 {
		a.Take(strconv.Itoa(i))
	}
	if len(a.entries) != maxEntries {
		t.Errorf("%d entries, want %d", len(a.entries), maxEntries)
	}
	c.Advance(attemptPeriod)
	if a.Take("new"); len(a.entries) != 1 {
		t.Errorf("%d entries after the period, want 1", len(a.entries))
	}
}
