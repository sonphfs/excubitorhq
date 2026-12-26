# Excubitor: system analysis for on-call and incident management

Dec 23, 2026 · @Iam SonPH

**Note (2026-12-24).** Estimates and several design points in this document were revised in [docs/implementation-analysis.md](docs/implementation-analysis.md); where the two differ, that document and [ROADMAP.md](ROADMAP.md) apply. The revised design and technology points follow the implementation analysis and are proposals: the matching [architecture decision records](docs/adr/README.md) have status Proposed and wait for the project owner's confirmation. Only the license terms are decided: Apache-2.0 for code, CC BY 4.0 for documentation, DCO 1.1 for contributions, no CLA. Every date is a target date, not a commitment.

## Summary

Excubitor is an open-source platform that covers the full lifecycle of a production incident: detection, dispatching the on-call responder, coordinating the response, and learning from it. The name Excubitor is a working name and is not final.

The market gap: [Grafana OnCall OSS was archived on 24 March 2026](https://grafana.com/docs/oncall/latest/set-up/open-source/), and the remaining self-hosted options either do only paging, do only coordination, or are too heavy to operate.

Four decisions shape the entire design:

- **One Go binary, and one required dependency: PostgreSQL.** No Redis and no message broker in the default configuration.
- **The alert → page hot path is isolated.** If analytics, AI, or the status page fail, paging keeps running.
- **Reuse first, build second.** Only the parts that are the product's own value are written from scratch: routing, on-call schedules, escalation, and the incident lifecycle.
- **Milestones M0 to M6, each release carrying a maturity label (preview, alpha, beta, stable).** M0 and M1 are estimated at 535.5 person-days.

Compared with existing systems, Excubitor differs in one combination: full-lifecycle scope like OneUptime, a footprint as light as GoAlert, and Telegram on equal footing with Slack. The survey of 16 systems, the acceptance criteria for each requirement, and the sources are in [Excubitor: clarified requirements and differentiators](requirements-and-differentiators.md); the case for investors and contributors is in [Why Excubitor](why-excubitor.md).

## Scope and principles for optimizing effort

The design is comprehensive from the start at the level of the data model and module boundaries; build effort is concentrated on the core, and everything else is reused or deliberately deferred.

**In scope:** alert ingestion and noise reduction, on-call schedules, escalation, multi-channel notifications, incident coordination, status pages, postmortems, analytics, SLOs, an AI assistant, and the platform layer (API, SSO, RBAC, audit, Terraform).

**Out of scope:** collecting metrics, logs, and traces (use the existing Prometheus, Grafana, and OpenTelemetry); full ITSM and ticketing (sync with Jira, GitHub, and Linear only); a CMDB; a chat tool of its own.

Six principles that cut effort without cutting scope:

1. **One binary, one database.** This removes the operational and integration-testing work for Redis or a broker entirely.
2. **Open standards instead of proprietary formats.** Alertmanager-style webhooks for alerts, iCal for schedules, OIDC for login, OpenAPI for the API.
3. **Integrations are data, not code.** Each alert source is a payload-mapping template; adding a new source does not require a rebuild.
4. **ChatOps first, web second.** Slack and Telegram are the primary interface during incident response, so in the early phases the web UI only needs the configuration part.
5. **API-first, with code generated from the spec.** The server stubs and web client are generated from a single OpenAPI file; the CLI and Terraform provider are hand-written, calling a Go client generated from the spec.
6. **Deliberate deferral.** The mobile app, SAML, multi-region, and AI have extension points in the design but are not built until their phase.

## Users and use cases

Seven roles use the system, and each has one primary surface; this determines which interface needs to be built first.

| Role | Primary need | Primary surface |
| --- | --- | --- |
| On-call engineer | Get paged at the right time with enough context; ack or escalate within seconds | Chat, phone |
| Team lead | Build schedules, approve shift swaps, balance on-call load | Web |
| Incident commander | Assign roles, coordinate, post progress updates | Chat |
| SRE, platform | Configure routing and integrations as code | API, Terraform |
| Engineering manager | Metrics, postmortems, action item tracking | Web |
| Stakeholder, customer | Know how the service is doing | Status page |
| Admin | SSO, permissions, audit | Web |

Main use cases:

1. **UC-01** An alert automatically reaches whoever is on call and escalates if nobody acks.
2. **UC-02** The on-call responder acks, resolves, snoozes, or reassigns directly from chat or phone.
3. **UC-03** Build multi-layer rotating schedules with overrides and shift swaps.
4. **UC-04** Declare an incident, assign roles, and open a dedicated channel.
5. **UC-05** Update stakeholders and the status page during the response.
6. **UC-06** Write the postmortem from the timeline and track action items until they are closed.
7. **UC-07** Reduce noise with grouping, silences, and maintenance windows.
8. **UC-08** Detect jobs that die silently using heartbeats.
9. **UC-09** Manage the entire configuration with Terraform.
10. **UC-10** Migrate from PagerDuty, Opsgenie, and Grafana OnCall.

The diagram below places the system among the people and external systems it talks to.

![System context diagram](docs/diagrams/system-context.svg)

Editable source: [system-context.drawio](docs/diagrams/system-context.drawio). Generated by `tools/diagrams/generate.py`.

## Functional requirements

The system has 6 modules with 42 requirements, plus 7 additional requirements (group N) proposed after surveying existing systems; P0 is required for the module to be usable, P1 is needed for serious production use, and P2 is an extension. The priority and original phase columns are kept for reference only. The last column gives the current plan: the milestone of each requirement, taken from the MoSCoW table in [docs/implementation-analysis.md](docs/implementation-analysis.md) (section 3). A milestone with no word after it is a Must; a narrowed scope is in parentheses. The schedule is in [ROADMAP.md](ROADMAP.md).

### A. Signals

| ID | Function | Priority | Original phase | Milestone (MoSCoW) |
| --- | --- | --- | --- | --- |
| A1 | Receive alerts over webhook: generic, Alertmanager, Grafana | P0 | 1 | M1a |
| A2 | Templates that map any payload to a standard alert | P0 | 1 | M1a |
| A3 | Dedup by fingerprint; grouping by label and time window | P0 | 1 | M1a (dedup); M1b (grouping) |
| A4 | Silences and maintenance windows | P1 | 1 | M1b |
| A5 | Heartbeats: raise an alert when a job does not send its signal on time | P1 | 1 | M1c |
| A6 | Alert storm protection: per-service limits, collapsed into a single page | P1 | 2 | M1c Could; M2 |
| A7 | Receive alerts by email | P2 | 3 | M3 Could; M4 Could |
| A8 | Synthetic checks: HTTP, TCP, TLS certificate expiry | P2 | 6 | M6 Could |

### B. Dispatch

| ID | Function | Priority | Original phase | Milestone (MoSCoW) |
| --- | --- | --- | --- | --- |
| B1 | Service catalog: services, teams, owners, tiers | P0 | 1 | M1a (minimal); M1b |
| B2 | Multi-layer rotating on-call schedules, time zones, handoff times | P0 | 1 | M1a (one layer); M1b (multiple layers) |
| B3 | Overrides and shift swaps | P0 | 1 | M1a (override); M1c (shift swap) |
| B4 | Multi-step escalation policies with repeats | P0 | 1 | M1a |
| B5 | Routing by label, severity, and working hours | P0 | 1 | M1a (default route per integration); M1b (full routing) |
| B6 | Slack, Telegram, and email channels | P0 | 1 | M1a (Telegram, email); M1b (Slack) |
| B7 | Personal notification rules by urgency | P1 | 1 | M1b Should; M1c |
| B8 | SMS and voice calls through Twilio | P1 | 1 | M1c (voice); M1c Should (SMS) |
| B9 | Export on-call schedules as iCal | P1 | 1 | M1c Should; M2 Should |
| B10 | Microsoft Teams | P2 | 3 | M3 Could; M4 Could |
| B11 | Mobile app with push that overrides silent mode | P1 | 4 | M4 |

### C. Incident coordination

| ID | Function | Priority | Original phase | Milestone (MoSCoW) |
| --- | --- | --- | --- | --- |
| C1 | Declare an incident from an alert, chat, or the web; severity and status | P0 | 2 | M2 |
| C2 | Roles: incident commander, comms lead, scribe | P0 | 2 | M2 |
| C3 | Automatic chat channel creation; automatically recorded timeline | P0 | 2 | M2 |
| C4 | Runbooks attached to services | P1 | 2 | M2 Should |
| C5 | Workflows: when event X happens, perform action Y | P1 | 2 | M2 (engine); M2 Should (remaining actions); M3 |
| C6 | Periodic reminders for the incident commander to post updates | P2 | 2 | M2 Could; M3 Could |
| C7 | Public and internal status pages with subscribers | P1 | 5 | M5 |

### D. Learning

| ID | Function | Priority | Original phase | Milestone (MoSCoW) |
| --- | --- | --- | --- | --- |
| D1 | Postmortems generated from the timeline, with templates and a review step | P1 | 5 | M5 |
| D2 | Action items synced two-way with Jira, GitHub, and Linear | P1 | 5 | M5 (GitHub); M5 Should (Jira); M5 Could (Linear) |
| D3 | Analytics: MTTA, MTTR, frequency by service, on-call load per person | P1 | 5 | M5 |
| D4 | On-call compensation report | P2 | 5 | M5 Could |
| D5 | SLOs, error budgets, burn-rate alerts | P2 | 6 | M6 Should |

### E. AI

| ID | Function | Priority | Original phase | Milestone (MoSCoW) |
| --- | --- | --- | --- | --- |
| E1 | Incident summary for people who have just joined the channel | P2 | 6 | M6 Could |
| E2 | Suggestions of similar incidents and related runbooks | P2 | 6 | M6 Could |
| E3 | Postmortem draft from the timeline | P2 | 6 | M6 Could |

### F. Platform

| ID | Function | Priority | Original phase | Milestone (MoSCoW) |
| --- | --- | --- | --- | --- |
| F1 | Complete REST API, described with OpenAPI | P0 | 1 | M0 (skeleton); M1a (subset); M1b |
| F2 | Every table has `organization_id` from the start | P0 | 1 | M0 |
| F3 | Outgoing webhooks, HMAC-signed | P1 | 2 | M1c Could; M2 |
| F4 | OIDC login | P0 | 3 | M1c (login, linked by `iss` and `sub`); M3 (group mapping) |
| F5 | Team-scoped RBAC | P0 | 3 | M1a (2 roles); M3 (4 roles) |
| F6 | Audit log | P1 | 3 | M1b (writes, N25); M3 (full) |
| F7 | Terraform provider | P1 | 3 | M3 |
| F8 | Migration tool from PagerDuty, Opsgenie, and Grafana OnCall | P1 | 3 | M2 Could; M3 Should |

### N. Additional requirements after the survey

These seven requirements are proposals; they have not been approved and are not included in the effort estimate.

| ID | Function | Priority | Original proposed phase | Milestone (MoSCoW) |
| --- | --- | --- | --- | --- |
| N1 | Alert ingestion endpoint compatible with PagerDuty Events API v2 | P1 | 1 | M1c Should; M2 Should |
| N2 | Configuration importer for Opsgenie and Grafana OnCall, split out of F8 so it can be done early | P1 | 1 | M1b (Grafana OnCall importer); M1b Should (Opsgenie JSON importer) |
| N3 | ChatOps parity between Slack and Telegram as a release criterion | P0 | 1 and 2 | M1b |
| N4 | Push through ntfy or Gotify as a notifier, with no need for the project's relay | P1 | 1 | M1b (ntfy); M1b Could (Gotify) |
| N5 | Provider interface for SMS and voice calls, not hard-wired to Twilio | P1 | 1 (interface), 3 (second provider) | M1c; M3 Should (second provider) |
| N6 | Written commitment: SSO, RBAC, audit log, and Terraform always stay in the open-source edition | P0 | Before any code is written | M0 |
| N7 | Public, reproducible benchmark: minimum resources, p99 latency, ingest throughput | P1 | 1 | M1b Should (specification); M1c |

## Detailed feature descriptions

Each requirement is described in terms of what it does for the user; where it differs from existing systems, that is stated at the end of the cell. The default values (thresholds, time limits) are proposals and have not been confirmed by benchmarks or by users.

Three concepts are used consistently: an **alert group** is the unit that gets paged (multiple alerts with the same fingerprint are merged into one); an **incident** is the unit that gets coordinated, is declared by a person or a workflow, and can have multiple alert groups attached; alert severity (critical, warning, info) is independent of incident severity (SEV1–SEV4).

### A. Signals

| ID | Description |
| --- | --- |
| A1 | Each integration has its own webhook URL with a token. The source sends alerts there, and the system writes them to the database before returning 202, so no alert is lost if the process crashes. Alertmanager, Grafana, and generic formats are built in. |
| A2 | A template maps any payload to a standard alert made up of `title`, `severity`, `status`, `labels`, and `fingerprint`. Adding a new source means writing a template, not rebuilding. A payload that cannot be mapped is still stored and reported to the integration's owner. |
| A3 | Alerts with the same fingerprint are merged into one alert group and only increment a counter, so 1,000 identical alerts result in a single page. A duplicate alert that arrives within 5 minutes of a resolve reopens the old group, to guard against flapping. |
| A4 | A silence suppresses pages matching a label filter for a period of time and is created on the spot. A maintenance window is attached to a service, is scheduled in advance, and can recur. Suppressed alerts still appear in the UI; if one is still firing when the suppression expires, it pages. |
| A5 | A periodic job sends a signal to a heartbeat URL. If no signal arrives within the interval plus a grace period, an alert is raised and goes through normal routing; when the signal returns, the alert resolves itself. |
| A6 | When a service produces more than 10 new alert groups in 5 minutes, subsequent groups are rolled into a single summary page instead of paging for each one. The on-call responder gets one call that includes the count, not hundreds of calls. |
| A7 | Each integration has an email address that receives alerts, for sources that cannot send webhooks. The subject and body of the message go through the same template mechanism. |
| A8 | Periodic checks of HTTP, TCP, and TLS certificate expiry run from the deployment itself, a single vantage point. Three consecutive failures raise an alert through routing. Probing from multiple regions is out of scope. |

### B. Dispatch

| ID | Description |
| --- | --- |
| B1 | The service catalog records the owning team, tier, default escalation policy, and runbook. Every alert and incident is tied to a service, so it is always clear who is responsible. |
| B2 | An on-call schedule is made of multiple layers, with upper layers overriding lower ones; each layer rotates daily, weekly, or on a custom cycle and can be restricted to time-of-day windows. The schedule stores rules rather than individual shifts, so editing a schedule does not require regenerating data. Gaps with nobody on call are flagged to the team lead 24 hours in advance. |
| B3 | An override lets one person cover a shift for a period of time and takes effect immediately. A shift swap is two people exchanging two shifts and requires the other party's agreement. Both can be done entirely in chat. |
| B4 | An escalation policy has multiple steps; each step targets an on-call schedule, a person, a whole team, or a chat channel, with a wait time of 1–60 minutes. If nobody acks, it moves to the next step; when the steps run out, it repeats up to 5 times and then notifies the team's shared channel. |
| B5 | A route selects an escalation policy by label, severity, and the team's working hours; the first matching rule wins, and there is always a default route. Low-severity alerts outside working hours are held until working hours begin. A preview command shows "who would this alert page". |
| B6 | Notifications go out through Slack, Telegram, and email, with ack, resolve, and snooze buttons right in the message. Telegram is supported on equal footing with Slack; most of the systems surveyed either send to Telegram one-way only or do not support it. |
| B7 | Each person sets their own sequence of channels and delays for two urgency levels, high and low: for example, Telegram immediately, then a voice call after 3 minutes. High urgency must have at least one channel. |
| B8 | SMS and voice calls go through a Twilio account that the operator brings. Ack by replying to the SMS or pressing a key during the call. |
| B9 | Each on-call schedule and each person has an iCal link that can be subscribed to from Google Calendar, Outlook, or Apple Calendar. |
| B10 | Notifications plus ack and resolve actions in Microsoft Teams. |
| B11 | iOS and Android apps receive push notifications that override silent mode. iOS requires Apple to grant the Critical Alerts entitlement; the official build goes through an open-source relay that can be self-hosted. |

### C. Incident coordination

| ID | Description |
| --- | --- |
| C1 | Declare an incident from an alert group, from chat, or from the web, with severity SEV1–SEV4 and five statuses from Triage to Reviewed. An alert does not become an incident on its own unless a workflow is configured to do that. |
| C2 | Three roles: incident commander, comms lead, and scribe. Only the incident commander is required; the person who declares the incident holds that role until it is handed over. Every role change is recorded in the timeline. |
| C3 | Each incident has its own place for discussion: a Slack channel, or a topic in the team's Telegram supergroup. The timeline automatically records changes to status, severity, and roles, attached alerts, and pinned messages. None of the systems in the survey coordinates incidents in Telegram. |
| C4 | A runbook is attached to a service and is pinned automatically in the incident channel when the incident moves to Investigating. |
| C5 | Workflows take the form "when X, do Y" with a fixed set of triggers and actions: send a message, page a schedule, create a ticket, call a webhook, update the status page. No arbitrary code is run; a failed workflow does not block the incident. |
| C6 | The system reminds the incident commander to post a progress update at regular intervals, less often once the incident is Mitigated. |
| C7 | Public and internal status pages, with components mapped to services. Public updates are always sent by a person pressing send. Subscribers receive updates by email, webhook, or RSS. The status page keeps serving when the paging process is down. |

### D. Learning

| ID | Description |
| --- | --- |
| D1 | A postmortem draft is built from the incident's timeline using a template and goes through a review step before it is closed. It is created automatically for SEV1 and SEV2. |
| D2 | Action items sync title, status, and assignee with Jira, GitHub Issues, and Linear. When the two sides disagree, the external ticketing system wins. |
| D3 | MTTA is measured from the first notification to the ack; MTTR is measured from the creation of the alert group or the declaration of the incident to the resolve. Frequency by service and on-call load per person are included as well. All of these are queries on `timeline_event`; there is no separate data pipeline. |
| D4 | A report of on-call hours broken down by weekday, weekend, and public holiday, plus the number of out-of-hours pages, exported as CSV. It does not calculate pay. |
| D5 | Define SLOs, track error budgets, and alert when the budget burn rate exceeds a threshold. |

### E. AI

| ID | Description |
| --- | --- |
| E1 | Summarizes how the incident has unfolded for people who have just joined the channel. |
| E2 | Suggests similar past incidents and related runbooks, found with pgvector inside PostgreSQL itself. |
| E3 | Drafts a postmortem from the timeline for the author to edit. |

All three are off by default. The operator chooses the model, using an API key or a self-hosted endpoint; when they are off, no requests go out.

### F. Platform

| ID | Description |
| --- | --- |
| F1 | Everything that can be done in the UI can be done through the REST API, which is described with OpenAPI 3.1. The web client is generated from this same spec; the CLI and Terraform provider are hand-written, calling a Go client generated from the spec. |
| F2 | Every table carries `organization_id` from the start. One organization per installation until 1.0; `organization_id` is in every unique key and composite foreign key. |
| F3 | Outgoing webhooks for alert and incident events, HMAC-signed, with retries and backoff. This is also how notification channels are added outside the core. |
| F4 | OIDC login. SAML and LDAP go through Dex or Keycloak placed in front. |
| F5 | Four roles assigned per team: admin, team manager, on-call responder, viewer. People outside a team cannot edit that team's schedules and policies. GoAlert has only two roles, user and admin. |
| F6 | Records who changed what and when, for every configuration change. Part of the open-source edition; OneUptime keeps its audit log in the Enterprise edition. |
| F7 | An official Terraform provider, hand-written and calling a Go client generated from the OpenAPI spec, that manages the entire configuration. GoAlert has only a community provider; Keep has none. |
| F8 | Imports users, teams, schedules, escalation policies, services, and integrations from PagerDuty, Opsgenie, and Grafana OnCall. History is not carried over; the tool prints a table mapping old webhook URLs to new ones. |

### N. Additional requirements

| ID | Description |
| --- | --- |
| N1 | A source that currently sends to PagerDuty only needs its URL and key changed to send to Excubitor, with no other changes to the configuration on the source side. |
| N2 | A standalone Opsgenie capture tool ships in M0 (v0.1.0); the Grafana OnCall importer is a Must at beta; the importer for saved Opsgenie JSON is a Should at beta. |
| N3 | A release passes only when every row of the [table of ChatOps actions](docs/specs/chatops.md#actions-of-each-release) whose release has come works in Slack and in Telegram, or the table says what is different and why. |
| N4 | Push to phones through self-hosted ntfy or Gotify, with no dependency on the project's relay. Grafana OnCall OSS users lost push when Grafana's relay was cut off. |
| N5 | SMS and voice calls go through a provider interface, so that providers other than Twilio can be added in markets where Twilio's coverage is poor. |
| N6 | A document in the repo commits that SSO, RBAC, the audit log, and Terraform will never move to a paid edition. |
| N7 | A public benchmark suite that anyone can rerun, covering the three numbers that are currently design targets: minimum resources, p99 latency, and ingest throughput. |

## Non-functional requirements

The most important requirement is to not lose an alert as long as PostgreSQL does not lose committed data, and never go silent when the system itself fails. The numbers below are design targets and need benchmarks to confirm them.

| Category | Target |
| --- | --- |
| No lost alerts | Write to the DB before returning 2xx; at-least-once processing |
| Latency from alert to first notification | p99 under 10 seconds, excluding the channel provider |
| Hot path availability | Reference SLO: Single profile 99.5% per month (not a commitment); HA profile 99.95% per month |
| Ingest throughput | 500 alerts/second on one 2 vCPU node |
| Notification delivery | Retries with backoff, automatic switch to a fallback channel; each notification created exactly once, sent at least once |
| HA | Stateless replicas; no leader for correctness; timer table scanned every second |
| Recovery | RPO under 1 minute, RTO under 5 minutes with a Postgres standby |
| Self-monitoring | Exposes `/metrics`; sends a heartbeat to an external check |
| Security | Secrets encrypted at rest; scoped tokens; rate limiting; every configuration change audited |
| Privacy | Phone numbers are visible only to the account owner and admins |
| Installation | Two commands, `init` then `up`; a separate `migrate` command; Helm chart at M2 |
| Minimum resources | The all-in-one deployment runs on 1 vCPU and 512 MB of RAM |
| UI languages | English and Vietnamese |
| Data retention | Raw alert payloads are kept for 90 days; incidents, timelines, and audit logs are kept indefinitely; both are configurable |

How these targets are measured: p99 latency is measured from `received_at` to the request being sent to the channel provider, at a background load of 50 alerts/second. Availability is measured with one synthetic alert every 30 seconds that travels the full hot path. The 500 alerts/second throughput is sustained for 10 minutes with ingest p99 under 200 ms. "Created exactly once" means one notification per 7-part idempotency key (alert group, escalation run, loop number, step, person, channel, position in the personal rule).

## Overall architecture

Excubitor is a single Go binary that is started by role. A small deployment runs all four roles in one process; a large deployment splits out each role and scales horizontally.

![Architecture diagram: four roles and the PostgreSQL queues](docs/diagrams/architecture.svg)

Editable source: [architecture.drawio](docs/diagrams/architecture.drawio). Generated by `tools/diagrams/generate.py`.

+ Excubitor: one binary, four roles
  + ingest · receive webhooks · write to the DB before · returning 202
  + engine · normalize, dedup · alert group state, routing · escalation, timers
  + notifier · send from the outbox, retry · switch to fallback channel · lease on `sending`
  + api · REST API, web UI · inbound chat gateway
+ Alert sources · Alertmanager, Grafana, webhook
+ Notification channels · Slack, Telegram, email, SMS, push
+ PostgreSQL · data, hot path queues (inbox, timer, outbox)
+ Off the hot path · background jobs on River, analytics, status page, AI
+ Alert sources → ingest
+ ingest → engine
+ engine → notifier
+ notifier → Notification channels
+ Notification channels → api
+ Excubitor: one binary, four roles ↔ PostgreSQL
+ PostgreSQL → Off the hot path

An alert travels left to right through `ingest`, `engine` and `notifier`, and `api` serves the REST API, the web UI and inbound chat actions; all state lives in PostgreSQL, so if any replica dies, another replica picks up exactly where it left off.

- **Write first, process later.** Ingest only authenticates and writes, so it keeps up during an alert storm.
- **The queue lives in Postgres.** The hot path queues are domain tables in PostgreSQL (inbox, timer, outbox); River handles background work only.
- **No leader is needed for correctness.** A timer table is scanned every second and rows are claimed with `FOR UPDATE SKIP LOCKED`.
- **Everything off the hot path is kept away from paging.** Background jobs, analytics, the status page, and AI share the database, but each role has its own connection pool and statement timeout, so a slow query or a failure there does not block paging.
- **A path to scale under heavy load.** Split the roles into separate processes and add read replicas for reporting.

The two reference deployment profiles differ only in how many copies run and how PostgreSQL is protected; the binary and the schema are the same.

![Deployment profiles: Single and HA](docs/diagrams/deployment-profiles.svg)

Editable source: [deployment-profiles.drawio](docs/diagrams/deployment-profiles.drawio). Generated by `tools/diagrams/generate.py`.

## Core data model

The model revolves around four clusters: organization and people, signals, dispatch, and incidents. Every table carries `organization_id`, which is in every unique key and composite foreign key; one organization per installation until 1.0.

| Cluster | Entities | Main contents |
| --- | --- | --- |
| Organization | `organization`, `user`, `team`, `team_member` | Identity, role within the team, time zone, contact channels |
| Organization | `service` | Name, owning team, tier, default escalation policy, runbook |
| Signals | `integration` | Source type, token, mapping template, target service |
| Signals | `alert_event` | Raw payload and normalized form; append-only |
| Signals | `alert_group` | Fingerprint, status, repeat count, who acked; the unit that gets paged |
| Signals | `silence`, `heartbeat` | Label filter and time range; heartbeat interval and deadline |
| Dispatch | `route` | Conditions on label, severity, and time of day; points to an escalation policy |
| Dispatch | `schedule`, `rotation`, `override` | Per-layer rotation rules, list of people, override ranges |
| Dispatch | `escalation_policy`, `escalation_step` | Step order, target (schedule, person, team), wait time, repeat count |
| Dispatch | `notification_rule`, `notification` | Personal rules; a log of each send with its `idempotency_key` |
| Incidents | `incident`, `incident_role` | Severity, status, affected services, chat channel, who holds which role |
| Incidents | `timeline_event` | Every change and important message; append-only |
| Incidents | `postmortem`, `action_item` | Content, review status, link to the external ticket |
| Platform | `api_token`, `audit_log`, `workflow` | Token scopes; who changed what and when; triggers and actions |

The entity relationship diagram below shows how the entities in the table connect. Relationships are derived from the table above; columns are limited to the ones this document names, and the full schema is defined when the migrations are written in M0 and M1a. Every table also carries `organization_id`, omitted here for readability.

```mermaid
erDiagram
    organization ||--o{ user : "has"
    organization ||--o{ team : "has"
    team ||--o{ team_member : "has"
    user ||--o{ team_member : "is"
    team ||--o{ service : "owns"
    service ||--o{ integration : "receives from"
    service }o--|| escalation_policy : "default policy"
    service ||--o{ heartbeat : "watched by"
    organization ||--o{ silence : "defines"
    integration ||--o{ alert_event : "produces"
    alert_group ||--|{ alert_event : "groups"
    service ||--o{ alert_group : "has"
    route }o--|| escalation_policy : "points to"
    escalation_policy ||--|{ escalation_step : "ordered steps"
    escalation_step }o--o| schedule : "targets"
    escalation_step }o--o| user : "targets"
    escalation_step }o--o| team : "targets"
    schedule ||--|{ rotation : "layers"
    schedule ||--o{ override : "overrides"
    rotation }o--o{ user : "lists"
    user ||--o{ notification_rule : "configures"
    alert_group ||--o{ alert_group_timer : "schedules"
    alert_group ||--o{ notification : "pages through"
    user ||--o{ notification : "receives"
    incident }o--o{ alert_group : "attaches"
    incident ||--o{ incident_role : "assigns"
    user ||--o{ incident_role : "holds"
    incident ||--o{ timeline_event : "records"
    incident ||--o| postmortem : "reviewed in"
    postmortem ||--o{ action_item : "tracks"
    user ||--o{ api_token : "owns"
    organization ||--o{ audit_log : "records"
    organization ||--o{ workflow : "defines"

    user {
        string time_zone
        string contact_channels
    }
    service {
        string name
        string tier
        string runbook
    }
    integration {
        string source_type
        string token "stored as a hash"
        string mapping_template
    }
    alert_event {
        json raw_payload
        json normalized
        timestamp received_at
    }
    alert_group {
        string fingerprint
        string status "firing, acknowledged, snoozed, resolved"
        boolean suppressed
        int repeat_count
    }
    alert_group_timer {
        string kind
        timestamp due_at
        timestamp executed_at
    }
    escalation_step {
        int step_order
        duration wait_time
        int repeat_count
    }
    notification {
        string idempotency_key "unique, 7 parts"
        string status "pending, sending, sent, failed"
        string channel
        timestamp lease_expires_at
    }
    incident {
        string severity
        string status
        string chat_channel
    }
```

Four modeling choices that reduce effort later on:

- **Page per `alert_group`, not per `alert_event`.** A thousand alerts with the same fingerprint result in only one page.
- **On-call schedules store rules, not individual shifts.** Who is on call is computed at query time from `rotation` and `override`, so editing a schedule does not require regenerating data.
- **`timeline_event` is the single source for postmortems and analytics.** No separate data pipeline is needed; MTTA and MTTR are queries on this table.
- **`notification` has a unique key on a 7-part `idempotency_key`.** Even if two replicas process the same escalation step, the notification is created only once.

## Main processing flows

Two flows determine the product's value: alert to page, and the incident lifecycle.

### Alert to page

1. The source sends a webhook to `/v1/integrations/{token}/alerts`.
2. Ingest authenticates the token, writes the `alert_event` (the inbox row), and returns 202 after the commit.
3. The engine normalizes the payload with the integration's template and computes the fingerprint.
4. If the fingerprint matches an open `alert_group`: increment the counter and stop.
5. If it matches a silence or maintenance window: the alert group is still always created (step 7); suppressed is a flag evaluated when a notification is created.
6. Routing selects the service and escalation policy.
7. Create an `alert_group` in the firing state and schedule the first escalation step.
8. When a step comes due: compute who is on call from the schedule, apply personal notification rules, and create the `notification` records.
9. The notifier sends and records the result; on failure it retries, and when retries are exhausted it switches to the fallback channel.
10. On ack: cancel the pending steps. On wait timeout with no ack: move to the next step. When the steps run out: repeat, then notify the team's shared channel.
11. The source sends resolved, or the on-call responder resolves: close the group.

The sequence diagram shows the same flow with the transaction boundaries: each numbered block commits on its own, so a crash between blocks loses nothing that was acknowledged to the source.

```mermaid
sequenceDiagram
    autonumber
    participant S as Alert source
    participant I as ingest
    participant DB as PostgreSQL
    participant E as engine
    participant N as notifier
    participant C as Channel
    participant R as Responder
    participant A as api

    S->>I: POST /v1/integrations/{token}/alerts
    I->>DB: authenticate token, INSERT alert_event
    DB-->>I: commit
    I-->>S: 202 Accepted
    Note over I,DB: received_at is set here. Latency is measured from it.

    E->>DB: read inbox batch in arrival order
    E->>E: normalize with the mapping template, compute fingerprint
    alt fingerprint matches an open alert group
        E->>DB: increment repeat_count
    else new fingerprint
        E->>DB: routing selects service and escalation policy
        E->>DB: INSERT alert_group (firing), notifications of step 1, timer for step 2
        Note over E,DB: One transaction. The first step does not wait for a timer.
    end

    N->>DB: claim notification, pending to sending with a lease
    N->>DB: check the alert group is still firing
    N->>C: send
    C-->>N: accepted
    N->>DB: mark sent
    C->>R: page

    alt responder acknowledges
        R->>C: press Ack
        C->>A: callback
        A->>DB: alert_group to acknowledged, DELETE pending timers
    else no ack before the step timer is due
        E->>DB: claim due timer with FOR UPDATE SKIP LOCKED
        E->>DB: compute who is on call, INSERT notifications of the next step
    end

    S->>I: resolved event
    E->>DB: alert_group to resolved, DELETE timers
```

Escalation is the loop inside that flow. The flowchart shows the decisions taken each time a step comes due.

```mermaid
flowchart TD
    start(["Escalation step is due"]) --> open{"Alert group<br/>still firing?"}
    open -->|"no"| stop(["Stop: nothing to send"])
    open -->|"yes"| target["Resolve the step target:<br/>schedule, person or team"]
    target --> who["Compute who is on call now<br/>from rotation and override"]
    who --> rules["Apply each person's<br/>notification rules"]
    rules --> supp{"Group suppressed by a<br/>silence or maintenance window?"}
    supp -->|"yes"| hold["Create no notification.<br/>A timer fires when the silence ends"]
    supp -->|"no"| create["Create notification rows<br/>unique 7-part idempotency key"]
    create --> send["notifier sends,<br/>retries on failure"]
    send --> delivered{"Accepted by<br/>the channel?"}
    delivered -->|"no, retries exhausted"| fallback["Switch to the<br/>fallback channel"]
    fallback --> wait
    delivered -->|"yes"| wait["Wait for the step's wait time"]
    wait --> acked{"Acknowledged<br/>in time?"}
    acked -->|"yes"| cancel(["Delete pending timers.<br/>Escalation stops"])
    acked -->|"no"| more{"More steps<br/>in the policy?"}
    more -->|"yes"| next["Schedule the next step"]
    next --> start
    more -->|"no"| rep{"Repeat count<br/>left?"}
    rep -->|"yes"| again["Start the policy again<br/>from step 1, next loop number"]
    again --> start
    rep -->|"no"| shared(["Notify the team's<br/>shared channel"])
```

States of an `alert_group`: firing → acknowledged → resolved. Snoozed returns to firing when the snooze expires. Acknowledged returns to firing if the auto-unacknowledge timeout passes without a resolve.

![Alert group state machine](docs/diagrams/alert-group-states.svg)

Editable source: [alert-group-states.drawio](docs/diagrams/alert-group-states.drawio).

```mermaid
stateDiagram-v2
    [*] --> firing : first event with a new fingerprint
    firing --> firing : event with the same fingerprint, repeat_count + 1
    firing --> acknowledged : responder acks
    firing --> snoozed : responder snoozes
    snoozed --> firing : snooze expiry timer
    acknowledged --> firing : acknowledgement expiry timer, no resolve
    firing --> resolved : source sends resolved, or responder resolves
    acknowledged --> resolved : source sends resolved, or responder resolves
    snoozed --> resolved : source sends resolved, or responder resolves
    resolved --> [*]

    note right of firing
        Escalation runs only in this state.
        suppressed is a flag on the group, not a state.
        It is checked when a notification would be created.
    end note
    note right of resolved
        A later event with the same fingerprint
        opens a new alert group.
    end note
```

Each notification has its own small state machine, which is what makes a retry after a crash safe.

![Notification state machine](docs/diagrams/notification-states.svg)

Editable source: [notification-states.drawio](docs/diagrams/notification-states.drawio).

```mermaid
stateDiagram-v2
    [*] --> pending : engine creates the row, unique idempotency key
    pending --> sending : notifier claims the row and takes a lease
    sending --> sent : channel accepted the message
    sending --> sending : lease expired, another replica claims the row
    sending --> pending : send failed, retry with backoff
    sending --> failed : retries exhausted
    failed --> [*] : a notification on the fallback channel is created
    sent --> [*]

    note right of sending
        Before sending, notifier checks that
        the alert group is still firing.
    end note
```

The complete transition tables for both machines are a condition for accepting [ADR-0008](docs/adr/0008-alert-group-state-machine-silence-snooze.md); the diagrams show the transitions this document and the ADRs already state.

### Incident lifecycle

| Status | Meaning | What the system does automatically |
| --- | --- | --- |
| Triage | Just declared, severity not yet clear | Creates the chat channel, invites the service's on-call responder, attaches related alerts |
| Investigating | An incident commander is in place; the cause is being investigated | Pins the runbook, starts periodic update reminders |
| Mitigated | Impact has stopped; the root cause is not yet fixed | Updates the status page, lowers the reminder frequency |
| Resolved | Fully fixed | Closes related alerts, creates a postmortem draft for SEV1 and SEV2 |
| Reviewed | Postmortem approved, action items have owners | Archives the chat channel, computes metrics |

Every status transition writes a `timeline_event` and can trigger a workflow. An incident can return to Investigating from Mitigated or Resolved if it recurs.

```mermaid
stateDiagram-v2
    [*] --> Triage : incident declared
    Triage --> Investigating : incident commander assigned
    Investigating --> Mitigated : impact has stopped
    Mitigated --> Resolved : root cause fixed
    Resolved --> Reviewed : postmortem approved, action items have owners
    Mitigated --> Investigating : incident recurs
    Resolved --> Investigating : incident recurs
    Reviewed --> [*]

    note right of Triage
        Creates the chat channel, invites the on-call
        responder, attaches related alerts.
    end note
    note right of Resolved
        Closes related alerts. Creates a postmortem
        draft for SEV1 and SEV2.
    end note
```

## Integrations and API

The core knows only two interfaces: an alert source is a template, and a notification channel is a send function. Every specific integration lives outside the core, so the community can contribute without touching the hot path.

| Direction | Integration | Approach |
| --- | --- | --- |
| Inbound | Alertmanager, Grafana, generic webhook | Built-in templates, M1a |
| Inbound | CloudWatch, Datadog, Zabbix, Sentry, email | Additional templates, open to community contributions |
| Outbound | Slack, Telegram, email | Notifiers in the core |
| Outbound | SMS, voice calls | Twilio; users bring their own account |
| Outbound | Mobile push | FCM and APNs through an open-source relay that can be self-hosted |
| Outbound | Any other channel | Out-of-process notifier over an HMAC-signed webhook |
| Two-way | Slack, Telegram | ChatOps: ack, resolve, declare an incident, shift swap |
| Two-way | Jira, GitHub Issues, Linear | Action item sync |
| Identity | OIDC | SAML and LDAP go through Dex or Keycloak placed in front |
| Configuration | Terraform provider, CLI | Hand-written, calling a Go client generated from the OpenAPI spec |

API conventions:

- REST with JSON, version in the path (`/v1`), described with OpenAPI 3.1.
- Scoped tokens; an integration's token can only send alerts.
- Cursor-based pagination; an `Idempotency-Key` header for every write.
- Outgoing webhooks carry an HMAC signature and retry with backoff.

## Tech stack: build or reuse

Only five components need to be written from scratch; the rest are existing libraries and standards. The maintenance status of each library needs to be rechecked when the project starts.

**Build (the product's own value):** the routing engine, the on-call schedule calculator, the escalation state machine, the incident lifecycle, and a small workflow engine.

| Component | Choice | Reason |
| --- | --- | --- |
| Backend | Go | One static binary, good concurrency, familiar to the infrastructure community |
| Database | PostgreSQL 16 or later | Data and queues in one place |
| Job queue | River for background work only; hot path on domain tables | Runs on Postgres; no job per event on the hot path |
| DB access | pgx and sqlc | Hand-written SQL, generated Go code, no ORM |
| API | chi and oapi-codegen | Spec first; server stubs and clients are generated |
| Mapping templates | CEL (cel-go) | Safe expressions, no arbitrary code execution |
| Schedule recurrence | Recurrence written in-house; an RRULE library only for iCal | Rules in local time with an IANA time zone; `rrule-go` is no longer maintained |
| Login | go-oidc | One protocol; SAML and LDAP are delegated to Dex |
| Web | React, TypeScript, Vite, TanStack Query, shadcn/ui | API client generated from the spec; ready-made components |
| Mobile | Flutter | One codebase for iOS and Android |
| Chat | slack-go, Telegram Bot API | The official or most widely used SDK |
| Observability | Prometheus client, OpenTelemetry SDK | Industry standards |
| Similar-incident search | pgvector | No new database added for AI |
| Packaging | Docker image and Compose; Helm chart at M2 | The three most common ways to install |

## Roadmap and effort estimate

This section used to hold a six-phase plan estimated at 46–58 person-weeks. That estimate is withdrawn: the schedule is in [ROADMAP.md](ROADMAP.md) and the task list in [docs/backlog.md](docs/backlog.md). The backlog holds 407 tasks and 1,144.5 person-days across milestones M0 to M6: M0 129.5, M1 406 (535.5 together) and M2 to M6 609, the last a lower bound with no independent estimate. With 1 full-time engineer from 2027-01-04 the target dates are v0.1.0 (the Opsgenie raw capture tool, with no paging feature) on 2027-03-03 with medium confidence, alpha (v0.2.0) on 2028-08-15 and beta (v0.3.0) on 2029-10-09, both with low confidence. These are target dates, not commitments. Phase numbers that remain elsewhere in this document refer to the original plan (1 paging core, 2 incident coordination, 3 platform, 4 mobile, 5 learning, 6 extensions); milestones M0 to M6 replace them.

The three choices that save the most effort:

- **ChatOps first** lets most of the incident-response web UI be deferred until after M2.
- **Template-based integrations** turn each new alert source from a few days of coding into a few hours of configuration.
- **Code generation from OpenAPI** produces the server stubs, the web client and the Go client that the hand-written CLI and Terraform provider call.

M3 comes before M4: M4 starts only when there are at least 2 maintainers and a named owner for the Apple and Google accounts and the push relay.

Group N is placed in the milestones by the MoSCoW table in [docs/implementation-analysis.md](docs/implementation-analysis.md) (section 3). The Opsgenie shutdown date of 2027-04-05 is 13 weeks and 60 working days from the start date 2027-01-04, and M0 alone needs 129.5 person-days, so no paging release fits before that date. The implementation analysis proposes, pending the project owner's confirmation, to target only the raw capture tool (v0.1.0) before the deadline.

## Risks and open decisions

The biggest risk is scope: this is the workload of a commercial product, so the core must be small and solid, and the extensions must be something the community can build.

| Risk | Consequence | Mitigation |
| --- | --- | --- |
| Scope exceeds what a small team can deliver | The project is left unfinished, with no usable release | Each milestone ships a release with a maturity label; integrations are open to the community |
| The paging system itself fails | An incident happens and nobody is paged | Run multiple replicas; heartbeat to an external check; fallback channels |
| Duplicate or missed sends when running multiple replicas | On-call responders lose trust | 7-part idempotency key; lease on `sending`; testing with two replicas from M0 |
| Shifts computed incorrectly because of time zones and daylight saving time | The wrong person is paged | Rules stored in local time with an IANA time zone; instants in UTC; property-based tests for the schedule calculator |
| The push relay becomes a central point of dependency | Self-hosted users lose push if the relay stops | Open-source relay that can be self-hosted; Telegram as an alternative channel |
| SMS and voice call costs and regulations vary by country | Unusable in some markets | Users bring their own provider account; an interface for adding providers |
| Slack changes its API or tightens limits | ChatOps is disrupted | A chat abstraction layer; Telegram on equal footing from the start |

Decisions to settle before any code is written:

- [ ] Project name and GitHub organization name (Excubitor, `excubitorhq` or `excubitor-ops`)
- [x] License: Apache-2.0 for code, CC BY 4.0 for documentation, DCO 1.1 for contributions, no CLA (decided)
- [ ] True multi-tenancy, or one organization per deployment. Proposed in [docs/implementation-analysis.md](docs/implementation-analysis.md), pending the project owner's confirmation: one organization per installation until 1.0
- [ ] CEL or Go templates for payload mapping
- [ ] Flutter or React Native for mobile
- [ ] Sustainability model: purely community, or with a cloud edition as well
- [ ] Whether to target Opsgenie users before the 5 April 2027 deadline. Proposed in [docs/implementation-analysis.md](docs/implementation-analysis.md), pending the project owner's confirmation: no replacement before 2027-04-05; only the raw capture tool is targeted before the deadline
- [ ] Build new, or contribute to GoAlert or Fluidify Regen
- [ ] Whether the first target users use Telegram or Slack
- [ ] Approve requirement group N and the default values in the detailed feature descriptions section
