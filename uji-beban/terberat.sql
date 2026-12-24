-- Query yang paling banyak memakan waktu basis data sejak ulang.sql.
SELECT round(total_exec_time) AS total_ms, calls,
    round(mean_exec_time::numeric, 3) AS rata_ms,
    (100 * total_exec_time / sum(total_exec_time) OVER ())::int AS persen,
    left(regexp_replace(query, '\s+', ' ', 'g'), 40) AS query
FROM pg_stat_statements
WHERE query NOT ILIKE '%pg_stat_statements%'
ORDER BY total_exec_time DESC LIMIT 5;
