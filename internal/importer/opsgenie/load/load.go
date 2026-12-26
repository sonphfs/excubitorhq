// SPDX-License-Identifier: Apache-2.0

// Package load reads the neutral JSON of the Opsgenie export for an import,
// by the tables of docs/specs/import-opsgenie.md. It opens no connection.
package load

import (
	"cmp"
	"fmt"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie/convert"
)

const lastWait = 5 // minutes, before a policy without a repeat ends

// Model reads the document. With a mistake there is no model.
func Model(content []byte) (importer.Model, []importer.Mistake) {
	var document convert.Document
	unknown, mistakes := importer.Decode(content, &document, "/source/capture_manifest_sha256", "/integrations/*/has_unconverted_rules")
	if len(mistakes) > 0 {
		return importer.Model{}, mistakes
	}
	l := loader{blocked: map[string]bool{}, policies: map[string][]string{}}
	l.model.System = "Opsgenie"
	if !strings.HasPrefix(document.SchemaVersion, "1.") || !number(document.SchemaVersion[2:]) {
		l.mistake("/schema_version", "is "+strconv.Quote(document.SchemaVersion)+"; this version reads 1.x")
	}
	if document.Source.System != "opsgenie" {
		l.mistake("/source/system", "must be opsgenie")
	}
	l.model.CapturedAt = l.instant("/source/captured_at", document.Source.CapturedAt)
	for _, key := range unknown {
		l.model.Report.Skip("field", key, "", "", "this version does not know it")
	}
	each(&l, "/users", document.Users, l.user)
	each(&l, "/teams", document.Teams, l.team)
	each(&l, "/schedules", document.Schedules, l.schedule)
	each(&l, "/escalation_policies", document.EscalationPolicies, l.policy)
	each(&l, "/integrations", document.Integrations, l.integration)
	if l.chooses > 0 {
		l.model.Report.Change("integration", "", "", fmt.Sprintf("integrations in which an alert could choose who is paged: %d. Here the escalation policy decides", l.chooses))
	}
	if h := document.OnCallHistory; h != nil && len(*h) > 0 {
		l.model.Report.Skip("on_call_history", "", "", "", fmt.Sprintf("history is not carried over. Schedules and time ranges: %d", len(*h)))
	}
	for i, v := range document.Skipped {
		if v.ID == "" || v.Type == "" || v.Reason == "" {
			l.mistake(fmt.Sprintf("/skipped/%d", i), "must have an id, a type and a reason")
		}
		l.model.Report.Skip(v.Type, "", v.ID, v.ParentID, "the export has left it out: "+v.Reason)
	}
	if len(l.mistakes) > 0 {
		return importer.Model{}, l.mistakes
	}
	return l.model, nil
}

func number(text string) bool {
	return text != "" && strings.Trim(text, "0123456789") == ""
}

type loader struct {
	model    importer.Model
	mistakes []importer.Mistake
	blocked  map[string]bool     // the IDs of users
	policies map[string][]string // the IDs of the policies of a team
	chooses  int                 // integrations in which an alert chooses who is paged
}

func (l *loader) mistake(pointer, text string) {
	l.mistakes = append(l.mistakes, importer.Mistake{Pointer: pointer, Text: text})
}

func (l *loader) report() *importer.Report { return &l.model.Report }

// each reads a list of objects, in which an identifier may come only once.
func each[T any](l *loader, list string, objects []T, read func(pointer string, v T) (id string)) {
	seen := map[string]bool{}
	for i, v := range objects {
		pointer := list + "/" + strconv.Itoa(i)
		id := read(pointer, v)
		switch {
		case id == "":
			l.mistake(pointer+"/id", "must not be empty")
		case seen[id]:
			l.mistake(pointer+"/id", "is the identifier of another one in this list")
		}
		seen[id] = true
	}
}

func (l *loader) instant(pointer, text string) time.Time {
	at, err := time.Parse(time.RFC3339, text)
	if err != nil || !strings.HasSuffix(text, "Z") {
		l.mistake(pointer, "must be a time in UTC like 2027-03-14T09:30:00Z")
	}
	return at
}

func (l *loader) oneOf(pointer, value string, values ...string) {
	if !slices.Contains(values, value) {
		l.mistake(pointer, "must be one of: "+strings.Join(values, ", "))
	}
}

func (l *loader) filled(pointer, value string) {
	if value == "" {
		l.mistake(pointer, "must not be empty")
	}
}

func (l *loader) notNegative(pointer string, value int) {
	if value < 0 {
		l.mistake(pointer, "must not be negative")
	}
}

