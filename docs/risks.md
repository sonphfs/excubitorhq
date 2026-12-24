# Weaknesses and risks

This page lists the known weaknesses of Excubitor as it stands today: the project, the design and the product plan. It is written to be read by someone deciding whether to use, fund or contribute to the project, and by the project owner when choosing what to fix first.

> **Status: design phase.** No code exists. Every weakness below is a weakness of a plan and a design, not of running software. The ratings are judgments made from the project documents; none is measured.

It complements the risk table in [implementation-analysis.md](implementation-analysis.md#8-risks) (R1 to R14). Where an item here is already in that table, the R number is given and the mitigation is not repeated in full. Items with no R number are new.

## Contents

- [How to read this page](#how-to-read-this-page)
- [Summary](#summary)
- [Strategy and resources](#strategy-and-resources)
- [Architecture](#architecture)
- [Product](#product)
- [Documentation and process](#documentation-and-process)
- [What to address first](#what-to-address-first)

## How to read this page

| Column | Meaning |
| --- | --- |
| ID | `W` plus a number. Stable; never reused |
| Weakness | What is weak today |
| Consequence | What happens if nothing changes |
| Already planned | The mitigation that exists in the backlog, an ADR or the risk table |
| Gap | What the existing mitigation does not cover |
| Severity | High, medium or low: how much damage the consequence does to the goal of the project |

Proposed actions are proposals. None has a task or a date, and each needs a decision by the project owner.

## Summary

The largest weakness is not in the architecture. It is the distance between the scope and the resources: 407 tasks and 1,144.5 person-days planned for one engineer, no code, and a first release that can page people after the moment the market needs it.

| Area | High | Medium | Low |
| --- | ---: | ---: | ---: |
| Strategy and resources | 3 | 1 | 0 |
| Architecture | 2 | 3 | 0 |
| Product | 2 | 3 | 0 |
| Documentation and process | 0 | 2 | 2 |
| **Total** | **7** | **9** | **2** |

## Strategy and resources

| ID | Weakness | Consequence | Already planned | Gap | Severity |
| --- | --- | --- | --- | --- | --- |
| W1 | The first release that pages people comes after the market window. Opsgenie shuts down on 2027-04-05; with one engineer the alpha target is 2028-08-15 and the beta target is 2029-10-09 | Teams that must move choose another tool before this one can page; the main reason to adopt it now is gone | R1, R3: the roadmap says so plainly; only the capture tool is targeted before the deadline | No plan reaches a usable pager inside the window. The plan accepts the miss | High |
| W2 | The scope is too wide for the staffing: paging, incident coordination, status page, postmortems, SLOs, AI and a mobile app. M2 to M6 have no independent estimate | Effort spreads thin; the paging core, which everything depends on, takes years | R1, R8: staffing decision by 2027-01-05; velocity measured after 6 weeks | Nothing is cut. Every milestone stays in the roadmap | High |
| W3 | One person holds every permission and all the knowledge. There is no second owner, no maintainer and no decision on how the project is sustained | The project stops when that person stops; nobody puts paging on a one-person project | R2: a second organization owner before v0.1.0 (EXC-007) | A second owner is not a second engineer. Funding and sustainability are undecided | High |
| W4 | No real user has validated the requirements. No design partner team exists yet | The project builds what the analysis says, which may not be what teams need | R14: recruit 3 to 5 teams (EXC-051), with a fallback rule | The fallback lets the milestone close without partners, so the gap can persist | Medium |

## Architecture

| ID | Weakness | Consequence | Already planned | Gap | Severity |
| --- | --- | --- | --- | --- | --- |
| W5 | PostgreSQL is a single point of failure for paging. When the database is down, nothing is paged | The system fails in exactly the situation it exists for | R6: canary, external dead-man check and break-glass at beta; the HA profile with a standby | The external dead-man check is a service the project does not provide; the Single profile has no redundancy at all | High |
| W6 | The hot path queue on PostgreSQL tables has no measurement. 500 alerts per second, dead tuples during a storm and timer delay after failover are design figures | If the measurements fail, ADR-0003 and ADR-0005 change, and the schema and code built on them change too | R11: write-load spike in M0 (EXC-091); benchmark at M1c (EXC-521) | The spike is not on the minimal chain of M0, so it can run after other work has started | High |
| W7 | Delivery is at least once. A crash in the middle of a send produces a duplicate page | Duplicate phone calls or SMS are visible to the responder and cost money | R5; [ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md) bounds duplicates by the requests in flight | The bound is stated, not measured. No provider-side idempotency is planned per channel | Medium |
| W8 | Reaction time has a floor. Timers are scanned once a second, and `LISTEN/NOTIFY` does not work through PgBouncer in transaction mode, where only the poll remains | Latency targets leave less margin than they appear to | [ADR-0003](adr/0003-hot-path-queue-on-domain-tables.md) treats the notification as a hint and the poll as the fallback | The latency budget per hop is not written down | Medium |
| W9 | One organization per installation until 1.0 | Service providers and companies with several units cannot use one installation | ADR-0009 (planned): `organization_id` in every key, so the schema allows more later | No milestone brings multi-tenancy | Medium |

## Product

| ID | Weakness | Consequence | Already planned | Gap | Severity |
| --- | --- | --- | --- | --- | --- |
| W10 | The channels that wake a person arrive late. Alpha has Telegram and email only; ntfy comes at M1b, voice and SMS at M1c, and the mobile app with push that overrides silent mode at M4 | A pager that cannot ring a phone does not replace the tool a team uses today | The release notes carry the label "do not use as the only paging tool" at alpha | No loud channel exists before beta | High |
| W11 | Voice and SMS depend on a paid third-party provider, and delivery differs by country | Cost and reliability of the loudest channels sit outside the project | Contract tests and a weekly smoke test with the real provider (EXC-487, EXC-488); a fallback channel | Only one provider is named in the backlog; no regional alternative is planned | Medium |
| W12 | Alpha has no web UI. Configuration is YAML; the web UI and OIDC come at M1c, team-based access control at M3 | Only teams comfortable with files and a CLI can try the alpha | `apply` from YAML with a preview (EXC-241); an example configuration (EXC-242) | The first impression of the product is a configuration file | Medium |
| W13 | Integrations are thin. Three presets are planned; other sources are candidates whose payload formats are not verified; external adapters and context from data sources are proposals with no task | "Works with many alert sources" is a model, not a list of tested sources | [ADR-0032](adr/0032-alert-source-integration-model.md); the preset guide (EXC-281); the catalog marks every status | Coverage depends on contributors who do not exist yet | High |
| W14 | Chat platforms are a dependency of the acknowledge path. Telegram rate limits are not measured | An outage or a limit at the chat provider blocks ack from chat | A spike measures the limit (EXC-210); ack is also possible through the API | No signed acknowledge link before M1c | Medium |

## Documentation and process

| ID | Weakness | Consequence | Already planned | Gap | Severity |
| --- | --- | --- | --- | --- | --- |
| W15 | There is more documentation than evidence. Every ADR except the license has status Proposed, and the only spike run so far (EXC-091, on a laptop, one run per configuration) is preliminary | Readers may take design targets for results | Every page states its status; figures are labelled as design targets | The volume of documents itself can hide how little is proven | Medium |
| W16 | The Vietnamese versions exist on one machine only and are not in the repository | Nobody else can keep the two versions in step; they drift | The project rules require both versions in the same piece of work | No check compares the two versions | Medium |
| W17 | Small inconsistencies between documents. Two known ones were fixed on 2026-12-24: ADR-0029 now reads Accepted, and the requirement tables in the system analysis carry the current milestone | Small contradictions reduce trust in the larger claims | The two known cases are fixed | No check finds new ones | Low |
| W18 | The `.drawio` files were generated and checked as valid XML but have not been opened in draw.io | An editable source that does not open is not editable | The SVG images were viewed | No one has opened the sources | Low |

## What to address first

These are proposals, in order. Each needs a decision by the project owner.

1. **Cut the scope to the paging core.** Treat M0 to M1c as the project and M2 to M6 as optional later work. This answers W2 and shortens the path that W1 depends on.
2. **Run the PostgreSQL write-load spike first.** Move EXC-091 onto the minimal chain of M0. The queue design (W6) decides the schema and much of the code, so the measurement is worth more early than late.
3. **Find a second engineer and design partner teams before writing more documents.** This answers W3 and W4, and it is the only change that moves the dates of W1.
4. **Bring one loud channel forward.** ntfy is planned for M1b (EXC-331) and has no paid provider; moving it into the alpha answers part of W10.
5. **Write the latency budget per hop and the duplicate bound as tests.** This turns W7 and W8 from statements into things that can fail.

Related documents: [ROADMAP.md](../ROADMAP.md), [backlog.md](backlog.md), [threat-model.md](threat-model.md), [design-highlights.md](design-highlights.md).
