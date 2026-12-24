// SPDX-License-Identifier: Apache-2.0

package convert

import (
	"encoding/json"
	"fmt"

	"github.com/sonphfs/excubitorhq/internal/importer/opsgenie"
)

// users converts users and their contacts (backlog task EXC-138).
func (c *converter) users() {
	for _, o := range c.objects("user", opsgenie.KindUserList, opsgenie.KindUser) {
		var src struct {
			Username string `json:"username"`
			FullName string `json:"fullName"`
			Role     struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"role"`
			TimeZone  string          `json:"timeZone"`
			Locale    string          `json:"locale"`
			Blocked   *bool           `json:"blocked"`
			Verified  *bool           `json:"verified"`
			Tags      []string        `json:"tags"`
			CreatedAt string          `json:"createdAt"`
			Contacts  json.RawMessage `json:"userContacts"`
		}
		err := o.into(&src)
		if err == nil && src.Username == "" {
			err = fmt.Errorf("has no user name")
		}
		if err != nil {
			c.skip(Skipped{Type: "user", ID: o.id, SourceFile: o.path, Reason: "The user " + err.Error() + "."})
			continue
		}

		u := User{
			ID:          o.id,
			LoginEmail:  src.Username,
			DisplayName: src.FullName,
			TimeZone:    src.TimeZone,
			Locale:      src.Locale,
			Blocked:     src.Blocked,
			Verified:    src.Verified,
			Tags:        src.Tags,
			Contacts:    c.contacts(o, src.Contacts),
		}
		if src.Role.Name != "" {
			u.AccountRole = &AccountRole{ID: optionalID(src.Role.ID), Name: src.Role.Name}
		}
		if src.CreatedAt != "" {
			created, ok := parseTime(src.CreatedAt)
			if !ok {
				c.skip(Skipped{Type: "other", ID: "createdAt", ParentID: o.id, SourceFile: o.path, Reason: "The creation time of the user is not a timestamp."})
			}
			u.CreatedAt = created
		}
		c.doc.Users = append(c.doc.Users, u)
	}
}

var channels = map[string]string{
	"email":  "email",
	"sms":    "sms",
	"voice":  "voice",
	"mobile": "mobile_push",
}

func (c *converter) contacts(o object, raw json.RawMessage) []Contact {
	contacts := []Contact{}
	entries, err := decode[[]json.RawMessage](raw)
	if err != nil {
		c.skip(Skipped{Type: "contact", ID: "all contacts", ParentID: o.id, SourceFile: o.path, Reason: "The contact list " + err.Error() + "."})
	}
	for i, entry := range entries {
		src, err := decode[struct {
			ID      string `json:"id"`
			Method  string `json:"contactMethod"`
			To      string `json:"to"`
			Enabled *bool  `json:"enabled"`
		}](entry)
		if err == nil && src.To == "" {
			err = fmt.Errorf("has no address")
		}
		if err != nil {
			c.skip(Skipped{Type: "contact", ID: orPosition(src.ID, i), ParentID: o.id, SourceFile: o.path, Reason: "The contact " + err.Error() + "."})
			continue
		}
		channel, ok := channels[src.Method]
		if !ok {
			channel = "other"
		}
		contacts = append(contacts, Contact{
			ID: src.ID, Channel: channel, SourceChannel: src.Method, Address: src.To, Enabled: src.Enabled,
		})
	}
	return contacts
}

// teams converts teams and their members (backlog task EXC-138). It runs
// after users, because a member must refer to a converted user.
func (c *converter) teams() {
	known := make(map[string]bool)
	for _, u := range c.doc.Users {
		known[u.ID] = true
	}
	for _, o := range c.objects("team", opsgenie.KindTeamList, opsgenie.KindTeam) {
		var src struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Members     json.RawMessage `json:"members"`
		}
		err := o.into(&src)
		if err == nil && src.Name == "" {
			err = fmt.Errorf("has no name")
		}
		if err != nil {
			c.skip(Skipped{Type: "team", ID: o.id, SourceFile: o.path, Reason: "The team " + err.Error() + "."})
			continue
		}
		c.doc.Teams = append(c.doc.Teams, Team{
			ID: o.id, Name: src.Name, Description: src.Description, Members: c.members(o, src.Members, known),
		})
	}
}

func (c *converter) members(o object, raw json.RawMessage, known map[string]bool) []TeamMember {
	members := []TeamMember{}
	entries, err := decode[[]json.RawMessage](raw)
	if err != nil {
		c.skip(Skipped{Type: "team_member", ID: "all members", ParentID: o.id, SourceFile: o.path, Reason: "The member list " + err.Error() + "."})
	}
	for i, entry := range entries {
		src, err := decode[struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
			Role string `json:"role"`
		}](entry)
		if err == nil && !known[src.User.ID] {
			err = fmt.Errorf("refers to a user that is not in the converted users")
		}
		if err != nil {
			c.skip(Skipped{Type: "team_member", ID: orPosition(src.User.ID, i), ParentID: o.id, SourceFile: o.path, Reason: "The member " + err.Error() + "."})
			continue
		}
		role := "other"
		switch src.Role {
		case "admin":
			role = "admin"
		case "user":
			role = "member"
		}
		members = append(members, TeamMember{UserID: src.User.ID, Role: role, SourceRole: src.Role})
	}
	return members
}
