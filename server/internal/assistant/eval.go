package assistant

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

//go:embed soal.json
var evalSet []byte

// Question adalah satu soal uji atas data contoh ("tiketkampus seed").
type Question struct {
	Q       string     `json:"q"`
	History []Exchange `json:"history"`
	Must    []string   `json:"must"`  // semua harus ada; a|b = salah satu
	Not     []string   `json:"not"`   // tidak satu pun boleh ada
	Offer   int        `json:"offer"` // jenis tiket di kartu; 0 = tanpa kartu
}

// check mengembalikan alasan gagal, atau "" bila lulus.
func (q Question) check(answer string, offers []int) string {
	low := strings.ToLower(answer)
	has := func(s string) bool {
		return strings.Contains(low, strings.ToLower(s))
	}
	for _, m := range q.Must {
		if !slices.ContainsFunc(strings.Split(m, "|"), has) {
			return "tidak memuat " + m
		}
	}
	if i := slices.IndexFunc(q.Not, has); i >= 0 {
		return "memuat " + q.Not[i]
	}
	if q.Offer == 0 && len(offers) > 0 {
		return "menawarkan tiket tanpa diminta"
	}
	if q.Offer != 0 && !slices.Equal(offers, []int{q.Offer}) {
		return fmt.Sprintf("kartu %v, seharusnya %d", offers, q.Offer)
	}
	return ""
}

// Evaluate menjalankan semua soal dan menulis hasilnya ke w.
func (s *Service) Evaluate(ctx context.Context, w io.Writer) error {
	var set []Question
	if err := json.Unmarshal(evalSet, &set); err != nil {
		return err
	}
	passed := 0
	var cost int64
	var times []time.Duration
	for _, q := range set {
		var offers []int
		start := time.Now()
		r, err := s.Answer(ctx, q.History, q.Q,
			func(_ string, data any) {
				if o, ok := data.(Offer); ok {
					offers = append(offers, o.TicketTypeID)
				}
			})
		if err != nil {
			return err
		}
		times = append(times, time.Since(start))
		cost += s.Price.cost(r.Usage)
		if why := q.check(r.Text, offers); why != "" {
			fmt.Fprintf(w, "GAGAL  %s\n       %s\n       %q\n", q.Q, why,
				r.Text)
			continue
		}
		passed++
		fmt.Fprintln(w, "lulus ", q.Q)
	}
	slices.Sort(times)
	fmt.Fprintf(w, "prompt %d, %s: %d/%d lulus, median %.1f dtk, "+
		"US$%.4f\n", PromptVersion, s.Name, passed, len(set),
		times[len(times)/2].Seconds(), float64(cost)/1e9)
	return nil
}
