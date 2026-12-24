// Command tract-mcp exposes the Tract ledger to a model over MCP.
//
// It is deliberately read-only. A ledger is money, and an agent that can write
// is a liability: every tool here is a GET. The value is in explanation, not in
// mutation — "why is this balance this number", "where did this money come
// from", "why did this item not reconcile" are all reads.
//
// It talks to the HTTP API rather than the database on purpose: the invariants
// stay enforced by the API, the audit trail is the same one operators see, and
// the agent never receives a database credential. The only secret involved is a
// scoped API key.
//
//	TRACT_API_URL=http://127.0.0.1:5004 TRACT_API_KEY=... tract-mcp
//
// The transport is stdio, so it plugs into any MCP client that can spawn a
// process. stdout belongs to the protocol; every diagnostic goes to stderr.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/time/rate"
)

const (
	defaultAPIURL = "http://127.0.0.1:5004"
	// apiTimeout bounds one tool call. A ledger read is fast; a call that hangs
	// is a broken deployment, not a slow query worth waiting on.
	apiTimeout = 20 * time.Second
	// maxBodySize bounds a successful response. A result larger than this is a
	// broken deployment; truncating it would hand the model invalid JSON, so it
	// is reported as an error instead.
	maxBodySize = 4 << 20
	// maxErrorBody bounds how much of an error body reaches the model. The API
	// answers JSON, but a proxy in front of it can return a multi-megabyte HTML
	// page, and echoing that into a tool error burns context for no reason.
	maxErrorBody = 2 << 10
	// maxIDLength bounds caller-supplied ids before they are put on the wire.
	maxIDLength = 256
	// keyHeader is what the API expects. Kept in sync with api/middleware.
	keyHeader = "X-Tract-Key"
	// maxResultBytes caps what one tool call hands back to the model. A list
	// endpoint with a large limit can return more than a context window holds,
	// and a truncated answer that says so beats a call that silently eats the
	// conversation.
	maxResultBytes = 120 << 10
	// callLimit protects the API from a model that decides to loop. The spec asks
	// servers to rate limit tool invocations; this is the cheapest honest version.
	callLimit = 10
	callBurst = 20
)

// readOnly marks every tool in this server. The spec tells clients to treat
// annotations as untrusted unless they come from a trusted server, but a client
// that does trust them can skip the confirmation prompt — and this server cannot
// move money, so there is nothing to confirm.
func readOnly() *mcp.ToolAnnotations {
	closed := false // the domain is one ledger, not the open web
	destructive := false
	return &mcp.ToolAnnotations{
		ReadOnlyHint:    true,
		DestructiveHint: &destructive,
		IdempotentHint:  true,
		OpenWorldHint:   &closed,
	}
}

// apiClient is the only way this process reaches Tract.
type apiClient struct {
	baseURL string
	key     string
	http    *http.Client
	limiter *rate.Limiter
}

func newAPIClient(baseURL, key string) (*apiClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("TRACT_API_URL is not a URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("TRACT_API_URL must be http or https, got %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("TRACT_API_URL must include a host, got %q", baseURL)
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("TRACT_API_URL must not contain credentials, a query or a fragment: %q", baseURL)
	}
	if parsed.Scheme == "http" && !isLoopback(parsed.Hostname()) {
		// An API key over cleartext to a remote host is a credential on the wire.
		return nil, fmt.Errorf("TRACT_API_URL uses http for a non-local host (%s); use https", parsed.Host)
	}
	return &apiClient{
		baseURL: baseURL,
		key:     key,
		http: &http.Client{
			Timeout:       apiTimeout,
			CheckRedirect: refuseRedirects,
		},
		limiter: rate.NewLimiter(rate.Limit(callLimit), callBurst),
	}, nil
}

