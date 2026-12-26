// SPDX-License-Identifier: Apache-2.0

package smoke

import (
	"os"
	"strings"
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
			load := in.underLoad(t, first, 20, func() {
				failure.begin(c, primary)
				waitUntil(t, "the standby has taken over", 2*time.Minute, func() bool {
					return c.is(other(primary), "primary")
				})
			})
			last = load.next
			t.Logf("%6.2f s: the longest time without a 202, in %d alerts", load.gap.Seconds(), last-first)
			if load.gap >= 2*time.Minute {
				t.Errorf("no alert was accepted for %v, want less than 2 minutes", load.gap)
			}
			failure.repair(c, primary)
			c.waitForStandby()
			// A message that was on its way during the failure may have come
			// twice (ADR-0033): each server sends ten at once.
			in.nothingLost(t, last, 20)
		})
		if !ok {
			return
		}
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
