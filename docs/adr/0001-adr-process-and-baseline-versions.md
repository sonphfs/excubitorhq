# ADR-0001: ADR process and baseline platform versions

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-005 (milestone M0). The project has no code yet.

## Context

The project needs one place where design decisions are recorded with their reasons, and it needs a fixed floor for the two things everything else builds on: the Go toolchain and PostgreSQL. PostgreSQL is the only required dependency, so its minimum version decides which SQL features the hot path may use and which managed services can run the product.

The original design said "PostgreSQL 15 or later" and named no Go version. The stack review dated 2026-12-24 found:

- PostgreSQL 15 reaches end of life on 2027-11-11, less than 11 months after the planned start on 2027-01-04. PostgreSQL 16 is supported until 2028-11-09 and 17 until 2029-11-08. Supported majors today are 15, 16, 17, 18 and 19 ([PostgreSQL versioning policy](https://www.postgresql.org/support/versioning/)).
- River, the background job library, only commits to testing the three newest PostgreSQL majors (17, 18 and 19 today). Version 16 is outside that matrix ([River](https://github.com/riverqueue/river)).
- Go 1.27.0 was released on 2026-08-19. Several planned dependencies already require Go 1.26 as a minimum. Each Go major is supported until two newer majors exist, about 12 months ([Go release history](https://go.dev/doc/devel/release)).

## Decision

**Process.**

- ADRs live in `docs/adr/`, one file per decision, named `NNNN-english-slug.md`. Numbers are never reused.
- Each ADR has five sections: Status, Context, Decision, Consequences, Alternatives considered.
- Status values are Proposed, Accepted and Superseded. A superseded ADR stays in the folder and links to its replacement.
- An ADR is accepted by merging a pull request that changes its status. Changes that must go through an RFC first are listed with the RFC template (EXC-005).
- The index in [README.md](README.md) lists every ADR, written or planned.

**Baseline versions.**

| Component | Decision |
| --- | --- |
| PostgreSQL | Minimum supported version is 16 |
| PostgreSQL in CI | Pull requests run on 16 and 19; the nightly run covers 16, 17, 18 and 19 (EXC-065) |
| Go | Build with Go 1.27; `go.mod` declares `go 1.26` |

## Consequences

- Users on PostgreSQL 15 must upgrade before installing. They would have had to upgrade by 2027-11-11 anyway.
- The project must run its own CI on PostgreSQL 16 for River, because upstream does not test it.
- UUIDv7 identifiers are generated in the application, since PostgreSQL 16 has no built-in function for them.
- The minimum rises when a major reaches end of life. PostgreSQL 16 ends on 2028-11-09; raising the floor then needs a new ADR and a release note.
- The Go toolchain must be upgraded roughly every 6 months. Go 1.26 loses support when Go 1.28 ships; that release date is not verified.
- The first schema draft must run cleanly on both 16 and 19 (EXC-103).

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| PostgreSQL 15 as the minimum | End of life on 2027-11-11, before the first alpha target date in every staffing scenario |
| PostgreSQL 17 as the minimum | Matches River's test matrix exactly, but excludes installations still on 16, which is supported until 2028-11-09 |
| Full MADR template | The architecture review proposed a shortened form; five sections are enough to record a decision and its reasons |
