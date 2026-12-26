// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/sonphfs/excubitorhq/internal/auth"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// The answers are those of docs/specs/messages.md.
const (
	notLinked   = "Your Telegram account is not linked to an Excubitor user. Open a private chat with this bot, press Start and send your one-time code."
	buttonStale = "This button is no longer valid."
)

const tokenSize = 16

// Keyboard returns the rows of buttons that fit the state of an alert group.
func Keyboard(status string, buttons []store.Button) [][]notify.Button {
	switch status {
	case "firing":
		return [][]notify.Button{row(buttons, store.DoAcknowledge, store.DoChooseSnooze, store.DoResolve)}
	case "acknowledged", "snoozed":
		return [][]notify.Button{row(buttons, store.DoResolve)}
	default:
		return nil
	}
}

// Updated returns a message as it is after a change of its alert group, and
// the buttons that fit. An alert that fires again has a new message, so the
// old one has no buttons. The times are those of a zone.
func Updated(message notify.Content, state store.GroupDescription, buttons []store.Button, zone string) (notify.Content, [][]notify.Button) {
	person, since := notify.Cut(state.Person, notify.MaxName), schedule.Local(state.Since, zone)
	switch {
	case state.BySource:
		person = "the alert source"
	case person == "":
		person = "somebody"
	}
	message.Notes = nil // why somebody was paged matters no more
	message.More = slices.DeleteFunc(slices.Clone(message.More), func(f notify.Field) bool { return f.Name == "Escalation" })
	message.About = slices.Clone(message.About)
	for i := range message.About {
		switch message.About[i].Name {
		case "Started": // the reader may have moved to another time zone
			message.About[i].Value = schedule.Local(state.StartedAt, zone)
		case "Events":
			message.About[i].Value = strconv.FormatInt(state.Events, 10)
		}
	}

	keyboard := Keyboard(state.Status, buttons)
	switch state.Status {
	case "acknowledged":
		message.Head = "ACKNOWLEDGED by " + person + " at " + since
		if !state.Until.IsZero() {
			message.More = append(message.More, notify.Field{Value: "Returns to firing at " + schedule.Local(state.Until, zone) + " unless it is resolved."})
		}
	case "snoozed":
		message.Head = "SNOOZED by " + person + " until " + schedule.Local(state.Until, zone)
	case "resolved":
		message.Head = "RESOLVED by " + person + " at " + since
		message.About = append(message.About, notify.Field{Name: "Duration", Value: notify.Duration(state.Since.Sub(state.StartedAt))})
		message.Labels = nil
	default:
		message.Head, keyboard = "FIRING AGAIN since "+since+", see the new message", nil
	}
	return message, keyboard
}

// row picks the buttons with these actions, in this order.
func row(buttons []store.Button, actions ...store.Action) (all []notify.Button) {
	for _, action := range actions {
		var some []store.Button
		for _, b := range buttons {
			if b.Action == action {
				some = append(some, b)
			}
		}
		slices.SortFunc(some, func(a, b store.Button) int { return int(a.Snooze - b.Snooze) })
		for _, b := range some {
			all = append(all, notify.Button{Label: label(b), Data: base64.RawURLEncoding.EncodeToString(b.Token)})
		}
	}
	return all
}

