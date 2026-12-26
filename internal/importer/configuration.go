// SPDX-License-Identifier: Apache-2.0

package importer

import "time"

// Change is the body of POST /v1/configuration_changes. The types repeat
// those of api/openapi.yaml, because an importer does not know the API
// client (ADR-0015, rule 3).
type Change struct {
	Configuration Configuration `json:"configuration"`
	Overrides     []NewOverride `json:"overrides"`
	Preview       bool          `json:"preview"`
}

// Configuration is what an importer produces.
type Configuration struct {
	Version      int              `json:"version"`
	Users        []NewUser        `json:"users"`
	Teams        []NewTeam        `json:"teams"`
	Schedules    []NewSchedule    `json:"schedules"`
	Policies     []NewPolicy      `json:"escalation_policies"`
	Services     []NewService     `json:"services"`
	Integrations []NewIntegration `json:"integrations"`
}

// NewUser is a user of a configuration.
type NewUser struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	TimeZone string `json:"time_zone"`
}

// NewTeam is a team of a configuration.
type NewTeam struct {
	Name    string      `json:"name"`
	Members []NewMember `json:"members"`
}

// NewMember is a member of a team, by email address.
type NewMember struct {
	User string `json:"user"`
	Role string `json:"role"`
}

// NewSchedule is a schedule of a configuration.
type NewSchedule struct {
	Name        string     `json:"name"`
	Team        string     `json:"team"`
	TimeZone    string     `json:"time_zone"`
	Rotation    Rotation   `json:"rotation"`
	UpperLayers []Rotation `json:"upper_layers"`
}

// Rotation is a layer of a schedule.
type Rotation struct {
	Type            string       `json:"type"`
	Interval        int          `json:"interval"`
	HandoverTime    string       `json:"handover_time"`
	HandoverWeekday string       `json:"handover_weekday,omitempty"`
	StartDate       string       `json:"start_date"`
	Participants    []string     `json:"participants"`
	TimeWindows     []TimeWindow `json:"time_windows,omitempty"`
}

// TimeWindow is a time of the day.
type TimeWindow struct {
	Weekdays  []string `json:"weekdays,omitempty"`
	StartTime string   `json:"start_time"`
	EndTime   string   `json:"end_time"`
}

// NewPolicy is an escalation policy of a configuration.
type NewPolicy struct {
	Name        string    `json:"name"`
	Team        string    `json:"team"`
	RepeatCount int       `json:"repeat_count"`
	Steps       []NewStep `json:"steps"`
}

// NewStep is a step of a policy. The target has one key, which is its kind.
type NewStep struct {
	WaitMinutes int                   `json:"wait_minutes"`
	Target      map[TargetKind]string `json:"target"`
}

// NewService is a service of a configuration.
type NewService struct {
	Name string `json:"name"`
	Team string `json:"team"`
}

// NewIntegration is an integration of a configuration.
type NewIntegration struct {
	Name             string     `json:"name"`
	Service          string     `json:"service"`
	EscalationPolicy string     `json:"escalation_policy"`
	SourceType       string     `json:"source_type"`
	Routes           []NewRoute `json:"routes,omitempty"`
}

// NewRoute gives the alerts that meet a condition another policy.
type NewRoute struct {
	Condition        string `json:"condition"`
	EscalationPolicy string `json:"escalation_policy"`
}

// NewOverride puts one person on call in a schedule of the configuration.
type NewOverride struct {
	Team     string    `json:"team"`
	Schedule string    `json:"schedule"`
	User     string    `json:"user"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
}
