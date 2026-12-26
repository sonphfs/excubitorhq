// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/platform/obs"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

func TestEveryPayloadBecomesAMessage(t *testing.T) {
	const received = "Received: 2027-01-04 09:00:00 UTC"
	const mapping = `Alert{title: payload.name, severity: "info", status: payload.state, labels: {"b": "2", "a": payload.name}, fingerprint: "f"}`
	e := &Engine{ChatID: "42"}
	for _, tt := range []struct {
		mapping, payload, want, wantAlert, wantProblem string
	}{
		{"", `{"title":"Disk is full"}`, "FIRING critical\nDisk is full\n\n" + received, `"title":"Disk is full"`, ""},
		{
			mapping, `{"name":"x","state":"resolved"}`, "RESOLVED info\nx\n\nLabels: a=x, b=2\n" + received,
			`{"title":"x","severity":"info","status":"resolved","labels":{"a":"x","b":"2"},"fingerprint":"f"}`, "",
		},
		{"", `{}`, "FIRING critical\nAn alert arrived that could not be read: no such key: title\n\n" + received, "", "no such key: title"},
		{"", `not json`, "could not be read", "", "not valid JSON"},
		{"", ``, "could not be read", "", "not valid JSON"},
		{"mistake", `{}`, "could not be read", "", "line 1, column 1: undeclared reference"}, // a new version of CEL may refuse what is stored
	} {
		d := e.decide(t.Context(), store.Event{ReceivedAt: start, Payload: []byte(tt.payload), SourceType: "generic", MappingExpression: tt.mapping})
		if d.Recipient != "42" || d.Channel != "telegram" || !strings.Contains(notify.Decode(d.Message).Text(), tt.want) {
			t.Errorf("%s: %+v", tt.payload, d)
		}
		if (d.MappingError == "") != (tt.wantProblem == "") || !strings.Contains(d.MappingError, tt.wantProblem) {
			t.Errorf("%s: mapping error %q, want %q", tt.payload, d.MappingError, tt.wantProblem)
		}
		got, err := json.Marshal(d.Alert)
		if err != nil {
			t.Fatal(err)
		}
		if (d.Alert == nil) != (tt.wantAlert == "") || !strings.Contains(string(got), tt.wantAlert) {
			t.Errorf("%s: alert %s, want %s", tt.payload, got, tt.wantAlert)
		}
	}
}

func TestAnUnknownPresetStillPages(t *testing.T) {
	d := (&Engine{}).decide(t.Context(), store.Event{SourceType: "removed", Payload: []byte(`{"title":"x"}`)})
	if !strings.Contains(d.MappingError, "no preset for the source type removed") || !strings.HasPrefix(notify.Decode(d.Message).Text(), "FIRING critical") {
		t.Errorf("%+v", d)
	}
}

type inboxFunc func() (int, error)

func (f inboxFunc) ProcessInbox(context.Context, string, time.Time, int32, func(store.Event) store.Decision) (int, error) {
	return f()
}

// failsOnce has two events. The first transaction with them is rolled back.
type failsOnce struct{ calls int }

func (f *failsOnce) ProcessInbox(_ context.Context, _ string, _ time.Time, _ int32, decide func(store.Event) store.Decision) (int, error) {
	if f.calls++; f.calls > 2 {
		return 0, nil
	}
	for i, payload := range []string{`{"title":"x"}`, "not json"} {
		decide(store.Event{ReceivedAt: start.Add(time.Duration(-1-i) * time.Second), Payload: []byte(payload), SourceType: "generic"})
	}
	if f.calls == 1 {
		return 0, errors.New("the connection broke")
	}
	return 2, nil
}

func TestEventsAreCountedOnce(t *testing.T) {
	fake, metrics := clock.NewFake(start), obs.NewMetrics()
	e := &Engine{
		Clock: fake, Timers: noTimers{}, Logger: slog.New(slog.DiscardHandler), Inbox: &failsOnce{}, Metrics: metrics.Engine(),
		MaintainPartitions: func(context.Context, time.Time) error { return nil },
		RecordShifts:       func(context.Context, string, time.Time) (bool, error) { return false, nil },
		WarnOfGaps:         func(context.Context, string, time.Time, store.Voice) (bool, error) { return false, nil },
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx) }()
	fake.BlockUntil(2)
	fake.Advance(time.Second)
	fake.BlockUntil(2)
	stop()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("Run returned %v", err)
	}
	w := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	for _, want := range []string{
		`excubitor_inbox_events_processed_total{result="applied"} 1`,
		`excubitor_inbox_events_processed_total{result="unmappable"} 1`,
		`excubitor_inbox_processing_delay_seconds_sum 5`, // one waited for 2 seconds, one for 3
		`excubitor_inbox_processing_delay_seconds_count 2`,
	} {
		if !strings.Contains(w.Body.String(), want+"\n") {
			t.Errorf("no line %s in\n%s", want, w.Body)
		}
	}
}

