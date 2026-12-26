// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

func (f *botFixture) schedule(t *testing.T, team, name string, participants ...store.User) store.Schedule {
	t.Helper()
	org := store.Default.OrganizationID
	owner, err := f.store.CreateTeam(t.Context(), org, team, start)
	if err != nil {
		t.Fatal(err)
	}
	v := store.Schedule{TeamID: owner.ID, Name: name, TimeZone: "UTC", Rotation: schedule.Layer{
		Frequency: schedule.Daily, StartsOn: schedule.Date{Year: start.Year(), Month: start.Month(), Day: start.Day()},
	}}
	for _, u := range participants {
		v.Rotation.Participants = append(v.Rotation.Participants, u.ID)
	}
	if v, err = f.store.CreateSchedule(t.Context(), org, v, start.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	return v
}

func (f *botFixture) onCall(t *testing.T, v store.Schedule, at time.Time) string {
	t.Helper()
	id, _, err := f.store.OnCallAt(t.Context(), store.Default.OrganizationID, v, at)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTakingOverOnCallDuty(t *testing.T) {
	t.Parallel()
	f := newBot(t)
	bob := f.user(t, "Bob")
	const explain = "Write the name of a schedule and a time from 15m to 24h, for example: /override Primary 2h. Schedules: Primary."
	f.wantAnswer(t, private(5, "/override Primary 2h"), onTelegram.askForCode) // a stranger
	f.wantAnswer(t, private(5, f.code(t, bob)), "Linked to Bob. Pages for you will arrive in this chat.")
	f.wantAnswer(t, private(5, "/override Primary 2h"), "There is no schedule yet.")
	primary := f.schedule(t, "Core", "Primary", f.ann)

	for _, text := range []string{
		"", "Primary", "2h", "Primary 14m", "Primary 25h", "Primary 0h", "Primary 2d", "Primary -2h", "Primary 1.5h", "Primary 99999m", "Secondary 2h", "primary/ 2h",
	} {
		f.wantAnswer(t, private(5, "/override "+text), explain)
	}
	f.wantAnswer(t, private(5, "/help"), "Write /override with a schedule and a time to take over on-call duty, or /unlink to stop pages to this account.")
	if got := f.onCall(t, primary, f.clock.Now()); got != f.ann.ID {
		t.Fatalf("on call is %s before anybody took over", got)
	}

	began := f.clock.Now().Add(onTelegram.pause) // when the message arrives
	f.wantAnswer(t, private(5, "/override  pRIMARY   90m "), "You are on call in Primary until "+began.Add(90*time.Minute).Format("2006-01-02 15:04 UTC-07:00")+".")
	for at, want := range map[time.Time]string{
		began.Add(-time.Nanosecond): f.ann.ID, began: bob.ID, began.Add(90*time.Minute - 1): bob.ID, began.Add(90 * time.Minute): f.ann.ID,
	} {
		if got := f.onCall(t, primary, at); got != want {
			t.Errorf("on call at %v is %s, want %s", at, got, want)
		}
	}
	f.wantAnswer(t, private(5, "/override Primary 15m"), "Another override of Primary is in the way. Nothing was changed.")
}

func TestTwoTeamsWithTheSameSchedule(t *testing.T) {
	t.Parallel()
	f := newBot(t)
	f.wantAnswer(t, private(5, f.code(t, f.ann)), "Linked to Ann. Pages for you will arrive in this chat.")
	bob := f.user(t, "Bob")
	core, payments := f.schedule(t, "Core", "On call", bob), f.schedule(t, "Payments", "On call", bob)
	f.wantAnswer(t, private(5, "/override on call 24h"), "More than one team has a schedule On call. Write Core/On call or Payments/On call.")
	began := f.clock.Now().Add(onTelegram.pause)
	f.wantAnswer(t, private(5, "/override payments/on call 24h"), "You are on call in On call until "+began.Add(24*time.Hour).Format("2006-01-02 15:04 UTC-07:00")+".")
	if got := f.onCall(t, core, began); got != bob.ID {
		t.Errorf("the other schedule has %s on call", got)
	}
	if got := f.onCall(t, payments, began); got != f.ann.ID {
		t.Errorf("on call is %q", got)
	}
}
