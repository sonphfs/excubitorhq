// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/httpapi"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// operation is an operation of the spec outside of the ingest endpoints.
type operation struct {
	id, method, path string
	permission       auth.Permission
}

func (o operation) reads() bool { return o.method == http.MethodGet }

// operations returns all of them, in the order of their paths.
func operations(t *testing.T) (all []operation) {
	t.Helper()
	s := readSpec(t)
	paths, _ := s.root["paths"].(map[string]any)
	for _, path := range keys(paths) {
		item, _ := paths[path].(map[string]any)
		for _, method := range keys(item) {
			entry, _ := item[method].(map[string]any)
			id, _ := entry["operationId"].(string)
			if s.permissions[id] != "" {
				all = append(all, operation{id, strings.ToUpper(method), path, auth.Permission(s.permissions[id])})
			}
		}
	}
	return all
}

// example is a request that succeeds. The body can name an object with the
// parameter that stands for it in a path: {team_id}. Makes is the parameter
// for the object that the request creates.
type example struct{ body, makes string }

// examples has an entry for every operation that takes a body. The tests of
// the audit records, of the isolation between organizations and of the
// permissions use it, so a new operation has to be added here.
var examples = map[string]example{
	"createSession":          {body: `{"email": "{email}", "password": "` + password + `"}`},
	"changePassword":         {body: `{"current_password": "` + password + `", "new_password": "` + password + `"}`},
	"createApiToken":         {body: `{"name": "Script"}`, makes: "api_token_id"},
	"createServiceToken":     {body: `{"name": "Deployment", "role": "admin", "scope": "read"}`, makes: "service_token_id"},
	"createSlackLinkCode":    {},
	"createTelegramLinkCode": {},
	"createTeam":             {body: `{"name": "Core"}`, makes: "team_id"},
	"updateTeam":             {body: `{"shared_chat_channel_id": "{chat_channel_id}"}`},
	"createUser":             {body: `{"email": "bob@example.com", "name": "Bob", "role": "user", "time_zone": "UTC"}`, makes: "user_id"},
	"updateUser":             {body: `{"role": "admin"}`},
	"createContactMethod":    {body: `{"type": "email", "address": "bob@example.org"}`, makes: "contact_method_id"},
	"putTeamMember":          {body: `{"role": "member"}`},
	"createService":          {body: `{"team_id": "{team_id}", "name": "Checkout"}`, makes: "service_id"},
	"updateService":          {body: `{"team_id": "{team_id}"}`},
	"createChatChannel":      {body: `{"provider": "telegram", "external_chat_id": "-100", "title": "Alerts"}`, makes: "chat_channel_id"},
	"updateChatChannel":      {body: `{"title": "More alerts"}`},
	"createEscalationPolicy": {body: `{"team_id": "{team_id}", "name": "Default", "steps": [{"wait_minutes": 5, "target_type": "schedule", "target_id": "{schedule_id}"}]}`, makes: "escalation_policy_id"},
	"updateEscalationPolicy": {body: `{"steps": [{"wait_minutes": 5, "target_type": "user", "target_id": "{user_id}"}]}`},
	"createSchedule":         {body: `{"team_id": "{team_id}", "name": "Primary", "time_zone": "UTC", "rotation": ` + rotation + `, "upper_layers": [` + upperLayer + `]}`, makes: "schedule_id"},
	"updateSchedule":         {body: `{"rotation": ` + rotation + `, "upper_layers": [` + upperLayer + `]}`},
	"createOverride":         {body: `{"user_id": "{user_id}", "start": "2027-03-01T00:00:00Z", "end": "2027-03-02T00:00:00Z"}`, makes: "override_id"},
	"createIntegration":      {body: `{"service_id": "{service_id}", "escalation_policy_id": "{escalation_policy_id}", "name": "Prometheus", "source_type": "alertmanager", "routes": [` + route + `]}`, makes: "integration_id"},
	"updateIntegration":      {body: `{"service_id": "{service_id}", "escalation_policy_id": "{escalation_policy_id}", "routes": [` + route + `]}`},
	"createIntegrationToken": {body: `{}`, makes: "token_id"},
	"testMapping":            {body: `{"mapping_expression": "Alert{title: payload.title}", "payload": "{\"title\": \"x\"}"}`},
	"previewAlert":           {body: `{"payload": "{}"}`},
	"applyConfiguration":     {body: `{"configuration": {"version": 1, "teams": [{"name": "Payments", "members": []}]}}`},
}

const rotation = `{"type": "daily", "handover_time": "09:00", "start_date": "2027-01-04", "participants": ["{user_id}"]}`

// These parts of a request name an object of a kind that the request names
// elsewhere, too. They have a parameter of their own, so that the test of the
// isolation can change each one alone.
const (
	upperLayer = `{"type": "daily", "handover_time": "09:00", "start_date": "2027-01-04", "participants": ["{upper_user_id}"]}`
	route      = `{"condition": "severity == \"info\"", "escalation_policy_id": "{route_policy_id}"}`
)

