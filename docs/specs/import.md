# Import from another on-call system

This page specifies what every importer has in common: the command, what one run does, the rules that turn a schedule of another system into one of this project, and the report. The fields of each source are on their own pages: [Opsgenie](import-opsgenie.md) (EXC-341) and [Grafana OnCall](import-grafana-oncall.md) (EXC-340). It is the basis of EXC-342, EXC-343 and EXC-344.

> **Status: Proposed, 2026-12-26.** The command and both importers are implemented. What the [backlog](../backlog.md) demands is marked "Decided"; the project owner has not approved the rest. No design partner team has provided a configuration, so nothing here was checked against a real one.

## The command

```text
excubitor import opsgenie -in export.json -dry-run
excubitor import opsgenie -in export.json
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `-in` | none, required | The file with the data of the other system. It is only read |
| `-dry-run` | off | Do everything, with every check of the server, and write nothing |
| `-team` | `Imported` | The team that owns the objects that have no team in the source |
| `-ingest-url` | the value of `EXCUBITOR_API_URL`, or else `http://127.0.0.1:8080` | The address at which alert sources reach this server, for the table of URLs. Behind a proxy it is the same as that of the API |

The address of the server and the token of an admin come from `EXCUBITOR_API_URL` and `EXCUBITOR_API_TOKEN`, as for [`apply`](yaml-config.md#the-apply-command). The exit codes are those of `apply` too: a report with skipped objects is a success, because the report says so.

| Property | Rule | Status |
| --- | --- | --- |
| No access to the source | The command reads a file and never calls the other system, so it works after that system is gone | Decided for Opsgenie: EXC-343. Proposed for the others |
| All or nothing | The server makes all changes in one transaction, the one of `POST /v1/configuration_changes` | Decided: EXC-342 builds on EXC-241 |
| Dry run | The same request with `preview`. The report is the same, except that there are no tokens | Decided: EXC-342 |
| Same result when run twice | The second run changes nothing. If the source has changed in between, only those changes are made | Decided: EXC-342 |
| Nothing silent | Every object of the source is imported, or has a line in the report. An object that means something else after the import has a line too | Decided: EXC-342, EXC-345 |
| No secret of the source | No key or token of the source is written to the database | Proposed |

## What one run does

1. It reads the file and refuses one that is damaged or has another format, with the place of the mistake.
2. It turns the objects into a [configuration](yaml-config.md) and a list of overrides, and notes what it cannot turn.
3. It asks the server for the users that exist, and leaves those out of the configuration. The import therefore never changes the role, name or time zone of somebody who is there already, above all not of the admin who runs it.
4. It sends both in one request. Overrides are not part of the configuration file, so they are a list of their own in the request. An override that exists already is not a change. One that is in the way of an override of the source is replaced. The server takes at most 1 MiB in one request; a larger import is refused as a whole.
5. It prints the report.

An object is recognized by its name, as in the configuration file. An object of this server with the same name is therefore changed to what the source says. The dry run shows that before it happens.

## Names, teams and roles

| Case | Rule |
| --- | --- |
| Two objects of a kind have the same name | The second gets ` (2)`, in the order of the source. Reported as changed |
| A name is longer than allowed | It is cut. Reported as changed |
| A user without a time zone, or with one that is unknown | `UTC`. Reported as changed |
| A user who is new | The role `user`. An admin gives out the role `admin` by hand, so that an import never grants rights over this server. Reported once |
| Team roles | An admin of a team becomes `manager`, everybody else `member` |
| An object without a team | It belongs to the team of `-team`, which is only created if it is needed |
| Integrations | Each gets a service with its own name, because an alert here is about a service |
| Routes | Each keeps its place in the order. One that is not imported has a line with its condition; its alerts take the next route that fits, or the default route |
| Phone numbers, mobile apps, chat accounts | Not imported. People link Telegram themselves, and a number would have to be verified. One line per user |

## Schedules

In this project one person is on call in a schedule at a time, and of the [layers](schedule-dst.md) the highest one that is in force decides. Other systems let several people be on call at once. The rules below keep who is on call at every instant, or skip the schedule.

1. **Turns.** A turn of days or weeks becomes a `daily` or `weekly` rotation with an `interval`. A turn of hours is imported if the hours divide 24, as one layer for each part of the day with a time window. Other turns of hours, and turns of months, cannot be imported.
2. **Windows.** A window that spans several days is cut at midnight.
3. **Several people at once.** Let m be the largest number of people that can be on call at the same time. The schedule becomes m schedules, `Name`, `Name (2)` and so on. Each holds every layer, but in another order, so that each of the simultaneous layers is the highest in one of them. Together they give the same people at every instant. Reported as changed.
4. **A layer that has ended** is left out and has a line.
5. **A layer that will end** can only be imported if another one takes over at that instant for the same times, because a layer here has no end. The other one may also begin later, if the time windows of the first would keep it idle until then. Otherwise it cannot be imported.
6. **A turn of nobody**, or of a team or a policy in place of a person, cannot be imported.
7. **What is skipped.** Where layers have an order, a missing one would put the wrong person on call, so the whole schedule is skipped. Where every layer adds people, only the layer is skipped.
8. **Overrides** that are over are left out and counted. The others are imported if they name one person and apply to the whole schedule. Two that overlap cannot both be imported; the first one in the source is.

A schedule may have at most 10 layers here. One that needs more is skipped.

For 30 days from the import, the people on call in the source and in the imported schedules are compared at every change (EXC-345). They must be the same for every schedule and layer that is not listed as skipped, except at the times that the report names as changed ([Grafana OnCall](import-grafana-oncall.md#the-model), points 6 and 7).

## Escalation

A step here pages one target at once and then waits 1 to 60 minutes. A policy has 1 to 20 steps and at most 5 repeats.

| Case | Rule |
| --- | --- |
| Several targets at the same time | Steps with a wait of 1 minute between them. Reported as changed |
| A target schedule that became several | One step for each, in the same way. If nobody is on call in one of them, the next step follows at once |
| A wait before the first step | The first step pages at once. Reported as changed |
| A wait above 60 minutes | 60 minutes. Reported as changed: people are paged earlier, never later |
| A step whose target was skipped, or of a kind that does not exist here | The step is left out. Reported as skipped |
| A policy without a step that is left, or with more than 20 | Skipped |
| An integration whose policy was skipped | Skipped, because an alert must have a route |

## The report

The report is printed to the standard output. This is its template; the lines are examples:

```text
Import from Opsgenie, captured 2027-01-01T00:00:00Z (dry run)

Imported                    new  changed  unchanged
  users                       2        0          1
  teams                       1        0          0
  schedules                   2        0          0
  overrides                   1        0          0
  escalation policies         1        0          0
  services                    1        0          0
  integrations                1        0          0

Changed by the import: 2
~ schedule "Primary" (s1): two people can be on call at once, so it became "Primary" and "Primary (2)"
~ escalation_policy "Default" (e1): step 2 waited 90 minutes and now waits 60

Not imported: 2
- schedule_layer "Nights" (l2 in s1): a turn of nobody cannot be imported
- integration "Mail" (i4): it is turned off in the source

Webhook URLs: 1
  integration    old                                  new
  Prometheus     (type Prometheus, URL not exported)  https://oncall.example.com/v1/ingest/alertmanager/exc_int_...

On call without a verified paging channel: 2
! User One (user-1@example.com)
! User Two (user-2@example.com)

Dry run. Nothing was written.
```

| Part | Rule |
| --- | --- |
| Imported | What the server answered, for each kind of object. Users who were there already count as unchanged |
| Changed on this server | Only there if the import changes an object that was here before: each field with its old and new value |
| Changed by the import | One line for each difference in meaning between the source and the result |
| Not imported | One line for each object, with its kind, name, identifier in the source, the object that contains it, and the reason |
| Webhook URLs | One line for each integration. The new URL holds a token that is shown once, by the run that creates the integration. A later run shows the start of the token, and a dry run says that the URL comes with the import |
| On call without a verified paging channel | The [warnings of `apply`](yaml-config.md#warning-on-call-with-no-verified-paging-channel) |

The report names people by name and email address, and shows no phone number. Because of the new URLs it holds secrets, so it should not go into the log of a CI job.

## Open points

| Point | Proposed answer |
| --- | --- |
| A schedule with several people on call at once | Several schedules, as above. The alternative is a schedule that can have several people on call, which is a change of requirement B2 |
| Whether a second import overwrites a change that was made here | Yes, as `apply` does. While two systems run side by side, the old one is the source |
| The role of new users | `user`, whatever they were in the source |
| Whether a skipped object makes the command fail | No |
