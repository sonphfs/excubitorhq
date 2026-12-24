// SPDX-License-Identifier: Apache-2.0

package obs

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"
)

func TestLogLine(t *testing.T) {
	var out bytes.Buffer
	logger := NewLogger(&out, slog.LevelInfo, false)
	logger.Debug("hidden")
	logger.Info("shown", "attempt", 2)
	var line struct {
		Time                time.Time
		Level, Msg, Version string
		Attempt             int
	}
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatalf("not one JSON line: %s", out.String())
	}
	if line.Msg != "shown" || line.Level != "INFO" || line.Version == "" || line.Attempt != 2 || line.Time.Location() != time.UTC {
		t.Errorf("line = %s", out.String())
	}

	out.Reset()
	NewLogger(&out, slog.LevelDebug, true).Debug("shown")
	if !strings.Contains(out.String(), "level=DEBUG msg=shown") {
		t.Errorf("text line = %s", out.String())
	}
}

// The lists of docs/observability.md. Extend them there first.
var (
	labels = map[string]string{ // label: allowed values, "" for build values
		"source": "generic|alertmanager|grafana", "code": `\d{3}`, "reason": `[a-z_]+`, "result": `[a-z_]+`, "kind": `[a-z_]+`,
		"state": "pending|sending|idle|in_use", "channel": "telegram|email", "pool": "ingest|engine|notifier|api",
		"version": "", "go_version": "",
	}
	metricName = regexp.MustCompile(`^excubitor_(ingest|inbox|timer|outbox|notification|notifier|channel|db|build)_[a-z0-9_]+$`)
	bucketSets = [][]float64{
		{0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1, 2.5, 5},
		{0.25, 0.5, 1, 2, 5, 10, 15, 30, 60, 90, 120, 300, 600},
		{0.1, 0.25, 0.5, 1, 2, 5, 10, 15, 30, 60, 300},
		{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
		{1, 2, 5, 10, 25, 50, 100, 250, 500},
	}
)

func TestMetricsFollowTheConventions(t *testing.T) {
	m := NewMetrics()
	stop := m.WatchPool("ingest", func() (int32, int32) { return 3, 2 })
	families, err := m.registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, family := range families {
		name := family.GetName()
		if strings.HasPrefix(name, "go_") || strings.HasPrefix(name, "process_") {
			continue
		}
		checked++
		if !metricName.MatchString(name) || family.GetHelp() == "" {
			t.Errorf("%s: bad name or no help text", name)
		}
		if (family.GetType() == dto.MetricType_COUNTER) != strings.HasSuffix(name, "_total") {
			t.Errorf("%s: _total is for counters, and only for them", name)
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				values, known := labels[label.GetName()]
				if !known || values != "" && !regexp.MustCompile("^("+values+")$").MatchString(label.GetValue()) {
					t.Errorf("%s: label %s=%q is not on the list", name, label.GetName(), label.GetValue())
				}
			}
			if h := metric.GetHistogram(); h != nil {
				var bounds []float64
				for _, bucket := range h.GetBucket() {
					bounds = append(bounds, bucket.GetUpperBound())
				}
				if !slices.ContainsFunc(bucketSets, func(set []float64) bool { return slices.Equal(set, bounds) }) {
					t.Errorf("%s: buckets %v are not a named set", name, bounds)
				}
			}
		}
	}
	if checked != 2 {
		t.Errorf("%d metrics of the project, want 2", checked)
	}

	body := scrape(m)
	if !strings.Contains(body, `excubitor_db_pool_connections{pool="ingest",state="in_use"} 2`) {
		t.Errorf("no pool in\n%s", body)
	}
	stop()
	if strings.Contains(scrape(m), "excubitor_db_pool_connections{") {
		t.Error("a closed pool is still reported")
	}
}

func scrape(m *Metrics) string {
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	return w.Body.String()
}
