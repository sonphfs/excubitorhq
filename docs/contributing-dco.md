# Signing off your commits (DCO)

Excubitor accepts contributions under the Developer Certificate of Origin (DCO) 1.1. You sign off each commit with `git commit -s`, and you never sign a Contributor License Agreement (CLA).

This page is a proposed addition to [CONTRIBUTING.md](../CONTRIBUTING.md), which holds the rest of the contribution rules. The project is in the design phase and has no code yet. Two things are planned in milestone M0 and do not exist yet: a `DCO` file in the repository with the official text (EXC-016), and an automated check that blocks a pull request whose commit lacks a sign-off (EXC-073). No pull request from outside the project is merged before that check runs. Sign off your commits now anyway, so nothing has to be fixed later.

## What the DCO is

The DCO is a short statement that you have the right to submit your contribution. The official text is at [developercertificate.org](https://developercertificate.org/). Read it once; it is short.

In our own words, by signing off you state that one of these is true:

- You wrote the change yourself and may submit it under the project's license.
- The change builds on earlier work that carries a compatible open-source license, and you may submit it under that license.
- Someone who could certify one of the points above gave the change to you, and you have not modified it.

You also accept that the contribution and your sign-off are public and are kept with the project.

The DCO does not transfer your copyright. You keep it.

## How to sign off

Add the `-s` flag when you commit:

```sh
git commit -s
```

Git appends a trailer to the commit message, taken from your `user.name` and `user.email`:

```
Signed-off-by: Your Name <you@example.com>
```

Use the same identity that [CONTRIBUTING.md](../CONTRIBUTING.md) asks for. A GitHub `noreply` address works. The name and address in the sign-off must match the commit author.

## How it fits the other commit rules

The sign-off is one more footer on a Conventional Commits message. It changes nothing else.

- Each pull request still carries exactly one commit, so each pull request needs exactly one signed-off commit.
- The `Signed-off-by` line goes in the footers, after `Closes #123` or `Refs #123`.
- The `commit-msg` hook in `.githooks/` accepts the trailer.

A complete message looks like this:

```
docs(roadmap): add exit criteria for the paging core

Phase 1 had a scope but no way to tell when it was done. State the
latency target and the duplicate-send check so the phase can be
accepted or rejected.

Closes #12
Signed-off-by: Your Name <you@example.com>
```

## Fixing a missing sign-off

Because a pull request has one commit, the fix is to amend that commit and update the branch. Do not add a second commit.

```sh
git commit --amend -s --no-edit
git push --force-with-lease
```

If you are rebasing anyway, `git rebase --signoff main` adds the trailer as well.

## Why there is no CLA

| | DCO 1.1 | CLA |
| --- | --- | --- |
| What you do | Add `-s` to each commit | Sign an agreement once, usually through a bot |
| Friction | Low | Higher. Employees often need approval from their legal team |
| Your copyright | Stays with you | Stays with you or is assigned, depending on the text |
| Can the project owner relicense alone? | No | Often yes, depending on the text |

The project chose the DCO for three reasons.

1. **Inbound equals outbound.** Section 5 of the Apache License 2.0 already says that a contribution submitted to the project comes under the same license. The DCO only adds a statement of origin. Patent terms come from sections 3 and 5 of the same license.
2. **Nobody can relicense the project alone.** Without a CLA, the project owner holds no right to change the license of your work. A license change would need the agreement of every contributor, or a rewrite of their contributions. This turns the promises in [GOVERNANCE.md](../GOVERNANCE.md) (no license change, no feature gating) into something structural.
3. **It is a low barrier to a first contribution, and a familiar one.** The Linux kernel uses the DCO, and the [CNCF charter](https://github.com/cncf/foundation/blob/main/charter.md) requires it for inbound contributions to its projects. We found no quantitative study that compares the friction of a DCO and a CLA, so this reason rests on practice, not on measurement.

The cost is accepted on purpose: if the project ever truly needed a different license, it would have to ask everyone.

## Licenses that apply to your contribution

| Contribution | License |
| --- | --- |
| Code | Apache-2.0. See [LICENSE](../LICENSE) |
| Documentation, articles and diagrams | CC BY 4.0 |
| Code samples inside documentation | Apache-2.0 |

See [NOTICE](../NOTICE) for the copyright line.
