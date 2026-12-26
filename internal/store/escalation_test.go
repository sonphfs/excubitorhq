// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// shortTexts names the kind of a message and what is special about it.
type shortTexts struct{}

func (shortTexts) Page(g store.GroupDetails) string {
	return fmt.Sprintf("page %d.%d", g.At.Loop, g.At.Step)
}

func (shortTexts) Skipped(_ store.GroupDetails, skipped []store.Skip) string {
	text := "skipped"
	for _, s := range skipped {
		text += fmt.Sprintf(" %d.%d %s%v", s.At.Loop, s.At.Step, s.Target, s.People)
		if s.Failed {
			text += " failed"
		}
	}
	return text
}

func (t shortTexts) Unclaimed(g store.GroupDetails, skipped []store.Skip) string {
	return strings.Replace(t.Skipped(g, skipped), "skipped", "unclaimed", 1)
}

var allTimers = []string{store.EscalationStep, store.SnoozeExpiry, store.AcknowledgementExpiry, store.HoldEnd}

var voice = store.Voice{Channel: "telegram", Recipient: "server", Texts: shortTexts{}}

func toPolicy(e store.Event) store.Decision {
	d := toAlert(e)
	d.Voice = voice
	return d
}

// office has a schedule of ann and bob, who change every day at the time
// start, and a team with a shared channel. Everybody but eve has Telegram.
type office struct {
	*store.Store
	pool     *pgxpool.Pool
	schedule store.Schedule
	ids      map[string]string
	policy   store.Policy
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// newOffice routes the default integration to a policy. Each step is a name,
// "oncall", "team" or "chat"; step n waits n minutes.
func newOffice(t *testing.T, repeat int, steps ...string) *office {
	t.Helper()
	s, pool := setup(t)
	o := &office{Store: s, pool: pool}
	o.schedule, o.ids = crew(t, s, "ann", "bob")
	for _, name := range []string{"eve", "dan"} {
		u, err := s.CreateUser(t.Context(), org, store.User{Email: name, Name: name, Role: "user", TimeZone: "UTC"}, start)
		if err != nil {
			t.Fatal(err)
		}
		o.ids[name] = u.ID
	}
	for _, name := range []string{"ann", "bob", "dan"} {
		o.link(t, name, name)
	}
	for _, name := range []string{"dan", "eve"} {
		if _, err := s.PutTeamMember(t.Context(), org, o.schedule.TeamID, o.ids[name], "member", start); err != nil {
			t.Fatal(err)
		}
	}
	for _, chat := range []string{"shared", "chat"} {
		o.ids[chat] = uuid.NewString()
		exec(t, pool, `INSERT INTO chat_channel (organization_id, id, provider, external_chat_id, title, created_at, updated_at)
			VALUES ($1, $2, 'telegram', $3, $3, $4, $4)`, org, o.ids[chat], chat, start)
	}
	exec(t, pool, "UPDATE team SET shared_chat_channel_id = $1", o.ids["shared"])

	policy, err := s.CreatePolicy(t.Context(), org, store.Policy{TeamID: o.schedule.TeamID, Name: "P", Policy: escalation.Policy{
		Repeat: repeat, Steps: o.steps(steps...),
	}}, start)
	if err != nil {
		t.Fatal(err)
	}
	o.policy = policy
	exec(t, pool, "UPDATE integration SET escalation_policy_id = $1", policy.ID)
	return o
}

func (o *office) steps(names ...string) []escalation.Step {
	steps := make([]escalation.Step, len(names))
	for i, name := range names {
		steps[i] = escalation.Step{Kind: escalation.User, TargetID: o.ids[name], Wait: time.Duration(i+1) * time.Minute}
		switch name {
		case "oncall":
			steps[i].Kind, steps[i].TargetID = escalation.Schedule, o.schedule.ID
		case "team":
			steps[i].Kind, steps[i].TargetID = escalation.Team, o.schedule.TeamID
		case "chat":
			steps[i].Kind = escalation.ChatChannel
		}
	}
	return steps
}

func (o *office) link(t *testing.T, name, account string) {
	t.Helper()
	id := uuid.NewString()
	exec(t, o.pool, `INSERT INTO chat_identity (organization_id, id, user_id, provider, external_user_id, linked_at)
		VALUES ($1, $2, $3, 'telegram', $4, $5)`, org, id, o.ids[name], account, start)
	exec(t, o.pool, `INSERT INTO contact_method (organization_id, id, user_id, type, chat_identity_id, verified_at, created_at)
		VALUES ($1, $2, $3, 'telegram', $4, $5, $5)`, org, uuid.NewString(), o.ids[name], id, start)
}

func minute(n float64) time.Time { return start.Add(time.Duration(n * float64(time.Minute))) }

// receive processes a payload at a minute.
func (o *office) receive(t *testing.T, at float64, payload string) {
	t.Helper()
	insertAt(t, o.Store, minute(at), payload)
	if _, err := o.ProcessInbox(t.Context(), org, minute(at), 10, toPolicy); err != nil {
		t.Fatal(err)
	}
}

// pass executes the timers of each half minute from one to another.
func (o *office) pass(t *testing.T, from, to float64) {
	t.Helper()
	for now := from; now <= to; now += 0.5 {
		due, err := o.DueTimers(t.Context(), org, minute(now), allTimers, store.Timer{}, 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, timer := range due {
			if _, err := o.ExecuteTimer(t.Context(), org, timer, minute(now), func(tx *store.Store) error {
				return tx.Fire(t.Context(), org, timer, minute(now), voice)
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// messages returns "<minute> <recipient> <text>" of every notification.
func (o *office) messages(t *testing.T) string {
	t.Helper()
	var all string
	if err := o.pool.QueryRow(t.Context(), `SELECT coalesce(string_agg(concat_ws(' ', (extract(epoch FROM created_at - $1) / 60)::float8, recipient, message),
		E'\n' ORDER BY created_at, alert_group_id IS NULL, recipient), '') FROM notification`, start).Scan(&all); err != nil {
		t.Fatal(err)
	}
	return all
}

func (o *office) one(t *testing.T, sql string) string {
	t.Helper()
	var value string
	if err := o.pool.QueryRow(t.Context(), sql).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func (o *office) want(t *testing.T, want ...string) {
	t.Helper()
	if got := o.messages(t); got != strings.Join(want, "\n") {
		t.Errorf("messages:\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

const (
	runs    = "SELECT coalesce(string_agg(coalesce(end_reason, 'active'), ', ' ORDER BY started_at), '') FROM escalation_run"
	pending = "SELECT count(*)::text FROM alert_group_timer WHERE executed_at IS NULL"
)

// The first acceptance criterion of EXC-191, for each kind of target: E01,
// E07, E10, E11 and E12.
func TestTheRightPersonAtTheRightMinute(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 1, "oncall", "dan", "chat")
	o.receive(t, 0, "a firing")
	o.receive(t, 0.5, "a firing") // E29
	o.pass(t, 0, 20)
	o.want(t,
		"0 ann page 1.1", "1 dan page 1.2", "3 chat page 1.3",
		"6 ann page 2.1", "7 dan page 2.2", "9 chat page 2.3",
		"12 shared unclaimed")
	if got := o.one(t, runs) + o.one(t, pending); got != "exhausted0" {
		t.Errorf("runs and pending timers: %s", got)
	}
}

// E03 to E06 and E13. A person without a channel does not cost a minute.
func TestPeopleWhoCannotBePaged(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		steps []string
		want  []string
	}{
		{"E03 first", []string{"eve", "dan"}, []string{"0 dan page 1.2", "0 shared skipped 1.1 eve[eve]", "2 shared unclaimed"}},
		{"E03 later", []string{"dan", "eve", "ann"}, []string{"0 dan page 1.1", "1 ann page 1.3", "1 shared skipped 1.2 eve[eve]", "4 shared unclaimed"}},
		{"E04 and E06", []string{"team"}, []string{"0 dan page 1.1", "0 shared skipped 1.1 Core[eve]", "1 shared unclaimed"}},
		{"E05", []string{"team", "ann"}, []string{"0 ann page 1.2", "0 shared skipped 1.1 Core[dan eve]", "2 shared unclaimed"}},
		{"E13", []string{"eve", "eve"}, []string{"0 shared unclaimed 1.1 eve[eve] 1.2 eve[eve]"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, tt.steps...)
			if tt.name == "E05" {
				exec(t, o.pool, "UPDATE contact_method SET verified_at = NULL WHERE user_id = $1", o.ids["dan"])
			}
			o.receive(t, 0, "a firing")
			o.pass(t, 0, 10)
			o.want(t, tt.want...)
		})
	}
}

// A change during an edit must not be lost, and a source counts as much as a
// person.
func TestAChangeDuringAnEdit(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "dan")
	o.receive(t, 0, "a firing")
	claimed, err := o.ClaimNotifications(t.Context(), org, "telegram", minute(0), time.Minute, 10)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("%d messages, %v", len(claimed), err)
	}
	groupID := claimed[0].GroupID
	if done, err := o.Acknowledge(t.Context(), org, groupID, o.ids["dan"], minute(1)); err != nil || !done { // while it is being sent
		t.Fatal(done, err)
	}
	if _, err := o.MarkSent(t.Context(), org, claimed[0], minute(1), "77"); err != nil {
		t.Fatal(err)
	}
	claim := func(at float64) []store.Edit {
		t.Helper()
		edit, err := o.ClaimEdit(t.Context(), org, minute(at), time.Minute)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := o.ReleaseSlot(t.Context(), org, edit.Slot, minute(at), store.Release{}); err != nil {
			t.Fatal(err)
		}
		return []store.Edit{edit}
	}
	first := claim(1)
	if len(first) != 1 || first[0].ProviderMessageID != "77" || first[0].GroupID != groupID {
		t.Fatalf("edits %+v", first)
	}
	if again := claim(1.5); len(again) != 0 {
		t.Error("two processes have the same edit")
	}
	o.receive(t, 1.7, "a resolved")
	if err := o.FinishEdit(t.Context(), org, first[0], false); err != nil {
		t.Fatal(err)
	}
	if d, err := o.DescribeGroup(t.Context(), org, groupID); err != nil || !d.BySource || d.Status != "resolved" || !d.Since.Equal(minute(1.7)) {
		t.Errorf("the group is %+v, %v", d, err)
	}
	if crashed := claim(1.7); len(crashed) != 1 {
		t.Fatalf("%d edits after the second change, want 1", len(crashed))
	}
	last := claim(2.8) // the lease has ended
	if len(last) != 1 {
		t.Fatalf("%d edits after a crash, want 1", len(last))
	}
	if err := o.FinishEdit(t.Context(), org, last[0], true); err != nil {
		t.Fatal(err)
	}
	o.receive(t, 3, "a firing") // reopens the group
	if done, err := o.Acknowledge(t.Context(), org, groupID, o.ids["dan"], minute(4)); err != nil || !done {
		t.Fatal(done, err)
	}
	if edits := claim(10); len(edits) != 0 {
		t.Errorf("a closed message is changed again: %+v", edits)
	}
}

// Every message of an alert group names it, so that it gets buttons.
func TestMessagesNameTheirGroup(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "eve", "dan")
	o.receive(t, 0, "a firing") // pages dan, and tells the team about eve
	exec(t, o.pool, "UPDATE integration SET escalation_policy_id = NULL")
	o.receive(t, 0, "b firing") // goes to the chat of the server
	got, err := o.ClaimNotifications(t.Context(), org, "telegram", minute(1), time.Minute, 10)
	if err != nil || len(got) != 3 {
		t.Fatalf("%d messages, %v; want 3", len(got), err)
	}
	groups := map[string]int{}
	for _, n := range got {
		groups[n.GroupID]++
	}
	if len(groups) != 2 || groups[""] != 0 {
		t.Errorf("messages by group: %v", groups)
	}
}

// E02: the schedule has not begun.
func TestNobodyIsOnCall(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "oncall", "dan")
	if _, err := o.UpdateSchedule(t.Context(), org, o.schedule.ID, start, func(v *store.Schedule) { v.Rotation.StartsOn.Day += 7 }); err != nil {
		t.Fatal(err)
	}
	o.receive(t, 0, "a firing")
	o.want(t, "0 dan page 1.2", "0 shared skipped 1.1 Primary[]")
}

// E02 and EXC-383: a gap between two time windows, and overrides that end or
// begin exactly when the alert comes.
func TestAGapSkipsItsStep(t *testing.T) {
	t.Parallel()
	skipped := []string{"0 ann page 1.2", "0 shared skipped 1.1 Primary[]"}
	for _, tt := range []struct {
		name       string
		opens      int     // the minute at which the window of the day begins
		start, end float64 // of an override of dan, if it has an end
		want       []string
	}{
		{"a gap", 5, 0, 0, skipped},
		{"the window begins a minute later", 1, 0, 0, skipped},
		{"the window begins now", 0, 0, 0, []string{"0 ann page 1.1", "1 ann page 1.2"}},
		{"an override fills the gap", 5, -10, 10, []string{"0 dan page 1.1", "1 ann page 1.2"}},
		{"an override begins now", 5, 0, 10, []string{"0 dan page 1.1", "1 ann page 1.2"}},
		{"an override ends now", 5, -10, 0, skipped},
		{"an override begins a minute later", 5, 1, 10, skipped},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "oncall", "ann")
			if _, err := o.UpdateSchedule(t.Context(), org, o.schedule.ID, minute(-20), func(v *store.Schedule) {
				v.Rotation.Windows = []schedule.Window{{Start: schedule.TimeOfDay{Hour: start.Hour(), Minute: tt.opens}, End: schedule.TimeOfDay{Hour: start.Hour() + 1}}}
			}); err != nil {
				t.Fatal(err)
			}
			if tt.end != tt.start {
				if _, err := o.CreateOverride(t.Context(), org, o.schedule.ID, store.Override{UserID: o.ids["dan"], Start: minute(tt.start), End: minute(tt.end)}, minute(-20)); err != nil {
					t.Fatal(err)
				}
			}
			o.receive(t, 0, "a firing")
			o.pass(t, 0, 1)
			o.want(t, tt.want...)
		})
	}
}

// The gap begins while an escalation waits for its next step.
func TestAGapThatBeginsDuringAWait(t *testing.T) {
	t.Parallel()
	for closes, want := range map[int][]string{
		1: {"0 ann page 1.1", "1 dan page 1.3", "1 shared skipped 1.2 Primary[]"},
		2: {"0 ann page 1.1", "1 ann page 1.2"},
	} {
		o := newOffice(t, 0, "oncall", "oncall", "dan")
		if _, err := o.UpdateSchedule(t.Context(), org, o.schedule.ID, minute(-20), func(v *store.Schedule) {
			v.Rotation.Windows = []schedule.Window{{Start: schedule.TimeOfDay{Hour: start.Hour()}, End: schedule.TimeOfDay{Hour: start.Hour(), Minute: closes}}}
		}); err != nil {
			t.Fatal(err)
		}
		o.receive(t, 0, "a firing")
		o.pass(t, 0, 1)
		o.want(t, want...)
	}
}

// An unlinked account and an unverified one page nobody.
func TestOnlyAVerifiedAndLinkedAccountCounts(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann", "bob", "dan")
	exec(t, o.pool, "UPDATE chat_identity SET unlinked_at = $1 WHERE external_user_id = 'ann'", start)
	exec(t, o.pool, "UPDATE contact_method SET verified_at = NULL WHERE user_id = $1", o.ids["bob"])
	o.link(t, "dan", "dan-2") // both accounts ring
	o.receive(t, 0, "a firing")
	o.want(t, "0 dan page 1.3", "0 dan-2 page 1.3", "0 shared skipped 1.1 ann[ann] 1.2 bob[bob]")
}

// Without a shared channel the chat of the server hears it: nothing is lost.
func TestATeamWithoutASharedChannel(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "eve")
	exec(t, o.pool, "UPDATE team SET shared_chat_channel_id = NULL")
	o.receive(t, 0, "a firing")
	o.want(t, "0 server unclaimed 1.1 eve[eve]")
}

