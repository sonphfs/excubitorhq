# ADR-0017: Message rendering and per-channel escaping

## Status

Proposed, 2026-12-26. Built for Telegram and email in task EXC-216. No message has been shown by a real Telegram client or mail client yet (EXC-210). A test reads an email back from Mailpit (EXC-217).

## Context

The title and the labels of an alert are written by whoever can send alerts, often a script that copies text from somewhere else. The same text ends up on several channels, and each one gives a meaning to other characters: HTML tags on Telegram and in email, `<!channel>` and `*` on Slack, TwiML tags in a call. Some channels also look for mentions and links in plain text by themselves.

A message about an alert is something people act on at night. A text from a payload must not look like a line of the server, mention people, or hide where a link goes.

## Decision

- **A message is stored without markup.** The engine words a `notify.Content`: a first line, a title, notes, and fields with a name and a value. The outbox keeps it as JSON in `notification.message`. A text that is not such a JSON is sent as plain text, so that no page is lost.
- **Each channel has a function that lays it out and escapes it**, at the moment of sending. No code outside the package of a channel writes its markup. The order of the parts is shared.
- **The content says what is foreign.** The title and the labels come from a payload. A channel marks them so that nothing in them comes alive: on Telegram they are inside a code element, where Telegram looks for neither mentions nor links.
- **Users write no markup and no template.** They choose the title and the labels through CEL ([ADR-0016](0016-expression-language-and-sandbox.md)).
- **One value, one line.** Before the layout, line breaks and other control characters become spaces, and characters that are invisible or change the direction of the text are dropped. A payload thus cannot add a line that looks like one of the server.
- **Cut first, then escape.** Every part has a limit, and the whole message too, so a cut never goes through a tag. If the message is still too long, labels are left out first, then notes; the message says how many.
- **One set of hostile texts for all channels.** `notifytest.Hostile` holds 30 of them. The tests of each channel use it, and one test sends them through the real program to the fake Telegram.

## Consequences

- A new channel needs one function and a test with the same 30 texts. Slack follows with EXC-318, voice with EXC-485.
- The text in the database is not what people saw. Whoever reads the table sees JSON.
- A title and labels look like code on Telegram: another font, and a tap copies them. A link in a label cannot be tapped.
- In an email no text becomes a link through us. A mail client may still turn an address into a link by itself. It then goes where it says, because the message cannot give it another label.
- The names of services, teams and people are escaped but not marked as code: they come from users of the installation. A service that is called `api.example.com` shows up as a link on Telegram.
- That Telegram leaves code alone is built into the fake Telegram from existing knowledge. EXC-210 must check it with a real client.

## Alternatives considered

- **Render in the engine and store the finished text.** Simpler to read in the database, but the engine would have to know the markup of every channel, and a message could not be laid out anew when its alert changes.
- **Send plain text without a parse mode.** This was the state before EXC-216. No tag can work, but Telegram still turns `@name` and addresses into mentions and links.
- **Telegram entities instead of HTML.** They need no escape, but the offsets are in UTF-16 units and must be right after every cut. HTML needs three characters escaped.
- **MarkdownV2.** 18 characters need an escape, and one that is forgotten makes Telegram refuse the message, which is a lost page.
- **Templates written by users.** Rejected in ADR-0016.
