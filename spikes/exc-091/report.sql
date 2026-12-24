-- SPDX-License-Identifier: Apache-2.0
\pset format unaligned
\pset tuples_only on
SELECT 'events_received=' || count(*) FROM spike_event;
SELECT 'events_processed=' || count(*) FROM spike_latency;
SELECT 'latency_ms p50=' || round((percentile_cont(0.50) WITHIN GROUP (ORDER BY ms))::numeric, 1)
    || ' p95=' || round((percentile_cont(0.95) WITHIN GROUP (ORDER BY ms))::numeric, 1)
    || ' p99=' || round((percentile_cont(0.99) WITHIN GROUP (ORDER BY ms))::numeric, 1)
    || ' max=' || round(max(ms)::numeric, 1)
FROM (SELECT extract(epoch FROM done_at - received_at) * 1000 AS ms FROM spike_latency) s;
SELECT 'table=' || relname || ' live=' || n_live_tup || ' dead=' || n_dead_tup
    || ' ins=' || n_tup_ins || ' upd=' || n_tup_upd || ' hot_upd=' || n_tup_hot_upd
    || ' autovacuum_runs=' || autovacuum_count
    || ' size=' || pg_size_pretty(pg_total_relation_size(relid))
FROM pg_stat_user_tables WHERE relname LIKE 'spike_%' ORDER BY relname;
SELECT 'wal_bytes=' || pg_size_pretty(pg_current_wal_lsn() - '0/0'::pg_lsn);
