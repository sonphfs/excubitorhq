// SPDX-License-Identifier: Apache-2.0

package chat_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/apptest"
	"github.com/sonphfs/excubitorhq/internal/chat"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/store"
)

var org = store.Default.OrganizationID

// phone records what a press leads to.
type phone struct {
	*notifytest.Channel
	mu      sync.Mutex
	answer  string
	alert   bool
	buttons [][]notify.Button
	edited  string // chat and message
}

func (p *phone) Answer(_ context.Context, _, text string, alert bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.answer, p.alert = text, alert
	return nil
}

func (p *phone) SetButtons(_ context.Context, chatID, messageID int64, buttons [][]notify.Button) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.buttons, p.edited = buttons, fmt.Sprint(chatID, " ", messageID)
	return nil
}

func labels(buttons [][]notify.Button) string {
	var rows []string
	for _, row := range buttons {
		var names []string
		for _, b := range row {
			names = append(names, b.Label)
		}
		rows = append(rows, strings.Join(names, ", "))
	}
	return strings.Join(rows, " / ")
}

// scene is one replica with a policy that pages the Telegram accounts 5 and
// then 6, and an alert that has just paged 5.
type scene struct {
	*apptest.Cluster
	phone   *phone
	handle  func(context.Context, *store.Store, telegram.Update) (func(context.Context) error, error)
	refused []string
	buttons map[string]string // data by label
	users   []string
	seen    int    // edits
	rest    string // of the last edit, below its first line
}

func newScene(t *testing.T) *scene {
	t.Helper()
	s := &scene{Cluster: apptest.New(t, 1), buttons: map[string]string{}}
	s.phone = &phone{Channel: notifytest.New(s.Clock)}
	s.handle = chat.ForTelegram(chat.Bot{
		OrganizationID: org, Clock: s.Clock, Logger: slog.New(slog.NewTextHandler(t.Output(), nil)),
		Refused: func(reason string) { s.refused = append(s.refused, reason) },
	}, s.phone)
	s.users = s.Escalate(t, 0, "5", "6")
	s.Alert(t, "Disk is full")
	for range 3 {
		s.Tick(t, time.Second)
	}
	sent := s.Replicas[0].Channel.Sent()
	if len(sent) != 1 || labels(sent[0].Buttons) != "Ack, Snooze, Resolve" {
		t.Fatalf("sent %+v", sent)
	}
	s.learn(sent[0].Buttons)
	return s
}

func (s *scene) learn(buttons [][]notify.Button) {
	for _, row := range buttons {
		for _, b := range row {
			s.buttons[b.Label] = b.Data
		}
	}
}

