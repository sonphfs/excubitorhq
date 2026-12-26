// SPDX-License-Identifier: Apache-2.0

package obs

import (
	"context"
	"errors"
	"maps"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"
)

// The labels of docs/observability.md with their values. Extend them there
// first. The tables of metrics and buckets are read from that page.
var (
	labels = map[string]string{ // label: allowed values, "" for build values
		"source": "generic|alertmanager|grafana", "code": `\d{3}`, "reason": `[a-z_]+`, "result": `[a-z_]+`, "kind": `[a-z_]+`,
		"state": "pending|sending|idle|in_use", "channel": "telegram|slack|email", "pool": "ingest|engine|notifier|api",
		"version": "", "go_version": "",
	}
	metricName = regexp.MustCompile(`^excubitor_(ingest|inbox|timer|outbox|notification|notifier|channel|chat|break_glass|db|build)_[a-z0-9_]+$`)
)

// allRoles returns the metrics of a process with every role that has seen
// each kind of event.
func allRoles(t *testing.T) *Metrics {
	t.Helper()
	m := NewMetrics()
	t.Cleanup(m.WatchPool("ingest", func() (int32, int32) { return 3, 2 }))
	m.PoolAcquire("ingest")(time.Millisecond)
	m.SetPartitions(true, 2)
	m.ChatRefusals()("not_linked")
	m.ChatLease()(true)
	m.SetBreakGlass(true)
	m.SlackConnected()(true)
	m.Ingest().Answered(SourceGeneric, 202, time.Millisecond)
	m.Ingest().Rejected(RejectedTooLarge)
	m.Ingest().Committed(1)
	for _, q := range []Queue{Inbox, Timers, Outbox} {
		t.Cleanup(m.WatchQueue(q, func(context.Context) (Backlog, error) { return Backlog{Rows: 3, Oldest: time.Minute}, nil }))
	}
	m.Engine().EventProcessed(EventApplied, time.Second)
	m.Engine().TimersScanned(time.Second)
	m.Engine().TimerExecuted(TimerEscalationStep, time.Second)
	m.Engine().NotificationsCreated(ChannelTelegram, 1)
	m.Notifier().FirstAttempt(ChannelTelegram, time.Second)
	m.Notifier().Accepted(time.Second)
	m.Notifier().LeaseExpired()
	m.Notifier().Skipped(SkippedNotFiring)
	m.Notifier().Sent(ChannelTelegram, SendAccepted, time.Second)
	m.Notifier().CircuitOpen(ChannelTelegram, true)
	return m
}

// documented is a row of a table of metrics.
type documented struct {
	kind    string
	labels  []string
	buckets []float64
}

