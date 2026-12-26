// SPDX-License-Identifier: Apache-2.0

package faketelegram

import (
	"fmt"
	"strings"
	"testing"
)

// The fake must see what an attack would do, or the tests with it prove
// nothing.
func TestShow(t *testing.T) {
	for _, tt := range []struct{ mode, text, want string }{
		{"", "<b>x</b> &amp;", "<b>x</b> &amp; []"},
		{"HTML", "<b>a &lt;&amp;&gt;</b> & > &x; c", "a <&> & > &x; c [{bold a <&>}]"},
		{"HTML", `<a href="https://evil.example">x</a>`, "x [{text_link x}]"},
		{"HTML", "<code>@ann x.example</code> <b><i>y</i></b>", "@ann x.example y [{code @ann x.example} {italic y} {bold y}]"},
		{"HTML", "@ann #big $USDT", "@ann #big $USDT [{mention @ann} {hashtag #big} {cashtag $USDT}]"},
		{"", "https://x.example", "https://x.example [{url https://x.example}]"},
		{"", "a@x.example", "a@x.example [{url x.example} {email a@x.example}]"},
		{"", "now /ack +12025550123", "now /ack +12025550123 [{bot_command  /ack} {phone_number +12025550123}]"},
		{"HTML", "<b>x", "error"},
		{"HTML", "x</b>", "error"},
		{"HTML", "<b><i>x</b></i>", "error"},
		{"HTML", "<script>x</script>", "error"},
		{"HTML", "1 < 2", "error"},
		{"HTML", "<b></b>", "error"},
		{"Markdown", "x", "error"},
		{"", strings.Repeat("🔥", 2049), "error"},
	} {
		shown, err := show(tt.text, tt.mode)
		got := fmt.Sprint(shown.Text, " ", shown.Entities)
		if err != nil {
			got = "error"
		}
		if got != tt.want {
			t.Errorf("%q: %q, want %q", tt.text, got, tt.want)
		}
	}
}
