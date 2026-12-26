// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/store/gen"
)

// The kinds of timers that Fire runs.
const (
	EscalationStep        = "escalation_step"
	SnoozeExpiry          = "snooze_expiry"
	AcknowledgementExpiry = "acknowledgement_expiry"
	HoldEnd               = "hold_end"
)

// Policy is an escalation policy of a team.
type Policy struct {
	ID     string
	TeamID string
	Name   string
	// AckTimeout is how long an acknowledgement holds. Zero stands for
	// DefaultAckTimeout in a new policy.
	AckTimeout time.Duration
	escalation.Policy
	CreatedAt time.Time
	UpdatedAt time.Time

	targetNames []string // of the steps, for messages
}

// StepError says which step of a policy could not be stored.
type StepError struct {
	Index int // 0 is the first
	Err   error
}

func (e *StepError) Error() string { return fmt.Sprintf("step %d: %v", e.Index+1, e.Err) }

// Unwrap returns the reason, such as ErrNoReference.
func (e *StepError) Unwrap() error { return e.Err }

// CreatePolicy stores a new policy with its steps.
func (s *Store) CreatePolicy(ctx context.Context, organizationID string, v Policy, now time.Time) (Policy, error) {
	if v.AckTimeout == 0 {
		v.AckTimeout = DefaultAckTimeout
	}
	var created Policy
	err := s.inTx(ctx, func(q *gen.Queries) error {
		row, err := q.InsertPolicy(ctx, gen.InsertPolicyParams{
			OrganizationID: organizationID, ID: newID(), TeamID: v.TeamID, Name: v.Name, RepeatCount: int32(v.Repeat), CreatedAt: now, //nolint:gosec // the table allows 0 to 5
			AckTimeoutSeconds: int32(v.AckTimeout / time.Second), //nolint:gosec // the table allows a day
		})
		if err != nil {
			return translate(err)
		}
		if err := insertSteps(ctx, q, organizationID, row.ID, v.Steps); err != nil {
			return err
		}
		created, err = toPolicy(ctx, q, organizationID, row, nil)
		return err
	})
	return created, err
}

func insertSteps(ctx context.Context, q *gen.Queries, organizationID, policyID string, steps []escalation.Step) error {
	for i, step := range steps {
		p := gen.InsertStepParams{
			OrganizationID: organizationID, EscalationPolicyID: policyID, Position: int32(i + 1),
			WaitSeconds: int32(step.Wait / time.Second), TargetKind: string(step.Kind), //nolint:gosec // the table allows up to an hour
		}
		switch step.Kind {
		case escalation.Schedule:
			p.TargetScheduleID = &step.TargetID
		case escalation.User:
			p.TargetUserID = &step.TargetID
		case escalation.Team:
			p.TargetTeamID = &step.TargetID
		case escalation.ChatChannel:
			p.TargetChatChannelID = &step.TargetID
		}
		if err := q.InsertStep(ctx, p); err != nil {
			return &StepError{Index: i, Err: translate(err)}
		}
	}
	return nil
}

// Policy returns one policy.
func (s *Store) Policy(ctx context.Context, organizationID, id string) (Policy, error) {
	return getPolicy(ctx, s.queries, organizationID, id)
}

func getPolicy(ctx context.Context, q *gen.Queries, organizationID, id string) (Policy, error) {
	row, err := q.GetPolicy(ctx, gen.GetPolicyParams{OrganizationID: organizationID, ID: id})
	return toPolicy(ctx, q, organizationID, row, err)
}

func toPolicy(ctx context.Context, q *gen.Queries, organizationID string, row gen.EscalationPolicy, err error) (Policy, error) {
	if err != nil {
		return Policy{}, translate(err)
	}
	policies, err := withSteps(ctx, q, organizationID, []gen.EscalationPolicy{row})
	if err != nil {
		return Policy{}, err
	}
	return policies[0], nil
}

