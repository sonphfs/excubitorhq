// SPDX-License-Identifier: Apache-2.0

package faketelegram

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
)

// Entity is a part of a text that Telegram shows in a special way. Type is
// for example "bold", "mention" or "url".
type Entity struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Shown is a message as a person sees it.
type Shown struct {
	Text     string   `json:"text"`
	Entities []Entity `json:"entities"`
}

// maxLength is the limit of the Bot API, in UTF-16 units without the markup.
const maxLength = 4096

// The tags of the Bot API that need no attribute.
var tags = map[string]string{
	"b": "bold", "strong": "bold", "i": "italic", "em": "italic", "u": "underline", "ins": "underline",
	"s": "strikethrough", "strike": "strikethrough", "del": "strikethrough", "code": "code", "pre": "pre",
	"tg-spoiler": "spoiler", "blockquote": "blockquote",
}

var link = regexp.MustCompile(`^a href="([^"]*)"$`)

// What Telegram finds by itself in a text that is not code. The real rules
// are finer; these find more rather than less.
var found = []struct {
	entity  string
	pattern *regexp.Regexp
}{
	{"mention", regexp.MustCompile(`@\w{3,}`)},
	{"url", regexp.MustCompile(`(?i)\w+://\S+|\b[\pL\d-]+(\.[\pL\d-]+)*\.\pL{2,}\b`)},
	{"email", regexp.MustCompile(`\S+@\S+\.\pL{2,}`)},
	{"hashtag", regexp.MustCompile(`#\pL\w*`)},
	{"cashtag", regexp.MustCompile(`\$[A-Z]{3,8}\b`)},
	{"bot_command", regexp.MustCompile(`(^|\s)/[a-zA-Z]\w*`)},
	{"phone_number", regexp.MustCompile(`\+\d{7,}`)},
}

// show reads a text as Telegram does. It returns an error for markup that
// Telegram refuses.
func show(text, mode string) (Shown, error) {
	var s Shown
	var plain, free strings.Builder // free: what is not code
	type open struct {
		tag, entity string
		start       int
	}
	var stack []open
	add := func(part string) {
		plain.WriteString(part)
		if slices.ContainsFunc(stack, func(o open) bool { return o.tag == "code" || o.tag == "pre" || o.tag == "a" }) {
			part = "\n"
		}
		free.WriteString(part)
	}
	switch mode {
	case "":
		add(text)
	case "HTML":
		for text != "" {
			at := strings.IndexAny(text, "<>&")
			if at < 0 {
				add(text)
				break
			}
			add(text[:at])
			text = text[at:]
			end := strings.IndexByte(text, '>')
			switch {
			case text[0] == '&':
				name, rest, _ := strings.Cut(text[1:], ";")
				char, known := map[string]string{"lt": "<", "gt": ">", "amp": "&", "quot": `"`}[name]
				if !known {
					char, rest = "&", text[1:]
				}
				add(char)
				text = rest
				continue
			case text[0] == '>':
				add(">")
				text = text[1:]
				continue
			case end < 0:
				return s, errors.New("unclosed start tag")
			}
			tag := text[1:end]
			text = text[end+1:]
			if name, closing := strings.CutPrefix(tag, "/"); closing {
				if len(stack) == 0 || stack[len(stack)-1].tag != name {
					return s, errors.New("unexpected end tag")
				}
				o := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				s.Entities = append(s.Entities, Entity{o.entity, plain.String()[o.start:]})
				continue
			}
			entity := tags[tag]
			if link.MatchString(tag) {
				tag, entity = "a", "text_link"
			}
			if entity == "" {
				return s, errors.New("unsupported start tag " + tag)
			}
			stack = append(stack, open{tag, entity, plain.Len()})
		}
	default:
		return s, errors.New("unsupported parse_mode")
	}
	if len(stack) > 0 {
		return s, errors.New("can't find end tag")
	}
	s.Text = plain.String()
	if strings.TrimSpace(s.Text) == "" {
		return s, errors.New("message text is empty")
	}
	if len(utf16.Encode([]rune(s.Text))) > maxLength {
		return s, errors.New("message is too long")
	}
	for _, f := range found {
		for _, match := range f.pattern.FindAllString(free.String(), -1) {
			s.Entities = append(s.Entities, Entity{f.entity, match})
		}
	}
	return s, nil
}
