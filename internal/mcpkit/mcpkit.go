// Package mcpkit is what Tract's MCP servers share: the one a client installs, in
// cmd/tract-mcp, and the one the server answers itself, in internal/assistant.
package mcpkit

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// maxIDLength bounds caller-supplied ids before they are put on the wire.
	maxIDLength = 256
	// maxResultBytes caps what one tool call hands back to the model. A list
	// endpoint with a large limit can return more than a context window holds,
	// and a truncated answer that says so beats a call that silently eats the
	// conversation.
	maxResultBytes = 120 << 10
)

// ReadOnly marks every tool in this server. The spec tells clients to treat
// annotations as untrusted unless they come from a trusted server, but a client
// that does trust them can skip the confirmation prompt — and this server cannot
// move money, so there is nothing to confirm.
func ReadOnly() *mcp.ToolAnnotations {
	closed := false // the domain is one ledger, not the open web
	destructive := false
	return &mcp.ToolAnnotations{
		ReadOnlyHint:    true,
		DestructiveHint: &destructive,
		IdempotentHint:  true,
		OpenWorldHint:   &closed,
	}
}

// Result renders a tool result as indented JSON. The model reads JSON better
// than a prose summary, and it keeps every field the API returned visible
// instead of hiding the one that mattered.
func Result(value any) (*mcp.CallToolResult, any, error) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("encode result: %w", err)
	}
	text := string(encoded)
	if len(text) > maxResultBytes {
		// Cut at a line boundary so the JSON does not end mid-token, and say so:
		// a silent truncation looks like a complete answer with missing data.
		cut := text[:maxResultBytes]
		if idx := strings.LastIndex(cut, "\n"); idx > maxResultBytes/2 {
			cut = cut[:idx]
		}
		// A single line longer than the budget can end inside a multi-byte rune;
		// drop the partial tail so the client still receives valid UTF-8.
		cut = strings.ToValidUTF8(cut, "")
		text = cut + fmt.Sprintf("\n\n[truncated at %d KB — narrow the query with limit/offset or a more specific tool]", maxResultBytes/1024)
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}, nil, nil
}

// Segment validates a caller-supplied id and returns it escaped as a single URL
// path segment. These tools read one object by id, so the id must be exactly
// one segment: a value like ".." or "a/b" would otherwise let the model steer
// the request — and the API key — at a different route on the API host.
func Segment(field, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("%s is required", field)
	}
	if len(value) > maxIDLength {
		return "", fmt.Errorf("%s is longer than %d bytes", field, maxIDLength)
	}
	if value == "." || value == ".." {
		return "", fmt.Errorf("%s is not a valid id", field)
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\?#%`, r) {
			return "", fmt.Errorf("%s contains an invalid character %q", field, r)
		}
	}
	return url.PathEscape(value), nil
}

// Page builds the pagination query shared by the list tools. A negative limit
// or offset is rejected locally (the API answers 400), and the limit is clamped
// to 100 so a model cannot ask for the whole ledger.
func Page(limit, offset, defaultLimit int) (url.Values, error) {
	if limit < 0 {
		return nil, fmt.Errorf("limit must be >= 1")
	}
	if offset < 0 {
		return nil, fmt.Errorf("offset must be >= 0")
	}
	query := url.Values{}
	query.Set("limit", strconv.Itoa(ClampLimit(limit, defaultLimit)))
	query.Set("offset", strconv.Itoa(offset))
	return query, nil
}

// ClampLimit keeps a model from asking for 100000 records and blowing its own
// context window; the API would happily answer.
func ClampLimit(requested, fallback int) int {
	if requested <= 0 {
		return fallback
	}
	if requested > 100 {
		return 100
	}
	return requested
}
