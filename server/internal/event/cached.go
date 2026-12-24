package event

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"tiketkampus/internal/cache"
)

// PageTTL: sisa kuota di halaman publik boleh terlambat sebanyak ini.
// Angkanya hanya informasi; yang menentukan adalah transaksi pemesanan.
const PageTTL = 5 * time.Second

// Cached menaruh Redis di depan Repository lain. Perubahan acara oleh
// panitia langsung membuang salinannya; sisa kuota, yang berubah di
// setiap pesanan, dibiarkan kedaluwarsa sendiri.
type Cached struct {
	Repository
	one  cache.Cache[stored]
	list cache.Cache[[]stored]
}

func NewCached(source Repository, r *redis.Client) *Cached {
	return &Cached{Repository: source,
		one:  cache.Cache[stored]{Redis: r, Name: "acara", TTL: PageTTL},
		list: cache.Cache[[]stored]{Redis: r, Name: "daftar", TTL: PageTTL}}
}

// stored ikut menyimpan field yang disembunyikan Event dari JSON API.
// Tanpa ini acara dari cache kehilangan harga, poster, dan versinya.
type stored struct {
	Event
	Types   []TicketType
	Poster  string
	Edition int
}

func pack(e Event) stored {
	return stored{e, e.TicketTypes, e.PosterKey, e.Version}
}

func (s stored) unpack() Event {
	s.TicketTypes, s.PosterKey, s.Version = s.Types, s.Poster, s.Edition
	return s.Event
}

func (c *Cached) Get(ctx context.Context, id int) (Event, error) {
	s, err := c.one.Get(ctx, strconv.Itoa(id),
		func(ctx context.Context) (stored, error) {
			e, err := c.Repository.Get(ctx, id)
			return pack(e), err
		})
	return s.unpack(), err
}

// Fresh melewati cache. Dipakai sebelum mengubah acara: ETag dari
// salinan lama akan menolak penyunting yang tidak bersalah.
func (c *Cached) Fresh(ctx context.Context, id int) (Event, error) {
	return c.Repository.Get(ctx, id)
}

// List hanya menyimpan halaman pertama tanpa pencarian. Kata kunci dan
// cursor terlalu beragam: hampir tidak pernah ditanyakan dua kali.
func (c *Cached) List(ctx context.Context, f ListFilter) ([]Event,
	error) {
	if f.Query != "" || f.After != nil {
		return c.Repository.List(ctx, f)
	}
	list, err := c.list.Get(ctx, strconv.Itoa(f.Limit),
		func(ctx context.Context) ([]stored, error) {
			events, err := c.Repository.List(ctx, f)
			out := make([]stored, len(events))
			for i, e := range events {
				out[i] = pack(e)
			}
			return out, err
		})
	events := make([]Event, len(list))
	for i, s := range list {
		events[i] = s.unpack()
	}
	return events, err
}

func (c *Cached) Update(ctx context.Context, id, version int,
	p Patch) (Event, error) {
	e, err := c.Repository.Update(ctx, id, version, p)
	return e, c.changed(ctx, id, err)
}

func (c *Cached) SetInfo(ctx context.Context, id, version int,
	items []Info) (Event, error) {
	e, err := c.Repository.SetInfo(ctx, id, version, items)
	return e, c.changed(ctx, id, err)
}

func (c *Cached) SetPoster(ctx context.Context, id int, key string) error {
	return c.changed(ctx, id, c.Repository.SetPoster(ctx, id, key))
}

// changed membuang salinan sesudah basis data berhasil diubah. Daftar
// tidak dibuang: umurnya paling lama PageTTL.
func (c *Cached) changed(ctx context.Context, id int, err error) error {
	if err == nil {
		c.one.Drop(ctx, strconv.Itoa(id))
	}
	return err
}
