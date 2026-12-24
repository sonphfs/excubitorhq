// SPDX-License-Identifier: Apache-2.0

// Package opsgenie describes a raw capture of an Opsgenie account: a
// directory of unmodified API responses and a manifest that lists them. The
// capture subpackage writes one, and the convert subpackage reads it.
package opsgenie

import "time"

// ManifestName is the name of the manifest file inside a capture directory.
const ManifestName = "manifest.json"

// ManifestVersion is the version of the manifest format.
const ManifestVersion = "1.0"

// PersonalDataWarning is stored in the manifest and printed by the tool.
const PersonalDataWarning = "This capture holds personal data (names, email addresses, phone numbers) and may hold " +
	"secrets of your integrations. Keep it private: do not commit it, upload it or attach it to an issue."

// Kind says what an API response holds.
type Kind string

// The kinds of response in a capture.
const (
	KindUserList        Kind = "user_list"
	KindUser            Kind = "user"
	KindTeamList        Kind = "team_list"
	KindTeam            Kind = "team"
	KindScheduleList    Kind = "schedule_list"
	KindSchedule        Kind = "schedule"
	KindOverrideList    Kind = "schedule_override_list"
	KindTimeline        Kind = "schedule_timeline"
	KindEscalationList  Kind = "escalation_list"
	KindEscalation      Kind = "escalation"
	KindIntegrationList Kind = "integration_list"
	KindIntegration     Kind = "integration"
)

// Manifest lists the content of a capture. It never holds the API key.
type Manifest struct {
	FormatVersion string    `json:"format_version"`
	Warning       string    `json:"warning"`
	Tool          Tool      `json:"tool"`
	APIBaseURL    string    `json:"api_base_url"`
	StartedAt     time.Time `json:"started_at"`
	FinishedAt    time.Time `json:"finished_at"`
	// Complete is true when the capture ran to the end and Failures is empty.
	Complete bool      `json:"complete"`
	Files    []File    `json:"files"`
	Failures []Failure `json:"failures"`
}

// Tool identifies the program that wrote the capture.
type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// File is one stored API response.
type File struct {
	// Path is relative to the capture directory and uses forward slashes.
	Path string `json:"path"`
	Kind Kind   `json:"kind"`
	// ObjectID is the source identifier of the object the response is
	// about. It is empty for the lists of the whole account.
	ObjectID  string    `json:"object_id,omitempty"`
	Request   string    `json:"request"`
	FetchedAt time.Time `json:"fetched_at"`
	Bytes     int       `json:"bytes"`
	SHA256    string    `json:"sha256"`
}

// Failure is one part of the account that the capture does not hold.
type Failure struct {
	Kind     Kind   `json:"kind"`
	ObjectID string `json:"object_id,omitempty"`
	Request  string `json:"request"`
	Error    string `json:"error"`
}
