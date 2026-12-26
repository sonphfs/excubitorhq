// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// keepHours gives the team working hours that begin at minute 60 and end at
// minute 90, every day.
func (o *office) keepHours(t *testing.T) {
	t.Helper()
	if _, err := o.UpdateTeam(t.Context(), org, o.schedule.TeamID, start, func(v *store.Team) {
		v.Hours = &schedule.Hours{TimeZone: "Asia/Ho_Chi_Minh", Windows: []schedule.Window{
			{Start: schedule.TimeOfDay{Hour: 17}, End: schedule.TimeOfDay{Hour: 17, Minute: 30}},
		}}
	}); err != nil {
		t.Fatal(err)
	}
}

// E37 and Requirement B5 (full routing): an alert of low severity waits for the working hours in
// the time zone of the team, and no other one does.
func TestLowSeverityWaitsForWorkingHours(t *testing.T) {
	t.Parallel()
	type step struct {
		at     float64
		action string // an event, or what a person does
	}
	const day = 24 * 60
	for name, tt := range map[string]struct {
		steps []step
		want  []string
	}{
		"before the hours":         {[]step{{10, "a info"}}, []string{"60 ann page 1.1", "61 shared unclaimed"}},
		"during the hours":         {[]step{{60, "a info"}}, []string{"60 ann page 1.1", "61 shared unclaimed"}},
		"after the hours":          {[]step{{90, "a info"}}, []string{"1500 ann page 1.1", "1501 shared unclaimed"}},
		"a warning":                {[]step{{10, "a warning"}}, []string{"10 ann page 1.1", "11 shared unclaimed"}},
		"a critical alert":         {[]step{{10, "a firing"}}, []string{"10 ann page 1.1", "11 shared unclaimed"}},
		"the same alert again":     {[]step{{10, "a info"}, {20, "a info"}}, []string{"60 ann page 1.1", "61 shared unclaimed"}},
		"it gets worse":            {[]step{{10, "a info"}, {20, "a warning"}, {30, "a firing"}}, []string{"20 ann page 1.1", "21 shared unclaimed"}},
		"it gets better too late":  {[]step{{10, "a warning"}, {10.5, "a info"}}, []string{"10 ann page 1.1", "11 shared unclaimed"}},
		"it ends in the meantime":  {[]step{{10, "a info"}, {20, "a resolved"}}, []string{"20 shared a resolved"}},
		"it comes back":            {[]step{{10, "a info"}, {20, "a resolved"}, {22, "a info"}}, []string{"20 shared a resolved", "60 ann page 1.1", "61 shared unclaimed"}},
		"somebody acknowledges it": {[]step{{10, "a info"}, {50, "ack"}}, []string{"80 ann page 1.1", "81 shared unclaimed"}},
		"an acknowledgement ends":  {[]step{{10, "a info"}, {70, "ack"}}, []string{"60 ann page 1.1", "61 shared unclaimed", "1500 ann page 1.1", "1501 shared unclaimed"}},
		"a snooze ends":            {[]step{{10, "a info"}, {65, "snooze"}}, []string{"60 ann page 1.1", "61 shared unclaimed", "1500 ann page 1.1", "1501 shared unclaimed"}},
		"somebody resolves it":     {[]step{{10, "a info"}, {50, "resolve"}}, nil},
		"two alerts":               {[]step{{10, "a info"}, {20, "b firing"}}, []string{"20 ann page 1.1", "21 shared unclaimed", "60 ann page 1.1", "61 shared unclaimed"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "ann")
			o.keepHours(t)
			done := 0.0
			for _, s := range tt.steps {
				o.pass(t, done, s.at)
				if done = s.at; strings.Contains(s.action, " ") {
					o.receive(t, s.at, s.action)
				} else if !o.act(t, s.at, s.action) {
					t.Fatalf("%s is refused", s.action)
				}
			}
			o.pass(t, done, 100)
			o.pass(t, day+50, day+100)
			o.want(t, tt.want...)
			if got := o.one(t, pending); got != "0" {
				t.Errorf("%s timers are left", got)
			}
		})
	}
}

func TestAGroupSaysThatItIsHeld(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	o.keepHours(t)
	o.receive(t, 10, "a info")
	if got := o.state(t); got.Status != "firing" || got.HeldUntil == nil || !got.HeldUntil.Equal(minute(60)) {
		t.Errorf("%+v", got)
	}
	if got, want := groupLog(t, o.pool), "600 created source, 600 held system"; got != want {
		t.Errorf("log %s, want %s", got, want)
	}
	o.pass(t, 60, 60)
	if got := o.state(t); got.HeldUntil != nil {
		t.Errorf("%+v", got)
	}
}

// A server that was down for the whole working day pages when it is back,
// and not a day later.
func TestALateEndOfAHoldPagesAtOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	o.keepHours(t)
	o.receive(t, 10, "a info")
	o.pass(t, 300, 300)
	o.want(t, "300 ann page 1.1")
}

func TestATeamWithoutWorkingHoursIsPagedAtOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	o.receive(t, 10, "a info")
	o.want(t, "10 ann page 1.1")
}

// The team that owns the service comes before the team of the policy.
func TestTheHoursOfTheOwnerOfTheServiceCount(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "ann")
	o.keepHours(t)
	owner, err := o.CreateTeam(t.Context(), org, "Owner", start)
	if err != nil {
		t.Fatal(err)
	}
	service, err := o.CreateService(t.Context(), org, store.Service{TeamID: owner.ID, Name: "Shop"}, start)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, o.pool, "UPDATE integration SET service_id = $1", service.ID)
	o.receive(t, 10, "a info")
	o.want(t, "10 ann page 1.1")
}
