package assistant

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"tiketkampus/internal/llm"
)

type Limits struct {
	PerUser  int   // pertanyaan per pengguna per hari
	Budget   int64 // nanodolar per hari, untuk semua pengguna
	Parallel int   // jawaban yang ditulis bersamaan
}

var (
	ErrTooMany  = errors.New("jatah pertanyaan hari ini habis")
	ErrBusy     = errors.New("asisten sedang penuh")
	ErrNotFound = errors.New("jawaban tidak ditemukan")
)

// Turn adalah satu pertanyaan yang sudah diterima dan dicatat.
type Turn struct {
	ID           string `json:"id"`
	Conversation string `json:"conversation_id"`
	s            *Service
	question     string
	history      []Exchange
	overBudget   bool
}

const today = `created_at >= date_trunc('day', now(), 'Asia/Jakarta')`

// Begin memeriksa jatah dan memesan biaya sebelum respons dimulai,
// supaya penolakannya masih dapat berupa kode status HTTP. Bila
// berhasil, Run harus dipanggil.
func (s *Service) Begin(ctx context.Context, userID int,
	conversation, question string) (*Turn, error) {
	select {
	case s.slots <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	t := &Turn{s: s, question: question}
	err := pgx.BeginFunc(ctx, s.Store.DB, func(tx pgx.Tx) error {
		// Satu per satu: dua pertanyaan bersamaan tidak boleh sama-sama
		// memakai jatah yang tinggal satu.
		_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(1616)")
		if err != nil {
			return err
		}
		var asked int
		var spent int64
		err = tx.QueryRow(ctx, `SELECT
				count(*) FILTER (WHERE user_id = $1),
				coalesce(sum(cost), 0)
			FROM assistant_answers WHERE `+today, userID).Scan(
			&asked, &spent)
		if err != nil {
			return err
		}
		if asked >= s.Limits.PerUser {
			return ErrTooMany
		}
		reserve := s.Price.ceiling()
		if spent+reserve > s.Limits.Budget {
			t.overBudget, reserve = true, 0
		}
		// Riwayat dibaca dari server, dan hanya milik pengguna ini:
		// klien tidak dapat mengarang ucapan asisten.
		rows, _ := tx.Query(ctx, `SELECT question, answer FROM (
				SELECT question, answer, created_at
				FROM assistant_answers
				WHERE conversation_id = $1 AND user_id = $2
					AND status = 'done'
				ORDER BY created_at DESC LIMIT 4) last
			ORDER BY created_at`, uuid(conversation), userID)
		t.history, err = pgx.CollectRows(rows,
			pgx.RowToStructByPos[Exchange])
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO assistant_answers
				(conversation_id, user_id, question, model, prompt, cost)
			VALUES (coalesce($1, gen_random_uuid()), $2, $3, $4, $5, $6)
			RETURNING id::text, conversation_id::text`,
			uuid(conversation), userID, question, s.Name, PromptVersion,
			reserve).Scan(&t.ID, &t.Conversation)
	})
	if err != nil {
		<-s.slots
		return nil, err
	}
	return t, nil
}

func uuid(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Run menjawab dan mengirim peristiwa sampai selesai. Yang terakhir
// selalu "done", "results", atau "error".
func (t *Turn) Run(ctx context.Context, emit func(string, any)) {
	s := t.s
	defer func() { <-s.slots }()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	defer context.AfterFunc(s.Closing, cancel)()

	if t.overBudget {
		s.Log.Warn("anggaran asisten hari ini habis")
		t.finish(ctx, "failed", Reply{})
		t.search(ctx, emit)
		return
	}
	start := s.Now()
	wrote := false
	reply, err := s.Answer(ctx, t.history, t.question,
		func(name string, data any) {
			wrote = wrote || name == "text" || name == "offer"
			emit(name, data)
		})
	s.Log.Info("asisten", "id", t.ID, "lama", s.Now().Sub(start),
		"masuk", reply.Usage.Input, "keluar", reply.Usage.Output,
		"err", err)
	switch {
	case ctx.Err() != nil:
		t.finish(ctx, "stopped", reply)
		emit("error", "stopped")
	case err != nil && wrote:
		t.finish(ctx, "failed", reply)
		emit("error", "interrupted")
	case err != nil:
		t.finish(ctx, "failed", reply)
		t.search(ctx, emit)
	case reply.Cut:
		t.finish(ctx, "cut", reply)
		emit("done", done{t.ID, reply.Sources, true})
	default:
		t.finish(ctx, "done", reply)
		emit("done", done{t.ID, reply.Sources, false})
	}
}

type done struct {
	ID      string   `json:"id"`
	Sources []Source `json:"sources"`
	Cut     bool     `json:"cut"`
}

// finish tetap berjalan walaupun penggunanya sudah pergi. Bila
// pemakaiannya tidak diketahui, biaya yang dipesan dibiarkan.
func (t *Turn) finish(ctx context.Context, status string, r Reply) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx),
		5*time.Second)
	defer cancel()
	var cost *int64
	if r.Usage != (llm.Usage{}) && status != "stopped" {
		c := t.s.Price.cost(r.Usage)
		cost = &c
	}
	_, err := t.s.Store.DB.Exec(ctx, `UPDATE assistant_answers
		SET status = $2, answer = $3, input_tokens = $4,
			output_tokens = $5, cost = coalesce($6, cost)
		WHERE id = $1`, t.ID, status, r.Text, r.Usage.Input,
		r.Usage.Output, cost)
	if err != nil {
		t.s.Log.Error("menyimpan jawaban asisten", "err", err)
	}
}

// search adalah jalan cadangan: hasil pencarian biasa, tanpa model.
func (t *Turn) search(ctx context.Context, emit func(string, any)) {
	found, err := t.s.Store.Words(ctx, t.question, t.s.Now(), 5)
	if err != nil {
		t.s.Log.Error("pencarian cadangan", "err", err)
		emit("error", "unavailable")
		return
	}
	emit("results", found)
}

// Rate mencatat penilaian: 1 membantu, -1 tidak.
func (s *Service) Rate(ctx context.Context, userID int, id string,
	rating int) error {
	return s.own(ctx, `UPDATE assistant_answers SET rating = $3
		WHERE id = $2 AND user_id = $1`, userID, id, rating)
}

// Forget menghapus isi satu percakapan atas permintaan pemiliknya.
// Barisnya tetap ada supaya jatah dan biaya hari ini tidak kembali.
func (s *Service) Forget(ctx context.Context, userID int,
	conversation string) error {
	return s.own(ctx, `UPDATE assistant_answers
		SET question = '', answer = '', conversation_id = gen_random_uuid()
		WHERE conversation_id = $2 AND user_id = $1`, userID, conversation)
}

func (s *Service) own(ctx context.Context, sql string,
	args ...any) error {
	tag, err := s.Store.DB.Exec(ctx, sql, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Expire menghapus percakapan yang lebih tua dari 30 hari.
func (s *Store) Expire(ctx context.Context) (int, error) {
	tag, err := s.DB.Exec(ctx, `DELETE FROM assistant_answers
		WHERE created_at < now() - interval '30 days'`)
	return int(tag.RowsAffected()), err
}
