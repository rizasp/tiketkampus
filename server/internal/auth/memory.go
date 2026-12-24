package auth

import (
	"context"
	"sync"
	"time"
)

// MemoryRepository menyimpan pengguna dan sesi di memori. Hanya
// dipakai oleh test yang tidak membutuhkan basis data.
type MemoryRepository struct {
	mu       sync.Mutex
	users    []User
	hashes   map[string]string // email -> hash
	sessions map[string]Session
	devices  map[string]int // hash perangkat -> ID pengguna
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{hashes: map[string]string{},
		sessions: map[string]Session{}, devices: map[string]int{}}
}

// AddUser menambah pengguna dengan peran tertentu (untuk test).
func (m *MemoryRepository) AddUser(email, name string, role Role,
	password string) User {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := User{ID: len(m.users) + 1, Email: email, Name: name, Role: role}
	m.users = append(m.users, u)
	m.hashes[email] = HashPassword(password)
	return u
}

func (m *MemoryRepository) CreateUser(_ context.Context, in RegisterInput,
	hash string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.hashes[in.Email]; ok {
		return User{}, ErrEmailTaken
	}
	u := User{ID: len(m.users) + 1, Email: in.Email, Name: in.Name,
		Role: Attendee}
	m.users = append(m.users, u)
	m.hashes[in.Email] = hash
	return u, nil
}

func (m *MemoryRepository) UserByEmail(_ context.Context,
	email string) (User, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if u.Email == email {
			return u, m.hashes[email], nil
		}
	}
	return User{}, "", nil
}

func (m *MemoryRepository) Rename(_ context.Context, userID int,
	name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.users[userID-1].Name = name
	return nil
}

func (m *MemoryRepository) CreateSession(_ context.Context, h []byte,
	userID int, now, expires time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[string(h)] = Session{User: m.users[userID-1],
		LastSeenAt: now, ExpiresAt: expires}
	return nil
}

func (m *MemoryRepository) Session(_ context.Context,
	h []byte) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[string(h)]
	if !ok {
		return Session{}, ErrNoSession
	}
	return s, nil
}

func (m *MemoryRepository) TouchSession(_ context.Context, h []byte,
	now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[string(h)]; ok {
		s.LastSeenAt = now
		m.sessions[string(h)] = s
	}
	return nil
}

func (m *MemoryRepository) DeleteSession(_ context.Context,
	h []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, string(h))
	return nil
}

func (m *MemoryRepository) KnownDevice(_ context.Context, h []byte,
	email string, _ time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.devices[string(h)]
	return ok && m.users[id-1].Email == email, nil
}

func (m *MemoryRepository) AddDevice(_ context.Context, h []byte,
	userID int, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.devices[string(h)] = userID
	return nil
}
