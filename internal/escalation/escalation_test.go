// SPDX-License-Identifier: Apache-2.0

package escalation

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

// policy makes a step for each word. The people of a step are named by it:
// "a+b" pages both, "-a" is a person without a channel, "nobody" is an empty
// schedule and "#ops" is a chat channel. Step n waits n minutes.
func policy(repeat int, steps string) Policy {
	p := Policy{Repeat: repeat}
	for i, target := range strings.Fields(steps) {
		p.Steps = append(p.Steps, Step{TargetID: target, Wait: time.Duration(i+1) * time.Minute})
	}
	return p
}

func find(s Step) (Reach, error) {
	var r Reach
	for name := range strings.SplitSeq(s.TargetID, "+") {
		switch {
		case name == "nobody":
		case name[0] == '#':
			r.ChatChannel = name
		case name[0] == '-':
			r.Unreachable = append(r.Unreachable, name[1:])
		default:
			r.UserIDs = append(r.UserIDs, name)
		}
	}
	return r, nil
}

// simulate runs a policy to its end without an acknowledgement and writes
// down each minute at which something happens.
func simulate(t *testing.T, p Policy) string {
	t.Helper()
	var log []string
	minute := 0
	for at, paged := First, false; ; {
		plan, err := Advance(p, at, paged, 0, find)
		if err != nil {
			t.Fatal(err)
		}
		line := fmt.Sprint(minute, ":")
		for _, n := range plan.Notices {
			line += fmt.Sprintf(" skip%d.%d%v", n.At.Loop, n.At.Step, n.UserIDs)
		}
		if plan.At != (Position{}) {
			line += fmt.Sprintf(" page%d.%d %s", plan.At.Loop, plan.At.Step, strings.Join(append(plan.UserIDs, plan.ChatChannels...), "+"))
		}
		if plan.Exhausted {
			return strings.Join(append(log, line+" end"), "\n")
		}
		log = append(log, line)
		if len(log) > 100 {
			t.Fatal("the run does not end")
		}
		minute += int(plan.Wait.Minutes())
		at, paged = plan.Next, true
	}
}

func TestTheRightPersonAtTheRightMinute(t *testing.T) {
	for _, tt := range []struct {
		name   string
		repeat int
		steps  string
		want   string
	}{
		{"E01, E10, E12", 0, "a b", "0: page1.1 a\n1: page1.2 b\n3: end"},
		{"E11", 2, "a b", "0: page1.1 a\n1: page1.2 b\n3: page2.1 a\n4: page2.2 b\n6: page3.1 a\n7: page3.2 b\n9: end"},
		{"E02 at the start", 0, "nobody b", "0: skip1.1[] page1.2 b\n2: end"},
		{"E03 in the middle", 1, "a -b c", "0: page1.1 a\n1: skip1.2[b] page1.3 c\n4: page2.1 a\n5: skip2.2[b] page2.3 c\n8: end"},
		{"E03 at the end of a loop", 1, "a -b", "0: page1.1 a\n1: skip1.2[b] page2.1 a\n2: skip2.2[b] end"},
		{"E04 and E06", 0, "a+-b+c d", "0: skip1.1[b] page1.1 a+c\n1: page1.2 d\n3: end"},
		{"E05", 0, "-a+-b c", "0: skip1.1[a b] page1.2 c\n2: end"},
		{"E07", 1, "#ops", "0: page1.1 #ops\n1: page2.1 #ops\n2: end"},
		{"E13", 5, "nobody -a", "0: skip1.1[] skip1.2[a] end"},
		{"no steps", 5, "", "0: end"},
	} {
		if got := simulate(t, policy(tt.repeat, tt.steps)); got != tt.want {
			t.Errorf("%s:\n%s\nwant\n%s", tt.name, got, tt.want)
		}
	}
}

// E34: the policy changes while a run waits.
func TestAPolicyThatBecameShorter(t *testing.T) {
	for _, tt := range []struct {
		at    Position
		paged bool
		want  Plan
	}{
		{Position{1, 3}, true, Plan{At: Position{2, 1}, UserIDs: []string{"a"}, Next: Position{2, 2}, Wait: time.Minute}},
		{Position{1, 3}, false, Plan{Exhausted: true}},
		{Position{2, 3}, true, Plan{Exhausted: true}},
		{Position{6, 1}, false, Plan{At: Position{6, 1}, UserIDs: []string{"a"}, Next: Position{6, 2}, Wait: time.Minute}}, // fewer repeats
	} {
		got, err := Advance(policy(1, "a"), tt.at, tt.paged, 0, find)
		if err != nil || fmt.Sprint(got) != fmt.Sprint(tt.want) {
			t.Errorf("from %v: %+v, %v; want %+v", tt.at, got, err, tt.want)
		}
	}
}

