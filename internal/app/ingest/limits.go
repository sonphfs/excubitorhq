// SPDX-License-Identifier: Apache-2.0

package ingest

import (
	"crypto/sha256"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/platform/clientip"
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
	addresses    *buckets
	integrations *buckets

	warnProxy sync.Once

	mu    sync.Mutex
	known map[[sha256.Size]byte]string // the integration of a token that was valid
}

// NewLimits lets each integration send rate requests a second.
func NewLimits(rate int, proxies clientip.Proxies, logger *slog.Logger) *Limits {
	return &Limits{
		proxies: proxies, logger: logger,
		addresses: newBuckets(addressRate), integrations: newBuckets(float64(rate)),
		known: map[[sha256.Size]byte]string{},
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
