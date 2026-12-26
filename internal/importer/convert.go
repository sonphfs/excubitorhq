// SPDX-License-Identifier: Apache-2.0

package importer

import (
	"cmp"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"
)

// The limits of api/openapi.yaml.
const (
	maxUserName = 80
	maxName     = 100

	maxWait         = 60 // minutes
	maxSteps        = 20
	maxRepeat       = 5
	maxInterval     = 100
	maxParticipants = 100
	maxWindows      = 50
	maxRoutes       = 50
)

// Result is what an import sends, and what it says about it.
type Result struct {
	System     string
	CapturedAt time.Time
	Change     Change
	Report     Report
}

// Convert turns a model into a configuration. Team is the name of the team
// for the objects that have none. Now decides what is over.
func Convert(m Model, team string, now time.Time) Result {
	c := converter{
		model: m, now: now, defaultTeam: team, taken: map[string]bool{},
		users: map[string]string{}, teams: map[string]string{}, schedules: map[string][]string{}, policies: map[string]string{},
		result: Result{System: m.System, CapturedAt: m.CapturedAt, Report: m.Report},
	}
	c.out().Version = 1
	c.addUsers()
	c.addTeams()
	c.addSchedules()
	c.addPolicies()
	c.addIntegrations()
	c.report().forgetSkipped()
	return c.result
}

// converter holds the names that the objects have here, by their IDs in the
// source. An object without a name has not been imported.
type converter struct {
	model       Model
	now         time.Time
	defaultTeam string
	taken       map[string]bool // the names of all kinds, after the kind
	users       map[string]string
	teams       map[string]string
	schedules   map[string][]string
	policies    map[string]string
	result      Result
}

func (c *converter) out() *Configuration { return &c.result.Change.Configuration }
func (c *converter) report() *Report     { return &c.result.Report }

// name returns a name that is allowed and that no other object of the kind
// has, and reports it if it is another one.
func (c *converter) name(kind, name, id string, limit int) string {
	clean := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(name, "?")))
	clean = cmp.Or(clean, id, "Unnamed")
	result := cut(clean, limit)
	for n := 2; c.taken[kind+result]; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		result = cut(clean, limit-len(suffix)) + suffix
	}
	c.taken[kind+result] = true
	if result != name {
		c.report().Change(kind, name, id, fmt.Sprintf("it is now called %q", result))
	}
	return result
}

func cut(text string, limit int) string {
	if letters := []rune(text); len(letters) > limit {
		return strings.TrimSpace(string(letters[:limit]))
	}
	return text
}

// zone returns the time zone, or UTC if there is no such one.
func (c *converter) zone(kind, name, id, zone string) string {
	if _, err := time.LoadLocation(zone); err == nil && zone != "" && zone != "Local" {
		return zone
	}
	text := "it has no time zone and gets UTC"
	if zone != "" {
		text = fmt.Sprintf("the time zone %q is unknown, so it gets UTC", zone)
	}
	c.report().Change(kind, name, id, text)
	return "UTC"
}

func (c *converter) addUsers() {
	c.out().Users = []NewUser{}
	seen := map[string]bool{}
	for _, u := range c.model.Users {
		email := strings.ToLower(strings.TrimSpace(u.Email))
		if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
			c.report().Skip("user", u.Name, u.ID, "", "it has no valid email address")
			continue
		}
		c.users[u.ID] = email
		if seen[email] {
			c.report().Change("user", u.Name, u.ID, "another user has the same email address, so they are one person here")
			continue
		}
		seen[email] = true
		// Two people can have the same name.
		name := cut(cmp.Or(strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, u.Name)), email), maxUserName)
		c.out().Users = append(c.out().Users, NewUser{Email: email, Name: name, Role: "user", TimeZone: c.zone("user", u.Name, u.ID, u.TimeZone)})
	}
}

