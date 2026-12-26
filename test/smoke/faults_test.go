// SPDX-License-Identifier: Apache-2.0

package smoke

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// fault is something that breaks, and what may happen then.
type fault struct {
	name       string
	begin, end func(t *testing.T)
	// atMost is how long the source may be without a 202. While the database
	// is down that is the fault itself and some time to come back.
	atMost time.Duration
	// page is how long a page may take, from the 202 or from the end of the
	// fault if that is later.
	page time.Duration
	// twice is how many messages may come twice: those that a server was
	// sending when it lost the database. Each server sends ten at once.
	twice int
	// took says whether the fault was there at all.
	took func(l load, failed int) bool
}

const faultLasts = 20 * time.Second

func faults(in installation, link string) []fault {
	telegram := func(answer map[string]any) (begin, end func(t *testing.T)) {
		return func(t *testing.T) { t.Helper(); in.fake.fail(t, answer) }, in.fake.recover
	}
	compose := func(args ...string) func(t *testing.T) {
		return func(t *testing.T) { t.Helper(); docker(t, args...) }
	}
	down := faultLasts + 25*time.Second
	refused := func(l load, _ int) bool { return l.refused > 0 }
	failed := func(_ load, failed int) bool { return failed > 0 }
	refuse, accept := telegram(map[string]any{"status": http.StatusInternalServerError})
	limit, unlimit := telegram(map[string]any{"status": http.StatusTooManyRequests, "retry_after_seconds": 3})
	hang, answer := telegram(map[string]any{"no_answer": true})
	return []fault{
		{name: "PostgreSQL is down", begin: compose("kill", "postgres"), end: compose("start", "postgres"), atMost: down, page: 90 * time.Second, twice: 20, took: refused},
		{name: "PostgreSQL answers 500 ms later", begin: func(t *testing.T) {
			t.Helper()
			control(t, http.MethodPost, link, map[string]any{"name": "slow", "type": "latency", "attributes": map[string]int{"latency": 500}})
		}, end: func(t *testing.T) {
			t.Helper()
			control(t, http.MethodDelete, link+"/slow", nil)
		}, atMost: 10 * time.Second, page: 30 * time.Second, took: func(l load, _ int) bool {
			slices.Sort(l.answers) // more than half of them come during the fault
			return l.answers[len(l.answers)/2] >= 500*time.Millisecond
		}},
		{name: "the disk of PostgreSQL is full", begin: compose("exec", "--no-TTY", "disk", "sh", "-c", "cat /dev/zero > /disk/filler 2>/dev/null; true"), end: func(t *testing.T) {
			t.Helper()
			docker(t, "exec", "--no-TTY", "disk", "rm", "/disk/filler")
			docker(t, "start", "postgres") // if it has given up
		}, atMost: down, page: 90 * time.Second, twice: 20, took: refused},
		{name: "Telegram answers 500", begin: refuse, end: accept, atMost: 5 * time.Second, page: time.Minute, took: failed},
		{name: "Telegram answers 429", begin: limit, end: unlimit, atMost: 5 * time.Second, page: time.Minute, took: failed},
		{name: "Telegram hangs", begin: hang, end: answer, atMost: 5 * time.Second, page: time.Minute, took: failed},
	}
}

// The test of EXC-391: under a steady load, the database or Telegram fails for
// 20 seconds. No alert with a 202 may be lost, hardly any message may come
// twice, and soon after the fault every page is there.
func TestFaults(t *testing.T) {
	if os.Getenv("EXCUBITOR_SMOKE") != "faults" {
		t.Skip("run it with: make faults")
	}
	in := setUp(t, docker(t, "port", "--index", "1", "server", "8082"), psql)
	last, twice := 0, 0
	for _, f := range faults(in, "http://"+docker(t, "port", "link", "8474")+"/proxies/postgres/toxics") {
		ok := t.Run(f.name, func(t *testing.T) {
			before := in.fake.failures(t)
			var over time.Time
			l := in.underLoad(t, last, 10, func() {
				f.begin(t)
				_ = system.Sleep(t.Context(), faultLasts)
				f.end(t)
				over = system.Now()
			})
			last = l.next
			if !f.took(l, in.fake.failures(t)-before) {
				t.Error("nobody has noticed the fault, so this proves nothing")
			}
			twice += in.nothingLost(t, last, twice+f.twice) - twice
			if l.gap > f.atMost {
				t.Errorf("no alert was accepted for %v, want at most %v", l.gap, f.atMost)
			}
			p99, longest := in.waits(t, l, over)
			t.Logf("%6.2f s: the longest time without a 202, with %d refused requests", l.gap.Seconds(), l.refused)
			t.Logf("%6.2f s: the longest wait for a page after the fault, p99 %.2f s", longest.Seconds(), p99.Seconds())
			if longest > f.page {
				t.Errorf("a page came %v after the fault, want at most %v", longest, f.page)
			}
		})
		if !ok {
			return
		}
	}
	t.Run("a long outage is reported without the database", func(t *testing.T) { testBreakGlass(t, in) })
}

// AC-N13-01 and 02: without PostgreSQL the source is told to come back, and
// people hear that paging is down, and later that it works again.
func testBreakGlass(t *testing.T, in installation) {
	const chat = "42" // of faults.yaml
	docker(t, "kill", "postgres")
	_ = system.Sleep(t.Context(), time.Second)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+docker(t, "port", "--index", "1", "server", "8080")+"/v1/ingest/generic/"+in.tokens[0], strings.NewReader(`{"title": "Nobody hears this"}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal("no answer without PostgreSQL")
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusServiceUnavailable || response.Header.Get("Retry-After") != "5" {
		t.Errorf("without PostgreSQL the answer is %d with Retry-After %q, want 503 and 5", response.StatusCode, response.Header.Get("Retry-After"))
	}
	waitUntil(t, "somebody hears that paging is down", 90*time.Second, func() bool { return len(in.fake.to(t, chat, "Paging is down")) > 0 })
	docker(t, "start", "postgres")
	waitUntil(t, "somebody hears that it works again", time.Minute, func() bool { return len(in.fake.to(t, chat, "Paging works again")) > 0 })
}

// waits returns how long the pages took, from the 202 or from a moment if
// that is later.
func (in installation) waits(t *testing.T, l load, from time.Time) (p99, longest time.Duration) {
	t.Helper()
	first := map[string]time.Time{}
	for _, m := range in.fake.messages(t, "sendMessage") {
		if where := placeOf(m); first[where].IsZero() {
			first[where] = m.at
		}
	}
	var waits []time.Duration
	for alert, accepted := range l.accepted {
		if accepted.Before(from) {
			accepted = from
		}
		waits = append(waits, max(0, first[place(alert)].Sub(accepted)))
	}
	slices.Sort(waits)
	return waits[len(waits)*99/100], waits[len(waits)-1]
}
