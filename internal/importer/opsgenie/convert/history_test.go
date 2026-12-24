// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
)

func day(month time.Month, d int) time.Time { return time.Date(2026, month, d, 0, 0, 0, 0, time.UTC) }

func timeline(start, end, periods string) string {
	return fmt.Sprintf(`{"data":{"_parent":{"id":"s1"},"startDate":%q,"endDate":%q,"finalTimeline":{"rotations":[{"id":"r1","name":"weekly","order":1,"periods":[%s]}]}}}`, start, end, periods)
}

func period(start, end, kind, rest string) string {
	return fmt.Sprintf(`{"startDate":%q,"endDate":%q,"type":%q,%s}`, start, end, kind, rest)
}

const (
	one = `"recipient":{"type":"user","id":"u1","name":"one@example.com"}`
	two = `"recipient":{"type":"user","id":"u2","name":"two@example.com"}`
)

func withHistory(files map[string]string) map[string]stored {
	all := account()
	for name, body := range files {
		all["history/s1/"+name] = stored{opsgenie.KindTimeline, "s1", body}
	}
	return all
}

func convertHistory(t *testing.T, files map[string]stored, from, to time.Time) *Document {
	t.Helper()
	doc, err := Convert(Options{Dir: writeCapture(t, files), HistoryFrom: from, HistoryTo: to, ToolVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	validate(t, doc)
	return doc
}

func TestConvertHistory(t *testing.T) {
	// The first month ends at midnight in Berlin, one hour before the UTC
	// month does, and the second overlaps it. The turn of user one crosses
	// the border and must stay one period.
	files := withHistory(map[string]string{
		"2026-11.json": timeline("2026-11-01T00:00:00+01:00", "2026-12-01T00:00:00Z",
			period("2026-11-02T09:00:00+01:00", "2026-11-28T09:00:00+01:00", "default", two)+","+
				period("2026-11-28T09:00:00+01:00", "2026-12-01T00:00:00Z", "default", one)),
		"2026-12.json": timeline("2026-12-01T00:00:00+01:00", "2027-01-01T00:00:00+01:00",
			period("2026-12-01T00:00:00+01:00", "2026-12-05T08:00:00Z", "default", one)+","+
				period("2026-12-05T08:00:00Z", "2026-12-06T08:00:00Z", "override", two)+","+
				period("2026-12-06T08:00:00Z", "2026-12-07T08:00:00Z", "forwarding",
					`"recipient":{"type":"team","id":"t1"},"fromUser":{"type":"user","id":"u1"},"flattenedRecipients":[{"type":"user","id":"u2"}]`)+","+
				period("2026-12-07T08:00:00Z", "2026-12-08T08:00:00Z", "historical", `"recipient":{"type":"none"}`)+","+
				period("2026-12-20T08:00:00Z", "2026-12-21T08:00:00Z", "default", one)),
	})
	doc := convertHistory(t, files, day(11, 20), day(12, 10))
	user := func(id, name string) Participant { return Participant{Type: "user", ID: ptr(id), Name: name} }
	check(t, "history", *doc.OnCallHistory, []OnCallHistory{{
		ScheduleID: "s1", RangeStart: "2026-11-20T00:00:00Z", RangeEnd: "2026-12-10T00:00:00Z",
		Periods: []OnCallPeriod{
			{StartsAt: "2026-11-20T00:00:00Z", EndsAt: "2026-11-28T08:00:00Z", Kind: "rotation", LayerID: ptr("r1"), OnCall: user("u2", "two@example.com")},
			{StartsAt: "2026-11-28T08:00:00Z", EndsAt: "2026-12-05T08:00:00Z", Kind: "rotation", LayerID: ptr("r1"), OnCall: user("u1", "one@example.com")},
			{StartsAt: "2026-12-05T08:00:00Z", EndsAt: "2026-12-06T08:00:00Z", Kind: "override", LayerID: ptr("r1"), OnCall: user("u2", "two@example.com")},
			{
				StartsAt: "2026-12-06T08:00:00Z", EndsAt: "2026-12-07T08:00:00Z", Kind: "forwarding", LayerID: ptr("r1"),
				OnCall: Participant{Type: "team", ID: ptr("t1")}, ForwardedFrom: ptr(user("u1", "")), ResolvedUserIDs: []string{"u2"},
			},
			{StartsAt: "2026-12-07T08:00:00Z", EndsAt: "2026-12-08T08:00:00Z", Kind: "other", LayerID: ptr("r1"), OnCall: Participant{Type: "nobody"}},
		},
	}})
	check(t, "skipped", doc.Skipped, []Skipped{})
	if !strings.Contains(doc.Report(), "on-call history     1 time ranges (periods: 5)") {
		t.Errorf("report = %s", doc.Report())
	}
}

func TestHistoryEndsAtTheCapture(t *testing.T) {
	// The capture was made on 2027-01-31 at 12:00. What follows is a plan.
	files := withHistory(map[string]string{
		"2027-01.json": timeline("2027-01-01T00:00:00Z", "2027-02-01T00:00:00Z", period("2027-01-01T00:00:00Z", "2027-02-01T00:00:00Z", "default", one)),
	})
	for _, to := range []time.Time{{}, day(12, 1).AddDate(1, 0, 0)} {
		doc := convertHistory(t, files, day(1, 30).AddDate(1, 0, 0), to)
		history := *doc.OnCallHistory
		if len(history) != 1 || history[0].RangeEnd != "2027-01-31T12:00:00Z" || history[0].Periods[0].EndsAt != "2027-01-31T12:00:00Z" {
			t.Errorf("history = %+v", history)
		}
	}
	for _, from := range []time.Time{day(12, 1).AddDate(1, 0, 0), day(12, 5)} {
		if _, err := Convert(Options{Dir: writeCapture(t, files), HistoryFrom: from, HistoryTo: day(12, 5)}); err == nil {
			t.Errorf("a history from %v to 2026-12-05 was accepted", from)
		}
	}
}

func TestMissingHistoryIsReported(t *testing.T) {
	good := timeline("2026-11-10T00:00:00Z", "2026-11-20T00:00:00Z", "")
	for name, tt := range map[string]struct {
		body string
		want []string // one text per skipped entry
	}{
		"gaps": {good, []string{"2026-11-01T00:00:00Z/2026-11-10T00:00:00Z", "2026-11-20T00:00:00Z/2026-12-01T00:00:00Z"}},
		"no final timeline": {
			`{"data":{"startDate":"2026-11-01T00:00:00Z","endDate":"2026-12-01T00:00:00Z"}}`,
			[]string{"no final timeline", "2026-11-01T00:00:00Z/2026-12-01T00:00:00Z"},
		},
		"no dates": {`{"data":{"finalTimeline":{"rotations":[]}}}`, []string{"no usable start or end", "holds no usable timeline"}},
		"no recipient": {
			timeline("2026-11-01T00:00:00Z", "2026-12-01T00:00:00Z", period("2026-11-01T00:00:00Z", "2026-11-02T00:00:00Z", "default", `"x":1`)),
			[]string{"entry 0 of rotation r1"},
		},
		"period ends before it starts": {
			timeline("2026-11-01T00:00:00Z", "2026-12-01T00:00:00Z", period("2026-11-02T00:00:00Z", "2026-11-01T00:00:00Z", "default", one)),
			[]string{"does not end after its start"},
		},
		"unknown resolved recipient": {
			timeline("2026-11-01T00:00:00Z", "2026-12-01T00:00:00Z", period("2026-11-01T00:00:00Z", "2026-11-02T00:00:00Z", "default", one+`,"flattenedRecipients":[{"type":"user"}]`)),
			[]string{"resolved recipient"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			doc := convertHistory(t, withHistory(map[string]string{"2026-11.json": tt.body}), day(11, 1), day(12, 1))
			if len(doc.Skipped) != len(tt.want) {
				t.Fatalf("skipped %+v, want %d entries", doc.Skipped, len(tt.want))
			}
			for i, want := range tt.want {
				if line := doc.Skipped[i].line(); doc.Skipped[i].Type != "on_call_period" || !strings.Contains(line, want) {
					t.Errorf("skipped %q, want %q", line, want)
				}
			}
		})
	}

	t.Run("unknown schedule", func(t *testing.T) {
		files := account()
		files["history/s9/2026-11.json"] = stored{opsgenie.KindTimeline, "s9", good}
		doc := convertHistory(t, files, day(11, 1), day(12, 1))
		if len(doc.Skipped) != 2 || doc.Skipped[1].ParentID != "s9" {
			t.Errorf("skipped %+v", doc.Skipped)
		}
	})
}

func TestHistoryIsLeftOutUnlessAskedFor(t *testing.T) {
	doc := convertDir(t, writeCapture(t, withHistory(map[string]string{"2026-11.json": `{"data":{}}`})))
	if doc.OnCallHistory != nil || len(doc.Skipped) != 0 || !strings.Contains(doc.Report(), "-history-from") {
		t.Errorf("history = %v, skipped = %v, report = %s", doc.OnCallHistory, doc.Skipped, doc.Report())
	}
}

func TestNoPeriodIsDroppedSilently(t *testing.T) {
	const file = "history/s1/2026-11.json"
	files := withHistory(map[string]string{"2026-11.json": timeline("2026-11-01T00:00:00Z", "2026-12-01T00:00:00Z",
		period("2026-11-01T00:00:00Z", "2026-11-02T00:00:00Z", "default", one)+","+
			period("2026-11-02T00:00:00Z", "2026-11-03T00:00:00Z", "forwarding", two+`,"fromUser":{"type":"user","id":"u1"},"flattenedRecipients":[{"type":"user","id":"u2"}]`))})
	var body any
	if err := json.Unmarshal([]byte(files[file].body), &body); err != nil {
		t.Fatal(err)
	}
	mutate(body, func(where string, set func(any)) {
		for _, replacement := range []any{12345, "zzz", []any{true}, map[string]any{"a": 1}, nil} {
			set(replacement)
			changed, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			files[file] = stored{opsgenie.KindTimeline, "s1", string(changed)}
			doc := convertHistory(t, files, day(11, 1), day(12, 1))
			periods := 0
			for _, h := range *doc.OnCallHistory {
				periods += len(h.Periods)
			}
			if replacement != nil && periods < 2 && len(doc.Skipped) == 0 {
				t.Errorf("%s = %v removed a period without a report", where, replacement)
			}
		}
	})
}
