package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"
)

func (s *PostgresStore) Profile(ctx context.Context, ownerID string) (*Profile, error) {
	p := Profile{OwnerID: ownerID}
	err := s.db.QueryRowContext(ctx, `
		SELECT company, country, tax_id, phone, segment, customers, updated_at
		FROM tract.billing_profiles WHERE owner_id = $1`, ownerID).
		Scan(&p.Company, &p.Country, &p.TaxID, &p.Phone, &p.Segment, &p.Customers, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrStoreNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load profile: %w", err)
	}
	p.UpdatedAt = p.UpdatedAt.UTC()
	return &p, nil
}

func (s *PostgresStore) SaveProfile(ctx context.Context, p *Profile) error {
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.billing_profiles (owner_id, company, country, tax_id, phone, segment, customers, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (owner_id) DO UPDATE SET company = EXCLUDED.company, country = EXCLUDED.country, tax_id = EXCLUDED.tax_id,
			phone = EXCLUDED.phone, segment = EXCLUDED.segment, customers = EXCLUDED.customers, updated_at = EXCLUDED.updated_at`,
		p.OwnerID, p.Company, p.Country, p.TaxID, p.Phone, p.Segment, p.Customers, p.UpdatedAt); err != nil {
		return fmt.Errorf("save profile: %w", err)
	}
	return nil
}

func (s *PostgresStore) Profiles(ctx context.Context, ownerIDs []string) (map[string]*Profile, error) {
	found, err := listRows(ctx, s.db, func(p *Profile) []any {
		return []any{&p.OwnerID, &p.Company, &p.Country, &p.TaxID, &p.Phone, &p.Segment, &p.Customers, &p.UpdatedAt}
	}, `SELECT owner_id, company, country, tax_id, phone, segment, customers, updated_at
		FROM tract.billing_profiles WHERE owner_id = ANY($1)`, pq.Array(ownerIDs))
	out := make(map[string]*Profile, len(found))
	for i := range found {
		out[found[i].OwnerID] = &found[i]
	}
	return out, err
}

func (m *MemoryStore) Profiles(_ context.Context, ownerIDs []string) (map[string]*Profile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]*Profile{}
	for _, id := range ownerIDs {
		if p, ok := m.profiles[id]; ok {
			out[id] = &p
		}
	}
	return out, nil
}

func (m *MemoryStore) Profile(_ context.Context, ownerID string) (*Profile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.profiles[ownerID]
	if !ok {
		return nil, ErrStoreNotFound
	}
	return &p, nil
}

func (m *MemoryStore) SaveProfile(_ context.Context, p *Profile) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.profiles[p.OwnerID] = *p
	return nil
}
