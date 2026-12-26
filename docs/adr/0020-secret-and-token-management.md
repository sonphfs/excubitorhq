# ADR-0020: Secret and token management

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-100 (milestone M0), together with [ADR-0030](0030-authentication-in-first-releases.md) on authentication. The encryption is in `internal/platform/secret` (EXC-227), the tokens are in `internal/platform/token` (EXC-153, EXC-226).

## Context

The original design put the integration token in the URL path, stored tokens in readable form, and said "secrets are encrypted" without saying where the key is. The security review found (design correction D16):

- A token in a URL path ends up in proxy and access logs.
- Anyone who can read the database, or a backup of it, can send fake alerts, send a fake `resolved` event, or take the bot tokens of every channel.
- A key that is generated silently and kept next to the data is lost with the volume, or leaks with the backup (D29).

The system holds two different kinds of secret (see the [threat model](../threat-model.md), sections on tokens and on secret storage):

- Secrets the system must read back to use: bot tokens, provider keys, the SMTP password, the OIDC client secret, AI keys.
- Secrets the system only compares with what a caller presents: integration tokens, API tokens, sessions.

Requirement N16 covers both and is a Must at M1a.

## Decision

Each kind gets its own mechanism. A secret that only needs comparison is never stored in a form that can be read back.

![How secrets and tokens are stored](../diagrams/secret-storage.svg)

Editable source: [secret-storage.drawio](../diagrams/secret-storage.drawio).

**Secrets that must be read back: envelope encryption.**

- Each secret value is encrypted with AES-256-GCM under its own random data key. The data key is encrypted with AES-256-GCM under the master key. The database stores the encrypted data key, the nonces, the ciphertext and the ID of the master key that was used.
- The master key is 32 bytes and lives outside the database, in the environment variable `EXCUBITOR_MASTER_KEY`, as 64 hexadecimal digits. `init` generates it into `.env` (EXC-254).
- Without a usable master key the process does not start. It does not generate one on its own at `serve` time.
- The additional authenticated data is built from the organization and the name of the secret, which are the primary key of its row, and says whether the value or its data key is encrypted. A ciphertext copied to another row fails to decrypt.
- Nonces come from `crypto/rand` and are stored in front of what they encrypt. A data key encrypts one value and is replaced when the value changes.
- The API never returns a secret after it is created. A read returns only that a value is set.
- Secrets are not written to logs, to audit records or, in raw form, to Terraform state (EXC-375, EXC-742).

**Key ID and rotation.**

- Every master key has an ID: the first 8 bytes of a SHA-256 of the key. Nobody chooses it, so two keys cannot get the same ID by mistake. Every stored secret records the ID of the key that wraps its data key.
- The process can load more than one master key at a time: one current key for new writes, and others for reading (`EXCUBITOR_OTHER_MASTER_KEYS`).
- The command `keys rotate` re-encrypts every data key under the current master key. It does not touch the secret values themselves. When it has finished, no row refers to the old key ID and the old key can be removed from the configuration.
- The command works in one transaction: it moves every secret or none. Run again, it skips rows that are on the current key.
- Task EXC-227 is done when a rotation on test data succeeds.

**Tokens that are only compared: prefix and hash.**

- A token is 256 bits from `crypto/rand`, written after a prefix that names its type.
- The database stores the SHA-256 of the token in a hash column. No table has a column that holds a token in readable form. The raw value is shown once, at creation.
- Lookup is by the hash, through an index. A constant-time comparison is not needed: a caller cannot choose the hash that is compared, so the timing says nothing about a stored token.
- A token is accepted in a header. The integration token is also accepted in the URL, for alert sources that cannot set a header (EXC-153).
- Tokens are masked in logs. The prefix makes them recognizable to the masking code and to secret scanners.
- Revocation takes effect at once: the row is checked on every request.
- An integration token can be rotated with an overlap period, during which the old and the new token both work. After the period the old one is refused. The caller sets its length when the new token is created, up to 7 days (EXC-153).
- The first 4 characters after the type prefix are stored next to the hash, so that a person can tell tokens apart in a list. More than 230 random bits stay unknown.
- An integration token can only send alerts. It cannot call the configuration API (EXC-226).

Token types and when they arrive. The prefix strings are proposed; the sources require a prefix per type but do not give the strings.

| Type | Proposed prefix | Used for | Milestone | Task |
| --- | --- | --- | --- | --- |
| Integration token | `exc_int_` | Sending alerts to one integration | M1a | EXC-153 |
| API token | `exc_api_` | Calling the configuration API; scopes and expiry from M1b | M1a, M1b | EXC-226, EXC-376 |
| Session | none, cookie value | Sign-in sessions; stored as a hash | M1a | EXC-225 |
| Heartbeat and other secret URLs | `exc_hb_` | Revocable secret URLs | M1b | EXC-332 |
| iCal feed token | `exc_ical_` | One revocable token per calendar feed | M1c | EXC-501, EXC-502 |

**What this ADR does not cover.** Passwords use argon2id ([ADR-0030](0030-authentication-in-first-releases.md)). The opaque token in a chat button and the code that links a chat account are in [ADR-0018](0018-chat-model-telegram-and-slack.md). Signed acknowledge links are in the threat model.

**Data model.** Schema v0 (EXC-103) uses a hash column in place of a token column. All encrypted secrets are in one table, `secret`, with the key ID, the encrypted data key and the ciphertext, so that a rotation cannot miss any. Schema v0 planned a group of columns in each table that has a secret; a rotation would then need a list of these tables. The test of EXC-229 dumps the database after the test suite and finds no raw token and no raw secret.

**Open points.**

- None. Session values use the same hash column pattern (EXC-225).

## Consequences

- A database dump or a backup alone gives an attacker no working token and no channel credential.
- Losing the master key loses every stored channel credential. The operator must back the key up separately from the database, and the installation guide must say so.
- A lost token cannot be shown again. The user creates a new one.
- Rotating the master key rewrites one small value per secret, not the secrets themselves, so it is quick and can run while the system serves.
- SHA-256 without a salt is enough here because the input is 256 random bits, and it keeps the token check on the ingest path to one indexed read. It would not be enough for passwords, which is why passwords use argon2id.
- The installation needs two commands, `init` then `up`, instead of one (D29).
- A token in a URL can still reach a proxy log. The header form is the documented default, and the URL form stays only for sources that need it.
- A database restored onto a host that has a different master key cannot decrypt its secrets. At start, each role compares the key IDs in the database with its keys. If one is missing, the process ends with an error that names the ID. So that this also works before the first real secret is stored, the first start stores a secret `key_check` that has no other use. It is the only encrypted value so far: channel credentials are still read from the environment.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| Tokens stored in readable form (original design) | Database read access is enough to forge or resolve alerts |
| Tokens encrypted instead of hashed | The system never needs the token back; a hash cannot be reversed even with the master key |
| argon2id or bcrypt for tokens | Meant for low-entropy passwords; too slow for a check on every ingest request, and a 256-bit random token does not need it |
| Signed stateless tokens | Revocation would not take effect at once |
| Token only in the URL path (original design) | Leaks into proxy logs |
| Master key stored in the database | Whoever reads the database reads the key |
| A key generated silently at first start | Lost with the volume, and the operator does not know it exists (D29) |
| One master key encrypting every value directly | Rotation would have to rewrite every secret; a key ID per value would still be needed |
| Encryption inside PostgreSQL with `pgcrypto` | The key travels in SQL statements and can reach database logs |
| An external key management service as a requirement | Adds a second required dependency; the key ID leaves room to add one later as an option |
