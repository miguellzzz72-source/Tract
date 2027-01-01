package consoleauth

import (
	"context"
	"sort"
	"sync"
	"time"
)

// MemoryStore keeps everything in the process. It is for tests.
type MemoryStore struct {
	mu         sync.Mutex
	users      map[string]User
	sessions   map[string]Session
	keys       map[string]string // API key to the user who created it
	links      map[string]Link
	codes      map[string]map[string]bool // user to the hashes of their recovery codes
	sso        memorySSO
	assistants memoryAssistants
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{users: map[string]User{}, sessions: map[string]Session{}, keys: map[string]string{}, links: map[string]Link{},
		codes: map[string]map[string]bool{}, sso: newMemorySSO(), assistants: newMemoryAssistants()}
}

func (m *MemoryStore) HasUsers(context.Context) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.users) > 0, nil
}

func (m *MemoryStore) CreateFirstUser(_ context.Context, user *User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.users) > 0 {
		return ErrAlreadySetUp
	}
	m.users[user.ID] = *user
	return nil
}

func (m *MemoryStore) CreateUser(_ context.Context, user *User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if u.Email == user.Email {
			return ErrEmailTaken
		}
	}
	m.users[user.ID] = *user
	return nil
}

func (m *MemoryStore) DeleteUser(_ context.Context, ownerID, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.users[userID].OwnerID == ownerID {
		delete(m.users, userID)
		m.assistants.dropOf(userID)
	}
	return nil
}

func (m *MemoryStore) UserByEmail(_ context.Context, email string) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if u.Email == email {
			return &u, nil
		}
	}
	return nil, ErrNoUser
}

func (m *MemoryStore) Users(_ context.Context, ownerID string) ([]*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []*User{}
	for _, u := range m.users {
		if u.OwnerID == ownerID {
			u.SSOLinked = m.sso.linked(u.ID)
			out = append(out, &u)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (m *MemoryStore) UpdateUser(_ context.Context, ownerID, userID string, change Update) (*Updated, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[userID]
	if !ok || user.OwnerID != ownerID {
		return nil, ErrNoUser
	}
	return m.update(user, change)
}

// update needs the lock.
func (m *MemoryStore) update(user User, change Update) (*Updated, error) {
	userID, ownerID := user.ID, user.OwnerID
	if change.ExpectHash != "" && change.ExpectHash != user.PasswordHash {
		return nil, ErrWrongPassword
	}
	if change.removesOwner(&user) {
		owners := 0
		for _, u := range m.users {
			if u.OwnerID == ownerID && u.Role == RoleOwner && u.DisabledAt == nil {
				owners++
			}
		}
		if owners < 2 {
			return nil, ErrLastOwner
		}
	}
	change.apply(&user)
	m.users[userID] = user
	if change.endsSessions() {
		for hash, s := range m.sessions {
			if s.UserID == userID {
				delete(m.sessions, hash)
			}
		}
		for hash, l := range m.links {
			if l.UserID == userID && l.Purpose == PurposeReset {
				delete(m.links, hash)
			}
		}
	}
	if change.endsAssistants() {
		m.assistants.dropOf(userID)
	}
	updated := &Updated{User: &user}
	if change.revokesKeys() {
		for key, creator := range m.keys {
			if creator == userID {
				updated.RevokedKeys = append(updated.RevokedKeys, key)
				delete(m.keys, key)
			}
		}
	}
	return updated, nil
}

func (m *MemoryStore) SaveLink(_ context.Context, link *Link, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for hash, l := range m.links {
		if !l.ExpiresAt.After(now) || (l.UserID == link.UserID && l.Purpose == link.Purpose) {
			delete(m.links, hash)
		}
	}
	m.links[link.TokenHash] = *link
	return nil
}

func (m *MemoryStore) LinkExists(_ context.Context, tokenHash string, purpose Purpose, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if link, ok := m.links[tokenHash]; !ok || link.Purpose != purpose || !link.ExpiresAt.After(now) {
		return ErrLinkInvalid
	}
	return nil
}

func (m *MemoryStore) UseLink(_ context.Context, tokenHash string, purpose Purpose, change Update) (*Updated, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	link, ok := m.links[tokenHash]
	if !ok || link.Purpose != purpose || !link.ExpiresAt.After(change.At) {
		return nil, ErrLinkInvalid
	}
	user, ok := m.users[link.UserID]
	if !ok || user.DisabledAt != nil {
		return nil, ErrLinkInvalid
	}
	delete(m.links, tokenHash)
	change.provenOwner = user.VerifiedAt != nil
	return m.update(user, change)
}

func (m *MemoryStore) OwnKey(_ context.Context, user *User, keyID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now, ok := m.users[user.ID]
	if !ok || now.DisabledAt != nil || now.Role != user.Role || now.PasswordHash != user.PasswordHash {
		return ErrNoSession
	}
	m.keys[keyID] = user.ID
	return nil
}

func (m *MemoryStore) CreateSession(_ context.Context, session *Session, passwordHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[session.UserID]
	if !ok || user.DisabledAt != nil || user.PasswordHash != passwordHash {
		return ErrInvalidCredentials
	}
	m.sessions[session.TokenHash] = *session
	return nil
}

func (m *MemoryStore) Session(_ context.Context, tokenHash string, now time.Time) (*Session, *User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[tokenHash]
	if !ok || !session.ExpiresAt.After(now) {
		return nil, nil, ErrNoSession
	}
	user, ok := m.users[session.UserID]
	if !ok || user.DisabledAt != nil || (!session.ViaSSO && user.Role != RoleOwner && m.sso.conns[user.OwnerID].Required) {
		return nil, nil, ErrNoSession
	}
	user.SSOLinked = m.sso.linked(user.ID)
	return &session, &user, nil
}

func (m *MemoryStore) RenewSession(_ context.Context, tokenHash string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[tokenHash]
	if !ok {
		return ErrNoSession
	}
	session.ExpiresAt = expiresAt
	m.sessions[tokenHash] = session
	return nil
}

func (m *MemoryStore) DeleteSession(_ context.Context, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, tokenHash)
	return nil
}

func (m *MemoryStore) DeleteExpiredSessions(_ context.Context, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for hash, s := range m.sessions {
		if !s.ExpiresAt.After(now) {
			delete(m.sessions, hash)
		}
	}
	return nil
}