// withSteps reads the steps of some policies.
func withSteps(ctx context.Context, q *gen.Queries, organizationID string, rows []gen.EscalationPolicy) ([]Policy, error) {
	policies, ids, index := make([]Policy, len(rows)), make([]string, len(rows)), map[string]int{}
	for i, row := range rows {
		ids[i], index[row.ID] = row.ID, i
		policies[i] = Policy{
			ID: row.ID, TeamID: row.TeamID, Name: row.Name, AckTimeout: time.Duration(row.AckTimeoutSeconds) * time.Second,
			Policy: escalation.Policy{Repeat: int(row.RepeatCount)}, CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
		}
	}
	steps, err := q.ListSteps(ctx, gen.ListStepsParams{OrganizationID: organizationID, EscalationPolicyIds: ids})
	if err != nil {
		return nil, translate(err)
	}
	for _, step := range steps {
		p := &policies[index[step.EscalationPolicyID]]
		p.Steps = append(p.Steps, escalation.Step{
			Kind: escalation.TargetKind(step.TargetKind), TargetID: step.TargetID, Wait: time.Duration(step.WaitSeconds) * time.Second,
		})
		p.targetNames = append(p.targetNames, step.TargetName)
	}
	return policies, nil
}

// Policies returns up to limit policies in the order of their names,
// starting after the given one.
func (s *Store) Policies(ctx context.Context, organizationID, after string, limit int32) ([]Policy, error) {
	rows, err := s.queries.ListPolicies(ctx, gen.ListPoliciesParams{OrganizationID: organizationID, AfterName: after, MaxRows: limit})
	if err != nil {
		return nil, translate(err)
	}
	return withSteps(ctx, s.queries, organizationID, rows)
}

// UpdatePolicy lets change edit a policy. It may replace Steps, but not
// change an element. A run that is under way reads the policy again at its
// next step.
func (s *Store) UpdatePolicy(ctx context.Context, organizationID, id string, now time.Time, change func(*Policy)) (Policy, error) {
	return update(ctx, s, change, func(q *gen.Queries) (Policy, error) {
		row, err := q.LockPolicy(ctx, gen.LockPolicyParams{OrganizationID: organizationID, ID: id})
		return toPolicy(ctx, q, organizationID, row, err)
	}, func(q *gen.Queries, v Policy) (Policy, error) {
		row, err := q.UpdatePolicy(ctx, gen.UpdatePolicyParams{
			OrganizationID: organizationID, ID: id, TeamID: v.TeamID, Name: v.Name, RepeatCount: int32(v.Repeat), UpdatedAt: now, //nolint:gosec // the table allows 0 to 5
			AckTimeoutSeconds: int32(v.AckTimeout / time.Second), //nolint:gosec // the table allows a day
		})
		if err != nil {
			return Policy{}, translate(err)
		}
		if err := q.DeleteSteps(ctx, gen.DeleteStepsParams{OrganizationID: organizationID, EscalationPolicyID: id}); err != nil {
			return Policy{}, translate(err)
		}
		if err := insertSteps(ctx, q, organizationID, id, v.Steps); err != nil {
			return Policy{}, err
		}
		return toPolicy(ctx, q, organizationID, row, nil)
	})
}

// DeletePolicy removes a policy. It is ErrInUse while an integration points
// to it.
func (s *Store) DeletePolicy(ctx context.Context, organizationID, id string) error {
	return deleted(s.queries.DeletePolicy(ctx, gen.DeletePolicyParams{OrganizationID: organizationID, ID: id}))
}

// GroupDetails is what a message about an alert group can say.
type GroupDetails struct {
	ID        string
	Title     string
	Severity  string
	Labels    map[string]string
	StartedAt time.Time
	Events    int64
	Service   string // empty if the integration has none
	Team      string // that owns the service or the policy; may be empty
	TimeZone  string // of the reader; empty in a shared chat
	Policy    string // empty if it was deleted during the run
	At        escalation.Position
	Steps     int
	Loops     int
	Waited    time.Duration // since the run began
	Returned  *Return       // only for the first pages after it
}

// Return is why a group fires again without a new alert.
type Return struct {
	From   string // acknowledged or snoozed
	Person string // who had acknowledged or snoozed it; empty if the user was deleted
	At     time.Time
}

// Skip is a step that did not page everybody it should.
type Skip struct {
	At     escalation.Position
	Kind   escalation.TargetKind
	Target string   // the name of the schedule, the person or the team
	People []string // names of those without a usable paging channel; empty if the target has nobody
	Failed bool     // People have a channel, but no page arrived on any
}

// Texts words the messages of an escalation.
type Texts interface {
	Page(g GroupDetails) string
	Skipped(g GroupDetails, skipped []Skip) string
	Unclaimed(g GroupDetails, skipped []Skip) string
}

