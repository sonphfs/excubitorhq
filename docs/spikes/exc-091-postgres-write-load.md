# Spike EXC-091: PostgreSQL write load of two hot path designs

> **Status: preliminary result, 2026-12-24.** This is a first run on a laptop, not the reference run that backlog task EXC-091 and [ADR-0003](../adr/0003-hot-path-queue-on-domain-tables.md) require. It does not meet the "2 vCPU" condition in a controlled way, each configuration ran once, and design A imitates a job queue in SQL instead of running River. The numbers below describe this run only. ADR-0003 and [ADR-0004](../adr/0004-scope-of-river.md) stay Proposed.

## Question

ADR-0003 puts the hot path on the project's own tables instead of creating one background job per event. EXC-091 asks for measurements of both designs at 500 events per second for 10 minutes: dead tuples and p99 latency, with the payload size recorded.

## The two designs

| | Design A: one job per event | Design B: inbox read in batches |
| --- | --- | --- |
| On receive | Insert the event and a job row in one transaction | Insert the event only |
| On process | Fetch one job (`available` to `running`), then complete it (`running` to `completed`) in a second transaction | Lock the cursor row of one integration, process up to 100 events in id order, move the cursor |
| Writes per event besides the event row | 1 insert and 2 updates on the job table | A share of one cursor update |
| Order within an integration | Not guaranteed with several workers | Kept, because one worker holds the cursor |

Both designs do the same work per event: upsert the alert group and write one row to a measurement table.

## Setup

| Item | Value |
| --- | --- |
| Machine | Apple M1 Pro laptop, Docker Desktop (Linux virtual machine, aarch64) |
| PostgreSQL | 18.7, image `postgres:18-alpine`, default configuration |
| Server limits | `--cpus=2 --memory=2g` on the container |
| Load generator | `pgbench` in a second container, so it does not use the server's CPU share |
| Producer | 8 connections, `--rate=500`, 600 seconds |
| Workers | 4 connections; a worker that finds nothing sleeps 10 ms |
| Data shape | 20 integrations, 50 fingerprints each (1,000 alert groups) |
| Payload | 2,048 bytes of one repeated character, stored with compression turned off |
| Latency | From `received_at` (set when the event row is inserted) to the end of processing, both read from the server clock |

Other containers that do not belong to this project were running on the same Docker virtual machine during the runs, and a short review job used one more CPU for a few minutes. That adds noise that was not measured.

## Results at 500 events per second for 10 minutes

| Measure | Design A | Design B |
| --- | --- | --- |
| Events received | 299,493 | 299,715 |
| Events processed | 299,493 | 299,673 |
| Latency p50 | 4.9 ms | 4.8 ms |
| Latency p95 | 10.2 ms | 10.7 ms |
| Latency p99 | 28.3 ms | 28.0 ms |
| Latency maximum | 400.2 ms | 1,583.3 ms |
| WAL written | 1,116 MB | 941 MB |
| Updates on the queue table | 598,986 on the job table, none of them HOT | 265,968 on the cursor table, all but 4 HOT |
| Dead tuples left at the end, queue table | 3,467 | 286 |
| Autovacuum runs, queue table | 10 | 10 |
| Size of the queue table at the end | 31 MB (completed jobs are not cleaned in the spike) | 64 kB |
| Size of the event table | 831 MB | 832 MB |

## Results with 1 MiB payloads

A short run at 5 events per second for 2 minutes, to see behavior at the default body limit.

| Measure | Design A | Design B |
| --- | --- | --- |
| Events received and processed | 567 | 583 |
| Latency p50 | 10.3 ms | 10.2 ms |
| Latency p99 | 65.8 ms | 38.4 ms |
| WAL written | 852 MB | 877 MB |
| WAL per event | about 1.50 MB | about 1.50 MB |

## What the run shows

1. **Both designs kept up.** At 500 events per second with 2 KiB payloads, neither fell behind, and their p50, p95 and p99 were within half a millisecond of each other. This run gives no latency reason to prefer one.
2. **Design B wrote about 16% less WAL** (941 MB against 1,116 MB) and left no growing queue table. Design A updated every job row twice, never as a HOT update, and its job table needs a cleaner that the spike did not run.
3. **The payload dominates the write volume.** The event table was 831 MB in both designs. At 1 MiB the two designs wrote the same WAL per event. The saving of design B matters most when payloads are small.
4. **Batching hardly happened.** Design B made 265,968 cursor updates for 299,673 events, about 1.1 events per batch. With four workers polling, the inbox was almost always nearly empty. The run therefore does not show what batching does under backlog.
5. **Design B lost 42 events, and this is a correctness finding.** They were received and never processed. The spike's cursor moves to the highest id it read; an event whose transaction commits later with a lower id is then skipped. The schema file names this as a known simplification, and the run shows that it happens in practice at this rate: 42 of 299,715 events. The real design must close this gap before it relies on a per-integration cursor. [ADR-0007](../adr/0007-deduplication-fingerprint-and-event-ordering.md) proposes a per-row processed marker instead of a cursor; this result supports looking at that choice first, and the marker's own write cost is not measured here.

## What the run does not show

- **Not the reference hardware.** A laptop virtual machine with a CPU limit is not a 2 vCPU server with real disks. Absolute numbers will differ.
- **One run each.** No repeat, so no variance. The maximum latencies in particular are single observations.
- **Design A is not River.** It imitates the pattern (one row per event, fetch, complete) in SQL functions. River's own overhead, batching of completions and cleaner are not measured.
- **An earlier run with compressible payloads** stored almost nothing per event (the event table was 43 MB instead of 831 MB), because PostgreSQL compressed the repeated character. Design A wrote 393 MB of WAL in that run. Design B was not measured in that configuration, so the size of its advantage for compressible payloads is unknown. Real JSON payloads compress, so they fall between the two configurations.
- **No real engine work.** No escalation timers, no notification rows, no event log, no partitioning, no foreign keys.
- **Default PostgreSQL settings**, no connection pooler, one PostgreSQL version.
- **Latency is measured inside the server**, from insert to the end of processing. It excludes HTTP handling and the commit of the processing transaction.

## Next steps

| Step | Why |
| --- | --- |
| Rerun on a 2 vCPU server with at least three repeats | The acceptance condition of EXC-091 |
| Measure a per-row processed marker as a third design | It is what ADR-0007 proposes, and it avoids the lost events |
| Run with a backlog (workers stopped for a minute, then started) | To see batching and recovery behavior |
| Use real alert payloads of several sizes | Compression changes the write volume |
| Replace the SQL imitation of design A with River | To measure the real alternative |

## How to rerun

The code is in [spikes/exc-091](../../spikes/exc-091/README.md). It needs only Docker.

```sh
cd spikes/exc-091
./run.sh a 500 600 2048 4      # design A, 500 events/s, 600 s, 2,048-byte payload, 4 workers
./run.sh b 500 600 2048 4      # design B, same load
./run.sh b 5 120 1048576 4     # 1 MiB payloads
```

Each run starts a throwaway PostgreSQL container limited to 2 CPUs, prints the result and removes the container.