// E14: whenever the acknowledgement comes, nobody is paged after it.
func TestAnAcknowledgementAtAnyMoment(t *testing.T) {
	t.Parallel()
	all := []string{"0 ann page 1.1", "1 bob page 1.2", "3 ann page 2.1", "4 bob page 2.2"}
	for half := range 12 {
		at := float64(half) / 2
		t.Run(fmt.Sprint("minute ", at), func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 1, "ann", "bob")
			o.receive(t, 0, "a firing")
			o.pass(t, 0, at)
			acknowledge := func(name string) bool {
				t.Helper()
				done, err := o.Acknowledge(t.Context(), org, groupID(t, o.pool), o.ids[name], minute(at))
				if err != nil {
					t.Fatal(err)
				}
				return done
			}
			if !acknowledge("dan") || acknowledge("ann") {
				t.Error("not exactly the first acknowledgement counts")
			}
			if got := o.one(t, runs) + o.one(t, pending); got != "acknowledged1" { // the end of the acknowledgement
				t.Errorf("runs and pending timers: %s", got)
			}
			o.pass(t, at, 10)
			var want []string
			for _, message := range all {
				var due float64
				if _, err := fmt.Sscan(message, &due); err != nil {
					t.Fatal(err)
				}
				if due <= at {
					want = append(want, message)
				}
			}
			o.want(t, want...)
			if got := o.one(t, "SELECT status || ' ' || acknowledged_by_user_id FROM alert_group"); got != "acknowledged "+o.ids["dan"] {
				t.Error(got)
			}
		})
	}
}

