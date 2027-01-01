package mcpkit

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSegment(t *testing.T) {
	valid := map[string]string{
		"bal_1":   "bal_1",
		"tx-2":    "tx-2",
		"a.b":     "a.b",
		"order 7": "order%207",
	}
	for raw, want := range valid {
		got, err := Segment("id", raw)
		if err != nil {
			t.Errorf("Segment(%q): %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("Segment(%q) = %q, want %q", raw, got, want)
		}
	}

	invalid := []string{
		"",
		"   ",
		".",
		"..",
		"a/b",
		`a\b`,
		"a?b",
		"a#b",
		"a%2Fb",
		"a\nb",
		"a\x7fb",
		strings.Repeat("a", maxIDLength+1),
	}
	for _, raw := range invalid {
		if _, err := Segment("id", raw); err == nil {
			t.Errorf("Segment(%q) was accepted, want an error", raw)
		}
	}
}

func TestPage(t *testing.T) {
	query, err := Page(0, 0, 10)
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if query.Get("limit") != "10" || query.Get("offset") != "0" {
		t.Errorf("defaults = %v, want limit=10 offset=0", query)
	}
	if query, err = Page(50, 5, 10); err != nil {
		t.Fatalf("page: %v", err)
	}
	if query.Get("limit") != "50" || query.Get("offset") != "5" {
		t.Errorf("explicit page = %v, want limit=50 offset=5", query)
	}
	if query, err = Page(100000, 0, 20); err != nil {
		t.Fatalf("page: %v", err)
	}
	if query.Get("limit") != "100" {
		t.Errorf("oversized limit = %s, want it clamped to 100", query.Get("limit"))
	}
	if _, err := Page(-1, 0, 10); err == nil {
		t.Error("a negative limit must be rejected")
	}
	if _, err := Page(0, -1, 10); err == nil {
		t.Error("a negative offset must be rejected")
	}
}

func TestSegmentRejectsPathInjection(t *testing.T) {
	for _, bad := range []string{"", "   ", "../etc", "a/b", "a\\b", "a?b", "a#b", "a%2fb"} {
		if _, err := Segment("id", bad); err == nil {
			t.Errorf("Segment(%q) should be refused", bad)
		}
	}
	if got, err := Segment("id", "bal_123"); err != nil || got != "bal_123" {
		t.Errorf("Segment(bal_123) = (%q, %v)", got, err)
	}
}

func TestClampLimit(t *testing.T) {
	if got := ClampLimit(0, 20); got != 20 {
		t.Errorf("ClampLimit(0,20) = %d, want the fallback", got)
	}
	if got := ClampLimit(100000, 20); got != 100 {
		t.Errorf("ClampLimit(100000,20) = %d, want 100", got)
	}
	if got := ClampLimit(30, 20); got != 30 {
		t.Errorf("ClampLimit(30,20) = %d, want 30", got)
	}
}

func TestTextResultTruncatesOnAValidUTF8Boundary(t *testing.T) {
	// A single long line has no newline in the second half to cut at; the raw
	// byte cut must still not split a multi-byte rune.
	value := map[string]any{"note": strings.Repeat("é", maxResultBytes)}
	result, _, err := Result(value)
	if err != nil {
		t.Fatalf("textResult: %v", err)
	}
	text := result.Content[0].(*mcp.TextContent).Text
	if !utf8.ValidString(text) {
		t.Fatal("truncated result is not valid UTF-8")
	}
	if !strings.Contains(text, "[truncated at") {
		t.Fatal("truncated result is missing the truncation note")
	}
	if len(text) > maxResultBytes+256 {
		t.Fatalf("truncated result is %d bytes, want about %d", len(text), maxResultBytes)
	}
}
