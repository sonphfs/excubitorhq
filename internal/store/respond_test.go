// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/store"
)

// act lets dan do something at a minute.
func (o *office) act(t *testing.T, at float64, action string) bool {
	t.Helper()
	var done bool
	var err error
	switch id := groupID(t, o.pool); action {
	case "ack":
		done, err = o.Acknowledge(t.Context(), org, id, o.ids["dan"], minute(at))
	case "snooze":
		done, err = o.Snooze(t.Context(), org, id, o.ids["dan"], minute(at+30), minute(at))
	case "resolve":
		done, err = o.Resolve(t.Context(), org, id, o.ids["dan"], minute(at))
	}
	if err != nil {
		t.Fatal(err)
	}
	return done
}

func (o *office) state(t *testing.T) store.GroupState {
	t.Helper()
	state, err := o.GroupState(t.Context(), org, groupID(t, o.pool))
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func (o *office) timers(t *testing.T) string {
	t.Helper()
	return o.one(t, fmt.Sprintf(`SELECT coalesce(string_agg(kind || ' ' || (extract(epoch FROM due_at - '%s') / 60)::float8, ', ' ORDER BY kind), '')
		FROM alert_group_timer WHERE executed_at IS NULL`, start.Format(time.RFC3339)))
}

// The state and event matrix, except for timers and for people without the
// right to act: E14, E16 to E22 and E27 to E31. At minute 1, half a
// minute after the group got into its state.
func TestTheMatrixOfStatesAndEvents(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ state, event, status, timers string }{
		{"firing", "firing", "firing", "escalation_step 2"},
		{"firing", "resolved", "resolved", ""},
		{"firing", "ack", "acknowledged", "acknowledgement_expiry 31"},
		{"firing", "snooze", "snoozed", "snooze_expiry 31"},
		{"firing", "resolve", "resolved", ""},

		{"ack", "firing", "acknowledged", "acknowledgement_expiry 30.5"},
		{"ack", "resolved", "resolved", ""},
		{"ack", "ack", "refused", "acknowledgement_expiry 30.5"},
		{"ack", "snooze", "refused", "acknowledgement_expiry 30.5"},
		{"ack", "resolve", "resolved", ""},

		{"snooze", "firing", "snoozed", "snooze_expiry 30.5"},
		{"snooze", "resolved", "resolved", ""},
		{"snooze", "ack", "refused", "snooze_expiry 30.5"},
		{"snooze", "snooze", "refused", "snooze_expiry 30.5"},
		{"snooze", "resolve", "resolved", ""},

		{"resolve", "firing", "firing", "escalation_step 3"},
		{"resolve", "resolved", "resolved", ""},
		{"resolve", "ack", "refused", ""},
		{"resolve", "snooze", "refused", ""},
		{"resolve", "resolve", "refused", ""},
	} {
		t.Run(tt.state+" "+tt.event, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "bob", "ann")
			// The second step has a wait of two minutes.
			exec(t, o.pool, "UPDATE escalation_step SET wait_seconds = 120")
			o.receive(t, 0, "a firing")
			if tt.state != "firing" && !o.act(t, 0.5, tt.state) {
				t.Fatal("refused at the start")
			}
			before, pages := o.state(t), o.messages(t)
			switch tt.event {
			case "firing", "resolved":
				o.receive(t, 1, "a "+tt.event)
			default:
				if done := o.act(t, 1, tt.event); done != (tt.status != "refused") {
					t.Error("done:", done)
				}
			}
			after := o.state(t)
			if want := strings.Replace(tt.status, "refused", before.Status, 1); after.Status != want {
				t.Errorf("status %s, want %s", after.Status, want)
			}
			if got := o.timers(t); got != tt.timers {
				t.Errorf("timers %q, want %q", got, tt.timers)
			}
			if by := after.AcknowledgedBy; (by == o.ids["dan"]) != (after.Status == "acknowledged") {
				t.Errorf("acknowledged by %q", by)
			}
			if until := after.SnoozedUntil; (until != nil) != (after.Status == "snoozed") {
				t.Errorf("snoozed until %v", until)
			}
			// Only a reopen pages, and only the source says that it is over.
			want := pages
			switch {
			case tt.state == "resolve" && tt.event == "firing":
				want += "\n1 bob page 1.1"
			case tt.state != "resolve" && tt.event == "resolved":
				want += "\n1 shared a resolved"
			}
			if got := o.messages(t); got != want {
				t.Errorf("messages:\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// E24 and E25: a new run from the first step, and the log says why.
func TestAGroupReturnsToFiring(t *testing.T) {
	t.Parallel()
	for action, want := range map[string]string{
		"ack":    "0 created source, 30 acknowledged firing>acknowledged dan, 1830 acknowledgement_expired acknowledged>firing system",
		"snooze": "0 created source, 30 snoozed firing>snoozed dan, 1830 snooze_expired snoozed>firing system",
	} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "ann", "bob")
			o.receive(t, 0, "a firing")
			o.act(t, 0.5, action)
			o.pass(t, 0.5, 30)
			o.want(t, "0 ann page 1.1")
			o.pass(t, 30.5, 30.5)
			if got := strings.ReplaceAll(groupLog(t, o.pool), o.ids["dan"], "dan"); got != want {
				t.Errorf("log %s\nwant %s", got, want)
			}
			if got := o.state(t); got != (store.GroupState{Status: "firing"}) {
				t.Errorf("%+v", got)
			}
			o.pass(t, 31, 40)
			o.want(t, "0 ann page 1.1", "30.5 ann page 1.1", "31.5 bob page 1.2", "33.5 shared unclaimed")
		})
	}
}

