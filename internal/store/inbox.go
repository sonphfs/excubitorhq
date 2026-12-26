// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/routing"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// maxContentType is how much of the header is kept. It is only a hint for a
// person who looks at a payload.
const maxContentType = 200

// NewEvent is a payload as it was received.
type NewEvent struct {
	IntegrationID string
	ReceivedAt    time.Time
	ContentType   string
	Payload       []byte
}

// InsertEvents stores events of one organization in one transaction and
// returns their IDs, which are in the order of the events. When it returns
// without an error, the events are committed.
func (s *Store) InsertEvents(ctx context.Context, organizationID string, events []NewEvent) ([]int64, error) {
	p := gen.InsertEventsParams{OrganizationID: organizationID}
	keys := make([]bodyKey, len(events))
	for i, e := range events {
		if len(e.Payload) > math.MaxInt32 {
			return nil, errors.New("store the events: a payload is too large")
		}
		payload := e.Payload
		if payload == nil {
			payload = []byte{} // nil would be stored as NULL
		}
		hash := sha256.Sum256(payload)
		p.IntegrationIds = append(p.IntegrationIds, e.IntegrationID)
		p.ReceivedAt = append(p.ReceivedAt, e.ReceivedAt)
		p.ContentTypes = append(p.ContentTypes, storable(e.ContentType, maxContentType))
		p.PayloadSizes = append(p.PayloadSizes, int32(len(payload))) //nolint:gosec // checked above
		p.PayloadHashes = append(p.PayloadHashes, hash[:])
		p.RawPayloads = append(p.RawPayloads, payload)
		keys[i] = bodyKeyOf(organizationID, e, hash)
		body := s.bodies.get(keys[i])
		p.BodyEventIds = append(p.BodyEventIds, body.id)
		p.BodyReceivedAt = append(p.BodyReceivedAt, body.receivedAt)
		if day := keys[i].day; i == 0 || day.Before(p.BodiesFrom) {
			p.BodiesFrom = day
		}
		if end := keys[i].day.AddDate(0, 0, 1); end.After(p.BodiesUntil) {
			p.BodiesUntil = end
		}
	}
	rows, err := s.queries.InsertEvents(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("store the events: %w", err)
	}
	if len(rows) != len(events) {
		return nil, fmt.Errorf("store the events: %d of %d were stored", len(rows), len(events))
	}
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
		if row.HoldsBody {
			s.bodies.put(keys[i], bodyRow{row.ID, events[i].ReceivedAt})
		}
	}
	return ids, nil
}

// storable makes a text from outside acceptable to PostgreSQL, which refuses
// a zero byte and what is not UTF-8. One such text would fail a whole batch.
func storable(text string, limit int) string {
	return strings.ToValidUTF8(strings.ReplaceAll(text[:min(len(text), limit)], "\x00", ""), "")
}

// Event is an unprocessed row of the inbox.
type Event struct {
	ID            int64
	IntegrationID string
	ReceivedAt    time.Time
	Payload       []byte
	// How the integration reads it.
	SourceType        string
	MappingExpression string // empty if the source type decides
}

// Decision is what the engine makes of an event.
type Decision struct {
	Alert        *Alert // nil if there is none
	MappingError string // set when the payload could not be read
	// Whom to tell, and what. An event that only repeats what is known is
	// not told. One without an alert always is. If there is an
	// escalation policy, that decides whom an alert pages, in the words of
	// Voice.Texts; the shared channel of the team gets the other messages.
	Voice
	Message string
	// Route chooses the policy of an alert that starts to fire. The team that
	// owns the service may be at work or not. Nil stands for the default route.
	Route func(rules []routing.Rule, atWork bool) routing.Choice
}

// source is where the events of one transaction come from.
type source struct {
	id       string
	policyID *string // the default route
	rules    []routing.Rule
}

