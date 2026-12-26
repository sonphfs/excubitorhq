// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/httpapi/gen"
	"github.com/sonphfs/excubitorhq/internal/routing"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// everything is the limit of a list that is read as a whole.
const everything = math.MaxInt32

// errPreview undoes the transaction of a preview.
var errPreview = errors.New("preview")

// ApplyConfiguration makes the server agree with a configuration. All of it
// happens in one transaction, so that nothing is applied partially
// (docs/specs/yaml-config.md). A preview does the same and rolls it back.
func (a *api) ApplyConfiguration(ctx context.Context, r gen.ApplyConfigurationRequestObject) (gen.ApplyConfigurationResponseObject, error) {
	preview := r.Body.Preview != nil && *r.Body.Preview
	c := configurator{
		ctx: ctx, organization: callerOf(ctx).OrganizationID, now: a.Clock.Now(), preview: preview,
		names: map[string]string{}, handled: map[string]bool{},
		result: gen.ConfigurationResult{Objects: []gen.ConfigurationObject{}, Tokens: []gen.ConfigurationToken{}, Warnings: []gen.ConfigurationWarning{}},
	}
	err := a.Store.InTx(ctx, func(tx *store.Store) error {
		c.tx = tx
		if err := c.apply(r.Body.Configuration, items(r.Body.Overrides)); err != nil {
			return err
		}
		if preview {
			return errPreview
		}
		return nil
	})
	switch {
	case err == nil, errors.Is(err, errPreview):
		if preview || len(c.changed) == 0 {
			nothingChanged(ctx)
		}
		entryOf(ctx).record.Detail = map[string]any{"objects": c.changed}
		return gen.ApplyConfiguration200JSONResponse(c.result), nil
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrTaken), errors.Is(err, store.ErrNoReference), errors.Is(err, store.ErrInUse), errors.Is(err, store.ErrOverlap):
		// The checks have found every object, so somebody has just changed one.
		return nil, newProblem(ctx, http.StatusConflict, "changed_meanwhile", "Another request has changed an object at the same time. Nothing was applied. Send the request again.")
	}
	return nil, err
}

// scheduleKey is what makes a schedule unique.
type scheduleKey struct{ team, name string }

// configurator applies one configuration. Its maps hold every object of the
// organization under the name that a configuration uses, and also those that
// the configuration adds. These have no ID until they are created.
type configurator struct {
	ctx          context.Context // of the one request
	tx           *store.Store
	organization string
	now          time.Time
	preview      bool

	users     map[string]store.User        // by email address
	channels  map[string]store.ChatChannel // by chat ID
	teams     map[string]store.Team
	schedules map[scheduleKey]store.Schedule
	policies  map[string]store.Policy
	services  map[string]store.Service
	sources   map[string]store.Source

	changed []changedObject
	names   map[string]string // what people call the object with an ID
	handled map[string]bool   // the IDs of the objects in the configuration
	fields  fields
	result  gen.ConfigurationResult
}

func (c *configurator) apply(in gen.Configuration, overrides []gen.ConfigurationOverride) error {
	if err := c.tx.LockConfiguration(c.ctx, c.organization); err != nil {
		return err
	}
	if err := c.load(); err != nil {
		return err
	}
	if err := c.check(in); err != nil {
		return err
	}
	c.checkOverrides(overrides)
	if err := c.fields.problem(c.ctx); err != nil {
		return err
	}
	if err := c.write(in); err != nil {
		return err
	}
	if err := c.writeOverrides(overrides); err != nil {
		return err
	}
	c.keepOthers()
	return c.warn(in)
}

// index reads all rows of a list into a map.
func index[K comparable, T any](c *configurator, into *map[K]T, read func(ctx context.Context, organizationID, after string, limit int32) ([]T, error), key func(T) K) error {
	rows, err := read(c.ctx, c.organization, "", everything)
	if err != nil {
		return err
	}
	*into = make(map[K]T, len(rows))
	for _, row := range rows {
		(*into)[key(row)] = row
	}
	return nil
}

