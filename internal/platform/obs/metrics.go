// SPDX-License-Identifier: Apache-2.0

package obs

import (
	"net/http"
	"runtime"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/sonphfs/excubitorhq/internal/version"
)

// Metrics holds every metric of one process. No other package creates one,
// so that a test can check all names and labels against the conventions.
type Metrics struct {
	registry *prometheus.Registry
	pools    *poolCollector
}

// NewMetrics returns the metrics of a process that has just started.
func NewMetrics() *Metrics {
	m := &Metrics{registry: prometheus.NewRegistry(), pools: &poolCollector{pools: map[string]PoolStat{}}}
	build := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "excubitor_build_info",
		Help: "Always 1; the labels name the running build.",
	}, []string{"version", "go_version"})
	build.WithLabelValues(version.Version, runtime.Version()).Set(1)
	m.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		build, m.pools)
	return m
}

// Handler answers GET /metrics. It belongs on the internal listener only.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// PoolStat returns the idle and the used connections of a pool.
type PoolStat func() (idle, inUse int32)

// WatchPool reports the pool of a role until stop is called.
func (m *Metrics) WatchPool(role string, stat PoolStat) (stop func()) {
	m.pools.set(role, stat)
	return func() { m.pools.set(role, nil) }
}

type poolCollector struct {
	mu    sync.Mutex
	pools map[string]PoolStat
}

var poolConnections = prometheus.NewDesc("excubitor_db_pool_connections",
	"Connections of the pool of each role, by state.", []string{"pool", "state"}, nil)

func (c *poolCollector) set(role string, stat PoolStat) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if stat == nil {
		delete(c.pools, role)
		return
	}
	c.pools[role] = stat
}

func (c *poolCollector) Describe(out chan<- *prometheus.Desc) { out <- poolConnections }

func (c *poolCollector) Collect(out chan<- prometheus.Metric) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for role, stat := range c.pools {
		idle, inUse := stat()
		out <- prometheus.MustNewConstMetric(poolConnections, prometheus.GaugeValue, float64(idle), role, "idle")
		out <- prometheus.MustNewConstMetric(poolConnections, prometheus.GaugeValue, float64(inUse), role, "in_use")
	}
}
