# Test strategy

This page is the test strategy of Excubitor (working name): which kinds of test exist, how they are run, what the test infrastructure provides, what happens to a flaky test, what a change must bring with it, and the 13 quality gates of a release. It began as the short strategy of backlog task EXC-125; EXC-380 defined the gates and confirmed the flaky test policy.

> **Status: Proposed, 2026-12-26.** The test infrastructure of layers 1 to 4 exists and runs in CI on every pull request. Of the 13 gates, some have no test yet; the column "State" of [their table](#the-13-quality-gates) says which. A number is a measurement only where the text says so.

Related documents: the QA decisions and the 13 gates come from [implementation-analysis.md](implementation-analysis.md) section 6.4. Task codes such as EXC-117 refer to the [backlog](backlog.md). Metric and log conventions are in [observability.md](observability.md).

## Contents

- [Principles](#principles)
- [Test pyramid](#test-pyramid)
- [How to run the tests](#how-to-run-the-tests)
- [Test infrastructure](#test-infrastructure)
- [Fuzzing](#fuzzing)
- [Property tests for schedules](#property-tests-for-schedules)
- [Importer tests](#importer-tests)
- [Security tests](#security-tests)
- [Flaky test policy](#flaky-test-policy)
- [New features come with tests](#new-features-come-with-tests)
- [The 13 quality gates](#the-13-quality-gates)
- [Open points](#open-points)

## Principles

These are decided in implementation-analysis.md, sections 6.2 to 6.4.

1. **PostgreSQL is never mocked.** Every test that touches the database uses a real PostgreSQL. Queues, locks and unique constraints are the product's logic, so a mock would test nothing.
2. **Time is injected.** Code reads time through the `clock` package. Tests use a fake clock and never wait for real time to pass.
3. **Core logic is pure.** The packages `schedule`, `escalation` and `routing` do not import the database, so thousands of scenarios run per second.
4. **Fakes for providers live in the repository.** A pull request from a fork runs the whole suite without any secret. Drift between a fake and the real provider is caught by a weekly smoke test against the real provider (EXC-397, M1b).
5. **Coverage is set per package, not globally.**
6. **A reliability claim needs a test.** A figure is published only with the command that reproduces it.

## Test pyramid

The layers are listed from the bottom, where most tests live, to the top. The split into five layers is this page's reading of the QA decisions; the decisions themselves are in the sources named in the last column.

| Layer | What it tests | Depends on | Where it runs | Source |
| --- | --- | --- | --- | --- |
| 1. Unit and property tests | Pure logic: schedule calculation, the escalation state machine, routing, dedup rules, CEL mapping, message rendering | Nothing outside the process; the fake clock | Every pull request | implementation-analysis.md 6.2, 6.4; EXC-116, EXC-127 |
| 2. Integration tests | One package against a real PostgreSQL: queries, claims with `FOR UPDATE SKIP LOCKED`, unique constraints, migrations | PostgreSQL, one database per test | Every pull request, on PostgreSQL 16 and 19 | EXC-117, EXC-063 |
| 3. Multi-replica and fake-provider tests | The hot path inside one test process: two replicas on one database, the fake notifier, the fake Telegram server | PostgreSQL, the fake clock, the fakes | Every pull request | EXC-118, EXC-126 |
| 4. End-to-end tests | The built binary as a user runs it: a real Alertmanager sends an alert and a message reaches the fake Telegram | The binary, PostgreSQL, containers | CI, from M1a | ROADMAP.md, M1a exit criteria |
| 5. Scheduled and release tests | Fuzzing, smoke tests against real providers, upgrade, load, chaos, soak | Dedicated jobs; some need secrets or a reference machine | Nightly, weekly or per release candidate; from M1b and M1c | EXC-392, EXC-397; quality gates 2 and 6 to 11 |

Rules that follow from the pyramid:

- A behavior is tested at the lowest layer that can prove it. Escalation timing is proven in layer 1 with the fake clock, not by a slow end-to-end test.
- Layers 1 to 3 run on every pull request: the check `Test` without a database, and the checks `Test (PostgreSQL 16)` and `Test (PostgreSQL 19)` with one. GitHub enforces only the first; a red PostgreSQL check blocks a merge by the rules of this project (see [open points](#open-points)). The whole pull request run stays under 10 minutes (EXC-063, M0 exit criteria).
- Layer 5 never blocks a pull request. A red scheduled run opens an issue (EXC-392, EXC-397).
- Tests that need secrets run only on `main`, never on a pull request from a fork.

## How to run the tests

The CI workflow [ci.yml](../.github/workflows/ci.yml) (EXC-063) calls the same Makefile targets as a local run.

| Command | What it does | Set up by |
| --- | --- | --- |
| `make test` | Runs the test suite the way CI runs it: `go test -race -shuffle=on` over every package, then a coverage summary | EXC-060 |
| `make lint test build` | The three required checks of a pull request, in order. On a clean machine this produces a binary that prints its version. `make lint` needs golangci-lint; `make lint-test` proves that its rules catch wrong samples | EXC-060, EXC-063, EXC-064 |
| `make check` | Part of the `lint` check. Every source file in git has the line `SPDX-License-Identifier: Apache-2.0` near its top, and every link between Markdown files leads to a file and a heading in git. Links to other sites are not opened. No SQL reads the clock of the database, and every query stays inside one organization ([store.md](store.md)). Every row of the [escalation decision table](specs/escalation-decision-table.md) links to a test that names the row. It lists the quarantined tests and enforces their limits ([flaky test policy](#flaky-test-policy)). Needs Python 3. `python3 tools/check/links.py --local` also checks files that are not in git | EXC-069, EXC-076, EXC-114, EXC-116, EXC-266, EXC-380 |
| `make test-escalation` | The state machine of an escalation: more than 60 scenarios, and random sequences of events that check that nobody is paged after an acknowledgement and that no group is left without a next step. Fails after 5 seconds. Needs `EXCUBITOR_TEST_DATABASE_URL` | EXC-384 |
| `make schedule-oracle` | Compares the schedule calculator with the [minute-by-minute oracle](#property-tests-for-schedules) on 1,000 random schedules over 90 days. The workflow [schedules.yml](../.github/workflows/schedules.yml) runs it every night with other schedules | EXC-382 |
| `make coverage` | Quality gate 3, after `make test`: the coverage of the [core packages](#flaky-test-policy) is at least 90% and no less than on `origin/main`, or on another commit with `BASE=v0.3.0`. Part of the `test` check. Needs Python 3 | EXC-396 |
| `make smoke` | The [end-to-end smoke test](#end-to-end-smoke-test-exc-268). Needs Go and Docker, and takes about three minutes | EXC-268 |
| `make replicas` | The [test of two replicas](#two-replicas-exc-410). Needs Go and Docker, and takes about two minutes | EXC-410 |
| `make faults` | The [fault injection test](#fault-injection-exc-391). Needs Go and Docker, and takes about seven minutes | EXC-391 |
| `make ha` | The [failover test](#failover-exc-416). Needs Go and Docker, and takes about five minutes | EXC-416 |
| `go test -race -shuffle=on ./...` | What the `test` check runs: the race detector on, test order randomized, with a coverage report per package | EXC-063 |
| `EXCUBITOR_TEST_MEASURE=1 go test -count=1 -v -run MeasureIngest ./cmd/excubitor` | Prints how long an alert waits for its 202. Proves nothing, so CI does not run it. Needs `EXCUBITOR_TEST_DATABASE_URL` with a database on a disk, not in memory. Without `-count=1`, Go repeats the last answer | EXC-152 |
| `EXCUBITOR_TEST_MEASURE=1 go test -count=1 -v -run TestMeasure ./internal/expr` | Prints the time and the memory of ordinary and hostile mappings. CI does not run it | EXC-156 |

Rules:

- `-race` and `-shuffle=on` are always on in CI. A test that passes only in a fixed order, or only without the race detector, is a failing test.
- A shuffled run prints its seed. To reproduce a failure, rerun with that seed: `go test -race -shuffle=<seed> ./<package>`.
- A property test prints the seed or the failing input. The failing case is added to the regression cases in the repository before the fix is merged.
- Tests do not call `time.Now`, `time.Sleep` or `time.After`. Lint blocks these outside the `clock` package (EXC-116); [ADR-0012](adr/0012-time-source-and-simulated-time.md) proposes extending the list.
- Tests do not reach the network outside the test process and its fakes.
- CI runs the suite on PostgreSQL 16 and 19 on every pull request, and on 16 to 19 every night ([postgres.yml](../.github/workflows/postgres.yml)). The same jobs start PgBouncer in transaction mode, and one test runs two replicas through it. The full matrix is quality gate 7.

## Test infrastructure

All of the following exists. Most of it was built in M0, before the paging core.

### PostgreSQL harness: one database per test (EXC-117)

- Migrations run once into a template database.
- Each test gets its own database, created from the template, and drops it at the end.
- Tests run in parallel and do not depend on order.
- Acceptance criterion from the backlog: 100 empty integration tests run in parallel in under 60 seconds. Measured on 2026-12-24 on a development machine: 1.5 seconds on PostgreSQL 16, and 6 to 7 seconds on 17, 18 and 19 running side by side.
- The package is `internal/platform/db/dbtest`. It needs a server on which it may create databases, named by `EXCUBITOR_TEST_DATABASE_URL`. Without that variable the database tests are skipped.
- Before a database is dropped, the harness reads all its tables and fails the test if one holds a raw token, password or session, or a value of `dbtest.Secrets` (EXC-229). The tests of `cmd/excubitor` search every log line of the server in the same way.

```sh
docker run --rm -d -p 5432:5432 -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16-alpine
EXCUBITOR_TEST_DATABASE_URL='postgres://postgres@localhost:5432/postgres?sslmode=disable' make test
```

With the [development environment](development.md) running, `make dev-test` does this for you.

### Fake clock (EXC-116)

- The `clock` package has a real and a fake implementation.
- Lint blocks `time.Now`, `time.Sleep` and `time.After` outside the `clock` package. `make check` finds `now()`, `CURRENT_TIMESTAMP` and the like in migrations, queries and Go strings.
- A test advances the fake clock instead of waiting. Acceptance criterion: a sample test advances the clock by 30 minutes and runs in under 1 second.
- The time source of each timestamp column is given in [ADR-0012](adr/0012-time-source-and-simulated-time.md) (Proposed, EXC-097).

### Fake Telegram Bot API (EXC-126)

- A fake server that records every request with a timestamp.
- It can inject `429`, `5xx`, timeouts and delays.
- It has a query API, so a test can ask what was sent.
- It runs as a separate container.
- Acceptance criterion: a sample test sends 1 message and reads it back.

In a Go test, use the package `internal/notify/telegram/faketelegram`. As a container:

```sh
docker build -f cmd/fake-telegram/Dockerfile -t excubitor-fake-telegram .
docker run --rm -p 8081:8081 excubitor-fake-telegram
```

| Request | Effect |
| --- | --- |
| `POST /bot<token>/sendMessage`, `getMe`, `getUpdates` | The Bot API. Every other method answers 404. A text whose HTML Telegram would refuse is refused. Like Telegram, `getUpdates` answers 409 while another call waits |
| `POST /_control/messages` | Sends a private message to the bot: `from` (the number of the person), `username`, `text` |
| `POST /_control/presses` | Presses a button: `from`, `chat_id`, `message_id`, `data` (the `callback_data` of the button) |
| `GET /_control/requests` | Lists the calls received, with their time, body and answer. `shown` is the text of a message as people see it, with what Telegram makes special in it: bold text, code, mentions, links. Of `getUpdates` only those that failed |
| `DELETE /_control/requests` | Forgets the calls and the faults |
| `POST /_control/faults` | Queues a fault for the next calls, except `getUpdates`: `status` (400 to 599), `retry_after_seconds`, `delay_ms`, `no_answer`, `times` |
| `DELETE /_control/faults` | Forgets the faults that are still waiting |

### Fake Slack and the tests of both chat platforms (EXC-319 to EXC-321)

`internal/notify/slack/fakeslack` imitates the part of Slack that the server uses, inside a Go test: the methods that send and change messages, Socket Mode, and requests over HTTP with a signature. It records every call, shows a message as people see it, and can answer `429`, `5xx` or an error of Slack, wait, or never answer.

Every action that chat offers has a test on both platforms, with the real adapter and the fake behind it:

| Subject | Test |
| --- | --- |
| Acknowledge, snooze, resolve, override, link, unlink; the buttons, the answer and the changed message | `TestParity` in `internal/chat`: one list of cases. An action that only one platform offers, or that has no case, fails it |
| A page in the channel of a team, and a press there | `TestAPageInTheChannelOfATeam` |
| `429` with a time to wait, and `5xx`: the page arrives once, and not too early | `TestAPageAfterFailures` |
| Timeouts, cut messages, errors that do not show the token | `notifytest.Contract`, for each channel |
| Hostile texts | `TestHostilePayloads`, for each channel |
| Who may send requests: `secret_token` of Telegram, signature and age for Slack | `TestOnlyTelegramReachesTheWebhook`, `TestSlackOverHTTP`, `TestSignedRequests` |
| The whole program | `TestAnAckThroughTelegram`, `TestAnAckThroughSlack` in `cmd/excubitor` |

An imitation only knows what the documentation says. EXC-397 tries the real services.

### Fake mail server (EXC-217)

`internal/notify/email/fakesmtp` is a mail server inside a Go test. It keeps the mails, taken apart as a mail program does it, and gives any answer to any command on request. It never sends a mail on.

One test sends a mail to [Mailpit](https://mailpit.axllent.org), a mailbox that this project has not written, and reads it back. CI runs it. Without the variable it is skipped:

```sh
docker run --rm -d -p 1025:1025 -p 8025:8025 axllent/mailpit:v1.27
EXCUBITOR_TEST_MAILPIT_HOST=localhost go test -run Mailbox ./internal/notify/email
```

### Fake notifier and two-replica helper (EXC-118)

- `internal/notify/notifytest` is the fake notifier. It records every send, and can fail or hang on request. Tests of escalation and of the outbox assert on that record. Its function `Contract` is the test suite that every channel has to pass; see [notification channels](notification-channels.md).
- `apptest.New(t, 2)` in `internal/app/apptest` starts two replicas inside one test. Each has its own connections and its own fake notifier; they share one database and one fake clock. `Tick` lets time pass and waits until every loop is at rest. A replica runs the roles `engine` and `notifier`; `Replica.Alert` stores an event through its `ingest` role, `Cluster.Alert` without one. The helper is the base for the duplicate and loss tests: at alpha, 1,000 events with one fingerprint through two replicas create 1 alert group and 1 page; at beta, quality gate 4.
- `alpha_test.go` is the two-replica suite of the alpha (EXC-197): 1,000 events with one fingerprint, sent through both replicas at the same time, are 1 alert group, 1 page and a counter of 1,000; after a kill during an escalation the next step comes on time; after a kill during a send the page arrives within 90 seconds. `Replica.Kill` cuts the replica off from the database, so its last result is lost as with SIGKILL. A test of the program itself uses the real signal (`TestAnAcceptedAlertSurvivesAKill`).
- `escalation_test.go` runs whole escalations with the injected clock (EXC-385): a policy of three steps of 5 minutes takes about 3 seconds of real time, and fails after 10. After a stop or a crash of every replica, a new one goes on with the next step at its time.
- Three sample tests run in CI: 200 alerts are sent once each, a second replica takes over after the lease of a hanging one, and a stopped replica leaves the work to the other.
- `apptest.NewConnected` chooses the connection. With hints, a test shows that alerts are sent while the fake clock stands still. Through PgBouncer, 200 alerts are again sent once each; `EXCUBITOR_TEST_PGBOUNCER_URL` names the PgBouncer, and without it this test is skipped.
- The vertical slice from webhook to Telegram (EXC-113) has an automated test that uses the fake Telegram.

### End-to-end smoke test (EXC-268)

`make smoke` builds the image for users and installs it like a user: `excubitor init`, then `docker compose up`. It adds a real Alertmanager and the fake Telegram, tests the installation from the outside and deletes it. It runs on every pull request as the check "End-to-end smoke test", which fails after 5 minutes. Docker picks free ports, and the project has a name of its own, so it can run beside another installation and the development environment.

`test/smoke/smoke_test.go` goes through these steps:

1. **Setup.** The first admin signs in and makes an API token. With this token and the generated client only, the test creates a user, a team, a shared channel, a service, a schedule, an override, an escalation policy and an integration. Both people link their Telegram accounts.
2. **Page.** Alertmanager gets an alert. The person on call has the message in under 10 seconds, or the test fails.
3. **Ack.** A press on the button is answered, the message shows who has acknowledged, and nobody else is paged.
4. **Escalation.** Nobody acknowledges a second alert. The second step pages the next person after its wait. One minute is the shortest wait, so the test spends most of its time here.
5. **Resolve.** Alertmanager resolves the second alert, and a press resolves the first one. The messages say so and lose their buttons, and the team hears of the resolve by the source.

The 10 seconds start when Alertmanager gets the alert. It is set to send at once, because its own grouping is not a part of Excubitor. Only this test and the ones that start the same installation wait for real time to pass: how the parts work together is what it proves, and layer 1 proves the timing.

To look around in the installation, run `test/smoke/smoke.sh up`, then `test`, then `down`.

### Reliability tests

`cmd/excubitor/reliability_test.go` starts the server as real processes on one database, and compares two histories: the alerts that got a 202, and the messages that the fake Telegram accepted. An alert with a 202 and no message is lost. A notification is what the seven parts of the key in [ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md) name; more messages than notifications are duplicates.

| Test | What it proves | Every pull request | Every night |
| --- | --- | --- | --- |
| `TestTwoProcessesSendEachPageOnce` (EXC-388, gate 4) | Two processes with all roles each get every alert, and each alert is one message | 1 round with 100 alerts | 100 rounds with 1,000 alerts |
| `TestAFrozenProcess` (EXC-389) | A process stops (`SIGSTOP`) while it reads the chat, creates a page or is about to send one. Another process goes on in less than 10 seconds, and nobody gets a message twice when the first one wakes up | 1 round | 20 rounds |
| `TestKilledProcessesLoseNothing` (EXC-390, gate 9) | Two processes for each role take 50 alerts a second for 20 seconds, and one of each role gets `kill -9` at a random moment. No alert with a 202 is lost. A message arrives twice only if the killed process was sending it | Not at all: it takes a minute and eight processes | 20 rounds |

[reliability.yml](../.github/workflows/reliability.yml) runs the rounds at night and on request. A pull request that changes the tests runs five rounds. The summary of the run has the figures.

One message is an exception to the 10 seconds: the one that the frozen process had claimed. It waits for the 20 seconds of its lease, because nobody can know whether it was sent. All other messages go on.

After a `kill -9` some messages do arrive twice, as ADR-0006 says: those that a process had sent, or was sending, without having written it down. The test follows each one, and the summary of the run gives the number next to the messages that were in flight.

At night both tests, and the two-replica suite `internal/app/apptest`, run a second time through PgBouncer in transaction mode, with the settings that [running](running.md) asks for.

To run some rounds yourself, with a database that allows 400 connections:

```sh
EXCUBITOR_TEST_ROUNDS=3 go test -count=1 -run TestTwoProcesses ./cmd/excubitor
```

### Two replicas (EXC-410)

`make replicas` installs the server the same way, but starts it twice: [replicas.yaml](../test/smoke/replicas.yaml) is all that it changes in the Compose file of an installation: a second server, and a proxy in front of both. Both servers have all roles, one database and the fake Telegram. It runs on every pull request as the check "Two replicas".

`test/smoke/replicas_test.go` sends 1,000 alerts, each to both servers at the same moment, as a pair of monitoring servers does. The 2,000 events have to become 1,000 groups of 2 events and exactly 1,000 messages: one for each alert, in its own chat. The test counts at the fake Telegram when the database has no event and no message left to work on. It also checks that both servers have sent some of the messages. The alerts go to 100 chats, because Telegram takes only about one message a second for a chat.

Then the test restarts one server after the other (EXC-412), while 200 requests a second go through a [Caddy proxy](running.md#restart-without-a-gap) and the fake Telegram is slow. No request may fail, each server has to stop by itself within 25 seconds with exit code 0, and in the end each alert is one message. This proves an orderly stop only; a crash has tests of its own.

`SUITE=replicas test/smoke/smoke.sh up` starts this installation to look around.

### Failover (EXC-416)

`make ha` starts the reference deployment of [ha.md](ha.md): two servers, PostgreSQL with a synchronous standby, and automatic failover. `test/smoke/ha_test.go` sends 20 alerts a second and repeats each one until it gets a 202. Meanwhile it kills all containers of the machine with the primary, and then, after the repair, cuts the new primary off from the other machines while the servers still reach it. Each time the interruption has to stay under 2 minutes, and every alert with a 202 has to arrive. Up to 20 messages may arrive twice, because each server sends ten at once.

[ha.yml](../.github/workflows/ha.yml) runs it every night, on request, and in a pull request that changes the deployment or the connection to the database.

### Fault injection (EXC-391)

`make faults` starts two servers like the test of two replicas, and puts a link that can be made slow between them and PostgreSQL. `test/smoke/faults_test.go` sends 10 alerts a second and repeats each one until it gets a 202. Six times something fails for 20 seconds:

| Fault | Longest time without a 202 | Every page arrives after the fault within | Messages that may come twice |
| --- | --- | --- | --- |
| PostgreSQL is killed | the fault and 25 s | 90 s | 20: each server sends ten at once |
| Each answer of PostgreSQL takes 500 ms longer | 10 s | 30 s | None |
| The disk of PostgreSQL is full | the fault and 25 s | 90 s | 20 |
| Telegram answers 500, answers 429, or does not answer | 5 s | 60 s | None |

No alert with a 202 may be lost in any of them. The test also checks that somebody noticed each fault. [ha.yml](../.github/workflows/ha.yml) runs it every night. The limits are proposals: in six runs on a laptop on 2026-12-26 it took at most 37 s until the next 202 and 17 s until the last page, and at most two messages in a run came twice.

At the end PostgreSQL is down for longer. The source has to get a 503 with `Retry-After: 5`, the break-glass chat the message "Paging is down" within 90 seconds, and "Paging works again" when PostgreSQL is back (AC-N13-01 and 02).

### Network test (EXC-333)

`make network-test` proves that the server sends no telemetry and reaches for nothing that nobody has configured (requirement N22). `tools/network/test.sh` runs the program in a network of its own that leads nowhere, and `strace` lists every address that the program tries to reach. So an attempt counts even if it fails, and so does a question to a name server.

1. `version`, `migrate`, `admin create`, and a server with the roles `ingest` and `api` without any provider reach for no address.
2. A complete server that has the address of the fake Telegram pages through it, and reaches for no other address.
3. A server with the default address of Telegram is a check of the test itself: its attempt has to be found.

The check "No telemetry" runs step 2 for a minute on every pull request and for ten minutes every night. The test needs Linux and root, and uses the PostgreSQL of the machine through its socket.

## Fuzzing

A fuzz target gets inputs that a machine makes up, and checks what must be true for any input. Whoever has a token can send any payload, so each format has a target (EXC-392). Users write expressions, so these have targets too, and so do the checks of signatures (EXC-393).

| Target | What must be true |
| --- | --- |
| `FuzzGeneric`, `FuzzAlertmanager`, `FuzzGrafana` in `internal/expr` | The preset makes an alert that the database and the channels accept, or gives a reason. Nothing panics, the same payload gives the same alert, and the memory stays below 8 MiB plus 1,000 bytes for each byte of the payload |
| `FuzzExpression`, `FuzzCondition` in `internal/expr` | A text that somebody saves as a mapping or as a routing rule works, or gives a mistake with a place. It never runs longer than the time limit of [ADR-0016](adr/0016-expression-language-and-sandbox.md), plus half a second for its last step |
| `FuzzWork` in `internal/expr` | The same for expressions that are correct and have much to do. A random text seldom is, so this target builds them out of parts and gives them large payloads |
| `FuzzTooDeep` in `internal/app/ingest` | The check of the nesting depth agrees with a JSON parser |
| `FuzzReadRequest` in `internal/notify/slack`, `FuzzSigned` in `internal/platform/secret` | Only the right signature is accepted: for the same content, and from Slack only in its first 5 minutes |
| `FuzzRead` in `internal/configfile` | A configuration file gives a result, or mistakes that have a place |

- **Every test run** tries the inputs that are saved in `testdata/fuzz`, next to the target. This is quality gate 2 on a pull request.
- **Every night** [fuzz.yml](../.github/workflows/fuzz.yml) fuzzes each target for an hour. It finds the targets by itself, so a new one needs only a function with a name that no other has. It keeps what it learned for the next night, and fails when a process uses more than 2 GiB of memory.
- **A failure opens an issue** with the input and the command that repeats it, or adds a comment to the open issue of that target. The input goes into `testdata/fuzz` together with the fix.

`make fuzz FUZZ=FuzzGrafana FUZZTIME=30s` fuzzes one target. Go stops at the first failure and writes the input to `testdata/fuzz`.

## Property tests for schedules

"Returns the right person for 90 days" cannot be checked by a handful of examples, so the schedule calculator is tested against an independent oracle (implementation-analysis.md, section 6.4).

| Part | Task | What it is |
| --- | --- | --- |
| Property test library | EXC-127 | None. [rapid](https://github.com/flyingmutant/rapid) v1.3.0 was evaluated on 2026-12-24: it is maintained (last push 2026-09-04) and does what is needed, but its license is MPL-2.0, which the [dependency policy](dependencies.md) allows for River only. The part of it that schedules need, repeatable random values and shrinking, is about 150 lines on `math/rand/v2` |
| Random schedule generator | EXC-127 | `internal/schedule/scheduletest`. Schedules with layers, rotations, time zones and overrides, mostly around a clock change. A test checks that the difficult cases really occur, such as a handover in a skipped hour |
| Minute-by-minute oracle | EXC-128 | `scheduletest.Walk`, a naive reference calculator that walks every minute. It is slow and simple on purpose, and shares no code with the real calculator |
| Regression cases | EXC-128 | 6 sample schedules in `internal/schedule/scheduletest/testdata`. The expected shifts were written by hand before the oracle ran on them. `scheduletest.CheckTables` compares a calculator with these and with the tables of [ADR-0013](adr/0013-on-call-schedule-algorithm-and-shift-log.md) and the [DST specification](specs/schedule-dst.md), which it reads from the documents |
| DST semantics | EXC-129 | Local time with an IANA time zone; a nonexistent time moves to the next valid instant; a repeated time takes the first occurrence |

`scheduletest.Check` runs a property on random cases and prints the smallest failing one with its seed. The seeds are the same on every run, so that a pull request does not fail by chance; `EXCUBITOR_SCHEDULE_SEED` moves them.

The first property is: for a generated schedule and any instant, the calculator and the oracle name the same person. Every run compares them on 300 cases. Every night the workflow [schedules.yml](../.github/workflows/schedules.yml) does so for 1,000 other schedules over 90 days each, and also on every pull request that touches the calculator (EXC-382). `make schedule-oracle` runs the same, and `make schedule-oracle SCHEDULE_SEED=<seed>` repeats a night. Five more need no oracle, so every run checks each of them on 10,000 cases (`properties_test.go`, EXC-381):

| # | Invariant |
| --- | --- |
| 1 | At most one person is on call at a time |
| 2 | An override always wins over the layers, and has no effect outside of its time |
| 3 | The highest layer that is in force decides. Nobody is on call only if no layer is in force |
| 4 | The participants of a rotation take turns in their order and without a break, and change when the clock on the wall reaches the time of the handover |
| 5 | Who is on call does not depend on the time that somebody asks for, up to 11 years ahead |

A case that a property has failed for goes to `testdata/cases` in `scheduletest`, as `Check` prints it. Every property then runs on it first. The cases that are there find mistakes that were made on purpose, and one that the calculator really had.

Property tests are also planned for routing and dedup (implementation-analysis.md, section 6.4). The 47 hand-written cases of EXC-179 are the worked examples of the [DST specification](specs/schedule-dst.md). They do not replace the property tests.

## Importer tests

An import must keep who is on call ([rules](specs/import.md#schedules)). Two calculations check that, and neither shares code with the importers:

- `internal/importertest` says who is on call by the imported schedules, with the calculator of this project, and by the model of the source, in the slowest and plainest way. The common part of the importers is compared on random schedules.
- `TestThirtyDays` of each importer compares a whole file with what the source says, at every half hour for 30 days. `TestNothingIsSkippedSilently` counts the objects of the file: each is imported or in the report.

The fixtures were made by hand. The README next to them says how, and what a fixture from a real team needs before it is added.
## Security tests

These tests are the security suite of the beta (EXC-435). They are ordinary tests, so CI runs them on every pull request.

| What is proven | Test | Package |
| --- | --- | --- |
| Every operation of the API refuses callers without credentials, with an unknown or ended token, with a read-only token, and with the role `user`, as the permission in the spec says. Nothing changes in the database | `TestEveryRoleAndScopeOnEveryOperation` | `internal/httpapi` |
| An operation without a permission turns CI red | `TestThePermissionsAreThoseOfTheSpec` | `internal/httpapi` |
| No operation reads, changes or reveals an object of another organization | `TestTwoOrganizations` | `internal/httpapi` |
| A user cannot reach the personal objects of another user | `TestPersonalObjectsOfAnotherUser` | `internal/httpapi` |
| No answer shows a user the contact data of somebody else. There are no phone numbers yet; the test covers every type of contact method | `TestContactDataStaysWithItsOwner` | `internal/httpapi` |
| Scope, end and revocation of API tokens, to the microsecond | `TestTheScopeAndTheEndOfAToken`, `TestAnAPITokenFromCreationToRevocation` | `internal/httpapi` |
| No secret is in a log or stored as plain text | `TestNoSecretIsStoredOrLogged` | `cmd/excubitor` |
| Only Telegram reaches the Telegram webhook | `TestOnlyTelegramReachesTheWebhook` | `internal/chat` |
| Only Slack reaches the Slack endpoint: a request without a signature, with a wrong one, or with one older than 5 minutes changes nothing | `TestOnlySlackReachesTheEndpoint` | `internal/chat` |

The first tests walk through every operation of `api/openapi.yaml`. A new operation needs an entry in `examples` in `internal/httpapi/operations_test.go`, and is then part of all of them.

## Flaky test policy

The sources fix one point: quality gate 1 allows no quarantined test in a core package. EXC-380 confirmed the rest of this section.

A flaky test is a test that passes and fails on the same commit. It is treated as a bug in the test or in the product, not as noise.

The **core packages** are `internal/schedule`, `internal/escalation`, `internal/app/ingest` and `internal/notify`, without their subpackages. Gates 1 and 3 use the same list.

1. **No automatic retry.** CI does not rerun a failed test to get a green result. A manual rerun is allowed once, and the person who reruns opens an issue with the seed and the log.
2. **Find the cause first.** A flaky test in a paging system often points at a real race. The first step is to reproduce it with the printed seed.
3. **Core packages: fix or revert.** In a core package a flaky test is never quarantined. Either the cause is fixed or the change that introduced it is reverted.
4. **Other packages: quarantine with a deadline.** Outside the core packages a flaky test may be skipped for at most 14 calendar days, one release train. The first statement of the test says until when, and links to the issue: `t.Skip("quarantined until 2027-01-15: https://github.com/sonphfs/excubitorhq/issues/123")`. After that day the test is fixed or deleted with a written reason.
5. **Quarantined tests are visible.** CI prints the list. It fails if a quarantine is over, or if the test is in a core package.
6. **No sleeps.** A test that waits for real time is rejected in review; the fake clock or an explicit signal is used instead. The exceptions are tests of the running program: the [end-to-end smoke test](#end-to-end-smoke-test-exc-268) and the scheduled tests of layer 5.
7. **Scheduled runs are not exempt.** A red nightly run is looked at the next working day. "It passed the night after" closes nothing: a repeated test such as gate 4 exists to find what fails once in a hundred runs.

## New features come with tests

A change is not complete without the test that proves it. The rule applies to maintainers and outside contributors alike.

| Change | What it must bring |
| --- | --- |
| New behavior or a changed behavior | A test at the lowest layer that can prove it, which fails without the change |
| Bug fix | A regression test that reproduces the bug |
| Alert source preset | One CEL file and one golden test built from an anonymized payload |
| New notifier | Passes the shared contract test suite for notifiers |
| Compatibility endpoint outside the OpenAPI spec | A golden test (D25) |
| Migration | Runs cleanly on an empty PostgreSQL 16 and 19 (EXC-111); from the alpha release candidate, the minimal upgrade test (EXC-271) |
| New metric | Listed in [observability.md](observability.md); the registry test passes (EXC-102) |
| A published figure | The command that reproduces it |
| Anything that meets an acceptance criterion | The ID of the criterion in the comment of its test, see below |

Further rules:

- Coverage is reported per package (EXC-063). The threshold for the core packages, at least 90% and not below the main branch, is quality gate 3 and is enforced by the `test` check (EXC-396). A package counts only what its own tests cover without a database. No global threshold is set.
- Test names, test data and fixtures are in English and contain no real personal data. Migration fixtures pass an anonymization check before they are committed (EXC-052, EXC-053).
- A pull request that only changes documents needs no test, but must keep the link check green once it exists (EXC-076).
- The reviewer checks that the test would fail without the change. The pull request description says how to verify it, in the "How to verify" section.

### From a requirement to its tests (EXC-394)

A test names what it proves in its comment: `AC-A1-04`, `AC-N11-01, 02 and 06` or `AC-A1-04 to AC-A1-06` for the [acceptance criteria](specs/acceptance-criteria.md). A requirement without such criteria is named as in the [MoSCoW table](implementation-analysis.md#moscow-by-release): `Requirement A3 (grouping)`.

`python3 tools/check/trace.py` prints the table from requirements and criteria to tests. The check "Lint" shows the same table in the summary of its run, and warns when a Must requirement of the current milestone, or of an earlier one, has no test at all. The warning does not block, because the feature may not exist yet. A test that names something no document has is an error.

The table is as good as the comments: it shows that somebody has claimed a test for a criterion, not that the test is complete. The reviewer checks that.

## The 13 quality gates

QA defined 13 gates (implementation-analysis.md, section 6.4). A release passes a gate or it does not ship:

- **Beta (v0.3.0, milestone M1b)** must pass gates 1 to 6.
- **v0.4.0 (milestone M1c)** must pass all 13.

| # | Gate | Passes when | Needed for |
| --- | --- | --- | --- |
| 1 | Tests | Every unit, property and integration test is green on PostgreSQL 16 and 19 with the race detector, and no test of a core package is quarantined | Beta, v0.4.0 |
| 2 | Fuzz regression | The saved corpus is green, and none of the last 7 nightly fuzz runs found a new crash | Beta, v0.4.0 |
| 3 | Core package coverage | Each core package has at least 90% of its statements covered, and no less than on `main` and in the previous release | Beta, v0.4.0 |
| 4 | Two replicas | 100 consecutive runs of 1,000 alert groups with 0 duplicates and 0 losses, counted at the fake channel by the 7-part key of [ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md) | Beta, v0.4.0 |
| 5 | Migration fixtures | Every fixture of another product imports without error, and 30 days of its schedule match the source by 100% | Beta, v0.4.0 |
| 6 | Upgrade | An upgrade from the previous release with sample data succeeds, and two replicas that start together do not corrupt the migration | Beta, v0.4.0 |
| 7 | PostgreSQL and PgBouncer | The suite is green on PostgreSQL 16, 17, 18 and 19, and through PgBouncer in transaction mode | v0.4.0 |
| 8 | Load | On the reference machine: 500 alerts per second for 10 minutes with an ingest p99 under 200 ms and 0 events lost; at 50 alerts per second a p99 from alert to notification under 10 seconds | v0.4.0 |
| 9 | Chaos | 20 rounds of `kill -9` and 20 rounds of a lost database connection: 0 lost, and no more duplicates than requests in flight | v0.4.0 |
| 10 | Soak | 72 hours without a monotonic growth of memory | v0.4.0 |
| 11 | Chat | The parity suite of Slack and Telegram is green, and the smoke test against the real providers was green in the last 7 days | v0.4.0 |
| 12 | Vulnerabilities | No known unresolved vulnerability of high severity or above | v0.4.0 |
| 13 | Published results | The benchmark report and the results of all gates are published with the release notes | v0.4.0 |

Gates 8 to 10 are design targets until measured. If the job with 1 vCPU and 512 MB fails at M1c, the published figure is corrected in the same pull request.

### How each gate is measured

| # | Measured by | Tasks | State on 2026-12-26 |
| --- | --- | --- | --- |
| 1 | [postgres.yml](../.github/workflows/postgres.yml), on every pull request and on `main` | EXC-063, EXC-380 | Runs |
| 2 | [fuzz.yml](../.github/workflows/fuzz.yml), every night; the saved inputs on every pull request ([Fuzzing](#fuzzing)) | EXC-392, EXC-393 | Runs for the webhook formats |
| 3 | `make coverage` in [ci.yml](../.github/workflows/ci.yml), on every pull request and on `main`; for a release also against the tag of the previous one | EXC-396 | Runs |
| 4 | [reliability.yml](../.github/workflows/reliability.yml), nightly | EXC-388 | Runs. Smaller tests run on every pull request |
| 5 | [Importer tests](#importer-tests) in the check `Test`, on every pull request and on `main` | EXC-345 | Runs for Opsgenie and Grafana OnCall, on made-up fixtures. The intended differences are in the report of an import ([points 6 and 7](specs/import-grafana-oncall.md#the-model)) |
| 6 | Upgrade test, on every pull request with a migration | EXC-271, EXC-411 | Waits for the first release |
| 7 | [postgres.yml](../.github/workflows/postgres.yml) and, for PgBouncer, [reliability.yml](../.github/workflows/reliability.yml), nightly | EXC-065, EXC-389 | Runs. Through PgBouncer run the suites with several replicas |
| 8 | Benchmark on the reference machine | EXC-432, EXC-521, EXC-526 | No test yet |
| 9 | [reliability.yml](../.github/workflows/reliability.yml), nightly | EXC-390, EXC-524 | `kill -9` runs. Nothing cuts the database yet |
| 10 | Soak test per release candidate | EXC-523 | No test yet |
| 11 | Parity suite in CI; weekly smoke test | EXC-321, EXC-397, EXC-488 | No test yet |
| 12 | [security-scan.yml](../.github/workflows/security-scan.yml), on every pull request, on `main` and daily | EXC-067 | Runs |
| 13 | Gate report attached to the release | EXC-395, EXC-526, EXC-564 | `tools/release/gates.py` writes it for gates 1 to 6. No release yet |

### Rules for a gate result

1. **A result belongs to a commit.** The gates of a release are read from runs on the commit of its release candidate. A green run of another commit is no evidence.
2. **There are three results: passed, failed, not run.** "Not run" is never counted as passed. The report names it, with the reason.
3. **No partial pass.** 99 good runs out of 100 fail gate 4. The run starts again at zero after the fix.
4. **A gate is not lowered to make it pass.** A changed threshold is a pull request of its own with a reason, before the release candidate and not after it has failed.
5. **Every result links to its evidence:** the CI run, or the command, the machine and the date.
6. **One command writes the report** of gates 1 to 6 and of the smoke test with real providers (EXC-395). It goes into the release.

```sh
gh workflow run reliability.yml --ref v0.3.0-rc.1   # gate 4, half an hour
python3 tools/release/gates.py v0.3.0-rc.1 > quality-note.md
gh release upload v0.3.0 quality-note.md
```

The script reads the checks of that commit from GitHub and puts the results, each with a link to its run, into the template [quality-note.md](quality-note.md). A person answers the questions in it before the upload. When a check has failed on the same commit before it passed, the report links to that failure too. The exit code is 1 as long as a gate has not passed.

Beta also has exit criteria in [ROADMAP.md](../ROADMAP.md) that are parts of later gates: the chaos rounds with `kill -9`, the ChatOps parity suite, the weekly smoke test and "no known vulnerability of high severity or above". They are checked at beta, but the full gates 9, 11 and 12 count from v0.4.0.

## Open points

- **Required checks.** The ruleset of `main` does not require the two PostgreSQL checks, although gate 1 rests on them. Proposed: add them. Only the project owner changes the ruleset.
- **Core package list.** The list is the one of EXC-396, read as import paths. Proposed: `internal/routing` joins it when that package exists, because it also decides who is paged.
- **Previous release in gate 3.** Nothing is released yet, so CI compares with `main` only. As `main` never goes down, it is never below the previous release.
