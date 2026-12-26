// SPDX-License-Identifier: Apache-2.0

package chat

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sonphfs/excubitorhq/internal/clock"
	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
	"github.com/sonphfs/excubitorhq/internal/notify/telegram"
	"github.com/sonphfs/excubitorhq/internal/store"
)

// silent has no buttons to press.
type silent struct{ *notifytest.Channel }

func (silent) Answer(context.Context, string, string, bool) error { panic("nobody pressed a button") }

func (silent) SetButtons(context.Context, int64, int64, [][]notify.Button) error {
	panic("nobody pressed a button")
}

type botFixture struct {
	store   *store.Store
	clock   *clock.Fake
	channel *notifytest.Channel
	handle  func(context.Context, *store.Store, telegram.Update) (func(context.Context) error, error)
	ann     store.User
}

func newBot(t *testing.T) *botFixture {
	t.Helper()
	f := &botFixture{store: newStore(t), clock: clock.NewFake(start)}
	f.channel = notifytest.New(f.clock)
	f.handle = ForTelegram(Bot{OrganizationID: store.Default.OrganizationID, Clock: f.clock}, silent{f.channel})
	f.ann = f.user(t, "Ann")
	return f
}

func (f *botFixture) user(t *testing.T, name string) store.User {
	t.Helper()
	u, err := f.store.CreateUser(t.Context(), store.Default.OrganizationID, store.User{Email: strings.ToLower(name) + "@example.com", Name: name, Role: "user", TimeZone: "UTC"}, start)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (f *botFixture) code(t *testing.T, u store.User) string {
	t.Helper()
	code, err := f.store.CreateLinkCode(t.Context(), store.Default.OrganizationID, u.ID, "telegram", f.clock.Now(), f.clock.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// send returns what the bot answers to a message, and to whom.
func (f *botFixture) send(t *testing.T, m telegram.Message) (recipient, text string) {
	t.Helper()
	f.clock.Advance(onTelegram.pause)
	return f.sendAtOnce(t, m)
}

func (f *botFixture) sendAtOnce(t *testing.T, m telegram.Message) (recipient, text string) {
	t.Helper()
	before := len(f.channel.Sent())
	after, err := f.handle(t.Context(), f.store, telegram.Update{Message: &m})
	if err != nil {
		t.Fatal(err)
	}
	if after == nil {
		return "", ""
	}
	if err := after(t.Context()); err != nil {
		t.Fatal(err)
	}
	sent := f.channel.Sent()
	if len(sent) != before+1 {
		t.Fatalf("%d messages sent, want 1", len(sent)-before)
	}
	return sent[before].Recipient, sent[before].Content.Text()
}

func private(from int64, text string) telegram.Message {
	return telegram.Message{From: from, Username: "somebody", Private: true, Text: text}
}

func (f *botFixture) wantAnswer(t *testing.T, m telegram.Message, want string) {
	t.Helper()
	if _, got := f.send(t, m); got != want {
		t.Errorf("answer to %q: %q, want %q", m.Text, got, want)
	}
}

// methods returns how many ways there are to page a user.
func (f *botFixture) methods(t *testing.T, u store.User) int {
	t.Helper()
	all, err := f.store.ContactMethods(t.Context(), store.Default.OrganizationID, u.ID, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if m.Type != "telegram" || m.VerifiedAt == nil {
			t.Errorf("contact method %+v", m)
		}
	}
	return len(all)
}

func TestACodeLinksOneAccount(t *testing.T) {
	t.Parallel()
	f := newBot(t)
	const linked = "Linked to Ann. Pages for you will arrive in this chat."
	code := f.code(t, f.ann)
	f.wantAnswer(t, private(5, "/start"), onTelegram.askForCode)
	if to, text := f.send(t, private(5, "/start "+code)); to != "5" || text != linked { // AC-N9-01
		t.Fatalf("answer to %s: %q", to, text)
	}
	f.wantAnswer(t, private(5, "hello"), "This Telegram account is already linked to Ann.")
	f.wantAnswer(t, private(6, code), codeInvalid) // AC-N9-02
	if n := f.methods(t, f.ann); n != 1 {
		t.Errorf("%d contact methods, want 1", n)
	}

	// An account belongs to one user, and keeps the code of another intact.
	bob := f.user(t, "Bob")
	code = f.code(t, bob)
	f.wantAnswer(t, private(5, code), "This Telegram account is already linked to Ann.")
	f.wantAnswer(t, private(6, "  "+code+"\n"), "Linked to Bob. Pages for you will arrive in this chat.")
}

func TestCodesThatDoNotWork(t *testing.T) {
	t.Parallel()
	f := newBot(t)
	first := f.code(t, f.ann)
	second := f.code(t, f.ann)
	f.wantAnswer(t, private(5, first), codeInvalid) // replaced
	f.clock.Advance(time.Minute)
	f.wantAnswer(t, private(5, second), codeInvalid) // AC-N9-03
	f.wantAnswer(t, private(5, strings.Repeat("x", 4096)), codeInvalid)
	f.wantAnswer(t, private(5, "\x00'; DROP TABLE users"), codeInvalid)
	f.wantAnswer(t, private(5, "/unlink"), onTelegram.askForCode)
	f.wantAnswer(t, private(5, "/help me"), onTelegram.askForCode)
	f.wantAnswer(t, private(5, ""), onTelegram.askForCode) // a picture, for example

	inGroup := private(5, f.code(t, f.ann))
	inGroup.Private = false
	f.wantAnswer(t, inGroup, "")
	if n := f.methods(t, f.ann); n != 0 {
		t.Errorf("%d contact methods, want none", n)
	}
}

func TestUnlinking(t *testing.T) {
	t.Parallel()
	f := newBot(t)
	org := store.Default.OrganizationID
	stranger := func(when string) {
		t.Helper()
		if _, err := f.store.UserOfChatAccount(t.Context(), org, "telegram", "5"); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s: error %v, want ErrNotFound", when, err)
		}
		if n := f.methods(t, f.ann); n != 0 {
			t.Errorf("%s: %d contact methods, want none", when, n)
		}
	}
	link := func() {
		t.Helper()
		m := private(5, f.code(t, f.ann))
		m.Username = "\x00 strange" // must not stop anything
		f.wantAnswer(t, m, "Linked to Ann. Pages for you will arrive in this chat.")
	}

	link()
	f.wantAnswer(t, private(5, "/unlink"), onTelegram.unlinked)
	stranger("in the chat")

	link() // the same account again
	all, err := f.store.ContactMethods(t.Context(), org, f.ann.ID, "", 1)
	if err != nil || len(all) != 1 {
		t.Fatalf("%+v, %v", all, err)
	}
	if err := f.store.DeleteContactMethod(t.Context(), org, f.ann.ID, all[0].ID, f.clock.Now()); err != nil {
		t.Fatal(err)
	}
	stranger("through the API")
}

// Whoever writes to the bot must not use up what it may send to others.
func TestStrangersGetFewAnswers(t *testing.T) {
	t.Parallel()
	f := newBot(t)
	f.wantAnswer(t, private(5, "hello"), codeInvalid)
	for from := range int64(20) {
		if _, text := f.sendAtOnce(t, private(100+from, "hello")); text != "" {
			t.Fatalf("answer %q", text)
		}
	}
	if _, text := f.sendAtOnce(t, private(6, f.code(t, f.ann))); !strings.HasPrefix(text, "Linked to Ann.") {
		t.Errorf("a valid code gets the answer %q", text)
	}
}
