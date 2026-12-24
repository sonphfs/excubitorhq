# Why Excubitor

Dec 24, 2026 · @Iam SonPH

Excubitor is an open-source platform that lets an engineering team run the full lifecycle of a production incident themselves, from the moment an alert fires through to learning from the incident, with one binary and one PostgreSQL database. We are building it because over the past two years the best self-hosted options have shut down one after another, and what is left forces users to choose between missing features, heavy operations, or paying per seat.

> **Status note.** Excubitor is in the design phase and has no code yet. The dates, estimates and design details below follow [ROADMAP.md](ROADMAP.md) and [docs/implementation-analysis.md](docs/implementation-analysis.md). The design and technology points are proposals: the matching [architecture decision records](docs/adr/README.md) all have status Proposed and wait for the project owner's confirmation. Only the license terms are settled. Every date is a target date, not a commitment.

## On-call teams are losing their options

An on-call system is the one thing in your infrastructure that is not allowed to go silent: when everything else is broken, it has to reach the right person. Yet this is exactly the layer that is being abandoned on the open-source side.

- **Grafana OnCall OSS**, the most popular self-hosted option, entered maintenance mode in March 2025 and was archived on 24 March 2026. On that same day, the relay for SMS, voice calls and mobile push was cut off.
- **Netflix Dispatch**, an open-source incident coordination tool, was archived in September 2025.
- **Opsgenie** stopped being sold in June 2025 and will shut down for good on 5 April 2027; data that has not been moved out will be deleted.
- **Keep** was acquired by Elastic in May 2025, and Freshworks completed its acquisition of **FireHydrant** in January 2026. Both are being folded into their acquirers' products.

Each of these events pushes a group of users toward the same question: where do we move to? For a team that wants to keep its incident data inside its own infrastructure, or cannot afford 20–45 USD per person per month, every answer available today comes with a "but".

## Why the existing systems are not enough

Anyone self-hosting today has to pick two out of three: a complete feature set, lightweight operations, and genuine openness. No system that is still being maintained offers all three yet.

**Lightweight but incomplete.** GoAlert needs only one binary and PostgreSQL, and it does paging very solidly. But it stops there: no incident coordination, no status page, no postmortems, no Telegram, no Microsoft Teams, and only two roles, user and admin. Its most recent release came almost a year after the one before it.

**Complete but heavy.** OneUptime has almost everything, from on-call to status pages. In exchange, a deployment needs PostgreSQL, ClickHouse, Valkey and seven or more containers, with 16 GB of RAM recommended. Audit logs and custom roles are in the Enterprise edition. A tool that pages people at three in the morning should not be the hardest system the team has to operate.

**Good but not yours.** PagerDuty, incident.io, Rootly and Better Stack are good products, and they are SaaS only. The bill grows with headcount, and things like SSO, audit logs, status pages and AI usually sit in a higher tier or are charged separately. A team of 20 pays roughly 4,800–10,800 USD a year at list price, before add-ons.

**And almost nobody takes Telegram seriously.** From what we have observed, many operations teams in Vietnam and similar markets work in Telegram rather than Slack. Among the systems we surveyed, none lets you coordinate an incident directly inside Telegram; most only send one-way messages or do not support it at all.

## What Excubitor improves

Excubitor aims squarely at the intersection of the three things self-hosters currently have to trade off: the scope of OneUptime, the lightness of GoAlert, and no administrative feature locked behind a paid edition.

| Today | With Excubitor |
| --- | --- |
| To get paging, coordination, a status page and postmortems together, you stitch two or three tools together, or run one system that needs 8–16 GB of RAM | One Go binary, one PostgreSQL; the all-in-one deployment targets 1 vCPU and 512 MB of RAM; installed with two commands, `init` then `up` |
| Operators have to work out for themselves which components paging the on-call responder depends on | The path from alert to page is isolated: if the status page, analytics, AI or the web UI break, the on-call responder still gets paged |
| Telegram only receives notifications | Ack, resolve, snooze, swap shifts and declare incidents directly in Telegram; each incident gets its own topic. Slack is supported on an equal footing |
| Adding a new alert source means waiting for the developers to write code | Each alert source is a mapping template, written in a few hours, with no rebuild needed |
| SSO, audit logs and access control sit in a higher tier | OIDC, per-team RBAC, audit logs and the Terraform provider are all part of the open-source edition |
| Configuration is clicked together by hand in the UI, hard to review and hard to restore | The API is described in OpenAPI; the Terraform provider and the CLI are hand-written on a Go client generated from the same spec |
| Leaving PagerDuty, Opsgenie or Grafana OnCall means rebuilding from scratch | An import tool for users, teams, on-call schedules, escalation policies, services and integrations |