// load reads the present configuration of the organization.
func (c *configurator) load() error {
	err := errors.Join(
		index(c, &c.users, c.tx.Users, func(v store.User) string { c.names[v.ID] = v.Email; return v.Email }),
		index(c, &c.channels, c.tx.ChatChannels, func(v store.ChatChannel) string { c.names[v.ID] = v.Title; return v.ChatID }),
		index(c, &c.teams, c.tx.Teams, func(v store.Team) string { c.names[v.ID] = v.Name; return v.Name }),
		index(c, &c.policies, c.tx.Policies, func(v store.Policy) string { c.names[v.ID] = v.Name; return v.Name }),
		index(c, &c.services, c.tx.Services, func(v store.Service) string { c.names[v.ID] = v.Name; return v.Name }),
		index(c, &c.sources, c.tx.Sources, func(v store.Source) string { c.names[v.ID] = v.Name; return v.Name }),
	)
	if err != nil {
		return err
	}
	return index(c, &c.schedules, c.tx.Schedules, func(v store.Schedule) scheduleKey {
		key := scheduleKey{c.names[v.TeamID], v.Name}
		c.names[v.ID] = key.String()
		return key
	})
}

func (k scheduleKey) String() string { return k.name + " (" + k.team + ")" }

// items returns the elements of a list that may be left out.
func items[T any](list *[]T) []T {
	if list == nil {
		return nil
	}
	return *list
}

func at(list string, i int) string { return "/configuration/" + list + "/" + strconv.Itoa(i) }

// under adds mistakes that were found in a part of the body.
func (f *fields) under(pointer string, found fields) {
	for _, e := range found {
		f.add(pointer+e.Pointer, e.Detail)
	}
}

// merge adds an object of the configuration to those of the server. It keeps
// the ID of an object that exists. An object may come only once.
func merge[K comparable, T any](c *configurator, seen map[K]bool, objects map[K]T, key K, pointer string, change func(*T)) {
	if seen[key] {
		c.fields.add(pointer, "is in the configuration twice")
		return
	}
	seen[key] = true
	v := objects[key]
	change(&v)
	objects[key] = v
}

// check finds all mistakes. The references come last, because an object may
// refer to one that follows it.
func (c *configurator) check(in gen.Configuration) error {
	if in.Version != 1 {
		c.fields.add("/configuration/version", "must be 1")
	}
	if err := c.checkValues(in); err != nil {
		return err
	}
	c.checkReferences(in)
	admin := func(v store.User) bool { return v.Role == auth.Admin }
	if len(c.fields) == 0 && len(items(in.Users)) > 0 && !slices.ContainsFunc(slices.Collect(maps.Values(c.users)), admin) {
		c.fields.add("/configuration/users", "leaves the organization without an admin")
	}
	return nil
}

// checkValues checks what needs no other object, with the rules of the other
// operations.
func (c *configurator) checkValues(in gen.Configuration) error {
	users := map[string]bool{}
	for i, v := range items(in.Users) {
		var f fields
		email := f.email("/email", v.Email)
		f.text("/name", v.Name, maxUserName)
		f.role("/role", gen.UserRole(v.Role))
		f.zone("/time_zone", v.TimeZone)
		c.fields.under(at("users", i), f)
		if email != "" {
			merge(c, users, c.users, email, at("users", i)+"/email", func(u *store.User) {
				u.Email, u.Name, u.Role, u.TimeZone = email, v.Name, string(v.Role), v.TimeZone
			})
		}
	}
	chats := map[string]bool{}
	for i, v := range items(in.ChatChannels) {
		var f fields
		f.chat("/provider", string(v.Provider), "/chat_id", v.ChatId)
		f.text("/title", v.Title, maxChatTitle)
		c.fields.under(at("chat_channels", i), f)
		merge(c, chats, c.channels, v.ChatId, at("chat_channels", i)+"/chat_id", func(w *store.ChatChannel) {
			w.Provider, w.ChatID, w.Title = string(v.Provider), v.ChatId, v.Title
		})
	}
	teams := map[string]bool{}
	for i, v := range items(in.Teams) {
		var f fields
		f.text("/name", v.Name, maxTeamName)
		if v.Members == nil {
			f.add("/members", "must be a list, which can be empty")
		}
		for j, member := range v.Members {
			if !gen.TeamMemberRole(member.Role).Valid() {
				f.add(fmt.Sprintf("/members/%d/role", j), "must be manager or member")
			}
		}
		if v.WorkingHours != nil {
			f.workingHours("/working_hours", *v.WorkingHours)
		}
		c.fields.under(at("teams", i), f)
		merge(c, teams, c.teams, v.Name, at("teams", i)+"/name", func(w *store.Team) { w.Name = v.Name })
	}
	schedules := map[scheduleKey]bool{}
	for i, v := range items(in.Schedules) {
		var f fields
		f.text("/name", v.Name, maxScheduleName)
		f.zone("/time_zone", v.TimeZone)
		rotation := f.rotation("/rotation", rotationOf(v.Rotation))
		upper := f.upperLayers(upperLayersOf(v.UpperLayers))
		c.fields.under(at("schedules", i), f)
		merge(c, schedules, c.schedules, scheduleKey{v.Team, v.Name}, at("schedules", i)+"/name", func(w *store.Schedule) {
			w.Name, w.TimeZone, w.Rotation, w.UpperLayers = v.Name, v.TimeZone, rotation, upper
		})
	}
	policies := map[string]bool{}
	for i, v := range items(in.EscalationPolicies) {
		var f fields
		f.text("/name", v.Name, maxPolicyName)
		f.policyLimits(v.RepeatCount, v.AckTimeoutMinutes)
		f.steps(stepsOf(v.Steps))
		c.fields.under(at("escalation_policies", i), f)
		merge(c, policies, c.policies, v.Name, at("escalation_policies", i)+"/name", func(w *store.Policy) { w.Name = v.Name })
	}
	services := map[string]bool{}
	for i, v := range items(in.Services) {
		var f fields
		f.text("/name", v.Name, maxServiceName)
		f.tier("/tier", v.Tier)
		f.link("/runbook_url", v.RunbookUrl)
		c.fields.under(at("services", i), f)
		merge(c, services, c.services, v.Name, at("services", i)+"/name", func(w *store.Service) { w.Name = v.Name })
	}
	sources := map[string]bool{}
	for i, v := range items(in.Integrations) {
		var f fields
		f.text("/name", v.Name, maxIntegrationName)
		f.sourceType("/source_type", v.SourceType)
		if present := c.sources[v.Name]; present.ID != "" && present.SourceType != v.SourceType {
			f.add("/source_type", "is "+present.SourceType+" on the server and cannot be changed. Create another integration")
		}
		if err := f.optionalMapping("/mapping_expression", v.MappingExpression); err != nil {
			return err
		}
		if _, err := f.rules("/routes", routesOf(v.Routes)); err != nil {
			return err
		}
		c.fields.under(at("integrations", i), f)
		merge(c, sources, c.sources, v.Name, at("integrations", i)+"/name", func(w *store.Source) { w.Name, w.SourceType = v.Name, v.SourceType })
	}
	return nil
}

