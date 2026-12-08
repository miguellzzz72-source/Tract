/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package reconciliation

// Sealing of provider credentials at rest.
//
// A source's headers carry the provider's token, and they are stored in the
// source's configuration. Redaction keeps them out of HTTP responses; this keeps
// them out of a database dump, a backup, a read replica, or a support session
// with a psql prompt open.
//
// The format is deliberately self-describing. A sealed value is
//
//	enc:v1:<base64(nonce || ciphertext)>
//
// and a value without that prefix is read as plaintext. That single decision
// avoids a data migration: rows written before this existed keep working, and
// they are sealed the next time the source is written. A migration that had to
// encrypt in place could not run inside SQL anyway — the key lives in the
// process, not in the database.
//
// The key comes from TRACT_RECON_SECRET_KEY. When that is absent the key is
// derived from TokenizationSecret, and when that is absent too nothing is sealed
// and the caller is told. Degrading rather than refusing keeps every existing
// deployment running: an Apache-2.0 ledger that stops accepting writes because a
// new environment variable appeared would be a worse failure than a plaintext
// token in a database the operator already controls.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// sealedPrefix marks a value this package produced. The version is part of it so
// a future change of algorithm can be recognised instead of misread as garbage.
const sealedPrefix = "enc:v1:"

// ErrNoSealingKey reports that no key is configured, so a credential cannot be
// protected. It is a warning to the caller, not a failure of the write.
var ErrNoSealingKey = errors.New("reconciliation: no sealing key configured")

// Sealer encrypts and decrypts credential values with AES-256-GCM.
//
// GCM rather than a plain block cipher because a token is small and the
// authentication tag is the point: a value that has been tampered with in the
// database must fail to open, not decrypt into a different token.
type Sealer struct {
	aead cipher.AEAD
}

// NewSealer builds a sealer from raw key material of any length.
//
// The material is hashed rather than used directly: AES-256 needs exactly 32
// bytes, and a passphrase, an env var with trailing whitespace, or a base64
// string all arrive in different shapes. Hashing normalises them without asking
// the operator to produce a key of exactly the right size.
func NewSealer(material string) (*Sealer, error) {
	if strings.TrimSpace(material) == "" {
		return nil, ErrNoSealingKey
	}
	sum := sha256.Sum256([]byte(material))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, fmt.Errorf("reconciliation: build cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("reconciliation: build aead: %w", err)
	}
	return &Sealer{aead: aead}, nil
}

// Seal encrypts a value and returns it with its prefix.
//
// An empty value is returned unchanged: a header with no value has nothing to
// protect, and sealing it would turn "absent" into "present but empty" for
// whoever reads the row.
func (s *Sealer) Seal(plain string) (string, error) {
	if s == nil || s.aead == nil {
		return "", ErrNoSealingKey
	}
	if plain == "" {
		return "", nil
	}

	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("reconciliation: read nonce: %w", err)
	}
	sealed := s.aead.Seal(nonce, nonce, []byte(plain), nil)
	return sealedPrefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open decrypts a value produced by Seal.
//
// A value without the prefix is returned as-is. That is what makes the scheme
// compatible with rows written before it existed, and it is also the only
// behaviour that lets a deployment add a key without a backfill.
func (s *Sealer) Open(value string) (string, error) {
	if !strings.HasPrefix(value, sealedPrefix) {
		return value, nil
	}
	if s == nil || s.aead == nil {
		// The row is sealed and this process has no key. Returning the sealed
		// text would send "enc:v1:..." to the provider as a bearer token, and
		// the 401 would point at the provider instead of at the configuration.
		return "", fmt.Errorf("%w: the stored credential is sealed but no key is configured",
			ErrNoSealingKey)
	}

	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(value, sealedPrefix))
	if err != nil {
		return "", fmt.Errorf("reconciliation: decode sealed value: %w", err)
	}
	nonceSize := s.aead.NonceSize()
	if len(raw) < nonceSize {
		return "", fmt.Errorf("reconciliation: sealed value is too short")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plain, err := s.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		// A wrong key and a tampered row land here together, and both mean the
		// credential is unusable. Saying so beats letting GCM's message escape,
		// which reads like a programming error rather than a key mismatch.
		return "", fmt.Errorf("reconciliation: cannot open sealed value: wrong key or tampered data")
	}
	return string(plain), nil
}

// IsSealed reports whether a stored value carries the prefix.
func IsSealed(value string) bool {
	return strings.HasPrefix(value, sealedPrefix)
}

// The package-level sealer.
//
// A package variable rather than a field on each store, because the stores are
// constructed in several places (the API, the CLI, the tests) and threading a key
// through every signature would touch call sites that have nothing to do with
// credentials. It is written once during start-up and read afterwards.
var (
	sealerMu sync.RWMutex
	sealer   *Sealer
	// sealingWarning is the one-line explanation of why values are not sealed,
	// kept so a caller can surface it instead of leaving the operator to guess.
	sealingWarning string
)

// ConfigureSecrets installs the key used to seal credentials.
//
// It returns a warning when no key could be derived, and no error: a deployment
// that has always stored tokens in plaintext must keep working after an upgrade.
// The warning is the contract — whoever starts the process decides whether to
// log it, and it is better than a silent downgrade.
func ConfigureSecrets(material string) (warning string, err error) {
	s, err := NewSealer(material)
	if err != nil {
		sealerMu.Lock()
		sealer = nil
		sealingWarning = "no credential sealing key configured: provider tokens are stored in plaintext"
		sealerMu.Unlock()
		return sealingWarning, nil
	}

	sealerMu.Lock()
	sealer = s
	sealingWarning = ""
	sealerMu.Unlock()
	return "", nil
}

// currentSealer returns the installed sealer, which may be nil.
func currentSealer() *Sealer {
	sealerMu.RLock()
	defer sealerMu.RUnlock()
	return sealer
}

// SealForStorage encrypts a header value if a key is available.
//
// Without a key the value is stored as it is, and that is a deliberate choice
// rather than an oversight: see the package comment. The alternative — refusing
// the write — would break every deployment that upgrades without reading the
// changelog, and a reconciliation module that cannot save a source is worse than
// one that saves it unprotected and says so.
func SealForStorage(value string) (string, error) {
	s := currentSealer()
	if s == nil {
		return value, nil
	}
	return s.Seal(value)
}

// OpenFromStorage decrypts a header value if it was sealed.
func OpenFromStorage(value string) (string, error) {
	if !IsSealed(value) {
		return value, nil
	}
	return currentSealer().Open(value)
}

// sealHeaders returns a copy of the headers with every value sealed.
func sealHeaders(headers map[string]string) (map[string]string, error) {
	if len(headers) == 0 {
		return headers, nil
	}
	out := make(map[string]string, len(headers))
	for k, v := range headers {
		sealed, err := SealForStorage(v)
		if err != nil {
			return nil, err
		}
		out[k] = sealed
	}
	return out, nil
}

// openHeaders returns a copy of the headers with every value decrypted.
func openHeaders(headers map[string]string) (map[string]string, error) {
	if len(headers) == 0 {
		return headers, nil
	}
	out := make(map[string]string, len(headers))
	for k, v := range headers {
		plain, err := OpenFromStorage(v)
		if err != nil {
			return nil, fmt.Errorf("%w: header %s", err, k)
		}
		out[k] = plain
	}
	return out, nil
}
