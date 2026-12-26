# Excubitor: clarified requirements and differentiators versus existing systems

Dec 24, 2026 · @Iam SonPH

## Summary

Excubitor is differentiated by a combination that no maintained open-source system offers in full: it covers the full incident lifecycle, runs as one binary with PostgreSQL as the only dependency, and treats Telegram on an equal footing with Slack. Each element on its own has already been done somewhere; Excubitor is currently only a design, with no code yet.

- **Broad scope, light to operate.** GoAlert is just as light but only does paging. OneUptime is full-featured but needs PostgreSQL, ClickHouse, Valkey and at least 8 GB of RAM.
- **Telegram is a primary interface, not just a notification channel.** None of the systems surveyed coordinates incidents in Telegram; most only send one-way messages or do not support it at all.
- **Self-hosted, no per-user pricing.** Commercial services have list prices of 20–45 USD per user per month for on-call plus incident coordination, and none has a self-hosted edition.
- **Timing.** Grafana OnCall OSS was archived on 24 March 2026; Opsgenie shuts down for good on 5 April 2027.

This document supplements the system analysis dated 23 December 2026 and keeps that document's requirement IDs unchanged.

**Note on status.** The milestones (M0 to M6), the MoSCoW priorities and the design and technology points in this document follow [docs/implementation-analysis.md](docs/implementation-analysis.md) and [ROADMAP.md](ROADMAP.md). They are proposals: every ADR in [docs/adr/](docs/adr/README.md) has the status Proposed, and these points wait for the project owner's confirmation. Only the license terms are decided: Apache-2.0 for code, CC BY 4.0 for documentation, DCO 1.1 and no CLA. Every date is a target date, not a commitment.

## Existing systems

The market falls into three groups, and each leaves a different gap for anyone who wants to self-host: the lightweight group lacks features, the full-featured group is heavy or discontinued, and the commercial group cannot be self-hosted.

