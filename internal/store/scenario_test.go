// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/sonphfs/excubitorhq/internal/store"
)

// The state machine of an escalation (backlog task EXC-384). CI runs the
// tests TestEscalation... of this file also alone, with a limit of 5 seconds.

// scenario is a policy, what happens to its alerts, and what follows.
//
// The policy is a list of steps as in newOffice; "x2" repeats it twice. The
// script is a list of "<minute> <event> <argument>", in order. A minute alone
// lets time pass. The timers of a minute run before its event, unless a "-"
// follows the minute. The events are:
//
//	firing a, resolved a    the source says so of the alert a
//	ack a, snooze a, resolve a    dan does it, and "!" expects a refusal
//	fail ann    the pages to ann that wait cannot be delivered
//	link eve, unlink ann    the account for pages
//	override dan    dan takes the schedule over
//	policy ann bob x1    the policy changes
//	back    no timer has run since the event before it: PostgreSQL was down
type scenario struct{ name, policy, script, messages, groups string }

var scenarios = []scenario{
	// A step comes due.
	{"E01, E12: one step", "ann", "0 firing a, 5", "0 ann page 1.1; 1 shared unclaimed", "a firing unclaimed"},
	{"E10: two steps", "ann bob", "0 firing a, 5", "0 ann page 1.1; 1 bob page 1.2; 3 shared unclaimed", "a firing unclaimed"},
	{"E11: one repeat", "ann x1", "0 firing a, 5", "0 ann page 1.1; 1 ann page 2.1; 2 shared unclaimed", "a firing unclaimed"},
	{"E11: the most repeats", "ann x5", "0 firing a, 9", "0 ann page 1.1; 1 ann page 2.1; 2 ann page 3.1; 3 ann page 4.1; 4 ann page 5.1; 5 ann page 6.1; 6 shared unclaimed", "a firing unclaimed"},
	{"E01: who is on call", "oncall bob", "0 firing a, 1", "0 ann page 1.1; 1 bob page 1.2", "a firing"},
	{"E04, E06: a team", "team", "0 firing a, 5", "0 dan page 1.1; 0 shared skipped 1.1 Core[eve]; 1 shared unclaimed", "a firing unclaimed"},
	{"E07: a chat channel", "chat ann", "0 firing a, 5", "0 chat page 1.1; 1 ann page 1.2; 3 shared unclaimed", "a firing unclaimed"},
	{"E03: nobody to page in the first step", "eve ann", "0 firing a, 5", "0 ann page 1.2; 0 shared skipped 1.1 eve[eve]; 2 shared unclaimed", "a firing unclaimed"},
	{"E03: in the middle", "ann eve bob", "0 firing a, 9", "0 ann page 1.1; 1 bob page 1.3; 1 shared skipped 1.2 eve[eve]; 4 shared unclaimed", "a firing unclaimed"},
	{"E03, E12: in the last step", "ann eve", "0 firing a, 5", "0 ann page 1.1; 1 shared unclaimed 1.2 eve[eve]", "a firing unclaimed"},
	{"E03, E11: in the last step of a loop", "ann eve x1", "0 firing a, 5", "0 ann page 1.1; 1 ann page 2.1; 1 shared skipped 1.2 eve[eve]; 2 shared unclaimed 2.2 eve[eve]", "a firing unclaimed"},
	{"E13: a loop that pages nobody", "eve eve x5", "0 firing a, 5", "0 shared unclaimed 1.1 eve[eve] 1.2 eve[eve]", "a firing unclaimed"},
	{"E12: a policy without steps", "x5", "0 firing a, 5", "0 shared unclaimed", "a firing unclaimed"},
	{"E09: the page fails", "ann bob", "0 firing a, 0 fail ann, 5", "0 ann page 1.1; 0 bob page 1.2; 0 shared skipped 1.1 [ann] failed; 2 shared unclaimed", "a firing unclaimed"},
	{"E09: the page fails late in the wait", "ann bob", "0 firing a, 0.5 fail ann, 5", "0 ann page 1.1; 0.5 bob page 1.2; 0.5 shared skipped 1.1 [ann] failed; 2.5 shared unclaimed", "a firing unclaimed"},
	{"E09, E13: every page of a loop fails", "ann x5", "0 firing a, 0 fail ann, 5", "0 ann page 1.1; 0 shared unclaimed 1.1 [ann] failed", "a firing unclaimed"},
	{"E09: one of two steps fails", "ann bob x1", "0 firing a, 1 fail bob, 2", "0 ann page 1.1; 1 ann page 2.1; 1 bob page 1.2; 1 shared skipped 1.2 [bob] failed; 2 bob page 2.2", "a firing"},

	// Changes while a run is in progress.
	{"E33: an override", "ann oncall", "0 firing a, 0.5 override dan, 1", "0 ann page 1.1; 1 dan page 1.2", "a firing"},
	{"E03: an account that is unlinked", "ann bob dan", "0 firing a, 0.5 unlink bob, 1", "0 ann page 1.1; 1 dan page 1.3; 1 shared skipped 1.2 bob[bob]", "a firing"},
	{"E01: an account that is linked", "ann eve", "0 firing a, 0.5 link eve, 1", "0 ann page 1.1; 1 eve page 1.2", "a firing"},
	{"E34: another person", "ann bob", "0 firing a, 0.5 policy ann dan, 1", "0 ann page 1.1; 1 dan page 1.2", "a firing"},
	{"E34: one more step", "ann", "0 firing a, 0.5 policy ann bob, 5", "0 ann page 1.1; 1 bob page 1.2; 3 shared unclaimed", "a firing unclaimed"},
	{"E34: one step less", "ann bob", "0 firing a, 0.5 policy ann, 5", "0 ann page 1.1; 1 shared unclaimed", "a firing unclaimed"},
	{"E34: one step less, with a repeat", "ann bob x1", "0 firing a, 0.5 policy dan x1, 5", "0 ann page 1.1; 1 dan page 2.1; 2 shared unclaimed", "a firing unclaimed"},
	{"E34: one repeat more", "ann", "0 firing a, 0.5 policy ann x1, 5", "0 ann page 1.1; 1 ann page 2.1; 2 shared unclaimed", "a firing unclaimed"},
	{"E34: one repeat less", "ann x1", "0 firing a, 0.5 policy ann, 5", "0 ann page 1.1; 1 shared unclaimed", "a firing unclaimed"},

	// Steps that fall due while nothing runs. They are merged into the last one.
	{"E38: one step is late", "ann bob dan", "0 firing a, 2.5 back, 9", "0 ann page 1.1; 2.5 bob page 1.2; 4.5 dan page 1.3; 7.5 shared unclaimed", "a firing unclaimed"},
	{"E38: two steps are late", "ann bob dan", "0 firing a, 4 back, 9", "0 ann page 1.1; 4 bob page 1.3; 4 dan page 1.3; 7 shared unclaimed", "a firing unclaimed"},
	{"E38: a person of two steps", "ann bob bob", "0 firing a, 4 back, 9", "0 ann page 1.1; 4 bob page 1.3; 7 shared unclaimed", "a firing unclaimed"},
	{"E38: the end is late", "ann bob", "0 firing a, 30 back, 33", "0 ann page 1.1; 30 bob page 1.2; 32 shared unclaimed", "a firing unclaimed"},
	{"E38: only the end is late", "ann", "0 firing a, 30 back, 33", "0 ann page 1.1; 30 shared unclaimed", "a firing unclaimed"},
	{"E38, E11: two loops", "ann bob x2", "0 firing a, 5 back, 7", "0 ann page 1.1; 5 ann page 2.2; 5 bob page 2.2; 7 ann page 3.1", "a firing"},
	{"E38, E03: a step that pages nobody", "ann bob eve dan", "0 firing a, 4 back, 8", "0 ann page 1.1; 4 bob page 1.4; 4 dan page 1.4; 4 shared skipped 1.3 eve[eve]; 8 shared unclaimed", "a firing unclaimed"},
	{"E38, E07: a chat channel", "ann chat bob", "0 firing a, 4 back, 4", "0 ann page 1.1; 4 bob page 1.3; 4 chat page 1.3", "a firing"},
	{"E38, E14: an ack before the outage", "ann bob", "0 firing a, 0.5 ack a, 20 back, 21", "0 ann page 1.1", "a acknowledged"},
	{"E38, E25: the ack ends during the outage", "ann bob", "0 firing a, 0 ack a, 40 back, 41", "0 ann page 1.1; 40 ann page 1.1; 41 bob page 1.2", "a firing"},

	// Actions of a responder. dan is not in the policy.
	{"E14: an ack at once", "ann bob x1", "0 firing a, 0 ack a, 25", "0 ann page 1.1", "a acknowledged"},
	{"E14: an ack in the second step", "ann bob x1", "0 firing a, 1.5 ack a, 25", "0 ann page 1.1; 1 bob page 1.2", "a acknowledged"},
	{"E14: an ack in the second loop", "ann bob x1", "0 firing a, 3 ack a, 25", "0 ann page 1.1; 1 bob page 1.2; 3 ann page 2.1", "a acknowledged"},
	{"E15: an ack just before the step", "ann bob", "0 firing a, 1- ack a, 25", "0 ann page 1.1", "a acknowledged"},
	{"E15: an ack just after the step", "ann bob", "0 firing a, 1 ack a, 25", "0 ann page 1.1; 1 bob page 1.2", "a acknowledged"},
	{"E14: an ack after the end", "ann", "0 firing a, 3 ack a, 25", "0 ann page 1.1; 1 shared unclaimed", "a acknowledged"},
	{"E16: a second ack", "ann bob", "0 firing a, 0.5 ack a, 1 ack! a, 25", "0 ann page 1.1", "a acknowledged"},
	{"E17: an ack of a snoozed group", "ann bob", "0 firing a, 0.5 snooze a, 1 ack! a, 25", "0 ann page 1.1", "a snoozed"},
	{"E18: an ack of a resolved group", "ann bob", "0 firing a, 0.5 resolve a, 1 ack! a, 25", "0 ann page 1.1", "a resolved"},
	{"E18: a snooze of a resolved group", "ann bob", "0 firing a, 0.5 resolve a, 1 snooze! a, 25", "0 ann page 1.1", "a resolved"},
	{"E19: a snooze", "ann bob", "0 firing a, 0.5 snooze a, 25", "0 ann page 1.1", "a snoozed"},
	{"E19: a snooze after the end", "ann", "0 firing a, 3 snooze a, 25", "0 ann page 1.1; 1 shared unclaimed", "a snoozed"},
	{"E20: a snooze of an acknowledged group", "ann bob", "0 firing a, 0.5 ack a, 1 snooze! a, 25", "0 ann page 1.1", "a acknowledged"},
	{"E20: a second snooze", "ann bob", "0 firing a, 0.5 snooze a, 1 snooze! a, 25", "0 ann page 1.1", "a snoozed"},
	{"E21: a resolve", "ann bob", "0 firing a, 0.5 resolve a, 25", "0 ann page 1.1", "a resolved"},
	{"E21: a resolve of an acknowledged group", "ann bob", "0 firing a, 0.5 ack a, 1 resolve a, 40", "0 ann page 1.1", "a resolved"},
	{"E21: a resolve of a snoozed group", "ann bob", "0 firing a, 0.5 snooze a, 1 resolve a, 40", "0 ann page 1.1", "a resolved"},
	{"E22: a second resolve", "ann bob", "0 firing a, 0.5 resolve a, 1 resolve! a, 25", "0 ann page 1.1", "a resolved"},

	// Timers that return a group to firing.
	{"E25: an ack ends", "ann bob", "0 firing a, 1 ack a, 32", "0 ann page 1.1; 1 bob page 1.2; 31 ann page 1.1; 32 bob page 1.2", "a firing"},
	{"E25: an ack of the second loop ends", "ann bob x1", "0 firing a, 3 ack a, 33", "0 ann page 1.1; 1 bob page 1.2; 3 ann page 2.1; 33 ann page 1.1", "a firing"},
	{"E24: a snooze ends", "ann bob", "0 firing a, 0.5 snooze a, 31.5", "0 ann page 1.1; 30.5 ann page 1.1; 31.5 bob page 1.2", "a firing"},
	{"E25, E14: a second ack after the first has ended", "ann", "0 firing a, 0 ack a, 30.5 ack a, 60", "0 ann page 1.1; 30 ann page 1.1", "a acknowledged"},
	{"E21, E25: a resolve just before the end of an ack", "ann", "0 firing a, 0 ack a, 30- resolve a, 40", "0 ann page 1.1", "a resolved"},
	{"E24, E27: the source resolves during a snooze", "ann", "0 firing a, 0 snooze a, 10 resolved a, 40", "0 ann page 1.1; 10 shared a resolved", "a resolved"},
	{"E25, E12: nobody takes the group again", "ann", "0 firing a, 0 ack a, 40", "0 ann page 1.1; 30 ann page 1.1; 31 shared unclaimed", "a firing unclaimed"},

	// Events that repeat.
	{"E29: repeats during a wait", "ann bob", "0 firing a, 0 firing a, 0.5 firing a, 1", "0 ann page 1.1; 1 bob page 1.2", "a firing"},
	{"E29: a repeat after the end", "ann", "0 firing a, 2 firing a, 5", "0 ann page 1.1; 1 shared unclaimed", "a firing unclaimed"},
	{"E30: a repeat does not prolong an ack", "ann", "0 firing a, 0 ack a, 20 firing a, 30", "0 ann page 1.1; 30 ann page 1.1", "a firing"},
	{"E30: a repeat does not end a snooze", "ann", "0 firing a, 0 snooze a, 20 firing a, 29", "0 ann page 1.1", "a snoozed"},
	{"E27, E28: a resolve that repeats", "ann bob", "0 firing a, 0.5 resolved a, 0.5 resolved a, 1 resolved a, 5", "0 ann page 1.1; 0.5 shared a resolved", "a resolved"},

	// Events out of order. The order of arrival is the only one (ADR-0007).
	{"E28: a resolve without an alert", "ann", "0 resolved a, 5", "", ""},
	{"E28, E01: a resolve before its alert", "ann bob", "0 resolved a, 0.5 firing a, 1.5", "0.5 ann page 1.1; 1.5 bob page 1.2", "a firing"},
	{"E31: an alert after its resolve", "ann bob", "0 firing a, 0.5 resolved a, 0.5 firing a, 1.5", "0 ann page 1.1; 0.5 ann page 1.1; 0.5 shared a resolved; 1.5 bob page 1.2", "a firing"},
	{"E22, E28: the source resolves what a person has resolved", "ann", "0 firing a, 0.5 resolve a, 1 resolved a, 5", "0 ann page 1.1", "a resolved"},
	{"E31: the alert fires after a person has resolved it", "ann bob", "0 firing a, 0.5 resolve a, 5 firing a, 6", "0 ann page 1.1; 5 ann page 1.1; 6 bob page 1.2", "a firing"},
	{"E31: just within the time to reopen", "ann", "0 firing a, 0.5 resolved a, 5 firing a", "0 ann page 1.1; 0.5 shared a resolved; 5 ann page 1.1", "a firing"},
	{"E32: just after the time to reopen", "ann", "0 firing a, 0.5 resolved a, 5.5 firing a", "0 ann page 1.1; 0.5 shared a resolved; 5.5 ann page 1.1", "a resolved, a firing"},
	{"E31, E14: an ack of a reopened group", "ann bob", "0 firing a, 0.5 resolved a, 1 firing a, 1.5 ack a, 25", "0 ann page 1.1; 0.5 shared a resolved; 1 ann page 1.1", "a acknowledged"},
	{"E31: an alert that comes and goes", "ann bob", "0 firing a, 0.5 resolved a, 1 firing a, 1.5 resolved a, 2 firing a, 3", "0 ann page 1.1; 0.5 shared a resolved; 1 ann page 1.1; 1.5 shared a resolved; 2 ann page 1.1; 3 bob page 1.2", "a firing"},

	// Alerts do not know each other.
	{"E14: an ack of one of two alerts", "ann bob", "0 firing a, 0.5 firing b, 0.5 ack a, 2", "0 ann page 1.1; 0.5 ann page 1.1; 1.5 bob page 1.2", "a acknowledged, b firing"},
	{"E27: the end of one of two alerts", "ann bob", "0 firing a, 0 firing b, 0.5 resolved b, 1", "0 ann page 1.1; 0 ann page 1.1; 0.5 shared b resolved; 1 bob page 1.2", "a firing, b resolved"},
	{"E14, E19, E21: three alerts, three answers", "ann bob", "0 firing a, 0 firing b, 0 firing c, 0.5 ack a, 0.5 snooze b, 0.5 resolve c, 25", "0 ann page 1.1; 0 ann page 1.1; 0 ann page 1.1", "a acknowledged, b snoozed, c resolved"},
}

