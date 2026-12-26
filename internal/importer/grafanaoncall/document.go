// SPDX-License-Identifier: Apache-2.0

// Package grafanaoncall reads the configuration of Grafana OnCall for an
// import, by the tables of docs/specs/import-grafana-oncall.md. It opens no
// connection. The package below it writes the file that this one reads.
package grafanaoncall

// Format is the value of the key "format" in a file.
const Format = "excubitor-grafana-oncall/1"

// Document is a file with the answers of the API. It has the fields that the
// importer reads; notUsed names the others that the API is known to send.
type Document struct {
	Format        string        `json:"format"`
	CapturedAt    string        `json:"captured_at"`
	Users         []User        `json:"users"`
	Teams         []Team        `json:"teams"`
	Schedules     []Schedule    `json:"schedules"`
	Shifts        []Shift       `json:"on_call_shifts"`
	Chains        []Chain       `json:"escalation_chains"`
	Steps         []Step        `json:"escalation_policies"`
	Integrations  []Integration `json:"integrations"`
	Routes        []Route       `json:"routes"`
	Webhooks      []Named       `json:"webhooks"`
	PersonalRules []Personal    `json:"personal_notification_rules"`
	Swaps         []Swap        `json:"shift_swaps"`
	UserGroups    []Named       `json:"user_groups"`
	FinalShifts   any           `json:"final_shifts"`
	Failed        []Failure     `json:"failed"`
}

// Failure is a list that could not be read.
type Failure struct {
	List   string `json:"list"`
	Reason string `json:"reason"`
}

// Named is an object of which only the name is of interest.
type Named struct {
	ID   string  `json:"id"`
	Name *string `json:"name"`
}

// User is a person.
type User struct {
	ID       string    `json:"id"`
	Email    *string   `json:"email"`
	Username string    `json:"username"`
	Timezone *string   `json:"timezone"`
	Teams    *[]string `json:"teams"`
}

// Team is a group of people. The users have its members.
type Team struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Schedule is of the type web, calendar or ical.
type Schedule struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Type         string    `json:"type"`
	TeamID       *string   `json:"team_id"`
	TimeZone     *string   `json:"time_zone"`
	Shifts       *[]string `json:"shifts"`
	OverridesURL *string   `json:"ical_url_overrides"`
}

// Shift is one event, or a rule for events that repeat.
type Shift struct {
	ID            string      `json:"id"`
	Name          *string     `json:"name"`
	Type          string      `json:"type"`
	Schedule      *string     `json:"schedule"`
	TimeZone      *string     `json:"time_zone"`
	Level         *int        `json:"level"`
	Start         string      `json:"start"`
	Duration      int         `json:"duration"` // seconds
	RotationStart *string     `json:"rotation_start"`
	Until         *string     `json:"until"`
	Frequency     *string     `json:"frequency"`
	Interval      *int        `json:"interval"`
	WeekStart     *string     `json:"week_start"`
	ByDay         *[]string   `json:"by_day"`
	ByMonth       *[]int      `json:"by_month"`
	ByMonthday    *[]int      `json:"by_monthday"`
	Users         *[]string   `json:"users"`
	RollingUsers  *[][]string `json:"rolling_users"`
	StartIndex    *int        `json:"start_rotation_from_user_index"`
}

// Chain has steps, which name it.
type Chain struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	TeamID *string `json:"team_id"`
}

// Step is what the API calls an escalation policy.
type Step struct {
	ID        string    `json:"id"`
	ChainID   string    `json:"escalation_chain_id"`
	Position  int       `json:"position"`
	Type      *string   `json:"type"`
	Important *bool     `json:"important"`
	Duration  *int      `json:"duration"` // seconds
	Persons   *[]string `json:"persons_to_notify"`
	Schedule  *string   `json:"notify_on_call_from_schedule"`
	Team      *string   `json:"team_to_notify"`
}

// Integration is a source of alerts.
type Integration struct {
	ID           string        `json:"id"`
	Name         *string       `json:"name"`
	Type         string        `json:"type"`
	TeamID       *string       `json:"team_id"`
	Link         *string       `json:"link"`
	InboundEmail *string       `json:"inbound_email"`
	DefaultRoute *DefaultRoute `json:"default_route"`
	Templates    any           `json:"templates"`
}

// DefaultRoute is for the alerts that no other route takes.
type DefaultRoute struct {
	ChainID *string `json:"escalation_chain_id"`
}

// Route is for the alerts that fit to a condition.
type Route struct {
	ID            string  `json:"id"`
	IntegrationID string  `json:"integration_id"`
	ChainID       *string `json:"escalation_chain_id"`
	Type          *string `json:"routing_type"`
	Condition     *string `json:"routing_regex"`
	Position      int     `json:"position"`
	Last          bool    `json:"is_the_last_route"`
}

// Personal is a step of how one user is notified.
type Personal struct {
	UserID string `json:"user_id"`
}

// Swap is a time in which one user takes the shifts of another.
type Swap struct {
	ID          string      `json:"id"`
	Schedule    string      `json:"schedule"`
	Status      string      `json:"status"`
	Start       string      `json:"swap_start"`
	End         string      `json:"swap_end"`
	Beneficiary string      `json:"beneficiary"`
	Benefactor  *string     `json:"benefactor"`
	Shifts      []SwapShift `json:"shifts,omitempty"` // of one that is taken and not over
}

// SwapShift is a time in which the beneficiary is on call.
type SwapShift struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Level *int   `json:"priority_level"`
}
