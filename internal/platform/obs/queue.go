// SPDX-License-Identifier: Apache-2.0

package obs

import (
	"context"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Queue is a table that a role works off.
type Queue int

// The queues of the hot path.
const (
	Inbox  Queue = iota // events that no engine has processed
	Timers              // timers that are due and not executed
	Outbox              // notifications that are not sent
)

// Backlog is what waits in a queue, for all processes together.
type Backlog struct {
	Rows   int64         // that wait
	Taken  int64         // that a process is working on; only the outbox knows them
	Oldest time.Duration // how long the first of them has waited; 0 if there is none
}

// ReadBacklog asks the database.
type ReadBacklog func(ctx context.Context) (Backlog, error)

// backlogTimeout is for one query, so that a slow database does not cost the
// operator the other metrics.
const backlogTimeout = 2 * time.Second

var outboxRows = prometheus.NewDesc("excubitor_outbox_rows", "Notifications that wait to be sent, and those that a process is sending.", []string{"state"}, nil)

var backlogs = map[Queue]struct{ rows, oldest *prometheus.Desc }{
	Outbox: {
		outboxRows,
		prometheus.NewDesc("excubitor_outbox_oldest_pending_age_seconds", "Time since the oldest notification that waits was created; 0 if there is none.", nil, nil),
	},
	Inbox: {
		prometheus.NewDesc("excubitor_inbox_pending_events", "Rows of alert_event that the engine has not processed yet.", nil, nil),
		prometheus.NewDesc("excubitor_inbox_oldest_pending_age_seconds", "Time since the receipt of the oldest event that is not processed; 0 if there is none.", nil, nil),
	},
	Timers: {
		prometheus.NewDesc("excubitor_timer_overdue_rows", "Timers that are due and not executed yet.", nil, nil),
		prometheus.NewDesc("excubitor_timer_oldest_overdue_age_seconds", "Time since the most overdue timer fell due; 0 if none is overdue.", nil, nil),
	},
}

// WatchQueue reports a queue until stop is called. Each scrape reads it anew.
// If that fails, the scrape is without its metrics: an old number would hide
// that nobody knows.
func (m *Metrics) WatchQueue(q Queue, read ReadBacklog) (stop func()) {
	m.queues.set(q, read)
	return func() { m.queues.set(q, nil) }
}

type queueCollector struct {
	mu    sync.Mutex
	reads map[Queue]ReadBacklog
}

func (c *queueCollector) set(q Queue, read ReadBacklog) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads[q] = read
}

func (c *queueCollector) Describe(out chan<- *prometheus.Desc) {
	for _, d := range backlogs {
		out <- d.rows
		out <- d.oldest
	}
}

func (c *queueCollector) Collect(out chan<- prometheus.Metric) {
	for q, d := range backlogs {
		c.mu.Lock()
		read := c.reads[q]
		c.mu.Unlock()
		if read == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), backlogTimeout)
		backlog, err := read(ctx)
		cancel()
		if err != nil {
			continue
		}
		if q == Outbox {
			out <- prometheus.MustNewConstMetric(d.rows, prometheus.GaugeValue, float64(backlog.Rows), "pending")
			out <- prometheus.MustNewConstMetric(d.rows, prometheus.GaugeValue, float64(backlog.Taken), "sending")
		} else {
			out <- prometheus.MustNewConstMetric(d.rows, prometheus.GaugeValue, float64(backlog.Rows))
		}
		out <- prometheus.MustNewConstMetric(d.oldest, prometheus.GaugeValue, seconds(backlog.Oldest))
	}
}
