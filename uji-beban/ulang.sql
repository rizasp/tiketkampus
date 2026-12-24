-- Mengembalikan konser ke keadaan sebelum penjualan dibuka.
DELETE FROM tickets USING orders o
    WHERE o.id = order_id AND o.ticket_type_id = 3;
DELETE FROM orders WHERE ticket_type_id = 3;
UPDATE ticket_types SET sold = 0 WHERE id = 3;
SELECT pg_stat_statements_reset();