// rotationOf returns a rotation without its participants, which are not
// known by their IDs yet. Only their number counts.
func rotationOf(r gen.ConfigurationRotation) gen.Rotation {
	return gen.Rotation{
		Type: gen.RotationType(r.Type), HandoverTime: r.HandoverTime, StartDate: r.StartDate,
		HandoverWeekday: (*gen.RotationHandoverWeekday)(r.HandoverWeekday), Participants: make([]uuid.UUID, len(r.Participants)),
		Interval: r.Interval, TimeWindows: r.TimeWindows,
	}
}

// routesOf returns routes without the IDs of their policies.
func routesOf(routes *[]gen.ConfigurationRoute) *[]gen.Route {
	list := make([]gen.Route, len(items(routes)))
	for i, route := range items(routes) {
		list[i].Condition = route.Condition
	}
	return &list
}

func upperLayersOf(layers *[]gen.ConfigurationRotation) *[]gen.Rotation {
	if layers == nil {
		return nil
	}
	rotations := make([]gen.Rotation, len(*layers))
	for i, r := range *layers {
		rotations[i] = rotationOf(r)
	}
	return &rotations
}

// participants calls each with every person of a schedule and the pointer
// to the name, layer by layer. Layer number 0 is the rotation.
func participants(schedule string, v gen.ConfigurationSchedule, each func(pointer, person string, layer, position int)) {
	for i, r := range append([]gen.ConfigurationRotation{v.Rotation}, items(v.UpperLayers)...) {
		pointer := schedule + "/rotation"
		if i > 0 {
			pointer = fmt.Sprintf("%s/upper_layers/%d", schedule, i-1)
		}
		for j, person := range r.Participants {
			each(fmt.Sprintf("%s/participants/%d", pointer, j), person, i, j)
		}
	}
}

// stepsOf returns steps without the IDs of their targets.
func stepsOf(steps []gen.ConfigurationStep) []gen.EscalationStep {
	result := make([]gen.EscalationStep, len(steps))
	for i, step := range steps {
		kind, _, _ := targetOf(step.Target)
		result[i] = gen.EscalationStep{WaitMinutes: step.WaitMinutes, TargetType: gen.EscalationStepTargetType(kind)}
	}
	return result
}

