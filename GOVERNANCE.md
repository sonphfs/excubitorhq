# Governance

This document says who decides what in Excubitor, how decisions are made, and which commitments the project will not walk back.

Excubitor is in the design phase. There is no code yet. The project has one maintainer today, and this document describes that honestly instead of claiming a community that does not exist yet.

## Current state

| Item | Today |
| --- | --- |
| Governance phase | Phase 1: one Lead Maintainer |
| Maintainers | 1. See [MAINTAINERS.md](MAINTAINERS.md) |
| Second owner of the GitHub organization | (to be added) |
| Named successor | (to be added) |
| Repository | `<org>/<repo>`. The organization and repository names are not final |

One person holding every permission is the project's largest trust risk. Adding a second owner of the GitHub organization is a target for the first release, v0.1.0. If that is not done in time, v0.1.0 still ships, its release notes say "one owner", and the second owner becomes an exit criterion of milestone M0. Target dates for every milestone are in [ROADMAP.md](ROADMAP.md).

## Roles

Each role has written criteria, so an outsider can see the path.

| Role | What the role does | How to get there |
| --- | --- | --- |
| Contributor | Opens issues, comments on designs, sends pull requests | Take part. No approval is needed |
| Reviewer | Reviews pull requests in one area | 5 non-trivial merged pull requests and 10 reviews in that area |
| Maintainer | Merges pull requests, triages issues, cuts releases, votes in Phase 2 | See [Becoming a maintainer](#becoming-a-maintainer) |
| Lead Maintainer | Makes the final decision in Phase 1 | Exists only in Phase 1 |

An area is a part of the project such as ingest, schedule, escalation, notify, API, web, deploy or docs.

## How decisions are made

Decisions are made in writing, in the repository. Nothing is decided in chat. The project holds no online meetings until it has at least 5 active contributors.

### Two phases

| | Phase 1 (now) | Phase 2 |
| --- | --- | --- |
| Starts when | Today | There are 3 maintainers from at least 2 organizations |
| Final decision | The Lead Maintainer | Majority vote of the maintainers |
| Seat limit | Not applicable | No organization holds more than half of the maintainer seats |

### Everyday changes

Ordinary pull requests are decided by lazy consensus: a change is accepted when nobody with review rights objects. An objection must give a reason and, where possible, an alternative.

| Number of maintainers | Required approvals on a pull request |
| --- | --- |
| 1 | 0. Pull requests and status checks are still mandatory; nothing is pushed directly to `main` |
| 2 or more | 1. The rule is raised as soon as a second maintainer exists, and before the beta release |

Requiring an approval while only one person can give it would force that person to bypass the rule with admin rights. The project prefers a rule that is true.

The mechanics of a pull request are in [CONTRIBUTING.md](CONTRIBUTING.md).

### RFCs

An RFC is required for a change that is hard to undo or that affects everyone. These changes need one:

- A change to the hot path from alert to page.
- A breaking change to the public API.
- A change to the core data model.
- A new mandatory dependency.
- A change to governance or to the license.

An RFC is a pull request that adds a file under `docs/rfcs/`. It stays open for comment for 7 days. An RFC about governance or the license stays open for 14 days. After the comment period, the decision follows the rules of the current phase.

The `docs/rfcs/` folder and the RFC template (`docs/rfcs/0000-template.md`) do not exist yet. They are a task in milestone M0 (EXC-005). Until then, open an issue to propose such a change.

### ADRs

An ADR records one architecture decision and the reason for it, so the knowledge does not live in one person's head. ADRs live in `docs/adr/` and are named `NNNN-title.md`. Each one states the context, the decision, the consequences and the alternatives that were rejected.

The ADRs written so far are listed in [docs/adr/README.md](docs/adr/README.md). All of them have the status Proposed: none is accepted yet. Accepting ADR-0001, which defines the ADR process, and adding the ADR template are tasks in milestone M0 (EXC-005). An accepted RFC usually produces one or more ADRs.

## Becoming a maintainer

A Reviewer becomes a Maintainer when all three conditions hold:

1. The person has been a Reviewer for 3 months.
2. A current maintainer nominates the person in a pull request against [MAINTAINERS.md](MAINTAINERS.md).
3. Nobody with a vote objects during 7 days of lazy consensus.

A maintainer who is no longer active moves to the emeritus list in the same file. Maintainers act for the project, not for their employer.

Some milestones depend on this:

- A second person with review rights is a target for the beta release. If nobody is found, the beta ships with the note "no independent review yet".
- The mobile milestone (M4) starts only when there are at least 2 maintainers.
- v1.0.0 requires at least 2 maintainers.

See [ROADMAP.md](ROADMAP.md) for the milestones and their exit criteria.

## Succession

If the Lead Maintainer does not respond for 60 days, the named successor takes over the role. The successor is listed in the table at the top of this document and is not chosen yet.

Project accounts (domain, bots, registries) are to be held by the organization, not by a person.

## Commitments

These commitments are part of governance. Changing any of them requires an RFC with a 14-day comment period.

### No feature gating

- All code is licensed under Apache-2.0. There is no commercial directory and no closed edition.
- SSO, RBAC, the audit log and the Terraform provider always belong to the open-source project.
- If a hosted service is ever offered, it runs the same open code. Code that only operates such a service, for example billing, lives in a separate repository.

### No license change

- The code stays under Apache-2.0 and the documentation under CC BY 4.0.
- Contributions are accepted under DCO 1.1, with no CLA. Contributors keep their copyright, so nobody can relicense the project alone. A license change would need the agreement of every contributor, or a rewrite of their work.
- See [docs/contributing-dco.md](docs/contributing-dco.md) for how this works in practice.

### No telemetry

The software sends no telemetry. It makes no outbound request that the operator has not configured.

### No inflated numbers

Project metrics are reported from measurement, not expectation. The project does not use secondary accounts, empty commits or pull requests split only to raise a count. The one-commit-per-pull-request rule in [CONTRIBUTING.md](CONTRIBUTING.md) exists to keep reviews small. It is not a way to raise counts.

### Names and logo

The license does not grant rights to the project name or logo. The policy is in [TRADEMARKS.md](TRADEMARKS.md). The project will not use it to block legitimate forks.

## Conduct and security

- Conduct is covered by the [Code of Conduct](CODE_OF_CONDUCT.md).
- Vulnerabilities are reported through GitHub Private Vulnerability Reporting on the repository.

## Changing this document

A change to this document is a governance change. It goes through an RFC with a 14-day comment period and is then decided under the rules of the current phase.
