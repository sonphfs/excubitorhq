# Acceptance criteria for A1, B1, B6, B9 and F1

**Status: Proposed; needs approval by the project owner.** Written on 2026-12-24 to prepare backlog task EXC-042 (milestone M0). The project is in the design stage and has no code, so no criterion below has been run.

[implementation-analysis.md](../implementation-analysis.md) section 3 states that fifteen original requirements had no acceptance criteria, "including five in phase 1 (A1, B1, B6, B9, F1); writing them is an M0 task". [requirements-and-differentiators.md](../../requirements-and-differentiators.md) ("Clarified requirements") gives criteria for 27 other requirements and none for these five. This page fills the gap.

## How to read this page

For each requirement the page gives:

1. The requirement text, quoted from [system-analysis.md](../../system-analysis.md): the row of the requirement table ("Functional requirements") and the row of the description table ("Detailed feature descriptions").
2. One settled interpretation. Where two sources disagree, both are quoted and the page says which one it follows.
3. Numbered criteria in Given/When/Then form. Each can be checked by an automated test.

Columns of the criteria tables:

| Column | Meaning |
| --- | --- |
| ID | `AC-<requirement>-<number>`. The ID is stable; a test name or a pull request can refer to it |
| Release | The first release at which the criterion must pass, following the MoSCoW table in implementation-analysis.md section 3 |
| Given, When, Then | The starting state, the action and the result a test asserts |
| Source | The file and heading, or the backlog task, that the criterion comes from. "Proposed" marks a detail that the sources do not decide; it needs the owner's approval with this page |
| Task | The backlog task that implements the behavior, then the task that tests it when the backlog names one. "None" means the backlog has no task; see [Gaps in the backlog](#gaps-in-the-backlog) |

Rules for every criterion:

- Time limits such as "within 5 seconds" are design targets copied from the sources. None is a measurement.
- Tests use the fake clock, the fake Telegram, the fake SMTP server and the fake Slack of the test framework (EXC-116, EXC-126, EXC-217, EXC-319), unless the criterion says "real".
- EXC-394 (M1b) builds the traceability matrix from these IDs to test names.

## A1 Receive alerts over webhook

### Requirement text

| Where | Text |
| --- | --- |
| system-analysis.md, "Functional requirements", A. Signals | "Receive alerts over webhook: generic, Alertmanager, Grafana" |
| system-analysis.md, "Detailed feature descriptions", A. Signals | "Each integration has its own webhook URL with a token. The source sends alerts there, and the system writes them to the database before returning 202, so no alert is lost if the process crashes. Alertmanager, Grafana, and generic formats are built in." |

Release: Must at M1a (implementation-analysis.md, section 3).

### Settled interpretation

- An integration is one alert source of one type: generic, Alertmanager or Grafana. Each integration has its own token.
- The `ingest` role authenticates the request, applies the limits and stores the raw payload in `alert_event`. It answers 202 only after the commit. It does not map the payload; mapping is A2 and runs in the `engine` role ([ADR-0032](../adr/0032-alert-source-integration-model.md)).
- A payload that cannot be parsed or mapped is still stored and visible. The request does not return a 5xx.
- The token is accepted in a header. The URL form is kept for sources that cannot set a header.
- "No alert is lost" is a conditional commitment; see the table below.
- Rate limits and quotas belong to N15, and the 503 behavior to N13. A1 only requires that 202 is never returned without a committed event.

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| Scope of "no alert is lost" | system-analysis.md, A1: "so no alert is lost if the process crashes" | implementation-analysis.md, D8: "A conditional commitment: nothing is lost as long as PostgreSQL does not lose committed data. [...] Ingest never returns 202 before commit" | Source B. The criteria test a process crash, not a loss of committed data in PostgreSQL |
| Where the token travels | system-analysis.md, A1: "its own webhook URL with a token" | implementation-analysis.md, D16: "accepted in a header, with the URL form kept for sources that cannot set headers" | Source B (EXC-153) |

### Criteria

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-A1-01 | M1a | An integration of each type (generic, Alertmanager, Grafana) with a valid token | A recorded real payload of that type is sent with POST to the integration's endpoint | The response is 202, and `alert_event` holds exactly one new row with the unchanged raw payload and the ID of that integration | EXC-151; threat-model.md, "Public alert ingest endpoint" | EXC-151; tested in EXC-386 |
| AC-A1-02 | M1a | A running `ingest` process and a test that can stop it with `kill -9` | The process is killed immediately after a request receives 202 | After a restart the event is in `alert_event` and its notification is still sent | EXC-152; EXC-113; implementation-analysis.md, D8 | EXC-152; tested in EXC-386 |
| AC-A1-03 | M1a | A hook in the test that delays the database commit | A request is sent while the commit has not finished | No 202 is observed before the commit completes | EXC-152 ("202 is never returned before the commit") | EXC-152 |
| AC-A1-04 | M1a | An integration and a token that does not belong to it | A payload is sent with that token | The response is 401 | EXC-151 | EXC-151 |
| AC-A1-05 | M1a | An integration with a valid token | A body that is not valid JSON, or valid JSON that the preset cannot map, is sent | The response is not 5xx; the payload is stored and can be read back through the API | EXC-151; EXC-155; requirements-and-differentiators.md, A2 | EXC-151, EXC-155; tested in EXC-386 |
| AC-A1-06 | M1a | An integration with a valid token | The same payload is sent once with the token in a header and once with the token in the URL | Both requests return 202 and create one `alert_event` row each | EXC-153; implementation-analysis.md, D16 | EXC-153 |
| AC-A1-07 | M1a | The test suite has sent alerts with a known token | The application logs and a database dump are searched for the raw token | The raw token appears in neither | EXC-153; EXC-229 | EXC-153, EXC-229 |
| AC-A1-08 | M1a | A token rotated with an overlap period | A payload is sent with the old token during the overlap, and again after it | 202 during the overlap; 401 after it | EXC-153 | EXC-153 |
| AC-A1-09 | M1a | An integration token | It is used to call any operation of the configuration API | The call is refused and changes nothing | EXC-226; [ADR-0030](../adr/0030-authentication-in-first-releases.md) | EXC-226, EXC-229 |
| AC-A1-10 | M1a | The OpenAPI spec of the release | The spec is searched for the three ingest endpoints | All three are described in the spec | EXC-151 | EXC-151 |
| AC-A1-11 | M1a | The default body limit of 1 MiB | A body larger than the limit is sent | The response is 413 and nothing is written to `alert_event` | EXC-154 | EXC-154 |
| AC-A1-12 | M1b | PostgreSQL is stopped | A payload is sent | The response is 503 with `Retry-After: 5`; no request receives 202 without its event in the database | EXC-356; EXC-524 | EXC-356; tested in EXC-391, EXC-524 |
| AC-A1-13 | M1b | Fuzz targets for the generic, Alertmanager and Grafana parsers | Each target runs for 1 hour | No crash, and memory stays bounded | EXC-392 | EXC-392 |

## B1 Service catalog

### Requirement text

| Where | Text |
| --- | --- |
| system-analysis.md, "Functional requirements", B. Dispatch | "Service catalog: services, teams, owners, tiers" |
| system-analysis.md, "Detailed feature descriptions", B. Dispatch | "The service catalog records the owning team, tier, default escalation policy, and runbook. Every alert and incident is tied to a service, so it is always clear who is responsible." |

Release: "B1 (minimal)" is a Must at M1a and "B1" is a Must at M1b (implementation-analysis.md, section 3).

### Settled interpretation

The sources name the two levels but not their content. The only task that names services is EXC-176: "A complete team with a service can be created through the API. Team roles, time zones and `contact_method` exist." No M1b task names B1. The split below is therefore **Proposed**.

- **B1 (minimal), M1a.** A service has a name and exactly one owning team. An integration belongs to exactly one service, as in the entity diagram of system-analysis.md ("Core data model"). Every alert group is therefore tied to a service and, through it, to a team. Teams, users, team roles, time zones and `contact_method` exist. The catalog is managed through the API and through `apply`.
- **B1, M1b.** A service also carries a tier, a runbook link and a default escalation policy.
- **Not part of B1.** Pinning the runbook in an incident channel is C4 (M2). Tying an incident to a service is C1 (M2). The rule that a person outside a team cannot edit that team's objects is F5 with 4 roles (M3). The web screens are part of the configuration web UI (M1c, EXC-453).
- The "owner" of a service is its owning team. A named person as owner is not in the description table and is not added.

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| Which object carries the route at M1a | system-analysis.md, B1: the catalog records the "default escalation policy" of a service | backlog.md, EXC-193: "Each integration points to one escalation policy. Every alert has a route." | Source B at M1a. The service's default policy is a field from M1b; how routing uses it is an open point |
| Whether every incident is tied to a service at M1 | system-analysis.md, B1: "Every alert and incident is tied to a service" | implementation-analysis.md, section 3: incidents (C1 to C3) are a Must at M2 | Source B. At M1 the criterion covers alert groups only |

### Criteria

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-B1-01 | M1a | An authenticated admin and an empty organization | Through the API the admin creates users with time zones, a team with those users and their team roles, and a service owned by the team | Every object is stored and is read back unchanged through the API | EXC-176 | EXC-176 |
| AC-B1-02 | M1a | An existing team | A service is created with no owning team, or with a team ID that does not exist | The request is refused with a validation error and no service is created | Proposed; derived from system-analysis.md, B1 ("it is always clear who is responsible") and "Core data model" | EXC-176 |
| AC-B1-03 | M1a | A service S and an integration that belongs to S | An alert arrives on the integration and creates an alert group | The alert group refers to S, and the API returns the owning team of S for that group | Proposed; derived from system-analysis.md, B1 and "Core data model" | EXC-176, EXC-158 |
| AC-B1-04 | M1a | A service S | An integration is created with no service | The request is refused with a validation error | Proposed; derived from system-analysis.md, "Core data model" (a service "receives from" its integrations) | EXC-176 |
| AC-B1-05 | M1a | Two services with the same name in one organization | The second one is created | The request is refused as a conflict | Proposed; EXC-176 requires `organization_id` in every unique key but does not name the key of a service | EXC-176 |
| AC-B1-06 | M1a | A YAML file that declares a team, its users and a service | `apply` runs twice with the same file | The first run creates the objects; the second run changes nothing | EXC-241; EXC-242. Proposed: EXC-242 lists "1 team, 1 schedule, 1 policy, Alertmanager" and does not name the service | EXC-241, EXC-242 |
| AC-B1-07 | M1a | A user with a phone number as `contact_method` | Another user who is not an admin reads that user through the API | The phone number is not in the response | EXC-228; system-analysis.md, "Non-functional requirements", Privacy | EXC-228; tested in EXC-435 |
| AC-B1-08 | M1b | A service | The tier, the runbook link and the default escalation policy are set through the API and read back | The three values are returned unchanged; a default policy ID that does not exist is refused | Proposed; system-analysis.md, B1 | None |
| AC-B1-09 | M1c | The web UI and an authenticated admin | The admin creates a team, a service and an integration in the web UI and sends a test alert | The objects exist in the API and the test alert creates an alert group for that service | EXC-453 | EXC-453 |

## B6 Slack, Telegram and email channels

### Requirement text

| Where | Text |
| --- | --- |
| system-analysis.md, "Functional requirements", B. Dispatch | "Slack, Telegram, and email channels" |
| system-analysis.md, "Detailed feature descriptions", B. Dispatch | "Notifications go out through Slack, Telegram, and email, with ack, resolve, and snooze buttons right in the message. Telegram is supported on equal footing with Slack; most of the systems surveyed either send to Telegram one-way only or do not support it." |

Release: "B6 (Telegram, email)" is a Must at M1a and "B6 (Slack)" a Must at M1b. Parity between Slack and Telegram is N3, a Must from M1b (implementation-analysis.md, section 3).

### Settled interpretation

- A channel is an implementation of the `notify.Channel` interface that passes the shared contract test suite (EXC-194).
- Telegram and Slack are two-way: the message carries ack, resolve and snooze buttons, and the message is updated after the action. A button press counts only when the chat account is linked and permitted (N9).
- Email is one-way. It delivers the page and carries no button. This is **Proposed**: see the table below.
- Email does not count as a verified paging channel (EXC-178).
- "Equal footing" is checked from M1b by one parity suite that runs on both adapters (EXC-321), over the [actions of each release](chatops.md). At M1a there is one chat adapter and nothing to compare.
- Message content is built by per-channel functions; that is N17 and has its own criteria in [requirements-n8-n25.md](requirements-n8-n25.md).

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| Which channels the first release has | system-analysis.md, B6: "Slack, Telegram, and email" with priority P0 and original phase 1 | implementation-analysis.md, section 3: "Alpha has no Slack. N3 (Slack and Telegram parity) becomes an exit criterion from beta" | Source B |
| Whether email has action buttons | system-analysis.md, B6: "through Slack, Telegram, and email, with ack, resolve, and snooze buttons right in the message" | backlog.md, EXC-217: "Mail reaches a test mailbox. It passes the shared contract tests against a fake SMTP server. Temporary and permanent errors are classified." No task gives email an action. The signed ack link "in every notification" is N19, a Should at M1c (EXC-545) | Source B. Email is one-way until N19 ships |

### Criteria

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-B6-01 | M1a | A Compose installation with a real Alertmanager, a fake Telegram and a linked on-call person | Alertmanager sends one alert | The fake Telegram receives one message for that person in under 10 seconds | ROADMAP.md, "M1a Alpha"; EXC-268 | EXC-212; tested in EXC-268 |
| AC-B6-02 | M1a | A page sent to Telegram | The request recorded by the fake Telegram is inspected | The message has ack, resolve and snooze buttons, and each `callback_data` is an opaque 16-byte token | EXC-215; [ADR-0018](../adr/0018-chat-model-telegram-and-slack.md) | EXC-215; tested in EXC-320 |
| AC-B6-03 | M1a | A firing alert group with a pending escalation step and a linked, permitted user | The user presses ack | Pending steps are cancelled within 5 seconds, the group records that user as the person who acked, and the message is edited to show it | ROADMAP.md, "M1a Alpha"; EXC-215 | EXC-215; tested in EXC-320 |
| AC-B6-04 | M1a | A firing alert group and a Telegram user who is not linked | The user presses ack, resolve or snooze | The user gets a refusal and the state of the group does not change | ROADMAP.md, "M1a Alpha"; EXC-215 | EXC-215; tested in EXC-320 |
| AC-B6-05 | M1a | A firing alert group and a linked, permitted user | The user presses resolve | The group is resolved, the event log records the user and the time, and no further step runs | EXC-215; EXC-160; EXC-192 | EXC-215; tested in EXC-320 |
| AC-B6-06 | M1a | A firing alert group and a linked, permitted user | The user presses snooze and the fake clock passes the snooze time | No page is sent during the snooze, and the group returns to firing when it ends | EXC-192 ("A snooze returns to firing"); EXC-215 | EXC-192, EXC-215 |
| AC-B6-07 | M1a | A person whose page goes to email and a fake SMTP server | A page is sent | The fake SMTP server receives one mail for that person; a temporary SMTP error is retried and a permanent one is recorded as failed without retry | EXC-217; EXC-194. Proposed: no retry after a permanent error | EXC-217 |
| AC-B6-08 | M1a | A fake Telegram that answers 429 with `retry_after` | A page is sent to that chat | The adapter waits at least `retry_after` before the next attempt and the message is delivered once | EXC-212 | EXC-212 |
| AC-B6-09 | M1a | Two replicas that both run the Telegram consumer | A user presses ack once | The fake Telegram records no `getUpdates` conflict and the update is handled exactly once | EXC-213 | EXC-213 |
| AC-B6-10 | M1a | The Telegram adapter, the email adapter and the fake channel | The shared contract test suite runs against each | Every suite passes | EXC-194; EXC-212; EXC-217 | EXC-194 |
| AC-B6-11 | M1b | A Slack workspace on the fake Slack, a linked user and an unlinked user | Each presses ack on a page | The linked user's ack is recorded with the right person and the message is updated; the unlinked user gets a refusal and the state does not change | EXC-317 | EXC-317; tested in EXC-319 |
| AC-B6-12 | M1b | The Slack adapter in HTTP mode | A request arrives with a wrong signature, or with a timestamp older than 5 minutes | The request is rejected and no state changes | EXC-316 | EXC-316; tested in EXC-319 |
| AC-B6-13 | M1b | One list of cases: ack, resolve, snooze, override | The list runs against the Slack adapter and against the Telegram adapter | Every case passes on both; a case that exists on one adapter only turns CI red | EXC-321; system-analysis.md, N3 | EXC-321 |
| AC-B6-14 | M1b | A person with two channels and a fake first channel that returns 500 or 429, or hangs | A page is sent | The next channel receives the notification within 60 seconds and nothing is sent twice | EXC-359 | EXC-359; tested in EXC-487 |
| AC-B6-15 | M1b | A test Telegram bot and a test Slack workspace | The weekly workflow sends a message and acks it on each | Both runs pass. This criterion uses the real services | ROADMAP.md, "M1b Beta"; EXC-397 | EXC-397 |

## B9 Export on-call schedules as iCal

### Requirement text

| Where | Text |
| --- | --- |
| system-analysis.md, "Functional requirements", B. Dispatch | "Export on-call schedules as iCal" |
| system-analysis.md, "Detailed feature descriptions", B. Dispatch | "Each on-call schedule and each person has an iCal link that can be subscribed to from Google Calendar, Outlook, or Apple Calendar." |

Release: Should at M1c, and listed again as Should at M2 (implementation-analysis.md, section 3). The task is EXC-501, priority P1. B9 does not block M1c.

### Settled interpretation

- The export is a read-only feed in iCalendar format (RFC 5545) served over HTTP. There is one feed per schedule and one per person.
- Each feed has its own token. The token can be revoked, and revocation takes effect immediately (EXC-501; [threat-model.md](../threat-model.md), "Integration, heartbeat and iCal tokens").
- The feed shows the final schedule: the same answer as the "who is on call" API, with overrides applied. **Proposed.**
- The feed covers the next 90 days, the range for which EXC-178 requires the "who is on call" API to be right. **Proposed.**
- A feed contains the names and shifts of a schedule and nothing else. The threat model names this exposure and answers it with the per-feed token.
- "Can be subscribed to" is tested automatically as: the feed parses as valid iCalendar and its events equal the API's answer. A subscription from a real calendar service cannot run in CI; it is a manual check recorded once.

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| Which calendar clients are checked | system-analysis.md, B9: "Google Calendar, Outlook, or Apple Calendar" | backlog.md, EXC-501: "Google Calendar can subscribe and shows the right shifts." | Source B for the manual check. RFC 5545 validity is the automated stand-in for all three clients |
| Release | system-analysis.md, B9: priority P1, original phase 1 | implementation-analysis.md, section 3: B9 is a Should at M1c and at M2. ROADMAP.md, "Community work in parallel": iCal export opens to contributors after M1a | Source B. A community contribution may land earlier; the plan does not count on it |

### Criteria

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-B9-01 | M1c | A schedule with shifts in the next 90 days and its feed URL with a valid token | The feed is fetched with GET | The response is 200 with content type `text/calendar`, the body parses as valid iCalendar, and the set of events (person, start instant, end instant) equals the answer of the "who is on call" API for the same range | EXC-501; EXC-178. Proposed: the 90-day range | EXC-501 |
| AC-B9-02 | M1c | A person who has shifts in two schedules, and that person's feed URL | The feed is fetched | It contains every shift of that person from both schedules and no shift of anyone else | EXC-501 ("per schedule and per person") | EXC-501 |
| AC-B9-03 | M1c | A feed that has been fetched successfully | The feed's token is revoked and the feed is fetched again | The second request is refused with a 4xx status and returns no calendar data | EXC-501 ("Revocation takes effect immediately"); EXC-332 | EXC-501 |
| AC-B9-04 | M1c | Two feeds, A and B, each with its own token | Feed B is fetched with the token of feed A; the token of feed A is used on a configuration API operation | Both requests are refused | threat-model.md, "Integration, heartbeat and iCal tokens" ("A separate, revocable token per iCal feed"). Proposed: the API half | EXC-501 |
| AC-B9-05 | M1c | A schedule with an override created after the first fetch | The feed is fetched again | The covered period shows the person who covers it | Proposed; derived from EXC-178 ("An override takes effect immediately") | EXC-501 |
| AC-B9-06 | M1c | The schedules of the 40 daylight-saving cases of EXC-179 | Each feed is fetched | The start and end instants of every event equal the expected instants of the case | Proposed; derived from EXC-179 and EXC-303 | EXC-501 |
| AC-B9-07 | M1c | Feeds have been created and fetched by the test suite | The logs and a database dump are searched for the raw feed tokens | No raw token is found | threat-model.md, "Integration, heartbeat and iCal tokens"; EXC-229 | EXC-501 |

Manual check, not automated: a Google Calendar account subscribes to one feed and shows the right shifts (EXC-501). The result is recorded once in the pull request of EXC-501.

## F1 Complete REST API, described with OpenAPI

### Requirement text

| Where | Text |
| --- | --- |
| system-analysis.md, "Functional requirements", F. Platform | "Complete REST API, described with OpenAPI" |
| system-analysis.md, "Detailed feature descriptions", F. Platform | "Everything that can be done in the UI can be done through the REST API, which is described with OpenAPI 3.1. The web client is generated from this same spec; the CLI and Terraform provider are hand-written, calling a Go client generated from the spec." |

Release: "F1 (skeleton)" is a Must at M0, "F1 (subset)" at M1a and "F1" at M1b (implementation-analysis.md, section 3).

### Settled interpretation

- There is one contract, the file `api/openapi.yaml`. The server stub and the Go client are generated from it. The CLI, `apply` and, from M1c, the web UI call the API through generated clients and have no private endpoint.
- "Complete" means: every operation that a release offers through the CLI, through `apply` or through the web UI is an operation in the spec of that release. The API is complete for a release, not for the whole roadmap.
- **F1 (skeleton), M0:** the generation pipeline, the error format, pagination, the `Idempotency-Key` header and one sample resource with full CRUD (EXC-115).
- **F1 (subset), M1a:** the operations needed to configure one path from alert to person, plus the three ingest endpoints. **Proposed**; the sources do not list the subset.
- **F1, M1b:** every HTTP route of the `api` role is in the spec, apart from a written list of exclusions. **Proposed.**
- Exclusions that the sources name: compatibility endpoints that copy another product's API sit outside the spec and have golden tests (implementation-analysis.md, D25; EXC-504).
- The spec stays inside the subset of OpenAPI 3.1 that the pinned generator handles correctly (D25, EXC-115).
- The API is not frozen before v1.0.0. From M1c a breaking change to the spec is blocked in CI unless the pull request carries the label that allows it (EXC-560).

| Topic | Source A | Source B | Followed here |
| --- | --- | --- | --- |
| When the API is complete | system-analysis.md, F1: "Complete REST API", priority P0, original phase 1 | implementation-analysis.md, section 3: "F1 (skeleton)" at M0, "F1 (subset)" at M1a, "F1" at M1b | Source B |
| How much of OpenAPI 3.1 is used | system-analysis.md, F1: "described with OpenAPI 3.1" | implementation-analysis.md, D25: "The spec is limited to the subset the generator handles correctly, with the generator version pinned." | Source B |
| Whether every endpoint is in the spec | system-analysis.md, F1: "Everything that can be done in the UI can be done through the REST API" | implementation-analysis.md, D25: "Compatibility endpoints sit outside the spec and have golden tests" | Both. The compatibility endpoints are not UI operations, so the two statements do not collide |

### Criteria

| ID | Release | Given | When | Then | Source | Task |
| --- | --- | --- | --- | --- | --- | --- |
| AC-F1-01 | M0 | A pull request that changes `api/openapi.yaml` and does not regenerate the code | CI runs | CI fails | EXC-115 | EXC-115 |
| AC-F1-02 | M0 | The sample resource and the generated Go client | The client creates, reads, updates, lists and deletes one object | Every call succeeds and the object is gone after the delete | EXC-115 ("One sample resource supports full CRUD") | EXC-115 |
| AC-F1-03 | M0 | Any operation of the spec | A request that fails validation is sent | The response has media type `application/problem+json` with the members of RFC 9457 | EXC-115 ("Errors follow RFC 9457") | EXC-115 |
| AC-F1-04 | M0 | A list operation and more objects than one page holds | The client follows the cursor until no next cursor is returned | Every object is returned exactly once | EXC-115 ("pagination uses cursors"). Proposed: "exactly once" as the tested property | EXC-115 |
| AC-F1-05 | M0 | A create operation and one `Idempotency-Key` value | The same request is sent twice with that key | One object exists and both responses are the same | EXC-115 ("`Idempotency-Key` is supported"). Proposed: the tested behavior | EXC-115 |
| AC-F1-06 | M1a | The whole OpenAPI spec of the release | A test calls every operation without credentials | No administrative operation returns 2xx | ROADMAP.md, "M1a Alpha"; EXC-229 | EXC-229 |
| AC-F1-07 | M1a | A pull request that adds an endpoint with no permission declaration | CI runs | CI fails | EXC-228 | EXC-228 |
| AC-F1-08 | M1a | An empty organization, an admin API token and only the generated Go client | The test creates users, a team, a service, a schedule, an override, an escalation policy and an integration, then sends an alert to the integration | Every call succeeds and the on-call person receives the page on the fake Telegram | Proposed as the content of "F1 (subset)"; EXC-176, EXC-178, EXC-191, EXC-193, EXC-151 | EXC-176, EXC-178, EXC-193; tested in EXC-268 |
| AC-F1-09 | M1a | The example configurations in `examples/` and a proxy that records the requests `apply` sends | `apply` runs on each example | Every recorded request matches an operation of the spec | EXC-241 ("Applies the file through the API"); EXC-242. Proposed: the recording check | EXC-241, EXC-242 |
| AC-F1-10 | M1b | The list of routes registered by the `api` role and the written list of exclusions | A test compares the routes with the operations of the spec | Every route is in the spec or on the exclusion list | Proposed as the testable meaning of "complete" | None |
| AC-F1-11 | M1b | Two organizations with data | A test calls 100% of the operations of the spec as organization A against the resources of B | No resource of B is read or changed | EXC-377 | EXC-377 |
| AC-F1-12 | M1c | The web UI built with the TypeScript client generated from the spec | A test configures one full path from alert to person in the web UI while recording its requests | The path works, and every recorded request matches an operation of the spec | ROADMAP.md, "M1c Full paging core"; EXC-451; EXC-455. Proposed: the recording check | EXC-451, EXC-455 |
| AC-F1-13 | M1c | A pull request that removes an operation or a required response member and has no allowing label | CI runs | CI fails | EXC-560 | EXC-560 |

## Gaps in the backlog

These criteria have no task that implements or tests them. The backlog is not edited by this page; the gaps are reported for the owner of the backlog.

| Criterion | What is missing | Suggested home |
| --- | --- | --- |
| AC-B1-08 | No M1b task adds tier, runbook link or default escalation policy to a service, although "B1" is a Must at M1b | A new M1b task, or an extension of EXC-176 if schema v0 (EXC-103) already has the columns |
| AC-F1-10 | No task compares the registered routes with the spec | An extension of EXC-229 or EXC-435 |

## Open points

| No. | Requirement | Point | Why it is open | Who decides |
| --- | --- | --- | --- | --- |
| O1 | A1 | Whether a request refused with 401 or 413 leaves any record | threat-model.md asks that the source IP and integration ID be recorded "on each `alert_event`", and a refused request creates no `alert_event` | Threat model (EXC-101) |
| O2 | A1 | The value of the JSON depth limit and of the read timeouts | EXC-154 names the limits and gives no value | EXC-154 |
| O3 | B1 | The content of "B1 (minimal)" and of "B1" | Proposed on this page; the sources give only the level names | Project owner, with this page |
| O4 | B1 | The allowed values of a tier and what a tier changes | system-analysis.md names "tier" and defines neither | BA, after the design-partner interviews (EXC-051) |
| O5 | B1 | How routing uses the default escalation policy of a service | EXC-193 routes per integration; EXC-301 adds rules and "the default route" | Proposed in the [routing specification](routing.md) (EXC-301): a service has none, and the policy of the integration is the default route |
| O6 | B6 | Whether email stays one-way after N19 ships | N19 puts a signed ack link "in every notification"; EXC-545 does not name email | EXC-545 |
| O7 | B6 | Who is "permitted" to press a button on a page | [ADR-0018](../adr/0018-chat-model-telegram-and-slack.md) checks "linked and has permission" and does not define the permission | ADR on authentication (EXC-100); see N9 in [requirements-n8-n25.md](requirements-n8-n25.md) |
| O8 | B9 | The range of the feed, the time-zone form of events and the status code after revocation | EXC-501 gives none of them | EXC-501 |
| O9 | B9 | Whether the feed endpoint is in the OpenAPI spec | The sources do not say | [ADR-0014](../adr/0014-api-contract.md) (EXC-115) |
| O10 | F1 | The list of operations in "F1 (subset)" and the exclusion list of AC-F1-10 | Proposed on this page | Project owner, with this page; then ADR-0014 |
| O11 | F1 | Whether chat callbacks, heartbeat signal URLs and the iCal feed are in the spec | Only compatibility endpoints are named as outside the spec | ADR-0014 (EXC-115) |

## Approval

| Approver | Decision | Date |
| --- | --- | --- |
| Project owner (to be added) | Pending | |
