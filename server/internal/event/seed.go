package event

import "time"

var wib = time.FixedZone("WIB", 7*60*60)

// SeedAt membuat data contoh untuk MemoryRepository di dalam test,
// relatif terhadap now. Jadwalnya sama dengan internal/db/seed.sql.
func SeedAt(now time.Time) []Event {
	y, m, d := now.In(wib).Date()
	day := func(offset, hour int) time.Time {
		return time.Date(y, m, d+offset, hour, 0, 0, 0, wib)
	}
	return []Event{
		{1, "Seminar Nasional Teknologi Web", "Aula Timur", day(14, 9),
			"Seminar sehari tentang arsitektur aplikasi web modern.",
			"Seminar",
			[]TicketType{{1, "Umum", 50000, 200}, {2, "Mahasiswa", 25000, 300}},
			1, "", 1},
		{2, "Konser Amal Himpunan", "Lapangan Sipil", day(28, 19),
			"Konser musik kampus; seluruh hasil tiket untuk beasiswa.",
			"Konser",
			[]TicketType{{3, "Festival", 75000, 1000}, {4, "VIP", 250000, 50}},
			2, "", 1},
		{3, "Lokakarya Go untuk Pemula", "Lab Komputer 2", day(42, 13),
			"Praktik langsung membangun server HTTP dengan Go.",
			"Lokakarya",
			[]TicketType{{5, "Peserta", 0, 30}},
			1, "", 1},
		{4, "Dies Natalis Kampus", "Aula Barat", day(-30, 8),
			"Upacara dan pameran karya mahasiswa.",
			"Upacara",
			[]TicketType{{6, "Undangan", 0, 500}},
			1, "", 1},
	}
}
