// SPDX-License-Identifier: Apache-2.0

package store

import (
	"crypto/sha256"
	"sync"
	"time"
)

// maxBodies limits the memory: an entry takes about 200 bytes.
const maxBodies = 10_000

type bodyKey struct {
	organizationID, integrationID string
	day                           time.Time // in UTC: a row points only into its own partition
	hash                          [sha256.Size]byte
}

type bodyRow struct {
	id         int64
	receivedAt time.Time
}

// bodies remembers which rows of alert_event hold a payload, so that the same
// payload is not stored again (ADR-0010). It may forget, and it may be wrong
// after a failover of the database: the query checks that the row exists.
type bodies struct {
	mu   sync.Mutex
	rows map[bodyKey]bodyRow
}

func bodyKeyOf(organizationID string, e NewEvent, hash [sha256.Size]byte) bodyKey {
	return bodyKey{organizationID, e.IntegrationID, dayOf(e.ReceivedAt), hash}
}

func dayOf(at time.Time) time.Time { return at.UTC().Truncate(24 * time.Hour) }

func (b *bodies) get(key bodyKey) bodyRow {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rows[key]
}

func (b *bodies) put(key bodyKey, row bodyRow) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.rows) >= maxBodies {
		b.rows = nil // costs one more copy of each payload that still repeats
	}
	if b.rows == nil {
		b.rows = map[bodyKey]bodyRow{}
	}
	b.rows[key] = row
}
