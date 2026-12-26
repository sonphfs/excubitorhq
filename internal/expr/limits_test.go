// SPDX-License-Identifier: Apache-2.0

package expr

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

func TestHostileExpressionsAreRefused(t *testing.T) {
	for name, tt := range map[string]struct{ expression, reason string }{
		"too long":           {`Alert{title: "` + strings.Repeat("x", MaxExpression) + `"}`, "size exceeds limit"},
		"deep brackets":      {`Alert{title: ` + strings.Repeat("(", 1000) + `"x"` + strings.Repeat(")", 1000) + `}`, "recursion limit"},
		"deep lists":         {`Alert{title: string(` + strings.Repeat("[", 1000) + strings.Repeat("]", 1000) + `)}`, "recursion limit"},
		"too many parts":     {`Alert{title: string([` + strings.Repeat("1,", maxNodes) + `1].size())}`, "node"},
		"regular expression": {`Alert{title: string("x".matches("(a{20}){20}"))}`, "regex program size"},
		"replace":            {`Alert{title: payload.replace("a", payload)}`, "undeclared reference to 'replace'"},
		"join":               {`Alert{title: payload.split("").join(payload)}`, "undeclared reference to 'join'"},
		"format":             {`Alert{title: "%s%s".format([payload, payload])}`, "undeclared reference to 'format'"},
		"files":              {`Alert{title: file("/etc/passwd")}`, "undeclared reference to 'file'"},
		"environment":        {`Alert{title: env("HOME")}`, "undeclared reference to 'env'"},
		"network":            {`Alert{title: http.get("http://169.254.169.254/")}`, "undeclared reference to 'http'"},
		"time":               {`Alert{title: string(now())}`, "undeclared reference to 'now'"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := Compile(tt.expression)
			if mistake, ok := errors.AsType[*CompileError](err); !ok || !strings.Contains(mistake.Reason, tt.reason) {
				t.Errorf("got %.200v, want %q", err, tt.reason)
			}
		})
	}
}

// hostile expressions that only show their cost at work.
var hostile = map[string]struct{ expression, payload string }{
	"nested loops":      {`Alert{title: string(payload.all(a, payload.all(b, payload.all(c, a + b + c >= 0))))}`, list(2000)},
	"a list that grows": {`Alert{title: string(payload.map(a, payload.map(b, payload)).size())}`, list(2000)},
	"a text that doubles": {
		`Alert{title: ` + doubling(30) + `}`, `"` + strings.Repeat("x", maxText) + `"`,
	},
	"a heavy regular expression from the payload": {
		`Alert{title: string(payload.all(s, s.matches(payload[0])))}`,
		`["((a{100}){100}){100}"]`,
	},
	// The largest one that is accepted, on every text of the payload.
	"a slow regular expression": {
		`Alert{title: string(payload.all(s, [1, 2, 3, 4, 5, 6, 7, 8].all(i, !s.matches("(.*a.*a){10}b"))))}`, texts(15, maxText),
	},
	"a regular expression as a condition": {`Alert{title: payload[0].matches(payload[0]) ? "a" : "b"}`, texts(1, maxText)},
	"many splits":                         {`Alert{title: string(payload.map(s, payload.map(t, s.split("")).size()).size())}`, texts(15, maxText)},
	"many small lists":                    {`Alert{title: string(payload.map(a, payload.map(b, [a, b, a, b, a, b, a, b])).size())}`, list(2000)},
	"concatenation":                       {`Alert{title: string(payload.map(s, payload.map(t, s + t)).size())}`, texts(15, maxText)},
	"a list that doubles":                 {`Alert{title: string(` + doubling(30) + `.all(x, x > 0))}`, list(1000)},
	"many comparisons":                    {`Alert{title: string(` + strings.Repeat("payload == payload && ", 400) + `false)}`, alertmanager(1 << 20)},
	"many regular expressions":            {`Alert{title: string(` + strings.Repeat(`payload.matches("(.*a.*a){10}b") || `, 250) + `false)}`, `"` + strings.Repeat("a", maxText) + `"`},
	"many copies":                         {`Alert{title: string(payload.map(s, [1, 2, 3, 4, 5, 6, 7, 8, 9, 10].map(i, [1, 2, 3, 4, 5, 6, 7, 8, 9, 10].map(j, s.lowerAscii()))).size())}`, texts(15, maxText)},
	"searching":                           {`Alert{title: string(payload.all(s, payload.all(r, s.indexOf(r + "b") < 0)))}`, texts(15, maxText)},
}

func list(n int) string { return "[" + strings.Repeat("1,", n-1) + "1]" }

func texts(n, length int) string {
	text := `"` + strings.Repeat("a", length) + `"`
	return "[" + strings.Repeat(text+",", n-1) + text + "]"
}

func doubling(n int) string {
	expression, last := "", "payload"
	for i := range n {
		expression += fmt.Sprintf("cel.bind(v%d, %s + %s, ", i, last, last)
		last = fmt.Sprint("v", i)
	}
	return expression + last + strings.Repeat(")", n)
}