// noTimers is a store without any timer.
// storm always has more events, and each batch takes a second.
type storm struct {
	clock *clock.Fake
	times chan time.Time
}

func (s storm) ProcessInbox(ctx context.Context, _ string, now time.Time, _ int32, _ func(store.Event) store.Decision) (int, error) {
	select {
	case s.times <- now:
		s.clock.Advance(time.Second)
		return 1, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// While the inbox is never empty, each batch has the time of its own, the
// role is ready, and the partitions of the coming days are made.
func TestAnInboxThatIsNeverEmpty(t *testing.T) {
	fake, health := clock.NewFake(start), app.NewHealth([]app.Role{app.Engine})
	inbox := storm{fake, make(chan time.Time)}
	maintained := make(chan time.Time, 2)
	e := &Engine{
		Clock: fake, Timers: noTimers{}, Logger: slog.New(slog.DiscardHandler), Inbox: inbox, Status: health.Role(app.Engine),
		MaintainPartitions: func(_ context.Context, now time.Time) error { maintained <- now; return nil },
		RecordShifts:       func(context.Context, string, time.Time) (bool, error) { return false, nil },
		WarnOfGaps:         func(context.Context, string, time.Time, store.Voice) (bool, error) { return false, nil },
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx) }()
	last := <-inbox.times
	for i := range 100 {
		now := <-inbox.times
		if !now.After(last) {
			t.Fatalf("batch %d has the time %v, and the one before %v", i, now, last)
		}
		last = now
	}
	ready := func() bool {
		w := httptest.NewRecorder()
		health.Ready(w, httptest.NewRequest("GET", "/readyz", nil))
		return w.Code == 200
	}
	for tries := 0; !ready(); tries++ { // the timers have a loop of their own
		if tries == 10_000 {
			t.Fatal("the role is not ready")
		}
		<-inbox.times
	}
	if len(maintained) != 1 {
		t.Errorf("the partitions were maintained %d times, want once", len(maintained))
	}
	stop()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("Run returned %v", err)
	}
}

type noTimers struct{}

func (noTimers) DueTimers(context.Context, string, time.Time, []string, store.Timer, int32) ([]store.Timer, error) {
	return nil, nil
}

func (noTimers) ExecuteTimer(context.Context, string, store.Timer, time.Time, func(*store.Store) error) (bool, error) {
	return false, nil
}

func TestRunMaintainsPartitionsAndSurvivesErrors(t *testing.T) {
	fake := clock.NewFake(start)
	var partitions, records, checks []time.Duration
	ticks := 0
	e := &Engine{
		Clock:  fake,
		Timers: noTimers{},
		Logger: slog.New(slog.DiscardHandler),
		Inbox: inboxFunc(func() (int, error) {
			ticks++
			if ticks == 2 {
				return 0, errors.New("the database is away")
			}
			return 0, nil
		}),
		MaintainPartitions: func(_ context.Context, now time.Time) error {
			partitions = append(partitions, now.Sub(start))
			if len(partitions) == 1 {
				return errors.New("the lock is taken")
			}
			return nil
		},
		RecordShifts: func(_ context.Context, _ string, now time.Time) (bool, error) {
			records = append(records, now.Sub(start))
			if len(records) == 1 {
				return false, errors.New("the log is broken")
			}
			return len(records) == 2, nil
		},
		WarnOfGaps: func(_ context.Context, _ string, now time.Time, _ store.Voice) (bool, error) {
			checks = append(checks, now.Sub(start))
			if len(checks) == 1 {
				return false, errors.New("the schedule is locked")
			}
			return len(checks) == 2, nil
		},
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx) }()
	for _, step := range []time.Duration{time.Second, time.Second, time.Hour, time.Minute} {
		fake.BlockUntil(2) // the inbox and the timers
		fake.Advance(step)
	}
	fake.BlockUntil(2)
	stop()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("Run returned %v", err)
	}
	if ticks != 5 {
		t.Errorf("%d ticks, want 5", ticks)
	}
	// After the failure nobody looks for a minute, and alerts go on. A
	// schedule with work is followed by the next one at once.
	later := time.Hour + 2*time.Second
	if !slices.Equal(records, []time.Duration{0, later, later, later + time.Minute}) {
		t.Errorf("shifts recorded after %v", records)
	}
	if !slices.Equal(checks, records) {
		t.Errorf("gaps looked for after %v", checks)
	}
	// Partitions: after the failure they are tried again, then each hour.
	if !slices.Equal(partitions, []time.Duration{0, later}) {
		t.Errorf("partitions maintained after %v", partitions)
	}
}
