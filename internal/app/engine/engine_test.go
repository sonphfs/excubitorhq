// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var start = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

func TestEveryPayloadBecomesAMessage(t *testing.T) {
	e := &Engine{ChatID: "42"}
	for _, tt := range []struct {
		payload, wantText, wantProblem string
	}{
		{`{"title":"Disk is full","severity":"critical"}`, "Disk is full", ""},
		{`{"title":" a\u0000b "}`, "ab", ""},
		{`{"title":""}`, "could not be read", "missing or empty"},
		{`{}`, "could not be read", "missing or empty"},
		{`{"title":5}`, "could not be read", "not a JSON object"},
		{`[1]`, "could not be read", "not a JSON object"},
		{`not json`, "could not be read", "not a JSON object"},
		{``, "could not be read", "not a JSON object"},
	} {
		d := e.decide(store.Event{ReceivedAt: start, Payload: []byte(tt.payload)})
		if d.Recipient != "42" || d.Channel != "telegram" || !strings.HasPrefix(d.Message, "FIRING\n") ||
			!strings.Contains(d.Message, tt.wantText) || !strings.Contains(d.Message, "2027-01-04 09:00:00 UTC") {
			t.Errorf("%s: %+v", tt.payload, d)
		}
		if (d.MappingError == "") != (tt.wantProblem == "") || !strings.Contains(d.MappingError, tt.wantProblem) {
			t.Errorf("%s: mapping error %q, want %q", tt.payload, d.MappingError, tt.wantProblem)
		}
	}
}

type inboxFunc func() (int, error)

func (f inboxFunc) ProcessInbox(context.Context, string, time.Time, int32, func(store.Event) store.Decision) (int, error) {
	return f()
}

func TestRunCreatesPartitionsEveryHourAndSurvivesErrors(t *testing.T) {
	fake := clock.NewFake(start)
	var partitions []time.Time
	var records []time.Duration
	ticks := 0
	e := &Engine{
		Clock:  fake,
		Logger: slog.New(slog.DiscardHandler),
		Inbox: inboxFunc(func() (int, error) {
			ticks++
			if ticks == 2 {
				return 0, errors.New("the database is away")
			}
			return 0, nil
		}),
		EnsurePartitions: func(_ context.Context, now time.Time) error {
			partitions = append(partitions, now)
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
	for _, step := range []time.Duration{time.Second, time.Second, time.Hour} {
		fake.BlockUntil(1)
		fake.Advance(step)
	}
	fake.BlockUntil(1)
	stop()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("Run returned %v", err)
	}
	if ticks != 4 {
		t.Errorf("%d ticks, want 4", ticks)
	}
	// After the failure nobody looks for a minute, and alerts go on. A
	// schedule with work is followed by the next one at once.
	later := time.Hour + 2*time.Second
	if !slices.Equal(records, []time.Duration{0, later, later}) {
		t.Errorf("shifts recorded after %v", records)
	}
	if len(partitions) != 2 || partitions[1].Sub(partitions[0]) != time.Hour+2*time.Second {
		t.Errorf("partitions created at %v", partitions)
	}
}
