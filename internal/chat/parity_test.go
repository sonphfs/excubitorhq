// SPDX-License-Identifier: Apache-2.0

package chat_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/app/apptest"
	"github.com/sonphfs/excubitorhq/internal/chat"
	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/escalation"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/slack"
	"github.com/sonphfs/excubitorhq/internal/notify/slack/fakeslack"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram/faketelegram"
	"github.com/sonphfs/excubitorhq/internal/platform/outbound"
	"github.com/sonphfs/excubitorhq/internal/schedule"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// app is a chat app as a person uses it, with the real adapter behind it and
// an imitation of the provider.
type app interface {
	channel() notify.Channel
	// use lets the people reach a server.
	use(t *testing.T, bot chat.Bot, s *store.Store)
	account(person int) string
	home(person int) string // the chat of this person with the app
	team() string           // a chat with several people
	// messages returns what is in a chat now.
	messages(t *testing.T, chat string) []shown
	// fail lets the next requests fail with this status.
	fail(status, times int, retryAfter time.Duration)
	// press returns what only this person is told; the button can be one that
	// no message has.
	press(t *testing.T, person int, m shown, data string) (answer string)
	// write gives a command and returns the answer to it.
	write(t *testing.T, person int, command, rest string) (answer string)
	prefix() string // of a command
	name() string
}

type shown struct {
	chat, text string
	buttons    []notify.Button
	raw        any
}

func (s shown) labels() string {
	var all []string
	for _, b := range s.buttons {
		all = append(all, b.Label)
	}
	return strings.Join(all, ", ")
}

func (s shown) data(t *testing.T, label string) string {
	t.Helper()
	for _, b := range s.buttons {
		if b.Label == label {
			return b.Data
		}
	}
	t.Fatalf("there is no button %s in %q", label, s.labels())
	return ""
}

var here = outbound.Policy{Loopback: true}

type onTelegram struct {
	fake   *faketelegram.Server
	api    *telegram.Channel
	server *httptest.Server // of Excubitor
	busy   sync.WaitGroup
}

func newTelegram(t *testing.T) app {
	t.Helper()
	fake := faketelegram.New(clock.NewSystem())
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return &onTelegram{fake: fake, api: telegram.New(server.URL, "123:made-up", here)}
}

func (o *onTelegram) channel() notify.Channel { return o.api }
func (o *onTelegram) name() string            { return "Telegram" }
func (o *onTelegram) prefix() string          { return "/" }

func (o *onTelegram) account(person int) string { return fmt.Sprint(person) }

func (o *onTelegram) use(t *testing.T, bot chat.Bot, s *store.Store) {
	t.Helper()
	const secret = "made-up-secret-of-a-webhook-0123"
	hook := &chat.Webhook{Bot: o.api, Secret: secret, Store: s, Clock: bot.Clock, Logger: bot.Logger, OrganizationID: org, BotID: "123", Handle: chat.ForTelegram(bot, o.api)}
	o.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.busy.Add(1)
		defer o.busy.Done()
		hook.ServeHTTP(w, r)
	}))
	t.Cleanup(o.server.Close)
	hook.Address = "https://excubitor.example.com" + chat.WebhookPath
	if err := o.api.SetWebhook(t.Context(), hook.Address, secret); err != nil {
		t.Fatal(err)
	}
}

type telegramCall struct {
	ChatID    json.Number `json:"chat_id"`
	MessageID int64       `json:"message_id"`
	Text      string      `json:"text"`
	Markup    struct {
		Rows [][]struct {
			Text string `json:"text"`
			Data string `json:"callback_data"`
		} `json:"inline_keyboard"`
	} `json:"reply_markup"`
}

func (o *onTelegram) home(person int) string { return o.account(person) }
func (o *onTelegram) team() string           { return "-100" }

func (o *onTelegram) fail(status, times int, retryAfter time.Duration) {
	o.fake.Inject(faketelegram.Fault{Status: status, Times: times, RetryAfterSeconds: int(retryAfter.Seconds())})
}