// Each scenario names its row of the decision table, for example E38.
func TestEscalationScenarios(t *testing.T) {
	t.Parallel()
	if len(scenarios) < 60 {
		t.Errorf("%d scenarios, want at least 60", len(scenarios))
	}
	share(t, scenarios, func(t *testing.T, o *office, s scenario) {
		o.play(t, s)
		if got := strings.ReplaceAll(o.messages(t), "\n", "; "); got != s.messages {
			t.Errorf("messages\n%s\nwant\n%s", strings.ReplaceAll(got, "; ", "\n"), strings.ReplaceAll(s.messages, "; ", "\n"))
		}
		got := o.one(t, `SELECT coalesce(string_agg(concat_ws(' ', fingerprint, status, CASE WHEN unclaimed_at IS NOT NULL THEN 'unclaimed' END), ', ' ORDER BY fingerprint, first_event_at), '') FROM alert_group`)
		if got != s.groups {
			t.Errorf("groups %q, want %q", got, s.groups)
		}
	})
}

// Whatever people and the source do, in whatever order:
//
//   - a group that is open has a timer, or its run has ended and it is marked
//     as unclaimed: it never gets stuck;
//   - nobody is paged for a group that is acknowledged, snoozed or resolved;
//   - no page is sent twice.
func TestEscalationProperties(t *testing.T) {
	t.Parallel()
	const cases, events = 30, 25
	seeds := make([]uint64, cases)
	for i := range seeds {
		seeds[i] = uint64(i)
	}
	share(t, seeds, func(t *testing.T, o *office, seed uint64) {
		r := rand.New(rand.NewPCG(seed, 384)) //nolint:gosec // the same cases each time
		pick := func(from ...string) string { return from[r.IntN(len(from))] }
		var steps []string
		for range r.IntN(4) {
			steps = append(steps, pick("ann", "bob", "eve", "oncall", "team", "chat"))
		}
		s := scenario{policy: fmt.Sprintf("%s x%d", strings.Join(steps, " "), r.IntN(3))}
		now := 0.0
		for range events {
			now += float64(r.IntN(8)) / 2
			if r.IntN(12) == 0 {
				now += 30 // until an ack or a snooze ends
			}
			event := pick("firing", "firing", "firing", "resolved", "ack?", "ack?", "snooze?", "resolve?")
			s.script += fmt.Sprintf("%v%s %s %s, ", now, pick("", "", "-"), event, pick("a", "b"))
			if r.IntN(10) == 0 {
				s.script += fmt.Sprintf("%v fail %s, ", now, pick("ann", "bob", "dan"))
			}
		}
		s.script += fmt.Sprint(now + 3)
		o.play(t, s)
		if t.Failed() {
			t.Logf("policy %q, script %q", s.policy, s.script)
		}
	})
}

