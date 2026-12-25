# ADR-0016: Expression language and sandbox

## Status

Proposed, 2026-12-24. The sandbox spike moved from M0 to M1a; the limits are set and measured in task EXC-156. No limit below is measured yet.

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
- **Whole numbers stay whole.** A number without a fraction becomes an `int`, any other a `double`, so that `string(payload.id)` does not turn a long identifier into `1.2e+18`.
- **Doubt makes an alert louder.** Only `title` is required. A severity that is missing or unknown counts as `critical`, and such a status as `firing`. A payload that cannot be read is stored with the reason and still pages.
- **Sandbox.** Limits on cost, input size, nesting depth and output length. No function performs I/O.
- **Measured at the real ceiling.** The time limit is measured with a payload at the default body limit of 1 MiB before it is written into documentation. 50 ms is a proposal, not a measurement.
- **Presets.** Ready-made presets ship for generic webhooks, Alertmanager and Grafana. Adding a preset needs one CEL file and one golden test, with no Go change (EXC-157).
- **No user-written templates for messages.** Message content is built by per-channel functions in code that escape their output. Users choose fields through CEL; they do not write raw markup (ADR-0017, planned).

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
