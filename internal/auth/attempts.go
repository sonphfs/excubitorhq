// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"crypto/sha256"
	"strings"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

const (
	maxAttempts   = 5
	attemptPeriod = 15 * time.Minute
	// maxEntries bounds the memory that a flood of names can take.
	maxEntries = 100_000
)

// Attempts limits how often somebody can guess: 5 times in 15 minutes for
// each key. It counts in this process only.
type Attempts struct {
	clock clock.Clock

	mu      sync.Mutex
	entries map[[32]byte]attempts
}

type attempts struct {
	count int
	ends  time.Time
}

// NewAttempts returns a limit that has seen no attempt.
func NewAttempts(c clock.Clock) *Attempts {
	return &Attempts{clock: c, entries: map[[32]byte]attempts{}}
}

// Take counts an attempt before it is checked, so that many at the same time
// do not get past the limit. It returns how long to wait if there were too
// many, and zero if the attempt may go on.
func (a *Attempts) Take(key ...string) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	now, id := a.clock.Now(), hash(key)
	entry := a.entries[id]
	if !entry.ends.After(now) {
		a.makeRoom(now)
		entry = attempts{ends: now.Add(attemptPeriod)}
	}
	if entry.count >= maxAttempts {
		return entry.ends.Sub(now)
	}
	entry.count++
	a.entries[id] = entry
	return 0
}

// Forget starts again from zero, after a success.
func (a *Attempts) Forget(key ...string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.entries, hash(key))
}

func (a *Attempts) makeRoom(now time.Time) {
	if len(a.entries) < maxEntries {
		return
	}
	for id, entry := range a.entries {
		if !entry.ends.After(now) {
			delete(a.entries, id)
		}
	}
	for id := range a.entries { // any one, if all are still in use
		if len(a.entries) < maxEntries {
			return
		}
		delete(a.entries, id)
	}
}

func hash(key []string) [32]byte { return sha256.Sum256([]byte(strings.Join(key, "\x00"))) }
