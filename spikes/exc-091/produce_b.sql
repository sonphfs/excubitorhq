-- SPDX-License-Identifier: Apache-2.0
\set integration random(1, 20)
\set fp random(1, 50)
SELECT spike_b_produce(:integration, 'fp-' || :fp, repeat('x', :payload_bytes));