func (c *converter) addTeams() {
	c.out().Teams = []NewTeam{}
	for _, t := range c.model.Teams {
		team := NewTeam{Name: c.name("team", t.Name, t.ID, maxName), Members: []NewMember{}}
		c.teams[t.ID] = team.Name
		for _, m := range t.Members {
			email := c.users[m.UserID]
			switch {
			case email == "":
				c.report().Skip("team_member", "", m.UserID, t.ID, "this user is not imported")
				continue
			case slices.ContainsFunc(team.Members, func(n NewMember) bool { return n.User == email }):
				continue
			}
			role := "member"
			if m.Manager {
				role = "manager"
			}
			team.Members = append(team.Members, NewMember{User: email, Role: role})
		}
		c.out().Teams = append(c.out().Teams, team)
	}
}

// team returns the name of a team, or of the one for objects without a team.
func (c *converter) team(kind, name, id, teamID string) string {
	if team := c.teams[teamID]; team != "" {
		return team
	}
	if teamID != "" {
		c.report().Change(kind, name, id, fmt.Sprintf("its team %s is not imported, so it belongs to %q", teamID, c.defaultTeam))
	}
	if !c.taken["team"+c.defaultTeam] {
		c.taken["team"+c.defaultTeam] = true
		c.out().Teams = append(c.out().Teams, NewTeam{Name: c.defaultTeam, Members: []NewMember{}})
	}
	return c.defaultTeam
}

// layers returns the layers of a schedule that can be imported. If one of
// them is needed and cannot, problem says so.
func (c *converter) layers(s Schedule) (usable []Layer, problem string) {
	over := 0
	for _, l := range s.Layers {
		if !l.End.IsZero() && !l.End.After(c.now) {
			over++
			continue
		}
		if !l.End.IsZero() && !l.End.After(l.Start) {
			c.report().Skip("schedule_layer", l.Name, l.ID, s.ID, "it ends before it begins")
			continue
		}
		if l.Problem == "" {
			l.Problem = c.problem(l)
		}
		switch {
		case l.Problem == "":
			usable = append(usable, l)
		case s.Additive:
			c.report().Skip("schedule_layer", l.Name, l.ID, s.ID, l.Problem)
		default:
			c.report().Skip("schedule_layer", l.Name, l.ID, s.ID, l.Problem)
			problem = fmt.Sprintf("the rotation %s cannot be imported, and without it the wrong people would be on call", l.label())
		}
	}
	if over > 0 {
		c.report().Skip("schedule_layer", "", "", s.ID, fmt.Sprintf("rotations that are over: %d", over))
	}
	if len(usable) == 0 && problem == "" {
		problem = "it has no rotation that can be imported"
	}
	return usable, problem
}

func (c *converter) problem(l Layer) string {
	switch {
	case len(l.Turns) == 0:
		return "it has no participants"
	case len(l.Turns) > maxParticipants:
		return fmt.Sprintf("it has more than %d turns", maxParticipants)
	case l.Interval < 1 || l.Interval > maxInterval:
		return fmt.Sprintf("the length of its turns must be from 1 to %d", maxInterval)
	case len(l.Windows) > maxWindows:
		return fmt.Sprintf("it has more than %d time windows", maxWindows)
	}
	for _, turn := range l.Turns {
		if len(turn) == 0 {
			return "a turn of nobody cannot be imported"
		}
		for _, id := range turn {
			if c.users[id] == "" {
				return fmt.Sprintf("the user %s in it is not imported", id)
			}
		}
	}
	return ""
}

func (c *converter) addSchedules() {
	c.out().Schedules, c.result.Change.Overrides = []NewSchedule{}, []NewOverride{}
	for _, s := range c.model.Schedules {
		// Windows are local times, so the layers get the zone of the schedule.
		if zone, err := time.LoadLocation(s.TimeZone); err == nil {
			s.Layers = slices.Clone(s.Layers)
			for i, l := range s.Layers {
				s.Layers[i].Start = l.Start.In(zone)
			}
		}
		layers, problem := c.layers(s)
		var stacks [][]Layer
		if problem == "" {
			stacks, problem = stack(layers)
		}
		if problem != "" {
			c.report().Skip("schedule", s.Name, s.ID, "", problem)
			continue
		}
		team, zoneName := c.team("schedule", s.Name, s.ID, s.TeamID), c.zone("schedule", s.Name, s.ID, s.TimeZone)
		zone, err := time.LoadLocation(zoneName)
		if err != nil {
			zone = time.UTC
		}
		first := c.name("schedule", s.Name, s.ID, maxName)
		names := []string{first}
		for n := range stacks[1:] {
			names = append(names, c.unique("schedule", first, n+2))
		}
		if len(names) > 1 {
			c.report().Change("schedule", s.Name, s.ID, fmt.Sprintf("%d people can be on call at once, so it became %s", len(names), quoted(names)))
		}
		for i, list := range stacks {
			rotations := make([]Rotation, len(list))
			for j, l := range list {
				rotations[j] = c.rotation(l, zone)
			}
			c.out().Schedules = append(c.out().Schedules, NewSchedule{Name: names[i], Team: team, TimeZone: zoneName, Rotation: rotations[0], UpperLayers: rotations[1:]})
		}
		c.schedules[s.ID] = names
		c.addOverrides(s, layers, team, names)
	}
}