// press returns the answer, and the buttons of the message after it. These
// are "same" if the press did not touch the message.
func (s *scene) press(t *testing.T, from int64, label string) (answer, buttons string) {
	t.Helper()
	data, ok := s.buttons[label]
	if !ok {
		data = label
	}
	s.phone.answer, s.phone.edited = "", ""
	after, err := s.handle(t.Context(), s.Store, telegram.Update{Press: &telegram.Press{ID: "1", From: from, Data: data, ChatID: 77, MessageID: 8}})
	if err != nil {
		t.Fatal(err)
	}
	if err := after(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.phone.edited == "" {
		return s.phone.answer, "same"
	}
	if s.phone.edited != "77 8" {
		t.Errorf("edited %s", s.phone.edited)
	}
	s.learn(s.phone.buttons)
	return s.phone.answer, labels(s.phone.buttons)
}

func (s *scene) want(t *testing.T, from int64, label, answer, buttons string) {
	t.Helper()
	if gotAnswer, got := s.press(t, from, label); gotAnswer != answer || got != buttons {
		t.Errorf("%d presses %s: %q and buttons %q, want %q and %q", from, label, gotAnswer, got, answer, buttons)
	}
}

func (s *scene) state(t *testing.T) store.GroupState {
	t.Helper()
	token, err := base64.RawURLEncoding.DecodeString(s.buttons["Ack"])
	if err != nil {
		t.Fatal(err)
	}
	button, err := s.Store.Button(t.Context(), org, token)
	if err != nil {
		t.Fatal(err)
	}
	state, err := s.Store.GroupState(t.Context(), org, button.AlertGroupID)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// link adds a user with a Telegram account.
func (s *scene) link(t *testing.T, name, role string, account int64) string {
	t.Helper()
	u, err := s.Store.CreateUser(t.Context(), org, store.User{Email: name, Name: name, Role: role, TimeZone: "Asia/Ho_Chi_Minh"}, apptest.Start)
	if err != nil {
		t.Fatal(err)
	}
	code, err := s.Store.CreateLinkCode(t.Context(), org, u.ID, "telegram", apptest.Start, s.Clock.Now().Add(time.Hour))
	if err == nil {
		_, err = s.Store.LinkChatAccount(t.Context(), org, code, store.ChatAccount{Provider: "telegram", ID: fmt.Sprint(account)}, s.Clock.Now())
	}
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

const (
	notLinked = "Your Telegram account is not linked to an Excubitor user. Open a private chat with this bot, press Start and send your one-time code."
	noRight   = "You do not have permission to act on alerts of team Core."
	stale     = "This button is no longer valid."
)

// AC-N9-04, AC-N9-07 and E23: these presses change nothing.
//
// AC-B6-04.
func TestPressesThatAreRefused(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	s.link(t, "eve", "user", 7)
	for _, label := range []string{"Ack", "Snooze", "Resolve"} {
		s.want(t, 8, label, notLinked, "same")
		s.want(t, 7, label, noRight, "same")
		s.want(t, 6, label, noRight, "same") // is paged later
	}
	unknown := base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	for _, data := range []string{unknown, unknown + "AAAA", s.buttons["Ack"] + "=", "", "ack", strings.Repeat("A", 4096)} {
		s.want(t, 5, data, stale, "same")
	}
	if !s.phone.alert {
		t.Error("a refusal disappears by itself")
	}
	if len(s.refused) != 15 {
		t.Errorf("%d refusals counted, want 15: %q", len(s.refused), s.refused)
	}
	if got := s.state(t).Status; got != "firing" {
		t.Errorf("the group is %s", got)
	}

	// The next step comes as if nobody had pressed, and gives its person the
	// right to act.
	s.Tick(t, time.Minute)
	s.Tick(t, time.Second)
	if n := len(s.Replicas[0].Channel.Sent()); n != 2 {
		t.Fatalf("%d pages, want 2", n)
	}
	s.want(t, 6, "Ack", "Acknowledged.", "same")
	if got := s.state(t); got.AcknowledgedBy != s.users[1] {
		t.Errorf("the group is %+v", got)
	}
}

// AC-N9-05 and AC-N9-06, E14, E16, E18, E20 to E22.
func TestAnAlertFromAckToResolve(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	s.want(t, 5, "Ack", "Acknowledged.", "same")
	if s.phone.alert {
		t.Error("the answer has to be closed")
	}
	if got := s.state(t); got.Status != "acknowledged" || got.AcknowledgedBy != s.users[0] {
		t.Errorf("the group is %+v", got)
	}
	s.Tick(t, 5*time.Minute)
	s.Tick(t, time.Second)
	if n := len(s.Replicas[0].Channel.Sent()); n != 1 {
		t.Errorf("%d pages, want 1: somebody has acknowledged", n)
	}

	member := s.link(t, "dan", "user", 9)
	s.want(t, 9, "Ack", noRight, "same")
	teams, err := s.Store.Teams(t.Context(), org, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.PutTeamMember(t.Context(), org, teams[0].ID, member, "member", s.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	s.want(t, 9, "Ack", "Already acknowledged by 5 at 2027-01-04 16:00 UTC+07:00.", "Resolve")
	s.want(t, 9, "Snooze", "Snooze is only possible while the alert is firing.", "Resolve")

	if err := s.Store.UnlinkChatAccount(t.Context(), org, "telegram", "5", s.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	s.want(t, 5, "Resolve", notLinked, "same")
	s.link(t, "root", "admin", 10)
	s.want(t, 10, "Resolve", "Resolved.", "same")
	s.want(t, 9, "Resolve", "Already resolved at 2027-01-04 16:05 UTC+07:00.", "")
	s.want(t, 9, "Ack", "Already resolved at 2027-01-04 16:05 UTC+07:00.", "")
}

// E17 and E19.
func TestASnooze(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	s.want(t, 5, "Snooze", "", "30 min, 1 hour, 4 hours, Back")
	s.want(t, 5, "Back", "", "Ack, Snooze, Resolve")
	if got := s.state(t).Status; got != "firing" {
		t.Errorf("looking at the durations made the group %s", got)
	}
	s.want(t, 5, "1 hour", "Snoozed until 2027-01-04 10:00 UTC+00:00.", "same")
	s.want(t, 5, "Ack", "Snoozed by 5 until 2027-01-04 10:00 UTC+00:00.", "Resolve")
	s.want(t, 5, "Back", "", "Resolve")
	if got := s.state(t); got.Status != "snoozed" || !got.SnoozedUntil.Equal(s.Clock.Now().Add(time.Hour)) {
		t.Errorf("the group is %+v", got)
	}
}

// E36: Telegram delivers a press again. The second one finds the new state and
// moves nothing, least of all the end of a snooze.
func TestAPressThatArrivesTwice(t *testing.T) {
	t.Parallel()
	for _, label := range []string{"Ack", "1 hour", "Resolve"} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			s := newScene(t)
			if label == "1 hour" {
				s.press(t, 5, "Snooze")
			}
			first, _ := s.press(t, 5, label)
			after := s.state(t)
			if after.Status == "firing" {
				t.Fatalf("the first press did nothing: %q", first)
			}
			s.Clock.Advance(time.Second)
			second, _ := s.press(t, 5, label)
			if got := s.state(t); !reflect.DeepEqual(got, after) {
				t.Errorf("the group was %+v, and is %+v", after, got)
			}
			if second == first {
				t.Errorf("both presses are told %q", second)
			}
		})
	}
}

// edits returns "<chat> <message>: <first line> [<buttons>]" of the changes
// since the last call, in the order of the chats.
func (s *scene) edits(t *testing.T) string {
	t.Helper()
	s.Tick(t, time.Second)
	all := s.Replicas[0].Channel.Edits()
	var got []string
	for _, e := range all[s.seen:] {
		line, rest, _ := strings.Cut(e.Content.Text(), "\n")
		s.rest = rest
		if !strings.HasPrefix(rest, "Disk is full\n\n") {
			t.Errorf("the rest of the message has changed: %s", rest)
		}
		got = append(got, fmt.Sprintf("%s %s: %s [%s]", e.Recipient, e.Replaces, line, labels(e.Buttons)))
	}
	s.seen = len(all)
	slices.Sort(got)
	return strings.Join(got, "\n")
}

func (s *scene) wantEdits(t *testing.T, want ...string) {
	t.Helper()
	if got := s.edits(t); got != strings.Join(want, "\n") {
		t.Errorf("edits:\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

// AC-N9-06: no message keeps buttons that do not work, wherever it is.
func TestMessagesFollowTheirAlert(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	s.wantEdits(t)
	s.Tick(t, time.Minute) // pages 6
	s.Tick(t, time.Second)
	s.press(t, 5, "Ack") // at 9:01:05
	s.wantEdits(t,
		"5 1: ACKNOWLEDGED by 5 at 2027-01-04 09:01:05 UTC [Resolve]",
		"6 2: ACKNOWLEDGED by 5 at 2027-01-04 09:01:05 UTC [Resolve]")
	s.wantEdits(t)

	s.Tick(t, 30*time.Minute) // the acknowledgement expires, and 5 is paged again
	s.Tick(t, time.Second)
	s.wantEdits(t,
		"5 1: FIRING AGAIN since 2027-01-04 09:31:07 UTC, see the new message []",
		"6 2: FIRING AGAIN since 2027-01-04 09:31:07 UTC, see the new message []")
	s.press(t, 5, "Snooze")
	s.press(t, 5, "1 hour")
	s.wantEdits(t, "5 3: SNOOZED by 5 until 2027-01-04 10:31:09 UTC [Resolve]")
	s.press(t, 5, "Resolve")
	s.wantEdits(t, "5 3: RESOLVED by 5 at 2027-01-04 09:31:10 UTC []")
}

// The lines of docs/specs/messages.md for each state, in the time zone of
// the reader.
func TestTheLayoutFollowsTheState(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	if _, err := s.Store.UpdateUser(t.Context(), org, s.users[0], s.Clock.Now(), func(u *store.User) { u.TimeZone = "Asia/Ho_Chi_Minh" }); err != nil {
		t.Fatal(err)
	}
	group := func(text string) string { return regexp.MustCompile(`[0-9a-f-]{36}`).ReplaceAllString(text, "ID") }
	want := func(what, got, want string) {
		t.Helper()
		if got = group(got); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", what, got, want)
		}
	}
	const about = "Team: Core\nStarted: 2027-01-04 16:00:00 UTC+07:00\nEvents: "

	s.Alert(t, "Disk is full") // the same again, before the acknowledgement at 9:00:04
	s.Tick(t, time.Second)
	s.press(t, 5, "Ack")
	s.edits(t)
	want("acknowledged", s.rest, "Disk is full\n\n"+about+"2\nAlert group: ID\nReturns to firing at 2027-01-04 16:30:04 UTC+07:00 unless it is resolved.")

	s.Tick(t, 30*time.Minute)
	s.Tick(t, time.Second)
	s.edits(t)
	want("firing again", s.rest, "Disk is full\n\n"+about+"2\nAlert group: ID")
	last := func() string {
		sent := s.Replicas[0].Channel.Sent()
		return sent[len(sent)-1].Content.Text()
	}
	const escalation = "\nEscalation: step 1 of 2, loop 1 of 1\nAlert group: ID"
	want("a page after an acknowledgement", last(), "FIRING critical\nDisk is full\n\nAcknowledgement by 5 expired at 2027-01-04 16:30:05 UTC+07:00.\n\n"+about+"2"+escalation)

	s.press(t, 5, "Snooze")
	s.press(t, 5, "30 min")
	s.edits(t)
	want("snoozed", s.rest, "Disk is full\n\n"+about+"2\nAlert group: ID")
	s.Tick(t, 30*time.Minute)
	s.Tick(t, time.Second)
	want("a page after a snooze", last(), "FIRING critical\nDisk is full\n\nSnooze by 5 ended at 2027-01-04 17:00:08 UTC+07:00.\n\n"+about+"2"+escalation)

	s.press(t, 5, "Ack") // the timer of the first acknowledgement is over
	s.edits(t)
	want("acknowledged again", s.rest, "Disk is full\n\n"+about+"2\nAlert group: ID\nReturns to firing at 2027-01-04 17:30:09 UTC+07:00 unless it is resolved.")

	s.press(t, 5, "Resolve")
	s.edits(t)
	want("resolved", s.rest, "Disk is full\n\n"+about+"2\nDuration: 1 h\nAlert group: ID")
}

func TestUpdatedLeavesOutTheLabelsOfAResolvedAlert(t *testing.T) {
	t.Parallel()
	message := notify.Content{Head: "FIRING critical", Title: "x", Labels: []notify.Field{{Name: "a", Value: "1"}}}
	for status, want := range map[string]string{
		"resolved":     "RESOLVED by the alert source at 2027-01-04 09:00:00 UTC\nx\n\nDuration: 1 min",
		"acknowledged": "ACKNOWLEDGED by the alert source at 2027-01-04 09:00:00 UTC\nx\n\nLabels: a=1",
	} {
		got, _ := chat.Updated(message, store.GroupDescription{Status: status, BySource: true, Since: apptest.Start, StartedAt: apptest.Start.Add(-time.Minute)}, nil, "")
		if got.Text() != want {
			t.Errorf("%s: %q, want %q", status, got.Text(), want)
		}
	}
}

func TestAnUnlinkedAccountLearnsNothingMore(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	s.Tick(t, time.Minute)
	s.Tick(t, time.Second)
	if err := s.Store.UnlinkChatAccount(t.Context(), org, "telegram", "5", s.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	s.press(t, 6, "Resolve")
	s.wantEdits(t, "6 2: RESOLVED by 6 at 2027-01-04 09:01:04 UTC []")
}
