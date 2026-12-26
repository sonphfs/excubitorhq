# Versioning policy and release train

This page says how Excubitor (working name) numbers its releases, what the maturity label of a release means, when releases are cut and what must be true before v1.0.0. It is the document of backlog task EXC-075 and holds the conclusion of task EXC-112 once that check has run. The steps for cutting a release are in [RELEASING.md](../RELEASING.md).

> **Status: Proposed, 2026-12-24. Design phase.** There is no release yet and no release tooling. Every rule on this page is taken from [ROADMAP.md](../ROADMAP.md) and [implementation-analysis.md](implementation-analysis.md); the source is named next to each rule. Where the sources are silent, the text says "Proposed" or the point is listed under [Open points](#open-points). All dates are target dates, not commitments.

Task codes such as EXC-075 refer to the [backlog](backlog.md).

## Contents

- [Version numbers](#version-numbers)
- [Maturity labels](#maturity-labels)
- [Pre-release flag](#pre-release-flag)
- [Image tags](#image-tags)
- [Breaking changes and upgrades](#breaking-changes-and-upgrades)
- [Release train](#release-train)
- [Train calendar for 2027](#train-calendar-for-2027)
- [Releases outside the train](#releases-outside-the-train)
- [Release candidates](#release-candidates)
- [Conditions for v1.0.0](#conditions-for-v100)
- [Supported versions](#supported-versions)
- [Pre-releases and the criticality score](#pre-releases-and-the-criticality-score)
- [Open points](#open-points)

## Version numbers

Versions have the form `vMAJOR.MINOR.PATCH`.

| Part | Rule | Source |
| --- | --- | --- |
| MINOR | Follows milestones. A MINOR version is the release that reaches a milestone | "MINOR versions are tied to milestones, and PATCH versions are release trains" (ROADMAP.md, "Versions and labels"); "MINOR versions follow milestones; PATCH versions are trains" (implementation-analysis.md, section 6.6) |
| PATCH | A release train. Each train that has something to ship is the next PATCH of the current MINOR | Same sources |
| MAJOR | `0` until the conditions for v1.0.0 are met, not earlier than milestone M3 | ROADMAP.md, "Versions and labels" |

Two consequences:

- A PATCH release is not only a bug-fix release. A train carries whatever was merged since the last one, including new features. What a PATCH may break depends on the maturity label; see [Breaking changes and upgrades](#breaking-changes-and-upgrades).
- Version numbers do not depend on the staffing scenario (ROADMAP.md). Only the dates do.

The version of each milestone, from ROADMAP.md:

| Milestone | Version | Label | Pre-release flag |
| --- | --- | --- | --- |
| M0a Repository foundation and signing chain | no release; a rehearsal on a test tag | | |
| M0x Opsgenie raw capture tool | v0.1.0 | preview | yes |
| Conversion to neutral JSON (part of M0) | v0.1.1 | preview | yes |
| M0 Foundation | v0.1.x | preview | yes |
| M1a Alpha | v0.2.0 | alpha | yes |
| M1b Beta | v0.3.0 | beta | yes |
| M1c Full paging core | v0.4.0 | stable 0.x | no |
| M2 Incident coordination | v0.5.0 | stable 0.x | no |
| M3 Platform | v0.6.0; v1.0.0 when its conditions are met | stable | no |
| M4, M5, M6 | next MINOR | | no |

M0 is the one milestone that does not get its own MINOR: its three checkpoints share v0.1.x, and M0 is reached at a v0.1.x train.

## Maturity labels

There are four maturity labels: preview, alpha, beta, stable (implementation-analysis.md, section 6.8). Every release carries exactly one. The label appears in the release notes and in the README. It replaces the original claim that every phase ships a production release (design correction D27).

| Label | Versions | The sentence that goes with the label | Source of the sentence |
| --- | --- | --- | --- |
| preview | v0.1.x | "No paging feature yet." For v0.1.0 the release notes add: this version only saves data to your machine; it does not convert it and nothing can import it yet | The sources give no single sentence for preview. The wording is proposed from backlog tasks EXC-030 and EXC-084 |
| alpha | v0.2.x | "Run in parallel as a trial; do not use as the only paging tool." | ROADMAP.md, "Versions and labels"; EXC-269 |
| beta | v0.3.x | "Run in parallel with your existing tool; not yet recommended as the only paging tool." | ROADMAP.md, "Versions and labels"; EXC-444 |
| stable | v0.4.0 and later | For 0.x: "Usable in production in the Single profile, with a dead-man check and an independent fallback channel." | ROADMAP.md, "Versions and labels" |

Rules attached to the labels:

- **Stable 0.x is a limited promise.** It does not promise the SLO of the HA profile, a stable API or rolling upgrades (ROADMAP.md; implementation-analysis.md, "How M1 is split").
- **The word "production" is used only from v0.4.0**, and only once an independent review by a second person is complete (implementation-analysis.md, "How M1 is split"; EXC-449). The alpha and beta announcements do not use the word (EXC-444).
- **Without the independent review, v0.4.0 keeps the beta label and the pre-release flag** and states "no independent review yet" (ROADMAP.md, M1c exit criteria; EXC-564).
- **Stable from v1.0.0 has no sentence in the sources yet.** It is written with the definition of 1.0 (EXC-777).
- An alpha release candidate is a v0.1.x train that already carries the alpha label sentence in its release notes (EXC-269).

## Pre-release flag

GitHub Releases have a pre-release flag. The rule:

| Label | Pre-release flag | Source |
| --- | --- | --- |
| preview | on | "Preview, alpha and beta carry GitHub's pre-release flag" (implementation-analysis.md, section 6.6); ROADMAP.md, "Versions and labels" |
| alpha | on | Same |
| beta | on | Same |
| stable 0.x and stable | off | ROADMAP.md, "Versions and labels" |

- Every release before v0.4.0 carries the flag ([SECURITY.md](../SECURITY.md), "Supported versions").
- The flag is set because it is the honest label. It does not change with the conclusion of EXC-112 about the criticality score; see [Pre-releases and the criticality score](#pre-releases-and-the-criticality-score).
- The one exception in the other direction is v0.4.0 without the independent review, which keeps the flag (previous section).
- The flag is set by the release configuration, not by hand after publishing. How is described in [RELEASING.md](../RELEASING.md).

## Image tags

The image `ghcr.io/sonphfs/excubitorhq` runs on Linux amd64 and arm64 (EXC-251). Each release gives it one tag.

| Tag | Meaning |
| --- | --- |
| `v0.2.0` | The release with the same git tag. `excubitor version` prints the same name. It never moves |
| `latest`, `v0.2`, `v0` | Do not exist. A tag that moves would upgrade the database schema when somebody only wanted to restart |
| `edge` | Reserved for a build of `main` (EXC-413). Does not exist yet |

- To be sure that you always run the same bytes, add the digest: `ghcr.io/sonphfs/excubitorhq:v0.2.0@sha256:...`. [verify-release.md](verify-release.md#verify-the-image) shows how to check the signature.
- An image tag exists as soon as the release workflow has run, before the draft release is checked and published. A version without a published release is not a release.
- A tag that went wrong is not reused. The next PATCH replaces it, as for every release.

## Breaking changes and upgrades

| Label | What may break | Source |
| --- | --- | --- |
| preview, alpha | Any release train may contain breaking changes. Such a release carries an "Upgrading" section in its notes | ROADMAP.md, "Versions and labels" |
| beta and later | Only MINOR versions may break | Same |
| from v1.0.0 | The `/v1` API is frozen; the deprecation policy is task EXC-778 | ROADMAP.md; EXC-777, EXC-778 |

Upgrade rules, from implementation-analysis.md, section 6.6:

- An upgrade by stop and restart may skip versions.
- A rolling upgrade is supported only between adjacent MINOR versions. Stable 0.x does not promise rolling upgrades; a passing rolling-upgrade test is a condition for v1.0.0.
- Rollback means running binary N-1. Rolling back data means restoring a backup.
- Binary N-1 must run correctly on schema N (design correction D7). This is tested from beta.

The release notes of the alpha release candidate have an "Upgrading" section and a "back up before upgrading" section (EXC-269).

## Release train

The train rules are decided in implementation-analysis.md, section 6.6, and repeated in ROADMAP.md, "How the dates are calculated".

1. **Every two weeks, on Tuesday, starting 2027-02-02.**
2. **A train that falls on a holiday moves to the next working day.**
3. **No release is cut when nothing changed.** An empty train is skipped; it does not produce a version. The project sets no target for the number of releases (implementation-analysis.md, section 6.8: "no empty releases").
4. **Milestones mark scope; trains mark time.** A milestone is reached at the first train that meets all its exit criteria. Technical exit criteria are not lowered to catch a train; the date moves instead (ROADMAP.md, "How to propose a change").
5. **Adoption criteria have a fallback of 2 release trains.** If an adoption criterion is not met 2 trains after the release candidate, the release ships and its notes state the real numbers (implementation-analysis.md, section 6.8).

What "nothing changed" means is not defined in the sources. Proposed: a train is skipped when no commit that changes what users receive (the binary, the image, the migrations, the user documentation shipped with the release) was merged since the last release. A train that would contain only dependency updates of build tooling or internal documents is skipped. EXC-083 confirms the wording.

## Train calendar for 2027

A script writes this table from the rules above and the list of public holidays in [tools/release/holidays.txt](../tools/release/holidays.txt). After a change to the list, run `python3 tools/release/trains.py --write`; `make check` fails until the table matches.

<!-- trains:begin -->

| Train | Day | Moved from |
| ---: | --- | --- |
| 1 | 2027-02-02, Tue | |
| 2 | 2027-02-16, Tue | |
| 3 | 2027-03-02, Tue | |
| 4 | 2027-03-16, Tue | |
| 5 | 2027-03-30, Tue | |
| 6 | 2027-04-13, Tue | |
| 7 | 2027-04-27, Tue | |
| 8 | 2027-05-11, Tue | |
| 9 | 2027-05-25, Tue | |
| 10 | 2027-06-08, Tue | |
| 11 | 2027-06-22, Tue | |
| 12 | 2027-07-06, Tue | |
| 13 | 2027-07-20, Tue | |
| 14 | 2027-08-03, Tue | |
| 15 | 2027-08-17, Tue | |
| 16 | 2027-08-31, Tue | |
| 17 | 2027-09-14, Tue | |
| 18 | 2027-09-28, Tue | |
| 19 | 2027-10-12, Tue | |
| 20 | 2027-10-26, Tue | |
| 21 | 2027-11-09, Tue | |
| 22 | 2027-11-23, Tue | |
| 23 | 2027-12-07, Tue | |
| 24 | 2027-12-21, Tue | |

<!-- trains:end -->

- **No train of 2027 falls on a holiday**, so none moves. The train after a moved one would keep its date.
- **Tet is 2027-02-04 to 2027-02-10**, and National Day is 2 and 3 September, by notice 11483/TB-BNV of the Ministry of Home Affairs of 2026-10-09. The notice binds the public sector and is a recommendation for others. The first train leaves two days before Tet.
- **The other holidays** follow the Labor Code. Its amendment of 2026-11-21 adds 27 July and 24 November. They were read on the pages of two local authorities, not in the legal texts.
- Holidays of 2028 are not known yet. The script refuses a year without holidays.

## Releases outside the train

Two kinds of release do not wait for a train.

| Exception | Rule | Source |
| --- | --- | --- |
| Security fixes | A security fix may ship outside the regular two-week schedule. The time limits by severity are in the security policy | [SECURITY.md](../SECURITY.md); EXC-075 |
| The Opsgenie export tool before 2027-04-05 | v0.1.0, the raw capture tool, ships as soon as its criteria are met, outside the train calendar. Its only hard deadline is the day the Opsgenie API stops answering | "v0.1.0 ships outside the train schedule" (ROADMAP.md, "Dates are targets, not commitments"); EXC-084; EXC-075 |

- An out-of-train release takes the next PATCH number, like a train.
- It goes through the same release process, with the same signature, SBOM and provenance. Nothing is skipped because a release is urgent.
- The sources state the exception explicitly for v0.1.0 only. EXC-075 words it as "the export tool before the Opsgenie deadline". Proposed reading: an urgent fix to the capture tool before 2027-04-05 may also ship outside the train; after that date the tool follows the train. The conversion step v0.1.1 has a target date that is a train day (2027-03-30) and calls no API, so it does not need the exception.

Whether the Opsgenie API stops on 2027-04-05, the same day as the service, is not verified (ROADMAP.md, "The Opsgenie deadline").

## Release candidates

- Alpha, beta and M1c each have a release candidate that runs for at least 14 calendar days before the final release (implementation-analysis.md, section 6.6; ROADMAP.md).
- The alpha release candidate is a v0.1.x release train, labeled alpha release candidate and flagged pre-release (EXC-269).
- v0.3.0 and v0.4.0 ship no earlier than 14 days after their release candidate (EXC-444, EXC-564).
- How the beta and M1c release candidates are numbered is not stated in the sources; see [Open points](#open-points).

## Conditions for v1.0.0

v1.0.0 comes no earlier than M3 and needs all of the following (ROADMAP.md, "Versions and labels"; the RFC "Definition of 1.0" is task EXC-777):

1. The `/v1` API is frozen.
2. 6 consecutive releases were upgraded without incident.
3. The rolling-upgrade test passes.
4. There are at least 2 maintainers.
5. There are at least 3 public adopters.
6. A security review is complete and the OpenSSF Best Practices passing badge is earned.
7. The reference SLO is met for 30 consecutive days on the dogfood deployment, on the profile being published.

M3 first ships as v0.6.0. v1.0.0 is cut at a later train, when all seven conditions hold.

## Supported versions

From [SECURITY.md](../SECURITY.md) and implementation-analysis.md, section 6.5:

| Period | Versions that receive security fixes |
| --- | --- |
| Before 1.0 | The latest MINOR release only |
| From 1.0 | The two most recent MINOR releases |

Before 1.0 there are no release branches: a fix ships as the next PATCH from `main`. `release/X.Y` branches and backports are task EXC-776 in M3.

## Pre-releases and the criticality score

**Not checked yet.** Task EXC-112 checks whether the collector of the OpenSSF criticality score counts GitHub Releases that carry the pre-release flag. The check is done by reading the collector code or by running it on a test repository, and its conclusion and evidence are recorded in this section.

What is known today, from [openssf.md](openssf.md) and ROADMAP.md:

- The signal is the number of GitHub Releases created in 365 days; if that is 0, it is estimated from the number of tags.
- If pre-releases are not counted, the release signal stays at 0 until v0.4.0 and the conditional target for the score moves to about Q1 2030.
- The conclusion changes only the release column of the criticality target table. **The pre-release flag rule does not change with it** (EXC-112).
- The project does not inflate the signal: no empty releases (ROADMAP.md, "OpenSSF criticality score").

| Item | Value |
| --- | --- |
| Conclusion | Not checked yet |
| Evidence | None yet |
| Date of the check | Not done |
| Effect on the target table | Not applied |

## Open points

- **Sentences for preview and for stable from v1.0.0.** The sources give sentences for alpha, beta and stable 0.x only. The preview wording above is proposed; the v1.0.0 wording waits for EXC-777.
- **How release-please produces these numbers.** By default the tool derives the version from commit types, which would make a `feat` commit raise MINOR. Here MINOR follows milestones. The configuration that makes every train a PATCH and raises MINOR only at a milestone is part of EXC-074; see [RELEASING.md](../RELEASING.md).
- **Numbering of release candidates.** The alpha release candidate is a v0.1.x train (EXC-269). Whether the beta and M1c release candidates are v0.2.x and v0.3.x trains in the same way, or tags with a suffix such as `-rc.1`, is not stated.
- **Definition of "nothing changed".** Proposed above; EXC-083 confirms.
- **Urgent fixes of the capture tool after v0.1.0.** The reading proposed above needs confirmation.
