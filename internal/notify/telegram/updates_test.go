// SPDX-License-Identifier: Apache-2.0

package telegram

import (
	"testing"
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
