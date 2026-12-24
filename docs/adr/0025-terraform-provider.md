# ADR-0025: Terraform provider

## Status

Proposed, 2026-12-24. The detailed design and acceptance are task EXC-740 (milestone M3). The effort estimate for the provider has low confidence.

## Context

Requirement F7 asks for a Terraform provider. The exit criteria of M3 include rebuilding a full configuration with Terraform, and v1.0.0 is not released before M3. The provider is therefore a Must for M3.

The original design said the provider and the CLI would be generated from the OpenAPI spec. The stack review on 2026-12-24 found that this was too optimistic:

| Option | State |
| --- | --- |
| `terraform-plugin-framework` | v1.19.0, stable, the standard base for new providers |
| `terraform-plugin-codegen-openapi` | v0.3.0, last release 2024-01-19; tech preview; its README says "NOT INTENDED FOR PRODUCTION USE"; generates schema and models only |
| Speakeasy | Generates a whole provider, but the CLI is under Elastic License 2.0 and the service is commercial; terms for open source projects are not verified |

`oapi-codegen` describes its OpenAPI 3.1 support as initial, so the spec itself must stay inside the subset the generator handles correctly (ADR-0014, planned).

## Decision

- The provider is written by hand on `terraform-plugin-framework`.
- It calls the API through the Go client generated from the OpenAPI spec.
- It lives in its own repository and is licensed under Apache-2.0 like all project code.
- A drift test compares provider resources with the spec. When a field is added to the spec and the provider lacks it, CI warns.
- It is released for both Terraform and OpenTofu.
- Terraform state must not contain secrets in raw form.
- The CLI is also written by hand on the generated Go client.

## Consequences

- Provider work is real engineering effort, not a by-product of the spec. The resource set alone is estimated at 20 person-days (EXC-742), with low confidence: no bottom-up figure exists for a hand-written provider.
- Every API change needs a matching provider change. The drift test makes the gap visible instead of silent.
- No closed or paid tool sits in the release path.
- Acceptance tests run on Terraform and OpenTofu: create, update, import, and an empty `plan` after `apply` (EXC-743).
- Registry signing requirements are not verified and must be checked before the release pipeline is built (EXC-744).
- Individual resources are suitable for community contributors once one sample resource exists.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| Generate the whole provider from the spec, as originally planned | HashiCorp's generator is a tech preview with no release since 2024-01-19 and leaves CRUD logic to be written by hand anyway |
| Speakeasy | Elastic License 2.0 and a commercial service in the release path conflict with the commitment that nothing is held back from the open source edition |
| Stainless and other generators | Not evaluated |
| No provider, API and CLI only | F7 is a Must for M3; the M3 exit criteria need it |

Sources: [terraform-plugin-framework](https://github.com/hashicorp/terraform-plugin-framework), [terraform-plugin-codegen-openapi](https://github.com/hashicorp/terraform-plugin-codegen-openapi), [Speakeasy](https://github.com/speakeasy-api/speakeasy), [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen).
