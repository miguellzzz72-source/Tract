package consoleauth

import (
	"context"
	"time"
)

type identityKey struct{ ownerID, subject string }

// memorySSO is the corporate sign-in half of MemoryStore, under the same lock.
type memorySSO struct {
	conns      map[string]SSO
	identities map[identityKey]string // to the user
	logins     map[string]SSOLogin
}

func newMemorySSO() memorySSO {
	return memorySSO{conns: map[string]SSO{}, identities: map[identityKey]string{}, logins: map[string]SSOLogin{}}
}

func (m *memorySSO) linked(userID string) bool {
	for _, id := range m.identities {
		if id == userID {
			return true
		}
	}
	return false
}

func (m *memorySSO) unlink(match func(identityKey, string) bool) {
	for key, id := range m.identities {
		if match(key, id) {
			delete(m.identities, key)
		}
	}
}

func (m *MemoryStore) SSO(_ context.Context, ownerID string) (*SSO, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.sso.conns[ownerID]; ok {
		return &c, nil
	}
	return nil, ErrNoSSO
}

func (m *MemoryStore) SSOByDomain(_ context.Context, domain string) (*SSO, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.sso.conns {
		if c.Domain == domain && c.DomainVerifiedAt != nil {
			return &c, nil
		}
	}
	return nil, ErrNoSSO
}

func (m *MemoryStore) HasSSO(context.Context) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.sso.conns {
		if c.DomainVerifiedAt != nil {
			return true, nil
		}
	}
	return false, nil
}

func (m *MemoryStore) SaveSSO(_ context.Context, conn *SSO, relink bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sso.conns[conn.OwnerID].revision != conn.revision {
		return ErrSSOChanged
	}
	if relink {
		if err := m.endSSOSessions(conn.OwnerID); err != nil {
			return err
		}
		m.sso.unlink(func(key identityKey, _ string) bool { return key.ownerID == conn.OwnerID })
	}
	saved := *conn
	saved.revision++
	m.sso.conns[conn.OwnerID] = saved
	m.endSSOLogins(conn.OwnerID)
	return nil
}

// endSSOLogins and endSSOSessions need the lock.
func (m *MemoryStore) endSSOLogins(ownerID string) {
	for hash, l := range m.sso.logins {
		if l.OwnerID == ownerID {
			delete(m.sso.logins, hash)
		}
	}
}

func (m *MemoryStore) endSSOSessions(ownerID string) error {
	wayIn := false
	for _, u := range m.users {
		wayIn = wayIn || (u.OwnerID == ownerID && u.Role == RoleOwner && u.DisabledAt == nil && u.HasPassword())
	}
	if !wayIn {
		return ErrSSOLastWay
	}
	for hash, s := range m.sessions {
		if s.ViaSSO && m.users[s.UserID].OwnerID == ownerID {
			delete(m.sessions, hash)
		}
	}
	return nil
}

func (m *MemoryStore) VerifySSODomain(_ context.Context, conn *SSO, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	saved := m.sso.conns[conn.OwnerID]
	if saved.revision != conn.revision {
		return ErrSSOChanged
	}
	for _, c := range m.sso.conns {
		if c.OwnerID != conn.OwnerID && c.Domain == saved.Domain && c.DomainVerifiedAt != nil {
			return ErrDomainTaken
		}
	}
	saved.DomainVerifiedAt, saved.UpdatedAt = &at, at
	saved.revision++
	m.sso.conns[conn.OwnerID] = saved
	return nil
}

func (m *MemoryStore) DeleteSSO(_ context.Context, ownerID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sso.conns[ownerID]; !ok {
		return ErrNoSSO
	}
	if err := m.endSSOSessions(ownerID); err != nil {
		return err
	}
	m.endSSOLogins(ownerID)
	m.sso.unlink(func(key identityKey, _ string) bool { return key.ownerID == ownerID })
	delete(m.sso.conns, ownerID)
	return nil
}

func (m *MemoryStore) SaveSSOLogin(_ context.Context, login *SSOLogin, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for hash, l := range m.sso.logins {
		if !l.ExpiresAt.After(now) {
			delete(m.sso.logins, hash)
		}
	}
	m.sso.logins[login.StateHash] = *login
	return nil
}

func (m *MemoryStore) TakeSSOLogin(_ context.Context, stateHash, browserHash string, now time.Time) (*SSOLogin, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	login, ok := m.sso.logins[stateHash]
	if !ok || login.BrowserHash != browserHash || !login.ExpiresAt.After(now) {
		return nil, ErrSSOExpired
	}
	delete(m.sso.logins, stateHash)
	return &login, nil
}

func (m *MemoryStore) OpenSSOSession(_ context.Context, conn *SSO, who SSOIdentity, fresh *User, session *Session) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	saved := m.sso.conns[conn.OwnerID]
	if saved.revision != conn.revision || saved.DomainVerifiedAt == nil {
		return nil, ErrSSOExpired
	}
	key := identityKey{conn.OwnerID, who.Subject}
	var user *User
	id, linked := m.sso.identities[key]
	for _, u := range m.users {
		if (linked && u.ID == id) || (!linked && u.Email == who.Email) {
			u.SSOLinked = m.sso.linked(u.ID)
			user = &u
		}
	}
	if err := mayEnter(conn, user, linked); err != nil {
		return nil, err
	}
	if user == nil {
		user = fresh
	}
	if !linked {
		m.sso.identities[key] = user.ID
		if user.VerifiedAt == nil {
			at := session.CreatedAt
			user.VerifiedAt = &at
		}
		m.users[user.ID] = *user
		user.SSOLinked = true
	}
	if saved.TestedAt == nil {
		at := session.CreatedAt
		saved.TestedAt = &at
		m.sso.conns[conn.OwnerID] = saved
	}
	session.UserID = user.ID
	m.sessions[session.TokenHash] = *session
	return user, nil
}

func (m *MemoryStore) UnlinkSSO(_ context.Context, ownerID, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if user, ok := m.users[userID]; !ok || user.OwnerID != ownerID {
		return ErrNoUser
	}
	m.sso.unlink(func(_ identityKey, id string) bool { return id == userID })
	for hash, s := range m.sessions {
		if s.UserID == userID && s.ViaSSO {
			delete(m.sessions, hash)
		}
	}
	return nil
}
