# API contract

This page states the conventions of the REST API and describes the skeleton in [api/openapi.yaml](../../api/openapi.yaml). It prepares the document part of backlog task EXC-115 in the [backlog](../backlog.md). The decision record is [ADR-0014](../adr/0014-api-contract.md), which has the status Proposed.

> **Status: draft, 2026-12-24.** The server answers `/ingest/generic` only. The handlers of the other resources are in `internal/httpapi` and are tested, but wait for authentication. The server stub and the Go client are generated from the spec, and CI fails when they are stale. The conventions are proposals until ADR-0014 is accepted.

## Conventions

| Topic | Convention | Source |
| --- | --- | --- |
| Style | REST with JSON, described with OpenAPI 3.1 (requirement F1) | [System analysis](../../system-analysis.md), "Integrations and API" |
| Versioning | Every path is under `/v1`, as in the system analysis and ADR-0014. A breaking change needs a new prefix. The API is not stable before 1.0 | System analysis; ADR-0014 |
| Paths | Lowercase plural nouns; identifiers in the path are UUIDs: `/teams/{team_id}` | Proposed |
| Fields | `snake_case`. Timestamps are RFC 3339 strings in UTC. A missing optional field is left out, never sent as `null` | Proposed |
| Operations | `operationId` is a verb and a noun in camelCase: `listTeams`, `createTeam`, `getTeam`, `updateTeam`, `deleteTeam` | Proposed |
| Update | `PATCH` with a JSON body that changes only the fields present. An empty text removes an optional value. `PUT` sets something whose identifier the caller knows, such as a member of a team | Proposed |
| Errors | RFC 9457 problem details, media type `application/problem+json`, with an `errors` extension that lists invalid fields by JSON Pointer, and the `code` and `request_id` extensions that ADR-0014 proposes | EXC-115 |
| Pagination | Cursor based: query parameters `cursor` and `limit`; the response has `items` and, when more pages exist, `next_cursor`. The cursor is opaque | EXC-115 |
| Idempotency | `POST` and `PATCH` requests accept an `Idempotency-Key` header; `DELETE` does not take it, as ADR-0014 proposes. A repeat with the same key returns the stored result. The same key with a different request gets 422; a repeat while the first is running gets 409 | EXC-115; status codes proposed |
| Authentication | A session cookie or a bearer API token for the configuration API. An integration token for ingest, which is refused everywhere else | [ADR-0030](../adr/0030-authentication-in-first-releases.md) |
| Overload and outage | 429 and 503 carry `Retry-After`. Ingest returns 413 for a body over the limit (1 MiB by default) | Design corrections D19 and D21 |
| OpenAPI subset | Only the constructs listed below ([ADR-0014](../adr/0014-api-contract.md)) | Design correction D25 |

Compatibility endpoints that follow another vendor's format, such as the PagerDuty Events API v2 endpoint of requirement N1, stay outside this document ([ADR-0032](../adr/0032-alert-source-integration-model.md)).

## What the spec contains

- Three security schemes: `sessionCookie`, `apiToken` and `integrationToken`.
- Shared components: the `Problem` and `FieldError` schemas, one response per error status, the `Cursor`, `Limit` and `Idempotency-Key` parameters, and the `Retry-After` header.
- `teams`, `users` and `services` with full CRUD: list, create, get, update, delete.
- `schedules` with full CRUD, and their overrides: list, create, delete. The fields of a rotation are those of the [DST specification](../specs/schedule-dst.md).
- `/schedules/{schedule_id}/on_call`: who is on call now or at an instant in the next 90 days, or was on call at one since the schedule was created, with a warning for everyone who has a shift in the next 24 hours and no verified paging channel.
- `integrations` with full CRUD, and their tokens: list, create, revoke. A new token can end the others after an overlap of up to 7 days. The answer that creates a token is the only one that shows it, so that operation takes no `Idempotency-Key`: the stored answer would keep the token in readable form.
- The `mapping_expression` of an integration, checked on save: a mistake is a 422 that gives the line and the column. `POST /mapping_tests` tries an expression on a payload and stores nothing. A payload that gives no alert is a 200 with the reason, because the test itself has worked.
- `/integrations/{integration_id}/unmappable_events`: the payloads that could not be read, with the reason, the newest first. The list leaves out the payloads; the answer for one event has it. Until EXC-228, every caller of the organization can read them.
- The members of a team: list, add or change with `PUT`, remove. A member is a `manager` or a `member`; what a manager may do is decided with EXC-228.
- The contact methods of a user: list, create, delete. The API adds email addresses only. A Telegram account is linked by its owner, who asks for a one-time code with `POST /telegram_link_codes` and sends it to the bot (EXC-214). Only the user and admins see contact methods.
- `POST /configuration_changes`: applies a whole [configuration](../specs/yaml-config.md) in one transaction, so all of it is applied or nothing. With `preview` it answers with the same list of changes and applies none. Admins only. The answer shows the tokens of new integrations, so the operation takes no `Idempotency-Key`; sending the same configuration again changes nothing. An importer also sends `overrides`, which are not part of a configuration file: one that exists is left alone, and one that is in the way of another in the request is replaced.
- The three ingest endpoints of task EXC-151 as stubs that return 202: `/ingest/generic`, `/ingest/alertmanager` and `/ingest/grafana`. Their request body is a free-form JSON object.

