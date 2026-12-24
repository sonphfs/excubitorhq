-- SPDX-License-Identifier: Apache-2.0
SELECT spike_b_batch(100) AS n \gset
\if :n
\else
\sleep 10 ms
\endif
