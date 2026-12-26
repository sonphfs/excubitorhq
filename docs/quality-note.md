# Quality note for {RELEASE}

Commit `{COMMIT}`, written on {DATE}.

<!-- tools/release/gates.py fills in the names in braces. Answer the questions in the sections below the table, delete these comments, and attach the note to the release. -->

## Results of the gates

{GATES}

There are three results: passed, failed and not run. "Not run" never counts as passed. What each gate asks for is in [testing.md](https://github.com/sonphfs/excubitorhq/blob/main/docs/testing.md#the-13-quality-gates).

## What has not passed, and why the release goes out or not

<!-- One line for each gate that is not "passed": the reason, what it means for somebody who installs this version, and the issue. Write "Nothing" if all have passed. -->

## Checks that failed before they passed

<!-- One line for each "failed before" in the table: the cause, and the fix or the reason why it does not matter. Write "None" if there is none. -->

## Measured figures

<!-- From the summaries of the nightly runs "Reliability" and "High availability" on this commit. Write "not measured" where there is none. -->

| What | Figure |
| --- | --- |
| Messages that arrived twice after `kill -9`, of all alerts | |
| Longest time until another process took over from a frozen one | |
| Longest time without a 202 when the machine of the primary disappears | |

## Known limits

<!-- What this version does not do, or what nobody has tried, that a user could count on. -->

## Decision

<!-- Released or not, by whom and on which day. Say whether a second person has checked it. -->
