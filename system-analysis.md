# Excubitor: system analysis for on-call and incident management

Dec 23, 2026 · @Iam SonPH

## Summary

Excubitor is an open-source platform that covers the full lifecycle of a production incident: detection, dispatching the on-call responder, coordinating the response, and learning from it. The name Excubitor is a working name and is not final.

The market gap: [Grafana OnCall OSS was archived on 24 March 2026](https://grafana.com/docs/oncall/latest/set-up/open-source/), and the remaining self-hosted options either do only paging, do only coordination, or are too heavy to operate.

Four decisions shape the entire design:

- **One Go binary, and one required dependency: PostgreSQL.** No Redis and no message broker in the default configuration.
- **The alert → page hot path is isolated.** If analytics, AI, or the status page fail, paging keeps running.
- **Reuse first, build second.** Only the parts that are the product's own value are written from scratch: routing, on-call schedules, escalation, and the incident lifecycle.
- **Six phases, each shipping a release that is usable in production.** The paging core is estimated at 10–12 weeks for one full-time engineer.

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
5. **API-first, with code generated from the spec.** The server stubs, web client, CLI, and Terraform provider are all generated from a single OpenAPI file.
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

## Functional requirements

The system has 6 modules with 42 requirements, plus 7 additional requirements (group N) proposed after surveying existing systems; P0 is required for the module to be usable, P1 is needed for serious production use, and P2 is an extension. The phase column matches the roadmap at the end of this document.

### A. Signals

| ID | Function | Priority | Phase |
| --- | --- | --- | --- |
| A1 | Receive alerts over webhook: generic, Alertmanager, Grafana | P0 | 1 |
| A2 | Templates that map any payload to a standard alert | P0 | 1 |
| A3 | Dedup by fingerprint; grouping by label and time window | P0 | 1 |
| A4 | Silences and maintenance windows | P1 | 1 |
| A5 | Heartbeats: raise an alert when a job does not send its signal on time | P1 | 1 |
| A6 | Alert storm protection: per-service limits, collapsed into a single page | P1 | 2 |
| A7 | Receive alerts by email | P2 | 3 |
| A8 | Synthetic checks: HTTP, TCP, TLS certificate expiry | P2 | 6 |

### B. Dispatch

| ID | Function | Priority | Phase |
| --- | --- | --- | --- |
| B1 | Service catalog: services, teams, owners, tiers | P0 | 1 |
| B2 | Multi-layer rotating on-call schedules, time zones, handoff times | P0 | 1 |
| B3 | Overrides and shift swaps | P0 | 1 |
| B4 | Multi-step escalation policies with repeats | P0 | 1 |
| B5 | Routing by label, severity, and working hours | P0 | 1 |
| B6 | Slack, Telegram, and email channels | P0 | 1 |
| B7 | Personal notification rules by urgency | P1 | 1 |
| B8 | SMS and voice calls through Twilio | P1 | 1 |
| B9 | Export on-call schedules as iCal | P1 | 1 |
| B10 | Microsoft Teams | P2 | 3 |
| B11 | Mobile app with push that overrides silent mode | P1 | 4 |

### C. Incident coordination

| ID | Function | Priority | Phase |
| --- | --- | --- | --- |
| C1 | Declare an incident from an alert, chat, or the web; severity and status | P0 | 2 |
| C2 | Roles: incident commander, comms lead, scribe | P0 | 2 |
| C3 | Automatic chat channel creation; automatically recorded timeline | P0 | 2 |
| C4 | Runbooks attached to services | P1 | 2 |
| C5 | Workflows: when event X happens, perform action Y | P1 | 2 |
| C6 | Periodic reminders for the incident commander to post updates | P2 | 2 |
| C7 | Public and internal status pages with subscribers | P1 | 5 |

### D. Learning

| ID | Function | Priority | Phase |
| --- | --- | --- | --- |
| D1 | Postmortems generated from the timeline, with templates and a review step | P1 | 5 |
| D2 | Action items synced two-way with Jira, GitHub, and Linear | P1 | 5 |
| D3 | Analytics: MTTA, MTTR, frequency by service, on-call load per person | P1 | 5 |
| D4 | On-call compensation report | P2 | 5 |
| D5 | SLOs, error budgets, burn-rate alerts | P2 | 6 |

### E. AI

| ID | Function | Priority | Phase |
| --- | --- | --- | --- |
| E1 | Incident summary for people who have just joined the channel | P2 | 6 |
| E2 | Suggestions of similar incidents and related runbooks | P2 | 6 |
| E3 | Postmortem draft from the timeline | P2 | 6 |

### F. Platform

| ID | Function | Priority | Phase |
| --- | --- | --- | --- |
| F1 | Complete REST API, described with OpenAPI | P0 | 1 |
| F2 | Every table has `organization_id` from the start | P0 | 1 |
| F3 | Outgoing webhooks, HMAC-signed | P1 | 2 |
| F4 | OIDC login | P0 | 3 |
| F5 | Team-scoped RBAC | P0 | 3 |
| F6 | Audit log | P1 | 3 |
| F7 | Terraform provider | P1 | 3 |
| F8 | Migration tool from PagerDuty, Opsgenie, and Grafana OnCall | P1 | 3 |

### N. Additional requirements after the survey

These seven requirements are proposals; they have not been approved and are not included in the effort estimate.

| ID | Function | Priority | Proposed phase |
| --- | --- | --- | --- |
| N1 | Alert ingestion endpoint compatible with PagerDuty Events API v2 | P1 | 1 |
| N2 | Configuration importer for Opsgenie and Grafana OnCall, split out of F8 so it can be done early | P1 | 1 |
| N3 | ChatOps parity between Slack and Telegram as a release criterion | P0 | 1 and 2 |
| N4 | Push through ntfy or Gotify as a notifier, with no need for the project's relay | P1 | 1 |
| N5 | Provider interface for SMS and voice calls, not hard-wired to Twilio | P1 | 1 (interface), 3 (second provider) |
| N6 | Written commitment: SSO, RBAC, audit log, and Terraform always stay in the open-source edition | P0 | Before any code is written |
| N7 | Public, reproducible benchmark: minimum resources, p99 latency, ingest throughput | P1 | 1 |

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
| F1 | Everything that can be done in the UI can be done through the REST API, which is described with OpenAPI 3.1. The web client, CLI, and Terraform provider are generated from this same spec. |
| F2 | Every table carries `organization_id` from the start. The first release runs one organization per deployment; adding multi-tenancy later will not require a migration. |
| F3 | Outgoing webhooks for alert and incident events, HMAC-signed, with retries and backoff. This is also how notification channels are added outside the core. |
| F4 | OIDC login. SAML and LDAP go through Dex or Keycloak placed in front. |
| F5 | Four roles assigned per team: admin, team manager, on-call responder, viewer. People outside a team cannot edit that team's schedules and policies. GoAlert has only two roles, user and admin. |
| F6 | Records who changed what and when, for every configuration change. Part of the open-source edition; OneUptime keeps its audit log in the Enterprise edition. |
| F7 | An official Terraform provider generated from the OpenAPI spec that manages the entire configuration. GoAlert has only a community provider; Keep has none. |
| F8 | Imports users, teams, schedules, escalation policies, services, and integrations from PagerDuty, Opsgenie, and Grafana OnCall. History is not carried over; the tool prints a table mapping old webhook URLs to new ones. |

### N. Additional requirements

| ID | Description |
| --- | --- |
| N1 | A source that currently sends to PagerDuty only needs its URL and key changed to send to Excubitor, with no other changes to the configuration on the source side. |
| N2 | The Opsgenie and Grafana OnCall importers are available in phase 1, because Opsgenie shuts down on 5 April 2027 while F8 sits in phase 3. |
| N3 | A release passes only when every ChatOps action available in Slack is also available in Telegram. |
| N4 | Push to phones through self-hosted ntfy or Gotify, with no dependency on the project's relay. Grafana OnCall OSS users lost push when Grafana's relay was cut off. |
| N5 | SMS and voice calls go through a provider interface, so that providers other than Twilio can be added in markets where Twilio's coverage is poor. |
| N6 | A document in the repo commits that SSO, RBAC, the audit log, and Terraform will never move to a paid edition. |
| N7 | A public benchmark suite that anyone can rerun, covering the three numbers that are currently design targets: minimum resources, p99 latency, and ingest throughput. |

## Non-functional requirements

The most important requirement is to never lose an alert and never go silent when the system itself fails. The numbers below are design targets and need benchmarks to confirm them.

| Category | Target |
| --- | --- |
| No lost alerts | Write to the DB before returning 2xx; at-least-once processing |
| Latency from alert to first notification | p99 under 10 seconds, excluding the channel provider |
| Hot path availability | 99.95% per month with 2 or more replicas |
| Ingest throughput | 500 alerts/second on one 2 vCPU node |
| Notification delivery | Retries with backoff, automatic switch to a fallback channel, no duplicate sends |
| HA | Stateless replicas; the scheduler elects a leader with a Postgres advisory lock |
| Recovery | RPO under 1 minute, RTO under 5 minutes with a Postgres standby |
| Self-monitoring | Exposes `/metrics`; sends a heartbeat to an external check |
| Security | Secrets encrypted at rest; scoped tokens; rate limiting; every configuration change audited |
| Privacy | Phone numbers are visible only to the account owner and admins |
| Installation | One Docker Compose command; Helm chart; migrations run automatically at startup |
| Minimum resources | The all-in-one deployment runs on 1 vCPU and 512 MB of RAM |
| UI languages | English and Vietnamese |
| Data retention | Raw alert payloads are kept for 90 days; incidents, timelines, and audit logs are kept indefinitely; both are configurable |

How these targets are measured: p99 latency is measured from the 202 response to the request being sent to the channel provider, at a background load of 50 alerts/second. Availability is measured with one synthetic alert per minute that travels the full hot path. The 500 alerts/second throughput is sustained for 10 minutes with ingest p99 under 200 ms. "No duplicate sends" means one notification per tuple (alert group, step, person, channel).

## Overall architecture

Excubitor is a single Go binary that is started by role. A small deployment runs all four roles in one process; a large deployment splits out each role and scales horizontally.

*Diagram: The alert → page hot path needs only PostgreSQL (architecture · 4 roles in one binary, 1 database)*

+ Excubitor: one binary, four roles
  + api / ingest · receive webhooks · write to the DB before · returning 202
  + worker · normalize, dedup · silence, routing · open alert group
  + scheduler · compute who is on call · time escalations · one leader
  + notifier · send, retry · switch to fallback channel · prevent duplicate sends
+ Alert sources · Alertmanager, Grafana, webhook
+ Notification channels · Slack, Telegram, email, SMS, push
+ PostgreSQL · data, job queue, leader-election lock
+ Off the hot path · web UI, analytics, status page, AI
+ Alert sources → api / ingest
+ api / ingest → worker
+ worker → scheduler
+ scheduler → notifier
+ notifier → Notification channels
+ Excubitor: one binary, four roles ↔ PostgreSQL
+ PostgreSQL → Off the hot path

An alert travels left to right through the four roles; all state lives in PostgreSQL, so if any replica dies, another replica picks up exactly where it left off.

- **Write first, process later.** Ingest only authenticates and writes, so it keeps up during an alert storm.
- **The queue lives in Postgres.** Jobs are enqueued in the same transaction as the data and are not lost when the process crashes.
- **The scheduler has only one leader.** The leader holds an advisory lock; another replica takes over within seconds if the leader is lost.
- **Everything off the hot path is read-only.** The web UI, analytics, status page, and AI share the database, but their failure does not block paging.
- **A path to scale under heavy load.** Split the roles into separate processes, add read replicas for reporting, and optionally use NATS JetStream when the queue outgrows Postgres.

## Core data model

The model revolves around four clusters: organization and people, signals, dispatch, and incidents. Every table carries `organization_id` so that multi-tenancy will not require a migration later.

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

Four modeling choices that reduce effort later on:

- **Page per `alert_group`, not per `alert_event`.** A thousand alerts with the same fingerprint result in only one page.
- **On-call schedules store rules, not individual shifts.** Who is on call is computed at query time from `rotation` and `override`, so editing a schedule does not require regenerating data.
- **`timeline_event` is the single source for postmortems and analytics.** No separate data pipeline is needed; MTTA and MTTR are queries on this table.
- **`notification` has a unique key on `idempotency_key`.** Even if two replicas process the same escalation step, it is sent only once.

## Main processing flows

Two flows determine the product's value: alert to page, and the incident lifecycle.

### Alert to page

1. The source sends a webhook to `/v1/integrations/{token}/alerts`.
2. Ingest authenticates the token, writes the `alert_event` and a job in the same transaction, and returns 202.
3. The worker normalizes the payload with the integration's template and computes the fingerprint.
4. If the fingerprint matches an open `alert_group`: increment the counter and stop.
5. If it matches a silence or maintenance window: mark it suppressed and stop.
6. Routing selects the service and escalation policy.
7. Create an `alert_group` in the firing state and schedule the first escalation step.
8. When a step comes due: compute who is on call from the schedule, apply personal notification rules, and create the `notification` records.
9. The notifier sends and records the result; on failure it retries, and when retries are exhausted it switches to the fallback channel.
10. On ack: cancel the pending steps. On wait timeout with no ack: move to the next step. When the steps run out: repeat, then notify the team's shared channel.
11. The source sends resolved, or the on-call responder resolves: close the group.

States of an `alert_group`: firing → acknowledged → resolved. Snoozed returns to firing when the snooze expires. Acknowledged returns to firing if the auto-unacknowledge timeout passes without a resolve.

### Incident lifecycle

| Status | Meaning | What the system does automatically |
| --- | --- | --- |
| Triage | Just declared, severity not yet clear | Creates the chat channel, invites the service's on-call responder, attaches related alerts |
| Investigating | An incident commander is in place; the cause is being investigated | Pins the runbook, starts periodic update reminders |
| Mitigated | Impact has stopped; the root cause is not yet fixed | Updates the status page, lowers the reminder frequency |
| Resolved | Fully fixed | Closes related alerts, creates a postmortem draft for SEV1 and SEV2 |
| Reviewed | Postmortem approved, action items have owners | Archives the chat channel, computes metrics |

Every status transition writes a `timeline_event` and can trigger a workflow. An incident can return to Investigating from Mitigated or Resolved if it recurs.

## Integrations and API

The core knows only two interfaces: an alert source is a template, and a notification channel is a send function. Every specific integration lives outside the core, so the community can contribute without touching the hot path.

| Direction | Integration | Approach |
| --- | --- | --- |
| Inbound | Alertmanager, Grafana, generic webhook | Built-in templates, phase 1 |
| Inbound | CloudWatch, Datadog, Zabbix, Sentry, email | Additional templates, open to community contributions |
| Outbound | Slack, Telegram, email | Notifiers in the core |
| Outbound | SMS, voice calls | Twilio; users bring their own account |
| Outbound | Mobile push | FCM and APNs through an open-source relay that can be self-hosted |
| Outbound | Any other channel | Out-of-process notifier over an HMAC-signed webhook |
| Two-way | Slack, Telegram | ChatOps: ack, resolve, declare an incident, shift swap |
| Two-way | Jira, GitHub Issues, Linear | Action item sync |
| Identity | OIDC | SAML and LDAP go through Dex or Keycloak placed in front |
| Configuration | Terraform provider, CLI | Generated from the OpenAPI spec |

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
| Database | PostgreSQL 15 or later | Data, queue, and leader lock in one place |
| Job queue | River | Runs on Postgres; enqueues in the same transaction as the data |
| DB access | pgx and sqlc | Hand-written SQL, generated Go code, no ORM |
| API | chi and oapi-codegen | Spec first; server stubs and clients are generated |
| Mapping templates | CEL (cel-go) | Safe expressions, no arbitrary code execution |
| Schedule recurrence | rrule-go | The iCal RRULE standard for recurrence; rotation logic written in-house |
| Login | go-oidc | One protocol; SAML and LDAP are delegated to Dex |
| Web | React, TypeScript, Vite, TanStack Query, shadcn/ui | API client generated from the spec; ready-made components |
| Mobile | Flutter | One codebase for iOS and Android |
| Chat | slack-go, Telegram Bot API | The official or most widely used SDK |
| Observability | Prometheus client, OpenTelemetry SDK | Industry standards |
| Similar-incident search | pgvector | No new database added for AI |
| Packaging | Docker image, Compose, Helm chart | The three most common ways to install |

## Roadmap and effort estimate

The full scope is estimated at 46–58 person-weeks, split into six phases; the paging core alone is usable in production after 10–12 weeks. The estimate assumes one experienced engineer working full-time, with a margin of error of about ±30%.

| Phase | Scope | Effort (person-weeks) | Completion criteria |
| --- | --- | --- | --- |
| 1. Paging core | A1–A5, B1–B9, F1–F2; minimal configuration web UI; Docker Compose | 10–12 | An alert goes from Alertmanager to Slack or Telegram in under 10 seconds; escalation is correct in simulated-time tests; two replicas do not send duplicates |
| 2. Incident coordination | A6, C1–C6, F3; full ChatOps | 8–10 | Run a simulated incident end to end without leaving Slack |
| 3. Platform | A7, B10, F4–F8 | 6–8 | Rebuild the entire configuration with Terraform; import a sample PagerDuty export |
| 4. Mobile | B11; push relay | 8–10 | Urgent push overrides silent mode on iOS and Android |
| 5. Learning | C7, D1–D4 | 6–8 | Postmortems are generated from the timeline with no manual entry; the status page updates itself from incidents |
| 6. Extensions | A8, D5, E1–E3 | 8–10 | Burn-rate alerts run on a real SLO; AI incident summaries in the chat channel |

The three choices that save the most effort:

- **ChatOps first** lets most of the incident-response web UI be deferred until after phase 2.
- **Template-based integrations** turn each new alert source from a few days of coding into a few hours of configuration.
- **Code generation from OpenAPI** folds writing the web client, CLI, and Terraform provider into maintaining one spec file.

Phases 3 and 4 can be swapped: a team targeting enterprises does the platform first; a team targeting small teams does mobile first.

The estimate above does not include group N. If N1, N2, N4, N5, and N7 are accepted into phase 1, the 10–12 week figure will grow and needs to be re-estimated. The Opsgenie shutdown date of 5 April 2027 is about 15 weeks from 24 December 2026.

## Risks and open decisions

The biggest risk is scope: this is the workload of a commercial product, so the core must be small and solid, and the extensions must be something the community can build.

| Risk | Consequence | Mitigation |
| --- | --- | --- |
| Scope exceeds what a small team can deliver | The project is left unfinished, with no usable release | Each phase ships a production release; integrations are open to the community |
| The paging system itself fails | An incident happens and nobody is paged | Run multiple replicas; heartbeat to an external check; fallback channels |
| Duplicate or missed sends when running multiple replicas | On-call responders lose trust | Unique key on `idempotency_key`; advisory lock; testing with two replicas from phase 1 |
| Shifts computed incorrectly because of time zones and daylight saving time | The wrong person is paged | Store and compute in UTC; property-based tests for the schedule calculator |
| The push relay becomes a central point of dependency | Self-hosted users lose push if the relay stops | Open-source relay that can be self-hosted; Telegram as an alternative channel |
| SMS and voice call costs and regulations vary by country | Unusable in some markets | Users bring their own provider account; an interface for adding providers |
| Slack changes its API or tightens limits | ChatOps is disrupted | A chat abstraction layer; Telegram on equal footing from the start |

Decisions to settle before any code is written:

- [ ] Project name and GitHub organization name (Excubitor, `excubitorhq` or `excubitor-ops`)
- [ ] License: Apache-2.0 or AGPL-3.0
- [ ] True multi-tenancy, or one organization per deployment
- [ ] CEL or Go templates for payload mapping
- [ ] Flutter or React Native for mobile
- [ ] Sustainability model: purely community, or with a cloud edition as well
- [ ] Whether to target Opsgenie users before the 5 April 2027 deadline; if so, pull the importer (N2) forward into phase 1
- [ ] Build new, or contribute to GoAlert or Fluidify Regen
- [ ] Whether the first target users use Telegram or Slack
- [ ] Approve requirement group N and the default values in the detailed feature descriptions section
