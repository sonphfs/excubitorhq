# ADR-0016: Expression language and sandbox

## Status

Proposed, 2026-12-24. The sandbox spike moved from M0 to M1a; the limits were set and measured in task EXC-156 (2026-12-25), on one laptop.

## Context

Users need to map fields out of an incoming alert payload and to write routing conditions. These expressions run on the hot path, on data controlled by whoever sends the alert. The original design left the choice open between CEL and Go templates.

The stack review compared the two:

- CEL is not Turing-complete, is type-checked when the configuration is saved, and supports a cost limit at run time. It returns typed values (string, number, map, boolean).
- `text/template` allows nested `range` over an arbitrary payload, has no cost budget, reports errors only at run time, and returns only strings.

The review also found that `github.com/google/cel-go` is now a read-only compatibility repository. Development moved to `cel-expr/cel-go`, module path `cel.dev/cel-go` (v0.33.5, 2026-12-16).

The security review added that "CEL is safe" holds only with a budget, and that the output of an expression is still untrusted text.

## Decision

- **One language.** CEL is used for payload mapping, routing conditions and escalation conditions.
- **Library.** `cel.dev/cel-go`, pinned to an exact version.
- **Checked on save.** Expressions are compiled and type-checked when configuration is saved. Compiled programs are cached.
- **What an expression sees and makes.** It sees one variable, `payload`, the decoded JSON, and makes one value of the type `Alert` with the fields `title`, `severity`, `status`, `labels` and `fingerprint` (EXC-155):

  ```cel
  Alert{
    title: payload.name,
    severity: payload.priority == "P1" ? "critical" : "warning",
    labels: {"host": payload.host},
  }
  ```

  A type of its own lets the check on save find a misspelled field or a number in the place of a text. Besides the standard functions there are those for texts, optional fields (`payload.?host.orValue("")`), `cel.bind`, and macros over maps such as `transformMap`.
- **What a condition of a route sees.** The normalized alert as `title`, `severity` and `labels`, and `working_hours`. Its result is true or false. It has lower limits than a mapping, because many conditions can run for one alert ([routing](../specs/routing.md), EXC-301).
- **Whole numbers stay whole.** A number without a fraction becomes an `int`, any other a `double`, so that `string(payload.id)` does not turn a long identifier into `1.2e+18`.
- **Doubt makes an alert louder.** Only `title` is required. A severity that is missing or unknown counts as `critical`, and such a status as `firing`. A payload that cannot be read is stored with the reason and still pages.
- **Sandbox.** Limits on cost, input size, nesting depth and output length, listed below. No function performs I/O.
- **Measured at the real ceiling.** The time limit was measured with a payload at the default body limit of 1 MiB. The proposed 50 ms was too tight: an ordinary mapping takes up to that long.
- **Presets.** Ready-made presets ship for generic webhooks, Alertmanager and Grafana. Adding a preset needs one CEL file and one golden test, with no Go change (EXC-157).
- **No user-written templates for messages.** Message content is built by per-channel functions in code that escape their output. Users choose fields through CEL; they do not write raw markup ([ADR-0017](0017-message-rendering-and-escaping.md)).

### Limits

| Limit | Value | What happens |
| --- | --- | --- |
| Length of an expression | 10,000 characters | Refused on save |
| Nesting of an expression | 50 levels | Refused on save |
| Parts of an expression, after macros are expanded | 2,000 | Refused on save |
| Compiled size of a regular expression | 100 instructions | Refused on save, or stopped if it comes from the payload |
| Cost of an evaluation | 2,000,000 units, about one per operation | Stopped |
| Time of an evaluation | 1 second, without the decoding of the JSON | Stopped after the function that is running |
| One text of a payload | 64 KiB | Cut, because a function over a text cannot be interrupted |
| Title, name and value of a label | 500, 100 and 500 characters | Cut, with ` [cut]` at the end |
| Labels | 100 | The first 100 in the order of their names |

A payload whose evaluation is stopped counts as one that cannot be read: it is stored and pages.

What the hostile expressions of the tests showed about the library, v0.33.5:

- **It looks at the size of a result after the result exists.** `replace`, `join` and `format` can turn a payload of 1 MiB into many gigabytes in one step, so expressions do not have them.
- **Its cost of a call can be far below the work.** Joining texts with `+`, `split` and regular expressions had to get a cost of their own (`internal/expr/meter.go`). Before that, an expression of less than 1,000 characters used more than 3 GB.
- **Its limit on memory is not used.** It measures a list again after every item that a loop adds, and a test with ordinary payloads of 1 and 16 MiB did not finish in two minutes.
- **Its limit on a regular expression has a gap.** It does not hold for the condition of `a ? b : c`. An expression that matched a text of the payload with itself there took 42 seconds. Fuzzing found this (EXC-393), and `matches` now is a function of our own that checks the size itself.
- **It checks the time in loops only.** The meter also checks it after each call.

Measured with `TestMeasure` in Docker on a laptop, mean of 5 runs, with the decoding of the JSON:

| Case | Payload | Time | Memory allocated |
| --- | --- | ---: | ---: |
| Ordinary mapping | 1 KiB | under 0.1 ms | under 1 MiB |
| Ordinary mapping | 1 MiB | 19 to 46 ms | 12 to 50 MiB |
| Ordinary mapping without a regular expression | 16 MiB | 0.3 s | 240 to 270 MiB |
| Hostile expression, worst case | 1 MiB | 1.0 s | 660 MiB |

A mapping that runs a regular expression over every alert of a 16 MiB payload goes over the cost. Such payloads need a raised `EXCUBITOR_INGEST_MAX_BODY_BYTES`.

## Consequences

- Users learn one language for mapping, routing and conditions.
- CEL syntax is unfamiliar to people used to Alertmanager templates. Presets are needed, and so is an API that tests an expression against a sample payload (EXC-155).
- Presets are the main entry point for new contributors, so CEL must exist in the first alpha.
- The library is still 0.x and recently changed its import path. Pinning and a deliberate upgrade process are required.
- A malicious expression set (deep nesting, heavy regular expressions, huge strings) must be rejected or cut off within the budget. EXC-156 tests this.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| `text/template` for payload mapping | No cost budget, errors only at run time, string output only |
| Free-form message templates written by users | Alert payloads are untrusted; allows injected mentions, fake links and HTML |
| `expr-lang/expr` | Maintained (v1.18.2, MIT) and listed as the alternative in the stack review. CEL was preferred for type checking on save and its cost budget |
| `github.com/google/cel-go` | Read-only repository; the source moved to `cel.dev/cel-go` |

Sources: [cel-expr/cel-go](https://github.com/cel-expr/cel-go), [google/cel-go](https://github.com/google/cel-go).
