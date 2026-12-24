// SPDX-License-Identifier: Apache-2.0

package convert

// SchemaVersion is the version of the neutral format this package writes.
const SchemaVersion = "1.0"

// Document is the neutral export. The format is defined by
// schemas/opsgenie-export/v1.schema.json, and the mapping from the source is
// in docs/opsgenie/neutral-schema.md.
type Document struct {
	SchemaVersion      string             `json:"schema_version"`
	ExportedAt         string             `json:"exported_at"`
	Source             Source             `json:"source"`
	Users              []User             `json:"users"`
	Teams              []Team             `json:"teams"`
	Schedules          []Schedule         `json:"schedules"`
	EscalationPolicies []EscalationPolicy `json:"escalation_policies"`
	Integrations       []Integration      `json:"integrations"`
	// OnCallHistory is nil when the history was not asked for.
	OnCallHistory *[]OnCallHistory `json:"on_call_history,omitempty"`
	Skipped       []Skipped        `json:"skipped"`
}

// Source says where the data came from.
type Source struct {
	System                string `json:"system"`
	APIBaseURL            string `json:"api_base_url"`
	CapturedAt            string `json:"captured_at"`
	CaptureManifestSHA256 string `json:"capture_manifest_sha256"`
	Tool                  Tool   `json:"tool"`
}

// Tool is the program that wrote the document.
type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// User is a person of the account.
type User struct {
	ID          string       `json:"id"`
	LoginEmail  string       `json:"login_email"`
	DisplayName string       `json:"display_name"`
	AccountRole *AccountRole `json:"account_role,omitempty"`
	TimeZone    string       `json:"time_zone,omitempty"`
	Locale      string       `json:"locale,omitempty"`
	Blocked     *bool        `json:"blocked,omitempty"`
	Verified    *bool        `json:"verified,omitempty"`
	Tags        []string     `json:"tags,omitempty"`
	CreatedAt   string       `json:"created_at,omitempty"`
	Contacts    []Contact    `json:"contacts"`
}

// AccountRole is the role in the source system, kept as written.
type AccountRole struct {
	ID   *string `json:"id"`
	Name string  `json:"name"`
}

// Contact is one way to reach a user.
type Contact struct {
	ID            string `json:"id,omitempty"`
	Channel       string `json:"channel"`
	SourceChannel string `json:"source_channel,omitempty"`
	Address       string `json:"address"`
	Enabled       *bool  `json:"enabled,omitempty"`
}

// Team is a team and its members.
type Team struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Members     []TeamMember `json:"members"`
}

// TeamMember is a user in a team.
type TeamMember struct {
	UserID     string `json:"user_id"`
	Role       string `json:"role"`
	SourceRole string `json:"source_role,omitempty"`
}

// Participant refers to who takes a turn or receives a page. ID is nil for
// the type nobody.
type Participant struct {
	Type string  `json:"type"`
	ID   *string `json:"id"`
	Name string  `json:"name,omitempty"`
}

// Schedule is an on-call schedule.
type Schedule struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Description      string     `json:"description,omitempty"`
	TimeZone         string     `json:"time_zone"`
	Enabled          bool       `json:"enabled"`
	OwnerTeamID      *string    `json:"owner_team_id"`
	LayerCombination string     `json:"layer_combination"`
	Layers           []Layer    `json:"layers"`
	Overrides        []Override `json:"overrides"`
}

// Layer is one rotation of a schedule.
type Layer struct {
	ID           string        `json:"id"`
	Name         string        `json:"name,omitempty"`
	Position     int           `json:"position"`
	StartsAt     string        `json:"starts_at"`
	EndsAt       *string       `json:"ends_at"`
	Rotation     Rotation      `json:"rotation"`
	Participants []Participant `json:"participants"`
	Restrictions []Restriction `json:"restrictions"`
}

// Rotation is the length of one turn.
type Rotation struct {
	Unit   string `json:"unit"`
	Length int    `json:"length"`
}

// Restriction is a window during which a layer is active.
type Restriction struct {
	StartWeekday string `json:"start_weekday,omitempty"`
	StartTime    string `json:"start_time"`
	EndWeekday   string `json:"end_weekday,omitempty"`
	EndTime      string `json:"end_time"`
}

// Override replaces the computed on-call for a period.
type Override struct {
	ID          string      `json:"id"`
	Participant Participant `json:"participant"`
	StartsAt    string      `json:"starts_at"`
	EndsAt      string      `json:"ends_at"`
	LayerIDs    []string    `json:"layer_ids"`
}

// EscalationPolicy is an ordered list of steps.
type EscalationPolicy struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	OwnerTeamID *string `json:"owner_team_id"`
	Steps       []Step  `json:"steps"`
	Repeat      *Repeat `json:"repeat,omitempty"`
}

// Step is one step of an escalation policy.
type Step struct {
	Position        int         `json:"position"`
	DelayMinutes    int         `json:"delay_minutes"`
	Condition       string      `json:"condition"`
	Target          Participant `json:"target"`
	TargetSelection string      `json:"target_selection"`
}

// Repeat says how the steps of a policy run again.
type Repeat struct {
	WaitMinutes          int   `json:"wait_minutes"`
	Count                int   `json:"count"`
	ResetRecipientStates *bool `json:"reset_recipient_states,omitempty"`
	CloseAlertAfterAll   *bool `json:"close_alert_after_all,omitempty"`
}

// Integration is an alert source or an outbound connection.
type Integration struct {
	ID                          string        `json:"id"`
	Name                        string        `json:"name"`
	Type                        string        `json:"type"`
	Enabled                     bool          `json:"enabled"`
	OwnerTeamID                 *string       `json:"owner_team_id"`
	Global                      *bool         `json:"global,omitempty"`
	SuppressNotifications       *bool         `json:"suppress_notifications,omitempty"`
	IgnoreRespondersFromPayload *bool         `json:"ignore_responders_from_payload,omitempty"`
	IgnoreTeamsFromPayload      *bool         `json:"ignore_teams_from_payload,omitempty"`
	Responders                  []Participant `json:"responders,omitempty"`
	HasUnconvertedRules         bool          `json:"has_unconverted_rules"`
}

// OnCallHistory says who was on call for a schedule during one time range.
type OnCallHistory struct {
	ScheduleID string         `json:"schedule_id"`
	RangeStart string         `json:"range_start"`
	RangeEnd   string         `json:"range_end"`
	Periods    []OnCallPeriod `json:"periods"`
}

// OnCallPeriod is a stretch of time with one participant on call.
type OnCallPeriod struct {
	StartsAt        string       `json:"starts_at"`
	EndsAt          string       `json:"ends_at"`
	Kind            string       `json:"kind"`
	LayerID         *string      `json:"layer_id"`
	OnCall          Participant  `json:"on_call"`
	ForwardedFrom   *Participant `json:"forwarded_from,omitempty"`
	ResolvedUserIDs []string     `json:"resolved_user_ids,omitempty"`
}

// Skipped is a part of the source that is not in the document.
type Skipped struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Reason     string `json:"reason"`
	ParentID   string `json:"parent_id,omitempty"`
	SourceFile string `json:"source_file,omitempty"`
}