// targetOf returns whom a step pages. It is not ok unless there is one.
func targetOf(t gen.ConfigurationTarget) (kind escalation.TargetKind, name string, ok bool) {
	kind = escalation.User // for the other checks, if there is no target
	count := 0
	for _, member := range []struct {
		kind escalation.TargetKind
		name *string
	}{{escalation.Schedule, t.Schedule}, {escalation.User, t.User}, {escalation.Team, t.Team}, {escalation.ChatChannel, t.ChatChannel}} {
		if member.name != nil {
			kind, name = member.kind, *member.name
			count++
		}
	}
	return kind, name, count == 1
}

// The kinds of objects that a configuration refers to, next to the targets
// of a step.
const (
	aService escalation.TargetKind = "service"
	aPolicy  escalation.TargetKind = "escalation_policy"
)

// find returns the ID of the object that a reference means. It is empty for
// one that has not been created yet. If there is no such object, or more than
// one, mistake says so. Team is that of the policy that refers to a schedule.
func (c *configurator) find(kind escalation.TargetKind, name, team string) (id, mistake string) {
	found := false
	switch kind {
	case escalation.User:
		var v store.User
		if v, found = c.users[strings.ToLower(name)]; !found {
			return "", fmt.Sprintf("no user has the email address %.100q", name)
		}
		return v.ID, ""
	case escalation.Team:
		var v store.Team
		v, found = c.teams[name]
		id = v.ID
	case aService:
		var v store.Service
		v, found = c.services[name]
		id = v.ID
	case aPolicy:
		var v store.Policy
		v, found = c.policies[name]
		id = v.ID
	case escalation.Schedule:
		if v, own := c.schedules[scheduleKey{team, name}]; own {
			return v.ID, ""
		}
		for key, v := range c.schedules {
			if key.name != name {
				continue
			}
			if found {
				return "", fmt.Sprintf("several teams have a schedule with the name %.100q, but the team of the policy has none", name)
			}
			id, found = v.ID, true
		}
	case escalation.ChatChannel:
		for _, v := range c.channels {
			if v.Title != name {
				continue
			}
			if found {
				return "", fmt.Sprintf("several chat channels have the title %.100q", name)
			}
			id, found = v.ID, true
		}
		if !found {
			return "", fmt.Sprintf("no chat channel has the title %.100q", name)
		}
	}
	if !found {
		return "", fmt.Sprintf("no %s has the name %.100q", strings.ReplaceAll(string(kind), "_", " "), name)
	}
	return id, ""
}

func (c *configurator) reference(pointer string, kind escalation.TargetKind, name, team string) {
	if _, mistake := c.find(kind, name, team); mistake != "" {
		c.fields.add(pointer, mistake)
	}
}

func (c *configurator) checkReferences(in gen.Configuration) {
	for i, v := range items(in.Teams) {
		if v.SharedChatChannel != nil {
			c.reference(at("teams", i)+"/shared_chat_channel", escalation.ChatChannel, *v.SharedChatChannel, "")
		}
		seen := map[string]bool{}
		for j, member := range v.Members {
			pointer := fmt.Sprintf("%s/members/%d/user", at("teams", i), j)
			if seen[strings.ToLower(member.User)] {
				c.fields.add(pointer, "is in the team twice")
			}
			seen[strings.ToLower(member.User)] = true
			c.reference(pointer, escalation.User, member.User, "")
		}
	}
	for i, v := range items(in.Schedules) {
		c.reference(at("schedules", i)+"/team", escalation.Team, v.Team, "")
		participants(at("schedules", i), v, func(pointer, person string, _, _ int) { c.reference(pointer, escalation.User, person, "") })
	}
	for i, v := range items(in.EscalationPolicies) {
		c.reference(at("escalation_policies", i)+"/team", escalation.Team, v.Team, "")
		for j, step := range v.Steps {
			pointer := fmt.Sprintf("%s/steps/%d/target", at("escalation_policies", i), j)
			if kind, name, ok := targetOf(step.Target); ok {
				c.reference(pointer+"/"+string(kind), kind, name, v.Team)
			} else {
				c.fields.add(pointer, "must have exactly one of schedule, user, team and chat_channel")
			}
		}
	}
	for i, v := range items(in.Services) {
		c.reference(at("services", i)+"/team", escalation.Team, v.Team, "")
	}
	for i, v := range items(in.Integrations) {
		c.reference(at("integrations", i)+"/service", aService, v.Service, "")
		c.reference(at("integrations", i)+"/escalation_policy", aPolicy, v.EscalationPolicy, "")
		for j, route := range items(v.Routes) {
			c.reference(fmt.Sprintf("%s/routes/%d/escalation_policy", at("integrations", i), j), aPolicy, route.EscalationPolicy, "")
		}
	}
}

// id returns the ID of an object that a checked configuration refers to.
func (c *configurator) id(kind escalation.TargetKind, name, team string) string {
	id, _ := c.find(kind, name, team)
	return id
}