func (l *loader) participant(pointer string, p convert.Participant) {
	l.oneOf(pointer+"/type", p.Type, "user", "team", "schedule", "escalation_policy", "nobody")
	if (p.ID == nil || *p.ID == "") != (p.Type == "nobody") {
		l.mistake(pointer+"/id", "must be there, and must be null for nobody")
	}
}

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func yes(value *bool) bool { return value != nil && *value }

func (l *loader) user(pointer string, u convert.User) string {
	l.filled(pointer+"/login_email", u.LoginEmail)
	var kinds []string
	for i, c := range u.Contacts {
		l.oneOf(fmt.Sprintf("%s/contacts/%d/channel", pointer, i), c.Channel, "email", "sms", "voice", "mobile_push", "other")
		kinds = append(kinds, c.Channel)
	}
	if yes(u.Blocked) {
		l.blocked[u.ID] = true
		l.report().Skip("user", u.DisplayName, u.ID, "", "the account is blocked")
		return u.ID
	}
	if u.Verified != nil && !*u.Verified {
		l.report().Change("user", u.DisplayName, u.ID, "never confirmed the email address there. The account here needs no confirmation")
	}
	if len(kinds) > 0 {
		slices.Sort(kinds)
		l.report().Skip("contact", u.DisplayName, "", u.ID, "people add their contact methods here themselves: "+strings.Join(slices.Compact(kinds), ", "))
	}
	l.model.Users = append(l.model.Users, importer.User{ID: u.ID, Email: address(u.LoginEmail), Name: u.DisplayName, TimeZone: u.TimeZone})
	return u.ID
}

// address leaves a wrong address as it is, for the report.
func address(text string) string {
	if a, err := mail.ParseAddress(text); err == nil {
		return a.Address
	}
	return text
}

func (l *loader) team(pointer string, t convert.Team) string {
	l.filled(pointer+"/name", t.Name)
	team := importer.Team{ID: t.ID, Name: t.Name}
	for i, m := range t.Members {
		l.filled(fmt.Sprintf("%s/members/%d/user_id", pointer, i), m.UserID)
		l.oneOf(fmt.Sprintf("%s/members/%d/role", pointer, i), m.Role, "admin", "member", "other")
		team.Members = append(team.Members, importer.Member{UserID: m.UserID, Manager: m.Role == "admin"})
	}
	l.model.Teams = append(l.model.Teams, team)
	return t.ID
}

func (l *loader) policy(pointer string, p convert.EscalationPolicy) string {
	l.filled(pointer+"/name", p.Name)
	policy := importer.Policy{ID: p.ID, Name: p.Name, TeamID: text(p.OwnerTeamID)}
	l.policies[policy.TeamID] = append(l.policies[policy.TeamID], p.ID)
	change := func(text string) { l.report().Change("escalation_policy", p.Name, p.ID, text) }
	for i, step := range p.Steps {
		at := fmt.Sprintf("%s/steps/%d", pointer, i)
		l.notNegative(at+"/position", step.Position)
		l.notNegative(at+"/delay_minutes", step.DelayMinutes)
		l.oneOf(at+"/condition", step.Condition, "if_not_acknowledged", "if_not_closed")
		l.oneOf(at+"/target_selection", step.TargetSelection, "on_call", "next_on_call", "previous_on_call", "team_members", "team_admins", "team_all")
		l.participant(at+"/target", step.Target)
	}
	steps := slices.Clone(p.Steps)
	slices.SortStableFunc(steps, func(a, b convert.Step) int {
		return cmp.Or(cmp.Compare(a.DelayMinutes, b.DelayMinutes), cmp.Compare(a.Position, b.Position))
	})
	last := lastWait
	if r := p.Repeat; r != nil {
		l.notNegative(pointer+"/repeat/wait_minutes", r.WaitMinutes)
		l.notNegative(pointer+"/repeat/count", r.Count)
		if r.WaitMinutes > 0 && r.Count > 0 {
			policy.Repeat, last = r.Count, r.WaitMinutes
		}
		if yes(r.CloseAlertAfterAll) {
			change("the alert was closed after the last repeat. Here it stays open")
		}
	}
	if len(steps) > 0 && steps[0].DelayMinutes > 0 {
		change(fmt.Sprintf("the first step waited %d minutes and now pages at once", steps[0].DelayMinutes))
	}
	for i, step := range steps {
		s := importer.Step{Name: fmt.Sprintf("step %d", i+1), Wait: last}
		if i+1 < len(steps) {
			s.Wait = steps[i+1].DelayMinutes - step.DelayMinutes
		}
		if step.Condition == "if_not_closed" {
			change(s.Name + " paged people even after an acknowledgement. Here it does not")
		}
		var note string
		s.Targets, s.Problem, note = target(step)
		if note != "" {
			change(s.Name + " " + note)
		}
		policy.Steps = append(policy.Steps, s)
	}
	l.model.Policies = append(l.model.Policies, policy)
	return p.ID
}

