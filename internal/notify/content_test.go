// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

var full = Content{
	Head: "FIRING critical", Title: "Disk", Notes: []string{"Why.", ""}, About: []Field{{"Service", "db"}},
	Labels: []Field{{"a", "1"}, {"b", "2"}}, More: []Field{{"Alert group", "g1"}},
}

func TestTheOutboxKeepsAContent(t *testing.T) {
	if got := Decode(full.Encode()); !reflect.DeepEqual(got, full) {
		t.Errorf("%+v, want %+v", got, full)
	}
	if got, want := full.Text(), "FIRING critical\nDisk\n\nWhy.\n\nService: db\nLabels: a=1, b=2\nAlert group: g1"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	// Texts of an older version, and what nobody can read.
	for _, text := range []string{"FIRING critical\nDisk\n\nEvents: 1", "{}", `{"a":1}`, "null", "7", `{"head":7}`} {
		if got := Decode(text).Text(); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
}

func TestFit(t *testing.T) {
	size := func(c Content) int { return len([]rune(c.Text())) }
	long := strings.Repeat("ß", 1000)
	c := Content{Head: long, Title: long, Notes: []string{long}, About: []Field{{long, long}}, More: []Field{{long, long}}}
	for i := range 12 {
		c.Labels = append(c.Labels, Field{fmt.Sprintf("%02d", i) + long, long})
	}
	got := c.Fit(1<<20, size)
	for name, tt := range map[string]struct {
		text  string
		limit int
	}{
		"head": {got.Head, 250}, "title": {got.Title, 200}, "note": {got.Notes[0], 500}, "name": {got.About[0].Name, 80}, "value": {got.About[0].Value, 80},
		"last value": {got.More[0].Value, 80}, "label": {got.Labels[9].Name, 60}, "label value": {got.Labels[9].Value, 120},
	} {
		if len([]rune(tt.text)) != tt.limit || !strings.HasSuffix(tt.text, "ß [cut]") {
			t.Errorf("%s has %d characters, want %d: %s", name, len([]rune(tt.text)), tt.limit, tt.text)
		}
	}
	if len(got.Labels) != 10 || !strings.Contains(got.Text(), " [cut], and 2 more\n") {
		t.Errorf("%d labels in %s", len(got.Labels), got.Text())
	}
	// Labels go first, then notes.
	if got = c.Fit(1500, size); size(got) > 1500 || len(got.Labels) != 1 || got.Hidden != 11 || len(c.Labels) != 12 || c.Labels[0].Value != long {
		t.Errorf("%d characters with %d labels", size(got), len(got.Labels))
	}
	c.Notes = strings.Split(strings.Repeat("x\n", 99)+"y", "\n")
	if got = c.Fit(1<<20, size); len(got.Notes) != 31 || got.Notes[30] != "and 70 more lines" {
		t.Errorf("notes %q", got.Notes)
	}
	if got = c.Fit(790, size); size(got) > 850 || len(got.Labels) != 0 || !strings.Contains(got.Text(), "x\nand ") || !strings.Contains(got.Text(), " more lines\n") || c.Notes[99] != "y" {
		t.Errorf("%d characters: %s", size(got), got.Text())
	}
	if got := full.Fit(size(full), size); !reflect.DeepEqual(got, full) {
		t.Errorf("a content that fits became %+v", got)
	}
}

func TestCut(t *testing.T) {
	for text, want := range map[string]string{
		"0123456789": "0123456789", "0123456789a": "0123 [cut]", "a\r\nb\u2028c\u0085d": "a  b c d", " \u202ea\u200b\ufeff ": "a",
		"a\xffb": "a\uFFFDb", "👩\u200d💻": "👩\u200d💻", "": "",
	} {
		if got := Cut(text, 10); got != want {
			t.Errorf("Cut(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Second: "0 s", 0: "0 s", 59 * time.Second: "59 s", time.Minute: "1 min", 61*time.Minute + 5*time.Second: "1 h 1 min",
		time.Hour + time.Second: "1 h", 26 * time.Hour: "1 d 2 h", 90 * time.Second: "1 min 30 s",
	} {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%v) = %q, want %q", d, got, want)
		}
	}
}