// attribute is one field of an object, in words.
type attribute struct{ field, value string }

// kind says how one type of objects is stored and described.
type kind[T any] struct {
	name     gen.ConfigurationObjectType
	create   func(ctx context.Context, organizationID string, v T, now time.Time) (T, error)
	update   func(ctx context.Context, organizationID, id string, now time.Time, change func(*T)) (T, error)
	id       func(T) string
	describe func(T) []attribute
}

// put creates an object, or changes the one with the ID, and notes what it
// has done. Edit sets every field that a configuration has.
func put[T any](c *configurator, k kind[T], id, label string, edit func(*T)) (T, error) {
	o := gen.ConfigurationObject{Type: k.name, Name: label, Action: gen.Created, Changes: []gen.ConfigurationFieldChange{}}
	var before, after T
	var err error
	if id == "" {
		edit(&after)
		after, err = k.create(c.ctx, c.organization, after, c.now)
	} else {
		after, err = k.update(c.ctx, c.organization, id, c.now, func(v *T) { before = *v; edit(v) })
	}
	if err != nil {
		return after, err
	}
	c.names[k.id(after)], c.handled[k.id(after)] = label, true
	if id != "" {
		o.Action = gen.Unchanged
		old := k.describe(before)
		for i, now := range k.describe(after) {
			if now != old[i] {
				o.Action = gen.Updated
				o.Changes = append(o.Changes, gen.ConfigurationFieldChange{Field: now.field, Before: old[i].value, After: now.value})
			}
		}
	}
	c.result.Objects = append(c.result.Objects, o)
	c.note(o, k.id(after))
	return after, nil
}

// changedObject is what the audit record says about an object: neither its
// name, which can be an email address, nor its content.
type changedObject struct {
	Type   gen.ConfigurationObjectType   `json:"type"`
	ID     string                        `json:"id"`
	Action gen.ConfigurationObjectAction `json:"action"`
}

func (c *configurator) note(o gen.ConfigurationObject, id string) {
	if o.Action != gen.Unchanged {
		c.changed = append(c.changed, changedObject{o.Type, id, o.Action})
	}
}

// text returns an optional text, which is empty if it is left out.
func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (c *configurator) write(in gen.Configuration) error {
	for _, write := range []func(gen.Configuration) error{
		c.writeUsers, c.writeChannels, c.writeTeams, c.writeSchedules, c.writePolicies, c.writeServices, c.writeSources,
	} {
		if err := write(in); err != nil {
			return err
		}
	}
	return nil
}

func (c *configurator) writeUsers(in gen.Configuration) error {
	k := kind[store.User]{gen.ConfigurationObjectTypeUser, c.tx.CreateUser, c.tx.UpdateUser, func(v store.User) string { return v.ID }, func(v store.User) []attribute {
		return []attribute{{"name", v.Name}, {"role", v.Role}, {"time_zone", v.TimeZone}}
	}}
	for _, v := range items(in.Users) {
		email := strings.ToLower(v.Email)
		row, err := put(c, k, c.users[email].ID, email, func(w *store.User) {
			w.Email, w.Name, w.Role, w.TimeZone = email, v.Name, string(v.Role), v.TimeZone
		})
		if err != nil {
			return err
		}
		c.users[email] = row
	}
	return nil
}

func (c *configurator) writeChannels(in gen.Configuration) error {
	rename := func(ctx context.Context, organizationID, id string, now time.Time, change func(*store.ChatChannel)) (store.ChatChannel, error) {
		v, err := c.tx.ChatChannel(ctx, organizationID, id)
		if err != nil {
			return v, err
		}
		title := v.Title
		if change(&v); v.Title == title {
			return v, nil
		}
		return c.tx.RenameChatChannel(ctx, organizationID, id, v.Title, now)
	}
	k := kind[store.ChatChannel]{gen.ConfigurationObjectTypeChatChannel, c.tx.CreateChatChannel, rename, func(v store.ChatChannel) string { return v.ID }, func(v store.ChatChannel) []attribute {
		return []attribute{{"title", v.Title}}
	}}
	for _, v := range items(in.ChatChannels) {
		row, err := put(c, k, c.channels[v.ChatId].ID, v.Title, func(w *store.ChatChannel) {
			w.Provider, w.ChatID, w.Title = string(v.Provider), v.ChatId, v.Title
		})
		if err != nil {
			return err
		}
		c.channels[v.ChatId] = row
	}
	return nil
}

