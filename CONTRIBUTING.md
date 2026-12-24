# Contributing to Excubitor

Excubitor is in the design phase. There is no code yet, and the repository holds the design documents. This guide explains what helps right now, how to send a change, and how the repository is run.

## What helps right now

At this stage, design critique is worth more than pull requests.

- Read the [system analysis](system-analysis.md) and point out what is wrong or missing.
- If you use Opsgenie or Grafana OnCall OSS, share what a real configuration looks like so the importer is designed against real data.
- Weigh in on the open decisions at the end of the system analysis.

Open an issue for any of these. For anything larger than a typo, open an issue before a pull request so the approach can be agreed first.

## Language

Everything in the repository is in English: documents, code, comments, commit messages, branch names, issues and pull requests.

The maintainers keep Vietnamese translations of the documents in local `*.vi.*` files. Git ignores those files and they are never committed. As a contributor you only write English.

## Sending a change

1. Fork the repository, or create a branch if you have write access. Name the branch after the change, for example `docs/escalation-timeouts`.
2. Enable the commit message hook once per clone: `git config core.hooksPath .githooks`.
3. Make one focused change and commit it as a single commit.
4. Open a pull request against `main` and fill in the template.

The rules:

- **One commit per pull request.** A change that needs several commits becomes several pull requests, one per commit.
- **Nothing is pushed directly to `main`.** Every change goes through a pull request.
- **Update a pull request by amending.** Amend the commit and run `git push --force-with-lease` instead of adding a second commit.
- **Commit as yourself.** Set `user.name` and `user.email` to the identity linked to your GitHub account, so the commit is attributed to you. A GitHub `noreply` address works.

## Commit messages

Commit messages are in English and follow [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/):

```
<type>(<optional scope>): <description>

<body>

<footers>
```

| Type | Use it for |
| --- | --- |
| `feat` | A new feature |
| `fix` | A bug fix |
| `docs` | Documentation only |
| `style` | Formatting that does not change meaning |
| `refactor` | A code change that neither fixes a bug nor adds a feature |
| `perf` | A performance improvement |
| `test` | Adding or correcting tests |
| `build` | The build system or dependencies |
| `ci` | CI configuration |
| `chore` | Maintenance that fits none of the above |
| `revert` | Reverting an earlier commit |

- **Scope** is optional and lowercase, and names the area touched: `docs(roadmap): ...`.
- **Description** starts with a lowercase imperative verb ("add", "fix", "remove") and has no trailing period. The whole first line is at most 72 characters.
- **Body** follows a blank line, is wrapped at about 72 columns, and says what changed and why, not how.
- **Footers** come last: `BREAKING CHANGE: <what breaks>` (or `!` before the colon) for a breaking change, `Closes #123` or `Refs #123` for issues, and then the `Signed-off-by:` line that `git commit -s` adds.

Example:

```
docs(roadmap): add exit criteria for the paging core

Phase 1 had a scope but no way to tell when it was done. State the
latency target and the duplicate-send check so the phase can be
accepted or rejected.

Closes #12
Signed-off-by: Your Name <you@example.com>
```

The `commit-msg` hook rejects a message that breaks the first-line format, lacks the blank line, or contains Vietnamese characters. The `Commit check` workflow applies the same rules to every pull request, and also checks that it has one commit, a sign-off and a matching title. Fix the message instead of bypassing the hook with `--no-verify`.

## Pull requests

- **Title:** the commit's first line, unchanged.
- **Description:** in English, with every section of the template filled in: What, Why, How to verify, Checklist. If a section does not apply, say so in one line instead of deleting it.
- Write for a reviewer who has not followed the discussion, and link the issue with `Closes #123` when there is one.

## Building and testing

[docs/development.md](docs/development.md) sets up a running server in a few minutes. With the Go toolchain named in `go.mod` installed:

- `make lint` runs golangci-lint: formatting with gofumpt, `go vet`, bug patterns and the import rules of [ADR-0015](docs/adr/0015-package-structure-and-dependency-rules.md). It needs [golangci-lint](https://golangci-lint.run/docs/welcome/install/) in the version that [ci.yml](.github/workflows/ci.yml) pins.
- `make test` runs the tests with the race detector and a shuffled order.
- `make build` writes the binary to `bin/excubitor`.
- `make generate` writes the generated code again after a change of a query, a migration or `api/openapi.yaml`. It needs [sqlc](docs/store.md).
- `make check` checks license lines, links between documents and the SQL rules of [docs/store.md](docs/store.md). It needs Python 3.
- `make deps-check` checks the checksums and licenses of the dependencies. Read [docs/dependencies.md](docs/dependencies.md) before you add one.

The CI workflow runs the same targets on every pull request.

## Review

Every pull request is reviewed by a code owner listed in [.github/CODEOWNERS](.github/CODEOWNERS). The project is currently maintained by [@sonphfs](https://github.com/sonphfs).

## Licensing

Contributions are accepted under the same terms as the project: Apache-2.0 for the product and CC BY 4.0 for the documentation. See [LICENSE](LICENSE), [NOTICE](NOTICE) and the full texts in [LICENSES/](LICENSES/). Sign off every commit with `git commit -s` ([DCO 1.1](DCO)); there is no CLA. See [docs/contributing-dco.md](docs/contributing-dco.md).
