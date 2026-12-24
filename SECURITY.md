# Security Policy

Excubitor (working name) will page people when production breaks. A vulnerability here can silence real alerts, so security reports get the highest priority.

> **Status: design phase.** There is no code and no release yet. This policy describes how reports are handled from the day the public repository `<org>/<repo>` exists. Sections that depend on a release say so.

The threats this project designs against, the security requirements that gate each milestone and the supply chain plan are in the [threat model](docs/threat-model.md).

## Supported versions

There is no release yet, so no version receives security fixes today.

| Version | Security fixes |
| --- | --- |
| No release yet | Not applicable |
| Before 1.0: latest minor release (0.x) | Yes, once it exists |
| Before 1.0: older releases | No |
| From 1.0: the two most recent minor releases | Yes |

Every release before v0.4.0 carries the GitHub pre-release flag (preview, alpha, beta). Those releases are for trial use alongside an existing tool, not as the only paging tool.

## Reporting a vulnerability

Report privately through GitHub Private Vulnerability Reporting. It is the only reporting channel.

1. Open `https://github.com/<org>/<repo>/security/advisories/new`.
2. Describe the issue (see the list below).
3. Submit. Only the maintainers and you can see the report.

Do not open a public issue, discussion or pull request for a vulnerability.

Please include:

- the affected version or commit;
- the deployment mode (Docker Compose, Helm, single binary);
- steps to reproduce, or a proof of concept;
- the impact you expect.

Do not include real credentials, tokens or personal data of third parties.

The organization and repository names are not final, so the URL above uses a placeholder. Private Vulnerability Reporting is switched on when the public repository is created, and a test report must arrive before milestone M0a closes (target date 2027-02-18, no later than 2027-02-25).

## Response times

These are targets, not guarantees. The baseline staffing is one full-time engineer, and before 1.0 the targets are best effort.

| Step | Target |
| --- | --- |
| Acknowledgement of your report | within 3 business days |
| Initial assessment and severity (CVSS) | within 7 days |
| Status updates | at least every 14 days |
| Fix released: critical | within 7 days of confirmation |
| Fix released: high | within 30 days |
| Fix released: medium | within 60 days |
| Fix released: low | next regular release |

If you have not heard back within 7 days, add a comment to the same advisory.

Who receives reports:

| Role | Person |
| --- | --- |
| Maintainers | (to be added) |
| Second recipient, able to ship a fix when the lead is away | (to be added) |

The second recipient is an open decision for the project owner, due before v0.1.0. Until it is made, one person receives every report, and the acknowledgement target is at risk whenever that person is away.

## Disclosure process

The project follows coordinated vulnerability disclosure.

1. We confirm the report and agree a publication date with you. The default is the day a fix is released, and no later than 90 days after your report.
2. We prepare the fix without discussing it in public.
3. We release the fix. A security fix may ship outside the regular two-week release schedule.
4. We publish a GitHub Security Advisory and request a CVE through GitHub when appropriate.
5. The release notes describe the fix and name the CVE.
6. We credit you, unless you ask us not to.

## Scope

The scope grows as the project ships. Only the first row applies today.

| Component | In scope from |
| --- | --- |
| Repository contents: design documents, CI workflows, release configuration | Now |
| Opsgenie raw capture tool | v0.1.0 (preview) |
| Server binary, CLI, official container images, Docker Compose files | v0.2.0 (alpha) |
| Web UI | v0.4.0 |
| Helm chart | v0.5.0 |
| Terraform provider | v0.6.0 |
| Mobile apps and push relay | The release that closes milestone M4 |

Reports we especially want:

- authentication or authorization bypass;
- data access across teams or across organizations;
- forging or suppressing alerts;
- forging an acknowledgement through chat, SMS or voice callbacks;
- SSRF through outgoing webhooks or notifier URLs;
- escape from the template or expression sandbox;
- secret disclosure through the API, logs or backups;
- weaknesses in release signing or the build pipeline.

Out of scope:

- vulnerabilities in third-party services (Slack, Telegram, SMS and voice providers) that this project cannot fix;
- findings that require an already compromised host, database or administrator account;
- denial of service by volume alone against an instance that runs without the documented rate limits;
- reports from automated scanners without a demonstrated impact;
- social engineering.

## Safe harbor

We will not pursue legal action against researchers who:

- act in good faith;
- test only against their own installations;
- avoid privacy violations and service disruption;
- give us reasonable time to fix the issue before disclosure.

## Verifying releases

There is nothing to verify yet. The plan is that every release artifact is signed with Sigstore cosign (keyless) from the GitHub Actions release workflow and ships with an SBOM and build provenance. Verification instructions will be linked here when the first release is published. Details: [supply chain plan](docs/threat-model.md#supply-chain-plan).

## No bug bounty

The project does not offer monetary rewards.
