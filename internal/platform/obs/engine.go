// SPDX-License-Identifier: Apache-2.0

package obs

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// EventResult is what became of an event of the inbox. The values are those
// of alert_event.outcome.
type EventResult string

// The values of the label result of excubitor_inbox_events_processed_total.
const (
	EventApplied    EventResult = "applied"
	EventUnmappable EventResult = "unmappable"
)

// TimerKind is the kind of a timer, as in alert_group_timer.kind.
type TimerKind string

// The kinds of timers that the engine executes.
const (
	TimerEscalationStep        TimerKind = "escalation_step"
	TimerSnoozeExpiry          TimerKind = "snooze_expiry"
	TimerAcknowledgementExpiry TimerKind = "acknowledgement_expiry"
	TimerHoldEnd               TimerKind = "hold_end"
)

// EngineMetrics counts what the role engine does. A nil one counts nothing.
type EngineMetrics struct {
	events   *prometheus.CounterVec
	delay    prometheus.Histogram
	scan     prometheus.Histogram
	fired    *prometheus.CounterVec
	lateness *prometheus.HistogramVec
	created  *prometheus.CounterVec
}

// Engine returns the metrics of the role engine. They exist from the first
// call on, so a process without that role has none.
func (m *Metrics) Engine() *EngineMetrics {
	m.engineOnce.Do(func() {
		m.engine = &EngineMetrics{
			events: prometheus.NewCounterVec(prometheus.CounterOpts{
				Name: "excubitor_inbox_events_processed_total",
				Help: "Rows of alert_event that the engine has finished, by what became of them.",
			}, []string{"result"}),
			delay: prometheus.NewHistogram(prometheus.HistogramOpts{
				Name:    "excubitor_inbox_processing_delay_seconds",
				Help:    "Time from the receipt of an event to the end of the transaction that processed it.",
				Buckets: hotPathBuckets,
			}),
			scan: prometheus.NewHistogram(prometheus.HistogramOpts{
				Name:    "excubitor_timer_scan_duration_seconds",
				Help:    "Time from the start of a scan of alert_group_timer to the end of the last timer that it executed.",
				Buckets: latenessBuckets,
			}),
			fired: prometheus.NewCounterVec(prometheus.CounterOpts{
				Name: "excubitor_timer_fired_total",
				Help: "Timers executed, by kind.",
			}, []string{"kind"}),
			lateness: prometheus.NewHistogramVec(prometheus.HistogramOpts{
				Name:    "excubitor_timer_lateness_seconds",
				Help:    "Time from the moment a timer fell due to the start of the scan that executed it.",
				Buckets: latenessBuckets,
			}, []string{"kind"}),
		}
		m.engine.created = prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "excubitor_outbox_notifications_created_total",
			Help: "Notifications that the engine has created, by channel.",
		}, []string{"channel"})
		for _, channel := range channels {
			m.engine.created.WithLabelValues(string(channel))
		}
		for _, result := range []EventResult{EventApplied, EventUnmappable} {
			m.engine.events.WithLabelValues(string(result))
		}
		for _, kind := range []TimerKind{TimerEscalationStep, TimerSnoozeExpiry, TimerAcknowledgementExpiry, TimerHoldEnd} {
			m.engine.fired.WithLabelValues(string(kind))
			m.engine.lateness.WithLabelValues(string(kind))
		}
		m.registry.MustRegister(m.engine.events, m.engine.delay, m.engine.scan, m.engine.fired, m.engine.lateness, m.engine.created)
	})
	return m.engine
}

// EventProcessed records an event whose transaction has ended.
func (m *EngineMetrics) EventProcessed(result EventResult, delay time.Duration) {
	if m == nil {
		return
	}
	m.events.WithLabelValues(string(result)).Inc()
	m.delay.Observe(seconds(delay))
}

// TimersScanned records one scan with the work that it found.
func (m *EngineMetrics) TimersScanned(took time.Duration) {
	if m != nil {
		m.scan.Observe(seconds(took))
	}
}

// TimerExecuted records a timer that was executed so late.
func (m *EngineMetrics) TimerExecuted(kind TimerKind, late time.Duration) {
	if m == nil {
		return
	}
	m.fired.WithLabelValues(string(kind)).Inc()
	m.lateness.WithLabelValues(string(kind)).Observe(seconds(late))
}

// NotificationsCreated records what a transaction has added to the outbox.
func (m *EngineMetrics) NotificationsCreated(channel Channel, count int) {
	if m != nil {
		m.created.WithLabelValues(string(channel)).Add(float64(count))
	}
}

// seconds is never negative: a clock that was set back must not make a sum
// smaller.
func seconds(d time.Duration) float64 { return max(d, 0).Seconds() }