// unique returns the name with a number for a part of a schedule.
func (c *converter) unique(kind, name string, n int) string {
	for ; ; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		if result := cut(name, maxName-len(suffix)) + suffix; !c.taken[kind+result] {
			c.taken[kind+result] = true
			return result
		}
	}
}

func quoted(names []string) string {
	words := make([]string, len(names))
	for i, name := range names {
		words[i] = fmt.Sprintf("%q", name)
	}
	return strings.Join(words, " and ")
}

func clock(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }

func dayName(d time.Weekday) string { return strings.ToLower(d.String()) }

func (c *converter) rotation(l Layer, zone *time.Location) Rotation {
	start := l.Start.In(zone)
	r := Rotation{Type: "daily", Interval: l.Interval, HandoverTime: start.Format("15:04"), StartDate: start.Format(time.DateOnly)}
	if l.Weekly {
		r.Type, r.HandoverWeekday = "weekly", dayName(start.Weekday())
	}
	for _, turn := range l.Turns {
		r.Participants = append(r.Participants, c.users[turn[0]])
	}
	for _, w := range l.Windows {
		window := TimeWindow{StartTime: clock(w.Start), EndTime: clock(w.End)}
		for _, d := range w.Weekdays {
			window.Weekdays = append(window.Weekdays, dayName(d))
		}
		r.TimeWindows = append(r.TimeWindows, window)
	}
	return r
}

func (c *converter) addOverrides(s Schedule, layers []Layer, team string, names []string) {
	over := 0
	var kept []Override
	for _, o := range s.Overrides {
		notHere := func(l Layer) bool { return !slices.Contains(o.LayerIDs, l.ID) }
		problem := o.Problem
		switch {
		case !o.End.After(c.now):
			over++
			continue
		case problem != "":
		case c.users[o.UserID] == "":
			problem = fmt.Sprintf("the user %s is not imported", o.UserID)
		case !o.End.After(o.Start):
			problem = "it ends before it begins"
		case len(o.LayerIDs) > 0 && slices.ContainsFunc(layers, notHere):
			problem = "it applies to some rotations only, and an override applies to the whole schedule here"
		case o.Instead != "" && len(names) > 1:
			problem = "it replaces one of several people on call at once, and an override replaces everybody"
		case slices.ContainsFunc(kept, func(k Override) bool { return k.Start.Before(o.End) && o.Start.Before(k.End) }):
			problem = "it overlaps another override"
		}
		if problem != "" {
			c.report().Skip("schedule_override", "", o.ID, s.ID, problem)
			continue
		}
		kept = append(kept, o)
		for _, name := range names {
			c.result.Change.Overrides = append(c.result.Change.Overrides, NewOverride{Team: team, Schedule: name, User: c.users[o.UserID], Start: o.Start.UTC(), End: o.End.UTC()})
		}
	}
	if over > 0 {
		c.report().Skip("schedule_override", "", "", s.ID, fmt.Sprintf("overrides that are over: %d", over))
	}
}

// targets returns the targets of a step in this project.
func (c *converter) targets(step Step) (all []map[TargetKind]string, missing []string) {
	for _, t := range step.Targets {
		var names []string
		switch t.Kind {
		case ToUser:
			names = present(c.users[t.ID])
		case ToTeam:
			names = present(c.teams[t.ID])
		case ToSchedule:
			names = c.schedules[t.ID]
		}
		if len(names) == 0 {
			missing = append(missing, fmt.Sprintf("the %s %s", t.Kind, t.ID))
		}
		for _, name := range names {
			all = append(all, map[TargetKind]string{t.Kind: name})
		}
	}
	return all, missing
}

