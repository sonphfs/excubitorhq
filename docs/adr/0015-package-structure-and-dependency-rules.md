# ADR-0015: Package structure and dependency rules

## Status

Proposed, 2026-12-24. Acceptance is tracked by task EXC-110 (milestone M0), which merges this ADR with the repository skeleton; the lint rules are task EXC-064. The skeleton exists: `cmd/excubitor`, `migrations`, `internal/app`, `internal/clock`, `internal/expr`, `internal/importer`, `internal/notify`, `internal/platform/db`, `internal/platform/obs`, `internal/platform/queue`, `internal/store` and `internal/version`. The rest of the tree below is a plan.

## Context

The product is one Go binary with four roles (see [ADR-0002](0002-process-topology-four-roles.md)). Everything is compiled together, so nothing in the language stops a notification channel from reading the database or the paging engine from calling incident code. The reviews asked for three properties that only hold if imports are restricted:

- **Fast, exact tests of paging logic.** The schedule calculator, the escalation state machine and routing must run thousands of scenarios per second on a simulated clock. That works only if they import no database driver (implementation analysis, section 6.2).
- **Isolation of the hot path.** A fault in incident, analytics or AI code must not reach paging (ADR-0002).
- **Safe places for outside contributions.** Channel adapters and importers are open to new contributors; `escalation`, `schedule`, the queues, migrations and `auth` are not (implementation analysis, section 6.3).

A rule that is only written down is forgotten. Task EXC-064 therefore requires that CI turns red when a hot path package imports `incident` or when a pure package imports pgx.

## Decision

**Shape.** The project is a modular monolith in one Go module. Packages are grouped by business domain, not by technical layer. Every package except `cmd/` is under `internal/`; the module exports no public Go package.

**Top level.** Task EXC-110 fixes four directories.

| Directory | Contents |
| --- | --- |
| `cmd/` | The `main` package of the binary. It parses flags, and offers the commands `serve` (flag `--roles`) and `migrate` |
| `internal/` | All Go code of the product |
| `api/` | `openapi.yaml`, the hand-written contract (ADR-0014) |
| `migrations/` | goose SQL files, embedded in the binary (see [ADR-0031](0031-database-migrations.md)) |

**Proposed package tree.** The names `clock`, `schedule`, `escalation`, `routing`, `incident`, `auth`, `notify` and `platform/queue` come from the sources. The other names are proposed and may change when the skeleton is built.

```text
cmd/
  excubitor/
api/
  openapi.yaml
migrations/
internal/
  app/
    ingest/
    engine/
    notifier/
    api/
    config/
  alert/
  schedule/
  escalation/
  routing/
  expr/
  notify/
    telegram/
    email/
    slack/
  chat/
  importer/
  setup/
  auth/
  httpapi/
    gen/
  apiclient/
  configfile/
  store/
    queries/
    gen/
  clock/
  platform/
    db/
    queue/
    secret/
    token/
    outbound/
    obs/
  incident/
  version/
```

| Group | Packages | Purpose |
| --- | --- | --- |
| Wiring | `cmd/excubitor`, `app/*` | Build the four roles, their pools and their `recover` boundaries |
| Pure core | `schedule`, `escalation`, `routing`, `alert` | Business rules as functions of their inputs: shifts, escalation steps, route matching, alert group transitions |
| Expressions | `expr` | CEL evaluation with cost limits (see [ADR-0016](0016-expression-language-and-sandbox.md)) |
| Channels and importers | `notify`, `notify/*`, `importer/*` | The `notify.Channel` interface, one adapter per channel, one mapper per source product |
| Edges | `httpapi`, `httpapi/gen`, `chat`, `apiclient` | REST handlers on the generated server stub, the inbound chat gateway, the generated Go client |
| Installation | `setup` | The Compose file and the secrets that `excubitor init` writes |
| Edges | `httpapi`, `httpapi/gen`, `chat`, `apiclient`, `configfile` | REST handlers on the generated server stub, the inbound chat gateway, the generated Go client, the reader of the YAML configuration file |
| Access control | `auth` | Accounts, sessions, tokens, the policy function |
| Persistence | `store` | sqlc queries and the transaction helper; the only package with SQL |
| Time | `clock` | The `Clock` interface with a real and a fake implementation (ADR-0012) |
| Platform | `platform/*` | Connection pools, the River wrapper, secret encryption, the outbound HTTP client, metrics and logs, configuration |
| Off the hot path | `incident`, later analytics, status page and AI packages | Features of M2 and later |

**Hot path packages** are `app/ingest`, `app/engine`, `app/notifier` and everything they import: `alert`, `schedule`, `escalation`, `routing`, `expr`, `notify` and its adapters.

**Allowed imports.** "Source" says where the rule comes from. Rules marked proposed are additions of this ADR.

