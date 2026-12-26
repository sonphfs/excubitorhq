# ADR-0030: Authentication in the first releases

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-100 (milestone M0), together with ADR-0020 on secrets and tokens. Passwords, sessions and the first admin exist since EXC-225 (2026-12-26), API tokens since EXC-226, permissions since EXC-228, and audit records since EXC-375. The role `api` serves the API.

## Context

The original roadmap gave phase 1 a web UI and an API but no sign-in. OIDC, RBAC and audit log were all in phase 3. A paging tool with an open admin API cannot be run even inside a private network: anyone who reaches it can silence alerts or change who is paged.

The roles disagreed on how much to pull forward. Security wanted local accounts, OIDC, an authorization framework and audit writing all in the first milestone. Development wanted local accounts first and OIDC at M3.

## Decision

Authentication exists from the first alpha. It grows by milestone.

| Milestone | Version | What ships |
| --- | --- | --- |
| M1a | v0.2.0 | Local accounts. The first admin is created by a CLI command or a one-time code; there is no default password. Passwords hashed with argon2id. Session cookies are HttpOnly, Secure and SameSite, with CSRF protection and a sign-in rate limit. API tokens carry a type prefix, are stored as hashes and can be revoked. Deny-by-default middleware with 2 roles |
| M1b | v0.3.0 | Audit records are written (append-only). API tokens gain scopes and expiry |
| M1c | v0.4.0 | OIDC sign-in, linked by (`iss`, `sub`), never by email, with a negative test suite |
| M3 | v0.6.0 | Group-to-role mapping, RBAC with 4 roles, audit UI and hash chain (ADR-0024, planned) |

Rules that hold from M1a:

- No admin endpoint returns 2xx without authentication. A test walks the whole OpenAPI spec to check this (EXC-229).
- An integration token can only send alerts. It cannot call the configuration API.
- A new endpoint without a declared permission fails CI.
- Chat users are linked to accounts before their button presses count (see [ADR-0018](0018-chat-model-telegram-and-slack.md)).

**Values, as built with EXC-225.** They are constants and proposals.

| What | Value |
| --- | --- |
| argon2id | 19 MiB, 2 passes, 1 thread: the minimum that OWASP recommends. At most two hashes at a time in one process |
| Password | At least 12 characters. The commands `excubitor admin create` and `reset-password` make one up and print it once |
| Session | 7 days from the sign-in, not extended by use. A new password ends all sessions of the user |
| Sign-in limit | 5 attempts in 15 minutes for one email address from one network address, also for the right password. A success resets it |

A new password does not end the API tokens of the user, because scripts depend on them. They are revoked one by one, and an API token cannot create another one.

The limit is counted in each process, so two replicas allow twice as many. Behind a proxy every client has the address of the proxy, unless `EXCUBITOR_TRUSTED_PROXIES` names it (EXC-357). Without that setting somebody who knows an email address can keep its owner from signing in for 15 minutes at a time. Running sessions are not affected.

**API tokens, as built with EXC-376.** Both kinds start with `exc_api_`.

| | Personal token | Service token |
| --- | --- | --- |
| Belongs to | A user, who creates and revokes it | The organization. Admins create and revoke it, and it stays when they leave |
| May do | What the user may do at that moment | What its role (`admin` or `user`) may do, but nothing about the person who calls |
| Scope | `read` refuses every operation that changes something. `write` can also read, and is the default | The same |
| End | Optional. From then on the answer is 401 | The same |

The time of the last use is kept to the minute, so that a busy token does not write its row with every request. A token without a scope or an end is allowed, because scripts of the alpha depend on it; whether an end should be required is open.

**Permissions of the 2 roles, as built with EXC-228.** A proposal: the sources name no table.

| Permission | Who | Operations |
| --- | --- | --- |
| `public` | Anybody | Sign in |
| `signed_in` | Every user | Read the configuration, create and delete overrides of a schedule, test a mapping, manage their own session, password and API tokens |
| `self_or_admin` | The user in the path, and admins | Change the name and time zone of a user, and see and change contact methods |
| `admin` | Admins | Everything else that changes something, tokens of integrations, the role and email address of a user, and payloads that could not be read |

- Every operation in `api/openapi.yaml` declares its permission as `x-permission`. The code holds the same table, and a test compares them.
- The policy function `auth.Allowed` runs before every handler. It refuses an operation without an entry.
- The role is read again for each request, so a change counts at once.

**Audit records, as built with EXC-375.** A proposal where the sources leave it open.

| Question | Answer |
| --- | --- |
| What leaves a record | Every operation of the API that changes something, once. Also a wrong password, and the commands `admin create`, `admin reset-password` and `keys rotate` |
| What leaves none | Reading, `testMapping`, a preview, a repeat with an `Idempotency-Key`, a configuration that the server already has, and a request that is refused for another reason than the password. Alerts are not audited |
| What it says | When, who (user and API token), from which address, the operation, the path with the ID of a new object, and the names of the fields in the body. It holds values only for `role`; of a configuration, the type, ID and action of each changed object |
| Where | The table `audit_log` and, as JSON, the standard output. Only the table has the records of the commands |
| How long | Forever, until a retention period is decided |

- One middleware writes the record in the transaction of the change, so there is never one without the other. A new operation is covered without doing anything, and a test calls every operation of the OpenAPI document to prove it.
- Naming fields instead of listing forbidden ones means that a new secret cannot get into a record by mistake.
- **Who can change a record.** The server and `excubitor migrate` use one database role, which owns the table, so taking privileges away would not bind it. A trigger refuses `UPDATE`, `DELETE` and `TRUNCATE` for every role, also for the owner and for a superuser, as for `oncall_shift_log`. What remains: somebody who can run any SQL as the owner can disable the trigger first. The copy on the standard output is out of their reach if it is collected elsewhere, and the hash chain of EXC-730 will show the gap. A role of its own for `serve` would close this, but every installation would have to set up two roles, and the maintenance of partitions needs the owner ([ADR-0010](0010-partitioning-and-retention-of-alert-event.md)).
- Whoever can reach the sign-in can add records with wrong passwords. How many is bounded by the cost of a password hash, not by a limit for each address.

## Consequences

- Authorization is checked at one point from the start, so M3 changes the policy and not the structure.
- The alpha has no web UI; sign-in at that stage protects the API and the CLI.
- Teams that require single sign-on must wait for M1c. OIDC is needed only once the web UI serves a whole team.
- In the alpha, API tokens have no scope and no expiry. This is stated in the alpha release notes. Tokens from that time keep the scope `write` and no end.
- OIDC discovery and JWKS requests go through the SSRF-safe outbound client (ADR-0021, planned).
- OIDC is never an add-on of a paid edition (see [ADR-0029](0029-license-and-contribution-terms.md)).

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| No sign-in in the first release "because it runs on an internal network" | Anyone on that network could silence paging |
| "First visitor becomes admin" | Rejected by the security review: whoever reaches the instance first owns it |
| OIDC in the first alpha | The alpha has no web UI; it would delay the first runnable release |
| OIDC only at M3, as in the original roadmap | A web UI for a whole team at M1c needs it |
| Linking OIDC accounts by email | Rejected by the security review; an email address is not a stable identity, (`iss`, `sub`) is |
| A default admin password | The install flow is `init` then `up`, with no default password anywhere |