func (c *configurator) writeTeams(in gen.Configuration) error {
	var channel func(*store.Team)
	create := func(ctx context.Context, organizationID string, v store.Team, now time.Time) (store.Team, error) {
		created, err := c.tx.CreateTeam(ctx, organizationID, v.Name, now)
		if err != nil {
			return created, err
		}
		return c.tx.UpdateTeam(ctx, organizationID, created.ID, now, channel)
	}
	k := kind[store.Team]{gen.ConfigurationObjectTypeTeam, create, c.tx.UpdateTeam, func(v store.Team) string { return v.ID }, func(v store.Team) []attribute {
		hours := ""
		if v.Hours != nil {
			hours = describeWindows(v.Hours.Windows) + " " + v.Hours.TimeZone
		}
		return []attribute{{"shared_chat_channel", c.names[v.SharedChannel]}, {"working_hours", hours}}
	}}
	for _, v := range items(in.Teams) {
		channel = func(w *store.Team) {
			w.Name, w.SharedChannel, w.Hours = v.Name, "", nil
			if v.WorkingHours != nil {
				var f fields // checked before
				w.Hours = f.workingHours("", *v.WorkingHours)
			}
			if v.SharedChatChannel != nil {
				w.SharedChannel = c.id(escalation.ChatChannel, *v.SharedChatChannel, "")
			}
		}
		row, err := put(c, k, c.teams[v.Name].ID, v.Name, channel)
		if err != nil {
			return err
		}
		c.teams[v.Name] = row
		if err := c.writeMembers(row.ID, v.Members, &c.result.Objects[len(c.result.Objects)-1]); err != nil {
			return err
		}
	}
	return nil
}

// writeMembers makes the list the members of a team, and adds the change to
// what is noted about the team.
func (c *configurator) writeMembers(teamID string, members []gen.ConfigurationMember, team *gen.ConfigurationObject) error {
	present, err := c.tx.TeamMembers(c.ctx, c.organization, teamID, "", everything)
	if err != nil {
		return err
	}
	before, after := map[string]string{}, map[string]string{}
	for _, m := range present {
		before[m.UserID] = m.Role
	}
	for _, m := range members {
		id := c.id(escalation.User, m.User, "")
		if after[id] = string(m.Role); before[id] == after[id] {
			continue
		}
		if _, err := c.tx.PutTeamMember(c.ctx, c.organization, teamID, id, string(m.Role), c.now); err != nil {
			return err
		}
	}
	for id := range before {
		if after[id] != "" {
			continue
		}
		if err := c.tx.DeleteTeamMember(c.ctx, c.organization, teamID, id); err != nil {
			return err
		}
	}
	if team.Action == gen.Created || maps.Equal(before, after) {
		return nil
	}
	list := func(members map[string]string) string {
		var words []string
		for id, role := range members {
			words = append(words, c.names[id]+" ("+role+")")
		}
		slices.Sort(words)
		return strings.Join(words, ", ")
	}
	if team.Action != gen.Updated {
		team.Action = gen.Updated
		c.note(*team, teamID)
	}
	team.Changes = append(team.Changes, gen.ConfigurationFieldChange{Field: "members", Before: list(before), After: list(after)})
	return nil
}

// describeLayer returns the fields of a rotation.
func (c *configurator) describeLayer(l schedule.Layer) []attribute {
	people := make([]string, len(l.Participants))
	for i, id := range l.Participants {
		people[i] = c.names[id]
	}
	day := ""
	if l.Frequency == schedule.Weekly {
		day = string(weekday(l.StartsOn))
	}
	return []attribute{
		{"type", string(l.Frequency)},
		{"interval", strconv.Itoa(l.Interval)},
		{"handover_time", l.HandoverTime.String()},
		{"handover_weekday", day},
		{"start_date", l.StartsOn.String()},
		{"time_windows", describeWindows(l.Windows)},
		{"participants", strings.Join(people, ", ")},
	}
}

func describeWindows(windows []schedule.Window) string {
	words := make([]string, len(windows))
	for i, w := range windows {
		for _, day := range w.ByDay {
			words[i] += dayName(day) + " "
		}
		words[i] += w.Start.String() + "-" + w.End.String()
	}
	return strings.Join(words, ", ")
}