func TestAnErrorPagesNobody(t *testing.T) {
	broken := errors.New("broken")
	got, err := Advance(policy(0, "nobody a"), First, false, 0, func(s Step) (Reach, error) {
		if s.TargetID == "a" {
			return Reach{UserIDs: []string{"a"}}, broken
		}
		return Reach{}, nil
	})
	if !errors.Is(err, broken) || len(got.UserIDs)+len(got.Notices) != 0 {
		t.Errorf("%+v, %v", got, err)
	}
}

// E38: nothing ran for a while, and the step 1.2 is late. Step n waits n
// minutes.
func TestStepsThatFellDueTogether(t *testing.T) {
	for _, tt := range []struct {
		name   string
		repeat int
		steps  string
		late   time.Duration
		want   string // who is paged, the last step, the merged ones, and what is next
	}{
		{"one step", 0, "a b c d", 2*time.Minute - 1, "[b] {1 2} [] 2m0s {1 3} []"},
		{"two steps", 0, "a b c d", 2 * time.Minute, "[b c] {1 3} [{1 2}] 3m0s {1 4} []"},
		{"three steps, a person twice", 0, "a b c b+d", 5 * time.Minute, "[b c d] {1 4} [{1 2} {1 3}] 4m0s {1 5} []"},
		{"all steps: the last one still waits", 0, "a b c", time.Hour, "[b c] {1 3} [{1 2}] 3m0s {1 4} []"},
		{"another loop", 1, "a b", 2 * time.Minute, "[b a] {2 1} [{1 2}] 1m0s {2 2} []"},
		{"all loops", 5, "a b", 24 * time.Hour, "[b a] {6 2} [{1 2} {2 1} {2 2} {3 1} {3 2} {4 1} {4 2} {5 1} {5 2} {6 1}] 2m0s {6 3} []"},
		{"a step without people has no wait", 0, "a b nobody d", 2 * time.Minute, "[b d] {1 4} [{1 2}] 4m0s {1 5} [{{1 3} []}]"},
		{"nobody is left after it", 0, "a b nobody", 2 * time.Minute, "[b] {1 2} [] 2m0s {1 4} [{{1 3} []}]"},
		{"a chat channel", 0, "a #ops c #ops", time.Hour, "[c #ops] {1 4} [{1 2} {1 3}] 4m0s {1 5} []"},
	} {
		plan, err := Advance(policy(tt.repeat, tt.steps), Position{1, 2}, true, tt.late, find)
		got := fmt.Sprint(append(plan.UserIDs, plan.ChatChannels...), " ", plan.At, " ", plan.Merged, " ", plan.Wait, " ", plan.Next, " ", plan.Notices)
		if err != nil || plan.Exhausted || got != tt.want {
			t.Errorf("%s: %s, %v, exhausted %t; want %s", tt.name, got, err, plan.Exhausted, tt.want)
		}
	}
	// The end of the run is late: there is nobody left to page.
	if plan, err := Advance(policy(0, "a b"), Position{1, 3}, true, time.Hour, find); err != nil || !plan.Exhausted || plan.At != (Position{}) {
		t.Errorf("the end: %+v, %v", plan, err)
	}
}

// For any policy: a run ends, each loop pages the same people in the same
// order, and no person who can be paged is left out.
func TestEveryRunPagesEverybody(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same cases each time
	targets := []string{"a", "b+c", "-d", "e+-f", "nobody", "#ops"}
	for range 2000 {
		var steps, working []string
		for range random.IntN(6) {
			target := targets[random.IntN(len(targets))]
			steps = append(steps, target)
			if target != "-d" && target != "nobody" {
				working = append(working, strings.ReplaceAll(target, "+-f", ""))
			}
		}
		repeat := random.IntN(MaxRepeat + 1)
		run := simulate(t, policy(repeat, strings.Join(steps, " ")))
		var paged []string
		for line := range strings.SplitSeq(run, "\n") {
			if _, page, found := strings.Cut(line, " page"); found {
				paged = append(paged, strings.Fields(page)[1])
			}
		}
		if want := slices.Repeat(working, repeat+1); !slices.Equal(paged, want) {
			t.Fatalf("%v with %d repeats paged %v, want %v", steps, repeat, paged, want)
		}
	}
}