func label(b store.Button) string {
	switch b.Action {
	case store.DoAcknowledge:
		return "Ack"
	case store.DoChooseSnooze:
		return "Snooze"
	case store.DoResolve:
		return "Resolve"
	case store.DoGoBack:
		return "Back"
	}
	if b.Snooze < time.Hour {
		return fmt.Sprintf("%d min", int(b.Snooze.Minutes()))
	}
	if b.Snooze == time.Hour {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", int(b.Snooze.Hours()))
}

// press acts on a button. Everybody in a chat can press it, so it first
// checks who that was.
func (b *Bot) press(ctx context.Context, tx *store.Store, p telegram.Press) (func(context.Context) error, error) {
	refuse := func(reason, groupID, text string) (func(context.Context) error, error) {
		b.Logger.Warn("a button press was refused", "reason", reason, "telegram_user_id", p.From, "alert_group_id", groupID)
		if b.Refused != nil {
			b.Refused(reason)
		}
		return func(ctx context.Context) error { return b.Telegram.Answer(ctx, p.ID, text, true) }, nil
	}

	token, err := base64.RawURLEncoding.Strict().DecodeString(p.Data)
	if err != nil || len(token) != tokenSize {
		return refuse("unknown_button", "", buttonStale)
	}
	button, err := tx.Button(ctx, b.OrganizationID, token)
	if errors.Is(err, store.ErrNotFound) {
		return refuse("unknown_button", "", buttonStale)
	}
	if err != nil {
		return nil, err
	}
	user, err := tx.UserOfChatAccount(ctx, b.OrganizationID, "telegram", accountID(p.From))
	if errors.Is(err, store.ErrNotFound) {
		return refuse("not_linked", button.AlertGroupID, notLinked)
	}
	if err != nil {
		return nil, err
	}
	involved, team, err := tx.Involved(ctx, b.OrganizationID, button.AlertGroupID, user.ID)
	if err != nil {
		return nil, err
	}
	if !auth.MayRespond(user.Role, involved) {
		text := "You do not have permission to act on this alert."
		if team != "" {
			text = "You do not have permission to act on alerts of team " + team + "."
		}
		return refuse("no_permission", button.AlertGroupID, text)
	}
	return b.act(ctx, tx, p, button, user)
}

func (b *Bot) act(ctx context.Context, tx *store.Store, p telegram.Press, button store.Button, user store.User) (func(context.Context) error, error) {
	now, groupID := b.Clock.Now(), button.AlertGroupID
	done, choosing, text := false, false, ""
	var err error
	switch button.Action {
	case store.DoAcknowledge:
		text = "Acknowledged."
		done, err = tx.Acknowledge(ctx, b.OrganizationID, groupID, user.ID, now)
	case store.DoSnooze:
		until := now.Add(button.Snooze)
		text = "Snoozed until " + localTime(until, user) + "."
		done, err = tx.Snooze(ctx, b.OrganizationID, groupID, user.ID, until, now)
	case store.DoResolve:
		text = "Resolved."
		done, err = tx.Resolve(ctx, b.OrganizationID, groupID, user.ID, now)
	case store.DoGoBack:
		done = true
	}
	if err != nil {
		return nil, err
	}
	state, err := tx.DescribeGroup(ctx, b.OrganizationID, groupID)
	if err != nil {
		return nil, err
	}
	if button.Action == store.DoChooseSnooze {
		choosing = state.Status == "firing"
		done = choosing
	}
	changed := done && button.Action != store.DoChooseSnooze && button.Action != store.DoGoBack
	if !done {
		text = whyNot(button.Action, state, user)
	}
	buttons, err := tx.Buttons(ctx, b.OrganizationID, groupID)
	if err != nil {
		return nil, err
	}
	keyboard := Keyboard(state.Status, buttons)
	if choosing {
		keyboard = [][]notify.Button{row(buttons, store.DoSnooze, store.DoGoBack)}
	}
	return func(ctx context.Context) error {
		err := b.Telegram.Answer(ctx, p.ID, text, false)
		if p.MessageID == 0 || changed {
			return err // too old to be changed, or the notifier changes it
		}
		return errors.Join(err, b.Telegram.SetButtons(ctx, p.ChatID, p.MessageID, keyboard))
	}, nil
}

// whyNot explains why the state of a group does not allow an action (E16 to
// E18, E20 and E22).
func whyNot(action store.Action, state store.GroupDescription, user store.User) string {
	person := state.Person
	if person == "" {
		person = "somebody"
	}
	switch {
	case state.Status == "firing": // since a moment ago
		return "The action failed and nothing was changed. Try again."
	case state.Status == "resolved":
		return "Already resolved at " + localTime(state.Since, user) + "."
	case action != store.DoAcknowledge:
		return "Snooze is only possible while the alert is firing."
	case state.Status == "snoozed":
		return "Snoozed by " + person + " until " + localTime(state.Until, user) + "."
	default:
		return "Already acknowledged by " + person + " at " + localTime(state.Since, user) + "."
	}
}

// localTime shows a time as the clock of the user does.
func localTime(at time.Time, user store.User) string {
	if zone, err := schedule.Zone(user.TimeZone); err == nil {
		at = at.In(zone)
	}
	return at.Format("2006-01-02 15:04 UTC-07:00")
}
