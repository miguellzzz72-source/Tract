package consoleauth

import (
	"context"
	"time"
)

func (m *MemoryStore) SavePendingFactor(_ context.Context, userID, sealed string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if user, ok := m.users[userID]; ok && user.SecondFactorAt == nil {
		user.factorPending = sealed
		m.users[userID] = user
	}
	return nil
}

func (m *MemoryStore) EnableFactor(_ context.Context, checked *User, step int64, codeHashes []string, keepSession string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[checked.ID]
	if !ok || user.DisabledAt != nil || user.SecondFactorAt != nil || user.factorPending != checked.factorPending {
		return ErrCodeInvalid
	}
	user.factorSecret, user.factorPending, user.factorStep = user.factorPending, "", step
	user.SecondFactorAt, user.UpdatedAt = &at, at
	m.users[user.ID] = user
	m.codes[user.ID] = map[string]bool{}
	for _, hash := range codeHashes {
		m.codes[user.ID][hash] = true
	}
	for hash, s := range m.sessions {
		if s.UserID == user.ID && hash != keepSession {
			delete(m.sessions, hash)
		}
	}
	return nil
}

func (m *MemoryStore) RemoveFactor(_ context.Context, ownerID, userID string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[userID]
	if !ok || user.OwnerID != ownerID {
		return ErrNoUser
	}
	user.factorSecret, user.factorPending, user.factorStep, user.SecondFactorAt, user.UpdatedAt = "", "", 0, nil, at
	m.users[userID] = user
	delete(m.codes, userID)
	return nil
}

func (m *MemoryStore) SpendStep(_ context.Context, userID string, step int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[userID]
	if !ok || user.factorStep >= step {
		return ErrCodeInvalid
	}
	user.factorStep = step
	m.users[userID] = user
	return nil
}

func (m *MemoryStore) SpendRecoveryCode(_ context.Context, userID, codeHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.codes[userID][codeHash] {
		return ErrCodeInvalid
	}
	delete(m.codes[userID], codeHash)
	return nil
}
