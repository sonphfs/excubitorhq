# Converting a raw capture to neutral JSON

`excubitor opsgenie convert` turns a directory written by the [capture command](capture.md) into one JSON document in the [neutral format](neutral-schema.md), and reports what it could not convert. It uses no network, so it works after Opsgenie is gone.

> **Status: experimental, not released.** The code is tested on invented data only. No real capture has been converted (EXC-142), and nothing can import the result yet. The first release that contains it is planned as v0.1.1 ([ROADMAP.md](../../ROADMAP.md)).

## Run it

```bash
./bin/excubitor opsgenie convert -in opsgenie-capture -out opsgenie-capture/export.json
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `-in` | none, required | The capture directory. It is only read |
| `-out` | none, required | The JSON file to create. It must not exist |
| `-history-from` | none: no history | First day of the on-call history to convert, as `YYYY-MM-DD` in UTC |
| `-history-to` | the time of the capture | Last day of the history. Needs `-history-from` |
| `-report` | the `-out` name with `.report.txt` added | The report file to create. It must not exist |

Both files hold data from the account and are readable by their owner only (on Windows they inherit the permissions of the directory). Keep the raw capture after the conversion: it holds more than the JSON document, and a later version may convert more of it.

The exit code is 0 when the document was written, also when some objects were skipped. It is 1 when nothing was written, for example because a file of the capture is missing or was changed, and 2 when the command line is wrong.

## The report

The report is printed and saved. It counts what was converted and has one line for each object that was not:

```text
Not converted: 2
- schedule_layer r9 (in s1, file schedules/s1.json): The rotation has the type "monthly", which is not one of hourly, daily or weekly.
- other /v2/teams/t4 (in t4): The raw capture does not hold this response: the API answered 403 Forbidden.
```

A line has the type and the identifier of the object, the object it belongs to, the file of the capture that holds it, and the reason. The same entries are in the `skipped` array of the document. An object whose parent was not converted has no line of its own.

The report ends with the kinds of data that this version never converts.

## On-call history

With `-history-from`, the document also says who was on call when (EXC-144):

```bash
./bin/excubitor opsgenie convert -in opsgenie-capture -out opsgenie-capture/export.json -history-from 2026-01-01 -history-to 2026-12-31
```

- The history ends at the time of the capture at the latest. What Opsgenie shows after it is only a plan.
- Periods are cut at the edges of the chosen time. Periods of the same person in the same rotation that touch are joined, so two turns in a row appear as one.
- A time that the capture does not hold has a line in the report. The capture saves the last 12 months unless `-history-months` says otherwise ([capture.md](capture.md)).

## Acceptance criteria

These are the criteria of the conversion step that backlog task EXC-136 asks for. They are proposed; the project owner has not approved them.

| # | Criterion | Checked by |
| --- | --- | --- |
| C1 | The document is valid against `v1.schema.json` for every readable capture, however damaged its content | `TestNothingIsDroppedSilently` |
| C2 | An object of the capture is either in the document or has a line in the report | `TestNothingIsDroppedSilently` |
| C3 | A request that failed during the capture has a line in the report | `TestFailedRequestsOfTheCaptureAreReported` |
| C4 | A rotation is converted whole or not at all, so that a lost participant or window cannot change who is on call | `TestSchedulesThatCannotBeConverted` |
| C5 | The conversion uses no network | `TestTheConverterCannotUseTheNetwork` |
| C6 | No key or password of an integration is in the document | `TestSecretsOfAnIntegrationAreNotCopied` |
| C7 | A capture that was changed or is incomplete on disk is refused | `TestConvertRefusesADamagedCapture` |
| C8 | At least one real capture is converted and its report is reviewed | Not met: EXC-142 |
| C9 | Every part of the chosen history is in the document or has a line in the report | `TestMissingHistoryIsReported`, `TestNoPeriodIsDroppedSilently` |
