package billing

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidEmail(t *testing.T) {
	valid := []string{
		"maria@empresa.com.br",
		"joao.silva+teste@sub.empresa.com",
		"a@b.co",
	}
	for _, email := range valid {
		if !ValidEmail(email) {
			t.Errorf("ValidEmail(%q) = false, want true", email)
		}
	}
	invalid := []string{
		"",
		"maria",
		"maria@",
		"@empresa.com",
		"maria@empresa",
		"Maria <maria@empresa.com>",
		"maria silva@empresa.com",
		"maria@empresa.com ",
		"maria@.empresa.com",
		"maria@empresa.com.",
		"maria@@empresa.com",
		strings.Repeat("a", 250) + "@empresa.com",
	}
	for _, email := range invalid {
		if ValidEmail(email) {
			t.Errorf("ValidEmail(%q) = true, want false", email)
		}
	}
}

func TestRegisterAccountNormalizesAndRejectsDuplicates(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc, store, _ := newTestService(t, &now)
	ctx := context.Background()

	account, err := svc.RegisterAccount(ctx, SignupRequest{
		Email:   "  Maria@Empresa.com ",
		Name:    "  Maria Souza ",
		Company: "  Acme Ltda ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(account.AccountID, "acct_") || account.AccountID == "acct_" {
		t.Fatalf("account id = %q", account.AccountID)
	}
	if account.Email != "maria@empresa.com" || account.Name != "Maria Souza" || account.Company != "Acme Ltda" {
		t.Fatalf("account = %+v", account)
	}
	if !account.CreatedAt.Equal(now) {
		t.Fatalf("created_at = %v, want %v", account.CreatedAt, now)
	}

	found, err := store.AccountByEmail(ctx, "MARIA@EMPRESA.COM")
	if err != nil || found.AccountID != account.AccountID {
		t.Fatalf("AccountByEmail = %+v, %v", found, err)
	}
	if got, err := store.Account(ctx, account.AccountID); err != nil || got.Email != account.Email {
		t.Fatalf("Account = %+v, %v", got, err)
	}
	if _, err := store.Account(ctx, "acct_missing"); !errors.Is(err, ErrStoreNotFound) {
		t.Fatalf("missing account err = %v, want ErrStoreNotFound", err)
	}

	// Same email, different case: duplicate.
	_, err = svc.RegisterAccount(ctx, SignupRequest{Email: "MARIA@empresa.com"})
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate err = %v, want ErrEmailTaken", err)
	}

	for name, req := range map[string]SignupRequest{
		"invalid email": {Email: "not-an-email"},
		"long name":     {Email: "novo@empresa.com", Name: strings.Repeat("x", MaxSignupTextLen+1)},
		"long company":  {Email: "novo@empresa.com", Company: strings.Repeat("x", MaxSignupTextLen+1)},
	} {
		if _, err := svc.RegisterAccount(ctx, req); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("%s: err = %v, want ErrInvalidRequest", name, err)
		}
	}

	// Name and company are optional.
	minimal, err := svc.RegisterAccount(ctx, SignupRequest{Email: "dev@empresa.com"})
	if err != nil {
		t.Fatal(err)
	}
	if minimal.Name != "" || minimal.Company != "" {
		t.Fatalf("minimal account = %+v", minimal)
	}
}

func TestSignupEnabledReflectsConfig(t *testing.T) {
	store := NewMemoryStore()
	if NewService(store, Config{}).SignupEnabled() {
		t.Fatal("signup must default to disabled")
	}
	if !NewService(store, Config{SignupEnabled: true}).SignupEnabled() {
		t.Fatal("signup flag not honoured")
	}
}
