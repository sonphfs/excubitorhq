# Releasing

This is the step-by-step runbook for cutting a release of Excubitor (working name). It is the document of backlog task EXC-083.

> **There is no release yet.** The build, signing and provenance steps passed a [rehearsal](#rehearsal-on-a-test-tag) on 2026-12-24. The release-please setup (EXC-074) is written but switched off and has not been tried. The runbook is corrected against the real workflow during the rehearsal of EXC-083 and is not final before that.

Related documents: version numbers, maturity labels and the train rules are in [docs/versioning.md](docs/versioning.md). The supply-chain plan is in [docs/openssf.md](docs/openssf.md#build-provenance). Task codes such as EXC-081 refer to the [backlog](docs/backlog.md). In commands, `<org>/<repo>` stands for the repository path and `<version>` for a tag such as `v0.1.0`.

## Contents

- [What a release contains](#what-a-release-contains)
- [What the project claims](#what-the-project-claims)
- [Prerequisites](#prerequisites)
- [Before you start: is there a release at all?](#before-you-start-is-there-a-release-at-all)
- [Steps](#steps)
- [Pre-release flag rule](#pre-release-flag-rule)
- [How to verify the artifacts](#how-to-verify-the-artifacts)
- [When a step fails](#when-a-step-fails)
- [Rehearsal on a test tag](#rehearsal-on-a-test-tag)
- [Open points](#open-points)

## What a release contains

Every release, from the first one, has the same parts (EXC-080, EXC-081, EXC-084):

| Part | Produced by | Task |
| --- | --- | --- |
| A tag `v*` and a `CHANGELOG.md` entry | Merging the release pull request of release-please | EXC-074 |
| Binaries for four platforms | GoReleaser | EXC-080 |
| `THIRD_PARTY_LICENSES` in every archive | `make third-party-licenses`, run by GoReleaser | EXC-068 |
| A checksum file | GoReleaser | EXC-080 |
| An SBOM in SPDX format | GoReleaser | EXC-080 |
| A signature of the checksum file, as `*.sigstore.json` | Keyless cosign in the release workflow | EXC-081 |
| Build provenance, as `*.intoto.jsonl` | `actions/attest-build-provenance` in the release workflow | EXC-081 |
| A container image for Linux amd64 and arm64 on `ghcr.io/sonphfs/excubitorhq`, with the binaries of the archives | GoReleaser | EXC-251 |
| A signature and build provenance of that image, stored next to it | Keyless cosign and `actions/attest-build-provenance` in the release workflow | EXC-251 |
| A GitHub Release with notes, the artifacts above and the right pre-release flag | The release workflow | EXC-081, EXC-083 |

The image has one tag, that of the release ([docs/versioning.md](docs/versioning.md#image-tags)). It has never been published: pushing, signing and attesting it on `ghcr.io` have not been tried.

## What the project claims

- **SLSA Build L2 only.** Releases are built on GitHub Actions, signed with keyless cosign and attested with `actions/attest-build-provenance`. The project does not claim Build L3 or anything higher ([docs/openssf.md](docs/openssf.md#build-provenance); EXC-081).
- **`slsa-github-generator` is not used** (EXC-081). The research reports its repository as archived.
- **No long-lived signing key.** Signing is keyless: the workflow's identity token is exchanged for a short-lived certificate. There is no private key to store, rotate or leak.
- The claim is a statement about the process, not a measurement. It is made only once the rehearsal of EXC-083 has passed on a clean machine.

## Prerequisites

For the repository, set up once:

| Prerequisite | Task | State today |
| --- | --- | --- |
| Two-factor authentication is required in the organization | EXC-061 | Not verified for this runbook. It applies once the repository is owned by an organization |
| A ruleset protects `main`: pull requests and status checks required, squash only, no direct push | EXC-062 | A ruleset that requires pull requests exists ([docs/openssf.md](docs/openssf.md)); the other settings are not verified for this runbook |
| A ruleset covers `v*` tags | EXC-062 | Not verified for this runbook |
| Pull request titles follow Conventional Commits; release-please reads them to build the changelog | EXC-073 | In place: [commit-check.yml](.github/workflows/commit-check.yml) |
| `go.mod`, Makefile and pinned tool versions | EXC-060 | A first skeleton exists (`go.mod`, `Makefile`); tool pinning is not complete |
| The `lint`, `test` and `build` checks | EXC-063 | A first version exists: [ci.yml](.github/workflows/ci.yml) |
| release-please configuration and workflow | EXC-074 | Written: [release-please.yml](.github/workflows/release-please.yml), [release-please-config.json](release-please-config.json). Switched off; see [Switch release-please on](#switch-release-please-on) |
| GoReleaser configuration (`.goreleaser.yaml`) | EXC-080 | In place: [.goreleaser.yaml](.goreleaser.yaml). CI builds a snapshot on every pull request |
| Release workflow on `v*` tags, with every action pinned to a commit SHA and read-only `permissions` at the top | EXC-081 | Written: [release.yml](.github/workflows/release.yml). It passed the rehearsal of 2026-12-24 |
| Verification guide | EXC-082 | In place: [docs/verify-release.md](docs/verify-release.md) |

For the person who releases:

- Maintainer rights on the repository, with two-factor authentication on.
- A clean machine, or a fresh container, for the verification step. "Clean" means it has never built the project and holds no credentials for it.
- `cosign` and the GitHub CLI `gh` on that machine. The plan pins cosign v3.1.7 and GoReleaser v2.20.7 as the versions found on 2026-12-24 ([docs/implementation-analysis.md](docs/implementation-analysis.md), section 5); the pinned versions in the repository are the ones to use.
- No secret is needed to release. If a step asks for a personal token or a signing key, stop: that is not the designed process.

### Switch release-please on

The owner does this once, when the first release is near:

1. In the repository settings, under Actions, General, turn on "Allow GitHub Actions to create and approve pull requests". This also lets a workflow approve a pull request, so check first that the ruleset does not count such an approval.
2. Set the repository variable: `gh variable set RELEASE_PLEASE --body on`.

The next push to `main` opens the release pull request for v0.1.0.

### Make the image public

GitHub creates the image package as private, even for a public repository. After the first release workflow has run, the owner opens the package `excubitorhq` in the package list of the account, checks under "Package settings" that it is linked to this repository, and changes its visibility to public. This cannot be undone and is needed once. Until then nobody else can pull the image.

## Before you start: is there a release at all?

1. **Is today a train day?** Trains run every two weeks on Tuesday from 2027-02-02; a train on a holiday moves to the next working day. The dates of 2027 are in [docs/versioning.md](docs/versioning.md#train-calendar-for-2027).
2. **Did anything change?** The rule is: no release when nothing changed. If release-please has opened no release pull request, or the pull request lists nothing that changes what users receive, skip the train. Do not cut an empty release to keep the rhythm; the project sets no target for the number of releases. A skipped train needs no announcement.
3. **Is this a release outside the train?** Two cases are allowed: a security fix, and the Opsgenie export tool before 2027-04-05 ([docs/versioning.md](docs/versioning.md#releases-outside-the-train)). An out-of-train release follows every step below. Urgency removes no step.
4. **Does this train reach a milestone?** A milestone is reached at the first train that meets all its exit criteria in [ROADMAP.md](ROADMAP.md). If it does, the version is the milestone's MINOR and the checks of that milestone apply on top of this runbook: for example the 14 days after the release candidate, and the quality gate report from beta onward.

## Steps

Each step says what to do and what must be true before moving on.

### 1. Check `main`

- The last commit on `main` has green required checks.
- No open issue is marked as blocking the release.
- No known vulnerability of high severity or above is open in the scanners (EXC-067). For a security fix, follow the disclosure steps of [SECURITY.md](SECURITY.md) alongside this runbook.

### 2. Review the release pull request

release-please keeps one release pull request open. It collects the changes since the last tag, proposes the next version and updates `CHANGELOG.md` (EXC-074).

- **Check the version.** A train is the next PATCH. A MINOR is raised only when the train reaches a milestone ([docs/versioning.md](docs/versioning.md#version-numbers)). If the proposed version is wrong, merge a commit to `main` whose message has the footer `Release-As: 0.2.0`, with the right number: release-please then updates its pull request. Do not fix the version after tagging.
- **Check the changelog.** Every entry is in English and describes a change a user can recognize.
- **Check the "Upgrading" section.** In preview and alpha any train may break compatibility, and a release that does so carries an "Upgrading" section. From beta onward a PATCH must not break; if the changelog shows a breaking change in a PATCH, stop and move the change to the next MINOR.
- **Start the checks.** A pull request opened with the workflow token does not start the checks. Close it and open it again; the checks then run in your name.
- The release pull request follows the repository rule like any other: one commit, a Conventional Commits title, the DCO sign-off.

### 3. Merge the release pull request

- Merge with squash. Merging adds the `CHANGELOG.md` entry; release-please then creates the tag `<version>` and a draft Release, and starts the release workflow on that tag (EXC-074).
- Do not create or push a release tag by hand. A tag made by hand skips the changelog and the version check.
- A published tag is never moved or reused. See [When a step fails](#when-a-step-fails).

### 4. Watch the release workflow

The workflow runs on the `v*` tag (EXC-081) and goes through these stages in order:

1. GoReleaser builds the binaries for four platforms, the checksum file and the SPDX SBOM (EXC-080).
2. Keyless cosign signs the checksum file and writes the bundle `*.sigstore.json`.
3. GoReleaser pushes the image to `ghcr.io`, and cosign signs its digest (EXC-251).
4. `actions/attest-build-provenance` creates the build provenance for the artifacts, which the workflow attaches to the Release as `*.intoto.jsonl`, and the one for the image, which it stores next to the image.

The result is a **draft** Release that only maintainers can see. It is not public until step 7. The image has no draft state: once its package is public, its tag can be pulled as soon as the workflow has pushed it. Nothing points to it before step 7.

Wait for the workflow to finish green. If it fails, go to [When a step fails](#when-a-step-fails) before doing anything else.

### 5. Check the Release page

- The draft Release exists for `<version>` and its notes match the changelog.
- Add the sentence of the maturity label to the notes ([docs/versioning.md](docs/versioning.md#maturity-labels)). release-please does not write it.
- The pre-release flag is right; see [Pre-release flag rule](#pre-release-flag-rule).
- The files are all there: the binaries for the four platforms, the checksum file, the SBOM, `*.sigstore.json`, `*.intoto.jsonl`.
- No file is attached that the workflow did not produce. Nothing is uploaded to a Release by hand.

### 6. Verify on a clean machine

Follow [How to verify the artifacts](#how-to-verify-the-artifacts) from start to end on a clean machine. Both `cosign verify-blob` and `gh attestation verify` must pass, and `cosign verify` and `gh attestation verify` for the image. Pull and run the image once on each platform: `docker run --rm --pull always --platform linux/arm64 ghcr.io/sonphfs/excubitorhq:<version> version`, then the same with `linux/amd64`. A release is not announced before this step passes.

### 7. Publish and finish

- Publish the draft: `gh release edit <version> --draft=false`. From then on the version is never changed.
- If the train reached a milestone, record it in [ROADMAP.md](ROADMAP.md) in the same pull request as the release notes (ROADMAP.md, "Update cadence").
- If an adoption criterion was not met and the fallback rule applied, the release notes state the real numbers.
- For a security fix, the release notes describe the fix and name the CVE ([SECURITY.md](SECURITY.md)).
- Announce the release only with the sentence of its maturity label. Before v0.4.0 the announcement does not use the word "production".

## Pre-release flag rule

| Release | Pre-release flag |
| --- | --- |
| preview (v0.1.x), alpha (v0.2.x), beta (v0.3.x) | on |
| stable 0.x (v0.4.0 and later) and stable | off |
| v0.4.0 without the independent review of EXC-449 | on, with the beta label and the note "no independent review yet" |

- The flag follows the maturity label, not the shape of the version number. `v0.1.0` has no suffix such as `-rc.1` and still carries the flag.
- The flag is set by the release configuration, so that it cannot be forgotten. A setting that marks a release as a pre-release only when the tag has a suffix would be wrong for this project; the configuration must set the flag explicitly for every version below v0.4.0. How release-please and GoReleaser are configured for this is part of EXC-074 and EXC-080.
- Turning the flag off at v0.4.0 is a deliberate change to that configuration, made in a pull request that links the independent review.
- The flag does not depend on whether the criticality score counts pre-releases (EXC-112).
- Check the flag on the Release page at step 5. If it is wrong, correct it at once and fix the configuration before the next release.

## How to verify the artifacts

The commands are in the guide for users, [docs/verify-release.md](docs/verify-release.md). Step 6 above follows the same guide, with one difference: a maintainer who checks a draft downloads the files with `gh release download <version>`.

The backlog rows name the check `cosign verify`. For a file, the cosign command is `cosign verify-blob`; `cosign verify` is the form for the container image.

## When a step fails

The sources do not describe failure handling. The table below is proposed and is confirmed or changed by the rehearsal of EXC-083. Two rules come first:

- **Never publish unsigned or unattested artifacts.** A release without its signature, SBOM or provenance is not a release.
- **Never move, delete and recreate, or reuse a published version tag.** A version that went wrong is replaced by the next PATCH.

| What failed | What to do |
| --- | --- |
| Required checks on `main` are red (step 1) | Do not release. Fix `main` first. The train moves to the day `main` is green, or is skipped |
| The release pull request proposes the wrong version or a wrong changelog (step 2) | Correct it in the pull request before merging. Do not merge and fix afterwards |
| The release workflow fails for a passing reason, such as a network error or an outage of the signing service (step 4) | Rerun the failed workflow on the same tag. Nothing has been published, so the tag is still good. If the signing service stays down, wait; do not publish without the signature |
| The release workflow fails because of the code or the release configuration (step 4) | Leave the tag as it is. Fix the cause through a normal pull request and release the next PATCH. Note in the changelog that the failed version was not published |
| The image was pushed and a later step fails (step 4) | A rerun of the workflow on the same tag pushes the image again, with another digest if anything in it differs. That is allowed only while the draft is not published. Verify the digest that the tag names at the end |
| The Release was published but a file is missing or the pre-release flag is wrong (step 5) | A wrong flag is corrected on the Release page at once. A missing file is not uploaded by hand: mark the Release as not for use in its notes and release the next PATCH |
| `cosign verify-blob` or `gh attestation verify` fails on the clean machine (step 6) | Treat it as a release blocker. Do not announce. First check the command against the real file names and workflow path. If the artifacts really do not verify, mark the Release as not for use, open an issue, and release the next PATCH once the cause is fixed |
| A defect is found after the announcement | Fix forward with the next PATCH. For a security defect follow [SECURITY.md](SECURITY.md); such a fix may ship outside the train |
| A step asks for a secret or a manual upload | Stop. The designed process needs neither. Open an issue |

Every failure is recorded in an issue, with the workflow run linked, so that the runbook can be corrected.

## Rehearsal on a test tag

Task EXC-083 requires one full rehearsal before the first real release. It is also an exit criterion of M0a in [ROADMAP.md](ROADMAP.md): a release rehearsal on a test tag produces a binary, checksum, signature, SBOM and provenance, and both verification commands pass on a clean machine.

1. Run the whole process on a test tag. Name it `v0.0.0-rehearsal.<n>`: it matches the pattern `v*` and is clearly not a real version.
2. On a clean machine, follow [How to verify the artifacts](#how-to-verify-the-artifacts). Both `cosign verify-blob` and `gh attestation verify` pass.
3. Correct this runbook wherever the real process differed: file names, workflow path, commands.
4. Delete the test tag and its Release afterwards (EXC-083): `gh release delete <tag> --yes`, then `git push origin --delete refs/tags/<tag>`, and on the package page the image version with that tag. The signature and the provenance stay in the public Sigstore log. This is the only case in which a tag is deleted, and it is why the test tag must not look like a real version.
5. Record the result: the workflow run, the commands used and their output.

### Result of 2026-12-24

Tag `v0.0.0-rehearsal.1` on commit `7fa82e5`, [workflow run](https://github.com/sonphfs/excubitorhq/actions/runs/51610363397). The draft held the four archives, one SBOM per archive, the checksum file, its signature and the provenance, with the pre-release flag set. The draft and the tag were deleted afterwards.

| Check | Result |
| --- | --- |
| `cosign verify-blob` v3.1.7 on the checksum file | Verified OK |
| The same on a changed checksum file, and with another repository as identity | Both refused |
| `sha256sum --check` on the eight archives and SBOMs | All OK |
| `gh attestation verify` on the four archives, online and with the `*.intoto.jsonl` file | All pass |
| The same on a damaged archive, and with another workflow as signer | Both refused |
| Running the Linux arm64 binary | Prints the tag and the commit |

Not covered: the tag was pushed by hand, so release-please and the changelog were not part of it. The cosign and checksum checks ran in a fresh container, but `gh attestation verify` ran on the development machine, so the check on a clean machine is still to be completed. The binaries for the other three platforms were not run.

From beta, a second person must be able to cut one release train alone from this runbook (ROADMAP.md, M1b adoption criteria). A step that needs knowledge not written here is a defect of the runbook.

## Open points

- **Who creates the GitHub Release, and how the tag starts the workflow.** Decided in EXC-074: release-please creates the tag and a draft Release, then starts the release workflow by name on that tag. The workflow token is allowed to do that, so no extra token is needed. Not tested yet.
- **How the version is forced to PATCH or MINOR.** Decided in EXC-074: the setting `always-bump-patch` makes every train a PATCH, and a `Release-As` footer sets the version of a milestone. The first version is 0.1.0. Not tested yet.
- **Maintenance status of release-please.** Checked on 2026-12-24: maintained. The repository is not archived and v17.13.1 came out on 2026-12-18. Check again if a year passes without a release.
- **The four platforms.** EXC-080 does not list them. Proposed and configured: Linux on amd64 and arm64, macOS on arm64, Windows on amd64.
- **File names.** Configured: `excubitor_<number>_<os>_<arch>.tar.gz` (`.zip` for Windows), the same name with `.spdx.json` for its SBOM, `excubitor_<number>_checksums.txt`, its signature `.sigstore.json`, and `excubitor_<number>.intoto.jsonl`. `<number>` is the version without the `v`.
- **`*.intoto.jsonl` and Scorecard.** Whether Scorecard's Signed-Releases check accepts the provenance exported by `actions/attest-build-provenance` under that name is unverified ([docs/threat-model.md](docs/threat-model.md)).
- **Deleting the test tag.** Once a ruleset covers `v*` tags (EXC-062), it must still allow deleting `v0.0.0-rehearsal.*`.
- **Definition of "nothing changed".** Proposed in [docs/versioning.md](docs/versioning.md#release-train).
- **Failure handling.** The whole table in "When a step fails" is a proposal.
- **SLSA specification version.** The level descriptions were read from version 1.1 of the specification, which is marked Retired; the changes in version 1.2 have not been reviewed ([docs/openssf.md](docs/openssf.md#open-questions-and-limits)).
