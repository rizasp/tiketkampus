package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	db *pgxpool.Pool
}

func NewPostgresRepository(db *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) CreateUser(ctx context.Context,
	in RegisterInput, hash string) (User, error) {
	u := User{Email: in.Email, Name: in.Name}
	err := r.db.QueryRow(ctx, `INSERT INTO users (email, name,
		password_hash) VALUES ($1, $2, $3) RETURNING id, role`,
		in.Email, in.Name, hash).Scan(&u.ID, &u.Role)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // UNIQUE
		return User{}, ErrEmailTaken
	}
	return u, err
}

func (r *PostgresRepository) UserByEmail(ctx context.Context,
	email string) (User, string, error) {
	var u User
	var hash *string // NULL untuk pembeli tamu
	err := r.db.QueryRow(ctx, `SELECT id, email, name, role,
		password_hash FROM users WHERE email = $1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &hash)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return User{}, "", nil
	case err != nil:
		return User{}, "", err
	case hash == nil:
		return u, "", nil
	}
	return u, *hash, nil
}

func (r *PostgresRepository) Rename(ctx context.Context, userID int,
	name string) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET name = $2 WHERE id = $1`,
		userID, name)
	return err
}

// CreateSession menyimpan sesi baru dan sekaligus membersihkan sesi
// pengguna yang sama yang sudah kedaluwarsa.
func (r *PostgresRepository) CreateSession(ctx context.Context,
	tokenHash []byte, userID int, now, expires time.Time) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1
			AND (expires_at <= $2 OR last_seen_at <= $3)`,
			userID, now, now.Add(-IdleTimeout))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO sessions (token_hash,
			user_id, created_at, last_seen_at, expires_at)
			VALUES ($1, $2, $3, $3, $4)`, tokenHash, userID, now, expires)
		return err
	})
}

func (r *PostgresRepository) Session(ctx context.Context,
	tokenHash []byte) (Session, error) {
	var s Session
	err := r.db.QueryRow(ctx, `SELECT u.id, u.email, u.name, u.role,
		s.last_seen_at, s.expires_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1`, tokenHash).Scan(&s.User.ID,
		&s.User.Email, &s.User.Name, &s.User.Role, &s.LastSeenAt,
		&s.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	return s, err
}

func (r *PostgresRepository) TouchSession(ctx context.Context,
	tokenHash []byte, now time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE sessions SET last_seen_at = $2
		WHERE token_hash = $1`, tokenHash, now)
	return err
}

func (r *PostgresRepository) DeleteSession(ctx context.Context,
	tokenHash []byte) error {
	_, err := r.db.Exec(ctx, `DELETE FROM sessions
		WHERE token_hash = $1`, tokenHash)
	return err
}

func (r *PostgresRepository) KnownDevice(ctx context.Context,
	deviceHash []byte, email string, since time.Time) (bool, error) {
	var known bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM devices d
		JOIN users u ON u.id = d.user_id
		WHERE d.device_hash = $1 AND u.email = $2 AND d.created_at > $3)`,
		deviceHash, email, since).Scan(&known)
	return known, err
}

// AddDevice sekaligus membuang perangkat yang sudah terlalu lama.
func (r *PostgresRepository) AddDevice(ctx context.Context,
	deviceHash []byte, userID int, now time.Time) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM devices
			WHERE user_id = $1 AND created_at <= $2`, userID,
			now.Add(-DeviceLifetime))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO devices (device_hash, user_id,
			created_at) VALUES ($1, $2, $3)`, deviceHash, userID, now)
		return err
	})
}
