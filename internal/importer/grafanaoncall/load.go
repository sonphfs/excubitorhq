// SPDX-License-Identifier: Apache-2.0

package grafanaoncall

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/importer"
)

const (
	repeats  = 5 // of a chain with a step repeat_escalation
	lastWait = 5 // minutes, after a last step without a wait
)

// notUsed are the fields that the API sends and the importer does not need.
var notUsed = []string{
	"/users/*/grafana_id", "/users/*/slack", "/users/*/role", "/users/*/is_phone_number_verified",
	"/teams/*/grafana_id", "/teams/*/email", "/teams/*/avatar_url",
	"/schedules/*/on_call_now", "/schedules/*/slack", "/schedules/*/ical_url_primary", "/schedules/*/enable_web_overrides",
	"/on_call_shifts/*/team_id",
	"/integrations/*/description_short", "/integrations/*/maintenance_mode", "/integrations/*/maintenance_started_at",
	"/integrations/*/maintenance_end_at", "/integrations/*/heartbeat",
	"/personal_notification_rules/*/id", "/personal_notification_rules/*/position", "/personal_notification_rules/*/type",
	"/personal_notification_rules/*/duration", "/personal_notification_rules/*/important",
	"/user_groups/*/type", "/user_groups/*/slack",
	"/shift_swaps/*/created_at", "/shift_swaps/*/updated_at", "/shift_swaps/*/description",
}

// notUsedIn are objects of which the importer needs one field or none.
var notUsedIn = []string{
	"/webhooks/*/", "/shift_swaps/*/shifts/*/", "/integrations/*/default_route/", "/routes/*/", "/escalation_policies/*/",
}

// Model reads the file. With a mistake there is no model.
func Model(content []byte) (importer.Model, []importer.Mistake) {
	var document Document
	unknown, mistakes := importer.Decode(content, &document)
	if len(mistakes) > 0 {
		return importer.Model{}, mistakes
	}
	l := loader{model: importer.Model{System: "Grafana OnCall"}}
	if document.Format != Format {
		l.mistake("/format", "must be "+Format)
	}
	at, err := time.Parse(time.RFC3339, document.CapturedAt)
	if err != nil {
		l.mistake("/captured_at", "must be a time like 2027-03-14T09:30:00Z")
	}
	l.model.CapturedAt = at
	for _, key := range unknown {
		if !slices.Contains(notUsed, key) && !slices.ContainsFunc(notUsedIn, func(p string) bool { return strings.HasPrefix(key, p) }) {
			l.report().Skip("field", key, "", "", "this version does not know it")
		}
	}
	for _, f := range document.Failed {
		l.report().Skip("list", f.List, "", "", "the capture could not read it: "+f.Reason)
	}
	l.people(document)
	l.schedules(document)
	l.chains(document)
	l.integrations(document)
	if n := len(document.Webhooks); n > 0 {
		names := make([]string, n)
		for i, w := range document.Webhooks {
			names[i] = strconv.Quote(cmp.Or(text(w.Name), w.ID))
		}
		l.report().Skip("webhook", "", "", "", "there are no outgoing webhooks here: "+strings.Join(names, ", "))
	}
	if n := len(document.UserGroups); n > 0 {
		l.report().Skip("user_group", "", "", "", fmt.Sprintf("groups of Slack are not imported: %d", n))
	}
	if len(l.mistakes) > 0 {
		return importer.Model{}, l.mistakes
	}
	return l.model, nil
}

type loader struct {
	model    importer.Model
	mistakes []importer.Mistake
}

func (l *loader) mistake(pointer, text string) {
	l.mistakes = append(l.mistakes, importer.Mistake{Pointer: pointer, Text: text})
}

func (l *loader) report() *importer.Report { return &l.model.Report }

// identify checks that each object of a list has an identifier of its own.
func identify[T any](l *loader, name string, objects []T, id func(T) string) {
	seen := map[string]bool{}
	for i, v := range objects {
		pointer := fmt.Sprintf("/%s/%d/id", name, i)
		switch {
		case id(v) == "":
			l.mistake(pointer, "must not be empty")
		case seen[id(v)]:
			l.mistake(pointer, "is the identifier of another one in this list")
		}
		seen[id(v)] = true
	}
}

func (l *loader) oneOf(pointer, value string, values ...string) {
	if !slices.Contains(values, value) {
		l.mistake(pointer, "must be one of: "+strings.Join(values, ", "))
	}
}

// local reads a time that has no zone in the file.
func (l *loader) local(pointer, value string, zone *time.Location) time.Time {
	at, err := time.ParseInLocation(localTime, value, zone)
	if err != nil {
		l.mistake(pointer, "must be a time like 2027-03-14T09:30:00")
	}
	return at
}

