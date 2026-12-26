// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// reopenWindow is how long after a resolve an alert takes back its old
// group, instead of making a new one (requirement A3).
const reopenWindow = 5 * time.Minute

// The states of an alert. A group has two more: acknowledged and snoozed.
const (
	firing       = "firing"
	resolved     = "resolved"
	acknowledged = "acknowledged"
	snoozed      = "snoozed"
)

// lowSeverity is the severity of an alert that waits for the working hours of
// its team.
const lowSeverity = "info"

// Alert is what the mapping of an integration makes of a payload.
type Alert struct {
	Title       string            `json:"title"`
	Severity    string            `json:"severity"`
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Fingerprint string            `json:"fingerprint"`
}

// change is what an alert did to its group.
type change struct {
	groupID    *string // nil if there is no group
	policyID   *string // of the route of a group that ended; nil for the default route
	news       bool    // the group began or ended, and the alert did not only repeat what is known
	suppressed bool    // nobody may hear of it
}

// applyAlert changes the group of an alert by the table in ADR-0007, and
// logs the change.
func applyAlert(ctx context.Context, q *gen.Queries, organizationID, integrationID string, now, receivedAt time.Time, a *Alert) (change, error) {
	log := func(groupID, kind string, from *string, to string) error {
		return q.LogAlertGroupEvent(ctx, gen.LogAlertGroupEventParams{
			OrganizationID: organizationID, AlertGroupID: groupID, Kind: kind, FromStatus: from, ToStatus: &to,
			ActorKind: "source", OccurredAt: receivedAt,
		})
	}
	if a.Status == resolved {
		group, err := q.ResolveAlertGroup(ctx, gen.ResolveAlertGroupParams{
			OrganizationID: organizationID, IntegrationID: integrationID, Fingerprint: a.Fingerprint, ReceivedAt: receivedAt, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return change{}, nil // nobody was told that it fired
		}
		if err != nil {
			return change{}, err
		}
		if err := markForEdit(ctx, q, organizationID, group.ID, now); err != nil {
			return change{}, err
		}
		return change{&group.ID, group.EscalationPolicyID, true, group.Suppressed}, log(group.ID, "resolved", &group.OldStatus, resolved)
	}

	labels, err := json.Marshal(a.Labels)
	if err != nil {
		return change{}, err
	}
	if a.Labels == nil {
		labels = []byte("{}")
	}
	reopened, err := q.ReopenAlertGroup(ctx, gen.ReopenAlertGroupParams{
		OrganizationID: organizationID, IntegrationID: integrationID, Fingerprint: a.Fingerprint, ResolvedAfter: receivedAt.Add(-reopenWindow),
		Title: a.Title, Severity: a.Severity, Labels: labels, ReceivedAt: receivedAt, Now: now,
	})
	if err == nil {
		return change{groupID: &reopened.ID, news: true, suppressed: reopened.Suppressed}, log(reopened.ID, "reopened", new(resolved), firing)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return change{}, err
	}
	group, err := q.UpsertAlertGroup(ctx, gen.UpsertAlertGroupParams{
		OrganizationID: organizationID, ID: newID(), IntegrationID: integrationID, Fingerprint: a.Fingerprint,
		Title: a.Title, Severity: a.Severity, Labels: labels, ReceivedAt: receivedAt, Now: now,
	})
	if err != nil {
		return change{}, err
	}
	if group.EventCount > 1 {
		if group.HeldUntil == nil || a.Severity == lowSeverity {
			return change{groupID: &group.ID}, nil // nothing new
		}
		// It became too severe to wait any longer.
		return change{groupID: &group.ID, news: true, suppressed: group.Suppressed}, q.HoldGroup(ctx, gen.HoldGroupParams{OrganizationID: organizationID, ID: group.ID, UpdatedAt: now})
	}
	return change{groupID: &group.ID, news: true, suppressed: group.Suppressed}, log(group.ID, "created", nil, firing)
}

// Response is how fast people reacted to one time that a group fired.
type Response struct {
	NotifiedAt     time.Time // the first page
	AcknowledgedAt time.Time
}

// Responses returns the reactions to a group in their order. The time to
// acknowledge is the difference of the two times. A group that nobody
// acknowledged has none, and one that was reopened can have several.
func (s *Store) Responses(ctx context.Context, organizationID, groupID string) ([]Response, error) {
	rows, err := s.queries.ListAlertGroupResponses(ctx, gen.ListAlertGroupResponsesParams{OrganizationID: organizationID, AlertGroupID: groupID})
	if err != nil {
		return nil, translate(err)
	}
	responses := make([]Response, len(rows))
	for i, row := range rows {
		responses[i] = Response{NotifiedAt: row.NotifiedAt.UTC(), AcknowledgedAt: row.AcknowledgedAt.UTC()}
	}
	return responses, nil
}
