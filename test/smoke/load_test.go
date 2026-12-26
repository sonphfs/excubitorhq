// SPDX-License-Identifier: Apache-2.0

package smoke

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

// load is what an alert source has seen.
type load struct {
	next     int               // the number of the next alert
	gap      time.Duration     // the longest time between two 202
	accepted map[int]time.Time // when each alert got its 202
	answers  []time.Duration   // how long each 202 took
	refused  int               // answers other than 202, or none
}

// underLoad sends new alerts to the proxy, from first on, while it runs
// failure and for 10 seconds more. The source sends an alert again every
// second until it gets a 202, as Alertmanager does. When underLoad returns,
// every alert has got one.
func (in installation) underLoad(t *testing.T, first, perSecond int, failure func()) load {
	t.Helper()
	proxy := "http://" + docker(t, "port", "proxy", "8080")
	l := load{next: first, accepted: map[int]time.Time{}}
	var requests sync.WaitGroup
	var mu sync.Mutex
	latest := system.Now()
	send := func(alert int) {
		for t.Context().Err() == nil {
			began := system.Now()
			err := in.send(t, proxy, alert)
			mu.Lock()
			if err == nil {
				now := system.Now()
				l.gap, latest = max(l.gap, now.Sub(latest)), now
				l.accepted[alert] = now
				l.answers = append(l.answers, now.Sub(began))
				mu.Unlock()
				return
			}
			l.refused++
			mu.Unlock()
			_ = system.Sleep(t.Context(), time.Second)
		}
	}
	over, loaded := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(loaded)
		for {
			select {
			case <-over:
				return
			default:
			}
			alert := l.next
			l.next++
			requests.Go(func() { send(alert) })
			_ = system.Sleep(t.Context(), time.Second/time.Duration(perSecond))
		}
	}()
	func() {
		defer func() { close(over); <-loaded; requests.Wait() }()
		_ = system.Sleep(t.Context(), 3*time.Second)
		failure()
		_ = system.Sleep(t.Context(), 10*time.Second)
	}()
	return l
}

// nothingLost waits until the servers have nothing left to do. Then every
// alert below count has a message, and at most so many messages came twice.
// It returns how many did.
func (in installation) nothingLost(t *testing.T, count, atMostTwice int) (twice int) {
	t.Helper()
	waitUntil(t, "every message is sent", 3*time.Minute, func() bool {
		return in.psql(t, `SELECT (SELECT count(*) FROM alert_event WHERE processed_at IS NULL),
			count(*) FROM notification WHERE status IN ('pending', 'sending')`) == "0|0"
	})
	sent, _ := in.sent(t)
	var lost, again []string
	for alert := range count {
		if sent[place(alert)] == 0 {
			lost = append(lost, place(alert))
		}
		for range sent[place(alert)] - 1 {
			again = append(again, place(alert))
		}
	}
	t.Logf("%d alerts with a 202, %d lost, %d messages twice", count, len(lost), len(again))
	if len(lost) != 0 {
		t.Errorf("lost: %q", lost)
	}
	if len(again) > atMostTwice {
		t.Errorf("more than %d twice: %q", atMostTwice, again)
	}
	return len(again)
}

// control tells a helper of the test what to do.
func control(t *testing.T, method, url string, body any) {
	t.Helper()
	if _, err := call(t.Context(), method, url, body); err != nil {
		t.Fatal(err)
	}
}

func (f telegram) fail(t *testing.T, fault map[string]any) {
	t.Helper()
	fault["times"] = 1000
	control(t, http.MethodPost, f.url+"/_control/faults", fault)
}

func (f telegram) recover(t *testing.T) {
	t.Helper()
	control(t, http.MethodDelete, f.url+"/_control/faults", nil)
}
