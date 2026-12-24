-- SPDX-License-Identifier: Apache-2.0
SELECT spike_a_fetch() AS jid \gset
\if :jid
SELECT spike_a_complete(:jid);
\else
\sleep 10 ms
\endif