// E15 and E26: the timer was listed before the acknowledgement.
func TestAStaleTimerPagesNobody(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann", "bob")
	o.receive(t, 0, "a firing")
	due, err := o.DueTimers(t.Context(), org, minute(1), allTimers, store.Timer{}, 10)
	if err != nil || len(due) != 1 {
		t.Fatal(due, err)
	}
	if _, err := o.Acknowledge(t.Context(), org, groupID(t, o.pool), o.ids["ann"], minute(1)); err != nil {
		t.Fatal(err)
	}
	if err := o.Fire(t.Context(), org, due[0], minute(1), voice); err != nil {
		t.Fatal(err)
	}
	o.want(t, "0 ann page 1.1")
}

// E27 and E31: a new run pages the same person for the same step again.
func TestAResolveEndsTheRunAndAReopenStartsANewOne(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann", "bob")
	o.receive(t, 0, "a firing")
	o.receive(t, 0.5, "a resolved")
	o.pass(t, 0.5, 2)
	o.receive(t, 3, "a firing")
	o.pass(t, 3, 4)
	o.want(t, "0 ann page 1.1", "0.5 shared a resolved", "3 ann page 1.1", "4 bob page 1.2")
	if got := o.one(t, runs); got != "resolved, active" {
		t.Error(got)
	}
}

