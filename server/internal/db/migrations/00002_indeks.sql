-- +goose Up
-- PostgreSQL tidak membuat indeks untuk foreign key secara otomatis.
CREATE INDEX events_starts_at_idx ON events (starts_at);
CREATE INDEX events_organizer_id_idx ON events (organizer_id);
CREATE INDEX orders_user_id_idx ON orders (user_id);
CREATE INDEX orders_ticket_type_id_idx ON orders (ticket_type_id);
CREATE INDEX tickets_order_id_idx ON tickets (order_id);

-- +goose Down
DROP INDEX tickets_order_id_idx;
DROP INDEX orders_ticket_type_id_idx;
DROP INDEX orders_user_id_idx;
DROP INDEX events_organizer_id_idx;
DROP INDEX events_starts_at_idx;
