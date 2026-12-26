// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Who can be the actor of an audit record.
const (
	ActorUser      = "user"
	ActorService   = "service"   // a service token
	ActorCommand   = "command"   // somebody with access to the database, through a command
	ActorAnonymous = "anonymous" // a request that has not proven who sends it
)

// The outcomes of what an audit record is about.
const (
	OutcomeDone    = "done"
	OutcomeRefused = "refused" // a wrong password
)

// AuditRecord says who changed what and when. Nothing changes or removes it
// once it is written.
type AuditRecord struct {
	ID             string // set by WriteAudit
	OrganizationID string
	At             time.Time
	Actor          string
	UserID         string // only for ActorUser
	APITokenID     string // empty if the user has a session
	Address        string
	Action         string
	Resource       string
	Outcome        string
	Detail         map[string]any // must hold no secret
}

// WriteAudit adds a record and returns it with its ID. It belongs into the
// transaction of the change that the record is about.
func (s *Store) WriteAudit(ctx context.Context, r AuditRecord) (AuditRecord, error) {
	r.ID = newID()
	if r.Detail == nil {
		r.Detail = map[string]any{}
	}
	detail, err := json.Marshal(r.Detail)
	if err != nil {
		return r, fmt.Errorf("audit record: %w", err)
	}
	err = s.queries.InsertAuditRecord(ctx, gen.InsertAuditRecordParams{
		OrganizationID: r.OrganizationID, ID: r.ID, OccurredAt: r.At, Actor: r.Actor, UserID: orNull(r.UserID), ApiTokenID: orNull(r.APITokenID),
		Address: orNull(r.Address), Action: r.Action, Resource: r.Resource, Outcome: r.Outcome, Detail: detail,
	})
	if err != nil {
		return r, fmt.Errorf("audit record: %w", err)
	}
	return r, nil
}

// auditCommand writes the record of a command that changes the database
// without the API.
func (s *Store) auditCommand(ctx context.Context, organizationID, command, resource string, now time.Time) error {
	_, err := s.WriteAudit(ctx, AuditRecord{
		OrganizationID: organizationID, At: now, Actor: ActorCommand, Action: command, Resource: resource, Outcome: OutcomeDone,
	})
	return err
}