// The limit comes from the policy. Without one it is half an hour, and the
// chat of the server hears of the group again.
func TestTheLimitOfAnAcknowledgement(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	exec(t, o.pool, "UPDATE escalation_policy SET ack_timeout_seconds = 300")
	o.receive(t, 0, "a firing")
	o.act(t, 0.5, "ack")
	if got := o.timers(t); got != "acknowledgement_expiry 5.5" {
		t.Error(got)
	}
	exec(t, o.pool, "UPDATE integration SET escalation_policy_id = NULL")
	o.pass(t, 5.5, 5.5)
	o.act(t, 6, "ack")
	if got := o.timers(t); got != "acknowledgement_expiry 36" {
		t.Error(got)
	}
	o.want(t, "0 ann page 1.1", "5.5 server unclaimed")
}

// E12: the mark stays until somebody takes the group (E14, E19, E21) or the
// source resolves it.
func TestAnUnclaimedGroup(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"ack", "snooze", "resolve", "resolved"} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "ann")
			o.receive(t, 0, "a firing")
			o.pass(t, 0, 1)
			if got := o.state(t); got.Status != "firing" || got.UnclaimedAt == nil || !got.UnclaimedAt.Equal(minute(1)) {
				t.Errorf("%+v", got)
			}
			if action == "resolved" {
				o.receive(t, 2, "a resolved")
			} else if !o.act(t, 2, action) {
				t.Error("refused")
			}
			if got := o.state(t); got.UnclaimedAt != nil {
				t.Errorf("%+v", got)
			}
		})
	}
}

func TestAnActionOnAnUnknownGroup(t *testing.T) {
	t.Parallel()
	s, _ := setup(t)
	id := uuid.NewString()
	if done, err := s.Acknowledge(t.Context(), org, id, id, start); done || err != nil {
		t.Error(done, err)
	}
	if _, err := s.GroupState(t.Context(), org, id); err != store.ErrNotFound { //nolint:errorlint // it is not wrapped
		t.Error(err)
	}
}