// share runs f for every case. Cases share a few databases, because a new one
// for each would take most of the time.
func share[T any](t *testing.T, cases []T, f func(t *testing.T, o *office, c T)) {
	t.Helper()
	const offices = 4
	queue := make(chan int, len(cases))
	for i := range cases {
		queue <- i
	}
	close(queue)
	var working sync.WaitGroup
	for range offices {
		o := newOffice(t, 0)
		working.Go(func() {
			for i := range queue {
				t.Run(caseName(cases[i], i), func(t *testing.T) {
					o.reset(t)
					f(t, o, cases[i])
				})
			}
		})
	}
	working.Wait()
}

func caseName(c any, i int) string {
	if s, ok := c.(scenario); ok {
		return s.name
	}
	return fmt.Sprint("seed ", i)
}

// reset makes the office forget its alerts, and what a scenario has changed.
func (o *office) reset(t *testing.T) {
	t.Helper()
	// Some tables only take new rows; this gets around their triggers.
	exec(t, o.pool, `BEGIN; SET LOCAL session_replication_role = replica;
		DELETE FROM alert_group_button; DELETE FROM notification_attempt; DELETE FROM notification; DELETE FROM alert_group_timer;
		DELETE FROM alert_group_event; DELETE FROM alert_event; DELETE FROM escalation_run; DELETE FROM alert_group;
		DELETE FROM send_slot; DELETE FROM schedule_override; DELETE FROM contact_method; DELETE FROM chat_identity; COMMIT`)
	for _, name := range []string{"ann", "bob", "dan"} {
		o.link(t, name, name)
	}
}