// E32: the group stays closed, and a new one pages from the first step.
func TestAFiringEventAfterTheReopenWindow(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann", "bob")
	o.receive(t, 0, "a firing")
	o.receive(t, 0.5, "a resolved")
	o.receive(t, 5.5, "a firing")
	o.pass(t, 5.5, 6.5)
	o.want(t, "0 ann page 1.1", "0.5 shared a resolved", "5.5 ann page 1.1", "6.5 bob page 1.2")
	if got := o.one(t, "SELECT string_agg(status, ', ' ORDER BY first_event_at) FROM alert_group"); got != "resolved, firing" {
		t.Errorf("groups %s", got)
	}
}

// E08.
func TestASuppressedGroupPagesNobody(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann", "bob")
	o.receive(t, 0, "a firing")
	exec(t, o.pool, "UPDATE alert_group SET suppressed = true")
	o.pass(t, 0, 5)
	o.want(t, "0 ann page 1.1")
	if got := o.one(t, runs); got != "suppressed" {
		t.Error(got)
	}
}

// E09: the wait ends when the last page of the step has failed.
func TestAStepWhosePagesAllFail(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "dan", "ann", "bob")
	o.link(t, "dan", "dan-2")
	o.receive(t, 0, "a firing")
	pages := claim(t, o.Store, minute(0))
	if len(pages) != 2 {
		t.Fatal(pages)
	}
	fail := func(n store.Notification) {
		t.Helper()
		if err := o.MarkFailed(t.Context(), org, n, minute(0), "blocked"); err != nil {
			t.Fatal(err)
		}
	}
	fail(pages[0])
	o.pass(t, 0, 0.5)
	o.want(t, "0 dan page 1.1", "0 dan-2 page 1.1") // the other can still arrive
	fail(pages[1])
	o.pass(t, 0.5, 0.5)
	o.want(t, "0 dan page 1.1", "0 dan-2 page 1.1", "0.5 ann page 1.2", "0.5 shared skipped 1.1 [dan] failed")

	// One page that arrived keeps the wait.
	send(t, o.Store, minute(0.5))
	o.pass(t, 1, 2)
	if got := o.messages(t); strings.Contains(got, "bob") {
		t.Error(got)
	}
	o.pass(t, 2.5, 2.5)
	if got := o.messages(t); !strings.Contains(got, "2.5 bob page 1.3") {
		t.Error(got)
	}
}