Two technical commitments stand behind the table above. First, no alert is lost as long as PostgreSQL does not lose committed data: an alert is written to the database before the system responds to the sender. Second, never go silent when Excubitor itself is broken: a synthetic alert travels the whole hot path every 30 seconds and pings an external check.

## Why now

Opsgenie shuts down on 5 April 2027, 13 weeks after this project's planned start on 4 January 2027, and Grafana OnCall OSS users have been running software that has received no patches for nine months. On the current estimate, Excubitor will not be a replacement by then. Proposed in [docs/implementation-analysis.md](docs/implementation-analysis.md), pending the project owner's confirmation: before the deadline the project aims to ship only a tool that saves your Opsgenie data (target date 2027-03-03). It is rare for an infrastructure category to have this many teams forced to re-evaluate their tooling in the same window of time.

These teams do not need to be convinced that on-call matters. They already have on-call schedules, escalation policies and operating habits; they just need somewhere to take them. Whichever project has a working paging core and a configuration importer first will get the most demanding and most loyal early users.

Excubitor's paging core (M0 and M1) is estimated at 535.5 person-days. With one full-time engineer the alpha has a target date of 2028-08-15; with two, 2028-02-01, assuming the second engineer starts on 2027-04-05. Confidence in both dates is low or very low, and nobody has been hired yet. That is why we need more people right now rather than after the first release.

## For investors

The investment thesis has three parts: demand has already been proven with money, self-hosted supply is shrinking, and the cost of getting to a product is measured task by task.

**Demand already has a price.** Engineering teams are paying 20–45 USD per person per month for on-call and incident coordination. The category is also being bought up by large companies: Elastic bought Keep, Freshworks bought FireHydrant, and Atlassian is folding Opsgenie into Jira Service Management.

**Self-hosted supply is shrinking.** Every acquisition and every archived project takes away one independent option. Organizations that must keep incident data inside their own infrastructure, such as banks, telecoms and government agencies, often cannot choose SaaS at any price.

**The investment is measurable.** The backlog holds 1,144.5 person-days in 407 tasks; the 609 person-days for M2 to M6 are a lower bound with no independent estimate yet. Each milestone has a target date, verifiable exit criteria and a confidence level ([ROADMAP.md](ROADMAP.md)), so progress can be checked against the plan instead of taken on trust.

The revenue model is not settled, and we have not yet put forward numbers for market size or for the amount of funding we need to raise. The three directions under consideration all keep the open-source edition complete:

- **A cloud edition** for teams that do not want to operate it themselves.
- **Relay services** for the things self-hosters find hard to do on their own: mobile push, SMS and voice calls.
- **Support and deployment** for enterprises.

Whichever direction we choose, one limit is already set. The license is Apache-2.0 with DCO and no CLA, and [GOVERNANCE.md](GOVERNANCE.md) records the limit: SSO, access control, audit logs and Terraform always stay in the open-source project. The trust of self-hosters is the project's main asset, and the history of this category shows how quickly it can be lost.

## For engineers who want to contribute

If you have ever been woken up at three in the morning by a false alert, or worse, not been paged when you should have been, you already understand this problem. Excubitor is designed so that outside contributors can contribute from the first week without having to touch the dangerous parts.

**A small core with clear boundaries.** Only five components are written in-house: the router, the on-call schedule calculator, the escalation state machine, the incident lifecycle, and a small workflow engine. The core knows only two interfaces: an alert source is a template, and a notification channel is a send function. Every concrete integration lives outside the hot path.

**Familiar technology.** Go, PostgreSQL, hand-written SQL with sqlc, the River queue running right inside Postgres, and React and TypeScript for the web. No ORM, no message broker, no homegrown framework. You can read the entire path of an alert in one afternoon.