func (o *office) setPolicy(t *testing.T, policy string) {
	t.Helper()
	names, repeat := strings.Fields(policy), 0
	if last := len(names) - 1; last >= 0 && names[last][0] == 'x' {
		var err error
		if repeat, err = strconv.Atoi(names[last][1:]); err != nil {
			t.Fatal(err)
		}
		names = names[:last]
	}
	if _, err := o.UpdatePolicy(t.Context(), org, o.policy.ID, start, func(p *store.Policy) {
		p.Repeat, p.Steps = repeat, o.steps(names...)
	}); err != nil {
		t.Fatal(err)
	}
}

// play runs the script of a scenario, and checks after each event what is
// true of every escalation.
func (o *office) play(t *testing.T, s scenario) {
	t.Helper()
	o.setPolicy(t, s.policy)
	from := 0.0 // the timers before it have run
	before := map[string]string{}
	for item := range strings.SplitSeq(s.script, ", ") {
		at, event, _ := strings.Cut(item, " ")
		early := strings.HasSuffix(at, "-")
		minute, err := strconv.ParseFloat(strings.TrimSuffix(at, "-"), 64)
		if err != nil {
			t.Fatalf("%q: %v", item, err)
		}
		if event == "back" {
			o.pass(t, minute, minute)
			before = o.check(t, before, item)
			from = minute
			continue
		}
		until := minute
		if early {
			until -= 0.5
		}
		for due := o.nextTimer(t, from); due <= until; due = o.nextTimer(t, from) {
			o.pass(t, due, due)
			before = o.check(t, before, fmt.Sprint("minute ", due))
			if o.nextTimer(t, from) == due {
				t.Fatalf("minute %v: a timer stays due", due)
			}
		}
		from = minute
		if event != "" {
			o.happen(t, minute, event)
			before = o.check(t, before, item)
		}
	}
}

