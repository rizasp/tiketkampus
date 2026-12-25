package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AppRole membuat atau memperbarui peran tiket_app, yang dipakai server
// dan worker. Peran ini hanya dapat membaca dan mengubah isi tabel. Ia
// tidak dapat mengubah skema, membuat peran, atau menjalankan program.
func AppRole(ctx context.Context, pool *pgxpool.Pool,
	password string) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DO $$ BEGIN
			CREATE ROLE tiket_app LOGIN;
			EXCEPTION WHEN duplicate_object THEN NULL; END $$;
			GRANT SELECT, INSERT, UPDATE, DELETE
				ON ALL TABLES IN SCHEMA public TO tiket_app;
			REVOKE INSERT, UPDATE, DELETE
				ON goose_db_version FROM tiket_app;
			DO $$ BEGIN -- peran layanan lain tidak boleh masuk (Bab 24)
			EXECUTE format('REVOKE CONNECT ON DATABASE %I FROM PUBLIC',
				current_database());
			EXECUTE format('GRANT CONNECT ON DATABASE %I TO tiket_app',
				current_database());
			END $$`)
		if err != nil {
			return err
		}
		// ALTER ROLE tidak menerima placeholder, jadi PostgreSQL sendiri
		// yang diminta memberi tanda kutip (Subbab 19.5).
		var alter string
		err = tx.QueryRow(ctx, `SELECT format(
			'ALTER ROLE tiket_app PASSWORD %L', $1::text)`, password).
			Scan(&alter)
		if err == nil {
			_, err = tx.Exec(ctx, alter)
		}
		return err
	})
}
