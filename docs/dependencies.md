# Dependency policy

Every dependency runs with the rights of Excubitor and has to be kept up to date for years. This page says when a new one is accepted and what CI checks. It covers Go modules, npm packages, GitHub Actions, container images and tools that CI downloads.

## Before you add one

Answer these in the pull request, under "Why":

1. **Is it needed?** The standard library, or a few dozen lines with a test, are preferred. Cryptography, protocols and time zones are the opposite case: use a proven library.
2. **Is it maintained?** It had a release or a merged fix in the last 12 months, or it is small and finished. The repository is not archived.
3. **Is it safe?** No known vulnerability without a fix. Its security reports have an address.
4. **What comes with it?** Look at the new lines in `go.sum` or the lock file. Each indirect dependency counts as one you add.
5. **Is the license allowed?** See below.
6. **Can it be replaced?** A library that would appear in many packages is wrapped in one, as [ADR-0015](adr/0015-package-structure-and-dependency-rules.md) does for pgx and River.

A service that has to run next to Excubitor is not a dependency in this sense. PostgreSQL is the only one, and a second one needs an ADR.

## Licenses

| License | Rule |
| --- | --- |
| Apache-2.0, MIT, BSD-2-Clause, BSD-3-Clause, ISC | Allowed |
| MPL-2.0 | Allowed for River only, used without changes ([ADR-0004](adr/0004-scope-of-river.md), [ADR-0029](adr/0029-license-and-contribution-terms.md)) |
| GPL, LGPL, AGPL, SSPL, BUSL, Elastic License, Commons Clause | Not allowed |
| Anything else, or no license | Not allowed until the project owner accepts it and adds it to the list |

The list is in `tools/check/licenses.py`. The check recognizes a license by phrases of its text, so read the license of a new module yourself as well: an extra condition below a known text can go unnoticed.

## What CI checks

| Check | Command | Covers |
| --- | --- | --- |
| The downloaded modules match `go.sum` | `make deps-check` | Go modules |
| Every license is on the list, and no module is replaced in `go.mod` | `make deps-check` | Go modules that the code or its tests import, on every released platform |
| No known vulnerability in a changed dependency | Dependency review | What the pull request changes |
| No known vulnerability, reachable or not | `make govulncheck`, `make osv-scan` | Everything, also once a day |
| No known vulnerability of high severity in the container image of the server, with or without a fix | `make image image-scan` | The base image and the binary, also once a day. Not the PostgreSQL image, which the project does not build |

The license check does not look at GitHub Actions, container images or tools that only run in CI. Nothing of them ends up in a release; their license is part of the review.

## Rules for each kind

- **Go modules.** No `replace` in `go.mod`. A tool is pinned in the `Makefile` and does not enter `go.mod`.
- **npm packages.** There are none yet. The web part (EXC-452) installs with `npm ci --ignore-scripts`, in CI and in every documented command: `npm ci` takes exactly the versions of the lock file, and `--ignore-scripts` keeps a package from running code during the installation. A package that needs its script is not accepted without a written reason.
- **GitHub Actions.** Pinned to a full commit SHA, with the version in a comment.
- **Container images.** Pinned to a digest.
- **Downloaded tools.** Pinned to a version and a SHA-256 checksum that the workflow verifies.

Dependabot proposes updates. An update passes the same checks, and its changelog is read before it is merged.

## Licenses in a release

`make third-party-licenses` writes `THIRD_PARTY_LICENSES`: the license and notice texts of every module inside the binaries and of the Go standard library, and where to get the source of the modules under MPL-2.0. The release build runs it and puts the file into every archive. It is not in git. The container image has it in `/usr/share/doc/excubitor/`.
