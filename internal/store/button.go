// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// Action is what a button does with its alert group.
type Action string

// The actions of buttons.
const (
	DoAcknowledge  Action = "acknowledge"
	DoChooseSnooze Action = "choose_snooze" // shows the durations
	DoSnooze       Action = "snooze"
	DoGoBack       Action = "back" // from the durations
	DoResolve      Action = "resolve"
)

// Actions are all actions of buttons.
var Actions = []Action{DoAcknowledge, DoChooseSnooze, DoSnooze, DoGoBack, DoResolve}

// SnoozeTimes are the durations that a button offers.
var SnoozeTimes = []time.Duration{30 * time.Minute, time.Hour, 4 * time.Hour}

// Button is what a token stands for.
type Button struct {
	Token        []byte // 16 random bytes
	AlertGroupID string
	Action       Action
	Snooze       time.Duration // only for DoSnooze
}

// Buttons returns all buttons of an alert group, and makes them first if it
// has none.
func (s *Store) Buttons(ctx context.Context, organizationID, groupID string) ([]Button, error) {
	for range 2 {
		rows, err := s.queries.ListButtons(ctx, gen.ListButtonsParams{OrganizationID: organizationID, AlertGroupID: groupID})
		if err != nil {
			return nil, translate(err)
		}
		if len(rows) > 0 {
			buttons := make([]Button, len(rows))
			for i, row := range rows {
				buttons[i] = Button{Token: row.Token, AlertGroupID: groupID, Action: Action(row.Action), Snooze: time.Duration(row.SnoozeSeconds) * time.Second}
			}
			return buttons, nil
		}

		add := gen.InsertButtonsParams{OrganizationID: organizationID, AlertGroupID: groupID}
		one := func(action Action, snooze time.Duration) {
			token := make([]byte, 16)
			_, _ = rand.Read(token) // never fails
			add.Tokens, add.Actions = append(add.Tokens, token), append(add.Actions, string(action))
			add.SnoozeSeconds = append(add.SnoozeSeconds, int32(snooze/time.Second)) //nolint:gosec // one of SnoozeTimes
		}
		for _, action := range []Action{DoAcknowledge, DoChooseSnooze, DoGoBack, DoResolve} {
			one(action, 0)
		}
		for _, snooze := range SnoozeTimes {
			one(DoSnooze, snooze)
		}
		if err := s.queries.InsertButtons(ctx, add); err != nil {
			return nil, translate(err)
		}
	}
	return nil, ErrNotFound
}

// Button returns what a token stands for, or ErrNotFound.
func (s *Store) Button(ctx context.Context, organizationID string, token []byte) (Button, error) {
	row, err := s.queries.GetButton(ctx, gen.GetButtonParams{OrganizationID: organizationID, Token: token})
	if err != nil {
		return Button{}, translate(err)
	}
	return Button{Token: token, AlertGroupID: row.AlertGroupID, Action: Action(row.Action), Snooze: time.Duration(row.SnoozeSeconds) * time.Second}, nil
}

// Involved tells whether an alert group concerns a user: as a member of the
// team that it belongs to, or because it has paged them. It also returns the
// name of the team, which is empty if there is none.
func (s *Store) Involved(ctx context.Context, organizationID, groupID, userID string) (involved bool, team string, err error) {
	row, err := s.queries.GetInvolvement(ctx, gen.GetInvolvementParams{OrganizationID: organizationID, ID: groupID, UserID: userID})
	if err != nil {
		return false, "", translate(err)
	}
	return row.Involved, row.Team, nil
}

// GroupDescription is the state of an alert group for people.
type GroupDescription struct {
	Status   string // firing, acknowledged, snoozed or resolved
	Since    time.Time
	Until    time.Time // the end of a snooze or of an acknowledgement
	Person   string    // the name of who brought it there; empty if nobody did, or if the user was deleted
	BySource bool      // the source of the alert did

	StartedAt time.Time
	Events    int64
}

// DescribeGroup returns the state of an alert group.
func (s *Store) DescribeGroup(ctx context.Context, organizationID, groupID string) (GroupDescription, error) {
	row, err := s.queries.DescribeGroup(ctx, gen.DescribeGroupParams{OrganizationID: organizationID, ID: groupID})
	if err != nil {
		return GroupDescription{}, translate(err)
	}
	d := GroupDescription{Status: row.Status, Since: row.OccurredAt.UTC(), Person: row.Person, BySource: row.ActorKind == "source", StartedAt: row.FirstEventAt.UTC(), Events: row.EventCount}
	switch {
	case row.Status == snoozed && row.SnoozedUntil != nil:
		d.Until = row.SnoozedUntil.UTC()
	case row.Status == acknowledged && row.ReturnsAt != nil:
		d.Until = row.ReturnsAt.UTC()
	}
	return d, nil
}