## Change the spec

1. Edit `api/openapi.yaml`.
2. Run `make generate`. It writes `internal/httpapi/gen/server.go`, the server stub without the ingest endpoints, and `internal/apiclient/client.go`, the client. It needs Go and [sqlc](../store.md).
3. Commit the spec and the generated code together. `make generate-check` fails in CI when they do not match.

Ingest endpoints have no generated stub: they store the body byte for byte, even when it is not JSON. A test sends an alert through the generated client to tie them to the spec.

| Allowed | Notes |
| --- | --- |
| `object` with `properties` and `required`; `additionalProperties: true` for free-form data | Property names in `snake_case` |
| `array` with `items`; `boolean`; `integer` with the format `int32` or `int64` | |
| `string`, also with the format `uuid` or `date-time`, or an `enum` | |
| `$ref` to a component, alone in its object | |
| Parameters in the path, the query or a header; response headers | |
| `minLength`, `maxLength`, `minimum`, `maximum`, `default` | The generator ignores them. The handler has to check them |

The tests in `internal/httpapi` reject everything else. They also check that every operation has a security scheme, that errors are problem details, that 429 and 503 have `Retry-After`, and that a list takes `cursor` and `limit`. To add a construct, extend the list in `spec_test.go` and exchange a value of it in `contract_test.go`.

## Add a resource

`internal/httpapi/teams.go` is the pattern:

- The handler checks what the generator ignores, such as lengths and limits, with `fields`, which lists every wrong field in one answer. It returns a `problem` as its error. Any other error becomes a 503, and its text goes to the log only.
- `callerOf` gives the organization, which goes first into every call of the store. A resource of another organization is a 404, never a 403.
- A change runs inside `once`, which takes care of the `Idempotency-Key`. A list uses `list` and a cursor on a unique sort key.
- Tests go through the generated client and a real database.

## Not yet specified

1. **Ingest path and token.** Settled with EXC-153: `/v1/ingest/<format>` with the token in a header, or `/v1/ingest/<format>/<token>` for sources that cannot set one. The system analysis shows `/v1/integrations/{token}/alerts`, which this replaces.
2. **Whether `Idempotency-Key` is required.** The system analysis says "for every write". The API accepts it and does not require it. ADR-0014 names `POST`, `PUT` and `DELETE` and is silent on `PATCH`, which the spec uses for updates.
3. **Ingest of a broken payload.** Settled with EXC-151: it is stored and answered with 202, like any other. The engine reports that it could not be read.
4. **CSRF protection.** Settled with EXC-225: a request with the cookie `__Host-excubitor_session` that is not a `GET` needs the header `X-CSRF-Token`. Its value comes with the answer to a sign-in and with `GET /v1/session`. A request that a browser marks as sent by another website is refused.
5. **Problem types.** `type` is `about:blank` for now, and `code` tells the kind: `malformed_request`, `invalid_field`, `unauthenticated`, `not_found`, `method_not_allowed`, `name_taken`, `email_taken`, `contact_method_exists`, `chat_taken`, `in_use`, `changed_meanwhile`, `override_overlaps`, `idempotency_key_in_use`, `idempotency_key_reused`, `body_too_large`, `sign_in_failed`, `too_many_attempts`, `csrf_token_invalid`, `cross_origin`, `session_required`, `telegram_not_configured`, `forbidden`, `unavailable`. Whether each gets a URI of its own is open.
6. **Limits.** The default and maximum page size (50 and 200 in the skeleton) and field lengths are placeholders.
7. **Concurrent updates.** No `ETag` or `If-Match` is defined.
8. **Every other resource**, above all alert groups. They arrive with their M1a tasks.
