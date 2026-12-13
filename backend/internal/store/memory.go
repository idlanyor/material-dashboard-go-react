package store

import (
	"context"
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Memory is an in-memory Store for tests and local experiments.
type Memory struct {
	mu     sync.Mutex
	users  map[bson.ObjectID]User
	resets map[string]PasswordReset // by e-mail
}

func NewMemory() *Memory {
	return &Memory{users: map[bson.ObjectID]User{}, resets: map[string]PasswordReset{}}
}

func (m *Memory) UserByEmail(_ context.Context, email string) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if u.Email == email {
			return &u, nil
		}
	}
	return nil, ErrNotFound
}

func (m *Memory) UserByID(_ context.Context, id bson.ObjectID) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &u, nil
}

func (m *Memory) CreateUser(_ context.Context, u *User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, other := range m.users {
		if other.Email == u.Email {
			return ErrDuplicateEmail
		}
	}
	if u.ID.IsZero() {
		u.ID = bson.NewObjectID()
	}
	m.users[u.ID] = *u
	return nil
}

func (m *Memory) UpdateUser(_ context.Context, id bson.ObjectID, upd UserUpdate) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return ErrNotFound
	}
	if upd.Email != nil {
		for oid, other := range m.users {
			if oid != id && other.Email == *upd.Email {
				return ErrDuplicateEmail
			}
		}
		u.Email = *upd.Email
	}
	if upd.Name != nil {
		u.Name = *upd.Name
	}
	if upd.PasswordHash != nil {
		u.Password = *upd.PasswordHash
	}
	if upd.PasswordChangedAt != nil {
		u.PasswordChangedAt = upd.PasswordChangedAt
	}
	m.users[id] = u
	return nil
}

func (m *Memory) SavePasswordReset(_ context.Context, pr *PasswordReset) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if pr.ID.IsZero() {
		pr.ID = bson.NewObjectID()
	}
	m.resets[pr.Email] = *pr
	return nil
}

func (m *Memory) PasswordReset(_ context.Context, email, tokenHash string) (*PasswordReset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	pr, ok := m.resets[email]
	if !ok || pr.TokenHash != tokenHash {
		return nil, ErrNotFound
	}
	return &pr, nil
}

func (m *Memory) DeletePasswordResets(_ context.Context, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.resets, email)
	return nil
}

func (m *Memory) Clear(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.users = map[bson.ObjectID]User{}
	m.resets = map[string]PasswordReset{}
	return nil
}

func (m *Memory) Close(context.Context) error { return nil }
