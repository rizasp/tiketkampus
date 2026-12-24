package event

import (
	"context"
	"slices"
	"strings"
	"sync"
)

// MemoryRepository menyimpan acara di memori proses. Sejak Bab 8
// hanya dipakai oleh test yang tidak membutuhkan basis data.
type MemoryRepository struct {
	mu     sync.RWMutex // banyak pembaca bersamaan, satu penulis
	events map[int]Event
	info   map[int][]Info
}

func NewMemoryRepository(seed []Event) *MemoryRepository {
	m := &MemoryRepository{events: make(map[int]Event),
		info: make(map[int][]Info)}
	for _, e := range seed {
		if e.Version == 0 {
			e.Version = 1
		}
		m.events[e.ID] = e
	}
	return m
}

// sorted mengembalikan acara yang lolos keep, terurut (StartsAt, ID).
func (m *MemoryRepository) sorted(keep func(Event) bool) []Event {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []Event{}
	for _, e := range m.events {
		if keep(e) {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b Event) int {
		if c := a.StartsAt.Compare(b.StartsAt); c != 0 {
			return c
		}
		return a.ID - b.ID
	})
	return out
}

func (m *MemoryRepository) List(ctx context.Context,
	f ListFilter) ([]Event, error) {
	after := Position{StartsAt: f.Now}
	if f.After != nil && f.After.StartsAt.After(f.Now) {
		after = *f.After
	}
	q := strings.ToLower(f.Query)
	out := m.sorted(func(e Event) bool {
		c := e.StartsAt.Compare(after.StartsAt)
		return (c > 0 || c == 0 && e.ID > after.ID) &&
			strings.Contains(strings.ToLower(e.Title), q)
	})
	return out[:min(len(out), f.Limit)], nil
}

func (m *MemoryRepository) Get(ctx context.Context, id int) (Event, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.events[id]
	if !ok {
		return Event{}, ErrNotFound
	}
	return e, nil
}

func (m *MemoryRepository) Update(ctx context.Context, id, version int,
	p Patch) (Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.events[id]
	switch {
	case !ok:
		return Event{}, ErrNotFound
	case e.Version != version:
		return Event{}, ErrVersionMismatch
	}
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	set(&e.Title, p.Title)
	set(&e.Venue, p.Venue)
	set(&e.Description, p.Description)
	if p.StartsAt != nil {
		e.StartsAt = *p.StartsAt
	}
	e.Version++
	m.events[id] = e
	return e, nil
}

func (m *MemoryRepository) Info(ctx context.Context, id int) ([]Info,
	error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Info{}, m.info[id]...), nil
}

func (m *MemoryRepository) SetInfo(ctx context.Context, id, version int,
	items []Info) (Event, error) {
	e, err := m.Update(ctx, id, version, Patch{})
	if err == nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.info[id] = append([]Info{}, items...)
	}
	return e, err
}

func (m *MemoryRepository) SetPoster(ctx context.Context, id int,
	key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.events[id]
	if !ok {
		return ErrNotFound
	}
	e.PosterKey = key
	e.Version++
	m.events[id] = e
	return nil
}
