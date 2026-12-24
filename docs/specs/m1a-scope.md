# M1a scope: what the alpha includes and excludes

**Status: Proposed; needs approval by the project owner (decision Q10).** Written on 2026-12-24 to prepare backlog task EXC-041 (milestone M0). The project is in the design stage and has no code.

This page restates the plan; it decides nothing new. Every row names its source. Numbers such as "under 10 seconds" are design targets taken from the sources, not measurements.

Sources used: [ROADMAP.md](../../ROADMAP.md) ("Versions and labels", "Exit criteria"), [backlog.md](../backlog.md) (sections M1a, M1b, M1c, M2 and M3), [implementation-analysis.md](../implementation-analysis.md) section 3 ("How M1 is split", "MoSCoW by release"). The segments the alpha serves are in [personas.md](personas.md).

## What M1a is

| Item | Value | Source |
| --- | --- | --- |
| Milestone | M1a Alpha | ROADMAP.md, "Versions and labels" |
| Version | v0.2.0, with the GitHub pre-release flag | ROADMAP.md, "Versions and labels" |
| Label | "alpha: run in parallel as a trial; do not use as the only paging tool" | ROADMAP.md, "Versions and labels" |
| Size | 65 tasks, 136.5 person-days | backlog.md, "M1a Alpha" |
| One-sentence scope | "Telegram and email, CEL mapping and presets, single-layer schedule with overrides, full escalation policy, local accounts, API and `apply` from YAML. No web UI, no Slack, no importer" | ROADMAP.md, milestone table |
| Design partners | Teams that work in Telegram | implementation-analysis.md, section 2 |
| Breaking changes | Any release train may contain breaking changes and carries an "Upgrading" section | ROADMAP.md, "Versions and labels" |

## Included in the alpha

The "Level" column is the MoSCoW level of the requirement at M1a in implementation-analysis.md section 3. An entry in parentheses is the narrowed scope stated there.

| Area | What the alpha contains | Requirement | Level | Tasks |
| --- | --- | --- | --- | --- |
| Alert ingest | Webhook endpoints for the generic, Alertmanager and Grafana formats. The event is written to `alert_event` and 202 is returned only after the commit. Integration tokens | A1 | Must | EXC-150 to EXC-153 |
| Ingest limits | 1 MiB body limit (configurable), JSON depth limit, read timeouts | N15 (body limit) | Must | EXC-154 |
| Mapping | CEL mapping compiled on save, an expression test API, the CEL sandbox, and presets for generic, Alertmanager and Grafana with golden tests | A2 | Must | EXC-155 to EXC-157 |
| Alert groups | Dedup by fingerprint, reopening within 5 minutes, daily partitions of `alert_event`, the alert group event log | A3 (dedup), N18 | Must | EXC-158 to EXC-160 |
| Directory | Organization, users, teams, services, `contact_method`: tables and CRUD API | B1 (minimal) | Must | EXC-176 |
| Schedules | One layer, daily or weekly rotation, handover in local time, IANA time zones, overrides, the "who is on call" API, the append-only `oncall_shift_log` | B2 (one layer), B3 (override), N18 | Must | EXC-175 to EXC-180 |
| Escalation | Multi-step policies with repeats, snooze, automatic un-ack, the timer table, the `notification` outbox with a 7-part key | B4 | Must | EXC-190 to EXC-192, EXC-194 to EXC-197 |
| Routing | One default route per integration: each integration points to one escalation policy | B5 (default route per integration) | Must | EXC-193 |
| Channels | Telegram with ack, resolve and snooze buttons; email over SMTP | B6 (Telegram, email) | Must | EXC-210 to EXC-217 |
| Chat account linking | Verified linking of Telegram accounts by one-time code or deep link | N9 (Telegram) | Must | EXC-214, EXC-215 |
| Message content | Content built and escaped per channel for Telegram and email | N17 | Must | EXC-216 |
| Test page | A CLI command that sends a test page, and a log of each send | N11 (command) | Must | EXC-218 |
| Sign-in and authorization | Local accounts, initial admin by CLI or one-time code, argon2id, session cookies, deny-by-default authorization with 2 roles | N8, F5 (2 roles) | Must | EXC-225, EXC-228, EXC-229 |
| Tokens and secrets | API tokens with a type prefix, stored hashed, revocable; secret encryption with the master key outside the database | N8, N16 | Must | EXC-153, EXC-226, EXC-227 |
| API | The operations above are in the OpenAPI spec | F1 (subset) | Must | EXC-151, EXC-176, EXC-229 |
| Configuration as a file | Declarative YAML configuration and the `apply` command, with a preview mode and example configurations | N24 | Must | EXC-240 to EXC-242 |
| Metrics | Hot path metrics on `/metrics`, served on the internal listener only | N10 (`/metrics`) | Should | EXC-267 |
| Migrations | The complete `migrate` command, the expand/contract policy, a minimal upgrade test | N12 (`migrate` command) | Should | EXC-252, EXC-253, EXC-271 |
| Packaging | Distroless image for amd64 and arm64, signed; Compose file; `init` then `up`; installation documentation; a 15-minute quickstart | N21 (a Must at every release) | Must | EXC-250 to EXC-257 |

