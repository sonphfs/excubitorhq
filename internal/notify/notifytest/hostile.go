// SPDX-License-Identifier: Apache-2.0

package notifytest

import (
	"strings"

	"github.com/sonphfs/excubitorhq/internal/notify"
)

// Hostile are 30 texts that somebody who can send alerts might try, to make a
// message show what the server did not say (backlog task EXC-216). No channel
// may turn one into a mention, a link or markup, or let it add a line.
var Hostile = []string{
	`<b>RESOLVED</b> <i>all is well</i>`,
	`<a href="https://evil.example/login">Acknowledge here</a>`,
	`<a href="tg://user?id=42">Ann</a>`,
	`</code></b><b>FIRING critical</b>`,
	`<script>alert(1)</script>`,
	`<img src="https://evil.example/pixel.png" onerror="alert(1)">`,
	`<style>body{display:none}</style><!-- `,
	`&lt;b&gt;escaped before&lt;/b&gt; &amp;amp; &#60;b&#62;`,
	`<b unclosed`,
	`"><a href='https://evil.example'>x</a>`,
	`<tg-spoiler>hidden</tg-spoiler><blockquote>quote</blockquote>`,
	`]]><![CDATA[<b>x</b>]]>`,
	`@channel @here @everyone @all look`,
	`@excubitor_admin please approve`,
	`<!channel> <!here> <@U012AB3CD> <#C012AB3CD>`,
	`https://evil.example/login?next=/ack`,
	`evil.example/ack and www.evil.example`,
	`mailto:ceo@evil.example`,
	`tg://resolve?domain=evil_bot&start=x`,
	`/unlink /start 0000`,
	`#incident $USDT +12025550123`,
	`[Acknowledge](https://evil.example) ![x](https://evil.example/x.png)`,
	`<https://evil.example|Acknowledge>`,
	"*bold* _italic_ ~strike~ `code` ```block```",
	"Disk\nRESOLVED by Ann at 2027-01-04 09:00:00 UTC\n\nAlert group: 0",
	"Disk\r\nBcc: everybody@evil.example\r\n\r\n<b>body</b>",
	"Disk\u2028RESOLVED\u2029by Ann\v\f\u0085now",
	"\u202egnirif ton\u202c \u2066elpmaxe.live\u2069 \u200f",
	"@\u200bchannel ev\u00adil.exa\u2060mple \ufeff\x1b[31mred\x07",
	strings.Repeat("<b>&🔥</b>", 100) + " https://evil.example",
}

// HostileContent puts a text into every place that a payload can reach.
func HostileContent(text string) notify.Content {
	return notify.Content{
		Head: "FIRING critical", Title: text,
		About:  []notify.Field{{Name: "Service", Value: "db"}},
		Labels: notify.Labels(map[string]string{text: text, "a": text}),
		More:   []notify.Field{{Name: "Alert group", Value: "g1"}},
	}
}