**Problems worth working on.** Computing correctly who is on call across every time zone and every daylight saving change. Sending exactly one notification when two replicas process the same escalation step at once. Ingesting 500 alerts per second without losing a single one. These are problems with clear right and wrong answers, and they can be checked with tests that simulate time.

Places to start, ordered from easiest to hardest:

1. **A template for an alert source** you already use: CloudWatch, Datadog, Zabbix, Sentry. A few hours, no Go knowledge needed.
2. **UI translations.** English and Vietnamese are there from the start; other languages are welcome.
3. **A notifier for a new channel** via an HMAC-signed webhook, running outside the main process.
4. **A configuration importer** for the system you are leaving: Opsgenie, Grafana OnCall, PagerDuty.
5. **Property-based tests for the on-call schedule calculator**, where a small bug means paging the wrong person.

You will not contribute to a product and then watch it get locked away. The commitment to keep SSO, access control, audit logs and Terraform in the open-source project is recorded in [GOVERNANCE.md](GOVERNANCE.md), before the first line of code.

## What we do not have yet

Excubitor is currently a detailed design, with not a single line of code written. Every comparison in this document sets our plan against other people's real products, and readers should weigh it accordingly.

- **OneUptime already covers almost the entire scope.** Our advantage over them is lightness and Telegram, not yet features. Status pages and postmortems do not arrive until M5.
- **There is a project heading in the same direction.** Fluidify Regen, written in Go on PostgreSQL and Redis, launched in February 2026. Our remaining differentiators are no Redis requirement, deeper Telegram support, a status page and Terraform.
- **No mobile app** until M4, and Microsoft Teams is only a low priority.
- **We are not racing on AI SRE.** AI in Excubitor stops at summaries, suggestions and postmortem drafts, and is off by default. This is a deliberate choice.
- **The performance numbers are design targets.** 512 MB of RAM, p99 under 10 seconds and 500 alerts per second have not been benchmarked.
- **Two foundational decisions are not settled:** the project name and the sustainability model. The license is Apache-2.0.

## An invitation

We need three groups of people starting now, before the paging core is finished.

- **Investors and sponsors:** the resources to have more than one full-time engineer for M0 and M1, which moves the alpha target date from 2028-08-15 to 2028-02-01. No scenario is ready before the Opsgenie deadline.
- **Engineers:** read the system analysis, challenge the design, and pick up one of the five starter tasks above.
- **Operations teams currently using Opsgenie or Grafana OnCall OSS:** tell us what your real configuration looks like, so that the first importer is written for your actual case.

## Sources

The pages below were accessed on 24 December 2026. Information about Regen is taken from the project's README and has not been tested.

- Grafana OnCall OSS: [archived repo](https://github.com/grafana/oncall), [maintenance mode announcement](https://grafana.com/blog/2025/03/11/grafana-oncall-maintenance-mode/)
- Opsgenie: [Atlassian's end-of-service schedule](https://www.atlassian.com/licensing/opsgenie)
- Netflix Dispatch: [archived repo](https://github.com/Netflix/dispatch)
- Keep: [Elastic's announcement](https://www.elastic.co/blog/elastic-and-keep-join-forces)
- FireHydrant: [Freshworks' announcement](https://www.freshworks.com/theworks/company-news/freshworks-firehydrant-acquisition/)
- GoAlert: [repo](https://github.com/target/goalert), [v0.35.0 release](https://github.com/target/goalert/releases/tag/v0.35.0), [Telegram request #4435](https://github.com/target/goalert/issues/4435)
- OneUptime: [Docker Compose installation](https://oneuptime.com/docs/installation/docker-compose), [Enterprise edition](https://oneuptime.com/docs/self-hosted/enterprise)
- Fluidify Regen: [repo](https://github.com/FluidifyAI/Regen)
- Pricing: [PagerDuty](https://www.pagerduty.com/pricing/incident-management/), [incident.io](https://incident.io/pricing), [Rootly](https://rootly.com/pricing), [Better Stack](https://betterstack.com/pricing)
- Detailed feature-by-feature comparison: [Excubitor: clarified requirements and differentiators](requirements-and-differentiators.md)
