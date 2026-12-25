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

const resolved = "resolved" // the other status of an alert is firing

// Alert is what the mapping of an integration makes of a payload.
type Alert struct {
	Title       string            `json:"title"`
	Severity    string            `json:"severity"`
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Fingerprint string            `json:"fingerprint"`
}

// applyAlert changes the group of an alert by the table in ADR-0007. It
// returns the group, nil if there is none, and whether people have to hear
// of the change.
func applyAlert(ctx context.Context, q *gen.Queries, organizationID, integrationID string, now, receivedAt time.Time, a *Alert) (*string, bool, error) {
	if a.Status == resolved {
		group, err := q.ResolveAlertGroup(ctx, gen.ResolveAlertGroupParams{
			OrganizationID: organizationID, IntegrationID: integrationID, Fingerprint: a.Fingerprint, ReceivedAt: receivedAt, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil // nobody was told that it fired
		}
		if err != nil {
			return nil, false, err
		}
		return &group.ID, !group.Suppressed, nil
	}

	labels, err := json.Marshal(a.Labels)
	if err != nil {
		return nil, false, err
	}
	if a.Labels == nil {
		labels = []byte("{}")
	}
	reopened, err := q.ReopenAlertGroup(ctx, gen.ReopenAlertGroupParams{
		OrganizationID: organizationID, IntegrationID: integrationID, Fingerprint: a.Fingerprint, ResolvedAfter: receivedAt.Add(-reopenWindow),
		Title: a.Title, Severity: a.Severity, Labels: labels, ReceivedAt: receivedAt, Now: now,
	})
	if err == nil {
		return &reopened.ID, !reopened.Suppressed, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}
	group, err := q.UpsertAlertGroup(ctx, gen.UpsertAlertGroupParams{
		OrganizationID: organizationID, ID: newID(), IntegrationID: integrationID, Fingerprint: a.Fingerprint,
		Title: a.Title, Severity: a.Severity, Labels: labels, ReceivedAt: receivedAt, Now: now,
	})
	if err != nil {
		return nil, false, err
	}
	return &group.ID, group.EventCount == 1 && !group.Suppressed, nil
}
