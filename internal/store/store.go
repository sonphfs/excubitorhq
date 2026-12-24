// SPDX-License-Identifier: Apache-2.0

// Package store holds every business query. Each one takes the organization
// first (ADR-0009) and the time as an argument (ADR-0012).
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store runs queries on one pool.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a store on pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Integration names one alert source of one organization.
type Integration struct {
	OrganizationID string
	ID             string
}

// Default is the only integration until integrations can be managed (M1a).
// The fixed identifiers let every process find it without asking.
var Default = Integration{
	OrganizationID: "00000000-0000-4000-8000-000000000001",
	ID:             "00000000-0000-4000-8000-000000000002",
}

// EnsureDefault creates the default organization and integration if they are
// missing.
func (s *Store) EnsureDefault(ctx context.Context, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO organization (id, name, created_at, updated_at)
		VALUES ($1, 'Default', $2, $2)
		ON CONFLICT (id) DO NOTHING`, Default.OrganizationID, now)
	if err != nil {
		return fmt.Errorf("create the default organization: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO integration (organization_id, id, name, source_type, created_at, updated_at)
		VALUES ($1, $2, 'Default', 'generic', $3, $3)
		ON CONFLICT (organization_id, id) DO NOTHING`, Default.OrganizationID, Default.ID, now)
	if err != nil {
		return fmt.Errorf("create the default integration: %w", err)
	}
	return nil
}

// InsertEvent stores a payload as it was received. When it returns without
// an error, the event is committed.
func (s *Store) InsertEvent(ctx context.Context, i Integration, receivedAt time.Time, contentType string, payload []byte) (int64, error) {
	hash := sha256.Sum256(payload)
	if payload == nil {
		payload = []byte{} // nil would be stored as NULL
	}
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO alert_event
			(organization_id, integration_id, received_at, content_type, payload_size, payload_hash, raw_payload)
		VALUES ($1, $2, $3, nullif($4, ''), $5, $6, $7)
		RETURNING id`,
		i.OrganizationID, i.ID, receivedAt, contentType, len(payload), hash[:], payload).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("store the event: %w", err)
	}
	return id, nil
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
func (s *Store) ProcessInbox(ctx context.Context, organizationID string, now time.Time, limit int, decide func(Event) Decision) (int, error) {
	var count int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var integrationID string
		err := tx.QueryRow(ctx, `
			SELECT i.id FROM integration i
			WHERE i.organization_id = $1 AND EXISTS (
				SELECT FROM alert_event e
				WHERE e.organization_id = i.organization_id AND e.integration_id = i.id AND e.processed_at IS NULL)
			ORDER BY i.id LIMIT 1
			FOR NO KEY UPDATE OF i SKIP LOCKED`, organizationID).Scan(&integrationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT id, received_at, raw_payload FROM alert_event
			WHERE organization_id = $1 AND integration_id = $2 AND processed_at IS NULL
			ORDER BY id LIMIT $3`, organizationID, integrationID, limit)
		if err != nil {
			return err
		}
		events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
		if err != nil {
			return err
		}
		for _, event := range events {
			if err := saveDecision(ctx, tx, organizationID, now, event, decide(event)); err != nil {
				return err
			}
		}
		count = len(events)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("process the inbox: %w", err)
	}
	return count, nil
}

func saveDecision(ctx context.Context, tx pgx.Tx, organizationID string, now time.Time, e Event, d Decision) error {
	outcome := "applied"
	if d.MappingError != "" {
		outcome = "unmappable"
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO notification (organization_id, id, alert_event_id, alert_event_received_at,
			channel, recipient, message, next_attempt_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		ON CONFLICT ON CONSTRAINT notification_once_key DO NOTHING`,
		organizationID, newID(), e.ID, e.ReceivedAt, d.Channel, d.Recipient, d.Message, now); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE alert_event SET processed_at = $4, outcome = $5, mapping_error = nullif($6, '')
		WHERE organization_id = $1 AND id = $2 AND received_at = $3`,
		organizationID, e.ID, e.ReceivedAt, now, outcome, d.MappingError)
	return err
}

// Notification is a row of the outbox that this process may send.
type Notification struct {
	ID        string
	Channel   string
	Recipient string
	Message   string
	Attempt   int    // 1 for the first try
	Lease     string // proves the claim to MarkSent and the others
}

// ClaimNotifications takes up to limit notifications that are due, and those
// whose sender disappeared: a lease that ran out counts as due (ADR-0006).
func (s *Store) ClaimNotifications(ctx context.Context, organizationID string, now time.Time, lease time.Duration, limit int) ([]Notification, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE notification n
		SET status = 'sending', attempt_count = n.attempt_count + 1, lease_owner = $3, lease_expires_at = $4
		FROM (
			SELECT id FROM notification
			WHERE organization_id = $1
			  AND (status = 'pending' AND next_attempt_at <= $2 OR status = 'sending' AND lease_expires_at <= $2)
			ORDER BY next_attempt_at, id LIMIT $5
			FOR UPDATE SKIP LOCKED
		) due
		WHERE n.organization_id = $1 AND n.id = due.id
		RETURNING n.id, n.channel, n.recipient, n.message, n.attempt_count, n.lease_owner`,
		organizationID, now, newID(), now.Add(lease), limit)
	if err != nil {
		return nil, fmt.Errorf("claim notifications: %w", err)
	}
	claimed, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Notification])
	if err != nil {
		return nil, fmt.Errorf("claim notifications: %w", err)
	}
	return claimed, nil
}

// ErrLeaseLost means that another process has taken over the notification.
var ErrLeaseLost = errors.New("the lease on the notification was lost")

// MarkSent records that the provider accepted the message.
func (s *Store) MarkSent(ctx context.Context, organizationID string, n Notification, now time.Time, providerMessageID string) error {
	return s.finish(ctx, `
		UPDATE notification
		SET status = 'sent', sent_at = $4, provider_message_id = $5, last_error = NULL,
		    lease_owner = NULL, lease_expires_at = NULL
		WHERE organization_id = $1 AND id = $2 AND status = 'sending' AND lease_owner = $3`,
		organizationID, n.ID, n.Lease, now, providerMessageID)
}

// MarkRetry puts the notification back in line for a later try.
func (s *Store) MarkRetry(ctx context.Context, organizationID string, n Notification, nextAttempt time.Time, reason string) error {
	return s.finish(ctx, `
		UPDATE notification
		SET status = 'pending', next_attempt_at = $4, last_error = $5,
		    lease_owner = NULL, lease_expires_at = NULL
		WHERE organization_id = $1 AND id = $2 AND status = 'sending' AND lease_owner = $3`,
		organizationID, n.ID, n.Lease, nextAttempt, reason)
}

// MarkFailed gives up on the notification.
func (s *Store) MarkFailed(ctx context.Context, organizationID string, n Notification, now time.Time, reason string) error {
	return s.finish(ctx, `
		UPDATE notification
		SET status = 'failed', failed_at = $4, last_error = $5,
		    lease_owner = NULL, lease_expires_at = NULL
		WHERE organization_id = $1 AND id = $2 AND status = 'sending' AND lease_owner = $3`,
		organizationID, n.ID, n.Lease, now, reason)
}

func (s *Store) finish(ctx context.Context, sql string, args ...any) error {
	tag, err := s.pool.Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("record the result of a notification: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrLeaseLost
	}
	return nil
}

// newID returns a random UUID (version 4).
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails: it ends the process instead
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
