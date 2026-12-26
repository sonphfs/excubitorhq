// SPDX-License-Identifier: Apache-2.0

// Package email words the emails of the server. It does not send them yet
// (backlog task EXC-217).
package email

import (
	"html"
	"math"
	"strings"

	"github.com/sonphfs/excubitorhq/internal/notify"
)

const maxSubject = 150

const cannotAcknowledge = "This email cannot acknowledge the alert. Acknowledge it in Telegram or through the API."

// Mail is an email without its addresses.
type Mail struct {
	Subject string // one line
	Text    string // the plain text part
	HTML    string // the same content; it has no attribute, link or image
}

// Render words an email. Installation is the name of the server that sends
// it.
func Render(c notify.Content, installation string) Mail {
	c = c.Fit(math.MaxInt, func(notify.Content) int { return 0 })
	same := func(s string) string { return s }
	tag := func(name string) func(string) string {
		return func(s string) string { return "<" + name + ">" + html.EscapeString(s) + "</" + name + ">" }
	}
	footer := cannotAcknowledge + "\nSent by Excubitor at " + notify.Cut(installation, notify.MaxName) + "."
	return Mail{
		Subject: subject(c),
		Text:    c.Layout(same, same, same) + "\n\n" + footer + "\n",
		HTML: "<html><body><p>" + breaks(c.Layout(tag("b"), html.EscapeString, tag("code"))) +
			"</p><p>" + breaks(html.EscapeString(footer)) + "</p></body></html>\n",
	}
}

func breaks(s string) string { return strings.ReplaceAll(s, "\n", "<br>\n") }

// subject is for example "[FIRING][critical] Disk is full (billing)".
func subject(c notify.Content) string {
	text := "[" + strings.Join(strings.Fields(c.Head), "][") + "] " + c.Title
	for _, f := range c.About {
		if f.Name == "Service" {
			text += " (" + f.Value + ")"
		}
	}
	return notify.Cut(text, maxSubject)
}
