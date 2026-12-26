// SPDX-License-Identifier: Apache-2.0

// Package importer turns the configuration of another on-call system into
// one of this project. The packages below it read the files of one system
// each and return a Model. Convert does the rest, by the rules of
// docs/specs/import.md, and says what is lost.
package importer

import "time"

// Model is the configuration of another system in the words of that system.
// Objects refer to each other by their IDs there.
type Model struct {
	System       string // as people call it
	CapturedAt   time.Time
	Users        []User
	Teams        []Team
	Schedules    []Schedule
	Policies     []Policy
	Integrations []Integration
	Report       Report // what the reader of the file has noticed
}

// User is a person.
type User struct{ ID, Email, Name, TimeZone string }

// Team is a group of people.
type Team struct {
	ID, Name string
	Members  []Member
}

// Member is a person of a team.
type Member struct {
	UserID  string
	Manager bool
}

// Schedule says who is on call when.
type Schedule struct {
	ID, Name, TeamID, TimeZone string

	// Additive is true if every layer only adds people. A layer that cannot
	// be imported then costs its own people, and not the whole schedule.
	Additive  bool
	Layers    []Layer
	Overrides []Override
}

// Layer is one rotation. Of the layers that are in force, all those with the
// highest level have their people on call.
type Layer struct {
	ID, Name string
	Level    int
	Problem  string // why it cannot be imported, if it cannot

	Weekly   bool // or else daily
	Interval int
	Start    time.Time  // the first handover
	End      time.Time  // zero for a layer without an end
	Turns    [][]string // the IDs of the people of each turn, who are on call together
	Windows  []Window   // none for all the time
}

// Window is a local time of the day. It ends at the next End.
type Window struct {
	Weekdays   []time.Weekday // on which it begins; none for every day
	Start, End int            // minutes since midnight
}

// Override puts one person on call.
type Override struct {
	ID, UserID string
	Problem    string   // why it cannot be imported, if it cannot
	LayerIDs   []string // the layers that it applies to; none for all
	Instead    string   // the ID of the only person whom it replaces; empty for everybody
	Start, End time.Time
}

// TargetKind says whom a step pages.
type TargetKind string

// The kinds of targets.
const (
	ToUser     TargetKind = "user"
	ToSchedule TargetKind = "schedule"
	ToTeam     TargetKind = "team"
)

// Target is whom a step pages.
type Target struct {
	Kind TargetKind
	ID   string
}

// Policy says who is paged one after the other.
type Policy struct {
	ID, Name, TeamID string
	Steps            []Step
	Repeat           int
}

// Step pages its targets at the same time and then waits.
type Step struct {
	Name    string // in the report
	Problem string // why it cannot be imported, if it cannot
	Targets []Target
	Wait    int // minutes
}

// Integration is a source of alerts.
type Integration struct {
	ID, Name, TeamID string
	SourceType       string // one of this project
	PolicyID         string
	OldURL           string // or a remark in brackets
	Routes           []Route
}

// Route gives the alerts that meet a condition of this project another
// policy than the one of the integration.
type Route struct{ ID, Condition, PolicyID string }
