# First segments and personas

**Status: Proposed; needs approval by the project owner.** Written on 2026-12-24 to prepare backlog task EXC-040 (milestone M0). The project is in the design stage and has no code.

No team has been interviewed yet and no segment has size data. Every statement below is taken from the project documents and carries its source. Where the documents do not decide something, the text says "Proposed" or lists the point under [Open points](#open-points).

## What this page is for

EXC-040 asks for one page with three ranked segments, the "old tool" of each segment, and the conditions for calling that tool replaced. The page is used by:

- EXC-041, the [M1a scope document](m1a-scope.md), which depends on it.
- EXC-050 and EXC-051, the interview script and the recruiting of 3 to 5 design-partner teams.
- EXC-440, the migration guide and cutover checklist, which must contain "criteria for turning the old tool off".

Sources used: [implementation-analysis.md](../implementation-analysis.md) section 2 ("Segments, in priority order", "What the project offers each segment"), [why-excubitor.md](../../why-excubitor.md), [system-analysis.md](../../system-analysis.md) ("Users and use cases"), [ROADMAP.md](../../ROADMAP.md) and [backlog.md](../backlog.md).

## Segments, in priority order

The ranking is the one in implementation-analysis.md section 2. That document states the method: "BA ranked the segments by urgency multiplied by fit." It also states the limit: "Segment sizes have no data yet." This page adds no segment and no market number.

| Rank | Segment | Why it fits | What limits it | Role in the plan | Source |
| --- | --- | --- | --- | --- | --- |
| 1 | Teams running Grafana OnCall OSS | They already self-host. Their configuration model (integration, route, escalation chain, schedule) is close to this design. There is no hard deadline, and the self-hosted API keeps working, so an importer never expires | They need a wake-up channel (voice or ntfy), which arrives at beta and M1c | The main migration target of M1. The Grafana OnCall importer is a Must at beta | implementation-analysis.md, section 2 |
| 2 | Teams that work in Telegram | No existing product serves two-way Telegram on-call. They are the easiest design partners to find | Size of the segment is unknown | The design partners for the alpha, which supports Telegram and email only | implementation-analysis.md, section 2 |
| 3 | Teams leaving Opsgenie | Most urgent | Hardest to convert: they are SaaS customers, most have never self-hosted, the vendor offers a default migration path, and their main wake-up channel is a mobile app, which this project does not have until M4 | Before 2027-04-05: only the standalone capture tool (N23). After it: a place to land later | implementation-analysis.md, section 2 |

The ranking is revisited four weeks after recruiting starts, using the counts that EXC-051 records: how many teams were approached and how many agreed. EXC-051 asks for at least 3 teams that accept in writing, among them at least 2 that use Telegram, 1 that uses Grafana OnCall OSS and 1 that uses Opsgenie.

## The old tool of each segment

| Rank | Segment | Old tool | What the sources say about it | Source |
| --- | --- | --- | --- | --- |
| 1 | Grafana OnCall OSS | A self-hosted Grafana OnCall OSS installation | It entered maintenance mode in March 2025 and was archived on 24 March 2026. On the same day the relay for SMS, voice calls and mobile push was cut off. The self-hosted API keeps working | why-excubitor.md, "On-call teams are losing their options"; implementation-analysis.md, section 2 |
| 2 | Telegram | "A one-way Alertmanager bot plus a spreadsheet" | The bot posts alerts into a chat and takes no action back. The spreadsheet holds the on-call schedule. The sources say this is "often" the tooling; it is an observation, not a survey result | implementation-analysis.md, section 2; why-excubitor.md, "Why the existing systems are not enough" |
| 3 | Opsgenie | The Opsgenie service (SaaS) | Sales stopped in June 2025. The service shuts down on 2027-04-05, and data that has not been moved out is deleted. The main wake-up channel of these teams is the vendor's mobile app | why-excubitor.md, "On-call teams are losing their options"; implementation-analysis.md, section 2 |

## Personas

The sources define roles, not named personas. This page uses the seven roles of system-analysis.md ("Users and use cases") and invents no person. The table shows which roles the first releases serve. The last three columns are derived from the release scope in implementation-analysis.md section 3 ("MoSCoW by release") and are Proposed.

| Role | Primary need (system-analysis.md) | Primary surface (system-analysis.md) | At alpha (M1a) | At beta (M1b) | At M1c |
| --- | --- | --- | --- | --- | --- |
| On-call engineer | Get paged at the right time with enough context; ack or escalate within seconds | Chat, phone | Telegram with ack, resolve and snooze; email | Adds Slack and ntfy | Adds voice calls with keypress ack |
| Team lead | Build schedules, approve shift swaps, balance on-call load | Web | No web UI. Single-layer schedule and overrides through the API or `apply` from YAML | Multi-layer schedules, still through the API or `apply` | Configuration web UI; shift swaps in chat |
| SRE, platform | Configure routing and integrations as code | API, Terraform | API and `apply` from YAML; one default route per integration | Full routing; importers | Unchanged. Terraform arrives at M3 |
| Admin | SSO, permissions, audit | Web | Local accounts, 2 roles, initial admin created by CLI or one-time code | Audit writes; token scopes and expiry | OIDC sign-in. RBAC with 4 roles arrives at M3 |
| Incident commander | Assign roles, coordinate, post progress updates | Chat | Not served | Not served | Not served. Incident coordination arrives at M2 |
| Engineering manager | Metrics, postmortems, action item tracking | Web | Not served | Not served | Not served. Arrives at M5 |
| Stakeholder, customer | Know how the service is doing | Status page | Not served | Not served | Not served. Arrives at M5 |

What the sources say about the people in each segment:

| Rank | Segment | Stated facts about the team | Source |
| --- | --- | --- | --- |
| 1 | Grafana OnCall OSS | They already operate a self-hosted on-call system. They already have integrations, routes, escalation chains and schedules. They lost SMS, voice and mobile push when the relay was cut off | implementation-analysis.md, section 2; why-excubitor.md |
| 2 | Telegram | They work in Telegram, not in Slack. The observation covers "many operations teams in Vietnam and similar markets" and is marked "from what we have observed" | why-excubitor.md, "Why the existing systems are not enough" |
| 3 | Opsgenie | They are SaaS customers. Most have never self-hosted. They are woken by a mobile app | implementation-analysis.md, section 2 |

## Conditions for calling the old tool replaced

This section is **Proposed**. The sources give the building blocks (release labels, adoption criteria, exit criteria) but no single list. EXC-040 requires the project owner's approval of this list.

Two words are kept apart:

- **Covered:** the release has the functions the team used in the old tool. The team runs both tools in parallel.
- **Replaced:** the team has turned the old tool off and depends on this project for paging.

### Conditions for every segment

"Replaced" may be claimed for a team only when all of these hold.

| No. | Condition | Source |
| --- | --- | --- |
| R1 | The release in use is v0.4.0 (M1c) or later and does not carry the pre-release flag. The alpha label reads "do not use as the only paging tool" and the beta label reads "not yet recommended as the only paging tool" | ROADMAP.md, "Versions and labels" |
| R2 | The team has run the release in parallel with the old tool for at least 14 consecutive days. BA estimates that a cutover needs 2 to 4 weeks of parallel running; 14 days is the lower bound used by the adoption criteria | implementation-analysis.md, section 2 "Why now"; ROADMAP.md, adoption criteria of M1c; EXC-563 |
| R3 | During the parallel run no page was missed. The team's report gives the number of pages sent, missed and duplicated | ROADMAP.md, adoption criteria of M1c; EXC-285, EXC-441, EXC-563 |
| R4 | A dead-man check and an independent fallback channel are configured. The M1c label names both | ROADMAP.md, "Versions and labels"; EXC-355, EXC-356; owner decision Q11 |
| R5 | The cutover checklist of the migration guide has been followed: run in parallel, change webhook URLs, check a test page, meet the criteria for turning the old tool off | EXC-440 |
| R6 | The team has confirmed in writing that it understands the label of the release it runs | EXC-563 |
| R7 | The team has a wake-up channel it accepts. Telegram does not override a phone's silent mode; ntfy (M1b) and voice calls (M1c) cover that | [ADR-0018](../adr/0018-chat-model-telegram-and-slack.md), "Limits stated to users" |

### Conditions per segment

| Rank | Segment | Covered when | Earliest release for "covered" | Extra conditions for "replaced" | Earliest release for "replaced" |
| --- | --- | --- | --- | --- | --- |
| 1 | Grafana OnCall OSS | The importer imports the team's configuration; the schedule for the next 30 days matches the source data 100%; whatever cannot be imported is listed (EXC-344, EXC-345) | M1b (v0.3.0) | R1 to R7. The wake-up channel of R7 replaces the SMS, voice or push the team lost | M1c (v0.4.0) |
| 2 | Telegram | Alerts from the team's Alertmanager reach the on-call person in Telegram with ack, resolve and snooze (EXC-215, EXC-268); the schedule and its overrides replace the spreadsheet (EXC-177, EXC-178); escalation runs when nobody acks (EXC-191) | M1a (v0.2.0) | R1 to R7 | M1c (v0.4.0) |
| 3 | Opsgenie | Before 2027-04-05: the raw capture of the account exists on the team's disk (N23, EXC-137). Later: the neutral JSON imports without error (EXC-343, a Should at beta that does not block it) | Capture: v0.1.0. Import: M1b (v0.3.0) if EXC-343 ships | R1 to R7. For R7 the mobile app arrives only at M4; before that the team must accept ntfy, voice calls or SMS | M1c (v0.4.0) |

### Where the sources disagree

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| Whether the alpha replaces the Telegram segment's tooling | implementation-analysis.md, section 2: "Their current tooling is often a one-way Alertmanager bot plus a spreadsheet, so a small release already replaces it." | ROADMAP.md, "Versions and labels", M1a label: "alpha: run in parallel as a trial; do not use as the only paging tool" | Source B. The alpha covers the old tooling; it does not replace it. "Replaced" needs v0.4.0 (condition R1) |
| What "replaced" means for Opsgenie | implementation-analysis.md, section 2: "Opsgenie users, after the deadline: a place to land later, for those who saved their configuration." | ROADMAP.md, "The Opsgenie deadline": "If you run Opsgenie today, plan your move to another tool now. Do not wait for this project." | Both. The project replaces Opsgenie for no team before 2027-04-05. After that date the tool a team turns off is the one it moved to in the meantime; see the open points |

## Open points

| No. | Point | Why it is open | Who decides |
| --- | --- | --- | --- |
| O1 | Size of each segment | "Segment sizes have no data yet" (implementation-analysis.md, section 2) | Revisited after four weeks of recruiting (EXC-051) |
| O2 | Named personas with goals and habits per segment | No interview has taken place. EXC-050 writes the interview script | BA, after the first interviews |
| O3 | Which tool an Opsgenie team runs between 2027-04-05 and the release it adopts | The sources do not say. That tool, not Opsgenie, is the one to be turned off | BA, from the interviews of EXC-051 |
| O4 | Whether 14 days of parallel running is enough for "replaced", against the BA estimate of 2 to 4 weeks | The adoption criteria use 14 days; no measurement exists | Project owner, with this page |
| O5 | Whether R4 is mandatory or recommended | Owner decision Q11 is open. The recommendation is not to block startup, to warn in four places, and to fail the production-ready checklist | Project owner (Q11) |
| O6 | Whether "covered" and "replaced" are the words the project uses in public | The two words are introduced by this page | Project owner, with this page |

## Approval

| Approver | Decision | Date |
| --- | --- | --- |
| Project owner (to be added) | Pending | |