func (c *configurator) writeSchedules(in gen.Configuration) error {
	k := kind[store.Schedule]{gen.ConfigurationObjectTypeSchedule, c.tx.CreateSchedule, c.tx.UpdateSchedule, func(v store.Schedule) string { return v.ID }, func(v store.Schedule) []attribute {
		fields := []attribute{{"time_zone", v.TimeZone}}
		for _, a := range c.describeLayer(v.Rotation) {
			fields = append(fields, attribute{"rotation." + a.field, a.value})
		}
		layers := make([]string, len(v.UpperLayers))
		for i, l := range v.UpperLayers {
			var words []string
			for _, a := range c.describeLayer(l) {
				if a.value != "" {
					words = append(words, a.field+" "+a.value)
				}
			}
			layers[i] = strings.Join(words, "; ")
		}
		return append(fields, attribute{"upper_layers", strings.Join(layers, " | ")})
	}}
	for _, v := range items(in.Schedules) {
		key := scheduleKey{v.Team, v.Name}
		var f fields // checked before
		layers := append([]schedule.Layer{f.rotation("/rotation", rotationOf(v.Rotation))}, f.upperLayers(upperLayersOf(v.UpperLayers))...)
		participants("", v, func(_, person string, layer, position int) {
			layers[layer].Participants[position] = c.id(escalation.User, person, "")
		})
		row, err := put(c, k, c.schedules[key].ID, key.String(), func(w *store.Schedule) {
			w.TeamID, w.Name, w.TimeZone, w.Rotation = c.id(escalation.Team, v.Team, ""), v.Name, v.TimeZone, layers[0]
			if w.UpperLayers = nil; len(layers) > 1 {
				w.UpperLayers = layers[1:]
			}
		})
		if err != nil {
			return err
		}
		c.schedules[key] = row
	}
	return nil
}

func (c *configurator) writePolicies(in gen.Configuration) error {
	k := kind[store.Policy]{gen.ConfigurationObjectTypeEscalationPolicy, c.tx.CreatePolicy, c.tx.UpdatePolicy, func(v store.Policy) string { return v.ID }, func(v store.Policy) []attribute {
		steps := make([]string, len(v.Steps))
		for i, step := range v.Steps {
			steps[i] = fmt.Sprintf("%s %s, wait %d min", strings.ReplaceAll(string(step.Kind), "_", " "), c.names[step.TargetID], int(step.Wait/time.Minute))
		}
		return []attribute{
			{"team", c.names[v.TeamID]},
			{"repeat_count", strconv.Itoa(v.Repeat)},
			{"ack_timeout_minutes", strconv.Itoa(int(v.AckTimeout / time.Minute))},
			{"steps", strings.Join(steps, "; ")},
		}
	}}
	for _, v := range items(in.EscalationPolicies) {
		row, err := put(c, k, c.policies[v.Name].ID, v.Name, func(w *store.Policy) {
			w.TeamID, w.Name, w.Repeat, w.AckTimeout, w.Steps = c.id(escalation.Team, v.Team, ""), v.Name, 0, store.DefaultAckTimeout, nil
			setPolicy(w, v.RepeatCount, v.AckTimeoutMinutes, nil)
			for _, step := range v.Steps {
				kind, name, _ := targetOf(step.Target)
				w.Steps = append(w.Steps, escalation.Step{Kind: kind, TargetID: c.id(kind, name, v.Team), Wait: time.Duration(step.WaitMinutes) * time.Minute})
			}
		})
		if err != nil {
			return err
		}
		c.policies[v.Name] = row
	}
	return nil
}

func (c *configurator) writeServices(in gen.Configuration) error {
	k := kind[store.Service]{gen.ConfigurationObjectTypeService, c.tx.CreateService, c.tx.UpdateService, func(v store.Service) string { return v.ID }, func(v store.Service) []attribute {
		return []attribute{{"team", c.names[v.TeamID]}, {"tier", v.Tier}, {"runbook_url", v.RunbookURL}}
	}}
	for _, v := range items(in.Services) {
		row, err := put(c, k, c.services[v.Name].ID, v.Name, func(w *store.Service) {
			w.TeamID, w.Name, w.Tier, w.RunbookURL = c.id(escalation.Team, v.Team, ""), v.Name, text(v.Tier), text(v.RunbookUrl)
		})
		if err != nil {
			return err
		}
		c.services[v.Name] = row
	}
	return nil
}