func (l *loader) instant(pointer, value string) time.Time {
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		l.mistake(pointer, "must be a time like 2027-03-14T09:30:00Z")
	}
	return at
}

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func list[T any](value *[]T) []T {
	if value == nil {
		return nil
	}
	return *value
}

func value(number *int, otherwise int) int {
	if number == nil {
		return otherwise
	}
	return *number
}

func (l *loader) people(d Document) {
	identify(l, "users", d.Users, func(u User) string { return u.ID })
	identify(l, "teams", d.Teams, func(t Team) string { return t.ID })
	rules := map[string]bool{}
	for _, p := range d.PersonalRules {
		rules[p.UserID] = true
	}
	members := map[string][]importer.Member{}
	for _, u := range d.Users {
		l.model.Users = append(l.model.Users, importer.User{ID: u.ID, Email: text(u.Email), Name: u.Username, TimeZone: text(u.Timezone)})
		for _, team := range list(u.Teams) {
			members[team] = append(members[team], importer.Member{UserID: u.ID})
		}
		if rules[u.ID] {
			l.report().Skip("personal_notification_rules", u.Username, "", u.ID, "people choose here themselves how they are paged")
		}
	}
	for _, t := range d.Teams {
		l.model.Teams = append(l.model.Teams, importer.Team{ID: t.ID, Name: t.Name, Members: members[t.ID]})
	}
}

// pages has the steps that page somebody.
var pages = map[string]importer.TargetKind{
	"notify_persons": importer.ToUser, "notify_on_call_from_schedule": importer.ToSchedule, "notify_team_members": importer.ToTeam,
}

func (l *loader) chains(d Document) {
	identify(l, "escalation_chains", d.Chains, func(c Chain) string { return c.ID })
	identify(l, "escalation_policies", d.Steps, func(s Step) string { return s.ID })
	steps := map[string][]Step{}
	for i, s := range d.Steps {
		pointer := fmt.Sprintf("/escalation_policies/%d", i)
		if !slices.ContainsFunc(d.Chains, func(c Chain) bool { return c.ID == s.ChainID }) {
			l.report().Skip("escalation_step", "", s.ID, s.ChainID, "its escalation chain is not in the file")
		}
		if text(s.Type) == "wait" && value(s.Duration, 0) < 0 {
			l.mistake(pointer+"/duration", "must not be negative")
		}
		steps[s.ChainID] = append(steps[s.ChainID], s)
	}
	for _, c := range d.Chains {
		own := steps[c.ID]
		slices.SortStableFunc(own, func(a, b Step) int { return cmp.Compare(a.Position, b.Position) })
		l.model.Policies = append(l.model.Policies, l.chain(c, own))
	}
}

func (l *loader) chain(c Chain, steps []Step) importer.Policy {
	policy := importer.Policy{ID: c.ID, Name: c.Name, TeamID: text(c.TeamID)}
	change := func(text string) { l.report().Change("escalation_policy", c.Name, c.ID, text) }
	important, first, seconds := false, 0, 0
	wait := func() { // of the step before
		if n := len(policy.Steps); n > 0 {
			policy.Steps[n-1].Wait = (seconds + 59) / 60
		} else {
			first = (seconds + 59) / 60
		}
		seconds = 0
	}
	for i, s := range steps {
		kind := text(s.Type)
		step := importer.Step{Name: fmt.Sprintf("step %d", i+1)}
		switch target, found := pages[kind]; {
		case kind == "wait":
			seconds += value(s.Duration, 0)
			continue
		case kind == "repeat_escalation":
			policy.Repeat = repeats
			continue
		case found:
			important = important || s.Important != nil && *s.Important
			ids := map[importer.TargetKind][]string{importer.ToUser: list(s.Persons), importer.ToSchedule: {text(s.Schedule)}, importer.ToTeam: {text(s.Team)}}[target]
			for _, id := range ids {
				if id != "" {
					step.Targets = append(step.Targets, importer.Target{Kind: target, ID: id})
				}
			}
			if len(step.Targets) == 0 {
				step.Problem = "it pages nobody in the source"
			}
		case kind == "notify_if_time_from_to" || kind == "notify_if_num_alerts_in_window":
			step.Problem = "there are no conditions between steps here (" + kind + "), so the steps after it always run"
		case kind == "":
			step.Problem = "it has no type"
		default:
			step.Problem = "a step here cannot do " + kind
		}
		wait()
		policy.Steps = append(policy.Steps, step)
	}
	if seconds == 0 && len(policy.Steps) > 0 && policy.Steps[len(policy.Steps)-1].Wait == 0 {
		seconds = lastWait * 60
	}
	wait()
	if first > 0 && len(policy.Steps) > 0 {
		change(fmt.Sprintf("the first step waited %d minutes and now pages at once", first))
	}
	if important {
		change("it has steps that notify as important. People have one way of being paged here")
	}
	return policy
}

