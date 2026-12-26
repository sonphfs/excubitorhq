// SPDX-License-Identifier: Apache-2.0

// Package app runs the roles of the server in one process (ADR-0002). It
// holds wiring only; the work of each role lives in its own packages.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
)

// Role is one of the four parts of the server.
type Role string

// The roles of ADR-0002.
const (
	Ingest   Role = "ingest"   // receives alerts and stores them
	Engine   Role = "engine"   // groups alerts, escalates, runs timers
	Notifier Role = "notifier" // sends notifications
	API      Role = "api"      // REST API, web UI and inbound chat
)

// AllRoles returns every role, in the order in which alerts pass them.
func AllRoles() []Role {
	return []Role{Ingest, Engine, Notifier, API}
}

// ParseRoles reads a comma-separated list of roles. It rejects an empty
// list, an unknown role and a role named twice, because each of them is
// more likely a mistake in a deployment than a wish.
func ParseRoles(list string) ([]Role, error) {
	var roles []Role
	for name := range strings.SplitSeq(list, ",") {
		role := Role(strings.TrimSpace(name))
		if !slices.Contains(AllRoles(), role) {
			return nil, fmt.Errorf("unknown role %q; the roles are %s", role, JoinRoles(AllRoles()))
		}
		if slices.Contains(roles, role) {
			return nil, fmt.Errorf("role %q is named twice", role)
		}
		roles = append(roles, role)
	}
	return roles, nil
}

// JoinRoles is the inverse of ParseRoles.
func JoinRoles(roles []Role) string {
	names := make([]string, len(roles))
	for i, role := range roles {
		names[i] = string(role)
	}
	return strings.Join(names, ",")
}

// RunFunc does the work of a role until ctx ends.
type RunFunc func(ctx context.Context) error

// Wait times before a role that stopped is started again.
const (
	firstRestartWait = time.Second
	maxRestartWait   = 30 * time.Second
)

// Supervisor keeps roles running. A role that panics or returns is started
// again after a wait, and the other roles do not notice.
type Supervisor struct {
	Clock  clock.Clock
	Logger *slog.Logger
	// Drain is how long the roles may finish their work after ctx has ended. 0
	// is no limit.
	Drain time.Duration
}

// DrainLimit is the Drain of a server. It is below the 30 seconds after which
// Kubernetes kills a container that was told to stop.
const DrainLimit = 25 * time.Second

// ErrDrain means that a role was still at work at the end of the drain time.
var ErrDrain = errors.New("work was still in progress when the time to stop was over")

type fatalError struct{ error }

func (e fatalError) Unwrap() error { return e.error }

// Fatal marks an error of a role that no restart can cure, such as a wrong
// setting. It ends all roles.
func Fatal(err error) error { return fatalError{err} }

// Run starts every role and returns when all of them have stopped: nil after
// ctx has ended, or the first error marked with Fatal. If a role takes longer
// than Drain to stop, Run leaves it behind and returns ErrDrain too.
func (s Supervisor) Run(ctx context.Context, roles map[Role]RunFunc) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	for role, run := range roles {
		wg.Go(func() {
			if err := s.keepRunning(ctx, role, run); err != nil {
				cancel(err)
			}
		})
	}
	working, stopped := context.WithCancel(context.WithoutCancel(ctx))
	go func() { wg.Wait(); stopped() }()
	<-ctx.Done() // a role returns only then
	var late error
	if s.Drain > 0 && s.Clock.Sleep(working, s.Drain) == nil {
		late = ErrDrain
	} else {
		<-working.Done()
	}
	if err, fatal := errors.AsType[fatalError](context.Cause(ctx)); fatal {
		return errors.Join(err, late)
	}
	return late
}

func (s Supervisor) keepRunning(ctx context.Context, role Role, run RunFunc) error {
	logger := s.Logger.With("role", string(role))
	wait := firstRestartWait
	for {
		logger.Info("role started")
		started := s.Clock.Now()
		err := runOnce(ctx, run)
		if ctx.Err() != nil {
			if err != nil && !errors.Is(err, ctx.Err()) {
				logger.Error("role failed while stopping", errorAttrs(err)...)
				return nil
			}
			logger.Info("role stopped")
			return nil
		}
		if _, fatal := errors.AsType[fatalError](err); fatal {
			return err
		}

		// A role that ran well for a while starts from a short wait again.
		if s.Clock.Now().Sub(started) > maxRestartWait {
			wait = firstRestartWait
		}
		logger.Error("role failed, restarting", append(errorAttrs(err), "restart_in_seconds", wait.Seconds())...)
		if s.Clock.Sleep(ctx, wait) != nil {
			logger.Info("role stopped")
			return nil
		}
		wait = min(2*wait, maxRestartWait)
	}
}

// panicError carries a recovered panic with the stack where it happened.
type panicError struct {
	value any
	stack []byte
}

func (e *panicError) Error() string { return fmt.Sprintf("panic: %v", e.value) }

var errReturned = errors.New("the role returned before the server stopped")

// runOnce turns a panic, or a return that nobody asked for, into an error.
func runOnce(ctx context.Context, run RunFunc) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = &panicError{value: value, stack: debug.Stack()}
		}
	}()
	if err := run(ctx); err != nil {
		return err
	}
	if ctx.Err() == nil {
		return errReturned
	}
	return nil
}

func errorAttrs(err error) []any {
	attrs := []any{"error", err.Error()}
	if p, ok := errors.AsType[*panicError](err); ok {
		attrs = append(attrs, "stack", string(p.stack))
	}
	return attrs
}