| Group | System | Status as of December 2026 | Gap |
| --- | --- | --- | --- |
| Open source, paging only | [GoAlert](https://github.com/target/goalert) | Still maintained, slow to release: v0.35.0 on 21 September 2026, nearly a year after the previous release | No incident coordination, status page or postmortems; no Telegram, no Teams; only two roles, user and admin |
| Open source, paging only | [Grafana OnCall OSS](https://github.com/grafana/oncall) | Archived on 24 March 2026; the relay for SMS, voice calls and push was cut off the same day | No more patches; a production deployment needs Grafana, Celery, Redis, RabbitMQ and MySQL |
| Open source, alert processing only | [Keep](https://github.com/keephq/keep) | Acquired by Elastic in May 2025; still releasing, but activity is low | No on-call schedules or escalation; has to be paired with a separate paging tool |
| Open source, coordination only | [Netflix Dispatch](https://github.com/Netflix/dispatch) | Archived in September 2025 | Paging has to rely on PagerDuty or Opsgenie |
| Open source, full lifecycle | [OneUptime](https://github.com/OneUptime/oneuptime) | Very active: release 18.7.6 on 18 December 2026 | Heavy: 7 or more containers, 16 GB of RAM recommended; audit log and custom roles belong to the Enterprise edition; Telegram only sends one way |
| Open source, full lifecycle | [Fluidify Regen](https://github.com/FluidifyAI/Regen) | New: created in February 2026, v1.3.0 on 9 November 2026, 97 stars | Also needs Redis; the README does not mention a status page, Terraform or heartbeats; mobile push is in the cloud edition only |
| Source-available | [IncidentRelay](https://github.com/roxy-wi/IncidentRelay) | New: created in April 2026, v2.7.0 on 21 December 2026 | Elastic License 2.0, not open source by the OSI definition; the README does not mention a status page or postmortems |
| Commercial | [PagerDuty](https://www.pagerduty.com/pricing/), [incident.io](https://incident.io/pricing), [Rootly](https://rootly.com/pricing), [FireHydrant](https://firehydrant.com/pricing/), [Better Stack](https://betterstack.com/pricing) | PagerDuty changed its plans on 3 November 2026; Freshworks completed its acquisition of FireHydrant in January 2026 | SaaS only; priced per user; no Telegram integration in the official catalog |
| Commercial | [Opsgenie](https://www.atlassian.com/licensing/opsgenie) | Sales ended on 4 June 2025; shuts down for good on 5 April 2027, and data not yet moved to Jira Service Management will be deleted | Users have no choice but to migrate within a little over three months |
| Commercial | [Grafana Cloud IRM](https://grafana.com/pricing/) | Successor to OnCall and Incident, available only on Grafana Cloud | No self-hosting; Telegram can ack alerts but does not coordinate incidents |

The Regen and IncidentRelay features in this document are taken from each project's README and have not been tried out.

## Feature comparison

Of the five self-hostable systems that are still maintained, only OneUptime has paging, coordination, a status page and postmortems all together, and only GoAlert runs on PostgreSQL alone; Excubitor aims for both at once. The Excubitor column gives the planned milestone from [ROADMAP.md](ROADMAP.md); nothing has been built yet.

### Self-hostable systems

| Criterion | Excubitor (planned) | GoAlert | OneUptime | Regen | IncidentRelay | Keep |
| --- | --- | --- | --- | --- | --- | --- |
| License | Apache-2.0 | Apache-2.0 | Apache-2.0, with Enterprise parts | AGPL-3.0 | Elastic License 2.0 | MIT, with Enterprise parts |
| Runtime dependencies | PostgreSQL | PostgreSQL | PostgreSQL, ClickHouse, Valkey | PostgreSQL, Redis | SQLite or PostgreSQL, several worker processes | One SQL database, 3 containers |
| On-call schedules and escalation | M1a; multi-layer schedules in M1b | Yes | Yes | Yes | Yes | No |
| Alert dedup and grouping | Dedup in M1a, grouping in M1b | Dedup by key | Yes | Yes | Yes | Yes, its main strength |
| Heartbeat | M1c | Yes | Yes | Not mentioned | Yes | None found |
| Incident coordination: dedicated channel, roles, timeline | M2 | No | Yes | Yes | Partial | Basic, no roles |
| Status page | M5 | No | Yes | Not mentioned | Not mentioned | No |
| Postmortem | M5 | No | Yes | AI-drafted | Not mentioned | No |
| Telegram | Ack in M1a, incident coordination in M2 | Not supported | One-way send | Yes, extent unclear | Has ack and resolve buttons | One-way send |
| Terraform provider | M3 | Community version only | Yes | Not mentioned | Yes | No |
| Mobile app | M4 | None found | Yes | Push in the cloud edition only | Push via the browser | None found |
| SSO login | OIDC: sign-in in M1c, group mapping in M3 | OIDC | SAML, OIDC | SAML | OIDC, SAML | OIDC |

### Commercial services

A team of 20 pays roughly 4,800–10,800 USD a year at list price for on-call plus incident coordination, before add-ons.

| Service | Price for on-call plus coordination (USD/user/month) | Charged separately or on a higher plan | Self-hosted | Telegram |
| --- | --- | --- | --- | --- |
| [PagerDuty](https://www.pagerduty.com/pricing/incident-management/) | 21 billed annually, 25 billed monthly (Professional) | AIOps, AI, status page, runbook automation: add-ons with no published price | No | No native integration |
| [incident.io](https://incident.io/pricing) | 25–29 (Team), 45 (Pro) | On-call is a 10–20 add-on; SAML from Pro up; customer-facing status pages on Enterprise only | No | No |
| [Rootly](https://rootly.com/pricing) | 40 (20 for coordination plus 20 for on-call) | AI SRE is quoted separately | No | No |
| [FireHydrant](https://firehydrant.com/pricing/) | 25 billed annually (Pro) | SMS and voice calls charged separately; AI on Enterprise only | No | No |
| [Better Stack](https://betterstack.com/pricing) | 29 billed annually, 34 billed monthly | Okta and Azure SSO at 5 per user; audit log at 208–250 per month | No | No |
| [Grafana Cloud IRM](https://grafana.com/pricing/) | 20 per active user, after the first 3 users | AI at 20 per AI user | No | Yes: ack, resolve and silence alerts |
| [Jira Service Management](https://www.atlassian.com/collections/service/pricing) | 21.50 (Standard), 55.28 (Premium) | Heartbeats and AIOps on Premium; SAML SSO needs a separate subscription | There is a Data Center edition; whether it includes on-call is unverified | Not checked |
| [ilert](https://www.ilert.com/pricing) | 19 (Pro), 39 (Scale) | | No | Yes, notifications |

The Telegram column says "No" when the service's official integration catalog does not mention Telegram; it is not based on a statement from the vendor.

## Key differentiators

Excubitor has six differentiators; the first two are the main reasons to choose it over GoAlert or OneUptime. Each one is tied to the requirements that must hold for it to stay true.

### 1. The full incident lifecycle on one binary and one database

- **Excubitor:** paging, coordination, status page and postmortems in one Go binary; the only required dependency is PostgreSQL; the all-in-one deployment targets 1 vCPU and 512 MB of RAM.
- **Existing systems:** GoAlert also needs only PostgreSQL but stops at paging. OneUptime is full-featured but [recommends 16 GB of RAM and 8 cores, with a minimum of 8 GB](https://oneuptime.com/docs/installation/docker-compose). Regen also needs Redis.
- **Requirements that must hold:** the minimum-resource target and "two commands, `init` then `up`" in the non-functional requirements; no required dependency is added in any milestone.

### 2. Telegram on an equal footing with Slack

- **Excubitor:** ack, resolve, snooze, shift swap and declare an incident directly in Telegram; each incident has its own topic in the team's supergroup.
- **Existing systems:** none of the systems surveyed coordinates incidents in Telegram. GoAlert does not support it ([request open since November 2025](https://github.com/target/goalert/issues/4435)); OneUptime and Keep only send one way; Grafana Cloud IRM and IncidentRelay have ack buttons for alerts but stop there; PagerDuty, incident.io, Rootly, FireHydrant and Better Stack do not have it in their integration catalogs.
- **Requirements that must hold:** B6, UC-02, C1, C3. Criterion: N3, checked with the [table of ChatOps actions](docs/specs/chatops.md).

### 3. Paging does not depend on the rest of the system

- **Excubitor:** the alert-to-page hot path needs only ingest, worker, scheduler, notifier and PostgreSQL. If analytics, the status page, AI or the web UI fail, paging keeps running; the system sends its own heartbeat out to an external check endpoint.
- **Existing systems:** the degree of isolation in each system could not be verified, so this is a design commitment of Excubitor, not a verified weakness of the others.
- **Requirements that must hold:** the reference SLO of the HA profile (99.95%), self-monitoring, and the M1b criteria "two replicas: 0 duplicates and 0 losses in 100 consecutive runs" and "20 rounds of `kill -9`, 0 alerts lost, duplicates not above the number of in-flight requests".

### 4. No per-user pricing, no gated administration features

- **Excubitor:** SSO, RBAC, audit log and Terraform are in the open-source edition (F4–F7).
- **Existing systems:** commercial services cost 20–45 USD per user per month; incident.io offers SAML from the Pro plan up, and Better Stack charges 208–250 USD per month for the audit log. On the self-hosted side, OneUptime keeps [audit log, custom roles and SCIM in the Enterprise edition](https://oneuptime.com/docs/self-hosted/enterprise).
- **Requirements that must hold:** the license is decided (Apache-2.0, DCO 1.1, no CLA); [GOVERNANCE.md](GOVERNANCE.md) states that SSO, RBAC, the audit log and the Terraform provider always belong to the open-source project. The sustainability model is still an open decision. If there is a paid cloud edition, it must be stated clearly which features will never be gated.

### 5. Configuration as code, integrations as data

- **Excubitor:** a hand-written Terraform provider and CLI on a client generated from the OpenAPI spec; a new alert source is a template, with no rebuild needed.
- **Existing systems:** GoAlert only has a community-written provider; Keep has none; Regen does not mention one. OneUptime and IncidentRelay have providers.
- **Requirements that must hold:** F1, F7, A2; the M3 criterion "rebuild the entire configuration with Terraform".

### 6. A migration path for Opsgenie, Grafana OnCall and PagerDuty users

- **Excubitor:** a tool that imports users, teams, schedules, escalation policies, services and integrations from the three systems (F8).
- **Existing systems:** Regen also advertises importers from all three, so this is a necessary condition rather than a unique point.
- **Requirements that must hold:** under the plan in [ROADMAP.md](ROADMAP.md), which is proposed and pending the project owner's confirmation, no release replaces Opsgenie before 2027-04-05. A standalone capture tool (N23, v0.1.0) has a target date of 2027-03-03; the Grafana OnCall importer is a Must at beta (M1b). See additional requirement N2.

## Clarified requirements

The original analysis has 42 functional requirements; the 27 below could still be read in more than one way, and each is given one settled interpretation and one measurable acceptance criterion. The default values are proposals and have not been confirmed by benchmarks or by users. Requirement IDs are kept as in the original.

Three concepts are used consistently across all the requirements:

- **Alert group** is the unit that gets paged: multiple alert events with the same fingerprint are merged into one group.
- **Incident** is the unit that gets coordinated: it is declared by a person or a workflow, and several alert groups can be attached to it. An alert group does not become an incident on its own.
- **Alert severity** (critical, warning, info) is set by the sending source; **incident severity** (SEV1–SEV4) is chosen by the person who declares the incident. The two scales are independent.

### A. Signals

| ID | What was unclear | Settled interpretation | Acceptance criterion |
| --- | --- | --- | --- |
| A2 | Which fields a template can map | It must produce `title`, `severity`, `status` (firing or resolved), `labels` and `fingerprint`; `description` and `links` are optional. A payload that cannot be mapped is still stored and creates a warning-level alert for the integration owner | A malformed payload is not lost and does not return a 5xx |
| A3 | What the fingerprint is computed from; whether a closed group is reopened | By default, a hash of the integration plus the set of labels chosen by the template. An alert with the same fingerprint that arrives within 5 minutes after resolve reopens the old group (to prevent flapping); after that, a new group is created | 1,000 events with the same fingerprint in 60 seconds create 1 group and 1 page, with the counter at 1,000 |
| A4 | How a silence differs from a maintenance window; what happens on expiry | Silence: a label filter, created on the spot, with an expiry. Maintenance window: tied to a service, scheduled in advance, can recur. Suppressed alerts are still recorded and shown in the UI. If an alert is still firing at expiry, it pages | An alert that is still firing is paged within 60 seconds after the silence expires |
| A5 | What a late heartbeat turns into | Each heartbeat has an interval and a grace period. Once overdue, it raises an alert that goes through routing like any other alert; when the signal is received again, the alert resolves itself | Stop a test job: the alert appears within interval + grace period + 30 seconds |
| A6 | What threshold counts as an alert storm | By default, more than 10 new groups for one service in 5 minutes. From the 11th group on, groups are not paged individually but merged into one summary page whose count is updated | 200 new groups in 5 minutes create at most 11 pages for that service |
| A8 | Where synthetic checks run from | From the deployment itself, a single measurement point. Measuring from multiple regions is out of scope | An HTTP check that fails 3 times in a row raises an alert through routing |

### B. Dispatch

| ID | What was unclear | Settled interpretation | Acceptance criterion |
| --- | --- | --- | --- |
| B2 | What "multiple layers" means; what happens when a schedule has a gap | An upper layer overrides the layers below it. Each layer rotates daily, weekly or on a custom cycle, and can be restricted to a time window (follow-the-sun). A gap with nobody on call: that escalation step is skipped immediately, and the team lead is warned 24 hours in advance | The API returns the correct on-call responder for any point in the next 90 days, including across daylight saving changes |
| B3 | How an override differs from a shift swap; who approves | Override: one person covers a period of time, effective immediately. Shift swap: two people exchange two shifts, and the other party has to agree. Team lead approval is a per-team option, off by default | A shift swap is completed entirely in chat, without opening the web UI |
| B4 | What an escalation step points to; limits | Targets: an on-call schedule, a person, a whole team, a chat channel. Wait time of 1–60 minutes. The whole policy repeats 0–5 times. When the repeats run out: notify the team's general channel and mark the group as unclaimed | Simulated-time test: the right person, at the right minute, at every step |
| B5 | Several rules match; no rule matches; whose "working hours" | Rules are ordered, and the first matching rule wins. Every organization must have a default route. Working hours follow the calendar and time zone of the team that owns the service. Low-urgency alerts outside working hours are held until the start of the next working hours | No alert ends up in a state with no route; there is a preview command, "who will this alert page" |
| B7 | How many levels of "urgency" there are; whether a user can turn off all notifications | Two levels, high and low, decided by the route. Each person sets their own sequence of channels and delays for each level. The high level must have at least one channel | The system refuses to save a configuration that leaves no channel for the high level |
| B8 | How ack works over SMS and voice calls | Reply to the SMS with a code, or press a key during the call. The operator brings their own Twilio account | An ack by keypress cancels the pending steps within 5 seconds |
| B11 | What push that "breaks through silent mode" needs | iOS needs Apple to grant the app the Critical Alerts entitlement; Android uses a high-priority notification channel. The official build goes through the project's relay; anyone who builds their own applies for the entitlement themselves | A push to a device with Do Not Disturb turned on still rings |

### C. Incident coordination

| ID | What was unclear | Settled interpretation | Acceptance criterion |
| --- | --- | --- | --- |
| C1 | Whether an alert becomes an incident on its own | No. An incident is declared by a person (from an alert, chat or the web) or by an explicitly configured workflow. The default scale is SEV1–SEV4 and can be renamed | Declaring from an alert group automatically attaches that group and its service |
| C2 | Whether one person can hold several roles | Yes. Only the incident commander is required; the person who declares the incident holds this role until it is handed over | Every role change is recorded in the timeline |
| C3 | "Automatically create a chat channel" on Telegram | Slack: create a dedicated channel for each incident. Telegram: create a topic in a preconfigured supergroup, because a bot cannot create a group by itself | A new incident has its own place for discussion within 5 seconds on both platforms |
| C3 | What the timeline records automatically | Changes of status, severity and roles; alerts that are attached; messages that are pinned or marked with a reaction. The full conversation is not recorded | A postmortem can be built from the timeline with no manual entry |
| C5 | How powerful workflows are | A fixed set of triggers and actions; conditions are written in the same expression language as templates. No arbitrary code execution, no loops. Actions: send a message, page a schedule, create a ticket, call a webhook, update the status page | A failing workflow does not block incident state transitions |
| C7 | How the status page connects to incidents | Components map to services. Public updates are always sent by a person clicking send, never posted automatically. Internal pages require login. Subscribers receive updates by email, webhook or RSS | The status page keeps serving when the paging process is stopped |

### D and E. Learning, AI

| ID | What was unclear | Settled interpretation | Acceptance criterion |
| --- | --- | --- | --- |
| D2 | Which fields "two-way sync" covers | Title, status, assignee. When they diverge, the external ticket system wins | Closing the ticket in Jira closes the action item within 5 minutes |
| D3 | Which points MTTA and MTTR are measured from | MTTA: from the first notification sent to the ack. MTTR: from the creation of the alert group or the declaration of the incident to resolve. Computed separately for alert groups and for incidents | Both metrics can be reproduced with one query on `timeline_event` |
| D4 | What the on-call compensation report contains | On-call hours by weekday, weekend and holiday; the number of pages received outside working hours. CSV export. It does not calculate pay | The whole team's total on-call hours match the schedule as it actually ran |
| E1–E3 | Where incident data goes | Off by default. The operator chooses the model: a provider's API key or a self-hosted endpoint. Every AI result is a draft that needs human review | When AI is off, no request goes out |

### F. Platform

| ID | What was unclear | Settled interpretation | Acceptance criterion |
| --- | --- | --- | --- |
| F2 | Whether it is multi-tenant | The data model is ready for multiple organizations; the first release runs one organization per deployment, and the UI has no organization switcher | Every query filters by `organization_id`, verified by automated tests |
| F5 | Which roles RBAC has | Four roles: admin, team manager, on-call responder, viewer. Permissions are attached per team; viewers see incidents and schedules but not phone numbers | Someone outside a team cannot edit that team's schedules and policies |
| F8 | What a migration carries over | Users, teams, schedules, escalation policies, services, integrations. Alert and incident history is not carried over. Webhook URLs change; the tool prints a table of old URLs to new ones | Import a sample export: the schedule for the next 30 days matches the old system |

### Non-functional requirements

| Item | What was unclear | Settled measurement |
| --- | --- | --- |
| p99 latency under 10 seconds | Measured from where to where, and at what load | From the moment 202 is returned to the moment the request is sent to the channel provider, at a background load of 50 alerts/second |
| 99.95% availability | Measured with what | One synthetic alert every 30 seconds travels the whole hot path; any minute with no notification within 60 seconds counts as a failed minute |
| 500 alerts/second | For how long, and at what ingest latency | Sustained for 10 minutes, ingest p99 under 200 ms, no events lost |
| No duplicate sends | Scope of the commitment | One notification per 7-part key (alert group, escalation run, loop, step, person, channel, position in the person's notification rules); created exactly once, sent at least once. Duplicates caused by the channel provider's own resends are outside the commitment |
| Data retention | Not stated in the original | Raw alert payloads are kept for 90 days; incidents, timelines and audit logs are kept indefinitely; both are configurable |

## Additional requirements

The seven requirements below are not in the original and are proposed so that the differentiators hold up against what competitors already have. N2 affects the roadmap the most because it is tied to a fixed deadline. Priority and milestone follow the MoSCoW table in section 3 of [docs/implementation-analysis.md](docs/implementation-analysis.md), which also adds 18 new requirements, N8 to N25.

| ID | Requirement | Rationale | Priority (MoSCoW) | Proposed milestone |
| --- | --- | --- | --- | --- |
| N1 | An alert intake endpoint compatible with PagerDuty Events API v2 | Sources that currently send to PagerDuty only need to change the URL and the key; IncidentRelay already has this | Should | M1c |
| N2 | Configuration importers for Opsgenie and Grafana OnCall, split out of F8 | Opsgenie shuts down on 5 April 2027; no importer is planned before that deadline, so the standalone capture tool (N23) comes first | Must (Grafana OnCall), Should (Opsgenie JSON) | M1b; the capture tool N23 in M0 |
| N3 | ChatOps parity between Slack and Telegram is a release criterion | Differentiator 2 is only true when no action is missing on Telegram | Must | From M1b (beta) |
| N4 | Push via ntfy or Gotify as a notifier, with no need for the project's relay | Grafana OnCall OSS users lost push when Grafana's relay was cut off; Regen's push is in the cloud edition only | Must (ntfy), Could (Gotify) | M1b |
| N5 | A provider interface for SMS and voice calls, not hard-wired to Twilio | GoAlert only supports Twilio; OneUptime supports 13 providers, including SMPP and SIP | Must (interface), Should (second provider) | M1c (interface), M3 (second provider) |
| N6 | A written commitment: SSO, RBAC, audit log and Terraform always stay in the open-source edition | Differentiator 4; self-hosted competitors still gate the audit log | Must | M0 |
| N7 | A public, reproducible benchmark: minimum resources, p99 latency, ingest throughput | The numbers are currently design targets; differentiator 1 needs real measurements | Should (specification), then Must | M1b (specification), M1c |

## Where Excubitor falls short

The biggest weakness is that Excubitor does not exist yet, while OneUptime already covers almost the entire scope and Regen has been heading in the same architectural direction since February 2026.

| Shortfall | Compared with | Consequence for positioning |
| --- | --- | --- |
| No code yet; the backlog holds 1,144.5 person-days | Every system in the survey | Every comparison above sets a plan against a real product |
| Status page and postmortems do not arrive until M5 | OneUptime already has both | In M0–M4, Excubitor is only ahead of GoAlert and does not yet match OneUptime in scope |
| The mobile app arrives in M4; before that it relies on Telegram, SMS and voice calls | OneUptime, PagerDuty, incident.io, Grafana Cloud IRM | Teams that do not use Telegram or Slack will lack a reliable urgent channel |
| Microsoft Teams is a Could in M3 | OneUptime, incident.io, Rootly | Hard to get into enterprises that use Teams |
| AI covers only summaries, suggestions and postmortem drafts, in M6 | PagerDuty, incident.io, Rootly and Better Stack all sell AI agents that investigate incidents | Does not compete in the AI SRE segment; it should be stated clearly that this is a deliberate choice |
| Does not collect metrics, logs or traces | OneUptime and Better Stack bundle monitoring as well | Anyone who needs a single tool that also covers monitoring will choose them instead |
| SAML and LDAP have to go through Dex or Keycloak | OneUptime, Regen and IncidentRelay have SAML built in | One more component to operate, which runs against differentiator 1 |
| Same direction as Regen: Go, PostgreSQL, full lifecycle, importers from the three systems | Regen | The remaining differences are no Redis requirement, deeper Telegram support, a status page and Terraform |

## Open questions

The four questions below came out of the survey and need someone to decide; the six open decisions in the original analysis stay as they are.

- [ ] Do we target Opsgenie users before the 5 April 2027 deadline? Proposed in [docs/implementation-analysis.md](docs/implementation-analysis.md), pending the project owner's confirmation: no. Only a data capture tool (v0.1.0, target date 2027-03-03) is targeted before the deadline.
- [ ] Build from scratch, or contribute to GoAlert (adding Telegram and coordination) or to Regen (removing Redis, adding a status page)? This document assumes building from scratch.
- [ ] Are the first target users teams on Telegram or teams on Slack? The answer decides which platform is completed first in M1. Proposed in [docs/implementation-analysis.md](docs/implementation-analysis.md), pending the project owner's confirmation: Telegram at M1a, Slack on par from M1b.
- [ ] Do the default values in the clarified requirements section (alert storm threshold, group reopen window, payload retention period) match how the target teams actually operate?

## Sources

The pages below were accessed on 24 December 2026. The information about Regen and IncidentRelay consists of claims made in their READMEs and has not been tested.

- GoAlert: [repo](https://github.com/target/goalert), [installation guide](https://github.com/target/goalert/blob/master/docs/getting-started.md), [v0.35.0 release](https://github.com/target/goalert/releases/tag/v0.35.0), [Telegram request #4435](https://github.com/target/goalert/issues/4435)
- Grafana OnCall OSS: [archived repo](https://github.com/grafana/oncall), [maintenance mode announcement](https://grafana.com/blog/2025/03/11/grafana-oncall-maintenance-mode/), [Telegram in Grafana Cloud IRM](https://grafana.com/docs/grafana-cloud/alerting-and-irm/irm/integrations/chat-and-collaboration/telegram/), [Grafana pricing](https://grafana.com/pricing/)
- Keep: [repo](https://github.com/keephq/keep), [Elastic's announcement](https://www.elastic.co/blog/elastic-and-keep-join-forces), [Telegram provider](https://docs.keephq.dev/providers/documentation/telegram-provider)
- OneUptime: [repo](https://github.com/OneUptime/oneuptime), [Docker Compose installation](https://oneuptime.com/docs/installation/docker-compose), [Enterprise edition](https://oneuptime.com/docs/self-hosted/enterprise), [Telegram](https://oneuptime.com/docs/en/self-hosted/telegram-integration), [SMS and voice call providers](https://oneuptime.com/docs/en/self-hosted/sms-and-call-providers)
- Netflix Dispatch: [archived repo](https://github.com/Netflix/dispatch)
- Fluidify Regen: [repo](https://github.com/FluidifyAI/Regen)
- IncidentRelay: [repo](https://github.com/roxy-wi/IncidentRelay), [license](https://github.com/roxy-wi/IncidentRelay/blob/main/LICENSE)
- Opsgenie: [Atlassian's end-of-service schedule](https://www.atlassian.com/licensing/opsgenie); [Jira Service Management pricing](https://www.atlassian.com/collections/service/pricing)
- Pricing: [PagerDuty](https://www.pagerduty.com/pricing/incident-management/), [incident.io](https://incident.io/pricing), [Rootly](https://rootly.com/pricing), [FireHydrant](https://firehydrant.com/pricing/), [Better Stack](https://betterstack.com/pricing), [ilert](https://www.ilert.com/pricing)
- FireHydrant: [Freshworks' announcement](https://www.freshworks.com/theworks/company-news/freshworks-firehydrant-acquisition/)
- Telegram: [Bot API](https://core.telegram.org/bots/api), the `createForumTopic` method and the `can_manage_topics` permission
