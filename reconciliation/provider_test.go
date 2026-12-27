package reconciliation

import (
	"strings"
	"testing"
)

func TestProviderBaseURLAllowsHTTPSAndLoopbackOnly(t *testing.T) {
	for _, base := range []string{
		"https://api.abacatepay.com",
		"https://api.abacatepay.com/",
		"http://127.0.0.1:8099",
		"http://localhost:8099",
		"http://[::1]:8099",
	} {
		got, err := providerBaseURL("abacatepay", base, "")
		if err != nil {
			t.Fatalf("providerBaseURL(%q) error = %v, want accepted", base, err)
		}
		if strings.HasSuffix(got, "/") {
			t.Fatalf("providerBaseURL(%q) = %q, want trailing slash trimmed", base, got)
		}
	}
	for _, base := range []string{
		"http://api.abacatepay.com",
		"http://127.0.0.1.evil.example:8099",
		"http://10.0.0.5:8099",
		"ftp://127.0.0.1:8099",
		"not a url",
	} {
		if _, err := providerBaseURL("abacatepay", base, ""); err == nil {
			t.Fatalf("providerBaseURL(%q) succeeded, want HTTPS refusal", base)
		}
	}
	got, err := providerBaseURL("abacatepay", "", "https://api.abacatepay.com/")
	if err != nil || got != "https://api.abacatepay.com" {
		t.Fatalf("fallback = (%q, %v), want production URL without slash", got, err)
	}
}
