package billing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Profile is who a company is: what an invoice needs, and how to reach it.
type Profile struct {
	OwnerID string `json:"-"`
	Company string `json:"company"`
	// Country is two letters, as in BR.
	Country string `json:"country"`
	// TaxID is a CPF or a CNPJ in Brazil, without punctuation.
	TaxID string `json:"tax_id"`
	// Phone has the country code, as in +5581999990000.
	Phone     string    `json:"phone"`
	Segment   string    `json:"segment"`
	Customers string    `json:"customers"`
	UpdatedAt time.Time `json:"updated_at,omitzero"`
}

var (
	segments  = []string{"", "shop", "marketplace", "payments", "services", "accounting", "other"}
	customers = []string{"", "1-100", "101-1000", "1001-10000", "10001+"}
)

// ProfileStore keeps one profile for each account.
type ProfileStore interface {
	// Profile answers ErrStoreNotFound before the first save.
	Profile(ctx context.Context, ownerID string) (*Profile, error)
	SaveProfile(ctx context.Context, p *Profile) error
	// Profiles answers with those that exist, by account.
	Profiles(ctx context.Context, ownerIDs []string) (map[string]*Profile, error)
}

// Complete says whether there is enough to sell to this company.
func (p Profile) Complete() bool {
	return p.Company != "" && p.Country != "" && p.TaxID != "" && p.Phone != ""
}

// Profile reads who the account is. Before anybody fills it in, it has the name given at
// sign-up.
func (s *Service) Profile(ctx context.Context, ownerID string) (*Profile, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return nil, ErrOwnerRequired
	}
	p, err := s.store.Profile(ctx, ownerID)
	if !errors.Is(err, ErrStoreNotFound) {
		return p, err
	}
	p = &Profile{OwnerID: ownerID}
	account, err := s.store.Account(ctx, ownerID)
	if errors.Is(err, ErrStoreNotFound) {
		return p, nil // The operator's account was not created by sign-up.
	}
	if err != nil {
		return nil, err
	}
	p.Company = account.Company
	return p, nil
}

// SaveProfile checks and stores who the account is.
func (s *Service) SaveProfile(ctx context.Context, ownerID string, p Profile) (*Profile, error) {
	if p.OwnerID = strings.TrimSpace(ownerID); p.OwnerID == "" {
		return nil, ErrOwnerRequired
	}
	p.Company, p.Country = strings.TrimSpace(p.Company), strings.ToUpper(strings.TrimSpace(p.Country))
	if p.Company == "" || len(p.Company) > MaxSignupTextLen {
		return nil, fmt.Errorf("%w: company needs a name of at most %d characters", ErrInvalidRequest, MaxSignupTextLen)
	}
	if len(p.Country) != 2 || strings.Trim(p.Country, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return nil, fmt.Errorf("%w: country must be two letters, as in BR", ErrInvalidRequest)
	}
	p.TaxID = onlyOf(strings.ToUpper(p.TaxID), "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if p.TaxID == "" || len(p.TaxID) > 30 || p.Country == "BR" && !validCPF(p.TaxID) && !validCNPJ(p.TaxID) {
		return nil, fmt.Errorf("%w: tax_id must be a valid CPF or CNPJ, or the company's number in its country", ErrInvalidRequest)
	}
	digits := onlyOf(p.Phone, "0123456789")
	if p.Country == "BR" && !strings.HasPrefix(strings.TrimSpace(p.Phone), "+") {
		digits = "55" + strings.TrimLeft(digits, "0")
	}
	if len(digits) < 8 || len(digits) > 15 || strings.HasPrefix(digits, "55") && len(digits) != 12 && len(digits) != 13 {
		return nil, fmt.Errorf("%w: phone needs its area code, and its country code outside Brazil", ErrInvalidRequest)
	}
	p.Phone = "+" + digits
	if !slices.Contains(segments, p.Segment) || !slices.Contains(customers, p.Customers) {
		return nil, fmt.Errorf("%w: segment must be one of %s, and customers one of %s", ErrInvalidRequest,
			strings.Join(segments[1:], ", "), strings.Join(customers[1:], ", "))
	}
	p.UpdatedAt = s.now()
	if err := s.store.SaveProfile(ctx, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func onlyOf(text, allowed string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(allowed, r) {
			return r
		}
		return -1
	}, text)
}

func validCPF(id string) bool {
	return len(id) == 11 && onlyOf(id, "0123456789") == id && strings.Trim(id, id[:1]) != "" &&
		checkDigit(id[:9], 11) == id[9] && checkDigit(id[:10], 11) == id[10]
}

// validCNPJ takes the numbers with letters that Brazil gives out since July 2026. The two
// check digits are still digits.
func validCNPJ(id string) bool {
	return len(id) == 14 && strings.Trim(id, id[:1]) != "" &&
		checkDigit(id[:12], 9) == id[12] && checkDigit(id[:13], 9) == id[13]
}

// checkDigit weighs each character from the right, from 2 up to heaviest and then again. A
// letter is worth its place in ASCII after the zero.
func checkDigit(body string, heaviest int) byte {
	sum, weight := 0, 2
	for i := len(body) - 1; i >= 0; i-- {
		sum += int(body[i]-'0') * weight
		if weight++; weight > heaviest {
			weight = 2
		}
	}
	if rest := sum % 11; rest >= 2 {
		return byte('0' + 11 - rest)
	}
	return '0'
}
