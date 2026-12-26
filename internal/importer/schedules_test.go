// SPDX-License-Identifier: Apache-2.0

package importer_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/importertest"
)

// now is a Friday.
var now = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// people are users whose ID is also the start of their email address.
func people(ids ...string) (users []importer.User) {
	for _, id := range ids {
		users = append(users, importer.User{ID: id, Email: id + "@example.com", Name: strings.ToUpper(id), TimeZone: "UTC"})
	}
	return users
}

// alone is a list of turns of one person each.
func alone(ids ...string) (turns [][]string) {
	for _, id := range ids {
		turns = append(turns, []string{id})
	}
	return turns
}

// convert imports one schedule.
func convert(s importer.Schedule) importer.Result {
	return importer.Convert(importer.Model{System: "Test", Users: people("a", "b", "c", "d", "e"), Schedules: []importer.Schedule{s}}, "Imported", now)
}

// compare asks both sides who is on call, for some days from now.
func compare(t *testing.T, s importer.Schedule, r importer.Result, days int, step time.Duration) (differences int) {
	t.Helper()
	end := now.AddDate(0, 0, days)
	imported := importertest.Imported(t, r.Change, r.Change.Configuration.Schedules, now, end)
	for at := now; at.Before(end); at = at.Add(step) {
		want := importertest.Source(s, at)
		for i := range want {
			want[i] += "@example.com"
		}
		if got := imported(at); !slices.Equal(got, want) {
			if differences++; differences < 4 {
				t.Errorf("at %s: %v are on call, want %v", at.Format(time.RFC3339), got, want)
			}
		}
	}
	return differences
}

// Whatever a schedule looks like, it is either skipped with a reason or has
// the same people on call.
func TestSchedulesKeepWhoIsOnCall(t *testing.T) {
	t.Parallel()
	const cases = 1500
	imported, several, ending := 0, 0, 0
	// The first ones have layers that end and overlap in a way that is rare.
	seeds := []uint64{3010, 3776, 5458, 5651}
	for seed := range uint64(cases) {
		seeds = append(seeds, seed)
	}
	for _, seed := range seeds {
		r := rand.New(rand.NewPCG(seed, 342)) //nolint:gosec // the same cases each time
		s := randomSchedule(r)
		result := convert(s)
		schedules := result.Change.Configuration.Schedules
		if len(schedules) == 0 {
			if len(result.Report.Skipped) == 0 {
				t.Errorf("seed %d: the schedule was skipped without a word", seed)
			}
			continue
		}
		left := s
		left.Layers = slices.DeleteFunc(slices.Clone(s.Layers), func(l importer.Layer) bool {
			return slices.ContainsFunc(result.Report.Skipped, func(line importer.Line) bool { return line.Kind == "schedule_layer" && line.ID == l.ID })
		})
		if compare(t, left, result, 16, time.Hour) > 0 {
			t.Fatalf("seed %d: %+v became %+v", seed, s, schedules)
		}
		imported++
		if len(schedules) > 1 {
			several++
		}
		if slices.ContainsFunc(s.Layers, func(l importer.Layer) bool { return l.End.After(now) }) {
			ending++
		}
	}
	t.Logf("%d of %d schedules imported, %d as several, %d with a layer that ends", imported, cases, several, ending)
	if imported < cases/4 || several < cases/20 || ending < cases/100 {
		t.Error("too few cases to prove anything")
	}
}

func randomSchedule(r *rand.Rand) importer.Schedule {
	s := importer.Schedule{ID: "s", Name: "Primary", TimeZone: "UTC", Additive: r.IntN(2) == 0}
	changes := []time.Time{now.Truncate(24*time.Hour).AddDate(0, 0, 1+r.IntN(5)), now.Truncate(24*time.Hour).AddDate(0, 0, 6+r.IntN(5))}
	often := r.IntN(2) == 0 // people have edited it
	for i := range 1 + r.IntN(5) {
		l := importer.Layer{
			ID: fmt.Sprintf("l%d", i), Weekly: r.IntN(2) == 0, Interval: 1 + r.IntN(2),
			Start: now.Truncate(24*time.Hour).AddDate(0, 0, -r.IntN(20)).Add(time.Duration(r.IntN(24)) * time.Hour),
		}
		if !s.Additive {
			l.Level = r.IntN(3)
		}
		if often {
			from := r.IntN(3)
			if from > 0 {
				l.Start = changes[from-1]
			}
			if to := from + r.IntN(3); to < 2 {
				l.End = changes[to]
			}
		}
		for range 1 + r.IntN(3) {
			turn := []string{"abcde"[r.IntN(5):][:1]}
			if r.IntN(8) == 0 {
				turn = append(turn, "abcde"[r.IntN(5):][:1])
			}
			l.Turns = append(l.Turns, turn)
		}
		for range max(0, r.IntN(4)-1) {
			w := importer.Window{Start: r.IntN(24) * 60, End: r.IntN(24) * 60}
			for d := range 7 {
				if r.IntN(2) == 0 {
					w.Weekdays = append(w.Weekdays, time.Weekday(d))
				}
			}
			l.Windows = append(l.Windows, w)
		}
		s.Layers = append(s.Layers, l)
	}
	return s
}

