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

	partitionMissing, partitionsOverdue prometheus.Gauge
	chatRefused                         *prometheus.CounterVec

	queues       *queueCollector
	ingestOnce   sync.Once
	ingest       *IngestMetrics
	engineOnce   sync.Once
	engine       *EngineMetrics
	notifierOnce sync.Once
	notifier     *NotifierMetrics
}

// The bucket sets of docs/observability.md that are in use.
var (
	fastBuckets     = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1, 2.5, 5}
	hotPathBuckets  = []float64{0.25, 0.5, 1, 2, 5, 10, 15, 30, 60, 90, 120, 300, 600}
	providerBuckets = []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}
	latenessBuckets = []float64{0.1, 0.25, 0.5, 1, 2, 5, 10, 15, 30, 60, 300}
	batchBuckets    = []float64{1, 2, 5, 10, 25, 50, 100, 250, 500}
)

// NewMetrics returns the metrics of a process that has just started.
func NewMetrics() *Metrics {
	m := &Metrics{registry: prometheus.NewRegistry(), pools: &poolCollector{pools: map[string]PoolStat{}}, queues: &queueCollector{reads: map[Queue]ReadBacklog{}}}
	build := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "excubitor_build_info",
		Help: "Always 1; the labels name the running build.",
	}, []string{"version", "go_version"})
	build.WithLabelValues(version.Version, runtime.Version()).Set(1)
	m.partitionMissing = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "excubitor_inbox_partition_missing",
		Help: "1 if alert_event has no partition for tomorrow (UTC). Ingest stops at midnight then.",
	})
	m.partitionsOverdue = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "excubitor_inbox_overdue_partitions",
		Help: "Partitions of alert_event past the retention time that could not be dropped.",
	})
	m.chatRefused = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "excubitor_chat_refused_actions_total",
		Help: "Presses of a button in a chat that changed nothing, because of who pressed it or because the button is unknown.",
	}, []string{"reason"})
	m.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		build, m.pools, m.queues, m.chatRefused)
	return m
}

// SetPartitions reports the partitions of alert_event. The metrics exist from
// the first call on, so a process without the role engine has none.
func (m *Metrics) SetPartitions(tomorrowMissing bool, overdue int) {
	_ = m.registry.Register(m.partitionMissing) // an error means that it is there
	_ = m.registry.Register(m.partitionsOverdue)
	missing := 0.0
	if tomorrowMissing {
		missing = 1
	}
	m.partitionMissing.Set(missing)
	m.partitionsOverdue.Set(float64(overdue))
}

// ChatActionRefused counts a press of a button that changed nothing because
// of who pressed it, or because the button is unknown.
func (m *Metrics) ChatActionRefused(reason string) { m.chatRefused.WithLabelValues(reason).Inc() }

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
