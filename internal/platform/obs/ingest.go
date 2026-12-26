// SPDX-License-Identifier: Apache-2.0

package obs

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Source is the kind of an ingest endpoint.
type Source string

// The values of the label source.
const (
	SourceGeneric      Source = "generic"
	SourceAlertmanager Source = "alertmanager"
	SourceGrafana      Source = "grafana"
)

// Rejection is why a request was refused before its payload was stored.
type Rejection string

// The values of the label reason of excubitor_ingest_rejected_total.
const (
	RejectedUnknownPath     Rejection = "unknown_path"
	RejectedWrongMethod     Rejection = "wrong_method"
	RejectedUnauthenticated Rejection = "unauthenticated"
	RejectedAddressRate     Rejection = "address_rate"
	RejectedIntegrationRate Rejection = "integration_rate"
	RejectedQuota           Rejection = "daily_quota"
	RejectedTooLarge        Rejection = "body_too_large"
	RejectedTooSlow         Rejection = "body_timeout"
	RejectedUnreadable      Rejection = "body_unreadable"
	RejectedTooDeep         Rejection = "nested_too_deep"
)

// IngestMetrics counts what the role ingest does. A nil one counts nothing.
type IngestMetrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	rejected *prometheus.CounterVec
	batch    prometheus.Histogram
}

// Ingest returns the metrics of the role ingest. They exist from the first
// call on, so a process without that role has none.
func (m *Metrics) Ingest() *IngestMetrics {
	m.ingestOnce.Do(func() {
		m.ingest = &IngestMetrics{
			requests: prometheus.NewCounterVec(prometheus.CounterOpts{
				Name: "excubitor_ingest_requests_total",
				Help: "Webhook requests answered, by the endpoint and the HTTP status code.",
			}, []string{"source", "code"}),
			duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
				Name:    "excubitor_ingest_request_duration_seconds",
				Help:    "Time from the start of a webhook request to its answer, with the commit of the event and without the wait for the body.",
				Buckets: fastBuckets,
			}, []string{"source"}),
			rejected: prometheus.NewCounterVec(prometheus.CounterOpts{
				Name: "excubitor_ingest_rejected_total",
				Help: "Webhook requests refused before a row was written, because of the request itself.",
			}, []string{"reason"}),
			batch: prometheus.NewHistogram(prometheus.HistogramOpts{
				Name:    "excubitor_ingest_commit_batch_events",
				Help:    "Rows of alert_event written by one commit.",
				Buckets: batchBuckets,
			}),
		}
		for _, reason := range []Rejection{
			RejectedUnknownPath, RejectedWrongMethod, RejectedUnauthenticated, RejectedAddressRate, RejectedIntegrationRate, RejectedQuota, RejectedTooLarge, RejectedTooSlow, RejectedUnreadable, RejectedTooDeep,
		} {
			m.ingest.rejected.WithLabelValues(string(reason))
		}
		// The answers that count for the first service level indicator exist
		// from the start, so that the first failure is seen as an increase.
		for _, source := range []Source{SourceGeneric, SourceAlertmanager, SourceGrafana} {
			m.ingest.requests.WithLabelValues(string(source), "202")
			m.ingest.requests.WithLabelValues(string(source), "503")
			m.ingest.duration.WithLabelValues(string(source))
		}
		m.registry.MustRegister(m.ingest.requests, m.ingest.duration, m.ingest.rejected, m.ingest.batch)
	})
	return m.ingest
}

// Answered records a request to the endpoint of a source. The caller passes
// only sources that it knows, never a text of the request.
func (m *IngestMetrics) Answered(source Source, code int, took time.Duration) {
	if m == nil {
		return
	}
	m.requests.WithLabelValues(string(source), strconv.Itoa(code)).Inc()
	m.duration.WithLabelValues(string(source)).Observe(seconds(took))
}

// Rejected counts a request that is refused.
func (m *IngestMetrics) Rejected(reason Rejection) {
	if m != nil {
		m.rejected.WithLabelValues(string(reason)).Inc()
	}
}

// Committed records the number of events in one commit.
func (m *IngestMetrics) Committed(events int) {
	if m != nil {
		m.batch.Observe(float64(events))
	}
}
