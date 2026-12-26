// SPDX-License-Identifier: Apache-2.0

package importer

import (
	"fmt"
	"slices"
)

// Line is about one object of the source.
type Line struct {
	Kind, Name, ID string
	Parent         string // the ID of the object that contains it
	Text           string
}

func (l Line) String() string {
	text := l.Kind
	if l.Name != "" {
		text += fmt.Sprintf(" %q", l.Name)
	}
	switch {
	case l.ID != "" && l.Parent != "":
		text += " (" + l.ID + " in " + l.Parent + ")"
	case l.ID != "":
		text += " (" + l.ID + ")"
	case l.Parent != "":
		text += " (in " + l.Parent + ")"
	}
	return text + ": " + l.Text
}

// URL is a line of the table of webhook URLs.
type URL struct{ Integration, SourceType, Old string }

// Report says what the import changes and what it leaves out.
type Report struct {
	Changed []Line
	Skipped []Line
	URLs    []URL
}

// Change notes that an object means something else after the import.
func (r *Report) Change(kind, name, id, text string) {
	r.Changed = append(r.Changed, Line{Kind: kind, Name: name, ID: id, Text: text})
}

// forgetSkipped drops what was noted about the change of an object that is
// not imported after all.
func (r *Report) forgetSkipped() {
	r.Changed = slices.DeleteFunc(slices.Clone(r.Changed), func(c Line) bool {
		return c.ID != "" && slices.ContainsFunc(r.Skipped, func(s Line) bool { return s.Kind == c.Kind && s.ID == c.ID && s.Parent == c.Parent })
	})
}

// Skip notes that an object is not imported.
func (r *Report) Skip(kind, name, id, parent, text string) {
	r.Skipped = append(r.Skipped, Line{kind, name, id, parent, text})
}