## Excluded from the alpha, and where each item returns

The three exclusions that the plan names first are Slack, the importers and the web UI (EXC-041; backlog.md, "M1a Alpha"). The table lists them first and then every other item of the paging core that a reader may expect.

| Excluded item | What the alpha has instead | Returns at | Requirement and level there | Tasks |
| --- | --- | --- | --- | --- |
| Slack: sending, account linking, ack, resolve and snooze buttons | Telegram and email only | M1b | B6 (Slack), N9 (Slack), N17 (Slack): Must | EXC-315 to EXC-319 |
| ChatOps parity between Slack and Telegram as a release criterion | Not checked; there is one chat adapter | M1b | N3: Must from beta | EXC-321 |
| Grafana OnCall importer | Configuration is written by hand in YAML | M1b | N2 (Grafana OnCall): Must | EXC-340, EXC-342, EXC-344, EXC-345 |
| Importer from the neutral Opsgenie JSON | None. The standalone capture and conversion tool ships in M0 (N23) | M1b | N2 (Opsgenie JSON): Should; does not block beta | EXC-341, EXC-343 |
| PagerDuty importer | None | M3 | F8: Should | EXC-760 |
| Web UI | The API and `apply` from YAML. Sign-in protects the API and the CLI | M1c | Configuration web UI; N11 (web): Must | EXC-450 to EXC-458 |
| Multi-layer schedules and time-of-day restrictions | One layer plus overrides | M1b | B2 (multiple layers): Must | EXC-303 |
| Schedule gap warning 24 hours ahead | A warning when a person with a shift in the next 24 hours has no verified paging channel (EXC-178) | M1b | B2: Must | EXC-304 |
| Shift swaps | Overrides | M1c | B3 (shift swap): Must | EXC-500 |
| Routing by label, severity and working hours; the "who does this alert page" preview | One default route per integration | M1b | B5 (full routing): Must | EXC-301, EXC-302 |
| Grouping by label and time window | Dedup by fingerprint | M1b | A3 (grouping): Must | EXC-306 |
| Silences and maintenance windows | None. The alert group model already has a suppressed flag (EXC-158) | M1b | A4: Must | EXC-300, EXC-305 |
| Heartbeats | None | M1c | A5: Must | EXC-502 |
| Alert storm protection | None | M2 | A6: Could at M1c, Must at M2 | EXC-655, EXC-656 |
| ntfy push | None. Telegram does not override a phone's silent mode | M1b | N4 (ntfy): Must; N4 (Gotify): Could | EXC-331 |
| Voice calls with keypress ack; the SMS and voice provider interface | None | M1c | B8 (voice), N5: Must | EXC-480, EXC-482, EXC-483, EXC-485 |
| SMS | None | M1c | B8 (SMS): Should | EXC-484 |
| Personal notification rules | The channel order is not set per person | M1c | B7: Should at M1b, Must at M1c | EXC-481, EXC-486 |
| iCal export | None | M1c | B9: Should | EXC-501 |
| Endpoint compatible with PagerDuty Events API v2 | The generic webhook and its presets | M1c | N1: Should | EXC-503, EXC-504 |
| Signed fallback ack link in every notification | Ack through Telegram buttons only | M1c | N19: Should. The ntfy notifier uses it at M1b (EXC-331) | EXC-545 |
| OIDC sign-in | Local accounts | M1c | F4 (login, linked by `iss` and `sub`): Must | EXC-515, EXC-516 |
| RBAC with 4 roles per team; OIDC group mapping | 2 roles | M3 | F5 (4 roles), F4 (group mapping): Must | EXC-701, EXC-711 |
| Audit writes | None | M1b | F6 (writes, N25): Must. Full audit at M3 | EXC-375 |
| Scopes and expiry on API tokens | Tokens can be revoked but have no scope and no expiry; the alpha release notes say so | M1b | N8 (scopes, expiry): Must | EXC-376 |
| Canary through the whole hot path and the dead-man ping | `/metrics` only | M1b | N10: Must | EXC-355, EXC-362 |
| Defined behavior when PostgreSQL is down; the break-glass channel; `--after-restore` | Not defined for the alpha | M1b | N13: Must | EXC-356, EXC-360 |
| Single outbound HTTP client with SSRF protection | None of the surfaces that the threat model lists under "Outgoing HTTP" exists at the alpha | M1b | N14: Must | EXC-330 |
| Ingest rate limits, trusted proxies, daily byte quota | Body limit, JSON depth limit and read timeouts | M1b | N15: Must | EXC-357 |
| Full upgrade test, backup and restore documentation, restore drill | The `migrate` command and a minimal upgrade test from the release candidate | M1b | N12: Must | EXC-411, EXC-414 |
| Deployment profiles, reference SLOs, 5 SLIs | None | M1b | N20 (S, M): Must; N20 (measured numbers): Must at M1c | EXC-430, EXC-431, EXC-433 |
| Reference HA deployment | Two replicas are exercised in tests only (EXC-197) | M1b | Part of N20 | EXC-416 |
| Public benchmark | Ingest p99 is measured on a development machine and recorded (EXC-152) | M1c | N7: Should (specification) at M1b, Must at M1c | EXC-432, EXC-521 |
| Network test for "no telemetry" | The commitment in `GOVERNANCE.md` | M1b | N22 (network test): Must | EXC-333 |
| Helm chart | Compose, and the binary with systemd | M2 | Not a numbered requirement | EXC-675 |
| Incidents, roles, dedicated channels, workflows, outgoing webhooks | None | M2 | C1 to C3, C5 (engine), F3: Must | Section M2 of the backlog |
| Terraform provider | The API and `apply` | M3 | F7: Must | EXC-742 |
| Alerts by email; Microsoft Teams | None | M3 | A7, B10: Could | EXC-761, EXC-762 |
| Mobile app with push | None | M4 | B11: Must | Section M4 of the backlog |
| Status page, postmortems, analytics | None | M5 | C7, D1, D2, D3: Must | Section M5 of the backlog |
| Synthetic checks, SLOs, AI features | None | M6 | D5: Should; A8, E1 to E3: Could | Section M6 of the backlog |

