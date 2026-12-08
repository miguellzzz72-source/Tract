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

import "testing"

// TestSourceConfigRedactedMasksValuesNotNames checks the shape of a redacted
// configuration: an operator has to see *that* a credential is configured, and
// must not see what it is.
func TestSourceConfigRedactedMasksValuesNotNames(t *testing.T) {
	cfg := SourceConfig{
		URL:          "https://api.provedor.com/statement",
		Headers:      map[string]string{"Authorization": "Bearer tok_live_9f2a", "X-Api-Key": "k_77"},
		AllowedHosts: []string{"api.provedor.com"},
	}

	got := cfg.Redacted()

	if got.URL != cfg.URL {
		t.Fatalf("url = %q, want it untouched", got.URL)
	}
	if len(got.Headers) != 2 {
		t.Fatalf("headers = %v, want both names kept", got.Headers)
	}
	for name, value := range got.Headers {
		if value != SecretMask {
			t.Fatalf("header %s = %q, want it masked", name, value)
		}
	}
	if _, ok := got.Headers["Authorization"]; !ok {
		t.Fatalf("the name Authorization must survive redaction")
	}

	// Redaction must not touch what is stored: the same pointer is read by the
	// pull path, and blanking it in place would break the next fetch.
	if cfg.Headers["Authorization"] != "Bearer tok_live_9f2a" {
		t.Fatalf("redaction mutated the original config")
	}
}

// TestSourceConfigRedactedWithoutHeaders covers the common case: nothing to hide
// and nothing invented.
func TestSourceConfigRedactedWithoutHeaders(t *testing.T) {
	cfg := SourceConfig{URL: "https://api.provedor.com/x", AllowedHosts: []string{"api.provedor.com"}}
	got := cfg.Redacted()
	if got.Headers != nil {
		t.Fatalf("headers = %v, want nil", got.Headers)
	}
	if len(got.AllowedHosts) != 1 {
		t.Fatalf("allowed hosts = %v, want them kept", got.AllowedHosts)
	}
}

// TestSourceConfigMergeSecretsKeepsStoredValue is the half of redaction that is
// easy to forget. A client reads a source, edits its name, sends the object
// back: the masked value means "unchanged", and writing it literally would
// replace a working token with eight asterisks.
func TestSourceConfigMergeSecretsKeepsStoredValue(t *testing.T) {
	stored := SourceConfig{
		URL:     "https://api.provedor.com/statement",
		Headers: map[string]string{"Authorization": "Bearer tok_live_9f2a"},
	}
	submitted := SourceConfig{
		URL:     "https://api.provedor.com/statement",
		Headers: map[string]string{"Authorization": SecretMask},
	}

	got := submitted.MergeSecrets(stored)

	if got.Headers["Authorization"] != "Bearer tok_live_9f2a" {
		t.Fatalf("header = %q, want the stored credential kept", got.Headers["Authorization"])
	}
	if submitted.Headers["Authorization"] != SecretMask {
		t.Fatalf("merge mutated the submitted config")
	}
}

// TestSourceConfigMergeSecretsAcceptsNewValue checks the other direction: a real
// value replaces the stored one, because rotating a credential has to be
// possible.
func TestSourceConfigMergeSecretsAcceptsNewValue(t *testing.T) {
	stored := SourceConfig{Headers: map[string]string{"Authorization": "Bearer old"}}
	submitted := SourceConfig{Headers: map[string]string{"Authorization": "Bearer new"}}

	got := submitted.MergeSecrets(stored)

	if got.Headers["Authorization"] != "Bearer new" {
		t.Fatalf("header = %q, want the new credential", got.Headers["Authorization"])
	}
}

// TestSourceConfigMergeSecretsDropsUnknownMask covers a masked name the stored
// source does not have. Keeping the mask would produce a source that fails at
// pull time with a credential that looks configured; keeping nothing is honest.
func TestSourceConfigMergeSecretsDropsUnknownMask(t *testing.T) {
	stored := SourceConfig{Headers: map[string]string{"Authorization": "Bearer tok"}}
	submitted := SourceConfig{Headers: map[string]string{"X-Novo": SecretMask}}

	got := submitted.MergeSecrets(stored)

	if _, ok := got.Headers["X-Novo"]; ok {
		t.Fatalf("headers = %v, a masked unknown name must not be stored", got.Headers)
	}
}

// TestSecretMaskRoundTrip pins the property the two directions share: what a
// response emits is exactly what an update recognises.
func TestSecretMaskRoundTrip(t *testing.T) {
	cfg := SourceConfig{Headers: map[string]string{"Authorization": "Bearer tok"}}
	emitted := cfg.Redacted().Headers["Authorization"]

	if !IsMasked(emitted) {
		t.Fatalf("the value a response emits (%q) is not recognised as a mask", emitted)
	}
	if IsMasked("Bearer tok") {
		t.Fatalf("a real credential was mistaken for a mask")
	}
	if IsMasked("") {
		t.Fatalf("an empty value was mistaken for a mask")
	}
}
