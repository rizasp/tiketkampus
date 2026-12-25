package privacy

import (
	"context"
	"encoding/json"
)

// exportSQL menyusun seluruh berkas dalam satu query, jadi isinya satu
// keadaan yang utuh. PostgreSQL yang menulis JSON-nya.
const exportSQL = `SELECT jsonb_build_object(
	'generated_at', now(),
	'notice', $2::text,
	'account', (SELECT jsonb_build_object('id', id, 'email', email,
			'name', name, 'role', role, 'created_at', created_at)
		FROM users WHERE id = $1),
	'consents', (SELECT coalesce(jsonb_agg(jsonb_build_object(
			'purpose', purpose, 'notice', notice, 'granted_at', granted_at,
			'withdrawn_at', withdrawn_at) ORDER BY granted_at), '[]')
		FROM consents WHERE user_id = $1),
	'orders', (SELECT coalesce(jsonb_agg(jsonb_build_object(
			'id', o.id, 'event', e.title, 'venue', e.venue,
			'starts_at', e.starts_at, 'ticket_type', t.name,
			'quantity', o.quantity, 'unit_price', o.unit_price,
			'status', o.status, 'created_at', o.created_at,
			'tickets', (SELECT coalesce(jsonb_agg(k.code ORDER BY k.id),
				'[]') FROM tickets k WHERE k.order_id = o.id),
			'payments', (SELECT coalesce(jsonb_agg(jsonb_build_object(
					'id', p.id, 'amount', p.amount, 'status', p.status,
					'received_at', p.received_at)), '[]')
				FROM payments p WHERE p.order_id = o.id)) ORDER BY o.id), '[]')
		FROM orders o JOIN ticket_types t ON t.id = o.ticket_type_id
		JOIN events e ON e.id = t.event_id WHERE o.user_id = $1),
	'check_ins', (SELECT coalesce(jsonb_agg(jsonb_build_object(
			'ticket', k.code, 'gate', c.gate, 'at', c.scanned_at)
			ORDER BY c.seq), '[]')
		FROM check_ins c JOIN tickets k ON k.id = c.ticket_id
		JOIN orders o ON o.id = k.order_id WHERE o.user_id = $1),
	'order_requests', (SELECT coalesce(jsonb_agg(jsonb_build_object(
			'id', id, 'ticket_type_id', ticket_type_id,
			'quantity', quantity, 'state', state, 'problem', problem,
			'order_id', order_id, 'created_at', created_at)
			ORDER BY seq), '[]')
		FROM order_requests WHERE user_id = $1),
	'reminders', jsonb_build_object(
		'browsers', (SELECT coalesce(jsonb_agg(jsonb_build_object(
				'endpoint', endpoint, 'lang', lang,
				'created_at', created_at)), '[]')
			FROM push_subscriptions WHERE user_id = $1),
		'sent', (SELECT coalesce(jsonb_agg(jsonb_build_object(
				'event_id', event_id, 'at', claimed_at)), '[]')
			FROM reminders WHERE user_id = $1)),
	'questions', (SELECT coalesce(jsonb_agg(jsonb_build_object(
			'question', question, 'answer', answer, 'rating', rating,
			'created_at', created_at) ORDER BY created_at), '[]')
		FROM assistant_answers WHERE user_id = $1 AND question <> ''),
	'events', (SELECT coalesce(jsonb_agg(jsonb_build_object(
			'id', id, 'title', title) ORDER BY id), '[]')
		FROM events WHERE organizer_id = $1))`

// Export mengumpulkan semua data pribadi milik userID.
func (s *Service) Export(ctx context.Context, userID int) (json.RawMessage,
	error) {
	var doc json.RawMessage
	err := s.DB.QueryRow(ctx, exportSQL, userID, Notice).Scan(&doc)
	return doc, err
}