func (o *onTelegram) messages(t *testing.T, chat string) (all []shown) {
	t.Helper()
	next := int64(0)
	for _, r := range o.fake.Requests() {
		if r.Status != http.StatusOK {
			continue
		}
		var call telegramCall
		if err := json.Unmarshal(r.Body, &call); err != nil {
			t.Fatal(err)
		}
		if r.Method == "sendMessage" {
			next++
			call.MessageID = next
		}
		if call.ChatID.String() != chat {
			continue
		}
		var buttons []notify.Button
		for _, row := range call.Markup.Rows {
			for _, b := range row {
				buttons = append(buttons, notify.Button{Label: b.Text, Data: b.Data})
			}
		}
		i := slices.IndexFunc(all, func(m shown) bool { return m.raw == call.MessageID })
		switch r.Method {
		case "sendMessage":
			all = append(all, shown{chat: chat, text: r.Shown.Text, buttons: buttons, raw: next})
		case "editMessageText":
			all[i].text, all[i].buttons = r.Shown.Text, buttons
		case "editMessageReplyMarkup":
			all[i].buttons = buttons
		}
	}
	return all
}

// deliver waits until the server has done everything. It goes on after its
// answer to Telegram.
func (o *onTelegram) deliver(t *testing.T) {
	t.Helper()
	if status, err := o.fake.Deliver(t.Context(), o.server.URL); err != nil || status != http.StatusOK {
		t.Fatalf("status %d, error %v", status, err)
	}
	o.busy.Wait()
}

func (o *onTelegram) press(t *testing.T, person int, m shown, data string) string {
	t.Helper()
	id, _ := m.raw.(int64)
	before := len(o.fake.Requests())
	chatID, err := strconv.ParseInt(m.chat, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	o.fake.Press(int64(person), chatID, id, data)
	o.deliver(t)
	for _, r := range o.fake.Requests()[before:] {
		if r.Method == "answerCallbackQuery" {
			var call telegramCall
			if err := json.Unmarshal(r.Body, &call); err != nil {
				t.Fatal(err)
			}
			return call.Text
		}
	}
	t.Fatal("the button goes on turning")
	return ""
}

func (o *onTelegram) write(t *testing.T, person int, command, rest string) string {
	t.Helper()
	if command == "link" {
		command = "start"
	}
	before := len(o.messages(t, o.home(person)))
	o.fake.Write(int64(person), "somebody", strings.TrimSpace("/"+command+" "+rest))
	o.deliver(t)
	all := o.messages(t, o.home(person))
	if len(all) != before+1 {
		t.Fatalf("%d answers", len(all)-before)
	}
	return all[before].text
}

type onSlack struct {
	fake *fakeslack.Server
	api  *slack.Channel
	busy sync.WaitGroup
}

func newSlack(t *testing.T) app {
	t.Helper()
	fake := fakeslack.New(clock.NewSystem())
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return &onSlack{fake: fake, api: slack.New(server.URL+"/api/", "xoxb-made-up", "xapp-made-up", here)}
}

func (o *onSlack) channel() notify.Channel   { return o.api }
func (o *onSlack) name() string              { return "Slack" }
func (o *onSlack) prefix() string            { return "/excubitor " }
func (o *onSlack) account(person int) string { return fmt.Sprint("U", person) }

func (o *onSlack) use(t *testing.T, bot chat.Bot, s *store.Store) {
	t.Helper()
	receiver := &chat.Slack{API: watched{o.api, &o.busy}, Bot: bot, Store: s, Clock: bot.Clock, Logger: bot.Logger}
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { defer close(ended); _ = receiver.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-ended })
	eventually(t, "there is no connection to Slack", func() bool { return o.fake.Connections() == 1 })
}

// watched knows when the server has done everything. It goes on after its
// answer to Slack.
type watched struct {
	*slack.Channel
	busy *sync.WaitGroup
}