func TestHostileExpressionsAreStopped(t *testing.T) {
	for name, tt := range hostile {
		t.Run(name, func(t *testing.T) {
			m, err := Compile(tt.expression)
			if err != nil {
				t.Fatal(err)
			}
			if a, err := m.Read(t.Context(), []byte(tt.payload)); err == nil || !strings.Contains(err.Error(), "too much work") && !strings.Contains(err.Error(), "error parsing regexp") && !strings.Contains(err.Error(), "regex program size") {
				t.Errorf("got the title %.50q and the error %v", a.Title, err)
			}
		})
	}
}

func TestTheOutputIsCut(t *testing.T) {
	labels := map[string]string{}
	for i := range 150 {
		labels[fmt.Sprintf("%03d%s", i, strings.Repeat("é", 200))] = strings.Repeat("é", 1000)
	}
	payload, err := json.Marshal(map[string]any{"title": strings.Repeat("é", maxText), "labels": labels})
	if err != nil {
		t.Fatal(err)
	}
	const expression = `Alert{title: payload.title, labels: payload.labels}`
	a, err := read(t, expression, string(payload))
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(a.Title); n != maxTitle || !strings.HasSuffix(a.Title, "é [cut]") {
		t.Errorf("a title of %d characters", n)
	}
	if len(a.Labels) != maxLabels {
		t.Errorf("%d labels", len(a.Labels))
	}
	for name, value := range a.Labels {
		if utf8.RuneCountInString(name) != maxLabelName || utf8.RuneCountInString(value) != maxLabelValue || name[:3] >= "100" {
			t.Fatalf("label %s=%s", name, value)
		}
	}
	// Only the last character of one label differs, far behind the cut.
	for name, value := range labels {
		labels[name] = value + "!"
		break
	}
	payload, _ = json.Marshal(map[string]any{"title": "x", "labels": labels})
	if b, err := read(t, expression, string(payload)); err != nil || a.Fingerprint == b.Fingerprint {
		t.Errorf("two alerts became one: %v", err)
	}
}

// ordinary mappings of a large payload. The last one is like the preset of
// Alertmanager.
var ordinary = []string{
	`Alert{title: "first", labels: payload.alerts[0].labels}`,
	`Alert{title: payload.alerts.filter(a, a.status == "firing" && a.labels.instance.matches("^node-[0-9]+:"))[0].annotations.summary}`,
	`cel.bind(all, payload.alerts.map(a, a.?labels.?severity.orValue("")), Alert{title: string(all.size()), severity: all.all(s, s == "info") ? "info" : all.all(s, s in ["info", "warning"]) ? "warning" : "critical"})`,
}

// It is about the limit on work, which is the same on every machine. With the
// race detector and other tests at its side, a slow one needs over a second.
func TestAnOrdinaryMappingStaysWithinTheLimits(t *testing.T) {
	for _, expression := range ordinary {
		m, err := Compile(expression)
		if err != nil {
			t.Fatal(err)
		}
		m.maxTime = time.Minute
		if _, err := m.Read(t.Context(), []byte(alertmanager(1<<20))); err != nil {
			t.Errorf("%s: %v", expression, err)
		}
	}
}

func TestAMappingIsStoppedWhenItsTimeIsOver(t *testing.T) {
	m, err := Compile(ordinary[1])
	if err != nil {
		t.Fatal(err)
	}
	m.maxTime = time.Nanosecond
	if _, err := m.Read(t.Context(), []byte(alertmanager(1<<20))); err == nil || !strings.Contains(err.Error(), "too much work") {
		t.Errorf("got %v", err)
	}
}

// TestMeasure prints the time and the memory of every case. It proves
// nothing about another machine, so it runs only when asked.
func TestMeasure(t *testing.T) {
	if os.Getenv("EXCUBITOR_TEST_MEASURE") == "" {
		t.Skip("set EXCUBITOR_TEST_MEASURE=1 to measure")
	}
	measure := func(name, expression, payload string) {
		m, err := Compile(expression)
		if err != nil {
			t.Fatal(err)
		}
		system := clock.NewSystem()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := system.Now()
		var longest time.Duration
		const rounds = 5
		for range rounds {
			began := system.Now()
			_, err = m.Read(t.Context(), []byte(payload))
			longest = max(longest, system.Now().Sub(began))
		}
		mean := system.Now().Sub(start) / rounds
		runtime.ReadMemStats(&after)
		t.Logf("%-44s %5d KiB: mean %8v, longest %8v, %4d MiB allocated: %v", name, len(payload)>>10, mean.Round(10*time.Microsecond), longest.Round(10*time.Microsecond), (after.TotalAlloc-before.TotalAlloc)/rounds>>20, err)
	}
	for i, expression := range ordinary {
		for _, size := range []int{1 << 10, 1 << 20, 16 << 20} {
			measure(fmt.Sprint("ordinary mapping ", i+1), expression, alertmanager(size))
		}
	}
	for name, c := range hostile {
		measure(name, c.expression, c.payload)
	}
}

func alertmanager(size int) string {
	const alert = `{"status":"firing","labels":{"alertname":"Disk","instance":"node-1:9100","severity":"critical"},"annotations":{"summary":"Disk is full"}}`
	n := size / (len(alert) + 1)
	return `{"alerts":[` + strings.Repeat(alert+",", n-1) + alert + `]}`
}
