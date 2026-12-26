// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Content is what a message says, without any markup. Every channel has a
// function of its own that lays it out and escapes it (ADR-0017).
type Content struct {
	Head  string `json:"head,omitempty"`  // the first line
	Title string `json:"title,omitempty"` // from a payload: never trust it
	// Notes are lines of their own, such as the reason of the message. An
	// empty one is a blank line.
	Notes  []string `json:"notes,omitempty"`
	About  []Field  `json:"about,omitempty"`  // the lines before the labels
	Labels []Field  `json:"labels,omitempty"` // from a payload: never trust them
	Hidden int      `json:"hidden,omitempty"` // labels that Fit has left out
	More   []Field  `json:"more,omitempty"`   // the lines after the labels
}

// Field is a line such as "Service: billing". Without a name it is only the
// value.
type Field struct {
	Name  string `json:"name,omitempty"`
	Value string `json:"value"`
}

// The limits of docs/specs/messages.md, in characters.
const (
	maxHead       = 250
	maxTitle      = 200
	maxNote       = 500
	maxNotes      = 30
	maxLabelName  = 60
	maxLabelValue = 120
	maxLabels     = 10
	// MaxName is the limit for the name of a person, a team or the like.
	MaxName = 80
)

const cutMark = " [cut]"

// Plain is a message without a layout.
func Plain(text string) Content { return Content{Notes: strings.Split(text, "\n")} }

// Labels puts labels in the order of their names.
func Labels(all map[string]string) []Field {
	var fields []Field
	for _, name := range slices.Sorted(maps.Keys(all)) {
		fields = append(fields, Field{name, all[name]})
	}
	return fields
}

// Encode returns the form in which the outbox keeps a message.
func (c Content) Encode() string {
	encoded, _ := json.Marshal(c) // cannot fail: it holds only texts and a number
	return string(encoded)
}

// Decode reads the form of Encode. Any other text is a message as it is: a
// page must not be lost because it is not understood.
func Decode(message string) Content {
	var c Content
	if json.Unmarshal([]byte(message), &c) != nil || c.Head == "" && len(c.Notes) == 0 {
		return Plain(message)
	}
	return c
}

// Fit cleans every part and cuts those that are too long. It then leaves out
// labels, and after them notes, until size is at most limit. A channel calls
// it before it escapes, so that a cut never goes through markup.
func (c Content) Fit(limit int, size func(Content) int) Content {
	fields := func(all []Field, name, value int) []Field {
		fitted := make([]Field, len(all))
		for i, f := range all {
			fitted[i] = Field{Cut(f.Name, name), Cut(f.Value, value)}
		}
		return fitted
	}
	c.Head, c.Title = Cut(c.Head, maxHead), Cut(c.Title, maxTitle)
	c.About, c.More = fields(c.About, MaxName, MaxName), fields(c.More, MaxName, MaxName)
	shown := min(len(c.Labels), maxLabels)
	c.Hidden += len(c.Labels) - shown
	c.Labels = fields(c.Labels[:shown], maxLabelName, maxLabelValue)
	notes, left := make([]string, min(len(c.Notes), maxNotes)), 0
	for i := range notes {
		notes[i] = Cut(c.Notes[i], maxNote)
	}
	more := func() []string { return append(slices.Clone(notes), fmt.Sprintf("and %d more lines", left)) }
	if left = len(c.Notes) - len(notes); left > 0 {
		c.Notes = more()
	} else {
		c.Notes = notes
	}

	for size(c) > limit && len(c.Labels) > 0 {
		c.Labels = c.Labels[:len(c.Labels)-1]
		c.Hidden++
	}
	for size(c) > limit && len(notes) > 1 {
		left++
		notes = notes[:len(notes)-1]
		c.Notes = more()
	}
	return c
}

// Text lays the content out without markup.
func (c Content) Text() string {
	return c.Layout(func(s string) string { return s }, func(s string) string { return s }, func(s string) string { return s })
}

// Layout puts the parts in the order of docs/specs/messages.md. The functions
// escape a part and mark it up: head the first line, own what comes from the
// project or its users, and foreign what comes from a payload.
func (c Content) Layout(head, own, foreign func(string) string) string {
	var lines []string
	if c.Head != "" {
		lines = append(lines, head(c.Head))
	}
	if c.Title != "" {
		lines = append(lines, foreign(c.Title))
	}
	if len(lines) > 0 && len(c.Notes)+len(c.About)+len(c.Labels)+c.Hidden+len(c.More) > 0 {
		lines = append(lines, "")
	}
	for _, note := range c.Notes {
		lines = append(lines, own(note))
	}
	fields := func(all []Field) {
		for _, f := range all {
			line := f.Value
			if f.Name != "" {
				line = f.Name + ": " + line
			}
			lines = append(lines, own(line))
		}
	}
	fields(c.About)
	if len(c.Labels)+c.Hidden > 0 {
		var labels []string
		for _, l := range c.Labels {
			labels = append(labels, foreign(l.Name+"="+l.Value))
		}
		if c.Hidden > 0 {
			labels = append(labels, own(fmt.Sprintf("and %d more", c.Hidden)))
		}
		lines = append(lines, own("Labels: ")+strings.Join(labels, own(", ")))
	}
	fields(c.More)
	return strings.Join(lines, "\n")
}

// Duration writes a length of time in its two largest units.
func Duration(d time.Duration) string {
	units := []struct {
		name string
		size time.Duration
	}{{"d", 24 * time.Hour}, {"h", time.Hour}, {"min", time.Minute}, {"s", time.Second}}
	d = max(d, 0)
	for i, u := range units {
		count := d / u.size
		if count == 0 && i < len(units)-1 {
			continue
		}
		text := fmt.Sprintf("%d %s", count, u.name)
		if i+1 < len(units) {
			if next := d % u.size / units[i+1].size; next > 0 {
				text += fmt.Sprintf(" %d %s", next, units[i+1].name)
			}
		}
		return text
	}
	return "" // not reached
}

// Cut cleans a text and shortens it to at most limit characters.
func Cut(text string, limit int) string {
	runes := []rune(clean(text))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit-len(cutMark)]) + cutMark
}

// clean makes one line of a text, so that a payload cannot add lines that
// look like those of the server. It also drops the characters that change the
// direction of what follows, or that hide.
func clean(text string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\u200c' || r == '\u200d':
			return r // some scripts and emoji need them
		case unicode.Is(unicode.Cf, r) && r < 0xE0000: // flags of regions use those above
			return -1
		case unicode.IsControl(r) || r == '\u2028' || r == '\u2029':
			return ' '
		}
		return r
	}, strings.ToValidUTF8(text, "\uFFFD")))
}
