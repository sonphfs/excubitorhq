// SPDX-License-Identifier: Apache-2.0

package email

import (
	"html"
	"regexp"
	"strings"
	"testing"

	"github.com/sonphfs/excubitorhq/internal/notify"
	"github.com/sonphfs/excubitorhq/internal/notify/notifytest"
)

func TestRender(t *testing.T) {
	got := Render(notify.Content{
		Head: "FIRING critical", Title: "Disk <1% free", About: []notify.Field{{Name: "Service", Value: "R&D"}, {Name: "Events", Value: "1"}},
		Labels: []notify.Field{{Name: "host", Value: "a"}}, More: []notify.Field{{Name: "Alert group", Value: "g1"}},
	}, "pager.example")
	want := Mail{
		Subject: "[FIRING][critical] Disk <1% free (R&D)",
		Text: "FIRING critical\nDisk <1% free\n\nService: R&D\nEvents: 1\nLabels: host=a\nAlert group: g1\n\n" +
			"This email cannot acknowledge the alert. Acknowledge it in Telegram or through the API.\nSent by Excubitor at pager.example.\n",
		HTML: "<html><body><p><b>FIRING critical</b><br>\n<code>Disk &lt;1% free</code><br>\n<br>\nService: R&amp;D<br>\nEvents: 1<br>\nLabels: <code>host=a</code><br>\nAlert group: g1</p>" +
			"<p>This email cannot acknowledge the alert. Acknowledge it in Telegram or through the API.<br>\nSent by Excubitor at pager.example.</p></body></html>\n",
	}
	if got != want {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

// AC-N17-01 for email.
func TestHostilePayloads(t *testing.T) {
	tag := regexp.MustCompile(`<[^>]*>`)
	ordinary := Render(notifytest.HostileContent("x"), "s")
	for _, text := range notifytest.Hostile {
		got := Render(notifytest.HostileContent(text), "s")
		if strings.ContainsAny(got.Subject, "\r\n") || len([]rune(got.Subject)) > maxSubject {
			t.Errorf("%q: subject %q", text, got.Subject)
		}
		if a, b := strings.Join(tag.FindAllString(got.HTML, -1), ""), strings.Join(tag.FindAllString(ordinary.HTML, -1), ""); a != b {
			t.Errorf("%q: tags %s, want %s", text, a, b)
		}
		if a, b := strings.Count(got.Text, "\n"), strings.Count(ordinary.Text, "\n"); a != b {
			t.Errorf("%q: %d lines, want %d", text, a, b)
		}
		if shown := html.UnescapeString(tag.ReplaceAllString(got.HTML, "")); strings.TrimSpace(shown) != strings.TrimSpace(strings.Replace(got.Text, "g1\n\n", "g1", 1)) {
			t.Errorf("%q: the parts differ:\n%s\n%s", text, shown, got.Text)
		}
	}
}
