package observe

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Backups melaporkan umur cadangan. Cadangan yang gagal jarang berisik:
// ia hanya tidak terjadi, jadi yang diukur adalah waktu sejak berhasil.
func Backups(ctx context.Context, db *pgxpool.Pool) {
	age := promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "tiket_backup_age_seconds",
		Help: "Umur cadangan dan latihan pemulihan terakhir.",
	}, []string{"kind"})
	failing := promauto.NewGauge(prometheus.GaugeOpts{
		Name: "tiket_wal_archive_failing",
		Help: "1 bila kiriman WAL terakhir gagal.",
	})
	read := func() {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var bad float64
		var backup, drill *float64 // nil: belum pernah ada cadangan
		// Yang belum pernah dilatih dihitung sejak cadangan pertama.
		err := db.QueryRow(ctx, `SELECT
			extract(epoch FROM now() - max(finished_at)
				FILTER (WHERE kind = 'cadangan')),
			extract(epoch FROM now() - coalesce(max(finished_at)
				FILTER (WHERE kind = 'latihan'), min(finished_at))),
			(SELECT coalesce((last_failed_time > coalesce(
				last_archived_time, 'epoch'))::int, 0)
				FROM pg_stat_archiver)
			FROM backups`).Scan(&backup, &drill, &bad)
		if err != nil {
			return // angka lama tetap; ServerMati menangani sisanya
		}
		if backup != nil {
			age.WithLabelValues("cadangan").Set(*backup)
		}
		if drill != nil {
			age.WithLabelValues("latihan").Set(*drill)
		}
		failing.Set(bad)
	}
	read()
	go func() {
		tick := time.NewTicker(time.Minute)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				read()
			}
		}
	}()
}
