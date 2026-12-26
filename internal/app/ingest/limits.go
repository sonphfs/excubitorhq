// SPDX-License-Identifier: Apache-2.0

package ingest

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/clientip"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	// addressRate is how many requests a second one address may send without
	// a valid token. Those with one count for their integration only, because
	// many sources can share an address.
	addressRate = 100
	// burst is how many seconds of its rate a sender can save up. An outage
	// makes many alerts at once.
	burst = 20
	// maxSenders bounds the memory that a flood of addresses can take.
	maxSenders = 100_000
	// warnAgain is the time between two warnings about the same sender.
	warnAgain = time.Minute
)

// Limits bounds how many requests a sender can make (requirement N15). It
// counts in this process only. A nil one has no limits.
type Limits struct {
	proxies      clientip.Proxies
	logger       *slog.Logger
	dailyBytes   int64 // for each integration; 0 for no quota
	addresses    *buckets
	integrations *buckets

	warnProxy sync.Once

	mu    sync.Mutex
	known map[[sha256.Size]byte]string // the integration of a token that was valid
	told  map[string]quotaState        // by integration
	used  map[usage]int64              // not yet in the database
}

// usage is a day of an integration.
type usage struct {
	organizationID, integrationID string
	day                           time.Time
}

func usageOf(i store.Integration, at time.Time) usage {
	return usage{i.OrganizationID, i.ID, at.UTC().Truncate(24 * time.Hour)}
}

// Usage keeps what integrations have used, for all processes.
type Usage interface {
	AddUsage(ctx context.Context, i store.Integration, at time.Time, bytes int64) error
}

// quotaState is what the log has said about the quota of an integration.
type quotaState struct {
	day     time.Time
	refused bool // and not only a warning before
}

// NewLimits lets each integration send rate requests a second to this process,
// and dailyBytes on a UTC day to all processes together.
func NewLimits(rate int, dailyBytes int64, proxies clientip.Proxies, logger *slog.Logger) *Limits {
	return &Limits{
		proxies: proxies, logger: logger, dailyBytes: dailyBytes,
		addresses: newBuckets(addressRate), integrations: newBuckets(float64(rate)),
		known: map[[sha256.Size]byte]string{}, told: map[string]quotaState{}, used: map[usage]int64{},
	}
}

// before is asked before the token is looked up, and says how long to wait
// if the request must not go on. An integration that is over its limit costs
// no query.
func (l *Limits) before(r *http.Request, token string, now time.Time) (wait time.Duration, ofIntegration bool) {
	if l == nil {
		return 0, false
	}
	l.mu.Lock()
	integration := l.known[sha256.Sum256([]byte(token))]
	l.mu.Unlock()
	if integration != "" {
		if wait := l.ofIntegration(integration, now, false); wait > 0 {
			return wait, true
		}
	}
	if proxy, unknown := l.proxies.Unknown(r); unknown {
		l.warnProxy.Do(func() {
			l.logger.Warn("requests come through a proxy that is not trusted, so all its senders share one limit", "proxy", proxy.String())
		})
	}
	address := clientip.Key(l.proxies.Of(r))
	wait, warn := l.addresses.take(address, now, true)
	if warn {
		l.logger.Warn("requests refused: too many without a valid token", "address", address)
	}
	return wait, false
}

// valid takes back what before has counted, because the token is no guess or
// could not be checked.
func (l *Limits) valid(r *http.Request) {
	if l != nil {
		l.addresses.giveBack(clientip.Key(l.proxies.Of(r)))
	}
}

// after counts a request with a valid token.
func (l *Limits) after(token, integration string, now time.Time) time.Duration {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	if len(l.known) >= maxSenders {
		clear(l.known)
	}
	l.known[sha256.Sum256([]byte(token))] = integration
	l.mu.Unlock()
	return l.ofIntegration(integration, now, true)
}

func (l *Limits) ofIntegration(integration string, now time.Time, count bool) time.Duration {
	wait, warn := l.integrations.take(integration, now, count)
	if warn {
		l.logger.Warn("alerts refused: the integration sends too many requests", "integration_id", integration)
	}
	return wait
}

