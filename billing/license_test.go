package billing

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestLicenseSignVerifyRoundTrip(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	// Keys survive the hex encoding used in configuration.
	parsedPriv, err := ParsePrivateKey(EncodeKey(priv))
	if err != nil {
		t.Fatal(err)
	}
	parsedPub, err := ParsePublicKey(EncodeKey(pub))
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	claims := LicenseClaims{
		LicenseID:     NewLicenseID(),
		OwnerID:       "acct_1",
		PlanID:        PlanPro,
		IncludedLines: 50000,
		IssuedAt:      now,
		ExpiresAt:     now.Add(30 * 24 * time.Hour),
	}
	token, err := SignLicense(parsedPriv, claims)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(token, licenseVersion+".") {
		t.Fatalf("token %q lacks version prefix", token)
	}
	got, err := VerifyLicense(parsedPub, token, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got.OwnerID != "acct_1" || got.PlanID != PlanPro || got.IncludedLines != 50000 || got.LicenseID != claims.LicenseID {
		t.Fatalf("claims = %+v", got)
	}
}

func TestLicenseRejectsTamperingExpiryAndWrongKey(t *testing.T) {
	pub, priv, _ := GenerateKeyPair()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	claims := LicenseClaims{LicenseID: "lic_1", OwnerID: "acct", PlanID: PlanPro, IncludedLines: 50000, IssuedAt: now, ExpiresAt: now.Add(time.Hour)}
	token, err := SignLicense(priv, claims)
	if err != nil {
		t.Fatal(err)
	}

	parts := strings.Split(token, ".")
	tampered := parts[0] + "." + parts[1][:len(parts[1])-2] + "AA." + parts[2]
	if _, err := VerifyLicense(pub, tampered, now); !errors.Is(err, ErrLicenseWrongKey) && !errors.Is(err, ErrLicenseInvalid) {
		t.Fatalf("tampered claims err = %v, want signature or format rejection", err)
	}
	badSig := parts[0] + "." + parts[1] + "." + strings.Repeat("A", len(parts[2]))
	if _, err := VerifyLicense(pub, badSig, now); !errors.Is(err, ErrLicenseInvalid) && !errors.Is(err, ErrLicenseWrongKey) {
		t.Fatalf("bad signature err = %v", err)
	}
	if _, err := VerifyLicense(pub, token, now.Add(2*time.Hour)); !errors.Is(err, ErrLicenseExpired) {
		t.Fatalf("expired err = %v, want ErrLicenseExpired", err)
	}
	otherPub, _, _ := GenerateKeyPair()
	if _, err := VerifyLicense(otherPub, token, now); !errors.Is(err, ErrLicenseWrongKey) {
		t.Fatalf("wrong key err = %v, want ErrLicenseWrongKey", err)
	}
	if _, err := VerifyLicense(pub, "not-a-token", now); !errors.Is(err, ErrLicenseInvalid) {
		t.Fatalf("garbage err = %v", err)
	}
}

func TestSignLicenseValidatesClaims(t *testing.T) {
	_, priv, _ := GenerateKeyPair()
	now := time.Now().UTC()
	cases := map[string]LicenseClaims{
		"missing id":    {OwnerID: "acct", PlanID: PlanPro, IssuedAt: now, ExpiresAt: now.Add(time.Hour)},
		"missing owner": {LicenseID: "lic", PlanID: PlanPro, IssuedAt: now, ExpiresAt: now.Add(time.Hour)},
		"bad expiry":    {LicenseID: "lic", OwnerID: "acct", PlanID: PlanPro, IssuedAt: now, ExpiresAt: now},
	}
	for name, c := range cases {
		if _, err := SignLicense(priv, c); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := SignLicense(nil, LicenseClaims{LicenseID: "lic", OwnerID: "a", IssuedAt: now, ExpiresAt: now.Add(time.Hour)}); !errors.Is(err, ErrLicenseUnavailable) {
		t.Errorf("nil key err = %v", err)
	}
}

func TestParseKeysRejectGarbage(t *testing.T) {
	if _, err := ParsePrivateKey("zz"); !errors.Is(err, ErrLicenseUnavailable) {
		t.Errorf("bad hex private key err = %v", err)
	}
	if _, err := ParsePrivateKey(hex.EncodeToString(make([]byte, 10))); !errors.Is(err, ErrLicenseUnavailable) {
		t.Errorf("short private key err = %v", err)
	}
	if _, err := ParsePublicKey("abcd"); !errors.Is(err, ErrLicenseUnavailable) {
		t.Errorf("short public key err = %v", err)
	}
}
