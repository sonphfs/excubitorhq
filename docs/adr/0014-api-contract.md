# ADR-0014: API contract

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-115 (milestone M0), which also builds the generation pipeline. `make generate`, the CI check and the spec lint exist; the sample resource `teams` is implemented in `internal/httpapi`. `excubitor serve` does not offer it before authentication exists (EXC-226, EXC-228).

## Context

The original design described the API as OpenAPI 3.1 and said the Terraform provider and the CLI would be generated from that one spec. The stack research found (design correction D25):

- `oapi-codegen` v2.9.0 describes its OpenAPI 3.1 support as initial, and its generated code will change in the next release ([oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)).
- The Terraform generator from OpenAPI is a tech preview, so the provider and the CLI are written by hand (see [ADR-0025](0025-terraform-provider.md)).
- OpenAPI 3.1 support in alternative generators, and the TypeScript client generator, are not verified.

The design also lists the API conventions without detail: REST with JSON, version in the path (`/v1`), cursor pagination and an `Idempotency-Key` header for every write. Three other decisions depend on the spec being machine-readable: the test that walks every operation to check authentication (EXC-229), the rule that an endpoint without a declared permission fails CI (see [ADR-0030](0030-authentication-in-first-releases.md)), and the drift test of the Terraform provider.

## Decision

**Spec first.**

- The contract is one file, `api/openapi.yaml`, written by hand in OpenAPI 3.1. It is the source of truth. Handlers are written against generated code, never the other way round.
- The API is REST with JSON. The version is in the path: `/v1`.
- `make generate` runs `oapi-codegen`, pinned at v2.9.0, and produces two things: a strict server stub for the chi router, and a Go client.
- CI runs `make generate` and fails when the result differs from the committed files. A spec change without regeneration therefore turns CI red (EXC-115).
- The generator version changes only in a pull request of its own, so the change in generated code can be reviewed.

**Subset of OpenAPI 3.1.**

- A construct may be used in the spec only when the pinned generator handles it correctly. "Correctly" means that a round-trip test exists: the generated server and the generated client exchange a value of that shape without loss.
- The allow-list of constructs is in `internal/httpapi/spec_test.go`, a test that rejects anything outside of it. The round-trip test is `contract_test.go` beside it. [The API contract page](../design/api-contract.md) shows the list.
- Left out on purpose, because the generated code surprises: `readOnly` turns a required field into an optional one, so a resource has separate schemas for reading and writing. Left out because nothing needs them yet: `null` types, `number`, `oneOf`, `anyOf`, `allOf`, `pattern`, webhooks.
- Compatibility endpoints that copy another product's API sit outside the spec and are covered by golden tests (D25).

**Errors.** Every error response uses RFC 9457 problem details with the media type `application/problem+json`.

| Member | Rule |
| --- | --- |
| `type` | A URI that identifies the kind of problem. Stable; documented with the spec |
| `title` | Short text, the same for every occurrence of the type |
| `status` | The HTTP status code |
| `detail` | Text for this occurrence. It reveals no internal structure, no SQL and no secret |
| `instance` | Optional; identifies the occurrence |
| `code` (extension, proposed) | A stable machine-readable string for clients that do not parse URIs |
| `errors` (extension, proposed) | For validation failures: a list of field pointer and message |
| `request_id` (extension, proposed) | The identifier that also appears in the log line of the request |

A 429 or 503 response carries `Retry-After`. The 503 case when PostgreSQL is unavailable is defined in ADR-0033.

**Pagination.** Every list operation uses a cursor.

- Request parameters: `limit` and `cursor`. Response members: `items` and `next_cursor`. A missing `next_cursor` means the last page.
- The cursor is opaque to the client. The server may change its encoding at any time.
- Every list has a fixed order that ends in a unique column, so a page boundary never skips or repeats a row.
- There is no offset parameter and no total count.
- Proposed limits, to be confirmed in EXC-115: default 50, maximum 200.

**Idempotency.** A write may carry an `Idempotency-Key` header.

- The key is stored in the table `idempotency_key` (D28, EXC-103) with the caller, a hash of the operation, the resource and the body, and the response. The row is written in the transaction of the change itself, so a crash leaves both or neither.
- A repeat with the same key and the same request returns the stored response and performs nothing. Only a success is stored: a request that failed changed nothing, so its repeat runs again.
- Proposed: a repeat with the same key and a different request returns 422; a repeat while the first request is still running returns 409. An advisory lock of the transaction tells the second case, so a crash cannot leave a key locked.
- Proposed: keys are kept for 24 hours. Every request with a new key removes up to 10 expired ones of its organization, so no background job is needed.
- Proposed: the header is optional on `POST`, and ignored on `PUT` and `DELETE`, which are idempotent by definition. The design text says "for every write"; whether to require it is an open point below.
- Alert ingest does not use this header. Alert sources cannot set it, and repeated events are handled by the fingerprint rule (ADR-0007).

**Authentication in the spec.** Every operation declares its security scheme and its permission. The test of EXC-229 reads the spec and calls every operation without credentials; none may answer 2xx except the ones the spec marks as public.

**Sample resource.** One resource with full create, read, update, delete and list proves the pipeline end to end before other resources are added (EXC-115).

**Stability.** `/v1` is not frozen before M3 (EXC-778). From M1c, CI detects breaking changes to the spec. Until the freeze, a breaking change is allowed and is listed in the release notes.

**Open points.**

- The format of resource identifiers and of timestamps in JSON is not decided by the sources. It is fixed with the skeleton spec.
- Whether `Idempotency-Key` is required or optional on `POST`.
- `PATCH`. The spec updates a resource with `PATCH` and accepts `Idempotency-Key` there. The rule above names only `POST`, `PUT` and `DELETE`. The spec lint enforces what the spec does; the project owner confirms it when this ADR is accepted.
- The spec does not yet declare a permission per operation.
- The TypeScript client generator for the web UI is not evaluated.

## Consequences

- The spec is limited by the generator, not by the standard. Some shapes that OpenAPI 3.1 allows are not available, and the spec lint says so at review time.
- A change of the API is always two visible diffs in one pull request: the spec and the generated code.
- The CLI, the Terraform provider and the tests share one generated Go client, so a mistake in the spec shows up in all of them.
- The Terraform provider lives in another repository and must import the Go client. ADR-0015 therefore has to place the client where another module can import it, or the provider has to generate its own copy from the published spec.
- Clients need one error parser for every endpoint.
- Cursor pagination gives no page numbers and no "jump to page N" in the web UI.
- The `idempotency_key` table adds one write to each request that carries a key.
- Upgrading the generator is a planned task with a large diff, since its output changes between releases.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| Use all of OpenAPI 3.1 | The pinned generator supports only part of it; an unsupported construct produces wrong or missing code |
| Write the spec in OpenAPI 3.0 | The design names 3.1; staying inside a subset keeps that choice and still generates correctly |
| Generate the Terraform provider and the CLI from the spec (original design) | The Terraform generator is a tech preview marked not for production use (D25) |
| Code first: derive the spec from handlers | The spec stops being the contract; the authentication walk and the drift test would follow the code instead of checking it |
| Another generator | Their OpenAPI 3.1 support is not verified (implementation analysis, section 10) |
| A project-specific error format | Every client would need a custom parser; RFC 9457 is a published standard |
| Offset pagination | Rows shift between pages while alerts arrive; deep offsets get slower as tables grow |
| No idempotency key | A retried `POST` after a timeout creates a second resource |