// overQuota returns how long to wait until a payload of this size fits into
// the quota of the integration, which is until the next day. The log tells it
// once a day, and once more when little is left.
func (l *Limits) overQuota(i store.Integration, size int, now time.Time) time.Duration {
	if l == nil || l.dailyBytes == 0 {
		return 0
	}
	key := usageOf(i, now)
	l.mu.Lock()
	defer l.mu.Unlock()
	used := i.UsedToday + l.used[key] + store.EventBytes(size)
	refused := used > l.dailyBytes
	if used < l.dailyBytes/5*4 {
		return 0
	}
	told := l.told[i.ID]
	news := !told.day.Equal(key.day) || refused && !told.refused
	if news {
		l.told[i.ID] = quotaState{key.day, refused}
	}
	switch logger := l.logger.With("integration_id", i.ID, "used_bytes", used-store.EventBytes(size), "daily_bytes", l.dailyBytes); {
	case !news:
	case refused:
		logger.Error("alerts refused until the next day in UTC: the integration has used up its daily bytes")
	default:
		logger.Warn("the integration has used most of its daily bytes")
	}
	if !refused {
		return 0
	}
	return key.day.AddDate(0, 0, 1).Sub(now)
}

// stored counts an event for the quota of its integration.
func (l *Limits) stored(i store.Integration, size int, at time.Time) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.used[usageOf(i, at)] += store.EventBytes(size)
}

// Save moves what was counted since the last call to the database. Doing this
// for each event would make the events of an integration wait for each other.
// So other processes know it a little later, and a crash loses the count, but
// no event.
func (l *Limits) Save(ctx context.Context, u Usage) error {
	l.mu.Lock()
	unsaved := maps.Clone(l.used)
	l.mu.Unlock()
	for key, bytes := range unsaved {
		if err := u.AddUsage(ctx, store.Integration{OrganizationID: key.organizationID, ID: key.integrationID}, key.day, bytes); err != nil {
			return err
		}
		l.mu.Lock()
		if l.used[key] -= bytes; l.used[key] == 0 {
			delete(l.used, key)
		}
		l.mu.Unlock()
	}
	return nil
}

// buckets is a token bucket for each sender.
type buckets struct {
	rate float64 // a second

	mu      sync.Mutex
	entries map[string]*bucket
}

type bucket struct {
	used   float64
	at     time.Time // when used was right
	warned time.Time
}

func newBuckets(rate float64) *buckets {
	return &buckets{rate: rate, entries: map[string]*bucket{}}
}

// take returns how long a sender has to wait for its next request, and whether
// it is time for a warning. If there is no wait, the request counts, unless
// the caller only asks.
func (b *buckets) take(sender string, now time.Time, count bool) (wait time.Duration, warn bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.entries[sender]
	if e == nil {
		b.makeRoom(now)
		e = &bucket{at: now}
		b.entries[sender] = e
	}
	if wait = b.waitOf(e, now); wait > 0 {
		if warn = now.Sub(e.warned) >= warnAgain; warn {
			e.warned = now
		}
		return wait, warn
	}
	if count {
		e.used++
	}
	return 0, false
}

func (b *buckets) giveBack(sender string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if e := b.entries[sender]; e != nil {
		e.used = max(0, e.used-1)
	}
}

func (b *buckets) waitOf(e *bucket, now time.Time) time.Duration {
	if passed := now.Sub(e.at); passed > 0 { // the time of another request can be a little older
		e.used = max(0, e.used-passed.Seconds()*b.rate)
		e.at = now
	}
	if over := e.used + 1 - b.rate*burst; over > 0 {
		return time.Duration(over / b.rate * float64(time.Second))
	}
	return 0
}

// makeRoom forgets those that have been quiet, and then any others. It frees
// a quarter, so that it does not run for each new sender.
func (b *buckets) makeRoom(now time.Time) {
	if len(b.entries) < maxSenders {
		return
	}
	for sender, e := range b.entries {
		if now.Sub(e.at) > burst*time.Second {
			delete(b.entries, sender)
		}
	}
	for sender := range b.entries {
		if len(b.entries) <= maxSenders*3/4 {
			return
		}
		delete(b.entries, sender)
	}
}
