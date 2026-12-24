#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Checks the single commit of a pull request against CONTRIBUTING.md.
# Reads BASE_SHA, HEAD_SHA, PR_TITLE and PR_AUTHOR from the environment.
# Run it from the repository root.

set -u

failed=0
fail() {
  printf 'FAIL: %s\n' "$1" >&2
  failed=1
}

if ! commits=$(git rev-list "${BASE_SHA}..${HEAD_SHA}"); then
  echo 'Cannot list the commits of the pull request.' >&2
  exit 1
fi

count=$(printf '%s\n' "$commits" | grep -c .)
if [ "$count" -ne 1 ]; then
  fail "The pull request has ${count} commits; it must have exactly one."
fi

msg=$(mktemp)
trap 'rm -f "$msg"' EXIT

for sha in $commits; do
  git log -1 --format=%B "$sha" > "$msg"
  sh .githooks/commit-msg "$msg" || fail "Commit ${sha} breaks the commit message rules."

  # Dependabot signs off with an address that differs from its author
  # address, so for its pull requests any sign-off is enough.
  signers=$(git log -1 --format='%(trailers:key=Signed-off-by,valueonly)' "$sha")
  email=$(git log -1 --format=%ae "$sha")
  if [ -z "$signers" ]; then
    fail "Commit ${sha} has no Signed-off-by line. Fix: git commit --amend -s --no-edit"
  elif [ "$PR_AUTHOR" != 'dependabot[bot]' ] &&
    ! printf '%s\n' "$signers" | grep -Fiq "<${email}>"; then
    fail "Commit ${sha}: no Signed-off-by line matches the commit author."
  fi
done

if [ "$count" -eq 1 ] && [ "$(git log -1 --format=%s "$HEAD_SHA")" != "$PR_TITLE" ]; then
  fail "The pull request title must equal the commit's first line."
fi

[ "$failed" -eq 0 ] && echo 'The commit follows the rules.'
exit "$failed"