// Whatever people and the source do in whatever order: a group always has
// what comes next, nobody is paged unless it fires, and no page is doubled.
func TestAnyOrderOfEvents(t *testing.T) {
	t.Parallel()
	for seed := range uint64(12) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // the same cases each time
			o := newOffice(t, 1, "ann", "bob")
			exec(t, o.pool, "UPDATE escalation_policy SET ack_timeout_seconds = 300")
			o.receive(t, 0, "a firing")
			now := 0.0
			for step := range 60 {
				from := now
				now += float64(r.IntN(8)) / 2
				o.pass(t, from, now)
				status, pages := o.state(t).Status, o.one(t, "SELECT count(*)::text FROM notification WHERE user_id IS NOT NULL")
				event := []string{"firing", "firing", "resolved", "ack", "snooze", "resolve"}[r.IntN(6)]
				if event == "firing" || event == "resolved" {
					o.receive(t, now, "a "+event)
				} else {
					o.act(t, now, event)
				}
				if status != "resolved" && o.one(t, "SELECT count(*)::text FROM notification WHERE user_id IS NOT NULL") != pages {
					t.Fatalf("%d: %s of a group that is %s pages somebody", step, event, status)
				}
				// Of the group that is open, if there is one.
				got := o.one(t, `SELECT coalesce(string_agg(concat_ws(' ', g.status, t.kind, r.status, CASE WHEN g.unclaimed_at IS NOT NULL THEN 'unclaimed' END), ', '), 'none')
					FROM alert_group AS g
					LEFT JOIN alert_group_timer AS t ON t.alert_group_id = g.id AND t.executed_at IS NULL
					LEFT JOIN (SELECT alert_group_id, 'running' AS status FROM escalation_run WHERE ended_at IS NULL) AS r ON r.alert_group_id = g.id
					WHERE g.status <> 'resolved' OR t.id IS NOT NULL OR r.status IS NOT NULL`)
				switch got {
				case "none", "firing escalation_step running", "firing unclaimed", "acknowledged acknowledgement_expiry", "snoozed snooze_expiry":
				default:
					t.Fatalf("%d: after %s: %s", step, event, got)
				}
				if o.one(t, "SELECT count(*)::text FROM alert_group") != "1" {
					return // the helpers know one group only
				}
			}
			// The end of a page says when it was made; the log says when the group fired.
			if got := o.one(t, `SELECT count(*)::text FROM notification AS n WHERE n.user_id IS NOT NULL AND 'firing' <>
				(SELECT e.to_status FROM alert_group_event AS e WHERE e.to_status IS NOT NULL AND e.occurred_at < n.created_at ORDER BY e.id DESC LIMIT 1)
				AND NOT EXISTS (SELECT FROM alert_group_event AS e WHERE e.occurred_at = n.created_at AND e.to_status = 'firing')`); got != "0" {
				t.Errorf("%s pages while the group did not fire", got)
			}
		})
	}
}

// E26: a replica has listed the timer before the group left its state.
func TestAStaleTimerChangesNothing(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"ack", "snooze"} {
		o := newOffice(t, 0, "ann")
		o.receive(t, 0, "a firing")
		o.act(t, 0.5, action)
		due, err := o.DueTimers(t.Context(), org, minute(40), allTimers, store.Timer{}, 10)
		if err != nil || len(due) != 1 {
			t.Fatal(due, err)
		}
		o.act(t, 40, "resolve")
		if err := o.Fire(t.Context(), org, due[0], minute(40), voice); err != nil {
			t.Fatal(err)
		}
		if got := o.state(t).Status; got != "resolved" {
			t.Errorf("after %s: %s", action, got)
		}
		o.want(t, "0 ann page 1.1")
	}
}

// The second criterion of EXC-193: somebody hears of every alert, whatever
// the route of its integration is worth.
func TestNoAlertIsDroppedSilently(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		change string
		want   string
	}{
		"a policy":                      {"", "0 ann page 1.1"},
		"no policy":                     {"UPDATE integration SET escalation_policy_id = NULL", "0 server a firing"},
		"a policy without steps":        {"DELETE FROM escalation_step", "0 shared unclaimed"},
		"nobody can be paged":           {"DELETE FROM contact_method", "0 shared unclaimed 1.1 ann[ann]"},
		"nobody, and no shared channel": {"DELETE FROM contact_method; UPDATE team SET shared_chat_channel_id = NULL", "0 server unclaimed 1.1 ann[ann]"},
		"a deleted integration":         {"UPDATE integration SET deleted_at = now(), escalation_policy_id = NULL", "0 server a firing"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "ann")
			insertAt(t, o.Store, start, "a firing") // before the change
			if tt.change != "" {
				exec(t, o.pool, tt.change)
			}
			if _, err := o.ProcessInbox(t.Context(), org, start, 10, toPolicy); err != nil {
				t.Fatal(err)
			}
			o.want(t, tt.want)
		})
	}
}