// Two pages of a step that fail at the same moment also end its wait.
func TestTwoPagesFailTogether(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "dan", "ann")
	o.link(t, "dan", "dan-2")
	const alerts = 40
	for i := range alerts {
		o.receive(t, 0, fmt.Sprint("a", i, " firing"))
	}
	var pages []store.Notification
	for more := claim(t, o.Store, minute(0)); len(more) > 0; more = claim(t, o.Store, minute(0)) {
		pages = append(pages, more...)
		release(t, o.Store, minute(0), store.Release{}, more...)
	}
	if len(pages) != 2*alerts {
		t.Fatal(len(pages))
	}
	var wg sync.WaitGroup
	for _, page := range pages {
		wg.Go(func() {
			if err := o.MarkFailed(t.Context(), org, page, minute(0), "blocked"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if due, err := o.DueTimers(t.Context(), org, minute(0), allTimers, store.Timer{}, 2*alerts); err != nil || len(due) != alerts {
		t.Errorf("%d waits ended, want %d; %v", len(due), alerts, err)
	}
}

// Whoever has a verified address gets a copy of each page. It never stands for
// the page itself (EXC-217).
func TestCopiesByEmail(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "dan", "eve", "bob")
	copies := voice
	copies.EmailCopies = true
	address := func(name, address string, verified any) {
		exec(t, o.pool, `INSERT INTO contact_method (organization_id, id, user_id, type, address, verified_at, created_at)
			VALUES ($1, $2, $3, 'email', $4, $5, $6)`, org, uuid.NewString(), o.ids[name], address, verified, start)
	}
	address("dan", "dan@x", start)
	address("dan", "typo@x", nil)
	address("eve", "eve@x", start) // email alone is no way to page her
	address("bob", "bob@x", start)
	insertAt(t, o.Store, start, "a firing")
	if _, err := o.ProcessInbox(t.Context(), org, start, 10, func(e store.Event) store.Decision {
		d := toAlert(e)
		d.Voice = copies
		return d
	}); err != nil {
		t.Fatal(err)
	}
	o.want(t, "0 dan page 1.1", "0 dan@x page 1.1")

	pages := map[string]store.Notification{}
	for _, n := range claim(t, o.Store, start) {
		pages[n.Channel] = n
		if unwanted, err := o.CancelUnwanted(t.Context(), org, n); err != nil || unwanted != store.Wanted {
			t.Errorf("%s is not wanted, %v", n.Channel, err)
		}
	}
	const notified = "SELECT count(*)::text FROM alert_group_event WHERE kind = 'notified'"
	if !pages["email"].CausedAt.IsZero() || pages["telegram"].CausedAt.IsZero() {
		t.Error("a copy counts for the time to a page, or the page does not")
	}
	if _, err := o.MarkSent(t.Context(), org, pages["email"], start, "<1@x>"); err != nil {
		t.Fatal(err)
	}
	if got := o.one(t, notified); got != "0" {
		t.Error("a copy counts as a page in the log")
	}
	// Nobody has been paged, although the copy arrived.
	if err := o.MarkFailed(t.Context(), org, pages["telegram"], start, "blocked"); err != nil {
		t.Fatal(err)
	}
	fire := func(at float64) {
		t.Helper()
		due, err := o.DueTimers(t.Context(), org, minute(at), allTimers, store.Timer{}, 10)
		if err != nil || len(due) != 1 {
			t.Fatalf("%d timers at minute %v, %v", len(due), at, err)
		}
		if _, err := o.ExecuteTimer(t.Context(), org, due[0], minute(at), func(tx *store.Store) error {
			return tx.Fire(t.Context(), org, due[0], minute(at), copies)
		}); err != nil {
			t.Fatal(err)
		}
	}
	fire(0)
	o.want(t, "0 bob page 1.3", "0 bob@x page 1.3", "0 dan page 1.1", "0 dan@x page 1.1", "0 shared skipped 1.1 [dan] failed 1.2 eve[eve]")

	// A failed copy does not end the wait, and an address that is gone gets
	// nothing.
	exec(t, o.pool, "UPDATE contact_method SET verified_at = NULL WHERE address = 'bob@x'")
	for _, n := range claim(t, o.Store, start) {
		if n.Channel != "email" {
			continue
		}
		if unwanted, err := o.CancelUnwanted(t.Context(), org, n); err != nil || unwanted == store.Wanted {
			t.Errorf("a copy goes to an address that is not verified: %v", err)
		}
	}
	if due, err := o.DueTimers(t.Context(), org, start, allTimers, store.Timer{}, 10); err != nil || len(due) != 0 {
		t.Errorf("%d timers, %v", len(due), err)
	}
}

// A page is given up only if it has reached the person on another account, and
// if its own tries are used up or one of them may have arrived (EXC-359).
func TestAPageThatIsCovered(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		sent    string // the recipient that got the page
		outcome store.Outcome
		tries   int
		want    bool
	}{
		{"three tries", "dan2", "temporary_failure", 3, true},
		{"two tries", "dan2", "temporary_failure", 2, false},
		{"no answer", "dan2", "timeout", 1, true},
		{"nothing has arrived", "", "timeout", 5, false},
		{"a copy is no page", "dan@x", "timeout", 5, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "dan")
			o.link(t, "dan", "dan2")
			exec(t, o.pool, `INSERT INTO contact_method (organization_id, id, user_id, type, address, verified_at, created_at)
				VALUES ($1, $2, $3, 'email', 'dan@x', $4, $4)`, org, uuid.NewString(), o.ids["dan"], start)
			insertAt(t, o.Store, start, "a firing")
			if _, err := o.ProcessInbox(t.Context(), org, start, 10, func(e store.Event) store.Decision {
				d := toAlert(e)
				d.Voice = voice
				d.EmailCopies = true
				return d
			}); err != nil {
				t.Fatal(err)
			}
			var page store.Notification
			for _, n := range claim(t, o.Store, start) {
				switch n.Recipient {
				case "dan":
					page = n
				case tt.sent:
					if _, err := o.MarkSent(t.Context(), org, n, start, "1"); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := o.LogAttempt(t.Context(), org, page, store.Attempt{Outcome: tt.outcome, Error: "down", StartedAt: start, FinishedAt: start}); err != nil {
				t.Fatal(err)
			}
			exec(t, o.pool, "UPDATE notification SET attempt_count = $1 WHERE id = $2", tt.tries+1, page.ID) // the next try has begun
			covered, err := o.MarkCovered(t.Context(), org, page, start, 3)
			if err != nil || covered != tt.want {
				t.Errorf("covered %v, %v; want %v", covered, err, tt.want)
			}
			want := "sending"
			if tt.want {
				want = "failed"
			}
			if got := o.one(t, "SELECT status FROM notification WHERE recipient = 'dan'"); got != want {
				t.Errorf("the page is %s, want %s", got, want)
			}
		})
	}
}

// The time to a page ends with the page, also when a copy was faster.
func TestACopyIsNotTheFirstPage(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "dan")
	exec(t, o.pool, `INSERT INTO contact_method (organization_id, id, user_id, type, address, verified_at, created_at)
		VALUES ($1, $2, $3, 'email', 'dan@x', $4, $4)`, org, uuid.NewString(), o.ids["dan"], start)
	insertAt(t, o.Store, start, "a firing")
	if _, err := o.ProcessInbox(t.Context(), org, start, 10, func(e store.Event) store.Decision {
		d := toAlert(e)
		d.Voice = voice
		d.EmailCopies = true
		return d
	}); err != nil {
		t.Fatal(err)
	}
	pages := map[string]store.Notification{}
	for _, n := range claim(t, o.Store, start) {
		pages[n.Channel] = n
	}
	if _, err := o.MarkSent(t.Context(), org, pages["email"], start, "<1@x>"); err != nil {
		t.Fatal(err)
	}
	if first, err := o.MarkSent(t.Context(), org, pages["telegram"], start, "1"); err != nil || !first {
		t.Errorf("first %v, %v; want the page to count", first, err)
	}
}