// refuseRedirects stops the client from following a 3xx. net/http strips
// Authorization on a cross-host redirect but forwards custom headers, so
// following one would replay X-Tract-Key at a host of the redirect's choosing.
func refuseRedirects(req *http.Request, _ []*http.Request) error {
	return fmt.Errorf("refusing to follow redirect to %s", req.URL.Redacted())
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	// Hostname() strips the brackets around IPv6 literals, and this covers the
	// whole 127.0.0.0/8 block, not just 127.0.0.1.
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// get performs one authenticated GET and returns the decoded JSON.
//
// A non-2xx is returned as an error carrying the API's own message, so the model
// sees "balance not found" instead of an empty object it might invent around.
func (c *apiClient) get(ctx context.Context, path string, query url.Values) (any, error) {
	if c.limiter != nil {
		if err := c.limiter.Wait(ctx); err != nil {
			return nil, fmt.Errorf("rate limited before reaching the API: %w", err)
		}
	}
	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	if c.key != "" {
		request.Header.Set(keyHeader, c.key)
	}
	request.Header.Set("Accept", "application/json")

	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call Tract API: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		detail, readErr := errorDetail(response.Body)
		if readErr != nil {
			return nil, fmt.Errorf("Tract API returned %d (reading body: %v)", response.StatusCode, readErr)
		}
		return nil, fmt.Errorf("Tract API returned %d: %s", response.StatusCode, detail)
	}

	body, err := readBody(response.Body, maxBodySize)
	if err != nil {
		return nil, err
	}
	// Decode through json.Unmarshal first so trailing garbage is still rejected,
	// then decode with UseNumber. Balances are *big.Int on the wire; decoding a
	// JSON number into float64 silently rounds anything past 2^53, which would
	// report the wrong balance for large amounts.
	var raw json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	var decoded any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return decoded, nil
}

// readBody reads at most limit bytes and fails loudly when the response is
// larger. Silently truncating would turn a big payload into a JSON syntax error
// that blames the wrong thing.
func readBody(r io.Reader, limit int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("Tract API response exceeds %d bytes", limit)
	}
	return body, nil
}

// errorDetail renders a bounded excerpt of a non-2xx body for the tool error.
func errorDetail(r io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxErrorBody+1))
	if err != nil {
		return "", err
	}
	truncated := len(raw) > maxErrorBody
	if truncated {
		raw = raw[:maxErrorBody]
	}
	text := strings.TrimSpace(strings.ToValidUTF8(string(raw), "�"))
	if truncated {
		text += "…"
	}
	return text, nil
}

