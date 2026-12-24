# ADR-0029: License and contribution terms

## Status

Accepted, 2026-12-24. The project owner decided the license. The `LICENSE` file and the texts in `LICENSES/` are in the repository, and the DCO check runs on every pull request (tasks EXC-016 and EXC-073). The governance commitments are written in `GOVERNANCE.md` (EXC-003).

## Context

The project's goal is a community-maintained, self-hosted tool, not revenue. It commits that SSO, RBAC, audit log and Terraform support always belong to the open source edition. That commitment is only credible if the project cannot quietly change its license later.

The license review compared Apache-2.0, AGPL-3.0 and MPL-2.0:

| Criterion | Apache-2.0 | AGPL-3.0 | MPL-2.0 |
| --- | --- | --- | --- |
| Acceptance by companies | Highest | Lowest; Google bans it entirely | Medium |
| Stops others selling it as a service | No | Partly: modified versions must be published | Very weak |
| Explicit patent grant | Yes | Yes | Yes |
| Risk of a later license change | Low without a CLA | Depends on the CLA | Low without a CLA |

Other findings:

- The CNCF charter requires Apache-2.0 for outbound code and the DCO for inbound contributions. Another license would close that path.
- Of the two living open source alternatives, GoAlert is Apache-2.0 and Regen is AGPL-3.0.
- No planned dependency conflicts with Apache-2.0. The only copyleft dependency is River (MPL-2.0), which is file-level copyleft and compatible when used unmodified as a library.
- The review lists four past license changes (Elastic, Grafana, HashiCorp, Redis). In each, one company held all the rights and decided alone. The original license did not matter: Apache, MPL and BSD projects were all changed. What prevents it is distributed copyright, which means no CLA.

## Decision

| Item | Choice |
| --- | --- |
| All code (server, web, mobile, CLI, Terraform provider, Helm chart) | Apache-2.0, one license |
| Commercial directory or second license | None. No `ee/` directory |
| Contributions | Developer Certificate of Origin 1.1, signed with `git commit -s`. No CLA |
| Documentation | CC BY 4.0. Code samples inside documentation are Apache-2.0 |
| Name and logo | Covered by a short `TRADEMARKS.md` |
| SSO, RBAC, audit log, Terraform | Always part of the open source edition |

CI checks the `Signed-off-by` line on every commit of a pull request, checks SPDX headers, and scans dependency licenses against an allow list. GPL, AGPL, SSPL and BSL dependencies are blocked.

## Consequences

- Without a CLA, the license cannot be changed without the agreement of every contributor. This is intended.
- Apache-2.0 does not stop anyone from hosting and selling the software. The remaining protections are the trademark policy and the pace of development.
- Contributors need no legal paperwork beyond signing off commits. The steps are in [CONTRIBUTING.md](../../CONTRIBUTING.md).
- If the goal ever changes to revenue from a hosted edition or to dual licensing, this decision must be reopened before the first outside contribution is merged. After that, it is practically fixed.
- If River moves to a non-open license, the project replaces the queue library, not its own license.
- The license text is in [LICENSE](../../LICENSE); attributions are in [NOTICE](../../NOTICE).

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| AGPL-3.0 | Excludes part of the company users and contributors in exchange for protection the project does not need |
| MPL-2.0 | Does not stop hosted resale and still needs review under CNCF and ASF policies |
| MIT or BSD | No explicit patent grant |
| BSL, Elastic License, SSPL | Not open source licenses under the OSI definition |
| A CLA | Lets the owner relicense, which removes the proof behind the "nothing held back" commitment |
| Open core with an `ee/` directory | Contradicts the commitment on SSO, RBAC, audit log and Terraform |

Sources: [Google AGPL policy](https://opensource.google/documentation/reference/using/agpl-policy), [CNCF charter](https://github.com/cncf/foundation/blob/main/charter.md), [DCO 1.1](https://developercertificate.org/), [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), [GoAlert license](https://github.com/target/goalert/blob/master/LICENSE.md), [Mozilla MPL 2.0 FAQ](https://www.mozilla.org/en-US/MPL/2.0/FAQ/), [HashiCorp license change](https://www.hashicorp.com/blog/hashicorp-adopts-business-source-license), [Redis license change](https://redis.io/blog/redis-adopts-dual-source-available-licensing/), [OSI on SSPL](https://opensource.org/blog/the-sspl-is-not-an-open-source-license).