func target(step convert.Step) (targets []importer.Target, problem, note string) {
	kinds := map[string]importer.TargetKind{"user": importer.ToUser, "schedule": importer.ToSchedule, "team": importer.ToTeam}
	kind, found := kinds[step.Target.Type]
	switch {
	case !found:
		return nil, "a step cannot page the type " + step.Target.Type, ""
	case kind == importer.ToSchedule && step.TargetSelection != "on_call":
		return nil, "a step cannot page the " + strings.ReplaceAll(step.TargetSelection, "_", " ") + " person", ""
	case kind == importer.ToTeam && step.TargetSelection == "team_admins":
		note = "paged the admins of a team and now pages all members"
	case kind == importer.ToTeam && step.TargetSelection == "on_call":
		note = "paged whom the routing rules of a team said, which are not in the export, and now pages all members"
	}
	return []importer.Target{{Kind: kind, ID: text(step.Target.ID)}}, "", note
}

// sources are the types of integrations whose alerts this project reads
// without a mapping.
var sources = map[string]string{"Prometheus": "alertmanager", "Grafana": "grafana"}

func (l *loader) integration(pointer string, v convert.Integration) string {
	l.filled(pointer+"/name", v.Name)
	l.filled(pointer+"/type", v.Type)
	for i, r := range v.Responders {
		l.participant(fmt.Sprintf("%s/responders/%d", pointer, i), r)
	}
	skip := func(reason string) string {
		l.report().Skip("integration", v.Name, v.ID, "", reason)
		return v.ID
	}
	switch {
	case !v.Enabled:
		return skip("it is turned off in the source")
	case yes(v.SuppressNotifications):
		return skip("it pages nobody in the source")
	}
	policyID, note, problem := l.route(v)
	if problem != "" {
		return skip(problem)
	}
	change := func(text string) { l.report().Change("integration", v.Name, v.ID, text) }
	if note != "" {
		change(note)
	}
	source, known := sources[v.Type]
	if !known {
		source = "generic"
		change("this project does not know the type " + v.Type + ". It is now generic and needs a mapping for the format of its alerts")
	}
	if v.HasUnconvertedRules {
		change("its filters and rules are not in the export, so every alert is accepted")
	}
	if v.IgnoreRespondersFromPayload != nil && !*v.IgnoreRespondersFromPayload || v.IgnoreTeamsFromPayload != nil && !*v.IgnoreTeamsFromPayload {
		l.chooses++
	}
	l.model.Integrations = append(l.model.Integrations, importer.Integration{
		ID: v.ID, Name: v.Name, TeamID: text(v.OwnerTeamID), SourceType: source, PolicyID: policyID,
		OldURL: "(type " + v.Type + ", URL not exported)",
	})
	return v.ID
}

// route returns the policy of an integration. If it has none, route adds one
// that pages the responders.
func (l *loader) route(v convert.Integration) (policyID, note, problem string) {
	team := text(v.OwnerTeamID)
	var targets []importer.Target
	others := false // next to the team that owns it
	for _, r := range v.Responders {
		switch r.Type {
		case "escalation_policy":
			if len(v.Responders) == 1 {
				return text(r.ID), "", ""
			}
			return "", "", "it has an escalation policy and other responders, and an alert has one policy here"
		case "nobody":
			return "", "", "it has nobody as a responder"
		}
		others = others || r.Type != "team" || text(r.ID) != team
		targets = append(targets, importer.Target{Kind: importer.TargetKind(r.Type), ID: text(r.ID)})
	}
	if !others {
		if team == "" {
			return "", "", "it has no responder and no team, so nobody would be paged"
		}
		if own := l.policies[team]; len(own) == 1 {
			return own[0], "it pages by the only escalation policy of its team, because the routing rules of the team are not in the export", ""
		}
		targets = []importer.Target{{Kind: importer.ToTeam, ID: team}}
		note = "it pages all members of its team, because the routing rules of the team are not in the export"
	}
	policy := importer.Policy{ID: "integration " + v.ID, Name: v.Name, TeamID: team}
	for i, t := range targets {
		policy.Steps = append(policy.Steps, importer.Step{Name: "responder " + strconv.Itoa(i+1), Targets: []importer.Target{t}, Wait: lastWait})
	}
	l.model.Policies = append(l.model.Policies, policy)
	if note == "" {
		note = "it has responders and no escalation policy, so it gets one with a step for each of them"
	}
	return policy.ID, note, ""
}