// textResult renders a tool result as indented JSON. The model reads JSON better
// than a prose summary, and it keeps every field the API returned visible
// instead of hiding the one that mattered.
func textResult(value any) (*mcp.CallToolResult, any, error) {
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

// fetch performs one authenticated GET and renders it as the tool result. Every
// tool here is "GET one URL, return its JSON", so the error and rendering
// handling lives in one place instead of ten.
func fetch(ctx context.Context, client *apiClient, path string, query url.Values) (*mcp.CallToolResult, any, error) {
	result, err := client.get(ctx, path, query)
	if err != nil {
		return nil, nil, err
	}
	return textResult(result)
}

// ---------------------------------------------------------------- validation

// segment validates a caller-supplied id and returns it escaped as a single URL
// path segment. These tools read one object by id, so the id must be exactly
// one segment: a value like ".." or "a/b" would otherwise let the model steer
// the request — and the API key — at a different route on the API host.
func segment(field, raw string) (string, error) {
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

// instantaneous validates a timestamp the same way the API does, so a typo is
// answered here instead of by a round-trip that returns the API's 400.
func instantaneous(field, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("%s is required", field)
	}
	if _, err := time.Parse(time.RFC3339, value); err != nil {
		return "", fmt.Errorf("%s must be an RFC3339 instant, e.g. 2026-12-01T00:00:00Z", field)
	}
	return value, nil
}

// page builds the pagination query shared by the list tools. A negative limit
// or offset is rejected locally (the API answers 400), and the limit is clamped
// to 100 so a model cannot ask for the whole ledger.
func page(limit, offset, defaultLimit int) (url.Values, error) {
	if limit < 0 {
		return nil, fmt.Errorf("limit must be >= 1")
	}
	if offset < 0 {
		return nil, fmt.Errorf("offset must be >= 0")
	}
	query := url.Values{}
	query.Set("limit", strconv.Itoa(clampLimit(limit, defaultLimit)))
	query.Set("offset", strconv.Itoa(offset))
	return query, nil
}

// ---------------------------------------------------------------- tool args

type listBalancesArgs struct {
	Limit      int    `json:"limit,omitempty" jsonschema:"maximum records to return, defaults to 10, max 100"`
	Offset     int    `json:"offset,omitempty" jsonschema:"records to skip for pagination"`
	Currency   string `json:"currency,omitempty" jsonschema:"filter by ISO currency code, e.g. BRL"`
	LedgerID   string `json:"ledger_id,omitempty" jsonschema:"filter by ledger id"`
	IdentityID string `json:"identity_id,omitempty" jsonschema:"filter by identity id"`
}
type balanceIDArgs struct {
	BalanceID string `json:"balance_id" jsonschema:"the balance id, e.g. bal_..."`
}
type getBalanceArgs struct {
	BalanceID string   `json:"balance_id" jsonschema:"the balance id, e.g. bal_..."`
	Include   []string `json:"include,omitempty" jsonschema:"related objects to embed, e.g. identity, ledger"`
}
type balanceAtArgs struct {
	BalanceID string `json:"balance_id" jsonschema:"the balance id"`
	Timestamp string `json:"timestamp" jsonschema:"RFC3339 instant to reconstruct the balance at, e.g. 2026-12-01T00:00:00Z"`
}
type listTransactionsArgs struct {
	Limit  int `json:"limit,omitempty" jsonschema:"maximum records to return, defaults to 20, max 100"`
	Offset int `json:"offset,omitempty" jsonschema:"records to skip for pagination"`
}
type transactionIDArgs struct {
	TransactionID string `json:"transaction_id" jsonschema:"the transaction id, e.g. tx_..."`
}
type referenceArgs struct {
	Reference string `json:"reference" jsonschema:"the idempotency reference the transaction was posted with"`
}
type runIDArgs struct {
	RunID string `json:"run_id" jsonschema:"the workflow run id"`
}
type reconciliationRunArgs struct {
	RunID  string `json:"run_id" jsonschema:"the reconciliation run id"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum records to return, defaults to 50, max 100"`
	Offset int    `json:"offset,omitempty" jsonschema:"records to skip for pagination"`
}
type pairIDArgs struct {
	PairID string `json:"pair_id" jsonschema:"the reconciliation pair id"`
}

type listLedgersArgs struct {
	Limit  int `json:"limit,omitempty" jsonschema:"maximum records to return, defaults to 20, max 100"`
	Offset int `json:"offset,omitempty" jsonschema:"records to skip for pagination"`
}

type listIdentitiesArgs struct {
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum records to return, defaults to 20, max 100"`
	Offset int    `json:"offset,omitempty" jsonschema:"records to skip for pagination"`
	Type   string `json:"type,omitempty" jsonschema:"filter by identity type, e.g. individual or company"`
}

// clampLimit keeps a model from asking for 100000 records and blowing its own
// context window; the API would happily answer.
func clampLimit(requested, fallback int) int {
	if requested <= 0 {
		return fallback
	}
	if requested > 100 {
		return 100
	}
	return requested
}

// ------------------------------------------------------------------- tools

func newServer(client *apiClient) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "tract",
		Version: "0.1.0",
	}, &mcp.ServerOptions{
		Instructions: "Read-only access to a Tract ledger. Prefer balance_lineage and " +
			"explain_reconciliation_pair over inference: they return the reason, not just the number. " +
			"Nothing here can move money.",
	})
	addTools(server, client)
	return server
}