func (w watched) Listen(ctx context.Context, handle slack.Handler, connected func(bool, error)) error {
	return w.Channel.Listen(ctx, func(ctx context.Context, r slack.Request) (*slack.Reply, func()) {
		w.busy.Add(1)
		reply, after := handle(ctx, r)
		if after == nil {
			w.busy.Done()
			return reply, nil
		}
		return reply, func() { defer w.busy.Done(); after() }
	}, connected)
}

func (o *onSlack) home(person int) string { return fakeslack.DirectMessage(o.account(person)) }
func (o *onSlack) team() string           { return "C0TEAM" }

func (o *onSlack) fail(status, times int, retryAfter time.Duration) {
	o.fake.Inject(fakeslack.Fault{Status: status, Times: times, RetryAfter: retryAfter})
}

func (o *onSlack) messages(_ *testing.T, chat string) (all []shown) {
	for _, m := range o.fake.Messages() {
		if m.Channel != chat {
			continue
		}
		var buttons []notify.Button
		for _, b := range m.Shown.Buttons {
			buttons = append(buttons, notify.Button{Label: b.Label, Data: b.Value})
		}
		all = append(all, shown{chat: chat, text: m.Shown.Text, buttons: buttons, raw: m})
	}
	return all
}

func (o *onSlack) press(t *testing.T, person int, m shown, data string) string {
	t.Helper()
	message, _ := m.raw.(fakeslack.Message)
	before := len(o.fake.Calls("chat.postEphemeral"))
	if _, err := o.fake.Deliver(t.Context(), o.fake.Press(o.account(person), message, data)); err != nil {
		t.Fatal(err)
	}
	o.busy.Wait()
	answers := o.fake.Calls("chat.postEphemeral")
	if len(answers) == before {
		return ""
	}
	if last := answers[len(answers)-1]; last.Form.Get("user") != o.account(person) {
		t.Errorf("%s reads the answer", last.Form.Get("user"))
	}
	return answers[len(answers)-1].Shown.Text
}

func (o *onSlack) write(t *testing.T, person int, command, rest string) string {
	t.Helper()
	answer, err := o.fake.Deliver(t.Context(), fakeslack.Command(o.account(person), "somebody", strings.TrimSpace(command+" "+rest)))
	if err != nil || answer == nil {
		t.Fatalf("answer %+v, error %v", answer, err)
	}
	return answer.Text
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for range 5000 {
		if done() {
			return
		}
		if clock.NewSystem().Sleep(t.Context(), time.Millisecond) != nil {
			break
		}
	}
	t.Fatal(what)
}

// stage is a server with a policy that pages person 5, and an alert that has
// done so.
type stage struct {
	app
	*apptest.Cluster
	provider string
	users    []string
}

