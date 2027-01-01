package consoleauth

import (
	"context"
	"sort"
	"time"
)

type memoryAssistants struct {
	all     map[string]Assistant
	secrets map[string]AssistantSecret
}

func newMemoryAssistants() memoryAssistants {
	return memoryAssistants{all: map[string]Assistant{}, secrets: map[string]AssistantSecret{}}
}

func (a *memoryAssistants) drop(id string) {
	delete(a.all, id)
	for hash, secret := range a.secrets {
		if secret.AssistantID == id {
			delete(a.secrets, hash)
		}
	}
}

func (a *memoryAssistants) dropOf(userID string) {
	for id, assistant := range a.all {
		if assistant.UserID == userID {
			a.drop(id)
		}
	}
}

func (m *MemoryStore) SaveAssistant(_ context.Context, assistant *Assistant, code AssistantSecret, passwordHash string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, old := range m.assistants.all {
		if !old.ExpiresAt.After(now) {
			m.assistants.drop(id)
		}
	}
	if user, ok := m.users[assistant.UserID]; !ok || user.DisabledAt != nil || user.PasswordHash != passwordHash {
		return ErrNoSession
	}
	m.assistants.all[assistant.ID] = *assistant
	m.assistants.secrets[code.Hash] = code
	return nil
}

// secret finds a live secret, its connection and its person. It needs the lock.
func (m *MemoryStore) assistantSecret(hash string, now time.Time) (secret AssistantSecret, assistant Assistant, user User, err error) {
	secret, ok := m.assistants.secrets[hash]
	assistant = m.assistants.all[secret.AssistantID]
	user = m.users[assistant.UserID]
	if !ok || !secret.ExpiresAt.After(now) || user.ID == "" || user.DisabledAt != nil ||
		(!assistant.ViaSSO && user.Role != RoleOwner && m.sso.conns[user.OwnerID].Required) {
		return secret, assistant, user, ErrAssistantGrant
	}
	return secret, assistant, user, nil
}

func (m *MemoryStore) TradeAssistant(_ context.Context, hash string, now time.Time, decide func(*AssistantSecret, *Assistant) AssistantTrade) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	secret, assistant, _, err := m.assistantSecret(hash, now)
	if err != nil {
		return err
	}
	trade := decide(&secret, &assistant)
	if trade.Withdraw {
		m.assistants.drop(assistant.ID)
	}
	if trade.Withdraw || len(trade.Issue) == 0 {
		return nil
	}
	if secret.SpentAt == nil {
		secret.SpentAt = &now
	}
	m.assistants.secrets[hash] = secret
	m.assistants.all[assistant.ID] = assistant
	for h, old := range m.assistants.secrets {
		if old.AssistantID == assistant.ID && !old.ExpiresAt.After(now) {
			delete(m.assistants.secrets, h)
		}
	}
	for _, issued := range trade.Issue {
		m.assistants.secrets[issued.Hash] = issued
	}
	return nil
}

func (m *MemoryStore) AssistantByAccess(_ context.Context, hash string, now time.Time) (*Assistant, *User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	secret, assistant, user, err := m.assistantSecret(hash, now)
	if err != nil || secret.Kind != secretAccess {
		return nil, nil, ErrAssistantGrant
	}
	return &assistant, &user, nil
}

func (m *MemoryStore) SeeAssistant(_ context.Context, assistantID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if assistant, ok := m.assistants.all[assistantID]; ok {
		assistant.LastUsedAt = &now
		m.assistants.all[assistantID] = assistant
	}
	return nil
}

func (m *MemoryStore) Assistants(_ context.Context, ownerID, userID string, now time.Time) ([]*Assistant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []*Assistant{}
	for _, assistant := range m.assistants.all {
		user := m.users[assistant.UserID]
		if user.OwnerID == ownerID && (userID == "" || userID == user.ID) && assistant.ConnectedAt != nil && assistant.ExpiresAt.After(now) {
			assistant.Person = user.Email
			out = append(out, &assistant)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (m *MemoryStore) DeleteAssistant(_ context.Context, ownerID, userID, assistantID string) (*Assistant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	assistant, ok := m.assistants.all[assistantID]
	user := m.users[assistant.UserID]
	if !ok || user.OwnerID != ownerID || (userID != "" && userID != user.ID) {
		return nil, ErrNoAssistant
	}
	assistant.Person = user.Email
	m.assistants.drop(assistantID)
	return &assistant, nil
}
