SELECT spike_b_batch(100) AS n \gset
\if :n
\else
\sleep 10 ms
\endif