var alsoNamed = map[string]string{"user_id": "upper_user_id", "escalation_policy_id": "route_policy_id"}

var parameter = regexp.MustCompile(`\{([a-z_]+)\}`)

// tenant is one organization with an admin. It learns the IDs of its objects
// from the answers.
type tenant struct {
	f            *signInFixture
	organization string
	admin        store.User
	ids          map[string]string // by the name of the parameter in a path
}

func (f *signInFixture) tenant(organization string, admin store.User) *tenant {
	return &tenant{f, organization, admin, map[string]string{"email": admin.Email}}
}

// fill replaces the parameters of a path or a body. Missing is one that the
// tenant has no object for.
func (n *tenant) fill(text string) (filled, missing string) {
	filled = parameter.ReplaceAllStringFunc(text, func(name string) string {
		id, found := n.ids[strings.Trim(name, "{}")]
		if !found {
			missing = name
		}
		return id
	})
	return filled, missing
}

// answer is what a request got back.
type answer struct {
	status int
	code   string // of a problem
	id     string // of an object
	body   string
}

func (f *fixture) send(t *testing.T, method, path, body string, headers ...string) answer {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, f.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var fields struct{ Code, ID string }
	_ = json.Unmarshal(text, &fields) // a 204 has no body
	return answer{response.StatusCode, fields.Code, fields.ID, string(text)}
}

// signIn returns the headers of a new session. Every request gets its own,
// because some operations end those that exist.
func (n *tenant) signIn(t *testing.T) []string {
	t.Helper()
	_, hash, err := n.f.store.Password(t.Context(), n.organization, n.admin.Email)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := n.f.store.CreateSession(t.Context(), n.organization, n.admin.ID, hash, at, at.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	return []string{"Cookie", "__Host-excubitor_session=" + raw, "X-CSRF-Token", httpapi.CSRFToken(raw)}
}

// receiveEvent gives the integration an alert that nobody can read.
func (n *tenant) receiveEvent(t *testing.T) {
	t.Helper()
	if err := n.f.exec("SELECT alert_event_create_partition($1)", at); err != nil {
		t.Fatal(err)
	}
	ids, err := n.f.store.InsertEvents(t.Context(), n.organization, []store.NewEvent{{IntegrationID: n.ids["integration_id"], ReceivedAt: at, Payload: []byte("x")}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = n.f.store.ProcessInbox(t.Context(), n.organization, at, 10, func(store.Event) store.Decision {
		return store.Decision{Voice: store.Voice{Channel: "telegram", Recipient: "42"}, Message: "x", MappingError: "no"}
	})
	if err != nil {
		t.Fatal(err)
	}
	n.ids["event_id"] = strconv.FormatInt(ids[0], 10)
}

// everyOperation calls each operation once so that it succeeds: first those
// that create and change something, then those that remove it. Each waits for
// the objects that it needs. Called gets the answer, also that of a try to
// delete an object that is still in use.
func (n *tenant) everyOperation(t *testing.T, called func(o operation, a answer)) {
	t.Helper()
	n.call(t, operations(t), called)
}

// everyObject creates one object of each kind.
func (n *tenant) everyObject(t *testing.T) {
	t.Helper()
	n.call(t, slices.DeleteFunc(operations(t), func(o operation) bool { return examples[o.id].makes == "" }), func(operation, answer) {})
}

func (n *tenant) call(t *testing.T, pending []operation, called func(o operation, a answer)) {
	t.Helper()
	// The parts of an object come before it, or they would be gone with it.
	slices.SortStableFunc(pending, func(a, b operation) int {
		return strings.Count(b.path, "/") - strings.Count(a.path, "/")
	})
	try := func(o operation) bool {
		path, missing := n.fill(o.path)
		body, missingInBody := n.fill(examples[o.id].body)
		if missing+missingInBody != "" {
			return false
		}
		a := n.f.send(t, o.method, path, body, n.signIn(t)...)
		if name := examples[o.id].makes; name != "" {
			n.ids[name] = a.id
			if also := alsoNamed[name]; also != "" {
				n.ids[also] = a.id
			}
		}
		if o.id == "createIntegration" {
			n.receiveEvent(t)
		}
		called(o, a)
		if a.status >= 300 && a.code != "in_use" {
			t.Errorf("%s: %d %s. Does it have a right entry in examples?", o.id, a.status, a.body)
		}
		return a.code != "in_use"
	}
	for _, deletes := range []bool{false, true} {
		for before := -1; before != len(pending); {
			before = len(pending)
			pending = slices.DeleteFunc(pending, func(o operation) bool {
				return (o.method == http.MethodDelete) == deletes && try(o)
			})
		}
	}
	for _, o := range pending {
		t.Errorf("%s was not called. It may need an entry in examples, or an object that no entry makes", o.id)
	}
}