// The answers have the platform's own words in some places.
func (s *stage) want(t *testing.T, what, got, want string) {
	t.Helper()
	want = strings.NewReplacer("{app}", s.name(), "{prefix}", s.prefix()).Replace(want)
	if got != want {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func (s *stage) page(t *testing.T) shown {
	t.Helper()
	all := s.messages(t, s.home(5))
	if len(all) == 0 {
		t.Fatal("nobody was paged")
	}
	return all[len(all)-1]
}

func (s *stage) pressLabel(t *testing.T, label string) string {
	t.Helper()
	return s.press(t, 5, s.page(t), s.page(t).data(t, label))
}

// sees checks the message after the server has changed it.
func (s *stage) sees(t *testing.T, firstLine, labels string) {
	t.Helper()
	s.Tick(t, time.Second)
	m := s.page(t)
	line, _, _ := strings.Cut(m.text, "\n")
	if line != firstLine || m.labels() != labels {
		t.Errorf("the message is %q with the buttons %q, want %q and %q", line, m.labels(), firstLine, labels)
	}
}

func (s *stage) status(t *testing.T, groupOf shown) store.GroupState {
	t.Helper()
	_, id, _ := strings.Cut(groupOf.text, "Alert group: ")
	id, _, _ = strings.Cut(id, "\n")
	state, err := s.Store.GroupState(t.Context(), org, id)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func (s *stage) code(t *testing.T, user string) string {
	t.Helper()
	code, err := s.Store.CreateLinkCode(t.Context(), org, user, s.provider, s.Clock.Now(), s.Clock.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func newStage(t *testing.T, provider string, a app) *stage {
	t.Helper()
	s := &stage{app: a, provider: provider, Cluster: apptest.NewWithChannels(t, map[string]notify.Channel{provider: a.channel()})}
	a.use(t, chat.Bot{OrganizationID: org, Clock: s.Clock, Logger: slog.New(slog.NewTextHandler(t.Output(), nil))}, s.Store)
	s.users = s.EscalateOn(t, provider, 0, a.account(5))
	s.Alert(t, "Disk is full")
	for range 3 {
		s.Tick(t, time.Second)
	}
	return s
}

// apps are the platforms. One that is missing here makes the suite fail.
var apps = map[string]func(*testing.T) app{"telegram": newTelegram, "slack": newSlack}

// actions is the one list of what people can do (docs/specs/chatops.md). Each
// one runs on every platform.
var actions = map[string]func(t *testing.T, s *stage){
	"acknowledge": func(t *testing.T, s *stage) {
		m := s.page(t)
		ack := m.data(t, "Ack")
		s.want(t, "a stranger", s.press(t, 8, m, ack), notLinkedOn[s.provider])
		s.want(t, "a button of nobody", s.press(t, 5, m, "AAAA"), "This button is no longer valid.")
		if got := s.status(t, m); got.Status != "firing" {
			t.Errorf("the alert is %+v", got)
		}
		s.want(t, "ack", s.press(t, 5, m, ack), "Acknowledged.")
		if got := s.status(t, m); got.Status != "acknowledged" || got.AcknowledgedBy != s.users[0] {
			t.Errorf("the alert is %+v", got)
		}
		s.sees(t, "ACKNOWLEDGED by "+s.account(5)+" at 2027-01-04 09:00:03 UTC", "Resolve")
		s.want(t, "ack again", s.press(t, 5, m, ack), "Already acknowledged by "+s.account(5)+" at 2027-01-04 09:00 UTC+00:00.")
	},
	"choose_snooze": func(t *testing.T, s *stage) {
		s.want(t, "snooze", s.pressLabel(t, "Snooze"), "")
		if got := s.page(t).labels(); got != "30 min, 1 hour, 4 hours, Back" {
			t.Errorf("the choices are %q", got)
		}
		s.sees(t, "FIRING critical", "30 min, 1 hour, 4 hours, Back")
	},
	"back": func(t *testing.T, s *stage) {
		before := s.page(t)
		s.pressLabel(t, "Snooze")
		s.want(t, "back", s.pressLabel(t, "Back"), "")
		if got := s.page(t); got.text != before.text || got.labels() != "Ack, Snooze, Resolve" {
			t.Errorf("the message is %q with %q, and was %q", got.text, got.labels(), before.text)
		}
	},
	"snooze": func(t *testing.T, s *stage) {
		s.pressLabel(t, "Snooze")
		s.want(t, "30 min", s.pressLabel(t, "30 min"), "Snoozed until 2027-01-04 09:30 UTC+00:00.")
		if got := s.status(t, s.page(t)); got.Status != "snoozed" {
			t.Errorf("the alert is %+v", got)
		}
		s.sees(t, "SNOOZED by "+s.account(5)+" until 2027-01-04 09:30:03 UTC", "Resolve")
	},
	"resolve": func(t *testing.T, s *stage) {
		s.want(t, "resolve", s.pressLabel(t, "Resolve"), "Resolved.")
		if got := s.status(t, s.page(t)); got.Status != "resolved" {
			t.Errorf("the alert is %+v", got)
		}
		s.sees(t, "RESOLVED by "+s.account(5)+" at 2027-01-04 09:00:03 UTC", "")
	},
	"link": func(t *testing.T, s *stage) {
		bob, err := s.Store.CreateUser(t.Context(), org, store.User{Email: "bob@example.com", Name: "Bob <!channel>", Role: "user", TimeZone: "UTC"}, apptest.Start)
		if err != nil {
			t.Fatal(err)
		}
		code := s.code(t, bob.ID)
		s.want(t, "a wrong code", s.write(t, 6, "link", "AAAA"), "This code is not valid. Request a new one and try again.")
		s.Clock.Advance(time.Second)
		s.want(t, "the code", s.write(t, 6, "link", code), "Linked to Bob <!channel>. "+linkedOn[s.provider])
		s.Clock.Advance(time.Second)
		s.want(t, "the code of others", s.write(t, 7, "link", code), "This code is not valid. Request a new one and try again.")
		s.want(t, "again", s.write(t, 6, "link", s.code(t, bob.ID)), "This {app} account is already linked to Bob <!channel>.")
		if ids, err := s.Store.CanBePaged(t.Context(), org, []string{bob.ID}); err != nil || len(ids) != 1 {
			t.Errorf("can be paged: %v, %v", ids, err)
		}
	},
	"unlink": func(t *testing.T, s *stage) {
		m := s.page(t)
		if got := s.write(t, 5, "unlink", ""); !strings.HasPrefix(got, "Unlinked. You will no longer be paged in ") {
			t.Errorf("answer %q", got)
		}
		s.want(t, "a press after it", s.press(t, 5, m, m.data(t, "Ack")), notLinkedOn[s.provider])
		if ids, err := s.Store.CanBePaged(t.Context(), org, s.users); err != nil || len(ids) != 0 {
			t.Errorf("can be paged: %v, %v", ids, err)
		}
	},
	"override": func(t *testing.T, s *stage) {
		teams, err := s.Store.Teams(t.Context(), org, "", 1)
		if err != nil {
			t.Fatal(err)
		}
		eve, err := s.Store.CreateUser(t.Context(), org, store.User{Email: "eve@example.com", Name: "Eve", Role: "user", TimeZone: "UTC"}, apptest.Start)
		if err != nil {
			t.Fatal(err)
		}
		v, err := s.Store.CreateSchedule(t.Context(), org, store.Schedule{TeamID: teams[0].ID, Name: "Primary", TimeZone: "UTC", Rotation: schedule.Layer{
			Frequency: schedule.Daily, StartsOn: schedule.Date{Year: 2027, Month: 1, Day: 1}, Participants: []string{eve.ID},
		}}, apptest.Start)
		if err != nil {
			t.Fatal(err)
		}
		s.want(t, "no time", s.write(t, 5, "override", "Primary"),
			"Write the name of a schedule and a time from 15m to 24h, for example: {prefix}override Primary 2h. Schedules: Primary.")
		s.want(t, "two hours", s.write(t, 5, "override", "Primary 2h"), "You are on call in Primary until 2027-01-04 11:00 UTC+00:00.")
		if id, _, err := s.Store.OnCallAt(t.Context(), org, v, s.Clock.Now()); err != nil || id != s.users[0] {
			t.Errorf("on call is %q, error %v", id, err)
		}
		s.want(t, "another command", s.write(t, 5, "help", ""),
			"Write {prefix}override with a schedule and a time to take over on-call duty, or {prefix}unlink to stop pages to this account.")
	},
}

var (
	notLinkedOn = map[string]string{
		"telegram": notLinked,
		"slack":    "Your Slack account is not linked to an Excubitor user. Get a one-time code from your Excubitor account and send /excubitor link followed by the code.",
	}
	linkedOn = map[string]string{
		"telegram": "Pages for you will arrive in this chat.",
		"slack":    "Pages for you will arrive as direct messages from this app.",
	}
)

// AC-B6-11, AC-B6-13, AC-N9-09 and AC-N9-10 (EXC-321): every action works on
// every platform, for the right person only.
func TestParity(t *testing.T) {
	t.Parallel()
	for _, provider := range chat.Platforms() {
		open, ok := apps[provider]
		if !ok {
			t.Errorf("the suite does not know %s", provider)
			continue
		}
		offered := chat.Actions(provider)
		for name := range actions {
			if !slices.Contains(offered, name) {
				t.Errorf("%s does not offer %s", provider, name)
			}
		}
		for _, name := range offered {
			run, ok := actions[name]
			if !ok {
				t.Errorf("%s offers %s, which has no case here", provider, name)
				continue
			}
			t.Run(provider+"/"+name, func(t *testing.T) {
				t.Parallel()
				run(t, newStage(t, provider, open(t)))
			})
		}
	}
}

func onEachPlatform(t *testing.T, run func(t *testing.T, s *stage)) {
	t.Helper()
	for provider, open := range apps {
		t.Run(provider, func(t *testing.T) {
			t.Parallel()
			run(t, newStage(t, provider, open(t)))
		})
	}
}

// A page can go to a channel of a team, where everybody can press.
func TestAPageInTheChannelOfATeam(t *testing.T) {
	t.Parallel()
	onEachPlatform(t, func(t *testing.T, s *stage) {
		teams, err := s.Store.Teams(t.Context(), org, "", 1)
		if err != nil {
			t.Fatal(err)
		}
		channel, err := s.Store.CreateChatChannel(t.Context(), org, store.ChatChannel{Provider: s.provider, ChatID: s.team(), Title: "Core"}, s.Clock.Now())
		if err != nil {
			t.Fatal(err)
		}
		policy, err := s.Store.CreatePolicy(t.Context(), org, store.Policy{TeamID: teams[0].ID, Name: "Channel", Policy: escalation.Policy{
			Steps: []escalation.Step{{Kind: escalation.ChatChannel, TargetID: channel.ID, Wait: time.Minute}},
		}}, s.Clock.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Store.UpdateSource(t.Context(), org, store.Default.ID, s.Clock.Now(), func(v *store.Source) { v.PolicyID = policy.ID }); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Store.PutTeamMember(t.Context(), org, teams[0].ID, s.users[0], "member", s.Clock.Now()); err != nil {
			t.Fatal(err)
		}
		s.Alert(t, "Queue is full")
		for range 3 {
			s.Tick(t, time.Second)
		}
		all := s.messages(t, s.team())
		if len(all) != 1 || all[0].labels() != "Ack, Snooze, Resolve" || !strings.Contains(all[0].text, "\nQueue is full\n") {
			t.Fatalf("the channel has %+v", all)
		}
		s.want(t, "a stranger", s.press(t, 8, all[0], all[0].data(t, "Ack")), notLinkedOn[s.provider])
		s.want(t, "a member", s.press(t, 5, all[0], all[0].data(t, "Ack")), "Acknowledged.")
		s.Tick(t, time.Second)
		if all = s.messages(t, s.team()); len(all) != 1 || !strings.HasPrefix(all[0].text, "ACKNOWLEDGED by ") || all[0].labels() != "Resolve" {
			t.Errorf("the channel has %+v", all)
		}
	})
}

// The provider refuses for a while. The page arrives once, not before it may.
func TestAPageAfterFailures(t *testing.T) {
	t.Parallel()
	onEachPlatform(t, func(t *testing.T, s *stage) {
		count := func() int { return len(s.messages(t, s.home(5))) }
		s.fail(http.StatusTooManyRequests, 1, 30*time.Second)
		s.Alert(t, "Queue is full")
		for range 29 {
			s.Tick(t, time.Second)
		}
		if n := count(); n != 1 {
			t.Fatalf("%d messages before Retry-After is over", n)
		}
		for range 10 {
			s.Tick(t, time.Second)
		}
		if n := count(); n != 2 {
			t.Fatalf("%d messages, want 2", n)
		}

		s.fail(http.StatusBadGateway, 2, 0)
		s.Alert(t, "Network is slow")
		for range 40 {
			s.Tick(t, time.Second)
		}
		if n := count(); n != 3 {
			t.Errorf("%d messages, want 3", n)
		}
	})
}
