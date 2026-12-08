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

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// withSealer installs a key for the duration of a test and restores whatever was
// there before, so one test cannot make another pass by accident.
func withSealer(t *testing.T, material string) {
	t.Helper()
	if _, err := ConfigureSecrets(material); err != nil {
		t.Fatalf("configure: %v", err)
	}
	t.Cleanup(func() {
		if _, err := ConfigureSecrets(""); err != nil {
			t.Fatalf("restore: %v", err)
		}
	})
}

// TestSealerRoundTrip is the base property: what goes in comes back.
func TestSealerRoundTrip(t *testing.T) {
	s, err := NewSealer("uma-chave-qualquer")
	if err != nil {
		t.Fatalf("new sealer: %v", err)
	}

	sealed, err := s.Seal("Bearer tok_live_9f2a")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if !strings.HasPrefix(sealed, sealedPrefix) {
		t.Fatalf("sealed value %q has no prefix", sealed)
	}
	if strings.Contains(sealed, "tok_live") {
		t.Fatalf("the plaintext survived sealing: %q", sealed)
	}

	plain, err := s.Open(sealed)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if plain != "Bearer tok_live_9f2a" {
		t.Fatalf("open = %q, want the original", plain)
	}
}

// TestSealerIsNotDeterministic pins the nonce. Sealing the same token twice must
// produce two different values, or an observer of the column could tell that two
// sources share a credential without reading either.
func TestSealerIsNotDeterministic(t *testing.T) {
	s, _ := NewSealer("chave")
	first, _ := s.Seal("Bearer tok")
	second, _ := s.Seal("Bearer tok")

	if first == second {
		t.Fatalf("sealing is deterministic: %q twice", first)
	}
	for _, v := range []string{first, second} {
		if plain, err := s.Open(v); err != nil || plain != "Bearer tok" {
			t.Fatalf("open(%q) = %q, %v", v, plain, err)
		}
	}
}

// TestSealerRejectsWrongKey covers the case that must not be silent: a value
// sealed with one key and opened with another has to fail, not decrypt into a
// different token.
func TestSealerRejectsWrongKey(t *testing.T) {
	writer, _ := NewSealer("chave-a")
	reader, _ := NewSealer("chave-b")

	sealed, err := writer.Seal("Bearer tok")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := reader.Open(sealed); err == nil {
		t.Fatalf("a different key opened the value")
	}
}

// TestSealerRejectsTamperedValue covers a row edited in the database: the
// authentication tag is the only thing that makes this detectable.
func TestSealerRejectsTamperedValue(t *testing.T) {
	s, _ := NewSealer("chave")
	sealed, _ := s.Seal("Bearer tok")

	// Flip a character near the end, inside the ciphertext.
	tampered := sealed[:len(sealed)-2] + "AA"
	if tampered == sealed {
		tampered = sealed[:len(sealed)-2] + "BB"
	}
	if _, err := s.Open(tampered); err == nil {
		t.Fatalf("a tampered value opened successfully")
	}
}

// TestSealerPassesThroughPlaintext is what makes the scheme deployable without a
// data migration: rows written before sealing existed stay readable.
func TestSealerPassesThroughPlaintext(t *testing.T) {
	s, _ := NewSealer("chave")
	got, err := s.Open("Bearer tok_antigo")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if got != "Bearer tok_antigo" {
		t.Fatalf("open = %q, want it untouched", got)
	}
}

// TestSealedValueWithoutKeyIsAnError is the failure that would otherwise look
// like the provider's fault. Returning the sealed text would send
// "enc:v1:..." as a bearer token and the 401 would point at the provider.
func TestSealedValueWithoutKeyIsAnError(t *testing.T) {
	withSealer(t, "chave-que-existe")
	sealed, err := SealForStorage("Bearer tok")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}

	// Now the process starts without a key, as a misconfigured deployment would.
	if _, err := ConfigureSecrets(""); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if _, err := OpenFromStorage(sealed); !errors.Is(err, ErrNoSealingKey) {
		t.Fatalf("err = %v, want ErrNoSealingKey", err)
	}
	// And it must not hand back the sealed text as if it were the credential.
	if plain, err := OpenFromStorage(sealed); err == nil && strings.HasPrefix(plain, sealedPrefix) {
		t.Fatalf("the sealed value was returned as a credential")
	}
}

// TestConfigureSecretsWithoutKeyWarnsAndKeepsWorking is the compatibility
// promise: an upgrade that adds a variable must not stop an existing deployment
// from saving sources.
func TestConfigureSecretsWithoutKeyWarnsAndKeepsWorking(t *testing.T) {
	warning, err := ConfigureSecrets("")
	if err != nil {
		t.Fatalf("configure: %v", err)
	}
	if warning == "" {
		t.Fatalf("a deployment without a key must be told, not left to guess")
	}

	sealed, err := SealForStorage("Bearer tok")
	if err != nil {
		t.Fatalf("seal without a key must not fail: %v", err)
	}
	if sealed != "Bearer tok" {
		t.Fatalf("value = %q, want it stored as-is when no key exists", sealed)
	}

	plain, err := OpenFromStorage("Bearer tok")
	if err != nil || plain != "Bearer tok" {
		t.Fatalf("open = %q, %v", plain, err)
	}
}

// TestSourceCredentialsAreSealedAtRest walks the store, which is where the
// protection actually has to happen.
func TestSourceCredentialsAreSealedAtRest(t *testing.T) {
	withSealer(t, "chave-de-teste")
	ctx := context.Background()
	store := NewMemoryStore()

	src := closeSource()
	src.Kind = KindHTTP
	src.Config = SourceConfig{
		URL:          "https://api.provedor.com/v1/statement",
		Headers:      map[string]string{"Authorization": "Bearer tok_live_9f2a"},
		AllowedHosts: []string{"api.provedor.com"},
	}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save: %v", err)
	}

	// What is stored is sealed.
	store.mu.Lock()
	raw := store.sources[src.ID].Config.Headers["Authorization"]
	store.mu.Unlock()
	if !IsSealed(raw) {
		t.Fatalf("stored value %q is not sealed", raw)
	}
	if strings.Contains(raw, "tok_live") {
		t.Fatalf("the token is readable in the store: %q", raw)
	}

	// What comes out is usable.
	read, err := store.Source(ctx, src.ID)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if read.Config.Headers["Authorization"] != "Bearer tok_live_9f2a" {
		t.Fatalf("read = %q, want the plaintext credential", read.Config.Headers["Authorization"])
	}

	// The caller's own object was not mutated into a sealed state.
	if src.Config.Headers["Authorization"] != "Bearer tok_live_9f2a" {
		t.Fatalf("SaveSource sealed the caller's object in place")
	}
}

// TestSourceListOpensCredentialsToo checks the listing path, which is easy to
// forget and would hand a pull a sealed token.
func TestSourceListOpensCredentialsToo(t *testing.T) {
	withSealer(t, "chave-de-teste")
	ctx := context.Background()
	store := NewMemoryStore()

	src := closeSource()
	src.Config = SourceConfig{Headers: map[string]string{"Authorization": "Bearer tok"}}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save: %v", err)
	}

	list, err := store.Sources(ctx, false, 0, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("len = %d, want 1", len(list))
	}
	if list[0].Config.Headers["Authorization"] != "Bearer tok" {
		t.Fatalf("listed credential = %q, want plaintext", list[0].Config.Headers["Authorization"])
	}
}
