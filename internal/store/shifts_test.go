// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// crew creates a daily schedule that begins at the time start, and its users.
func crew(t *testing.T, s *store.Store, names ...string) (store.Schedule, map[string]string) {
	t.Helper()
	team, err := s.CreateTeam(t.Context(), org, "Core", start)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{"": ""}
	v := store.Schedule{TeamID: team.ID, Name: "Primary", TimeZone: "UTC", Rotation: schedule.Layer{
		Frequency: schedule.Daily, StartsOn: schedule.Date{Year: start.Year(), Month: start.Month(), Day: start.Day()},
		HandoverTime: schedule.TimeOfDay{Hour: start.Hour()},
	}}
	for _, name := range names {
		u, err := s.CreateUser(t.Context(), org, store.User{Email: name, Name: name, Role: "user", TimeZone: "UTC"}, start)
		if err != nil {
			t.Fatal(err)
		}
		ids[name], ids[u.ID] = u.ID, name
		v.Rotation.Participants = append(v.Rotation.Participants, u.ID)
	}
	if v, err = s.CreateSchedule(t.Context(), org, v, start); err != nil {
		t.Fatal(err)
	}
	return v, ids
}

func recordAll(t *testing.T, s *store.Store, now time.Time) {
	t.Helper()
	for {
		found, err := s.RecordShifts(t.Context(), org, now)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			return
		}
	}
}

// history returns the log in lines like "0h-24h ann", in hours after start.
func history(t *testing.T, pool *pgxpool.Pool, ids map[string]string) string {
	t.Helper()
	rows, err := pool.Query(t.Context(), "SELECT starts_at, ends_at, user_id::text, override_id IS NOT NULL FROM oncall_shift_log ORDER BY starts_at")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var from, to time.Time
		var user string
		var override bool
		if err := rows.Scan(&from, &to, &user, &override); err != nil {
			t.Fatal(err)
		}
		line := fmt.Sprintf("%gh-%gh %s", from.Sub(start).Hours(), to.Sub(start).Hours(), ids[user])
		if override {
			line += " (override)"
		}
		lines = append(lines, line)
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	return strings.Join(lines, ", ")
}

func TestShiftsAreRecordedWhenTheyEnd(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	v, ids := crew(t, s, "ann", "bob", "cho")
	ctx := t.Context()
	want := func(when, want string) {
		t.Helper()
		if got := history(t, pool, ids); got != want {
			t.Errorf("%s:\n got %s\nwant %s", when, got, want)
		}
	}
	hour := func(h float64) time.Time { return start.Add(time.Duration(h * float64(time.Hour))) }

	recordAll(t, s, hour(23.9))
	want("before the first handover", "")
	recordAll(t, s, hour(24))
	recordAll(t, s, hour(24))
	want("at the first handover", "0h-24h ann")

	o, err := s.CreateOverride(ctx, org, v.ID, store.Override{UserID: ids["ann"], Start: hour(30), End: hour(36)}, hour(26))
	if err != nil {
		t.Fatal(err)
	}
	want("a change ends the present row", "0h-24h ann, 24h-26h bob")
	recordAll(t, s, hour(50)) // nobody looked for a day
	past := "0h-24h ann, 24h-26h bob, 26h-30h bob, 30h-36h ann (override), 36h-48h bob"
	want("two days later", past)
	if err := s.DeleteOverride(ctx, org, v.ID, o.ID, hour(50)); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("delete an override that is over: %v, want ErrNotFound", err)
	}

	// The third criterion of N18: a new rule does not change history.
	_, err = s.UpdateSchedule(ctx, org, v.ID, hour(51), func(v *store.Schedule) {
		v.Rotation.Participants = []string{ids["bob"]}
	})
	if err != nil {
		t.Fatal(err)
	}
	past += ", 48h-51h cho"
	want("a new rotation", past)
	_, err = s.UpdateSchedule(ctx, org, v.ID, hour(52), func(v *store.Schedule) { v.Name = "Main" })
	if err != nil {
		t.Fatal(err)
	}
	want("a new name", past)

	if err := s.DeleteSchedule(ctx, org, v.ID, hour(60)); err != nil {
		t.Fatal(err)
	}
	past += ", 51h-60h bob"
	want("the schedule is deleted", past)
	if err := s.DeleteUser(ctx, org, ids["cho"]); err != nil {
		t.Fatal(err)
	}
	want("a user is deleted", past)
}

// A gap between two windows is not in the log, and a layer that takes over
// ends the shift of the one below it.
func TestShiftsOfLayersAreRecorded(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	v, ids := crew(t, s, "ann", "bob", "cho")
	clock := func(hours int) schedule.TimeOfDay { return schedule.TimeOfDay{Hour: (start.Hour() + hours) % 24} }
	_, err := s.UpdateSchedule(t.Context(), org, v.ID, start, func(v *store.Schedule) {
		upper := v.Rotation
		upper.Participants = []string{ids["cho"]}
		upper.Windows = []schedule.Window{{Start: clock(4), End: clock(6)}}
		v.UpperLayers = []schedule.Layer{upper}
		v.Rotation.Participants = []string{ids["ann"], ids["bob"]}
		v.Rotation.Windows = []schedule.Window{{Start: clock(0), End: clock(10)}}
	})
	if err != nil {
		t.Fatal(err)
	}
	for h := range 60 {
		recordAll(t, s, start.Add(time.Duration(h)*time.Hour))
	}
	want := "0h-4h ann, 4h-6h cho, 6h-10h ann, 24h-28h bob, 28h-30h cho, 30h-34h bob, 48h-52h ann, 52h-54h cho, 54h-58h ann"
	if got := history(t, pool, ids); got != want {
		t.Errorf("the log:\n got %s\nwant %s", got, want)
	}
}

