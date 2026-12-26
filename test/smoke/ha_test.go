// SPDX-License-Identifier: Apache-2.0

package smoke

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// The test of EXC-416, for the reference deployment in deploy/ha. While alerts
// come in, the machine of the primary disappears, and later the primary is cut
// off from the other machines. The source sends an alert again until it gets
// a 202, as Alertmanager does.
func TestHA(t *testing.T) {
	if os.Getenv("EXCUBITOR_SMOKE") != "ha" {
		t.Skip("run it with: make ha")
	}
	c := cluster{t}
	c.waitForStandby()
	in := setUp(t, docker(t, "port", "proxy", "8082"), func(t *testing.T, query string) string {
		t.Helper()
		return cluster{t}.psql(cluster{t}.primary(), query)
	})
	last := 0
	for _, failure := range []struct {
		name          string
		begin, repair func(c cluster, primary string)
	}{
		{"the machine of the primary disappears", func(c cluster, primary string) {
			c.run(append([]string{"kill"}, c.machine(primary)...)...)
		}, func(c cluster, primary string) {
			c.run(append([]string{"start"}, c.machine(primary)...)...)
		}},
		// The servers still reach it. It may not accept what the standby,
		// which takes over, does not have.
		{"the primary is cut off", func(c cluster, primary string) {
			c.run("network", "disconnect", c.network(), c.container(primary))
		}, func(c cluster, primary string) {
			c.run("network", "connect", "--alias", primary+".cluster", c.network(), c.container(primary))
		}},
	} {
		ok := t.Run(failure.name, func(t *testing.T) {
			c := cluster{t}
			primary := c.primary()
			first := last
			var gap time.Duration
			last, gap = in.underLoad(t, first, func() {
				failure.begin(c, primary)
				waitUntil(t, "the standby has taken over", 2*time.Minute, func() bool {
					return c.is(other(primary), "primary")
				})
			})
			t.Logf("%6.2f s: the longest time without a 202, in %d alerts", gap.Seconds(), last-first)
			if gap >= 2*time.Minute {
				t.Errorf("no alert was accepted for %v, want less than 2 minutes", gap)
			}
			failure.repair(c, primary)
			c.waitForStandby()
			in.nothingLost(t, last)
		})
		if !ok {
			return
		}
	}
}

// underLoad sends 20 alerts a second, from first on, while it runs failure and
// for 10 seconds more. Every alert has got a 202 when it returns. It returns
// the number of the next alert, and the longest time between two 202.
func (in installation) underLoad(t *testing.T, first int, failure func()) (next int, gap time.Duration) {
	t.Helper()
	const every = 50 * time.Millisecond
	proxy := "http://" + docker(t, "port", "proxy", "8080")
	var requests sync.WaitGroup
	var mu sync.Mutex
	latest := system.Now()
	send := func(alert int) {
		for t.Context().Err() == nil {
			if in.send(t, proxy, alert) == nil {
				mu.Lock()
				defer mu.Unlock()
				now := system.Now()
				gap, latest = max(gap, now.Sub(latest)), now
				return
			}
			_ = system.Sleep(t.Context(), time.Second)
		}
	}
	next = first
	over, loaded := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(loaded)
		for {
			select {
			case <-over:
				return
			default:
			}
			alert := next
			next++
			requests.Go(func() { send(alert) })
			_ = system.Sleep(t.Context(), every)
		}
	}()
	defer func() { close(over); <-loaded; requests.Wait() }()
	_ = system.Sleep(t.Context(), 3*time.Second)
	failure()
	_ = system.Sleep(t.Context(), 10*time.Second)
	return next, gap
}

// nothingLost waits until the servers have nothing left to do. Then every
// alert below count has a message. A message that was on its way during the
// failure may have come twice (ADR-0033): each server sends ten at once.
func (in installation) nothingLost(t *testing.T, count int) {
	t.Helper()
	waitUntil(t, "every message is sent", 3*time.Minute, func() bool {
		return in.psql(t, `SELECT (SELECT count(*) FROM alert_event WHERE processed_at IS NULL),
			count(*) FROM notification WHERE status IN ('pending', 'sending')`) == "0|0"
	})
	sent, _ := in.sent(t)
	var lost, twice []string
	for alert := range count {
		if sent[place(alert)] == 0 {
			lost = append(lost, place(alert))
		}
		for range sent[place(alert)] - 1 {
			twice = append(twice, place(alert))
		}
	}
	t.Logf("%d alerts with a 202, %d lost, %d messages twice", count, len(lost), len(twice))
	if len(lost) != 0 {
		t.Errorf("lost: %q", lost)
	}
	if len(twice) > 20 {
		t.Errorf("twice: %q", twice)
	}
}

// cluster is the two machines with PostgreSQL.
type cluster struct{ t *testing.T }

func other(postgres string) string {
	if postgres == "postgres-1" {
		return "postgres-2"
	}
	return "postgres-1"
}

func (c cluster) run(args ...string) string { c.t.Helper(); return run(c.t, args...) }

func (c cluster) container(service string) string {
	c.t.Helper()
	return docker(c.t, "ps", "--all", "--quiet", service)
}

// machine returns the containers that one machine has in production.
func (c cluster) machine(postgres string) []string {
	c.t.Helper()
	number := strings.TrimPrefix(postgres, "postgres-")
	server := docker(c.t, "ps", "--all", "--format={{.ID}} {{.Name}}", "server")
	for line := range strings.Lines(server) {
		if id, name, _ := strings.Cut(strings.TrimSpace(line), " "); strings.HasSuffix(name, "-"+number) {
			return []string{c.container(postgres), c.container("etcd-" + number), id}
		}
	}
	c.t.Fatalf("no server %s in %q", number, server)
	return nil
}

func (c cluster) network() string { return os.Getenv("COMPOSE_PROJECT_NAME") + "_cluster" }

func (c cluster) psql(postgres, query string) string {
	c.t.Helper()
	return docker(c.t, "exec", "--no-TTY", postgres, "psql", "--username=postgres", "--dbname=excubitor", "--tuples-only", "--no-align", "--command="+query)
}

// is asks Patroni whether a running machine has a role, "primary" or "sync".
func (c cluster) is(postgres, role string) bool {
	c.t.Helper()
	return docker(c.t, "exec", "--no-TTY", postgres, "sh", "-c", "wget --quiet --spider http://127.0.0.1:8008/"+role+" && echo yes || echo no") == "yes"
}

func (c cluster) primary() string {
	c.t.Helper()
	for _, name := range []string{"postgres-1", "postgres-2"} {
		if docker(c.t, "ps", "--quiet", name) != "" && c.is(name, "primary") {
			return name
		}
	}
	c.t.Fatal("no primary")
	return ""
}

// waitForStandby waits until Patroni has recorded that a commit waits for the
// standby. Before that a failover could lose alerts, so Patroni does none.
// PostgreSQL alone says so some seconds too early.
func (c cluster) waitForStandby() {
	c.t.Helper()
	waitUntil(c.t, "the standby is synchronous", 2*time.Minute, func() bool {
		return c.is(other(c.primary()), "sync")
	})
}
