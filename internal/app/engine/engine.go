// SPDX-License-Identifier: Apache-2.0

// Package engine turns stored events into notifications. In this first slice
// every event becomes one message to one chat; grouping, routing and
// escalation arrive in M1a.
package engine

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/store"
)

const (
	pollInterval      = time.Second // ADR-0003
	batchSize         = 100
	partitionInterval = time.Hour // ADR-0010
	// Alerts go first: a tick records few schedules, and a failure to record
	// waits a while.
	schedulesPerTick = 20
	recordPause      = time.Minute
)

// Inbox is the part of the store that the engine uses.
type Inbox interface {
	ProcessInbox(ctx context.Context, organizationID string, now time.Time, limit int32, decide func(store.Event) store.Decision) (int, error)
}

// Engine is the work of the engine role.
type Engine struct {
	Inbox          Inbox
	Clock          clock.Clock
	Logger         *slog.Logger
	Status         *app.Status
	Hints          <-chan struct{} // announces new events; nil to poll only
	OrganizationID string
	ChatID         string // the Telegram chat that receives every alert

	// EnsurePartitions creates the partitions for the coming days.
	EnsurePartitions func(ctx context.Context, now time.Time) error
	// RecordShifts stores the shifts of one schedule that have ended. It
	// returns false if there was nothing to do.
	RecordShifts func(ctx context.Context, organizationID string, now time.Time) (bool, error)
}

// Run works until ctx ends.
func (e *Engine) Run(ctx context.Context) error {
	var nextPartitions, nextShifts time.Time
	return app.Loop(ctx, e.Clock, pollInterval, e.Hints, e.Logger, e.Status, func(ctx context.Context, now time.Time) error {
		if !now.Before(nextPartitions) {
			if err := e.EnsurePartitions(ctx, now); err != nil {
				return err
			}
			nextPartitions = now.Add(partitionInterval)
		}
		for {
			count, err := e.Inbox.ProcessInbox(ctx, e.OrganizationID, now, batchSize, e.decide)
			if err != nil {
				return err
			}
			if count == 0 {
				break
			}
			e.Logger.Info("events processed", "organization_id", e.OrganizationID, "count", count)
		}
		if !now.Before(nextShifts) {
			if err := e.recordShifts(ctx, now); err != nil {
				// The log catches up later, because the rules do not change
				// without it. That is no reason to hold up alerts.
				e.Logger.Error("shifts not recorded", "organization_id", e.OrganizationID, "error", err.Error())
				nextShifts = now.Add(recordPause)
			}
		}
		return nil
	})
}

func (e *Engine) recordShifts(ctx context.Context, now time.Time) error {
	for range schedulesPerTick {
		if found, err := e.RecordShifts(ctx, e.OrganizationID, now); err != nil || !found {
			return err
		}
	}
	return nil
}

func (e *Engine) decide(event store.Event) store.Decision {
	d := store.Decision{Channel: "telegram", Recipient: e.ChatID}
	title, problem := readTitle(event.Payload)
	if problem != "" {
		// Someone meant to raise an alarm. A page without a title is better
		// than no page.
		d.MappingError = problem
		title = "An alert arrived that could not be read: " + problem
	}
	d.Message = "FIRING\n" + title + "\n\nReceived: " + event.ReceivedAt.UTC().Format("2006-01-02 15:04:05 UTC")
	return d
}

// readTitle finds the title of a generic payload. The full mapping is
// backlog task EXC-155.
func readTitle(payload []byte) (title, problem string) {
	var fields struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(payload, &fields); err != nil {
		return "", "the payload is not a JSON object with a text field \"title\""
	}
	// PostgreSQL cannot store a zero byte in text.
	title = strings.TrimSpace(strings.ReplaceAll(fields.Title, "\x00", ""))
	if title == "" {
		return "", "the field \"title\" is missing or empty"
	}
	return title, ""
}