func addTools(server *mcp.Server, client *apiClient) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_balances",
		Title:       "List balances",
		Annotations: readOnly(),
		Description: "List balances, newest first. Use this to orient before asking about a specific balance. " +
			"Filter by currency, ledger or identity when the question names one.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args listBalancesArgs) (*mcp.CallToolResult, any, error) {
		query, err := page(args.Limit, args.Offset, 10)
		if err != nil {
			return nil, nil, err
		}
		if currency := strings.TrimSpace(args.Currency); currency != "" {
			query.Set("currency_eq", strings.ToUpper(currency))
		}
		if ledgerID := strings.TrimSpace(args.LedgerID); ledgerID != "" {
			query.Set("ledger_id_eq", ledgerID)
		}
		if identityID := strings.TrimSpace(args.IdentityID); identityID != "" {
			query.Set("identity_id_eq", identityID)
		}
		return fetch(ctx, client, "/balances", query)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_balance",
		Title:       "Get balance",
		Annotations: readOnly(),
		Description: "Fetch one balance with its current credit and debit totals. " +
			"Use include to embed the identity or ledger in the same answer.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args getBalanceArgs) (*mcp.CallToolResult, any, error) {
		id, err := segment("balance_id", args.BalanceID)
		if err != nil {
			return nil, nil, err
		}
		query := url.Values{}
		for _, include := range args.Include {
			if trimmed := strings.TrimSpace(include); trimmed != "" {
				query.Add("include", trimmed)
			}
		}
		return fetch(ctx, client, "/balances/"+id, query)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "balance_at",
		Title:       "Balance at a past instant",
		Annotations: readOnly(),
		Description: "Reconstruct a balance as of a past instant. This is the correct tool for " +
			"\"what was the balance on the 1st\" — the current balance is the wrong answer to that question.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args balanceAtArgs) (*mcp.CallToolResult, any, error) {
		id, err := segment("balance_id", args.BalanceID)
		if err != nil {
			return nil, nil, err
		}
		timestamp, err := instantaneous("timestamp", args.Timestamp)
		if err != nil {
			return nil, nil, err
		}
		query := url.Values{}
		query.Set("timestamp", timestamp)
		return fetch(ctx, client, "/balances/"+id+"/at", query)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "balance_lineage",
		Title:       "Balance lineage",
		Annotations: readOnly(),
		Description: "Show where the money in a balance came from: the postings and their sources. " +
			"Use this for \"why is this balance this number\" instead of guessing from transactions.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args balanceIDArgs) (*mcp.CallToolResult, any, error) {
		id, err := segment("balance_id", args.BalanceID)
		if err != nil {
			return nil, nil, err
		}
		return fetch(ctx, client, "/balances/"+id+"/lineage", nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_transactions",
		Title:       "List transactions",
		Annotations: readOnly(),
		Description: "List recent transactions, newest first. Use get_transaction for the postings of one.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args listTransactionsArgs) (*mcp.CallToolResult, any, error) {
		query, err := page(args.Limit, args.Offset, 20)
		if err != nil {
			return nil, nil, err
		}
		return fetch(ctx, client, "/transactions", query)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_transaction",
		Title:       "Get transaction",
		Annotations: readOnly(),
		Description: "Fetch one transaction with its postings. Every posting is a debit and a credit that must sum to zero.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args transactionIDArgs) (*mcp.CallToolResult, any, error) {
		id, err := segment("transaction_id", args.TransactionID)
		if err != nil {
			return nil, nil, err
		}
		return fetch(ctx, client, "/transactions/"+id, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "find_transaction_by_reference",
		Title:       "Find transaction by reference",
		Annotations: readOnly(),
		Description: "Find the transaction posted under an idempotency reference. " +
			"Use this to answer \"did this charge already post\" without listing everything.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args referenceArgs) (*mcp.CallToolResult, any, error) {
		reference, err := segment("reference", args.Reference)
		if err != nil {
			return nil, nil, err
		}
		return fetch(ctx, client, "/transactions/reference/"+reference, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_workflow_run",
		Title:       "Get workflow run journal",
		Annotations: readOnly(),
		Description: "Show the journal of a workflow run: each step, its attempt, and what it did. " +
			"This is the tool for \"what happened in this run\" and for diagnosing a stuck or compensated run.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args runIDArgs) (*mcp.CallToolResult, any, error) {
		id, err := segment("run_id", args.RunID)
		if err != nil {
			return nil, nil, err
		}
		return fetch(ctx, client, "/workflow-runs/"+id+"/steps", nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_reconciliation_exceptions",
		Title:       "List reconciliation exceptions",
		Annotations: readOnly(),
		Description: "List the items a reconciliation run could not match, each with its explanation. " +
			"This is where a difference between the provider and the ledger becomes a named cause instead of a number.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args reconciliationRunArgs) (*mcp.CallToolResult, any, error) {
		id, err := segment("run_id", args.RunID)
		if err != nil {
			return nil, nil, err
		}
		query, err := page(args.Limit, args.Offset, 50)
		if err != nil {
			return nil, nil, err
		}
		return fetch(ctx, client, "/reconciliation/runs/"+id+"/exceptions", query)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "explain_reconciliation_pair",
		Title:       "Explain a reconciliation pair",
		Annotations: readOnly(),
		Description: "Show why a pair matched: the rule, the amounts, the dates and the explanation the engine recorded. " +
			"Use this before telling anyone a match is correct.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args pairIDArgs) (*mcp.CallToolResult, any, error) {
		id, err := segment("pair_id", args.PairID)
		if err != nil {
			return nil, nil, err
		}
		return fetch(ctx, client, "/reconciliation/pairs/"+id, nil)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_ledgers",
		Title:       "List ledgers",
		Annotations: readOnly(),
		Description: "List the ledgers in this deployment. Call this first when you do not know which " +
			"ledger the question is about: every balance and transaction is scoped to one.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args listLedgersArgs) (*mcp.CallToolResult, any, error) {
		query, err := page(args.Limit, args.Offset, 20)
		if err != nil {
			return nil, nil, err
		}
		return fetch(ctx, client, "/ledgers", query)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_identities",
		Title:       "List identities",
		Annotations: readOnly(),
		Description: "List identities — the people or companies that own balances. Use it to go from a " +
			"name the user said to the identity id that balances reference. Fields are returned as stored " +
			"(names, email, phone and address included); a field appears tokenized only if someone explicitly " +
			"tokenized it.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args listIdentitiesArgs) (*mcp.CallToolResult, any, error) {
		query, err := page(args.Limit, args.Offset, 20)
		if err != nil {
			return nil, nil, err
		}
		if kind := strings.TrimSpace(args.Type); kind != "" {
			// The API's filterable field for an identity's type is identity_type.
			query.Set("identity_type_eq", kind)
		}
		return fetch(ctx, client, "/identities", query)
	})
}

func main() {
	// MCP uses stdout for the protocol, so every diagnostic goes to stderr.
	log.SetOutput(os.Stderr)
	log.SetFlags(0)

	baseURL := strings.TrimSpace(os.Getenv("TRACT_API_URL"))
	if baseURL == "" {
		baseURL = defaultAPIURL
	}
	apiKey := strings.TrimSpace(os.Getenv("TRACT_API_KEY"))

	client, err := newAPIClient(baseURL, apiKey)
	if err != nil {
		log.Fatalf("tract-mcp: %v", err)
	}
	if apiKey == "" {
		log.Print("tract-mcp: TRACT_API_KEY is empty; the API will refuse calls if server.secure is true")
	}

	// Interrupt closes the session cleanly instead of cutting the stdio stream.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	log.Printf("tract-mcp: serving %s over stdio (read-only)", client.baseURL)
	if err := newServer(client).Run(ctx, &mcp.StdioTransport{}); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("tract-mcp: %v", err)
	}
}
