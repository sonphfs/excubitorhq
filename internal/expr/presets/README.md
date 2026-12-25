# Presets

A preset reads the payloads of one tool. It is a directory with the name of the tool and at least three files; no Go code changes.

| File | Content |
| --- | --- |
| `mapping.cel` | An expression in [CEL](https://cel.dev) that makes an `Alert` out of `payload`. Its first line is `// Level: community`, or `// Level: core` for the presets that the project maintains |
| `<case>.payload.json` | A payload as the tool sent it, without anything private |
| `<case>.alert.json` | The alert that the payload has to give |

1. Record a payload when an alert fires, and one when it is resolved.
2. Write `mapping.cel`. The fields of an alert and the functions are in [ADR-0016](../../../docs/adr/0016-expression-language-and-sandbox.md), and the presets here are examples.
3. Run `EXCUBITOR_TEST_UPDATE=1 go test ./internal/expr`. It writes the `.alert.json` files. Read them: they are what people get to see.
4. Run `go test ./internal/expr` and open a pull request.

The name of the directory becomes a value of `source_type`. The tool sends to `/v1/ingest/generic`.

What a good mapping does:

- `title` says what is wrong in one line. It is the only field that must not be empty.
- `severity` is `critical`, `warning` or `info`. Everything else counts as `critical`, so translate the words of the tool.
- `status` is `resolved` when the tool says that the problem is over.
- `fingerprint` is the same for every message about the same problem, also for the one that resolves it. Without it, the labels identify the alert.
- A field that can be missing is read with a question mark: `payload.?host.orValue("")`. A payload that a mapping cannot read still pages, but without a title.