// An alert that cannot be read has no group that could escalate.
func TestAnUnreadableAlertGoesToTheSharedChannel(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	insertAt(t, o.Store, start, "?")
	if _, err := o.ProcessInbox(t.Context(), org, start, 10, func(e store.Event) store.Decision {
		return store.Decision{Voice: voice, Message: string(e.Payload), MappingError: "no title"}
	}); err != nil {
		t.Fatal(err)
	}
	o.want(t, "0 shared ?")
}

// E14, E15, E19, E21 and E27: the group changes between the step and the
// send.
func TestAPageThatNobodyNeedsIsNotSent(t *testing.T) {
	t.Parallel()
	for change, want := range map[string]string{
		"nothing":  "ann sending",
		"ack":      "ann cancelled",
		"snooze":   "ann cancelled",
		"resolve":  "ann cancelled",
		"resolved": "ann cancelled, shared sending",
		"silence":  "ann cancelled",
		"reopen":   "ann cancelled, ann sending",
		"the end":  "ann sending, shared sending",
		"a policy": "ann sending",
		"late ack": "ann cancelled, shared sending",
		"unlink":   "ann cancelled",
		"relink":   "ann cancelled", // the account belongs to somebody else now
	} {
		// All others are not_firing.
		reasons := map[string]store.Unwanted{"silence": store.Suppressed, "reopen": store.Superseded, "unlink": store.Unlinked, "relink": store.Unlinked}
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "ann")
			o.receive(t, 0, "a firing")
			switch change {
			case "resolved":
				o.receive(t, 0.5, "a resolved")
			case "reopen":
				o.act(t, 0.5, "resolve")
				o.receive(t, 1, "a firing")
			case "silence":
				exec(t, o.pool, "UPDATE alert_group SET suppressed = true")
			case "the end":
				o.pass(t, 1, 1)
			case "late ack": // the run has ended, so only the group tells
				o.pass(t, 1, 1)
				o.act(t, 1, "ack")
			case "unlink":
				if err := o.UnlinkChatAccount(t.Context(), org, "telegram", "ann", minute(0.5)); err != nil {
					t.Fatal(err)
				}
			case "relink":
				exec(t, o.pool, `WITH u AS (
						INSERT INTO users (organization_id, id, email, name, role, time_zone, created_at, updated_at)
						SELECT organization_id, gen_random_uuid(), 'new', 'new', role, time_zone, created_at, updated_at FROM users LIMIT 1 RETURNING *),
					old AS (DELETE FROM contact_method)
					UPDATE chat_identity SET user_id = u.id FROM u`)
			case "a policy":
				exec(t, o.pool, "UPDATE integration SET escalation_policy_id = NULL; DELETE FROM escalation_policy")
			default:
				o.act(t, 0.5, change)
			}
			for all := claim(t, o.Store, minute(1)); len(all) > 0; all = claim(t, o.Store, minute(1)) {
				for _, n := range all {
					reason, err := o.CancelUnwanted(t.Context(), org, n)
					if err != nil {
						t.Fatal(err)
					}
					wanted, known := reasons[change]
					if !known {
						wanted = store.NotFiring
					}
					if reason != store.Wanted && reason != wanted {
						t.Errorf("cancelled as %s, want %s", reason, wanted)
					}
				}
				release(t, o.Store, minute(1), store.Release{}, all...)
			}
			if got := o.one(t, "SELECT string_agg(recipient || ' ' || status, ', ' ORDER BY recipient, created_at) FROM notification"); got != want {
				t.Errorf("%s, want %s", got, want)
			}
			// What was cancelled does not come back when the lease ends.
			for _, n := range claim(t, o.Store, minute(5)) {
				if strings.Count(want, "sending") == 0 {
					t.Errorf("claimed again: %+v", n)
				}
			}
		})
	}
}