func TestMetricsAreTheDocumentedOnes(t *testing.T) {
	want := readPage(t)
	kinds := map[dto.MetricType]string{dto.MetricType_COUNTER: "counter", dto.MetricType_GAUGE: "gauge", dto.MetricType_HISTOGRAM: "histogram"}
	got := map[string]documented{}
	for _, family := range gather(t, allRoles(t)) {
		name := family.GetName()
		if !metricName.MatchString(name) || family.GetHelp() == "" {
			t.Errorf("%s: bad name or no help text", name)
		}
		if (family.GetType() == dto.MetricType_COUNTER) != strings.HasSuffix(name, "_total") {
			t.Errorf("%s: _total is for counters, and only for them", name)
		}
		for _, metric := range family.GetMetric() {
			d := documented{kind: kinds[family.GetType()]}
			for _, label := range metric.GetLabel() {
				d.labels = append(d.labels, label.GetName())
				values, known := labels[label.GetName()]
				if !known || values != "" && !regexp.MustCompile("^("+values+")$").MatchString(label.GetValue()) {
					t.Errorf("%s: label %s=%q is not on the list", name, label.GetName(), label.GetValue())
				}
			}
			slices.Sort(d.labels)
			for _, bucket := range metric.GetHistogram().GetBucket() {
				d.buckets = append(d.buckets, bucket.GetUpperBound())
			}
			got[name] = d
			if w, found := want[name]; found && (d.kind != w.kind || !slices.Equal(d.labels, w.labels) || !slices.Equal(d.buckets, w.buckets)) {
				t.Errorf("%s is %+v, and on the page %+v", name, d, w)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if _, found := got[name]; !found {
			t.Errorf("%s is on the page, but not on /metrics", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(got)) {
		if _, found := want[name]; !found {
			t.Errorf("%s is on /metrics, but not on the page", name)
		}
	}
}

// readPage returns the metrics of the tables below "Hot path metrics".
func readPage(t *testing.T) map[string]documented {
	t.Helper()
	page, err := os.ReadFile("../../../docs/observability.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(page)
	section := func(from, to string) string {
		_, after, found := strings.Cut(text, "\n"+from+"\n")
		inside, _, ended := strings.Cut(after, "\n"+to+"\n")
		if !found || !ended {
			t.Fatalf("the page has no section between %q and %q", from, to)
		}
		return inside
	}
	code := regexp.MustCompile("`([^`]+)`")
	sets := map[string][]float64{"": nil}
	for _, cells := range rows(section("## Histogram buckets", "## Service level indicators")) {
		name := code.FindStringSubmatch(cells[0])
		bounds := code.FindStringSubmatch(cells[1])
		if name == nil || bounds == nil {
			continue // the head of the table
		}
		for bound := range strings.SplitSeq(bounds[1], ", ") {
			value, err := strconv.ParseFloat(bound, 64)
			if err != nil {
				t.Fatal(err)
			}
			sets[name[1]] = append(sets[name[1]], value)
		}
	}
	all := map[string]documented{}
	for _, cells := range rows(section("## Hot path metrics", "### Reserved for later tasks")) {
		name := code.FindStringSubmatch(cells[0])
		if name == nil {
			continue
		}
		kind, _, _ := strings.Cut(cells[1], ",")
		d := documented{kind: kind}
		for _, label := range code.FindAllStringSubmatch(cells[2], -1) {
			d.labels = append(d.labels, label[1])
		}
		slices.Sort(d.labels)
		set := strings.Trim(cells[4], "`")
		buckets, known := sets[set]
		if !known || (set != "") != (kind == "histogram") {
			t.Errorf("%s: the bucket set %q does not fit", name[1], set)
		}
		d.buckets = buckets
		all[name[1]] = d
	}
	if len(all) < 20 {
		t.Fatalf("only %d metrics found on the page", len(all))
	}
	return all
}

// rows returns the cells of each line of a Markdown table.
func rows(text string) (all [][]string) {
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		all = append(all, cells)
	}
	return all
}

// gather returns the metrics of the project.
func gather(t *testing.T, m *Metrics) []*dto.MetricFamily {
	t.Helper()
	families, err := m.registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(families, func(f *dto.MetricFamily) bool {
		return strings.HasPrefix(f.GetName(), "go_") || strings.HasPrefix(f.GetName(), "process_")
	})
}

func TestAProcessReportsItsRolesOnly(t *testing.T) {
	m := NewMetrics()
	stop := m.WatchPool("notifier", func() (int32, int32) { return 3, 2 })
	if body := scrape(m); strings.Contains(body, "excubitor_inbox_") || strings.Contains(body, "excubitor_ingest_") || strings.Contains(body, "excubitor_timer_") {
		t.Errorf("a process with the role notifier reports more:\n%s", body)
	}
	if !strings.Contains(scrape(m), `excubitor_db_pool_connections{pool="notifier",state="in_use"} 2`) {
		t.Error("the pool is not reported")
	}
	m.PoolAcquire("notifier")(30 * time.Millisecond)
	if !strings.Contains(scrape(m), `excubitor_db_pool_acquire_duration_seconds_bucket{pool="notifier",le="0.05"} 1`) {
		t.Error("the wait for a connection is not reported")
	}
	stop()
	if strings.Contains(scrape(m), "excubitor_db_pool_connections{") {
		t.Error("a closed pool is still reported")
	}
	m.SetPartitions(false, 0)
	m.SetPartitions(true, 2)
	if body := scrape(m); !strings.Contains(body, "excubitor_inbox_partition_missing 1\n") || !strings.Contains(body, "excubitor_inbox_overdue_partitions 2\n") {
		t.Errorf("no partitions in\n%s", body)
	}
}

func TestTheBreakGlassChannel(t *testing.T) {
	m := NewMetrics()
	for value, configured := range map[string]bool{"0": false, "1": true} {
		m.SetBreakGlass(configured)
		if body := scrape(m); !strings.Contains(body, "excubitor_break_glass_configured "+value+"\n") {
			t.Errorf("configured %t: no value %s in\n%s", configured, value, body)
		}
	}
}

func TestTheLeaseOfTheChat(t *testing.T) {
	m := NewMetrics()
	if strings.Contains(scrape(m), "excubitor_chat_lease_held") {
		t.Error("a process that cannot read chat updates reports the lease")
	}
	held := m.ChatLease()
	for _, step := range []struct {
		held bool
		want string
	}{{false, "0"}, {true, "1"}, {false, "0"}} {
		held(step.held)
		if body := scrape(m); !strings.Contains(body, "excubitor_chat_lease_held "+step.want+"\n") {
			t.Errorf("held %t: no value %s in\n%s", step.held, step.want, body)
		}
	}
	m.ChatLease() // the role starts again
}

// A role that starts again keeps its counters, and code without metrics
// works.
func TestIngestMetrics(t *testing.T) {
	m := NewMetrics()
	m.Ingest().Answered(SourceGrafana, 202, 150*time.Millisecond)
	m.Ingest().Answered(SourceGrafana, 202, -time.Second) // the clock was set back
	m.Ingest().Rejected(RejectedTooDeep)
	m.Ingest().Committed(7)
	body := scrape(m)
	for _, want := range []string{
		`excubitor_ingest_requests_total{code="202",source="grafana"} 2`,
		`excubitor_ingest_requests_total{code="503",source="generic"} 0`,
		`excubitor_ingest_request_duration_seconds_bucket{source="grafana",le="0.1"} 1`,
		`excubitor_ingest_request_duration_seconds_sum{source="grafana"} 0.15`,
		`excubitor_ingest_rejected_total{reason="nested_too_deep"} 1`,
		`excubitor_ingest_rejected_total{reason="body_too_large"} 0`,
		`excubitor_ingest_commit_batch_events_sum 7`,
	} {
		if !strings.Contains(body, want+"\n") {
			t.Errorf("no line %s in\n%s", want, body)
		}
	}
	var none *IngestMetrics
	none.Answered(SourceGeneric, 202, 0)
	none.Rejected(RejectedTooDeep)
	none.Committed(1)
}

func TestQueues(t *testing.T) {
	m := NewMetrics()
	stop := m.WatchQueue(Timers, func(context.Context) (Backlog, error) { return Backlog{Rows: 3, Oldest: 90 * time.Second}, nil })
	m.WatchQueue(Inbox, func(ctx context.Context) (Backlog, error) {
		if _, limited := ctx.Deadline(); !limited {
			t.Error("a slow database holds up the scrape")
		}
		return Backlog{Rows: 9}, errors.New("the database is away")
	})
	body := scrape(m)
	if !strings.Contains(body, "excubitor_timer_overdue_rows 3\n") || !strings.Contains(body, "excubitor_timer_oldest_overdue_age_seconds 90\n") {
		t.Errorf("no timers in\n%s", body)
	}
	if strings.Contains(body, "excubitor_inbox_pending_events ") || !strings.Contains(body, "excubitor_build_info{") {
		t.Errorf("a queue that nobody can read is reported, or the rest is missing:\n%s", body)
	}
	m.WatchQueue(Outbox, func(context.Context) (Backlog, error) { return Backlog{Rows: 4, Taken: 2}, nil })
	if body := scrape(m); !strings.Contains(body, `excubitor_outbox_rows{state="pending"} 4`+"\n") || !strings.Contains(body, `excubitor_outbox_rows{state="sending"} 2`+"\n") {
		t.Errorf("no outbox in\n%s", body)
	}
	stop()
	if strings.Contains(scrape(m), "excubitor_timer_overdue_rows ") {
		t.Error("the queue of a role that has stopped is still reported")
	}
}

func TestEngineMetrics(t *testing.T) {
	m := NewMetrics()
	m.Engine().EventProcessed(EventUnmappable, 1500*time.Millisecond)
	m.Engine().TimersScanned(200 * time.Millisecond)
	m.Engine().TimerExecuted(TimerSnoozeExpiry, 700*time.Millisecond)
	m.Engine().NotificationsCreated(ChannelTelegram, 3)
	body := scrape(m)
	for _, want := range []string{
		`excubitor_inbox_events_processed_total{result="applied"} 0`,
		`excubitor_inbox_events_processed_total{result="unmappable"} 1`,
		`excubitor_inbox_processing_delay_seconds_sum 1.5`,
		`excubitor_timer_scan_duration_seconds_sum 0.2`,
		`excubitor_timer_fired_total{kind="snooze_expiry"} 1`,
		`excubitor_timer_fired_total{kind="escalation_step"} 0`,
		`excubitor_timer_lateness_seconds_sum{kind="snooze_expiry"} 0.7`,
		`excubitor_outbox_notifications_created_total{channel="telegram"} 3`,
		`excubitor_outbox_notifications_created_total{channel="email"} 0`,
	} {
		if !strings.Contains(body, want+"\n") {
			t.Errorf("no line %s in\n%s", want, body)
		}
	}
	var none *EngineMetrics
	none.EventProcessed(EventApplied, 0)
	none.TimersScanned(0)
	none.TimerExecuted(TimerEscalationStep, 0)
	none.NotificationsCreated(ChannelTelegram, 1)
}

func TestNotifierMetrics(t *testing.T) {
	m := NewMetrics()
	m.Notifier().FirstAttempt(ChannelTelegram, 1500*time.Millisecond)
	m.Notifier().Accepted(2500 * time.Millisecond)
	m.Notifier().LeaseExpired()
	m.Notifier().Skipped(SkippedUnlinked)
	m.Notifier().Sent(ChannelTelegram, SendTimedOut, 20*time.Second)
	m.Notifier().CircuitOpen(ChannelTelegram, true)
	body := scrape(m)
	for _, want := range []string{
		`excubitor_notification_first_attempt_delay_seconds_sum{channel="telegram"} 1.5`,
		`excubitor_notification_accepted_delay_seconds_sum 2.5`,
		`excubitor_notifier_lease_expired_total 1`,
		`excubitor_notifier_skipped_total{reason="unlinked"} 1`,
		`excubitor_notifier_skipped_total{reason="suppressed"} 0`,
		`excubitor_channel_send_attempts_total{channel="telegram",result="timeout"} 1`,
		`excubitor_channel_send_attempts_total{channel="telegram",result="accepted"} 0`,
		`excubitor_channel_send_attempts_total{channel="email",result="accepted"} 0`,
		`excubitor_channel_send_duration_seconds_sum{channel="telegram"} 20`,
		`excubitor_channel_circuit_open{channel="telegram"} 1`,
		`excubitor_channel_circuit_open{channel="email"} 0`,
	} {
		if !strings.Contains(body, want+"\n") {
			t.Errorf("no line %s in\n%s", want, body)
		}
	}
	var none *NotifierMetrics
	none.FirstAttempt(ChannelTelegram, 0)
	none.Accepted(0)
	none.LeaseExpired()
	none.Skipped(SkippedUnlinked)
	none.Sent(ChannelTelegram, SendAccepted, 0)
	none.CircuitOpen(ChannelTelegram, true)
}

func scrape(m *Metrics) string {
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	return w.Body.String()
}
