# Spike EXC-091: PostgreSQL write load

Throwaway code for backlog task EXC-091. It compares two hot path designs, one job per event and an inbox read in batches, under the same load. The results and their limits are in [docs/spikes/exc-091-postgres-write-load.md](../../docs/spikes/exc-091-postgres-write-load.md).

This is not project code: the tables carry the `spike_` prefix and nothing here is a migration.

## Files

| File | Purpose |
| --- | --- |
| `schema.sql` | Tables and SQL functions for both designs |
| `produce_a.sql`, `produce_b.sql` | `pgbench` scripts that insert events |
| `work_a.sql`, `work_b.sql` | `pgbench` scripts that process events |
| `report.sql` | Latency percentiles, table statistics and WAL volume |
| `results/` | Raw output of the runs reported in the results page, by date |
| `run.sh` | Starts a throwaway PostgreSQL container limited to 2 CPUs, runs one design and prints the report |

## Run

It needs only Docker.

```sh
./run.sh <a|b> [rate] [seconds] [payload_bytes] [workers] [image]
./run.sh b 500 600 2048 4
```

The defaults are 500 events per second, 600 seconds, 2,048 bytes, 4 workers and `postgres:18-alpine`.
