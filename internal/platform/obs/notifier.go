// SPDX-License-Identifier: Apache-2.0

package obs

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Channel is the type of a notification channel, as in notification.channel.
type Channel string

// The values of the label channel.
const (
	ChannelTelegram Channel = "telegram"
)

// channels are those that this version can send through. Their counters exist
// from the start.
var channels = []Channel{ChannelTelegram}

// SkipReason is why a page was not sent after all.
type SkipReason string

// The values of the label reason of excubitor_notifier_skipped_total.
const (
	SkippedNotFiring  SkipReason = "not_firing"
	SkippedSuppressed SkipReason = "suppressed"
	SkippedSuperseded SkipReason = "superseded"
	SkippedUnlinked   SkipReason = "unlinked"
)

// NotifierMetrics counts what the role notifier does. A nil one counts
// nothing.
type NotifierMetrics struct {
	firstAttempt *prometheus.HistogramVec
	accepted     prometheus.Histogram
	leaseExpired prometheus.Counter
	skipped      *prometheus.CounterVec
}

// Notifier returns the metrics of the role notifier. They exist from the
// first call on, so a process without that role has none.
func (m *Metrics) Notifier() *NotifierMetrics {
	m.notifierOnce.Do(func() {
		m.notifier = &NotifierMetrics{
			firstAttempt: prometheus.NewHistogramVec(prometheus.HistogramOpts{
				Name:    "excubitor_notification_first_attempt_delay_seconds",
				Help:    "Time from the receipt of an alert to the first attempt to send a page that it caused.",
				Buckets: hotPathBuckets,
			}, []string{"channel"}),
			accepted: prometheus.NewHistogram(prometheus.HistogramOpts{
				Name:    "excubitor_notification_accepted_delay_seconds",
				Help:    "Time from the receipt of an alert to the moment a provider has accepted the page that it caused.",
				Buckets: hotPathBuckets,
			}),
			leaseExpired: prometheus.NewCounter(prometheus.CounterOpts{
				Name: "excubitor_notifier_lease_expired_total",
				Help: "Notifications taken over from a process that never recorded a result. Each one may be sent twice.",
			}),
			skipped: prometheus.NewCounterVec(prometheus.CounterOpts{
				Name: "excubitor_notifier_skipped_total",
				Help: "Pages not sent because the check right before the send found that nobody needs them, by reason.",
			}, []string{"reason"}),
		}
		for _, channel := range channels {
			m.notifier.firstAttempt.WithLabelValues(string(channel))
		}
		for _, reason := range []SkipReason{SkippedNotFiring, SkippedSuppressed, SkippedSuperseded, SkippedUnlinked} {
			m.notifier.skipped.WithLabelValues(string(reason))
		}
		m.registry.MustRegister(m.notifier.firstAttempt, m.notifier.accepted, m.notifier.leaseExpired, m.notifier.skipped)
	})
	return m.notifier
}

// FirstAttempt records the first attempt to send a page that an alert has
// caused.
func (m *NotifierMetrics) FirstAttempt(channel Channel, delay time.Duration) {
	if m != nil {
		m.firstAttempt.WithLabelValues(string(channel)).Observe(seconds(delay))
	}
}

// Accepted records that such a page has arrived at a provider.
func (m *NotifierMetrics) Accepted(delay time.Duration) {
	if m != nil {
		m.accepted.Observe(seconds(delay))
	}
}

// LeaseExpired counts a notification that another process had claimed.
func (m *NotifierMetrics) LeaseExpired() {
	if m != nil {
		m.leaseExpired.Inc()
	}
}

// Skipped counts a page that nobody needs any more.
func (m *NotifierMetrics) Skipped(reason SkipReason) {
	if m != nil {
		m.skipped.WithLabelValues(string(reason)).Inc()
	}
}