// Whatever happens to a schedule, the answer for an instant stays the one
// that was given at that instant.
//
// AC-N18-03.
func TestHistoryNeverChanges(t *testing.T) {
	t.Parallel()
	for seed := range uint64(6) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			s, pool := setup(t)
			v, ids := crew(t, s, "ann", "bob", "cho")
			r := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // a test that can be repeated
			people := []string{ids["ann"], ids["bob"], ids["cho"]}
			anyone := func() string { return people[r.IntN(3)] }
			ctx := t.Context()
			ask := func(at time.Time) string {
				t.Helper()
				v, err := s.Schedule(ctx, org, v.ID)
				if err != nil {
					t.Fatal(err)
				}
				user, override, err := s.OnCallAt(ctx, org, v, at)
				if err != nil {
					t.Fatal(err)
				}
				return ids[user] + " " + override
			}

			type answer struct {
				at  time.Time
				who string
			}
			var answers []answer
			now := start
			for range 80 {
				now = now.Add(time.Duration(r.Int64N(int64(20 * time.Hour))))
				var err error
				switch r.IntN(5) {
				case 0:
					_, err = s.RecordShifts(ctx, org, now)
				case 1:
					from := now.Add(time.Duration(r.Int64N(int64(40*time.Hour))) - 10*time.Hour)
					o := store.Override{UserID: anyone(), Start: from, End: from.Add(time.Duration(r.Int64N(int64(30*time.Hour))) + time.Second)}
					if _, err = s.CreateOverride(ctx, org, v.ID, o, now); errors.Is(err, store.ErrOverlap) {
						err = nil
					}
				case 2:
					var list []store.Override
					if list, err = s.Overrides(ctx, org, v.ID, now, 10); err == nil && len(list) > 0 {
						err = s.DeleteOverride(ctx, org, v.ID, list[r.IntN(len(list))].ID, now)
					}
				case 3:
					_, err = s.UpdateSchedule(ctx, org, v.ID, now, func(v *store.Schedule) {
						day := now.AddDate(0, 0, r.IntN(4)-2)
						v.Rotation.StartsOn = schedule.Date{Year: day.Year(), Month: day.Month(), Day: day.Day()}
						v.Rotation.HandoverTime.Hour = r.IntN(24)
						v.Rotation.Participants = []string{anyone(), anyone()}
						v.Rotation.Windows, v.UpperLayers = nil, nil
						if r.IntN(2) == 0 {
							v.Rotation.Windows = []schedule.Window{{Start: schedule.TimeOfDay{Hour: r.IntN(24)}, End: schedule.TimeOfDay{Hour: r.IntN(24)}}}
						}
						if r.IntN(2) == 0 {
							upper := v.Rotation
							upper.Participants = []string{anyone()}
							upper.Windows = []schedule.Window{{Start: schedule.TimeOfDay{Hour: r.IntN(24)}, End: schedule.TimeOfDay{Hour: r.IntN(24), Minute: 30}}}
							v.UpperLayers = []schedule.Layer{upper}
						}
					})
				}
				if err != nil {
					t.Fatal(err)
				}
				answers = append(answers, answer{now, ask(now)})
			}
			recordAll(t, s, now.Add(time.Hour))
			nobody := 0
			for _, a := range answers {
				if got := ask(a.at); got != a.who {
					t.Errorf("at %v it was %q, and is now said to be %q", a.at, a.who, got)
				}
				if a.who == " " {
					nobody++
				}
			}
			if nobody == len(answers) {
				t.Error("nobody was ever on call, so this proves nothing")
			}
			var overlaps int
			err := pool.QueryRow(ctx, `SELECT count(*) FROM oncall_shift_log a JOIN oncall_shift_log b
				ON a.starts_at < b.starts_at AND a.ends_at > b.starts_at`).Scan(&overlaps)
			if err != nil || overlaps != 0 {
				t.Errorf("%d rows overlap, %v", overlaps, err)
			}
		})
	}
}

// The test connects as a superuser. If even that role is refused, the role
// of the server is.
//
// AC-N18-04.
func TestTheShiftLogIsAppendOnly(t *testing.T) {
	t.Parallel()
	s, pool := setup(t)
	_, ids := crew(t, s, "ann")
	recordAll(t, s, start.Add(25*time.Hour))
	before := history(t, pool, ids)
	for _, sql := range []string{
		"UPDATE oncall_shift_log SET user_id = gen_random_uuid()",
		"DELETE FROM oncall_shift_log",
		"TRUNCATE oncall_shift_log",
	} {
		if _, err := pool.Exec(t.Context(), sql); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s: %v, want a refusal", sql, err)
		}
	}
	if after := history(t, pool, ids); after != before || !slices.Contains(strings.Split(after, ", "), "0h-24h ann") {
		t.Errorf("the log was %q and is %q", before, after)
	}
}