// ProcessInbox takes one integration with unprocessed events, asks decide
// about each event in the order of arrival, and stores the alert groups and
// the notifications.
// All of it is one transaction: after a crash the events are still
// unprocessed. The integration stays locked meanwhile, so that two engines
// never mix up its order. It returns the number of events, 0 if there is
// nothing to do.
func (s *Store) ProcessInbox(ctx context.Context, organizationID string, now time.Time, limit int32, decide func(Event) Decision) (int, error) {
	count := 0
	err := s.InTx(ctx, func(tx *Store) error {
		q := tx.queries
		integration, err := q.LockIntegrationWithEvents(ctx, organizationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		rows, err := q.ListUnprocessedEvents(ctx, gen.ListUnprocessedEventsParams{
			OrganizationID: organizationID, IntegrationID: integration.ID, MaxRows: limit,
		})
		if err != nil {
			return err
		}
		rules, err := rulesOf(ctx, q, organizationID, integration.ID)
		if err != nil {
			return err
		}
		from := source{integration.ID, integration.EscalationPolicyID, rules[integration.ID]}
		var shared []sharedBody
		for _, row := range rows {
			if row.BodyEventID != nil {
				shared = append(shared, sharedBody{*row.BodyEventID, row.ReceivedAt})
			}
		}
		payloads, err := readBodies(ctx, q, organizationID, shared)
		if err != nil {
			return err
		}
		for _, row := range rows {
			payload := row.RawPayload
			if row.BodyEventID != nil {
				payload = payloads[*row.BodyEventID]
			}
			event := Event{
				ID: row.ID, IntegrationID: integration.ID, ReceivedAt: row.ReceivedAt, Payload: payload,
				SourceType: integration.SourceType, MappingExpression: orEmpty(integration.MappingExpression),
			}
			if err := tx.saveDecision(ctx, organizationID, from, now, event, decide(event)); err != nil {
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

// sharedBody names the row with the payload of an event that has none of its
// own. It was received on the same UTC day.
type sharedBody struct {
	id         int64
	receivedAt time.Time // of the event
}

// readBodies returns the payloads by the ID of their row.
func readBodies(ctx context.Context, q *gen.Queries, organizationID string, shared []sharedBody) (map[int64][]byte, error) {
	if len(shared) == 0 {
		return nil, nil
	}
	p := gen.ListEventBodiesParams{OrganizationID: organizationID, ReceivedFrom: dayOf(shared[0].receivedAt)}
	for _, body := range shared {
		p.Ids = append(p.Ids, body.id)
		day := dayOf(body.receivedAt)
		if day.Before(p.ReceivedFrom) {
			p.ReceivedFrom = day
		}
		if end := day.AddDate(0, 0, 1); end.After(p.ReceivedUntil) {
			p.ReceivedUntil = end
		}
	}
	rows, err := q.ListEventBodies(ctx, p)
	if err != nil {
		return nil, err
	}
	payloads := make(map[int64][]byte, len(rows))
	for _, row := range rows {
		payloads[row.ID] = row.RawPayload
	}
	return payloads, nil
}

func (s *Store) saveDecision(ctx context.Context, organizationID string, from source, now time.Time, e Event, d Decision) error {
	q := s.queries
	policyID := from.policyID
	var normalized []byte
	c := change{news: true}
	if d.Alert != nil {
		var err error
		if normalized, err = json.Marshal(d.Alert); err != nil {
			return err
		}
		if c, err = applyAlert(ctx, q, organizationID, from.id, now, e.ReceivedAt, d.Alert); err != nil {
			return err
		}
		if c.policyID != nil {
			policyID = c.policyID
		}
	}
	isPage := d.Alert != nil && d.Alert.Status != resolved
	if isPage && c.news {
		var err error
		if policyID, err = s.route(ctx, organizationID, from, *c.groupID, now, d); err != nil {
			return err
		}
	}
	if d.Alert != nil && !isPage && c.groupID != nil {
		if err := s.endRun(ctx, organizationID, *c.groupID, resolved, now); err != nil {
			return err
		}
	}
	switch {
	case !c.news || c.suppressed:
	case isPage && policyID != nil:
		if err := s.page(ctx, organizationID, *c.groupID, policyID, now, d.Voice, &e.ReceivedAt, nil); err != nil {
			return err
		}
	default:
		var pagesFor, chatID *string
		if isPage {
			pagesFor = c.groupID
		}
		if policyID != nil {
			var err error
			if chatID, d.Channel, d.Recipient, err = s.sharedChannel(ctx, organizationID, from.id, policyID, d.Voice); err != nil {
				return err
			}
		}
		rows, err := q.InsertNotification(ctx, gen.InsertNotificationParams{
			OrganizationID: organizationID, ID: newID(), AlertEventID: &e.ID, AlertEventReceivedAt: &e.ReceivedAt, AlertGroupID: pagesFor, ChatChannelID: chatID,
			Channel: d.Channel, Recipient: d.Recipient, Message: d.Message, CreatedAt: now,
		})
		if err = s.countCreated(d.Channel, rows, err); err != nil {
			return err
		}
	}
	outcome := "applied"
	if d.MappingError != "" {
		outcome = "unmappable"
	}
	return q.MarkEventProcessed(ctx, gen.MarkEventProcessedParams{
		OrganizationID: organizationID, ID: e.ID, ReceivedAt: e.ReceivedAt,
		ProcessedAt: &now, Outcome: &outcome, Normalized: normalized, MappingError: orNull(d.MappingError), AlertGroupID: c.groupID,
	})
}

// route returns the policy for a group that starts to fire, and keeps it with
// the group.
func (s *Store) route(ctx context.Context, organizationID string, from source, groupID string, now time.Time, d Decision) (*string, error) {
	var chosen *string
	if len(from.rules) > 0 && d.Route != nil {
		atWork, err := s.atWork(ctx, organizationID, from.id, now)
		if err != nil {
			return nil, err
		}
		if choice := d.Route(from.rules, atWork); choice.Rule != routing.Default {
			chosen = &choice.PolicyID
		}
	}
	if err := s.queries.SetGroupPolicy(ctx, gen.SetGroupPolicyParams{OrganizationID: organizationID, ID: groupID, EscalationPolicyID: chosen}); err != nil {
		return nil, err
	}
	if chosen == nil {
		return from.policyID, nil
	}
	return chosen, nil
}

// atWork says whether the team that owns the service of an integration works
// now.
func (s *Store) atWork(ctx context.Context, organizationID, integrationID string, now time.Time) (bool, error) {
	next, err := s.nextWork(ctx, organizationID, integrationID, now)
	return next.Equal(now), err
}

// nextWork returns the first instant not before now at which the team that
// owns the service of an integration works. It is now for a team without
// working hours, and zero if none come.
func (s *Store) nextWork(ctx context.Context, organizationID, integrationID string, now time.Time) (time.Time, error) {
	stored, err := s.queries.GetHoursOfIntegration(ctx, gen.GetHoursOfIntegrationParams{OrganizationID: organizationID, ID: integrationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return now, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	hours, err := toHours(stored)
	if err != nil {
		return time.Time{}, err
	}
	return hours.Next(now)
}

// UnmappableEvent is an event whose payload could not be read.
type UnmappableEvent struct {
	ID          int64
	ReceivedAt  time.Time
	ContentType string // may be empty
	PayloadSize int32
	Error       string
	Payload     []byte // nil in a list
}

// UnmappableEvents returns up to limit events of an integration with an ID
// below before, the newest first.
func (s *Store) UnmappableEvents(ctx context.Context, organizationID, integrationID string, before int64, limit int32) ([]UnmappableEvent, error) {
	rows, err := s.queries.ListUnmappableEvents(ctx, gen.ListUnmappableEventsParams{
		OrganizationID: organizationID, IntegrationID: integrationID, BeforeID: before, MaxRows: limit,
	})
	if err != nil {
		return nil, translate(err)
	}
	events := make([]UnmappableEvent, len(rows))
	for i, row := range rows {
		events[i] = UnmappableEvent{
			ID: row.ID, ReceivedAt: row.ReceivedAt.UTC(), ContentType: orEmpty(row.ContentType), PayloadSize: row.PayloadSize, Error: orEmpty(row.MappingError),
		}
	}
	return events, nil
}

// UnmappableEvent returns one event with its payload.
func (s *Store) UnmappableEvent(ctx context.Context, organizationID, integrationID string, id int64) (UnmappableEvent, error) {
	row, err := s.queries.GetUnmappableEvent(ctx, gen.GetUnmappableEventParams{OrganizationID: organizationID, IntegrationID: integrationID, ID: id})
	if err != nil {
		return UnmappableEvent{}, translate(err)
	}
	payload := row.RawPayload
	if row.BodyEventID != nil {
		payloads, err := readBodies(ctx, s.queries, organizationID, []sharedBody{{*row.BodyEventID, row.ReceivedAt}})
		if err != nil {
			return UnmappableEvent{}, translate(err)
		}
		payload = payloads[*row.BodyEventID]
	}
	return UnmappableEvent{
		ID: row.ID, ReceivedAt: row.ReceivedAt.UTC(), ContentType: orEmpty(row.ContentType), PayloadSize: row.PayloadSize, Error: orEmpty(row.MappingError),
		Payload: payload,
	}, nil
}