// Voice is how an escalation speaks. Channel and Recipient are the chat of
// the server. It hears what the shared channel of a team would, if the team
// has none.
type Voice struct {
	Channel   string
	Recipient string
	Texts     Texts
	// EmailCopies sends every page of a person also to their verified email
	// addresses. A copy never counts as a page.
	EmailCopies bool
}

// page begins an escalation, or puts it off until the next working hours of
// the team if the severity is low.
func (s *Store) page(ctx context.Context, organizationID, groupID string, policyID *string, now time.Time, v Voice, receivedAt *time.Time, returned *Return) error {
	until, err := s.waitsUntil(ctx, organizationID, groupID, now)
	if err != nil {
		return err
	}
	if !until.After(now) {
		return s.startRun(ctx, organizationID, groupID, policyID, now, v, receivedAt, returned)
	}
	if err := s.queries.HoldGroup(ctx, gen.HoldGroupParams{OrganizationID: organizationID, ID: groupID, HeldUntil: &until, UpdatedAt: now}); err != nil {
		return err
	}
	if err := s.queries.LogAlertGroupEvent(ctx, systemEvent(organizationID, groupID, "held", now)); err != nil {
		return err
	}
	return s.ScheduleTimer(ctx, organizationID, Timer{AlertGroupID: groupID, Kind: HoldEnd, DueAt: until}, now)
}

