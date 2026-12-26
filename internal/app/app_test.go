// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

func TestParseRoles(t *testing.T) {
	tests := []struct {
		list    string
		want    []Role
		wantErr string
	}{
		{list: "ingest,engine,notifier,api", want: AllRoles()},
		{list: "api", want: []Role{API}},
		{list: " engine , notifier ", want: []Role{Engine, Notifier}},
		{list: "", wantErr: `unknown role ""`},
		{list: "engine,", wantErr: `unknown role ""`},
		{list: "worker", wantErr: "ingest,engine,notifier,api"},
		{list: "Engine", wantErr: `unknown role "Engine"`},
		{list: "engine,engine", wantErr: "named twice"},
	}
	for _, tt := range tests {
		t.Run(tt.list, func(t *testing.T) {
			got, err := ParseRoles(tt.list)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want one with %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("ParseRoles = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

// start runs a supervisor on a simulated clock. The returned function stops
// it and gives back the log.
func start(t *testing.T, roles map[Role]RunFunc) (*clock.Fake, func() string) {
	t.Helper()
	fake := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	var log bytes.Buffer
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = Supervisor{Clock: fake, Logger: slog.New(slog.NewJSONHandler(&log, nil))}.Run(ctx, roles)
	}()
	return fake, func() string {
		cancel()
		<-done
		return log.String()
	}
}

func untilStopped(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestAPanicRestartsOnlyItsOwnRole(t *testing.T) {
	var notifierRuns, engineRuns atomic.Int32
	restarted := make(chan struct{})
	fake, stop := start(t, map[Role]RunFunc{
		Engine: func(ctx context.Context) error {
			engineRuns.Add(1)
			return untilStopped(ctx)
		},
		Notifier: func(ctx context.Context) error {
			if notifierRuns.Add(1) == 1 {
				panic("broken channel")
			}
			close(restarted)
			return untilStopped(ctx)
		},
	})

	fake.BlockUntil(1)
	fake.Advance(firstRestartWait)
	<-restarted
	log := stop()

	if got := engineRuns.Load(); got != 1 {
		t.Errorf("the engine ran %d times, want 1", got)
	}
	for _, want := range []string{`"role":"notifier"`, "panic: broken channel", "app_test.go", "role stopped"} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q:\n%s", want, log)
		}
	}
}

func TestAFatalErrorEndsEveryRole(t *testing.T) {
	cause := errors.New("wrong key")
	var log bytes.Buffer
	err := Supervisor{Clock: clock.NewSystem(), Logger: slog.New(slog.NewJSONHandler(&log, nil))}.Run(t.Context(), map[Role]RunFunc{
		Engine: untilStopped,
		API:    func(context.Context) error { return errors.Join(Fatal(cause), errors.New("and more")) },
	})
	if !errors.Is(err, cause) {
		t.Errorf("Run = %v, want %v", err, cause)
	}
	if strings.Contains(log.String(), "restarting") {
		t.Errorf("a role was started again:\n%s", log.String())
	}
}

func TestARoleThatKeepsFailingWaitsLonger(t *testing.T) {
	for name, fail := range map[string]RunFunc{
		"error":             func(context.Context) error { return errors.New("no database") },
		"unexpected return": func(context.Context) error { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			var runs atomic.Int32
			fake, stop := start(t, map[Role]RunFunc{Engine: func(ctx context.Context) error {
				runs.Add(1)
				return fail(ctx)
			}})
			for i, wait := range []time.Duration{1, 2, 4, 8, 16, 30, 30} {
				fake.BlockUntil(1)
				if got := runs.Load(); got != int32(i+1) {
					t.Fatalf("before wait %d: %d runs, want %d", i, got, i+1)
				}
				fake.Advance(wait*time.Second - time.Nanosecond)
				fake.BlockUntil(1)
				if got := runs.Load(); got != int32(i+1) {
					t.Fatalf("the role restarted before %d seconds", wait)
				}
				fake.Advance(time.Nanosecond)
				for runs.Load() == int32(i+1) {
					fake.BlockUntil(1)
				}
			}
			stop()
		})
	}
}

func TestTheWaitStartsOverAfterAGoodRun(t *testing.T) {
	var runs atomic.Int32
	var fake *clock.Fake
	ready := make(chan struct{})
	fake, stop := start(t, map[Role]RunFunc{Engine: func(ctx context.Context) error {
		<-ready
		if runs.Add(1) == 3 {
			fake.Advance(maxRestartWait + time.Second) // a long run without trouble
		}
		return errors.New("lost the database")
	}})
	close(ready)
	for _, wait := range []time.Duration{1, 2} {
		fake.BlockUntil(1)
		fake.Advance(wait * time.Second)
	}
	for runs.Load() < 3 {
		time.Sleep(time.Millisecond) //nolint:forbidigo // waits for a real goroutine, not for simulated time
	}
	fake.BlockUntil(1)
	log := stop()
	if got := strings.Count(log, `"restart_in_seconds":1}`); got != 2 {
		t.Errorf("%d waits of one second, want 2:\n%s", got, log)
	}
}

func TestAFailureWhileStoppingIsLogged(t *testing.T) {
	_, stop := start(t, map[Role]RunFunc{Ingest: func(ctx context.Context) error {
		<-ctx.Done()
		return errors.New("could not flush the inbox")
	}})
	if log := stop(); !strings.Contains(log, "could not flush the inbox") {
		t.Errorf("the log lacks the failure:\n%s", log)
	}
}

// EXC-412: the work in progress has 25 seconds after SIGTERM, and no more.
func TestTheTimeToStopIsLimited(t *testing.T) {
	for name, tt := range map[string]struct {
		takes time.Duration
		want  error
	}{
		"done in time": {DrainLimit - time.Millisecond, nil},
		"too long":     {DrainLimit + time.Millisecond, ErrDrain},
	} {
		t.Run(name, func(t *testing.T) {
			fake := clock.NewFake(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
			ctx, sigterm := context.WithCancel(t.Context())
			result := make(chan error, 1)
			go func() {
				result <- Supervisor{Clock: fake, Logger: slog.New(slog.DiscardHandler), Drain: DrainLimit}.Run(ctx, map[Role]RunFunc{
					Engine: untilStopped,
					Notifier: func(ctx context.Context) error {
						<-ctx.Done()
						return fake.Sleep(context.WithoutCancel(ctx), tt.takes) // a send that nothing stops
					},
				})
			}()
			sigterm()
			fake.BlockUntil(2) // the send, and the limit
			fake.Advance(min(tt.takes, DrainLimit) - time.Millisecond)
			select {
			case err := <-result:
				t.Fatalf("stopped before the work was done: %v", err)
			default:
			}
			fake.Advance(time.Millisecond)
			if err := <-result; !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
}
