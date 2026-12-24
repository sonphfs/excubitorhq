# Threat model

This document lists what can go wrong with Excubitor (working name) on each attack surface, which control answers each threat, and which milestone must deliver that control before it can ship.

> **Status: design phase.** There is no code yet. Every control below is a requirement, not an implemented feature. Numeric limits (sizes, rates, deadlines) are proposals that have not been benchmarked. Protocol details of third-party services (Slack, Telegram, Twilio, cel-go, GitHub) were written from working knowledge and must be checked against the official documentation at implementation time.

This is the baseline version. Task EXC-101 in milestone M0 extends it with a data flow diagram and trust boundaries. The model is reviewed at the start of every milestone.

Related documents: how to report a vulnerability is in the [security policy](../SECURITY.md); what the project is and its current state is in the [README](../README.md).

## Contents

- [How to read this document](#how-to-read-this-document)
- [What an attacker wants](#what-an-attacker-wants)
- [Threats by surface](#threats-by-surface)
- [Security requirements that gate each milestone](#security-requirements-that-gate-each-milestone)
- [Supply chain plan](#supply-chain-plan)
- [Known gaps and open decisions](#known-gaps-and-open-decisions)
- [Sources](#sources)

## How to read this document

Threats are classified with STRIDE.

| Letter | Category |
| --- | --- |
| S | Spoofing |
| T | Tampering |
| R | Repudiation |
| I | Information disclosure |
| D | Denial of service |
| E | Elevation of privilege |

Codes of the form `EXC-nnn` are backlog tasks. A pull request that implements a control refers to the task code. Milestone names and versions used here:

| Milestone | Version | Label |
| --- | --- | --- |
| M0a Repository foundation and signing chain | no release | |
| M0x Opsgenie raw capture tool | v0.1.0 | preview |
| M0 Foundation | v0.1.x | preview |
| M1a Alpha | v0.2.0 | alpha |
| M1b Beta | v0.3.0 | beta |
| M1c Full paging core | v0.4.0 | stable 0.x |
| M2 Incident coordination | v0.5.0 | stable 0.x |
| M3 Platform | v0.6.0, then v1.0.0 when eligible | stable |
| M4 Mobile | next MINOR | |
| M5 Learning | next MINOR | |
| M6 Extensions | next MINOR | |

## What an attacker wants

An on-call system decides who is woken at 3 a.m. and holds the credentials of every notification channel. Five outcomes matter most.

| Goal | Consequence |
| --- | --- |
| Suppress a real alert, or resolve or acknowledge it falsely | A real incident pages nobody |
| Inject fake alerts | Responders are paged for nothing and stop trusting pages |
| Steal channel credentials (chat bot tokens, SMS and voice provider keys, SMTP, OIDC client secret) | The attacker sends messages and places calls on the operator's account and bill |
| Read on-call schedules, phone numbers and incident data | Personal data and internal service names leak |
| Use the server as a proxy into the operator's network (SSRF) | Cloud metadata and internal services are reached from a trusted host |

## Threats by surface

Each surface has one table. The line under the table names the milestone and the tasks that deliver the controls.

### Public alert ingest endpoint

The endpoint is public and writes to the database before it answers 202, so it is both a spoofing target and a storage target.

| STRIDE | Threat | Control |
| --- | --- | --- |
| S | Fake alerts, or a fake `resolved` event, sent with a leaked token | Tokens stored as hashes, accepted in a header, masked in logs |
| T | A malformed payload breaks a parser | Fuzz targets for each accepted format |
| D | Large bodies, deeply nested JSON or a request flood fill the database | Body cap of 1 MiB (configurable, 413 above it), JSON depth cap, read timeouts; token bucket per IP before authentication and per integration after it; a daily byte quota per integration; 429 with `Retry-After` |
| I | Error messages reveal structure; tokens end up in reverse proxy logs | Generic errors; header-based tokens; a trusted proxy list so the client IP is not taken from an untrusted header |
| R | Nobody can tell which source sent an event | Source IP and integration ID recorded on each `alert_event` |

Delivered in: M1a (EXC-153, EXC-154), M1b (EXC-357, EXC-392).

### Integration, heartbeat and iCal tokens

These tokens are bearer secrets that often travel inside a URL.

| STRIDE | Threat | Control |
| --- | --- | --- |
| S | A leaked token is replayed; a forged heartbeat hides a dead job | 256-bit tokens from `crypto/rand` with a type prefix, stored as SHA-256, compared in constant time; rotation with an overlap window; revocation takes effect at once |
| I | An iCal URL exposes names and shifts to a third-party calendar service | A separate, revocable token per iCal feed |
| E | An ingest token works against other APIs | An integration token can only send alerts; it cannot call the configuration API |

Delivered in: M1a (EXC-153, EXC-226), M1b (EXC-332), M1c (EXC-501, EXC-502).

### User-written CEL expressions and message content

CEL has no built-in cost limit, and the output of a mapping is data controlled by whoever sends the alert.

| STRIDE | Threat | Control |
| --- | --- | --- |
| D | An expensive expression burns worker CPU and blocks the hot path | Caps on evaluation cost, expression size, nesting depth and output size; context cancellation; type check when the expression is saved |
| T | Output injects markup, mass mentions or voice commands into a notification | Message content is built by per-channel functions that escape (Slack mrkdwn, Telegram HTML, email HTML, TwiML); users do not write raw markup; `@channel` and `@here` are neutralized; length is cut |
| E | An extension function performs I/O | No extension function with I/O |
| I | An expression reads data outside the payload | A minimal environment that exposes only the payload |

Delivered in: M1a (EXC-156, EXC-216), M1b (EXC-318, EXC-393), M1c (EXC-485 for TwiML).

### Outgoing HTTP

Every feature that calls a URL entered by a user is an SSRF surface: the ntfy notifier, OIDC discovery, outgoing webhooks, workflow webhook actions, status page subscriber webhooks, self-hosted ticketing, AI endpoints and synthetic checks.

| STRIDE | Threat | Control |
| --- | --- | --- |
| E, I | SSRF to cloud metadata, internal services or loopback; DNS rebinding; redirects | One shared outgoing HTTP client. It checks the IP at connect time, always blocks loopback, link-local and metadata addresses, blocks private ranges by default (opened only by an allow list in the configuration file, never through the UI), does not follow redirects, and never returns the response body to the user. A lint rule forbids `http.DefaultClient` outside this package |
| S | A receiver cannot tell a real webhook from a fake one | HMAC-SHA256 over ID, timestamp and body; secret rotation |
| T | Replay of a captured webhook | The timestamp is part of the signature; sample verification code for receivers |
| D | A slow destination holds a worker | Timeouts, a response size cap, and a separate send queue outside the hot path |

Delivered in: M1b (EXC-330), M2 (EXC-665, EXC-666).

### Slack bot

| STRIDE | Threat | Control |
| --- | --- | --- |
| S | An unsigned callback; someone else presses the ack button | Signing secret check (HMAC-SHA256); account linking through a logged-in flow; a permission check before every action |
| T | Replay of an old request | Requests older than 5 minutes are rejected |
| R | An ack with no clear author | The acting user is written to the timeline |
| E | A chat command exceeds the user's permissions | Every chat command checks the linked user's permissions; a person outside a team cannot declare an incident for that team |
| I | A leaked bot token; a public incident channel | Bot token encrypted at rest; minimal app scopes; Socket Mode by default, so no inbound endpoint is needed |

Delivered in: M1b (EXC-316, EXC-317, EXC-318), M2 (EXC-623).

### Telegram bot

Anyone in a group can press an inline button, so a button press is never treated as an identity.

| STRIDE | Threat | Control |
| --- | --- | --- |
| S | A forged webhook; a group member presses a button for the on-call person; accounts matched by username | Long polling by default; webhook mode requires `secret_token` and the process refuses to start without it; account linking with a one-time code or deep link; every callback checks that `from.id` is linked and has permission on the alert group |
| T | Edited `callback_data` | `callback_data` holds only an opaque 16-byte token that is checked on the server |
| I | Every member of a supergroup sees incident data; a leaked bot token gives full control of the bot | Bot token encrypted at rest; guidance on group membership |

Delivered in: M1a (EXC-213, EXC-214, EXC-215), M2 (EXC-623).

### SMS and voice

| STRIDE | Threat | Control |
| --- | --- | --- |
| S | A forged provider callback | Provider callback signature check; a forged webhook is rejected |
| S | A spoofed sender number used to acknowledge | Acknowledgement by SMS reply is not in the M1c backlog. Voice acknowledgement uses a key press inside the call. If SMS reply is added later, it needs a per-notification code and may only acknowledge, never resolve |
| D | SMS pumping, calls to premium numbers, verification bombing (a financial risk as well) | Phone number verification before use; daily quotas per person and per organization, after which sending stops and an admin is alerted; a country allow list |
| T | TwiML injected through an alert title | TwiML escaping |
| I | Alert content crosses the telephone network unencrypted | Minimal SMS content |

Delivered in: M1c (EXC-483, EXC-484, EXC-485).

### Signed ack links

Notifications through ntfy, and later every notification, carry a signed link as a fallback way to acknowledge.

| STRIDE | Threat | Control |
| --- | --- | --- |
| S | Anyone who sees the link acknowledges | The link is bound to one person and one alert group, expires, and works once |
| T | A link preview in a chat client triggers the action | GET never changes state; the action needs a confirming POST. Link preview behavior on Slack and Telegram is unverified and is checked in EXC-545 |
| E | The link is used to resolve an alert | The link can only acknowledge |

Delivered in: M1b (EXC-331), M1c (EXC-545).

### Secret storage

Secrets fall into two classes. Secrets that must be read back (bot tokens, provider keys, SMTP, OIDC client secret, AI keys) are encrypted. Secrets that only need comparison (API tokens, integration tokens, sessions) are stored as hashes.

| STRIDE | Threat | Control |
| --- | --- | --- |
| I | Secrets leak through database backups, logs, the API or Terraform state | AES-256-GCM with a 32-byte master key kept outside the database (environment variable or file); the process refuses to start without the key; the API never returns a secret after creation; sensitive attributes in the Terraform provider |
| T | Ciphertext swapped between rows | Additional authenticated data built from organization, table, column and row ID |
| E | Someone with database read access takes the tokens of every channel | Master key outside the database; key ID and a `keys rotate` command |

Delivered in: M1a (EXC-227, EXC-254), M3 (EXC-742).

### Login, authorization and organization isolation

The first design had a web UI and an API in phase 1 with no login. That is corrected: authentication and a deny-by-default authorization frame are part of the alpha.

| STRIDE | Threat | Control |
| --- | --- | --- |
| S | Session hijacking, CSRF, password guessing | Initial admin created by CLI or a one-time setup code, never "first visitor becomes admin"; argon2id; session cookies with HttpOnly, Secure and SameSite; CSRF protection; login rate limit; no default password |
| E | IDOR across teams or organizations; a new endpoint forgets its permission check | Deny-by-default middleware; one central policy function; an endpoint without a permission declaration fails CI; every sqlc query takes `organization_id`, enforced by a CI check |
| I | Any member sees phone numbers | Contact methods are returned only to the account owner and admins |
| E | A token with more power than needed | API tokens with scopes, expiry, last-used time and revocation |

Delivered in: M1a (EXC-225, EXC-226, EXC-228, EXC-229), M1b (EXC-376, EXC-377, EXC-435), M3 (EXC-710, EXC-711, EXC-712).

### OIDC login

| STRIDE | Threat | Control |
| --- | --- | --- |
| S | Account takeover through a matching email address | Accounts are linked by (`iss`, `sub`), never by email; `email_verified` false is rejected; a local account with the same email is not merged |
| S | Tokens with a wrong issuer, nonce or audience, or expired tokens | PKCE, state, nonce and issuer checks; a negative test suite against a fake provider |
| E, I | The issuer URL points at loopback or a metadata address | Discovery, JWKS and token requests go through the shared outgoing HTTP client |
| E | A user removed from a group keeps the role | Group-to-role mapping is re-evaluated at the next login |

Delivered in: M1c (EXC-515, EXC-516), M3 (EXC-700, EXC-701, EXC-702).

### Audit log

| STRIDE | Threat | Control |
| --- | --- | --- |
| R | An admin changes configuration and removes the trace | Append-only table; the application's database role has no UPDATE or DELETE on it; each record is also printed as JSON to stdout |
| T | Records are edited or deleted | Hash chain and a command that verifies it; export to a SIEM |
| I | Secrets or payloads leak into the log | A list of forbidden fields; secrets are never written |
| D | The log grows without bound | Configurable retention |

Delivered in: M1b (EXC-375), M3 (EXC-730).

### Public status page

| STRIDE | Threat | Control |
| --- | --- | --- |
| T, E | Stored XSS in an update reaches an admin session when both share an origin | A separate listener and origin, no admin cookie on the public origin, strict CSP, sanitized markdown |
| D | Public traffic affects the paging process; mail bombing through the subscribe form | The page is served from a static snapshot and stays up when the hot path and PostgreSQL are down; double opt-in; rate limit on the form |
| I | Internal service names leak; the subscriber list is enumerated | Components have their own public names |
| S | A fake update is published | A public update needs permission and a person who presses send; nothing is published automatically |
| E, I | SSRF through subscriber webhooks | Subscriber webhooks go through the shared outgoing HTTP client |

Delivered in: M5 (EXC-851, EXC-852, EXC-853, EXC-854).

### Push relay

The relay is a third party for every self-hosted installation.

| STRIDE | Threat | Control |
| --- | --- | --- |
| I | The relay reads incident content of every installation | End-to-end encryption between the installation and the device; the relay holds no decryption key and logs no content |
| S | A fake installation pushes to someone else's device | Installations register with a key pair; device tokens are bound to an installation |
| D | The relay stops and push is lost; the relay is abused for spam | Per-installation quotas; the next channel takes over when the relay is down; self-hosted ntfy as the alternative path |
| E | APNs or FCM keys leak | Signing keys and push keys are not kept on a single personal machine |

Delivered in: M4 (EXC-807, EXC-820, EXC-821, EXC-822, EXC-823). M4 does not start until there are at least two maintainers and a named owner for the Apple account, the Google account and the relay host (EXC-800).

### AI features

AI features are optional and off by default.

| STRIDE | Threat | Control |
| --- | --- | --- |
| T | Prompt injection through alert payloads and timeline messages | The model gets no tools and no permission to act; its output is untrusted text, escaped like alert data, and is always a draft |
| I | Incident data and secrets are sent to a model provider | Secret filtering before sending; an audit record of what was sent where; with AI off, no outbound request is made (network test) |
| E | SSRF through the model endpoint | Requests go through the shared outgoing HTTP client |
| D | Token cost | Quotas |

Delivered in: M6 (EXC-931, EXC-935, EXC-936). EXC-935 is mandatory for M6. EXC-931 and EXC-936 apply only if an AI feature is delivered.

### Synthetic checks

For synthetic checks, sending a request to a user-chosen address is the feature itself.

| STRIDE | Threat | Control |
| --- | --- | --- |
| E, I | A check is pointed at a metadata address, loopback or a private range | Only admins create checks; destinations are limited by a list in the configuration file; the response body is never returned; quotas |

Delivered in: M6 (EXC-901), only if synthetic checks are delivered.

### Opsgenie raw capture tool

The first public release is a command-line tool, not the server. It has its own short threat model, merged before the code is written (EXC-104).

| STRIDE | Threat | Control |
| --- | --- | --- |
| I | The Opsgenie API key leaks | The key is read from an environment variable and never written to the log |
| I | Export files hold names, email addresses and phone numbers | Files are created readable by the owner only; the tool prints a personal data warning; raw captures are never committed to the repository |
| S, T | A man-in-the-middle reads or alters the transfer | No flag to disable TLS verification |
| I | Data is sent somewhere unexpected | The tool sends requests only to the Opsgenie API, with a test that proves it |

Delivered in: M0x (EXC-104, EXC-137, EXC-141).

### Deployment defaults

Defaults matter because most installations run them unchanged.

| STRIDE | Threat | Control |
| --- | --- | --- |
| E | A fresh installation ships with known credentials | Two commands, `init` then `up`; `init` generates the encryption key and random passwords; no fixed credentials in Compose |
| E, I | An exposed database or debug endpoint | PostgreSQL does not publish a port to the host; `/metrics` and pprof are served on an internal listener |
| E | Container escape or tampering | Distroless image pinned by digest, non-root user, no shell, read-only root filesystem |
| I | The installation phones home | No telemetry and no outbound request unless the operator configures one, proven by a network test |

Delivered in: M1a (EXC-250, EXC-254, EXC-255), M1b (EXC-332, EXC-333), M1c (EXC-458 for web security headers).

## Security requirements that gate each milestone

A milestone is not reached until its security requirements are proven by a test or an artifact. The full exit criteria, including the non-security ones, belong to the [roadmap](../ROADMAP.md); this section lists only the security gates.

| Milestone | Security requirements that must hold before release | Tasks |
| --- | --- | --- |
| M0a | Direct push to `main` is rejected. Two-factor authentication is enforced on the organization. Private Vulnerability Reporting is on and a test report arrives. CodeQL, vulnerability scanning, secret scanning and Dependabot run on `main`. A release rehearsal on a test tag produces a binary, checksums, signatures, an SBOM and provenance, and `cosign verify` and `gh attestation verify` pass on a clean machine. No personal email address is in the repository or its pushed history | EXC-010, EXC-018, EXC-061, EXC-062, EXC-063, EXC-066, EXC-067, EXC-072, EXC-080 to EXC-083 |
| M0x (v0.1.0) | The short threat model for the capture tool is merged before the code. The API key is not logged, export files are owner-readable only, TLS verification cannot be disabled, and no request goes anywhere but the Opsgenie API. Artifacts are signed as in M0a | EXC-104, EXC-137, EXC-084 |
| M0 | This threat model, the ADR on tokens and secret encryption, and the ADR on authentication, authorization and audit for M1 are merged. The data model uses a hash column instead of a token column. Lint blocks queries without `organization_id`. The Best Practices Badge is registered | EXC-100, EXC-101, EXC-071 |
| M1a (v0.2.0) | A walk over the whole OpenAPI spec finds no admin endpoint that answers 2xx without authentication. A database dump holds no raw token or secret. Tokens do not appear in logs. Ingest enforces the body cap and JSON depth cap. The CEL sandbox stops a set of hostile expressions within its time budget. A set of 30 hostile payloads produces no mention, fake link or HTML tag on Telegram and email. An ack from an unlinked Telegram user is rejected and the state does not change. A fresh Compose installation has no fixed credentials | EXC-153, EXC-154, EXC-156, EXC-214, EXC-215, EXC-216, EXC-225 to EXC-229, EXC-255 |
| M1b (v0.3.0) | The shared outgoing HTTP client blocks loopback, metadata addresses, DNS rebinding and redirects into private ranges. Slack requests with a bad signature or older than 5 minutes are rejected. Ingest rate limits and byte quotas hold under test. Every write through the API produces exactly one audit record. API tokens have scopes and expiry. Organization A cannot read or change resources of organization B on any endpoint. Fuzz targets run nightly. The default installation attempts no outbound connection. The security checklist is signed in the release pull request, and no known vulnerability of high severity or above is open | EXC-316, EXC-317, EXC-318, EXC-330, EXC-333, EXC-357, EXC-375, EXC-376, EXC-377, EXC-392, EXC-435, EXC-436 |
| M1c (v0.4.0) | OIDC links accounts by (`iss`, `sub`), passes the negative test suite and uses the shared outgoing HTTP client. A forged voice webhook is rejected. Phone numbers are verified, daily quotas stop sending, and TwiML is escaped. Web security headers pass a scan in CI. An independent review of five sensitive packages (authentication, secret encryption, outgoing HTTP, escalation, inbound chat gateway) is complete and the `main` ruleset requires one approval | EXC-449, EXC-458, EXC-483, EXC-485, EXC-515, EXC-516 |
| M2 (v0.5.0) | Outgoing webhooks are signed with HMAC and go through the shared outgoing HTTP client. Workflows have quotas and loop protection and run with the permissions of their creator. Incident chat commands check permissions | EXC-623, EXC-643, EXC-665, EXC-666 |
| M3 (v0.6.0) | The RBAC matrix generated from OpenAPI is green on 100% of endpoints. OIDC group mapping is tested and the M1c negative suite is still green. The audit hash chain check detects an edited or deleted record. Terraform state holds no raw secret. The Best Practices Badge is at the passing level and a security review is complete | EXC-702, EXC-712, EXC-730, EXC-742, EXC-779 |
| M4 | The test `TestRelayCannotDecrypt` is green. Per-installation quotas block abuse. App signing keys and APNs and FCM keys are not on a single personal machine. Device revocation takes effect at once | EXC-807, EXC-820, EXC-821, EXC-822 |
| M5 | The status page runs on its own origin with no admin cookie and its XSS tests fail to inject. No mail is sent to an unconfirmed address. Ticketing tokens use minimal scopes and webhooks with a bad signature are rejected | EXC-852, EXC-853, EXC-866, EXC-867 |
| M6 | With AI off (the default), a network test finds no outbound request. If AI ships: the prompt injection suite produces no action and no markup. If synthetic checks ship: only admins create them and checks against metadata addresses are blocked | EXC-935, EXC-936, EXC-901 |

Two rules follow from this table.

- **The word "production" is not used before v0.4.0.** Alpha and beta are for running alongside an existing tool. If no second person is available for the independent review (EXC-449), beta ships with the note "no independent review yet", and v0.4.0 keeps the pre-release flag and the beta label until the review is done.
- **v1.0.0 needs a completed security review and the Best Practices Badge at the passing level** (EXC-779). A paid external review depends on funding; until then the review is done by the community, and the release notes say so.

Lower-priority security work that does not block a milestone: revocable secret URLs and an internal listener for `/metrics` (EXC-332), fuzzing of CEL and signature checks (EXC-393), signed fallback ack links on every notification (EXC-545), payload retention and field masking (EXC-667), continuous fuzzing with ClusterFuzzLite on pull requests (EXC-981).

## Supply chain plan

The supply chain controls are built in M0a, before the first public release. M0a has a target date of 2027-02-18 and a no-later-than date of 2027-02-25, with medium confidence. These are target dates, not commitments.

### Repository and CI hardening

| Control | Task |
| --- | --- |
| Two-factor authentication required for the organization; members default to read-only | EXC-061 |
| Ruleset on `main`: pull request and status checks required, squash only, force push and branch deletion blocked; a ruleset for `v*` tags | EXC-062 |
| Secret scanning, push protection and Dependabot alerts on | EXC-062 |
| Workflow `permissions` read-only at the top level; every action pinned to a commit SHA; no `pull_request_target`; actionlint | EXC-063 |
| CodeQL and dependency review on every pull request | EXC-066 |
| govulncheck and osv-scanner on pull requests and daily; gitleaks on pull requests | EXC-067 |
| Dependency policy: criteria for a new dependency, license allow list checked in CI, `go mod verify`, `npm ci --ignore-scripts` | EXC-068, EXC-452 |
| Dependabot for gomod, github-actions and docker (npm once the web directory exists), weekly, with a 7-day wait after a new version appears | EXC-072 |
| DCO sign-off checked on every pull request | EXC-073 |

The `main` ruleset requires zero approvals while there is one maintainer, because requiring one approval from a single person would force admin bypass. It is raised to one approval as soon as a second maintainer exists (EXC-449).

### OpenSSF Scorecard, check by check

The targets below are expectations based on the published check criteria. They are not measurements. The real scores exist only after the Scorecard workflow runs (EXC-070), and the project publishes the measured score of each check every month (EXC-145), not one total and not the expected values.

| Check | Expected result | How | Note |
| --- | --- | --- | --- |
| Security-Policy | 10 | `SECURITY.md` (EXC-018) | Needs a reporting URL, a description and response deadlines |
| Token-Permissions | 10 | EXC-063 | Read-only at workflow level; write permissions declared per job |
| Pinned-Dependencies | 10 | EXC-063, EXC-072, EXC-250 | Actions by SHA, base image by digest, no `@latest` |
| Dangerous-Workflow | 10 | EXC-063 | No `pull_request_target` for build or test |
| SAST | 10 | EXC-066 | CodeQL on every pull request |
| Dependency-Update-Tool | 10 | EXC-072 | Dependabot |
| Vulnerabilities | 10 | EXC-067 | Depends on fixing findings in time |
| Binary-Artifacts | 10 | Convention, EXC-452 | No built JavaScript bundle in git; the web UI is built in CI and embedded |
| License | 10 | `LICENSE` at the repository root | Apache-2.0 |
| CI-Tests | 10 | EXC-062, EXC-063 | Tests are a required status check |
| Packaging | 10 from M1a | EXC-251 | Needs the workflow that publishes the image to GHCR |
| Fuzzing | 10 from M1b | EXC-392 | Native Go fuzz functions; not met before M1b |
| Signed-Releases | 8, aiming for 10 | EXC-081 | 8 points for `*.sigstore.json` files; 10 points need `*.intoto.jsonl` in the release. Whether Scorecard accepts provenance exported by `actions/attest-build-provenance` under that name is unverified |
| SBOM | Pass | EXC-080 | The detailed scoring criteria have not been read |
| CII-Best-Practices | 2 in M0, 5 in M3 | EXC-071, EXC-779 | 2 points for "in progress", 5 for passing |
| Maintained | 0 for the first 90 days, then 10 | At least one commit every week | A repository younger than 90 days cannot score |
| Branch-Protection | Unverified; may stop at tier 1 (3 points) | EXC-062, EXC-449 | With zero required approvals the higher tiers are out of reach; tier 4 and above need a second reviewer |
| Code-Review | Low | Second maintainer (EXC-442, EXC-449) | One person who merges their own changes has no independent approval |
| Contributors | Low | Outside the project's control | Needs contributors from at least 3 organizations |

Three checks (Code-Review, Branch-Protection, Contributors) depend on the number of maintainers and contributors. With one engineer they stay low even when everything else is done correctly.

### Release signing

Releases are built only on GitHub Actions, never on a personal machine, and signed without long-lived keys.

| Element | Plan | Task |
| --- | --- | --- |
| Build | GoReleaser on GitHub Actions, `CGO_ENABLED=0`, `-trimpath`; binaries for four platforms and a checksum file | EXC-080 |
| Signature | Sigstore cosign, keyless, in a workflow that runs on `v*` tags; `*.sigstore.json` attached to the GitHub Release | EXC-081 |
| Verification guide | On a clean machine, `cosign verify` and `gh attestation verify` both pass | EXC-082 |
| Rehearsal | One full rehearsal on a test tag, which is deleted afterwards | EXC-083 |
| First signed public release | v0.1.0, the Opsgenie raw capture tool: target date 2027-03-03, no later than 2027-03-11 | EXC-084 |
| Container image | Multi-architecture image (amd64, arm64) on `ghcr.io/<org>/<repo>`, signed with cosign keyless, with an attestation | EXC-251 (M1a) |
| Helm chart | Pushed as an OCI artifact with a signature | EXC-676 (M2) |

Personal GPG keys are not used to sign releases.

### SLSA

The project will claim **SLSA Build L2** and nothing higher.

| Level | What it requires | Position |
| --- | --- | --- |
| Build L1 | Provenance that describes who built the artifact, with which process and from which inputs | Met by the release workflow (EXC-081) |
| Build L2 | Build on a hosted platform that generates and signs the provenance itself | The level the project will claim. Provenance comes from `actions/attest-build-provenance` and is attached to the release as `*.intoto.jsonl` |
| Build L3 | A hardened build platform that resists tampering during the build | Not claimed. `slsa-github-generator` is not used, because the stack research found that repository archived. L3 is reconsidered if the build step moves to a reusable workflow; that path has not been verified |

The levels above were read from version 1.1 of the specification, which is now marked retired. Version 1.2 is current and its changes have not been reviewed.

### SBOM

Every release carries an SBOM in SPDX format, generated by syft through GoReleaser (EXC-080). The SBOM is attached to the GitHub Release next to the signatures and provenance. A file `THIRD_PARTY_LICENSES` is generated automatically (EXC-068).

### Best Practices Badge

The project registers for the OpenSSF Best Practices Badge in M0 (EXC-071) and opens one issue for each unmet MUST criterion. The passing level is an exit criterion of M3 (EXC-779). Among others, passing requires a response to vulnerability reports within 14 days and no publicly known vulnerability of medium severity or above left unfixed for more than 60 days; the targets in the [security policy](../SECURITY.md#response-times) are set to meet both.

### Relation to the criticality score

None of this adds points to the OpenSSF criticality score directly. The formula counts repository age, contributors, organizations, commits, releases, issues and mentions. A criticality score of 0.4 is a goal of the project, not its current state: there is no public repository and no score yet, and one engineer working alone has a ceiling of 0.32 by the way the tool scores. The supply chain work helps only indirectly, by making signed releases routine and by giving contributors a reason to trust the project.

## Known gaps and open decisions

The model has gaps that the project states openly.

| Gap | Effect | Handling |
| --- | --- | --- |
| One maintainer holds every permission | A compromised account means loss of the repository, the release path and the vulnerability channel | Hardware-key two-factor authentication, keyless signing (no long-lived key to lose), a second organization owner before v0.1.0 (EXC-007), a second maintainer before beta (EXC-442) |
| No second recipient for vulnerability reports yet | Response targets are at risk when the lead is away | Open decision for the project owner, due before v0.1.0; recorded as "(to be added)" |
| No budget decided for an independent security review before 1.0 | The review may be done by the community only | Open decision; the release notes state which kind of review was done |
| Dependencies with a single maintainer or below 1.0 (pgx, go-telegram/bot, River, cel-go, slack-go) | A security fix may be slow or missing | Wrapped behind interfaces, daily govulncheck, ready to fork temporarily |
| Third-party protocol details are unverified | A control may not match the real API | Checked against official documentation when each adapter is written |
| The SMTP server configured by an admin is not classified yet | It is an outgoing connection to an address a user enters, but it is not HTTP, so it is unclear whether the shared outgoing client policy covers it | EXC-101 must state whether SMTP is inside or outside that policy |
| Numeric limits are proposals | A limit may be too loose or too tight | Measured first, then documented (for example the CEL time budget in EXC-156) |
| Personal data: phone numbers, on-call schedules, audit records | Data protection rules may apply; the legal details have not been verified | Configurable retention, user deletion and anonymization, field masking (EXC-667); the operator of an installation is the data controller |
| Master key handling adds an installation step | The promise of a one-command start no longer holds | Two commands, `init` then `up`; `init` generates the key |

## Sources

Statements about external projects come from the project's internal research reports. The URLs below are the ones those reports cite.

- OpenSSF Scorecard checks: https://github.com/ossf/scorecard/blob/main/docs/checks.md
- OpenSSF Best Practices Badge criteria: https://www.bestpractices.dev/criteria/0 and https://github.com/coreinfrastructure/best-practices-badge/blob/main/docs/criteria.md
- SLSA build levels: https://slsa.dev/spec/v1.1/levels and https://slsa.dev/spec/v1.2/
- Build provenance: https://github.com/actions/attest-build-provenance and https://github.com/slsa-framework/slsa-github-generator
- OpenSSF criticality score: https://github.com/ossf/criticality_score/blob/main/README.md