// waitsUntil returns when the escalation of a group may begin. It is zero if
// nothing holds it back.
func (s *Store) waitsUntil(ctx context.Context, organizationID, groupID string, now time.Time) (time.Time, error) {
	stored, err := s.queries.GetHoursToWaitFor(ctx, gen.GetHoursToWaitForParams{OrganizationID: organizationID, ID: groupID})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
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

// endHold begins the escalation that has waited for the working hours. It
// does not wait again, even if this timer runs so late that they are over.
func (s *Store) endHold(ctx context.Context, organizationID, groupID string, now time.Time, v Voice) error {
	policyID, err := s.queries.ReleaseGroup(ctx, gen.ReleaseGroupParams{OrganizationID: organizationID, ID: groupID, UpdatedAt: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.startRun(ctx, organizationID, groupID, policyID, now, v, nil, nil)
}

// startRun begins an escalation. The first step runs at once. Without a
// policy the run is over at once, and the chat of the server hears it.
// receivedAt belongs to the alert that caused the run, and is nil if a timer
// did.
func (s *Store) startRun(ctx context.Context, organizationID, groupID string, policyID *string, now time.Time, v Voice, receivedAt *time.Time, returned *Return) error {
	id := newID()
	err := s.queries.InsertRun(ctx, gen.InsertRunParams{
		OrganizationID: organizationID, ID: id, AlertGroupID: groupID, EscalationPolicyID: policyID, StartedAt: now,
	})
	if err != nil {
		return err
	}
	return s.advance(ctx, organizationID, groupID, id, policyID, escalation.First, now, now, now, v, receivedAt, returned)
}

// Fire does the work of a timer: it runs the next step, or it ends a snooze,
// an acknowledgement or the wait for working hours. Call it in ExecuteTimer, which locks the group. It
// changes nothing if the group is not in the state of the timer (E26).
func (s *Store) Fire(ctx context.Context, organizationID string, t Timer, now time.Time, v Voice) error {
	switch t.Kind {
	case EscalationStep:
		return s.runStep(ctx, organizationID, t, now, v)
	case SnoozeExpiry:
		return s.returnToFiring(ctx, organizationID, t.AlertGroupID, snoozed, "snooze_expired", now, v)
	case AcknowledgementExpiry:
		return s.returnToFiring(ctx, organizationID, t.AlertGroupID, acknowledged, "acknowledgement_expired", now, v)
	case HoldEnd:
		return s.endHold(ctx, organizationID, t.AlertGroupID, now, v)
	default:
		return errors.New("no work for a timer of the kind " + t.Kind)
	}
}

func (s *Store) runStep(ctx context.Context, organizationID string, t Timer, now time.Time, v Voice) error {
	run, err := s.queries.GetActiveRun(ctx, gen.GetActiveRunParams{OrganizationID: organizationID, ID: t.RunID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // the run is over (E26)
	}
	if err != nil {
		return err
	}
	return s.advance(ctx, organizationID, run.AlertGroupID, run.ID, run.EscalationPolicyID, t.At, t.DueAt, run.StartedAt, now, v, nil, nil)
}

// endRun stops the escalation of a group, if there is one. The caller has
// changed the group before.
func (s *Store) endRun(ctx context.Context, organizationID, groupID, reason string, now time.Time) error {
	err := s.queries.EndRunOfGroup(ctx, gen.EndRunOfGroupParams{OrganizationID: organizationID, AlertGroupID: groupID, EndedAt: &now, EndReason: &reason})
	if err != nil {
		return err
	}
	return s.CancelTimers(ctx, organizationID, groupID)
}

// advance runs the steps that fall due now and schedules the next one. The
// run began at the time began.
func (s *Store) advance(ctx context.Context, organizationID, groupID, runID string, policyID *string, at escalation.Position, due, began, now time.Time, v Voice, receivedAt *time.Time, returned *Return) error {
	group, err := s.queries.GetGroupToTell(ctx, gen.GetGroupToTellParams{OrganizationID: organizationID, ID: groupID})
	if err != nil {
		return err
	}
	if group.Status != firing {
		return nil // E26
	}
	if group.Suppressed { // E08; the end of the silence starts a new run
		return s.endRun(ctx, organizationID, groupID, "suppressed", now)
	}
	var policy Policy // without a step if it was deleted: then nobody is left to page
	if policyID != nil {
		if policy, err = getPolicy(ctx, s.queries, organizationID, *policyID); err != nil {
			return err
		}
	}
	paged, err := s.queries.HasPagedInLoop(ctx, gen.HasPagedInLoopParams{
		OrganizationID: organizationID, EscalationRunID: &runID, LoopNumber: number(at.Loop),
	})
	if err != nil {
		return err
	}
	failed, err := s.failedStep(ctx, organizationID, runID, at)
	if err != nil {
		return err
	}
	people := &directory{people: map[string]person{}}
	plan, err := escalation.Advance(policy.Policy, at, paged, now.Sub(due), func(step escalation.Step) (escalation.Reach, error) {
		return s.reach(ctx, organizationID, step, now, people)
	})
	if err != nil {
		return err
	}

	details := GroupDetails{
		ID: groupID, Title: group.Title, Severity: group.Severity, StartedAt: group.FirstEventAt.UTC(), Events: group.EventCount,
		Service: group.ServiceName, Team: group.TeamName, Policy: policy.Name, At: at, Steps: len(policy.Steps), Loops: policy.Repeat + 1,
		Waited: now.Sub(began), Returned: returned,
	}
	if err := json.Unmarshal(group.Labels, &details.Labels); err != nil {
		return fmt.Errorf("read the labels of a group: %w", err)
	}
	page := gen.InsertPageParams{OrganizationID: organizationID, EscalationRunID: &runID, AlertEventReceivedAt: receivedAt, CreatedAt: now}
	if plan.At != (escalation.Position{}) {
		if v.EmailCopies {
			if err := s.addEmails(ctx, organizationID, plan.UserIDs, people); err != nil {
				return err
			}
		}
		details.At = plan.At
		page.AlertGroupID, page.LoopNumber, page.StepPosition = &groupID, number(plan.At.Loop), number(plan.At.Step)
		// After an outage a page of an earlier step can still wait, and the
		// notifier can be quicker than the engine.
		err := s.queries.CancelWaitingPages(ctx, gen.CancelWaitingPagesParams{
			OrganizationID: organizationID, AlertGroupID: &groupID, EscalationRunID: &runID, UserIds: plan.UserIDs, ChatChannelIds: plan.ChatChannels,
			LoopNumber: page.LoopNumber, StepPosition: page.StepPosition, Now: &now,
		})
		if err != nil {
			return err
		}
		err = s.queries.TakeOverPages(ctx, gen.TakeOverPagesParams{
			OrganizationID: organizationID, AlertGroupID: &groupID, EscalationRunID: &runID, UserIds: plan.UserIDs, ChatChannelIds: plan.ChatChannels,
			LoopNumber: page.LoopNumber, StepPosition: page.StepPosition, DueAt: &due,
		})
		if err != nil {
			return err
		}
		if err := s.insertPages(ctx, page, plan, people, details, v.Texts); err != nil {
			return err
		}
		for _, step := range plan.Merged {
			event := systemEvent(organizationID, groupID, "step_merged", now)
			event.LoopNumber, event.StepPosition = number(step.Loop), number(step.Step)
			if err := s.queries.LogAlertGroupEvent(ctx, event); err != nil {
				return err
			}
		}
		if plan.At != escalation.First {
			if err := s.queries.LogAlertGroupEvent(ctx, systemEvent(organizationID, groupID, "escalated", now)); err != nil {
				return err
			}
		}
	}
	if err := s.insertNotice(ctx, organizationID, group.IntegrationID, policyID, page, plan, at, details, append(failed, skips(policy, plan, people)...), v); err != nil {
		return err
	}
	if plan.Exhausted {
		if err := s.queries.MarkGroupUnclaimed(ctx, gen.MarkGroupUnclaimedParams{OrganizationID: organizationID, ID: groupID, UnclaimedAt: &now}); err != nil {
			return err
		}
		if err := s.queries.LogAlertGroupEvent(ctx, systemEvent(organizationID, groupID, "escalation_exhausted", now)); err != nil {
			return err
		}
		return s.endRun(ctx, organizationID, groupID, "exhausted", now)
	}
	return s.ScheduleTimer(ctx, organizationID, Timer{
		AlertGroupID: groupID, Kind: EscalationStep, DueAt: now.Add(plan.Wait), RunID: runID, At: plan.Next,
	}, now)
}

func systemEvent(organizationID, groupID, kind string, now time.Time) gen.LogAlertGroupEventParams {
	return gen.LogAlertGroupEventParams{OrganizationID: organizationID, AlertGroupID: groupID, Kind: kind, ActorKind: "system", OccurredAt: now}
}

func number(n int) *int32 { return new(int32(n)) } //nolint:gosec // a loop or a step

// person is a possible receiver of a page.
type person struct {
	name     string
	timeZone string
	// recipients are the chat accounts and, for copies, the email addresses, by
	// channel and in a fixed order.
	recipients map[string][]string
}

// directory keeps what the steps of one transaction have read.
type directory struct{ people map[string]person }

// reach finds the people of a step.
func (s *Store) reach(ctx context.Context, organizationID string, step escalation.Step, now time.Time, d *directory) (escalation.Reach, error) {
	var ids []string
	switch step.Kind {
	case escalation.ChatChannel:
		return escalation.Reach{ChatChannel: step.TargetID}, nil
	case escalation.Schedule:
		v, err := s.Schedule(ctx, organizationID, step.TargetID)
		if err != nil {
			return escalation.Reach{}, err
		}
		userID, _, err := s.OnCallAt(ctx, organizationID, v, now)
		if err != nil || userID == "" {
			return escalation.Reach{}, err
		}
		ids = []string{userID}
	case escalation.User:
		ids = []string{step.TargetID}
	case escalation.Team:
		var err error
		if ids, err = s.queries.ListMemberIDs(ctx, gen.ListMemberIDsParams{OrganizationID: organizationID, TeamID: step.TargetID}); err != nil {
			return escalation.Reach{}, err
		}
	}
	rows, err := s.queries.ListPagingMethods(ctx, gen.ListPagingMethodsParams{OrganizationID: organizationID, UserIds: ids})
	if err != nil {
		return escalation.Reach{}, err
	}
	found := map[string]person{}
	var r escalation.Reach
	for _, row := range rows {
		p, known := found[row.ID]
		if !known {
			p = person{name: row.Name, timeZone: row.TimeZone, recipients: map[string][]string{}}
			found[row.ID] = p
		}
		if row.Account != "" {
			p.recipients[row.Channel] = append(p.recipients[row.Channel], row.Account)
		}
		if known {
			continue // another account of the same person
		}
		if row.Account == "" {
			r.Unreachable = append(r.Unreachable, row.ID)
		} else {
			r.UserIDs = append(r.UserIDs, row.ID)
		}
	}
	for id, p := range found {
		d.people[id] = p
	}
	return r, nil
}

// addEmails looks up where the copies of a page go.
func (s *Store) addEmails(ctx context.Context, organizationID string, userIDs []string, d *directory) error {
	rows, err := s.queries.ListVerifiedEmails(ctx, gen.ListVerifiedEmailsParams{OrganizationID: organizationID, UserIds: userIDs})
	if err != nil {
		return err
	}
	for _, row := range rows {
		recipients := d.people[row.UserID].recipients
		recipients["email"] = append(recipients["email"], row.Address)
	}
	return nil
}

// failedStep returns the step before at if none of its pages arrived.
func (s *Store) failedStep(ctx context.Context, organizationID, runID string, at escalation.Position) ([]Skip, error) {
	at.Step--
	names, err := s.queries.ListFailedRecipients(ctx, gen.ListFailedRecipientsParams{
		OrganizationID: organizationID, EscalationRunID: &runID, LoopNumber: number(at.Loop), StepPosition: number(at.Step),
	})
	if err != nil || len(names) == 0 {
		return nil, err
	}
	return []Skip{{At: at, People: names, Failed: true}}, nil
}

func skips(policy Policy, plan escalation.Plan, d *directory) []Skip {
	var all []Skip
	for _, notice := range plan.Notices {
		skip := Skip{At: notice.At, Kind: policy.Steps[notice.At.Step-1].Kind, Target: policy.targetNames[notice.At.Step-1]}
		for _, id := range notice.UserIDs {
			skip.People = append(skip.People, d.people[id].name)
		}
		all = append(all, skip)
	}
	return all
}

func (s *Store) insertPages(ctx context.Context, page gen.InsertPageParams, plan escalation.Plan, d *directory, g GroupDetails, texts Texts) error {
	for _, id := range plan.ChatChannels {
		chat, err := s.queries.GetChatChannel(ctx, gen.GetChatChannelParams{OrganizationID: page.OrganizationID, ID: id})
		if err != nil {
			return err
		}
		page.ID, page.ChatChannelID, page.Channel, page.Recipient = newID(), &chat.ID, chat.Provider, chat.ExternalChatID
		page.Message = texts.Page(g)
		if err := s.insertPage(ctx, page); err != nil {
			return err
		}
	}
	page.ChatChannelID = nil
	receivedAt := page.AlertEventReceivedAt
	for _, userID := range plan.UserIDs {
		g.TimeZone = d.people[userID].timeZone
		page.Message = texts.Page(g)
		for channel, recipients := range d.people[userID].recipients {
			for i, recipient := range recipients {
				page.ID, page.UserID, page.Channel, page.Recipient = newID(), &userID, channel, recipient
				page.RulePosition = int32(i)
				page.AlertEventReceivedAt = receivedAt
				if channel == "email" { // a copy does not count for the time to a page
					page.AlertEventReceivedAt = nil
				}
				if err := s.insertPage(ctx, page); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// insertNotice tells the shared channel about skipped steps and the end of
// the run, in one message. The step that fell due names it.
func (s *Store) insertNotice(ctx context.Context, organizationID, integrationID string, policyID *string, notice gen.InsertPageParams,
	plan escalation.Plan, at escalation.Position, g GroupDetails, skipped []Skip, v Voice,
) error {
	switch {
	case plan.Exhausted:
		notice.Message = v.Texts.Unclaimed(g, skipped)
	case len(skipped) > 0:
		notice.Message = v.Texts.Skipped(g, skipped)
	default:
		return nil
	}
	channelID, channel, recipient, err := s.sharedChannel(ctx, organizationID, integrationID, policyID, v)
	if err != nil {
		return err
	}
	notice.ID, notice.AlertGroupID, notice.LoopNumber, notice.StepPosition = newID(), nil, number(at.Loop), number(at.Step)
	notice.ChatChannelID, notice.Channel, notice.Recipient = channelID, channel, recipient
	notice.AlertEventReceivedAt = nil // it pages nobody
	return s.insertPage(ctx, notice)
}

func (s *Store) insertPage(ctx context.Context, page gen.InsertPageParams) error {
	rows, err := s.queries.InsertPage(ctx, page)
	return s.countCreated(page.Channel, rows, err)
}

// sharedChannel returns the chat of the team that owns the service of an
// integration, or of the team of the policy if there is no service, or that
// of the server.
func (s *Store) sharedChannel(ctx context.Context, organizationID, integrationID string, policyID *string, v Voice) (id *string, channel, recipient string, err error) {
	chat, err := s.queries.GetSharedChannel(ctx, gen.GetSharedChannelParams{OrganizationID: organizationID, IntegrationID: integrationID, EscalationPolicyID: policyID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, v.Channel, v.Recipient, nil
	}
	return &chat.ID, chat.Provider, chat.ExternalChatID, err
}
