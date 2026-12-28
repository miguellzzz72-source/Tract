package billing

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// License tokens are how a self-hosted deployment proves it paid for the right
// to run in production. They are signed with Ed25519 and verified offline, so
// an air-gapped install never has to phone home to check its own license.
//
// The token is three dot-separated parts: a version tag, the base64url claims,
// and the base64url signature over "<version>.<claims>". The version tag is
// signed too, which is what stops an old verifier from accepting a token that
// a future format gives a different meaning.
const licenseVersion = "trlic1"

// LicenseClaims is the signed body of a license token.
type LicenseClaims struct {
	Version             int       `json:"v"`
	LicenseID           string    `json:"jti"`
	OwnerID             string    `json:"sub"`
	PlanID              string    `json:"plan"`
	PlanName            string    `json:"plan_name,omitempty"`
	Features            []string  `json:"features,omitempty"`
	IncludedLines       int64     `json:"included_lines"`
	OveragePerLineCents int64     `json:"overage_per_line_cents,omitempty"`
	IssuedAt            time.Time `json:"iat"`
	ExpiresAt           time.Time `json:"exp"`
}

// GenerateKeyPair creates a fresh Ed25519 key pair for license signing.
func GenerateKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate license key: %w", err)
	}
	return pub, priv, nil
}

// EncodeKey renders key bytes as hex for configuration and the CLI.
func EncodeKey(key []byte) string {
	return hex.EncodeToString(key)
}

// ParsePrivateKey decodes a hex-encoded Ed25519 private key. It accepts both
// the 64-byte form (seed + public key, what ed25519.GenerateKey returns) and
// the 32-byte seed.
func ParsePrivateKey(value string) (ed25519.PrivateKey, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(value))
	if err != nil {
		return nil, fmt.Errorf("%w: private key is not valid hex", ErrLicenseUnavailable)
	}
	switch len(raw) {
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(raw), nil
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(raw), nil
	default:
		return nil, fmt.Errorf("%w: private key must be 32 or 64 bytes", ErrLicenseUnavailable)
	}
}

// ParsePublicKey decodes a hex-encoded Ed25519 public key.
func ParsePublicKey(value string) (ed25519.PublicKey, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(value))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: public key must be %d hex-encoded bytes", ErrLicenseUnavailable, ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

// SignLicense encodes and signs claims. The caller owns the license id and
// timestamps; the function refuses claims that would produce a token nobody
// can verify.
func SignLicense(privateKey ed25519.PrivateKey, claims LicenseClaims) (string, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return "", ErrLicenseUnavailable
	}
	if claims.LicenseID == "" {
		return "", fmt.Errorf("%w: license id is required", ErrInvalidRequest)
	}
	if strings.TrimSpace(claims.OwnerID) == "" {
		return "", ErrOwnerRequired
	}
	if !claims.ExpiresAt.After(claims.IssuedAt) {
		return "", fmt.Errorf("%w: expiry must be after issue time", ErrInvalidRequest)
	}
	claims.Version = 1
	claims.IssuedAt = claims.IssuedAt.UTC()
	claims.ExpiresAt = claims.ExpiresAt.UTC()

	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("encode license claims: %w", err)
	}
	signed := licenseVersion + "." + base64.RawURLEncoding.EncodeToString(payload)
	sig := ed25519.Sign(privateKey, []byte(signed))
	return signed + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifyLicense checks the signature and expiry of a token and returns its
// claims. ErrLicenseExpired is returned alongside valid claims so callers that
// want to show "expired on <date>" can; the token is still rejected.
func VerifyLicense(publicKey ed25519.PublicKey, token string, now time.Time) (LicenseClaims, error) {
	var claims LicenseClaims
	if len(publicKey) != ed25519.PublicKeySize {
		return claims, ErrLicenseUnavailable
	}
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 || parts[0] != licenseVersion {
		return claims, fmt.Errorf("%w: unrecognized token format", ErrLicenseInvalid)
	}
	signed := parts[0] + "." + parts[1]
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return claims, fmt.Errorf("%w: malformed signature", ErrLicenseInvalid)
	}
	if !ed25519.Verify(publicKey, []byte(signed), sig) {
		return claims, ErrLicenseWrongKey
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims, fmt.Errorf("%w: malformed claims", ErrLicenseInvalid)
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return claims, fmt.Errorf("%w: unreadable claims", ErrLicenseInvalid)
	}
	if claims.Version != 1 || strings.TrimSpace(claims.OwnerID) == "" {
		return claims, fmt.Errorf("%w: incomplete claims", ErrLicenseInvalid)
	}
	if _, ok := PlanByID(claims.PlanID); !ok && claims.PlanID != "" {
		return claims, fmt.Errorf("%w: unknown plan %q", ErrLicenseInvalid, claims.PlanID)
	}
	if !claims.ExpiresAt.After(now.UTC()) {
		return claims, ErrLicenseExpired
	}
	return claims, nil
}

// NewLicenseID returns a random identifier for a license token.
func NewLicenseID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("lic_%d", time.Now().UnixNano())
	}
	return "lic_" + hex.EncodeToString(b[:])
}
