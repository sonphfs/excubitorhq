// SPDX-License-Identifier: Apache-2.0

package scheduletest

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/schedule"
)

// Calculator returns the shifts of a schedule in a window, cut off at its
// two ends.
type Calculator func(s schedule.Schedule, from, to time.Time) []schedule.Shift

// The examples were worked out by hand. They are read from the documents, so
// that the documents and the tests cannot say different things.
var tables = []struct {
	path string
	row  *regexp.Regexp
	rows int
}{
	{
		"docs/specs/schedule-dst.md",
		regexp.MustCompile(`^\| (?P<id>D\d+) \| (?P<zone>\S+) \| (?P<rule>(?:daily|weekly) .*?) \| (?P<date>\S+) (?P<time>\d\d:\d\d) \| .* \| (?P<want>\S+T\S+Z).*? \| (?P<hours>\d+) h(?: (?P<minutes>\d+) min)? \|$`),
		33,
	},
	{
		"docs/adr/0013-on-call-schedule-algorithm-and-shift-log.md",
		regexp.MustCompile(`^\| (?P<id>\d+) \| (?P<zone>\S+) \| (?P<rule>(?:DAILY|WEEKLY|BYDAY).*?) \| (?P<date>\S+) (?P<time>\d\d:\d\d) \| .* \| (?P<want>\S+ \S+) \|$`),
		20,
	},
}

//go:embed testdata/*.json
var samples embed.FS

// CheckTables compares a calculator with everything that was worked out by
// hand: the two tables of clock changes and the sample schedules in testdata.
func CheckTables(t *testing.T, calculate Calculator) {
	t.Helper()
	for _, table := range tables {
		t.Run(filepath.Base(table.path), func(t *testing.T) {
			text, err := os.ReadFile(filepath.Join(root(t), table.path))
			if err != nil {
				t.Fatal(err)
			}
			rows := 0
			for line := range strings.Lines(string(text)) {
				if found := table.row.FindStringSubmatch(strings.TrimSpace(line)); found != nil {
					rows++
					checkRow(t, calculate, func(name string) string {
						if i := table.row.SubexpIndex(name); i >= 0 {
							return found[i]
						}
						return ""
					})
				}
			}
			if rows != table.rows {
				t.Errorf("read %d rows, want %d", rows, table.rows)
			}
		})
	}
	files, err := samples.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		t.Run(file.Name(), func(t *testing.T) { checkSample(t, calculate, "testdata/"+file.Name()) })
	}
}

// checkRow expects a handover at the instant of the row. The rotation starts
// 14 days before, which every rule in the tables allows.
func checkRow(t *testing.T, calculate Calculator, column func(string) string) {
	t.Helper()
	l := schedule.Layer{Frequency: schedule.Daily, Interval: 1, Participants: []string{"ann", "bob"}}
	rule := column("rule")
	if strings.HasPrefix(strings.ToLower(rule), "weekly") {
		l.Frequency = schedule.Weekly
	}
	if strings.Contains(rule, "INTERVAL 2") {
		l.Interval = 2
	}
	if strings.HasPrefix(rule, "BYDAY") {
		for day := time.Sunday; day <= time.Saturday; day++ {
			if strings.Contains(rule, day.String()) {
				l.ByDay = append(l.ByDay, day)
			}
		}
	}
	date, err := time.Parse(time.DateOnly, column("date"))
	if err != nil {
		t.Fatal(err)
	}
	l.StartsOn.Year, l.StartsOn.Month, l.StartsOn.Day = date.AddDate(0, 0, -14).Date()
	if err := l.HandoverTime.UnmarshalText([]byte(column("time"))); err != nil {
		t.Fatal(err)
	}
	want, err := time.Parse("2006-01-02 15:04", strings.NewReplacer("T", " ", "Z", "").Replace(column("want")))
	if err != nil {
		t.Fatal(err)
	}
	s := schedule.Schedule{TimeZone: column("zone"), Layers: []schedule.Layer{l}}
	if err := s.Validate(); err != nil {
		t.Fatalf("row %s: %v", column("id"), err)
	}
	shifts := calculate(s, want.AddDate(0, 0, -20), want.AddDate(0, 0, 20))
	i := slices.IndexFunc(shifts, func(shift schedule.Shift) bool { return shift.Start.Equal(want) })
	if i < 0 {
		t.Errorf("row %s: no handover at %v", column("id"), want)
		return
	}
	if column("hours") == "" {
		return
	}
	hours, _ := strconv.Atoi(column("hours"))
	minutes, _ := strconv.Atoi(column("minutes"))
	length := time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
	if got := shifts[i].End.Sub(shifts[i].Start); got != length {
		t.Errorf("row %s: a shift of %v, want %v", column("id"), got, length)
	}
}

func checkSample(t *testing.T, calculate Calculator, path string) {
	t.Helper()
	text, err := samples.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var sample struct {
		About    string
		Schedule schedule.Schedule
		From, To time.Time
		Want     []string
	}
	if err := json.Unmarshal(text, &sample); err != nil {
		t.Fatal(err)
	}
	if err := sample.Schedule.Validate(); err != nil {
		t.Fatal(err)
	}
	zone, _ := sample.Schedule.Location()
	got := Changes(calculate(sample.Schedule, sample.From, sample.To), sample.From, sample.To, zone)
	if !slices.Equal(got, sample.Want) {
		t.Errorf("%s\ngot\n  %s\nwant\n  %s", sample.About, strings.Join(got, "\n  "), strings.Join(sample.Want, "\n  "))
	}
}

// Changes describes shifts for a person to read: one line for each instant,
// in local time, at which somebody or nobody goes on call.
func Changes(shifts []schedule.Shift, from, to time.Time, zone *time.Location) []string {
	var lines []string
	add := func(at time.Time, who string) { lines = append(lines, at.In(zone).Format(time.RFC3339)+" "+who) }
	at := from
	for _, shift := range shifts {
		if !shift.Start.Equal(at) {
			add(at, "nobody")
		}
		add(shift.Start, shift.Participant)
		at = shift.End
	}
	if !at.Equal(to) {
		add(at, "nobody")
	}
	return lines
}

// root returns the directory of the repository.
func root(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			t.Fatal("no go.mod above the test")
		}
		dir = filepath.Dir(dir)
	}
}