func (c *configurator) writeSources(in gen.Configuration) error {
	k := kind[store.Source]{gen.ConfigurationObjectTypeIntegration, c.tx.CreateSource, c.tx.UpdateSource, func(v store.Source) string { return v.ID }, func(v store.Source) []attribute {
		routes := make([]string, len(v.Rules))
		for i, rule := range v.Rules {
			routes[i] = rule.Condition + " to " + c.names[rule.PolicyID]
		}
		return []attribute{
			{"service", c.names[v.ServiceID]},
			{"escalation_policy", c.names[v.PolicyID]},
			{"routes", strings.Join(routes, "; ")},
			{"mapping_expression", v.MappingExpression},
		}
	}}
	for _, v := range items(in.Integrations) {
		id := c.sources[v.Name].ID
		row, err := put(c, k, id, v.Name, func(w *store.Source) {
			w.ServiceID, w.PolicyID = c.id(aService, v.Service, ""), c.id(aPolicy, v.EscalationPolicy, "")
			w.Name, w.SourceType, w.MappingExpression, w.Rules = v.Name, v.SourceType, text(v.MappingExpression), nil
			for _, route := range items(v.Routes) {
				w.Rules = append(w.Rules, routing.Rule{Condition: route.Condition, PolicyID: c.id(aPolicy, route.EscalationPolicy, "")})
			}
		})
		if err != nil {
			return err
		}
		c.sources[v.Name] = row
		if id != "" || c.preview {
			continue
		}
		raw, _, err := c.tx.CreateToken(c.ctx, c.organization, row.ID, c.now, nil)
		if err != nil {
			return err
		}
		c.result.Tokens = append(c.result.Tokens, gen.ConfigurationToken{
			IntegrationId: uuid.MustParse(row.ID), Integration: row.Name, SourceType: row.SourceType, Token: raw,
		})
	}
	return nil
}

// keepOthers lists what the server has and the configuration does not. The
// integration that the server makes for itself is not worth a word.
func (c *configurator) keepOthers() {
	c.handled[store.Default.ID] = true
	others(c, gen.ConfigurationObjectTypeUser, c.users, func(v store.User) string { return v.ID })
	others(c, gen.ConfigurationObjectTypeChatChannel, c.channels, func(v store.ChatChannel) string { return v.ID })
	others(c, gen.ConfigurationObjectTypeTeam, c.teams, func(v store.Team) string { return v.ID })
	others(c, gen.ConfigurationObjectTypeSchedule, c.schedules, func(v store.Schedule) string { return v.ID })
	others(c, gen.ConfigurationObjectTypeEscalationPolicy, c.policies, func(v store.Policy) string { return v.ID })
	others(c, gen.ConfigurationObjectTypeService, c.services, func(v store.Service) string { return v.ID })
	others(c, gen.ConfigurationObjectTypeIntegration, c.sources, func(v store.Source) string { return v.ID })
}

func others[K comparable, T any](c *configurator, name gen.ConfigurationObjectType, objects map[K]T, id func(T) string) {
	var kept []gen.ConfigurationObject
	for _, v := range objects {
		if !c.handled[id(v)] {
			kept = append(kept, gen.ConfigurationObject{Type: name, Name: c.names[id(v)], Action: gen.Kept, Changes: []gen.ConfigurationFieldChange{}})
		}
	}
	slices.SortFunc(kept, func(a, b gen.ConfigurationObject) int { return cmp.Compare(a.Name, b.Name) })
	c.result.Objects = append(c.result.Objects, kept...)
}

// warn names the people whom the configuration puts on call and who cannot
// be paged, each once.
func (c *configurator) warn(in gen.Configuration) error {
	var people []string
	pointers := map[string]string{}
	add := func(pointer, id string) {
		if _, found := pointers[id]; !found {
			pointers[id] = pointer
			people = append(people, id)
		}
	}
	for i, v := range items(in.Schedules) {
		participants(at("schedules", i), v, func(pointer, person string, _, _ int) { add(pointer, c.id(escalation.User, person, "")) })
	}
	for i, v := range items(in.EscalationPolicies) {
		for j, step := range v.Steps {
			kind, name, _ := targetOf(step.Target)
			pointer, id := fmt.Sprintf("%s/steps/%d/target/%s", at("escalation_policies", i), j, kind), c.id(kind, name, v.Team)
			switch kind {
			case escalation.User:
				add(pointer, id)
			case escalation.Team:
				members, err := c.tx.TeamMembers(c.ctx, c.organization, id, "", everything)
				if err != nil {
					return err
				}
				for _, m := range members {
					add(pointer, m.UserID)
				}
			}
		}
	}
	reachable, err := c.tx.CanBePaged(c.ctx, c.organization, people)
	if err != nil {
		return err
	}
	for _, id := range people {
		if slices.Contains(reachable, id) {
			continue
		}
		email := c.names[id]
		c.result.Warnings = append(c.result.Warnings, gen.ConfigurationWarning{
			Code: string(gen.NoPagingChannel), Pointer: pointers[id],
			Detail: c.users[email].Name + " (" + email + ") is on call, but has no verified paging channel. Email does not count.",
		})
	}
	return nil
}