// sources are the types of integrations whose alerts this project reads
// without a mapping.
var sources = map[string]string{
	"alertmanager": "alertmanager", "legacy_alertmanager": "alertmanager",
	"grafana": "grafana", "grafana_alerting": "grafana", "legacy_grafana_alerting": "grafana",
}

func (l *loader) integrations(d Document) {
	identify(l, "integrations", d.Integrations, func(v Integration) string { return v.ID })
	identify(l, "routes", d.Routes, func(r Route) string { return r.ID })
	routes := map[string][]Route{}
	for _, r := range d.Routes {
		if !r.Last {
			routes[r.IntegrationID] = append(routes[r.IntegrationID], r)
		}
	}
	for _, v := range d.Integrations {
		name := cmp.Or(text(v.Name), v.Type)
		change := func(text string) { l.report().Change("integration", name, v.ID, text) }
		switch {
		case v.Type == "direct_paging":
			l.report().Skip("integration", name, v.ID, "", "it is for paging by hand and receives no alerts")
			continue
		case v.DefaultRoute == nil || text(v.DefaultRoute.ChainID) == "":
			l.report().Skip("integration", name, v.ID, "", "its default route has no escalation chain, and every alert needs an escalation policy")
			continue
		}
		source, known := sources[v.Type]
		if !known {
			source = "generic"
			change("this project does not know the type " + v.Type + ". It is now generic and needs a mapping for the format of its alerts")
		}
		if set := templates(v.Templates); len(set) > 0 {
			change("its templates are not imported: " + strings.Join(set, ", "))
		}
		if text(v.InboundEmail) != "" {
			change("it also received alerts by email, which is not possible here")
		}
		own := routes[v.ID]
		slices.SortStableFunc(own, func(a, b Route) int { return cmp.Compare(a.Position, b.Position) })
		var kept []importer.Route
		for _, r := range own {
			condition, ok := condition(text(r.Condition))
			if ok && known && text(r.Type) == "jinja2" && text(r.ChainID) != "" {
				kept = append(kept, importer.Route{ID: r.ID, Condition: condition, PolicyID: text(r.ChainID)})
				continue
			}
			l.report().Skip("route", "", r.ID, v.ID, fmt.Sprintf("its alerts take the next route that fits, or the default route. The condition was %s %q, and the escalation chain %s",
				cmp.Or(text(r.Type), "regex"), text(r.Condition), cmp.Or(l.chainName(text(r.ChainID)), "none")))
		}
		l.model.Integrations = append(l.model.Integrations, importer.Integration{
			ID: v.ID, Name: name, TeamID: text(v.TeamID), SourceType: source, PolicyID: text(v.DefaultRoute.ChainID), OldURL: cmp.Or(text(v.Link), "(no URL)"), Routes: kept,
		})
	}
}

var (
	template   = regexp.MustCompile(`^\s*\{\{(.*)\}\}\s*$`)
	comparison = regexp.MustCompile(`^\s*payload\.commonLabels(?:\.([A-Za-z_][A-Za-z0-9_]*)|\[["']([A-Za-z0-9_.:/-]+)["']\])\s*==\s*(?:"([^"'\\{}]*)"|'([^"'\\{}]*)')\s*$`)
)

// condition returns the condition of a route here for a template that only
// compares common labels with fixed texts. An alert here has no other labels.
func condition(text string) (string, bool) {
	inner := template.FindStringSubmatch(text)
	if inner == nil {
		return "", false
	}
	var all []string
	for part := range strings.SplitSeq(inner[1], " and ") {
		m := comparison.FindStringSubmatch(part)
		if m == nil {
			return "", false
		}
		all = append(all, fmt.Sprintf("labels[%q] == %q", m[1]+m[2], m[3]+m[4]))
	}
	return strings.Join(all, " && "), true
}

func (l *loader) chainName(id string) string {
	for _, p := range l.model.Policies {
		if p.ID == id {
			return strconv.Quote(p.Name)
		}
	}
	return id
}

// templates returns the names of the templates that somebody has set.
func templates(all any) (set []string) {
	object, _ := all.(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(object)) {
		switch v := object[key].(type) {
		case string:
			if v != "" {
				set = append(set, key)
			}
		case map[string]any:
			for _, inner := range templates(v) {
				set = append(set, key+"."+inner)
			}
		}
	}
	return set
}