| # | Applies to | May import | Must not import | Source |
| --- | --- | --- | --- | --- |
| 1 | Pure core: `schedule`, `escalation`, `routing`, `alert` | The standard library, `clock`, other pure core packages | pgx, `store`, `platform/*`, `net/http`, River | EXC-064 (pgx); the rest proposed |
| 2 | Hot path packages | What the rule of their own group allows | `incident`, analytics, status page and AI packages | EXC-064, ADR-0002 |
| 3 | `notify/*` and `importer/*` | `notify`, `clock`, `platform/outbound`, `platform/obs`; `notify/slack` also slack-go and the WebSocket library it needs | `escalation`, `store` | Implementation analysis, section 6.3 |
| 4 | Every package except `store`, `platform/db` and `platform/queue` | `store`, where rules 1 and 3 do not forbid it | pgx | Proposed |
| 5 | Every package except `platform/queue` | The `platform/queue` interface | River | ADR-0003, ADR-0004 |
| 6 | Every package except `clock` | `clock` | Calls to `time.Now`, `time.Sleep`, `time.After`; also `Since`, `Until`, `Tick`, `AfterFunc`, `NewTimer` and `NewTicker`, which read the same clock | EXC-116; the additions are proposed |
| 7 | Pure core, `store`, `notify`, `auth` | Nothing from the edges | `httpapi`, `chat`, `apiclient` | Proposed |
| 8 | `httpapi/gen`, `apiclient` | What the generator emits | Hand edits; these files are generated (ADR-0014) | EXC-115 |
| 9 | `app/*`, `cmd/excubitor` | Any package | Business rules; wiring only | Proposed |
| 10 | The whole module | Packages under `internal/` | A public package outside `cmd/`, except `migrations`, which only embeds the SQL files | Implementation analysis, section 6.3 |
| 11 | Every package | `platform/outbound` for HTTP requests to other machines | `http.DefaultClient`, `http.DefaultTransport`, `http.Get`, `http.Head`, `http.Post` and `http.PostForm`. Tests may use them | EXC-330 (`http.DefaultClient`); the rest proposed |

The diagram shows the allowed direction of imports. An arrow means "may import". No arrow leads from the pure core or from the channel adapters to `store`.

![Allowed direction of imports between packages](../diagrams/package-dependencies.svg)

Editable source: [package-dependencies.drawio](../diagrams/package-dependencies.drawio).

```mermaid
flowchart TD
    cmd["cmd/excubitor"] --> app["app: ingest, engine, notifier, api"]
    app --> edges["httpapi, chat"]
    app --> core["Pure core:<br/>schedule, escalation, routing, alert"]
    app --> notify["notify and channel adapters"]
    app --> store["store"]
    app --> offpath["incident and later features<br/>(api role only)"]
    edges --> core
    edges --> store
    edges --> auth["auth"]
    offpath --> store
    auth --> store
    core --> clock["clock"]
    notify --> platform["platform: outbound, obs"]
    store --> db["platform/db (pgx)"]
```

**Enforcement.**

- golangci-lint runs depguard for rules 1 to 5 and 7, and forbidigo for rules 6 and 11. The rules are in `.golangci.yml` (EXC-064, EXC-116).
- Each of these rules has a deliberately failing sample in `tools/lint/testdata`, and `make lint-test` checks in CI that it is caught (EXC-064).
- Rules 9 and 10 have no automatic check yet: neither is about an import that depguard can see.
- Rule 8 is enforced by the regeneration check of EXC-115.
- A new package must be added to a group in the lint configuration in the same pull request. That CI fails for a package in no group is proposed and not built yet.
- `CODEOWNERS` protects `escalation`, `schedule`, the queues, `migrations/` and `auth`.

**Open points.**

- The Terraform provider is in another repository and cannot import a package under `internal/`. Proposed: the provider generates its own client from the released `openapi.yaml` with the same pinned generator, and `apiclient` stays internal for the CLI. The alternative is to make the client the one public package.
- **`platform/queue` on the hot path.** Rule 2 of [ADR-0004](0004-scope-of-river.md) says that hot path packages do not import `platform/queue`. Rule 5 here lets every package use the interface, and rule 2 here does not forbid it for `app/ingest`, `app/engine` and `app/notifier`. If `engine` must enqueue a background job in its own transaction, for example an outbound webhook, the rule of ADR-0004 is too strict; if not, rule 2 here needs `platform/queue` in its last column.
- **`pgx.Tx` in the queue interface.** The sketch in ADR-0004 has `EnqueueTx(ctx, tx pgx.Tx, job)`. A caller that names that type imports pgx, which rule 4 forbids outside `store`, `platform/db` and `platform/queue`. Either the interface takes a transaction type owned by `store`, or rule 4 allows the pgx type.
- **Where `ingest` logic lives.** EXC-396 lists `ingest` among the core packages with a coverage threshold ([testing.md](../testing.md)). The tree here has only `app/ingest`, which rule 9 limits to wiring.
- Whether `alert` (the alert group state machine) is fully pure, or a pure core plus a store part like `escalation` in EXC-191.

## Consequences

- The paging rules can be tested without PostgreSQL. Database behaviour is tested separately in `store` and in the two-replica tests.
- Pure core packages receive data as arguments and return decisions. The role packages in `app/` load the data, call the core and write the result in one transaction. This costs some mapping code.
- A channel adapter cannot read or write paging state, so a community adapter can be reviewed on its own.
- Incident, analytics and AI code can use paging data only through `store` and only from the `api` role or a background job.
- Replacing River, pgx or the HTTP router touches a small, known set of packages.
- The lint configuration is part of the architecture. Changing a rule is a change to this ADR.
- Splitting a role into its own process needs no code move, since roles are already separate packages.

## Alternatives considered

| Alternative | Why it was not chosen |
| --- | --- |
| Separate services with separate modules | Breaks the promise of one binary with PostgreSQL as the only required dependency (ADR-0002) |
| Layers by technique (`handlers`, `services`, `repositories`) | Paging logic and its database access end up in the same layer; the pure core cannot be separated by an import rule |
| One flat package | No import rule can be expressed at all |
| Public packages under `pkg/` | Creates a Go API that must stay compatible; the supported contract is the HTTP API |
| Rules kept by review only | Forgotten under time pressure; EXC-064 requires CI to turn red |
| Database access through interfaces in every package, no `store` | The rule "every query takes `organization_id`" (EXC-114) needs one place where all queries live |