// A rotation can take over some time after another has ended, if none of the
// two would have anybody on call in between.
func TestARotationThatTakesOverLater(t *testing.T) {
	t.Parallel()
	taken := 0
	for seed := range uint64(1500) {
		r := rand.New(rand.NewPCG(seed, 344)) //nolint:gosec // the same cases each time
		window := importer.Window{Weekdays: []time.Weekday{time.Weekday(r.IntN(7)), time.Weekday(r.IntN(7))}, Start: r.IntN(24) * 60, End: r.IntN(24) * 60}
		end := now.Add(time.Duration(r.IntN(200)) * time.Hour)
		s := importer.Schedule{ID: "s", Name: "Primary", TimeZone: "Asia/Tokyo", Layers: []importer.Layer{
			{ID: "l1", Interval: 1, Start: now.AddDate(0, 0, -9), End: end, Turns: alone("a", "b"), Windows: []importer.Window{window}},
			{ID: "l2", Interval: 1, Start: end.Add(time.Duration(r.IntN(180)) * time.Hour), Turns: alone("c", "d"), Windows: []importer.Window{window}},
		}}
		result := convert(s)
		if len(result.Change.Configuration.Schedules) == 0 {
			continue
		}
		if s.Layers[1].Start.After(end) {
			taken++
		}
		if compare(t, s, result, 20, time.Hour) > 0 {
			t.Fatalf("seed %d: %+v", seed, s)
		}
	}
	if taken < 300 {
		t.Errorf("only %d cases with a rotation that takes over later", taken)
	}
}

func TestSchedulesInALocalTime(t *testing.T) {
	t.Parallel()
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	s := importer.Schedule{ID: "s", Name: "Primary", TimeZone: "Europe/Berlin", Layers: []importer.Layer{
		{ID: "l1", Weekly: true, Interval: 1, Start: time.Date(2026, 9, 7, 9, 0, 0, 0, berlin), Turns: alone("a", "b", "c")},
		{ID: "l2", Level: 1, Interval: 1, Start: time.Date(2026, 9, 7, 18, 0, 0, 0, berlin), Turns: alone("d", "e"), Windows: []importer.Window{{Start: 18 * 60, End: 9 * 60}}},
	}, Overrides: []importer.Override{{ID: "o1", UserID: "c", Start: now.Add(30 * time.Hour), End: now.Add(40 * time.Hour)}}}
	result := convert(s)
	if len(result.Change.Configuration.Schedules) != 1 || len(result.Change.Overrides) != 1 {
		t.Fatalf("got %+v", result)
	}
	compare(t, s, result, 120, 30*time.Minute) // over the change of the clocks in March
}

func TestTurnsOfHours(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 28, 6, 0, 0, 0, time.UTC)
	for _, hours := range []int{1, 4, 8, 12, 24, 48} {
		turns := alone("a", "b", "c", "d", "e")
		layers, problem := importer.Hours(importer.Layer{ID: "l1", Start: start, Turns: turns}, hours, time.UTC)
		if hours == 1 {
			continue // 24 layers are too many, which Convert says
		}
		if problem != "" {
			t.Errorf("%d hours: %s", hours, problem)
			continue
		}
		result := convert(importer.Schedule{ID: "s", Name: "Primary", TimeZone: "UTC", Layers: layers})
		imported := importertest.Imported(t, result.Change, result.Change.Configuration.Schedules, now, now.AddDate(0, 0, 14))
		for at := now; at.Before(now.AddDate(0, 0, 14)); at = at.Add(time.Hour) {
			want := turns[int(at.Sub(start)/time.Hour)/hours%len(turns)][0] + "@example.com"
			if got := imported(at); !slices.Equal(got, []string{want}) {
				t.Fatalf("turns of %d hours at %s: %v, want %s", hours, at, got, want)
			}
		}
	}
	for _, hours := range []int{0, 5, 36} {
		if _, problem := importer.Hours(importer.Layer{Start: start, Turns: alone("a")}, hours, time.UTC); problem == "" {
			t.Errorf("turns of %d hours were accepted", hours)
		}
	}
	if _, problem := importer.Hours(importer.Layer{Start: start, Turns: alone("a"), Windows: []importer.Window{{End: 60}}}, 12, time.UTC); problem == "" {
		t.Error("turns of hours with a window were accepted")
	}
}

func TestWindowsOfSeveralDays(t *testing.T) {
	t.Parallel()
	minutes := func(windows []importer.Window) (total int) {
		for _, w := range windows {
			length := w.End - w.Start
			if length <= 0 {
				length += 24 * 60
			}
			total += length * max(len(w.Weekdays), 1)
		}
		return total
	}
	for _, c := range []struct {
		weekly     bool
		from, to   time.Weekday
		start, end int
		want       int // minutes in a week
		windows    int
	}{
		{false, 0, 0, 540, 1080, 540, 1},
		{true, time.Monday, time.Monday, 540, 1080, 540, 1},
		{true, time.Friday, time.Saturday, 1080, 540, 900, 1},
		{true, time.Friday, time.Monday, 1080, 540, 360 + 2*1440 + 540, 4},
		{true, time.Monday, time.Monday, 540, 540, 7 * 1440, 8},
		{true, time.Friday, time.Monday, 0, 0, 3 * 1440, 3},
	} {
		got := importer.Windows(c.weekly, c.from, c.start, c.to, c.end)
		if minutes(got) != c.want || len(got) != c.windows {
			t.Errorf("%+v: %+v with %d minutes", c, got, minutes(got))
		}
	}
}
