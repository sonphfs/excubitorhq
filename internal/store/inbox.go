// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// InsertEvent stores a payload as it was received. When it returns without
// an error, the event is committed.
func (s *Store) InsertEvent(ctx context.Context, i Integration, receivedAt time.Time, contentType string, payload []byte) (int64, error) {
	if len(payload) > math.MaxInt32 {
		return 0, errors.New("store the event: the payload is too large")
	}
	if payload == nil {
		payload = []byte{} // nil would be stored as NULL
	}
	hash := sha256.Sum256(payload)
	event, err := s.queries.InsertEvent(ctx, gen.InsertEventParams{
		OrganizationID: i.OrganizationID, IntegrationID: i.ID, ReceivedAt: receivedAt, ContentType: orNull(contentType),
		PayloadHash: hash[:], RawPayload: payload,
		PayloadSize: int32(len(payload)), //nolint:gosec // checked above
	})
	if err != nil {
		return 0, fmt.Errorf("store the event: %w", err)
	}
	return event.ID, nil
}

// Event is an unprocessed row of the inbox.
type Event struct {
	ID         int64
	ReceivedAt time.Time
	Payload    []byte
}

// Decision is what the engine makes of an event.
type Decision struct {
	MappingError string // set when the payload could not be read
	Channel      string
	Recipient    string
	Message      string
}

// ProcessInbox takes one integration with unprocessed events, asks decide
// about each event in the order of arrival, and stores the notifications.
// All of it is one transaction: after a crash the events are still
// unprocessed. The integration stays locked meanwhile, so that two engines
// never mix up its order. It returns the number of events, 0 if there is
// nothing to do.
func (s *Store) ProcessInbox(ctx context.Context, organizationID string, now time.Time, limit int32, decide func(Event) Decision) (int, error) {
	count := 0
	err := s.inTx(ctx, func(q *gen.Queries) error {
		integrationID, err := q.LockIntegrationWithEvents(ctx, organizationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		rows, err := q.ListUnprocessedEvents(ctx, gen.ListUnprocessedEventsParams{
			OrganizationID: organizationID, IntegrationID: integrationID, MaxRows: limit,
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			event := Event{ID: row.ID, ReceivedAt: row.ReceivedAt, Payload: row.RawPayload}
			if err := saveDecision(ctx, q, organizationID, now, event, decide(event)); err != nil {
				return err
			}
		}
		count = len(rows)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("process the inbox: %w", err)
	}
	return count, nil
}

func saveDecision(ctx context.Context, q *gen.Queries, organizationID string, now time.Time, e Event, d Decision) error {
	err := q.InsertNotification(ctx, gen.InsertNotificationParams{
		OrganizationID: organizationID, ID: newID(), AlertEventID: e.ID, AlertEventReceivedAt: e.ReceivedAt,
		Channel: d.Channel, Recipient: d.Recipient, Message: d.Message, CreatedAt: now,
	})
	if err != nil {
		return err
	}
	outcome := "applied"
	if d.MappingError != "" {
		outcome = "unmappable"
	}
	return q.MarkEventProcessed(ctx, gen.MarkEventProcessedParams{
		OrganizationID: organizationID, ID: e.ID, ReceivedAt: e.ReceivedAt,
		ProcessedAt: &now, Outcome: &outcome, MappingError: orNull(d.MappingError),
	})
}
