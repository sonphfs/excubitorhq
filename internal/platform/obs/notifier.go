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
	ChannelSlack    Channel = "slack"
	ChannelEmail    Channel = "email" // copies of pages only
)

// channels are those that this version can send through. Their counters exist
// from the start.
var channels = []Channel{ChannelTelegram, ChannelSlack, ChannelEmail}

// SendResult is how a provider answered. The values are those of
// notify.Outcome.
type SendResult string

// The values of the label result of excubitor_channel_send_attempts_total.
const (
	SendAccepted         SendResult = "accepted"
	SendRateLimited      SendResult = "rate_limited"
	SendTimedOut         SendResult = "timeout"
	SendTemporaryFailure SendResult = "temporary_failure"
	SendPermanentFailure SendResult = "permanent_failure"
)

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
	sends        *prometheus.CounterVec
	sendDuration *prometheus.HistogramVec
	circuitOpen  *prometheus.GaugeVec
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
			sends: prometheus.NewCounterVec(prometheus.CounterOpts{
				Name: "excubitor_channel_send_attempts_total",
				Help: "Requests to a provider to send a new message, by outcome.",
			}, []string{"channel", "result"}),
			sendDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
				Name:    "excubitor_channel_send_duration_seconds",
				Help:    "Time from the start of a request to a provider to send a new message to its answer.",
				Buckets: providerBuckets,
			}, []string{"channel"}),
			circuitOpen: prometheus.NewGaugeVec(prometheus.GaugeOpts{
				Name: "excubitor_channel_circuit_open",
				Help: "1 while this process holds the messages of a channel back, because the provider has failed several times in a row.",
			}, []string{"channel"}),
		}
		m.notifier.firstAttempt.WithLabelValues(string(ChannelTelegram))
		for _, channel := range channels {
			m.notifier.sendDuration.WithLabelValues(string(channel))
			m.notifier.circuitOpen.WithLabelValues(string(channel))
			for _, result := range []SendResult{SendAccepted, SendRateLimited, SendTimedOut, SendTemporaryFailure, SendPermanentFailure} {
				m.notifier.sends.WithLabelValues(string(channel), string(result))
			}
		}
		for _, reason := range []SkipReason{SkippedNotFiring, SkippedSuppressed, SkippedSuperseded, SkippedUnlinked} {
			m.notifier.skipped.WithLabelValues(string(reason))
		}
		m.registry.MustRegister(m.notifier.firstAttempt, m.notifier.accepted, m.notifier.leaseExpired, m.notifier.skipped, m.notifier.sends, m.notifier.sendDuration, m.notifier.circuitOpen)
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

// Sent records one request to a provider.
func (m *NotifierMetrics) Sent(channel Channel, result SendResult, took time.Duration) {
	if m == nil {
		return
	}
	m.sends.WithLabelValues(string(channel), string(result)).Inc()
	m.sendDuration.WithLabelValues(string(channel)).Observe(seconds(took))
}

// CircuitOpen records whether the messages of a channel are held back.
func (m *NotifierMetrics) CircuitOpen(channel Channel, open bool) {
	if m == nil {
		return
	}
	value := 0.0
	if open {
		value = 1
	}
	m.circuitOpen.WithLabelValues(string(channel)).Set(value)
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
