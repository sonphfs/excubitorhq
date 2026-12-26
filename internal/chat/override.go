// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// A longer override goes through the API.
const (
	minOverride = 15 * time.Minute
	maxOverride = 24 * time.Hour
)

const maxNames = 20 // of schedules in an answer

var overrideTime = regexp.MustCompile(`^([1-9][0-9]{0,3})([mh])$`)

// override puts the person who writes on call from now on (docs/specs/chatops.md).
// Every user may do that, as through the API.
func (b *Bot) override(ctx context.Context, tx *store.Store, text string, user store.User, now time.Time) (answer string, err error) {
	all, err := tx.ScheduleNames(ctx, b.OrganizationID)
	if err != nil {
		return "", err
	}
	name, length, ok := readOverride(text)
	if !ok {
		return b.explainOverride(all), nil
	}
	var found []store.ScheduleName
	for _, s := range all {
		if strings.EqualFold(name, s.Name) || strings.EqualFold(name, s.Team+"/"+s.Name) {
			found = append(found, s)
		}
	}
	switch len(found) {
	case 0:
		return b.explainOverride(all), nil
	case 1:
	default:
		var choices []string
		for _, s := range found {
			choices = append(choices, cut(s.Team)+"/"+cut(s.Name))
		}
		return "More than one team has a schedule " + cut(found[0].Name) + ". Write " + strings.Join(choices, " or ") + ".", nil
	}
	o := store.Override{UserID: user.ID, Start: now.Truncate(time.Microsecond)} // as the database keeps it
	o.End = o.Start.Add(length)
	_, err = tx.CreateOverride(ctx, b.OrganizationID, found[0].ID, o, now)
	switch {
	case errors.Is(err, store.ErrOverlap):
		return "Another override of " + cut(found[0].Name) + " is in the way. Nothing was changed.", nil
	case errors.Is(err, store.ErrNotFound): // deleted a moment ago
		return b.explainOverride(all), nil
	case err != nil:
		return "", err
	}
	return "You are on call in " + cut(found[0].Name) + " until " + localTime(o.End, user) + ".", nil
}

// readOverride splits "<schedule> <time>". The name can have spaces.
func readOverride(text string) (name string, length time.Duration, ok bool) {
	words := strings.Fields(text)
	if len(words) < 2 {
		return "", 0, false
	}
	parts := overrideTime.FindStringSubmatch(words[len(words)-1])
	if parts == nil {
		return "", 0, false
	}
	n, _ := strconv.Atoi(parts[1]) // at most 4 digits
	length = time.Duration(n) * time.Minute
	if parts[2] == "h" {
		length = time.Duration(n) * time.Hour
	}
	return strings.Join(words[:len(words)-1], " "), length, length >= minOverride && length <= maxOverride
}

func (b *Bot) explainOverride(all []store.ScheduleName) string {
	if len(all) == 0 {
		return "There is no schedule yet."
	}
	var names []string
	for _, s := range all[:min(len(all), maxNames)] {
		names = append(names, cut(s.Name))
	}
	list := strings.Join(names, ", ")
	if len(all) > maxNames {
		list += " and " + strconv.Itoa(len(all)-maxNames) + " more"
	}
	return "Write the name of a schedule and a time from 15m to 24h, for example: " +
		b.platform.prefix + doOverride + " " + names[0] + " 2h. Schedules: " + list + "."
}

func cut(name string) string { return notify.Cut(name, notify.MaxName) }