// E33: the next step sees an override that was made during the wait.
func TestAScheduleThatChangesDuringAWait(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 1, "oncall")
	o.receive(t, 0, "a firing")
	if _, err := o.CreateOverride(t.Context(), org, o.schedule.ID, store.Override{UserID: o.ids["dan"], Start: minute(0.5), End: minute(60)}, minute(0.5)); err != nil {
		t.Fatal(err)
	}
	o.pass(t, 0, 1)
	o.want(t, "0 ann page 1.1", "1 dan page 2.1")
}

// E34, and a policy that is gone.
func TestAPolicyThatChangesDuringAWait(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann", "bob", "dan")
	o.receive(t, 0, "a firing")
	exec(t, o.pool, "DELETE FROM escalation_step WHERE position > 1")
	o.pass(t, 0, 1)
	o.want(t, "0 ann page 1.1", "1 shared unclaimed")

	exec(t, o.pool, "UPDATE escalation_policy SET repeat_count = 1")
	o.receive(t, 5, "b firing")
	exec(t, o.pool, "UPDATE integration SET escalation_policy_id = NULL")
	exec(t, o.pool, "DELETE FROM escalation_policy")
	o.pass(t, 5, 6)
	// Without a policy and a service no team is left to tell.
	o.want(t, "0 ann page 1.1", "1 shared unclaimed", "5 ann page 1.1", "6 server unclaimed")
}

