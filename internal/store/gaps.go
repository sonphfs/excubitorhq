// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

const (
	gapsAhead = 24 * time.Hour     // how long before a gap somebody is warned
	gapsUntil = 7 * 24 * time.Hour // how far the end of a gap is looked for
	gapsEvery = 5 * time.Minute    // how often a schedule is checked
)

// Gap is a time when nobody is on call.
type Gap struct {
	Start time.Time
	End   time.Time
	Open  bool // it lasts beyond End, which is only how far anybody looked
}

// GapDetails is what a warning about gaps says.
type GapDetails struct {
	Schedule string
	Team     string
	Gaps     []Gap
	TimeZone string // of the reader; empty for a shared channel
}

// WarnOfGaps takes one schedule that was not checked for a while and warns
// the managers of its team about every gap that begins within the next 24
// hours, or has begun, once. Without a manager who can be reached, the shared
// channel of the team hears it. It returns false if there is no schedule to
// check.
func (s *Store) WarnOfGaps(ctx context.Context, organizationID string, now time.Time, v Voice) (bool, error) {
	now = now.Truncate(instant)
	found := false
	err := s.InTx(ctx, func(tx *Store) error {
		q := tx.queries
		id, err := q.LockScheduleToCheck(ctx, gen.LockScheduleToCheckParams{OrganizationID: organizationID, CheckedUntil: new(now.Add(-gapsEvery))})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		current, err := getSchedule(ctx, q, organizationID, id)
		if err != nil {
			return err
		}
		fresh, err := tx.keepGaps(ctx, organizationID, current, now)
		if err != nil {
			return err
		}
		if len(fresh) > 0 {
			if err := tx.tellGaps(ctx, organizationID, current, fresh, now, v); err != nil {
				return err
			}
		}
		return q.MarkScheduleChecked(ctx, gen.MarkScheduleCheckedParams{OrganizationID: organizationID, ID: id, GapsCheckedAt: &now})
	})
	if err != nil {
		return false, fmt.Errorf("look for gaps in the schedules: %w", err)
	}
	return found, nil
}

// keepGaps stores the gaps of now in place of those of the last check, and
// returns the ones that are new.
func (s *Store) keepGaps(ctx context.Context, organizationID string, v Schedule, now time.Time) ([]Gap, error) {
	ahead, err := s.ShiftsAhead(ctx, organizationID, v, now, now.Add(gapsUntil))
	if err != nil {
		return nil, err
	}
	known, err := s.queries.ListGaps(ctx, gen.ListGapsParams{OrganizationID: organizationID, ScheduleID: v.ID})
	if err != nil {
		return nil, err
	}
	if err := s.queries.DeleteGaps(ctx, gen.DeleteGapsParams{OrganizationID: organizationID, ScheduleID: v.ID}); err != nil {
		return nil, err
	}
	var fresh []Gap
	for _, gap := range gapsOf(ahead, now, now.Add(gapsUntil)) {
		warned := time.Time{}
		for _, k := range known {
			// The same gap can have moved a little, or be cut off by now.
			if k.StartsAt.Before(gap.End) && !k.EndsAt.Before(gap.Start) {
				warned = k.WarnedAt
			}
		}
		if warned.IsZero() {
			if gap.Start.After(now.Add(gapsAhead)) {
				continue
			}
			fresh, warned = append(fresh, gap), now
		}
		err := s.queries.InsertGap(ctx, gen.InsertGapParams{
			OrganizationID: organizationID, ScheduleID: v.ID, StartsAt: gap.Start, EndsAt: gap.End, WarnedAt: warned,
		})
		if err != nil {
			return nil, err
		}
	}
	return fresh, nil
}

// gapsOf returns the times between two instants that no shift covers.
func gapsOf(shifts []Shift, from, to time.Time) []Gap {
	var gaps []Gap
	at := from
	for _, shift := range shifts {
		if shift.Start.After(at) {
			gaps = append(gaps, Gap{Start: at, End: shift.Start})
		}
		at = shift.End
	}
	if at.Before(to) {
		gaps = append(gaps, Gap{Start: at, End: to, Open: true})
	}
	return gaps
}

func (s *Store) tellGaps(ctx context.Context, organizationID string, v Schedule, gaps []Gap, now time.Time, voice Voice) error {
	team, err := s.queries.GetTeamToWarn(ctx, gen.GetTeamToWarnParams{OrganizationID: organizationID, ID: v.TeamID})
	if err != nil {
		return err
	}
	managers, err := s.queries.ListManagerIDs(ctx, gen.ListManagerIDsParams{OrganizationID: organizationID, TeamID: v.TeamID})
	if err != nil {
		return err
	}
	people, err := s.queries.ListPagingMethods(ctx, gen.ListPagingMethodsParams{OrganizationID: organizationID, UserIds: managers})
	if err != nil {
		return err
	}
	details := GapDetails{Schedule: v.Name, Team: team.Name, Gaps: gaps}
	notice := gen.InsertScheduleNoticeParams{OrganizationID: organizationID, ScheduleID: &v.ID, CreatedAt: now}
	send := func() error {
		notice.ID, notice.Message = newID(), voice.Texts.Gaps(details)
		rows, err := s.queries.InsertScheduleNotice(ctx, notice)
		return s.countCreated(notice.Channel, rows, err)
	}
	reached := false
	for _, person := range people {
		if person.Account == "" {
			continue
		}
		reached = true
		details.TimeZone = person.TimeZone
		notice.UserID, notice.Channel, notice.Recipient = &person.ID, "telegram", person.Account
		if err := send(); err != nil {
			return err
		}
	}
	if reached {
		return nil
	}
	notice.Channel, notice.Recipient = voice.Channel, voice.Recipient
	if team.ChatChannelID != nil {
		notice.ChatChannelID, notice.Channel, notice.Recipient = team.ChatChannelID, orEmpty(team.Provider), orEmpty(team.ExternalChatID)
	}
	return send()
}
