# Run Excubitor with high availability

One server and one database are enough to page people, but when that machine is off, nobody is paged. This page describes the HA profile: when any one machine fails, alerts wait for less than 2 minutes, and no alert that was answered with `202` is lost.

> This is a reference, not a product. [`deploy/ha`](../deploy/ha/compose.ha.yaml) is there to try it out and to copy from. A test takes its primary away every night, but nobody has run it in production.

## The parts

| Part | How many | When one fails |
| --- | --- | --- |
| Excubitor, all roles | 2 | The other one goes on |
| PostgreSQL with [Patroni](https://patroni.readthedocs.io/) | 2: a primary and a synchronous standby | Patroni makes the standby the primary |
| etcd, which decides who is the primary | 3 | The other two still agree. Two members could not: both have to be there for a majority |
| Load balancer | Yours | Not covered here. A single one is a single point of failure |

They need three machines, best in three zones: two with a server, PostgreSQL and etcd, and a small third one with etcd alone. All servers have the same `EXCUBITOR_MASTER_KEY`.

## Why a synchronous standby

The server answers `202` when PostgreSQL has committed the alert. With a synchronous standby, PostgreSQL commits only when the standby has the alert too, so it survives the loss of either machine. With an asynchronous one, a failover can lose the last alerts, and their source will not send them again.

When the **standby** is gone, Patroni lets the primary go on alone, because an installation that pages with one copy is better than one that does not page. Until the standby is back, the loss of the primary can lose alerts. `synchronous_mode_strict: true` turns this around: no standby, no `202`. [ADR-0033](adr/0033-postgresql-failure-model.md) has the whole model.

## The connection string

Name every PostgreSQL host, and let the driver take the one that accepts writes:

```text
postgres://excubitor:<password>@10.0.0.1:5432,10.0.0.2:5432/excubitor?sslmode=verify-full&target_session_attrs=read-write&connect_timeout=3
```

- `target_session_attrs=read-write` leaves out the standby. After a failover the server finds the new primary by itself, without a restart.
- `connect_timeout` counts for each host. A machine that is off does not answer at all, so without it the search takes 5 seconds longer for each connection.

Behind PgBouncer or a virtual address that follows the primary, one host is enough.

## Try it on one machine

You need the files of a [Compose installation](install.md#install-with-docker-compose), and the directory `deploy/ha` of this repository next to them as `ha`. Use a new installation: this one does not take over the data of a single PostgreSQL.

```sh
cat >>.env <<END
COMPOSE_FILE=compose.yaml:ha/compose.ha.yaml
PATRONI_SUPERUSER_PASSWORD=$(openssl rand -hex 32)
PATRONI_REPLICATION_PASSWORD=$(openssl rand -hex 32)
END
docker compose up --detach --wait
docker compose exec postgres-1 /opt/patroni/bin/patronictl -c /etc/patroni/patroni.yaml list
```

One member is `Leader`, and a few seconds later the other one is `Sync Standby`. Kill the leader and watch the other one take over:

```sh
docker compose kill postgres-1
docker compose exec postgres-2 /opt/patroni/bin/patronictl -c /etc/patroni/patroni.yaml list
docker compose start postgres-1
```

It all needs about 600 MB of memory without load. On one machine this protects from nothing but the crash of a container.

## Before production

- **Put each group of containers on its own machine.** The comment at the top of the Compose file names the groups. Set the addresses of the machines in place of the names.
- **Encrypt and close the network.** The sample sends the traffic of PostgreSQL, Patroni and etcd in plain text, and etcd has no password. Whoever reaches etcd or port 8008 decides who is the primary. Use TLS for all three, and let only the three machines reach them.
- **Use a watchdog** (`watchdog: mode: required` in `patroni.yaml`), so that a machine whose Patroni hangs restarts before the standby takes over. Containers without extra rights cannot have one.
- **Keep backups.** A standby copies a mistaken `DELETE` at once.
- **Set up the load balancer** to send a request again when a server goes away ([restart without a gap](running.md#restart-without-a-gap)).
- **Watch it.** `http://<standby>:8008/sync` has to answer 200. While it does not, no standby takes over when the primary fails. `pg_stat_replication` is not enough: it shows the standby some seconds before Patroni counts on it.

## Kubernetes

Use an operator for PostgreSQL. This is the part of a [CloudNativePG](https://cloudnative-pg.io/) cluster that matters here. **It is written from the documentation of the operator and has not been run.**

```yaml
apiVersion: postgresql.cnpg.io/v1
kind: Cluster
metadata:
  name: excubitor-db
spec:
  instances: 3
  postgresql:
    synchronous:
      method: any
      number: 1
      dataDurability: required
  affinity:
    enablePodAntiAffinity: true
    podAntiAffinityType: required
    topologyKey: kubernetes.io/hostname
  bootstrap:
    initdb:
      database: excubitor
      owner: excubitor
  storage:
    size: 20Gi
```

- With three instances, `required` still accepts alerts when one is gone, and never without a second copy. With two instances use `preferred`, which behaves like the Compose file above.
- The operator moves the service `excubitor-db-rw` to the new primary, so the connection string needs one host: `excubitor-db-rw:5432`.

For the server, whatever deploys it:

- 2 replicas on different nodes (`topologySpreadConstraints`), and a `PodDisruptionBudget` with `minAvailable: 1`.
- `excubitor migrate` as a job before a new version starts.
- `excubitor healthcheck` as the readiness probe. Do not use it as the liveness probe: it also fails when the database is away, and a restart does not help then.
- `terminationGracePeriodSeconds: 35`. The server needs up to 25 seconds to finish.

## What the test shows

`make ha` starts the Compose files, sends 20 alerts a second, and takes the primary away twice. The source sends each alert again until it gets a `202`, as Alertmanager does.

| What happens | Longest time without a `202` | Alerts with a `202` that were lost |
| --- | ---: | ---: |
| The machine of the primary is off, with its server and its etcd | 27 s and 47 s | 0 of 1,690 |
| The primary is cut off from the other machines, while the servers still reach it | 30 s and 28 s | 0 of 1,557 |

These are the figures of two runs on a laptop on 2026-12-26; the run of every night prints its own. The time comes mostly from `ttl` in [`patroni.yaml`](../deploy/ha/patroni.yaml): for up to 20 seconds the primary counts as alive. A smaller value replaces it sooner, but then a short hiccup of the network can cause a failover.

A few messages arrived twice, 5 in the first run and 2 in the second: they were on their way when the machine went off, and nobody could know whether Telegram had them. [ADR-0006](adr/0006-notification-delivery-semantics-and-idempotency-key.md) explains why the server sends them again.