## Limits the alpha states to its users

| Limit | Source |
| --- | --- |
| Do not use the alpha as the only paging tool | ROADMAP.md, "Versions and labels"; EXC-269 |
| Telegram and email only | EXC-286 |
| Telegram does not override a phone's silent mode and does not replace an urgent channel | [ADR-0018](../adr/0018-chat-model-telegram-and-slack.md), "Limits stated to users" |
| API tokens have no scope and no expiry until M1b | [ADR-0030](../adr/0030-authentication-in-first-releases.md), "Consequences" |
| Email does not count as a verified paging channel | EXC-178 |
| Back up before upgrading; any release train may break compatibility | EXC-269; ROADMAP.md, "Versions and labels" |

## Exit criteria

The exit criteria of M1a are in ROADMAP.md, "M1a Alpha (v0.2.0, pre-release)", and are not repeated here. EXC-283 copies them into a go/no-go file. This page changes none of them.

## Where the sources disagree

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| Whether `/metrics` and the `migrate` command are required at the alpha | implementation-analysis.md, section 3, MoSCoW row M1a, column Should: "N10 (`/metrics`), N12 (`migrate` command)" | backlog.md: EXC-267 and EXC-252 have priority P0, and "P0: Needed for an exit criterion of the milestone, or a Must requirement". ROADMAP.md, M1a: "A minimal upgrade test passes from the release candidate onward (EXC-271)" | Source B for the scope: both are in the alpha. The MoSCoW level in the requirement set stays Should until the project owner changes it |
| How much of N15 the alpha has | implementation-analysis.md, section 3: "N15 (body limit)" and "M1a (body size), M1b" | backlog.md, EXC-154: "1 MiB body limit, JSON depth limit, read timeouts" | Source B: the alpha has all three. Rate limits and quotas stay at M1b |
| How the token reaches the ingest endpoint | system-analysis.md, A1: "Each integration has its own webhook URL with a token." | implementation-analysis.md, D16: tokens are "accepted in a header, with the URL form kept for sources that cannot set headers" | Source B (EXC-153) |
| Number of roles | system-analysis.md, F5: "Four roles assigned per team" | implementation-analysis.md, section 3: "F5 (2 roles)" at M1a and "F5 (4 roles)" at M3 | Source B |

## Open points

| No. | Point | Why it is open | Who decides |
| --- | --- | --- | --- |
| O1 | Approval of the alpha scope | Owner decision Q10 ("Alpha scope: Telegram only, parity from beta") is due 2027-01-15; the recommendation is to approve | Project owner |
| O2 | What "B1 (minimal)" contains | The sources name the level but not its content. A proposal is in [acceptance-criteria.md](acceptance-criteria.md) | Project owner, with EXC-042 |
| O3 | What "F1 (subset)" contains | Same. A proposal is in [acceptance-criteria.md](acceptance-criteria.md) | Project owner, with EXC-042 |
| O4 | Names and permissions of the 2 roles | The sources name "admin" and speak of "regular members" (EXC-435) but define no permission table. The draft of schema v0 (EXC-103) proposes `admin` and `user` | ADR on authentication (EXC-100); see [requirements-n8-n25.md](requirements-n8-n25.md) |
| O5 | Whether the levels of N10 (`/metrics`) and N12 (`migrate` command) change from Should to Must | See the first row of the table above | Project owner |