func present(name string) []string {
	if name == "" {
		return nil
	}
	return []string{name}
}

func (c *converter) addPolicies() {
	c.out().Policies = []NewPolicy{}
	for _, p := range c.model.Policies {
		var steps []NewStep
		change := func(text string) { c.report().Change("escalation_policy", p.Name, p.ID, text) }
		for i, step := range p.Steps {
			label := cmp.Or(step.Name, fmt.Sprintf("step %d", i+1))
			targets, missing := c.targets(step)
			if step.Problem == "" && len(missing) > 0 {
				step.Problem = strings.Join(missing, " and ") + " is not imported"
			}
			if step.Problem != "" {
				c.report().Skip("escalation_step", label, "", p.ID, step.Problem)
			}
			if len(targets) == 0 {
				// The steps after it stay at the same time.
				if n := len(steps); n > 0 {
					steps[n-1].WaitMinutes = min(steps[n-1].WaitMinutes+max(step.Wait, 0), maxWait)
				}
				continue
			}
			if len(targets) > 1 {
				change(fmt.Sprintf("%s pages %d targets at once, which are now steps with a minute between them", label, len(targets)))
			}
			for _, target := range targets {
				steps = append(steps, NewStep{WaitMinutes: 1, Target: target})
			}
			wait := min(max(step.Wait, 1), maxWait)
			if wait != step.Wait {
				change(fmt.Sprintf("%s waited %d minutes and now waits %d", label, step.Wait, wait))
			}
			steps[len(steps)-1].WaitMinutes = wait
		}
		switch {
		case len(steps) == 0:
			c.report().Skip("escalation_policy", p.Name, p.ID, "", "it has no step that can be imported")
			continue
		case len(steps) > maxSteps:
			c.report().Skip("escalation_policy", p.Name, p.ID, "", fmt.Sprintf("it needs %d steps, and a policy can have %d", len(steps), maxSteps))
			continue
		}
		repeat := min(max(p.Repeat, 0), maxRepeat)
		if repeat != p.Repeat {
			change(fmt.Sprintf("it was repeated %d times and is now repeated %d times", p.Repeat, repeat))
		}
		team, name := c.team("escalation_policy", p.Name, p.ID, p.TeamID), c.name("escalation_policy", p.Name, p.ID, maxName)
		c.policies[p.ID] = name
		c.out().Policies = append(c.out().Policies, NewPolicy{Name: name, Team: team, RepeatCount: repeat, Steps: steps})
	}
}

func (c *converter) addIntegrations() {
	c.out().Services, c.out().Integrations = []NewService{}, []NewIntegration{}
	for _, v := range c.model.Integrations {
		policy := c.policies[v.PolicyID]
		if policy == "" {
			c.report().Skip("integration", v.Name, v.ID, "", "its escalation policy is not imported, and an alert needs one")
			continue
		}
		team, name := c.team("integration", v.Name, v.ID, v.TeamID), c.name("integration", v.Name, v.ID, maxName)
		c.out().Services = append(c.out().Services, NewService{Name: name, Team: team})
		integration := NewIntegration{Name: name, Service: name, EscalationPolicy: policy, SourceType: v.SourceType}
		for _, r := range v.Routes {
			problem := ""
			switch {
			case c.policies[r.PolicyID] == "":
				problem = "its escalation policy is not imported"
			case len(integration.Routes) == maxRoutes:
				problem = fmt.Sprintf("an integration can have %d routes", maxRoutes)
			}
			if problem != "" {
				c.report().Skip("route", "", r.ID, v.ID, problem+", so its alerts take the next route that fits, or the default route. The condition was "+r.Condition)
				continue
			}
			integration.Routes = append(integration.Routes, NewRoute{Condition: r.Condition, EscalationPolicy: c.policies[r.PolicyID]})
		}
		c.out().Integrations = append(c.out().Integrations, integration)
		c.report().URLs = append(c.report().URLs, URL{Integration: name, SourceType: v.SourceType, Old: v.OldURL})
	}
}