// E35: what the unique key is for.
func TestAStepRunsOnceEvenIfItRunsTwice(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann", "bob", "dan")
	o.receive(t, 0, "a firing")
	due, err := o.DueTimers(t.Context(), org, minute(1), allTimers, store.Timer{}, 10)
	if err != nil || len(due) != 1 {
		t.Fatal(due, err)
	}
	if err := o.Fire(t.Context(), org, due[0], minute(1), voice); err != nil {
		t.Fatal(err)
	}
	if err := o.Fire(t.Context(), org, due[0], minute(1), voice); err == nil {
		t.Error("the same step has two timers")
	}
	o.want(t, "0 ann page 1.1", "1 bob page 1.2")
}

func TestAPolicyKeepsItsSteps(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 2, "oncall", "dan", "team", "chat")
	got, err := o.Policy(t.Context(), org, o.policy.ID)
	if err != nil || got.Repeat != 2 || !slices.Equal(got.Steps, o.steps("oncall", "dan", "team", "chat")) {
		t.Errorf("%+v, %v", got, err)
	}
	for name, bad := range map[string]escalation.Policy{
		"six repeats":   {Repeat: 6},
		"a short wait":  {Steps: []escalation.Step{{Kind: escalation.User, TargetID: o.ids["ann"], Wait: 59 * time.Second}}},
		"a long wait":   {Steps: []escalation.Step{{Kind: escalation.User, TargetID: o.ids["ann"], Wait: time.Hour + time.Second}}},
		"nobody":        {Steps: []escalation.Step{{Kind: escalation.User, TargetID: uuid.NewString(), Wait: time.Minute}}},
		"a wrong kind":  {Steps: []escalation.Step{{Kind: "robot", TargetID: o.ids["ann"], Wait: time.Minute}}},
		"a mixed-up ID": {Steps: []escalation.Step{{Kind: escalation.Team, TargetID: o.ids["ann"], Wait: time.Minute}}},
	} {
		if _, err := o.CreatePolicy(t.Context(), org, store.Policy{TeamID: o.schedule.TeamID, Name: name, Policy: bad}, start); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// E39: PostgreSQL is back, and pages of an earlier step are there that were
// not sent before. Each person hears once, whoever is quicker.
func TestOnePageAfterAnOutage(t *testing.T) {
	const send = `UPDATE notification SET status = 'sent', sent_at = $1 WHERE status = 'pending'`
	const claim = `UPDATE notification SET status = 'sending', lease_owner = 'x', lease_expires_at = $1 WHERE status = 'pending'`
	for name, tt := range map[string]struct {
		before func(t *testing.T, o *office) // what has become of the page of minute 0 when its step is executed, in minute 5
		want   string                        // all pages of ann
	}{
		"it was sent":                {func(t *testing.T, o *office) { exec(t, o.pool, send, minute(0.5)) }, "0 sent 1.1, 5 pending 2.2"},
		"it waits":                   {func(*testing.T, *office) {}, "0 cancelled 1.1, 5 pending 2.2"},
		"its sender is gone":         {func(t *testing.T, o *office) { exec(t, o.pool, claim, minute(0.5)) }, "0 cancelled 1.1, 5 pending 2.2"},
		"the notifier is sending it": {func(t *testing.T, o *office) { exec(t, o.pool, claim, minute(6.5)) }, "0 sending 2.2"},
		"the notifier has sent it":   {func(t *testing.T, o *office) { exec(t, o.pool, send, minute(4.9)) }, "0 sent 2.2"},
		"it could not be sent": {func(t *testing.T, o *office) {
			exec(t, o.pool, "UPDATE notification SET status = 'failed', failed_at = $1", minute(0.5))
		}, "0 failed 1.1, 5 pending 2.2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 5, "ann", "bob")
			o.receive(t, 0, "a firing")
			tt.before(t, o)
			o.pass(t, 5, 5.5) // the steps 1.2, 2.1 and 2.2 are late
			got := o.one(t, `SELECT string_agg((extract(epoch FROM created_at - '`+start.Format("2006-01-02T15:04:05Z")+`') / 60)::integer || ' ' || status || ' ' || loop_number || '.' || step_position, ', ' ORDER BY created_at)
				FROM notification WHERE recipient = 'ann'`)
			if got != tt.want {
				t.Errorf("pages of ann: %s, want %s", got, tt.want)
			}
			if got := o.one(t, "SELECT count(*) || ' ' || max(loop_number || '.' || step_position) FROM notification WHERE recipient = 'bob'"); got != "1 2.2" {
				t.Errorf("pages of bob: %s", got)
			}
			if got := o.one(t, "SELECT string_agg(loop_number || '.' || step_position, ' ' ORDER BY id) FROM alert_group_event WHERE kind = 'step_merged'"); got != "1.2 2.1" {
				t.Errorf("merged steps in the event log: %s", got)
			}
		})
	}
}