// nextTimer returns the minute at which something falls due, but none before
// from. Every script and every wait keeps to half minutes.
func (o *office) nextTimer(t *testing.T, from float64) float64 {
	t.Helper()
	var due *float64
	if err := o.pool.QueryRow(t.Context(), "SELECT (extract(epoch FROM min(due_at) - $1) / 60)::float8 FROM alert_group_timer WHERE executed_at IS NULL", start).Scan(&due); err != nil {
		t.Fatal(err)
	}
	if due == nil {
		return math.Inf(1)
	}
	return max(*due, from)
}

func (o *office) happen(t *testing.T, at float64, event string) {
	t.Helper()
	verb, argument, _ := strings.Cut(event, " ")
	switch verb {
	case "firing", "resolved":
		o.receive(t, at, argument+" "+verb)
	case "fail":
		for {
			pages := claim(t, o.Store, minute(at))
			for _, page := range pages {
				var err error
				if page.Recipient == argument {
					err = o.MarkFailed(t.Context(), org, page, minute(at), "blocked")
				} else {
					_, err = o.MarkSent(t.Context(), org, page, minute(at), "1")
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			release(t, o.Store, minute(at), store.Release{}, pages...)
			if len(pages) == 0 {
				return
			}
		}
	case "link":
		o.link(t, argument, argument)
	case "unlink":
		if err := o.UnlinkChatAccount(t.Context(), org, "telegram", argument, minute(at)); err != nil {
			t.Fatal(err)
		}
	case "override":
		if _, err := o.CreateOverride(t.Context(), org, o.schedule.ID, store.Override{UserID: o.ids[argument], Start: minute(at), End: minute(at + 60)}, minute(at)); err != nil {
			t.Fatal(err)
		}
	case "policy":
		o.setPolicy(t, argument)
	default:
		o.respond(t, at, verb, argument)
	}
}

// respond lets dan answer the newest group of an alert.
func (o *office) respond(t *testing.T, at float64, verb, fingerprint string) {
	t.Helper()
	var id string
	err := o.pool.QueryRow(t.Context(), "SELECT id FROM alert_group WHERE fingerprint = $1 ORDER BY first_event_at DESC LIMIT 1", fingerprint).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) && strings.HasSuffix(verb, "?") {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	var done bool
	switch strings.TrimRight(verb, "!?") {
	case "ack":
		done, err = o.Acknowledge(t.Context(), org, id, o.ids["dan"], minute(at))
	case "snooze":
		done, err = o.Snooze(t.Context(), org, id, o.ids["dan"], minute(at+30), minute(at))
	case "resolve":
		done, err = o.Resolve(t.Context(), org, id, o.ids["dan"], minute(at))
	default:
		t.Fatalf("unknown event %q", verb)
	}
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(verb, "?") && done == strings.HasSuffix(verb, "!") {
		t.Errorf("minute %v: %s %s: done is %t", at, verb, fingerprint, done)
	}
}

// check fails the test if a group is in a state that no escalation may have.
// It returns "<status> <pages>" of every group; before is its last answer.
func (o *office) check(t *testing.T, before map[string]string, when string) map[string]string {
	t.Helper()
	after, mistakes := o.inspect(t, before)
	for _, mistake := range mistakes {
		t.Errorf("%s: %s", when, mistake)
	}
	return after
}

func (o *office) inspect(t *testing.T, before map[string]string) (after map[string]string, mistakes []string) {
	t.Helper()
	rows, err := o.pool.Query(t.Context(), `SELECT g.id, g.fingerprint, g.status,
			(SELECT count(*)::text FROM notification AS n WHERE n.alert_group_id = g.id) AS pages,
			concat_ws(' ', g.status, (SELECT string_agg(t.kind, ' ') FROM alert_group_timer AS t WHERE t.alert_group_id = g.id AND t.executed_at IS NULL),
				(SELECT string_agg('running', ' ') FROM escalation_run AS r WHERE r.alert_group_id = g.id AND r.ended_at IS NULL),
				CASE WHEN g.unclaimed_at IS NOT NULL THEN 'unclaimed' END) AS next,
			(SELECT count(*) FROM (SELECT FROM notification AS n WHERE n.alert_group_id = g.id
				GROUP BY n.escalation_run_id, n.loop_number, n.step_position, n.channel, n.recipient HAVING count(*) > 1) AS d) AS doubled
		FROM alert_group AS g`)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		ID, Fingerprint, Status, Pages, Next string
		Doubled                              int
	}])
	if err != nil {
		t.Fatal(err)
	}
	after = map[string]string{}
	for _, g := range groups {
		if !slices.Contains([]string{"firing escalation_step running", "firing unclaimed", "acknowledged acknowledgement_expiry", "snoozed snooze_expiry", "resolved"}, g.Next) {
			mistakes = append(mistakes, g.Fingerprint+" is "+g.Next)
		}
		if _, pages, known := strings.Cut(before[g.ID], " "); known && g.Status != "firing" && pages != g.Pages {
			mistakes = append(mistakes, g.Fingerprint+" is "+g.Status+" and pages somebody")
		}
		if g.Doubled > 0 {
			mistakes = append(mistakes, fmt.Sprintf("%s has %d pages twice", g.Fingerprint, g.Doubled))
		}
		after[g.ID] = g.Status + " " + g.Pages
	}
	return after, mistakes
}

// The checks above find what they are for.
func TestEscalationMistakesAreFound(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0)
	page := func(step, rule int) string {
		return fmt.Sprintf(`INSERT INTO notification (organization_id, id, alert_group_id, escalation_run_id, loop_number, step_position, rule_position,
				user_id, channel, recipient, message, created_at, next_attempt_at)
			SELECT organization_id, gen_random_uuid(), alert_group_id, escalation_run_id, 1, %d, %d,
				user_id, channel, recipient, message, created_at, next_attempt_at FROM notification`, step, rule)
	}
	for _, tt := range []struct{ script, mistake, want string }{
		{"0 firing a", "DELETE FROM alert_group_timer", "a is firing running"},
		{"0 firing a, 0.5 ack a", page(2, 0), "a is acknowledged and pages somebody"},
		{"0 firing a", page(1, 1), "a has 1 pages twice"},
	} {
		o.reset(t)
		o.play(t, scenario{policy: "ann bob", script: tt.script})
		before, _ := o.inspect(t, nil)
		exec(t, o.pool, tt.mistake)
		if _, mistakes := o.inspect(t, before); strings.Join(mistakes, "; ") != tt.want {
			t.Errorf("found %q, want %q", mistakes, tt.want)
		}
	}
}
