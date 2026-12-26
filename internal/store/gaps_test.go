// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// lookForGaps looks for gaps every five minutes, from one hour after the start to
// another, like the engine does.
func (o *office) lookForGaps(t *testing.T, from, to float64) {
	t.Helper()
	for now := from * 60; now <= to*60; now += 5 {
		for {
			found, err := o.WarnOfGaps(t.Context(), org, minute(now), voice)
			if err != nil {
				t.Fatal(err)
			}
			if !found {
				break
			}
		}
	}
}

func (o *office) lead(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := o.PutTeamMember(t.Context(), org, o.schedule.TeamID, o.ids[name], "manager", start); err != nil {
			t.Fatal(err)
		}
	}
}

func (o *office) change(t *testing.T, at float64, change func(*schedule.Layer)) {
	t.Helper()
	if _, err := o.UpdateSchedule(t.Context(), org, o.schedule.ID, minute(at*60), func(v *store.Schedule) { change(&v.Rotation) }); err != nil {
		t.Fatal(err)
	}
}

func (o *office) cover(t *testing.T, name string, now, from, to float64) string {
	t.Helper()
	v, err := o.CreateOverride(t.Context(), org, o.schedule.ID, store.Override{UserID: o.ids[name], Start: minute(from * 60), End: minute(to * 60)}, minute(now*60))
	if err != nil {
		t.Fatal(err)
	}
	return v.ID
}

// weekdays leaves the weekend without anybody. The clock starts on a Monday
// at 9:00, so the gap goes from hour 111 to hour 159.
func weekdays(l *schedule.Layer) {
	l.Windows = []schedule.Window{{
		ByDay: []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}, Start: schedule.TimeOfDay{}, End: schedule.TimeOfDay{},
	}}
}

// Requirement B2 and the first acceptance criterion of EXC-304: each gap
// warns every manager once, 24 hours ahead.
func TestAGapWarnsTheManagersOnceADayAhead(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "oncall")
	o.lead(t, "dan", "ann", "eve") // eve has no Telegram
	o.change(t, 0, weekdays)
	o.lookForGaps(t, 0, 86)
	o.want(t)
	o.lookForGaps(t, 86, 230) // the whole weekend and the days after it
	o.want(t, "5220 ann gap Primary 111h-159h", "5220 dan gap Primary 111h-159h")
	o.lookForGaps(t, 230, 300) // the next weekend
	o.want(t, "5220 ann gap Primary 111h-159h", "5220 dan gap Primary 111h-159h",
		"15300 ann gap Primary 279h-327h", "15300 dan gap Primary 279h-327h")
}

func TestGapsAreForTheSharedChannelIfNoManagerCanBeReached(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		managers []string
		channel  bool
		want     string
	}{
		"no manager":             {nil, true, "0 shared gap Primary 0h-48h"},
		"none with Telegram":     {[]string{"eve"}, true, "0 shared gap Primary 0h-48h"},
		"nor a shared channel":   {nil, false, "0 server gap Primary 0h-48h"},
		"a manager is there too": {[]string{"eve", "dan"}, true, "0 dan gap Primary 0h-48h"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := newOffice(t, 0, "oncall")
			o.lead(t, tt.managers...)
			if !tt.channel {
				exec(t, o.pool, "UPDATE team SET shared_chat_channel_id = NULL")
			}
			o.change(t, 0, func(l *schedule.Layer) { l.StartsOn.Day += 2 })
			o.lookForGaps(t, 0, 47)
			o.want(t, tt.want)
		})
	}
}

// What an edit does to a gap that somebody was warned about.
func TestGapsThatChange(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "oncall")
	o.lead(t, "dan")
	o.change(t, 0, weekdays)
	o.lookForGaps(t, 0, 100)
	warned := []string{"5220 dan gap Primary 111h-159h"}
	o.want(t, warned...)

	// Half of it is covered: the rest is known. A hole in the cover is not
	// new either, because it lies within the known gap.
	o.cover(t, "bob", 100, 111, 130)
	o.lookForGaps(t, 100, 101)
	o.want(t, warned...)

	// Once all of it is covered, it is over. If the cover goes, it is new.
	id := o.cover(t, "bob", 101, 130, 159)
	o.lookForGaps(t, 101, 102)
	if err := o.DeleteOverride(t.Context(), org, o.schedule.ID, id, minute(102*60)); err != nil {
		t.Fatal(err)
	}
	o.lookForGaps(t, 102, 160)
	warned = append(warned, "6360 dan gap Primary 130h-159h")
	o.want(t, warned...)

	// A gap that an edit makes within the day is told at the next check.
	o.change(t, 160, func(l *schedule.Layer) {
		l.Windows = []schedule.Window{{Start: schedule.TimeOfDay{Hour: 12}, End: schedule.TimeOfDay{Hour: 6}}}
	})
	o.lookForGaps(t, 160, 160.5)
	warned = append(warned, "9605 dan gap Primary 165h-171h")
	o.want(t, warned...)
}

// A schedule without anybody for longer than the server looks ahead.
func TestAGapWithoutAnEnd(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "oncall")
	o.change(t, 0, func(l *schedule.Layer) { l.StartsOn.Day += 20 })
	o.lookForGaps(t, 0, 30)
	o.want(t, "0 shared gap Primary 0h-")
}

func TestTwoEnginesWarnOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t, 0, "oncall")
	o.change(t, 0, func(l *schedule.Layer) { l.StartsOn.Day += 2 })
	var running sync.WaitGroup
	for range 8 {
		running.Go(func() {
			if _, err := o.WarnOfGaps(t.Context(), org, start, voice); err != nil {
				t.Error(err)
			}
		})
	}
	running.Wait()
	o.want(t, "0 shared gap Primary 0h-48h")
}
