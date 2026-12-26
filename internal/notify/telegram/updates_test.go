// SPDX-License-Identifier: Apache-2.0

package telegram

import (
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/notify"
)

func TestUpdates(t *testing.T) {
	fake, channel := setup(t)
	person := func(more map[string]any) map[string]any {
		p := map[string]any{"id": int64(1) << 40, "username": "ann"}
		for key, value := range more {
			p[key] = value
		}
		return p
	}
	fake.Write(5, "ann", "hello")
	for _, message := range []any{
		map[string]any{"from": person(nil), "chat": map[string]any{"type": "group"}, "text": "in a group"},
		map[string]any{"from": person(map[string]any{"is_bot": true}), "chat": map[string]any{"type": "private"}},
		map[string]any{"chat": map[string]any{"type": "channel"}, "text": "from nobody"},
		"not a message", nil,
	} {
		fake.Update(map[string]any{"message": message})
	}

	got, err := channel.Updates(t.Context(), 0)
	if err != nil || len(got) != 6 {
		t.Fatalf("%+v, %v", got, err)
	}
	if m := got[0].Message; m == nil || *m != (Message{From: 5, Username: "ann", Private: true, Text: "hello"}) {
		t.Errorf("a private message: %+v", m)
	}
	if m := got[1].Message; m == nil || *m != (Message{From: 1 << 40, Username: "ann", Text: "in a group"}) {
		t.Errorf("a message in a group: %+v", m)
	}
	for i, u := range got {
		if u.ID != int64(i+1) || i > 1 && u.Message != nil {
			t.Errorf("update %d: %+v", i+1, u)
		}
	}
	if got, err = channel.Updates(t.Context(), 6); err != nil || len(got) != 1 || got[0].ID != 6 {
		t.Errorf("from 6 on: %+v, %v", got, err)
	}
}

func TestBotID(t *testing.T) {
	for token, want := range map[string]string{"123:secret": "123", "secret": "", "": ""} {
		if got := BotID(token); got != want {
			t.Errorf("BotID(%q) = %q, want %q", token, got, want)
		}
	}
}

func TestButtons(t *testing.T) {
	fake, channel := setup(t)
	buttons := [][]notify.Button{{{Label: "Ack", Data: "a"}, {Label: "Resolve", Data: "r"}}, {{Label: "More", Data: "m"}}}
	if _, err := channel.Send(t.Context(), notify.Message{Recipient: "42", Content: notify.Plain("x"), Buttons: buttons}); err != nil {
		t.Fatal(err)
	}
	const markup = `"reply_markup":{"inline_keyboard":[[{"callback_data":"a","text":"Ack"},{"callback_data":"r","text":"Resolve"}],[{"callback_data":"m","text":"More"}]]}`
	if got := string(fake.Requests()[0].Body); !strings.Contains(got, markup) {
		t.Errorf("sent %s", got)
	}

	fake.Press(5, 42, 1, "a")
	got, err := channel.Updates(t.Context(), 0)
	if err != nil || len(got) != 1 || got[0].Press == nil {
		t.Fatalf("%+v, %v", got, err)
	}
	p := *got[0].Press
	if p.ID == "" || p.From != 5 || p.ChatID != 42 || p.MessageID != 1 || p.Data != "a" {
		t.Errorf("press %+v", p)
	}
	if err := channel.Answer(t.Context(), p.ID, "Done.", true); err != nil {
		t.Error(err)
	}
	if err := channel.Answer(t.Context(), p.ID, strings.Repeat("ß", 300), true); err != nil {
		t.Errorf("a long answer: %v", err)
	}
	if err := channel.SetButtons(t.Context(), p.ChatID, p.MessageID, nil); err != nil {
		t.Error(err)
	}
	if got := string(fake.Requests()[3].Body); !strings.Contains(got, `"inline_keyboard":[]`) {
		t.Errorf("no buttons are %s", got)
	}
	if err := channel.SetButtons(t.Context(), p.ChatID, 99, nil); err == nil {
		t.Error("a message that does not exist was changed")
	}
	id, err := channel.Send(t.Context(), notify.Message{Recipient: "42", Content: notify.Plain("y"), Replaces: "1"})
	if last := fake.Requests()[len(fake.Requests())-1]; err != nil || id != "1" || last.Method != "editMessageText" || !strings.Contains(string(last.Body), `"message_id":1`) {
		t.Errorf("%q, %v after %s %s", id, err, last.Method, last.Body)
	}
	for _, id := range []string{"99", "x"} {
		if _, err := channel.Send(t.Context(), notify.Message{Recipient: "42", Content: notify.Plain("y"), Replaces: id}); err == nil || !notify.Advice(err).Permanent {
			t.Errorf("message %s was changed: %v", id, err)
		}
	}
	same := &notify.SendError{Reason: "telegram: status 400: Bad Request: message is not modified: specified new message content"}
	if err := unchanged(same); err != nil {
		t.Errorf("a message that is right already: %v", err)
	}
}
