# Project rules for Claude

## Language

### Documents are bilingual

Every document written for people to read (docs, plans, designs, specs, analyses, ADRs, READMEs, roadmaps) exists in two versions with the same content:

- `name.md` is the English version. It is the canonical one and the only one that goes into git.
- `name.vi.md` is the Vietnamese version. It stays on the local machine.

The same `.vi.` suffix applies to other formats (`diagram.vi.svg`, `report.vi.pdf`).

The English version contains no Vietnamese at all: no Vietnamese words or diacritics in prose, headings, link text, table cells, diagram labels or file names. Any file without the `.vi.` suffix is English only.

Write or update both versions in the same piece of work. Never leave one stale: a change to one is not finished until the other matches. File and folder names are in English for both versions. Links inside a document point to the same-language version when one exists, so `design.vi.md` links to `roadmap.vi.md`.

### Only English is committed and pushed

`.gitignore` excludes `*.vi.*`, so Vietnamese versions never enter git. Do not work around it:

- Never `git add -f` a Vietnamese file.
- Before each commit, check that the staged diff contains no Vietnamese text.
- Commit messages, branch names, tags, PR titles and descriptions, issue text and review comments are in English.

### Code is English only

Everything inside the project's code is in English, with no Vietnamese: comments, docstrings, identifiers, log and error messages, user-facing strings, test names and test data, configuration files, scripts and generated files.

### This file

`CLAUDE.md` is instructions for Claude, not a document, so it is English only and has no Vietnamese version.

## Commits and pull requests

### One commit per pull request

Every change reaches `main` through a pull request, and each pull request carries exactly one commit. Each commit gets its own branch and its own PR.

- Never push directly to `main`.
- Do not put several commits in one PR. Work that splits into several commits becomes several PRs, one per commit.
- Do not bundle unrelated changes into one commit to save a PR.
- When an open PR needs changes, amend its commit and update the branch with `git push --force-with-lease` instead of adding a second commit.

### Commit messages follow Conventional Commits

Every commit message is in English, even when the conversation is in Vietnamese, and follows [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/):

```
<type>(<optional scope>): <description>

<body>

<footers>
```

- **Type** is one of `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`.
- **Scope** is optional and lowercase, and names the area touched: `docs(roadmap): ...`.
- **Description** starts with a lowercase imperative verb ("add", "fix", "remove"), and has no trailing period. The whole first line is at most 72 characters.
- **Body** follows a blank line, is wrapped at about 72 columns, and says what changed and why, not how. Leave it out only when the first line says everything.
- **Footers** come last: `BREAKING CHANGE: <what breaks>` (or `!` before the colon) for a breaking change, `Closes #123` or `Refs #123` for issues, then `Co-Authored-By:` lines.

Example:

```
docs(roadmap): add exit criteria for the paging core

Phase 1 had a scope but no way to tell when it was done. State the
latency target and the duplicate-send check so the phase can be
accepted or rejected.

Closes #12
```

The `commit-msg` hook in `.githooks/` rejects a message that breaks the first-line format, lacks the blank line, or contains Vietnamese characters. Before the first commit in a clone, check that `git config core.hooksPath` prints `.githooks`, and set it if it does not. Never bypass the hook with `--no-verify`; fix the message instead.

### Pull request titles and descriptions

- **Title:** the commit's first line, unchanged. With one commit per PR the two always match.
- **Description:** in English, following the sections of `.github/PULL_REQUEST_TEMPLATE.md` in order: What, Why, How to verify, Checklist. `gh pr create --body` does not apply the template, so write those sections out in the body.
- Fill in every section. If one does not apply, say so in one line instead of deleting it. Tick a checklist item only when it is true.
- Write for a reviewer who has not seen the conversation: say what the change does and why, and link the issue with `Closes #123` when there is one.
- Before creating or editing a PR, reread the title and description and confirm they contain no Vietnamese, accented or not.

### Review and merge

The repository owner has given Claude standing permission to merge the pull requests that Claude opens for them. For each one:

1. **Assign it to `sonphfs`** with `gh pr edit <number> --add-assignee sonphfs`. When the PR author is another account, also request a review with `--add-reviewer sonphfs`.
2. **Wait for the checks.** Merge only when every check has finished and passed, there is no conflict and no review comment is left unanswered. Fix a failing check; never merge around it.
3. **Approve it only when GitHub allows it.** GitHub rejects a review request to, or an approval from, the PR's own author, so a PR opened as `sonphfs` is merged with 0 approvals, which the ruleset on `main` permits. Do not use a bot or a second account to produce an approval, and never describe such a PR as reviewed.
4. **Merge it** with `gh pr merge <number> --rebase --match-head-commit <sha>`, which keeps `main` linear with one commit per PR. Then tell the owner what was merged.

This permission does not cover pull requests from other people or from Dependabot, or changes that weaken the ruleset or another security setting. Ask the owner before approving or merging those.
