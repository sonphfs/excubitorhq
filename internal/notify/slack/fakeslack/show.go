// SPDX-License-Identifier: Apache-2.0

package fakeslack

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Shown is what people see of a message.
type Shown struct {
	Text     string   // of the blocks
	Alert    string   // on the phone, before the message is opened
	Entities []Entity // what is more than text, in both
	Buttons  []Button
	Rows     int // of buttons
	Previews bool
}

// Entity is a part of a text that Slack treats in a special way: bold, code,
// mention, link, channel or markup.
type Entity struct{ Kind, Text string }

// Button is something to press.
type Button struct{ ID, Label, Value string }

// The limits of the documentation of Slack.
const (
	maxBlocks = 50
	maxInRow  = 25
	maxLabel  = 75
	maxValue  = 2000
	maxID     = 255
)

var errBlocks = errors.New("invalid_blocks")

// show reads the fields of a message. It takes only the kinds of blocks that
// the project uses, and refuses what Slack refuses.
func show(text, parse string, linkNames bool, blocks string) (Shown, error) {
	var s Shown
	s.Alert = s.markup(text, parse, linkNames)
	if blocks == "" {
		if text == "" {
			return s, errors.New("no_text")
		}
		s.Text = s.Alert
		return s, nil
	}
	var all []json.RawMessage
	if json.Unmarshal([]byte(blocks), &all) != nil || len(all) == 0 || len(all) > maxBlocks {
		return s, errBlocks
	}
	for _, block := range all {
		if err := s.block(block); err != nil {
			return s, err
		}
	}
	return s, nil
}

func strict(data []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(into) != nil {
		return errBlocks
	}
	return nil
}

func (s *Shown) block(data json.RawMessage) error {
	var kind struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(data, &kind) != nil {
		return errBlocks
	}
	switch kind.Type {
	case "rich_text":
		var b struct {
			Type     string `json:"type"`
			ID       string `json:"block_id"`
			Elements []struct {
				Type     string            `json:"type"`
				Elements []json.RawMessage `json:"elements"`
			} `json:"elements"`
		}
		if err := strict(data, &b); err != nil {
			return err
		}
		for _, section := range b.Elements {
			if section.Type != "rich_text_section" {
				return errBlocks
			}
			for _, element := range section.Elements {
				if err := s.element(element); err != nil {
					return err
				}
			}
		}
		return nil
	case "actions":
		var b struct {
			Type     string `json:"type"`
			ID       string `json:"block_id"`
			Elements []struct {
				Type  string `json:"type"`
				ID    string `json:"action_id"`
				Value string `json:"value"`
				Text  struct {
					Type  string `json:"type"`
					Text  string `json:"text"`
					Emoji bool   `json:"emoji"`
				} `json:"text"`
			} `json:"elements"`
		}
		if err := strict(data, &b); err != nil {
			return err
		}
		ids := map[string]bool{}
		for _, e := range b.Elements {
			if e.Type != "button" || e.Text.Type != "plain_text" || e.Text.Text == "" || utf8.RuneCountInString(e.Text.Text) > maxLabel ||
				len(e.Value) > maxValue || e.ID == "" || len(e.ID) > maxID || ids[e.ID] {
				return errBlocks
			}
			ids[e.ID] = true
			s.Buttons = append(s.Buttons, Button{e.ID, e.Text.Text, e.Value})
		}
		if len(b.Elements) == 0 || len(b.Elements) > maxInRow {
			return errBlocks
		}
		s.Rows++
		return nil
	default:
		return errBlocks
	}
}

// element is a part of a rich text. Only one that is not a text can mention
// somebody or lead somewhere.
func (s *Shown) element(data json.RawMessage) error {
	var e struct {
		Type  string          `json:"type"`
		Text  string          `json:"text"`
		Style map[string]bool `json:"style"`
	}
	if json.Unmarshal(data, &e) != nil {
		return errBlocks
	}
	if e.Type != "text" {
		s.Entities = append(s.Entities, Entity{e.Type, e.Text})
		return nil
	}
	if e.Text == "" {
		return errBlocks
	}
	s.Text += e.Text
	for style, on := range e.Style {
		if on {
			s.Entities = append(s.Entities, Entity{style, e.Text})
		}
	}
	return nil
}

var (
	control = regexp.MustCompile(`<([^>]*)>`)
	// What Slack finds by itself in a text. The real rules are finer; these
	// find more rather than less.
	names    = regexp.MustCompile(`(^|\s)([@#][\w.-]+)`)
	links    = regexp.MustCompile(`https?://\S+|\bwww\.\S+|\w\.example\b`)
	entities = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&")
)

// markup reads a text in the syntax of Slack, "mrkdwn". Its bold and italic
// signs are not looked for: a phone shows them as they are.
func (s *Shown) markup(text, parse string, linkNames bool) string {
	for _, found := range control.FindAllStringSubmatch(text, -1) {
		kind := "link"
		switch {
		case strings.HasPrefix(found[1], "!"), strings.HasPrefix(found[1], "@"):
			kind = "mention"
		case strings.HasPrefix(found[1], "#"):
			kind = "channel"
		}
		s.Entities = append(s.Entities, Entity{kind, found[0]})
	}
	if parse == "full" || linkNames {
		for _, name := range names.FindAllString(text, -1) {
			s.Entities = append(s.Entities, Entity{"mention", strings.TrimSpace(name)})
		}
	}
	if parse != "none" {
		for _, link := range links.FindAllString(text, -1) {
			s.Entities = append(s.Entities, Entity{"link", link})
		}
	}
	return entities.Replace(text)
}
