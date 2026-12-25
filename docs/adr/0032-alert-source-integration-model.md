# ADR-0032: Alert source integration model

## Status

Proposed, 2026-12-24. This record gathers decisions already present in the requirements (A1, A2, A5, A7, N1) and in tasks EXC-157, EXC-504 and EXC-761, and adds proposals that are marked as such. The proposals have no task and no date yet.

## Context

An on-call system is only as useful as the number of tools that can send it alerts. Each monitoring tool has its own payload format, and new tools appear faster than a small project can write code for them.

The original design already separates the core from the sources: "an alert source is a template". What it does not state is the full set of ways an alert can enter, what the core accepts from all of them, and how the project can cover many sources without owning a connector for each one.

Three forces shape the decision:

- The hot path must not grow with the number of sources. A new source must not add Go code, a dependency or a network call to `ingest` or `engine`.
- Payloads are untrusted. Whatever maps them runs on data controlled by the sender ([ADR-0016](0016-expression-language-and-sandbox.md)).
- Most tools already know how to send to a small number of well-known receivers. Speaking one of those protocols covers many tools at once.

## Decision

**One contract.** Every alert, whatever its origin, becomes the same normalized alert before deduplication: `title`, `severity`, `status`, `labels` and `fingerprint` (requirement A2). The raw payload is always stored next to it.

**Four ways in.** All four end in the same inbox table and the same engine ([ADR-0003](0003-hot-path-queue-on-domain-tables.md)).

| Way in | What it is | Adding a source means | First delivery |
| --- | --- | --- | --- |
| 1. Preset over the webhook | A CEL mapping file for one payload format, applied to the generic webhook endpoint | One CEL file and one golden test, no Go change | M1a: generic, Alertmanager, Grafana (EXC-157) |
| 2. Compatibility endpoint | An endpoint that accepts the request format of a receiver that tools already support | Nothing on the source side except a new URL and key | M1c: PagerDuty Events API v2 (N1, EXC-503, EXC-504) |
| 3. Built-in transport | A non-webhook entry that produces the same inbox row | Configuration only | Heartbeat M1c (EXC-502); email M3 (A7, EXC-761); synthetic checks M6 (A8) |
| 4. External adapter | A separate process that polls or subscribes to a source and posts to the webhook | A small program outside the core | Proposed; no task yet |

**Rules that hold for every way in.**

- `ingest` authenticates, applies limits and stores the raw payload. It replies only after the commit. It does not map.
- `engine` maps the payload with the integration's preset, inside the CEL sandbox.
- A payload that cannot be mapped is stored and reported to the integration's owner. It is never dropped silently, and every alert has a route (EXC-193).
- An integration token can only send alerts ([ADR-0030](0030-authentication-in-first-releases.md)).
- No source-specific SDK or outbound call is added to the hot path. A source that needs polling, a cloud SDK or a subscription handshake is an external adapter.

**Presets are data with a quality level.**

- A preset is one CEL file plus a golden test: a recorded payload and the expected normalized alert.
- Presets ship inside the binary. A user can also define a mapping per integration without a release.
- One payload is one alert (EXC-157). For Alertmanager and Grafana, which send a notification group with several members, the group is the alert: its key is the fingerprint, and it fires as long as one member does. What belongs together is configured in those tools, and splitting a group again would page once per member.
- Each preset carries a level: `core` (maintained by the project, tested on every commit) or `community` (contributed, tested on every commit, maintained on a best-effort basis).
- A preset is accepted only with a real, anonymized payload as its golden test.

**Proposals, not yet planned.**

- An endpoint compatible with the Opsgenie alert API, so that tools configured for Opsgenie can be repointed by changing a URL and a key. It follows the same pattern as EXC-504 and needs its own mapping specification first.
- Optional fields in the normalized alert for a link back to the source, a description and a start time. The five fields above stay the only required ones.
- Context links: per-service link templates filled from alert labels (a dashboard, a log query, a runbook) and attached to the page. They are text substitution only and make no network call, so they are safe on the hot path.
- Context providers: queries to a data source (metrics, logs, traces) to attach a graph or a sample to an incident. They run off the hot path as background jobs, and a page is never delayed or blocked by one.

## Consequences

- Coverage grows through data and protocols, not through code in the core. The compatibility endpoint alone covers every tool that can send to PagerDuty.
- Presets become the main entry point for new contributors (EXC-281, EXC-282), so the preset guide and the golden test harness must be good.
- The project has to say plainly which sources are tested and which are only expected to work. The catalog in [docs/integrations.md](../integrations.md) carries that status.
- Compatibility endpoints sit outside the OpenAPI spec and follow another vendor's format, so each needs golden tests against recorded requests and a stated list of what is not supported.
- External adapters move work out of the core at the cost of one more process to run for the sources that need them.
- Context providers stay out of scope until the paging core is done. Until then, context links are the only enrichment.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| A Go connector per source inside the core | The hot path grows with every source; each connector adds dependencies and review load |
| A plugin system loaded into the process | A plugin failure becomes a paging failure; it widens the trusted code that handles untrusted payloads |
| Only a generic webhook, with mapping left to users | Every user repeats the same work for common tools; nothing is tested |
| Pulling alerts from each source's API inside the core | Adds outbound calls, credentials and SDKs to the hot path; kept outside as external adapters |
