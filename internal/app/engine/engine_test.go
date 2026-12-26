// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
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

// noTimers is a store without any timer.
type noTimers struct{}

func (noTimers) DueTimers(context.Context, string, time.Time, []string, store.Timer, int32) ([]store.Timer, error) {
	return nil, nil
}

func (noTimers) ExecuteTimer(context.Context, string, store.Timer, time.Time, func(*store.Store) error) (bool, error) {
	return false, nil
}

func TestRunMaintainsPartitionsAndSurvivesErrors(t *testing.T) {
	fake := clock.NewFake(start)
	var partitions, records []time.Duration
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
	// Partitions: after the failure they are tried again, then each hour.
	if !slices.Equal(partitions, []time.Duration{0, later}) {
		t.Errorf("partitions maintained after %v", partitions)
	}
}
