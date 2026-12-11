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
// process.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultAPIURL = "http://127.0.0.1:5004"
	// apiTimeout bounds one tool call. A ledger read is fast; a call that hangs
	// is a broken deployment, not a slow query worth waiting on.
	apiTimeout  = 20 * time.Second
	maxBodySize = 4 << 20
	// keyHeader is what the API expects. Kept in sync with api/middleware.
	keyHeader = "X-Tract-Key"
)

// apiClient is the only way this process reaches Tract.
type apiClient struct {
	baseURL string
	key     string
	http    *http.Client
}

func newAPIClient(baseURL, key string) (*apiClient, error) {
	parsed, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil {
		return nil, fmt.Errorf("TRACT_API_URL is not a URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("TRACT_API_URL must be http or https, got %q", parsed.Scheme)
	}
	if parsed.Scheme == "http" && !isLoopback(parsed.Hostname()) {
		// An API key over cleartext to a remote host is a credential on the wire.
		return nil, fmt.Errorf("TRACT_API_URL uses http for a non-local host (%s); use https", parsed.Host)
	}
	return &apiClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		key:     key,
		http:    &http.Client{Timeout: apiTimeout},
	}, nil
}

func isLoopback(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}
	return false
}

// get performs one authenticated GET and returns the decoded JSON.
//
// A non-2xx is returned as an error carrying the API's own message, so the model
// sees "balance not found" instead of an empty object it might invent around.
func (c *apiClient) get(ctx context.Context, path string, query url.Values) (any, error) {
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

	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("Tract API returned %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return decoded, nil
}

// textResult renders a tool result as indented JSON. The model reads JSON better
// than a prose summary, and it keeps every field the API returned visible
// instead of hiding the one that mattered.
func textResult(value any) (*mcp.CallToolResult, any, error) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("encode result: %w", err)
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}},
	}, nil, nil
}

// ---------------------------------------------------------------- tool args

type listBalancesArgs struct {
	Limit      int    `json:"limit,omitempty" jsonschema:"maximum records to return, defaults to 10"`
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
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum records to return, defaults to 20"`
	Offset int    `json:"offset,omitempty" jsonschema:"records to skip for pagination"`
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
	RunID string `json:"run_id" jsonschema:"the reconciliation run id"`
}

type pairIDArgs struct {
	PairID string `json:"pair_id" jsonschema:"the reconciliation pair id"`
}

// ------------------------------------------------------------------- tools

func addTools(server *mcp.Server, client *apiClient) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "list_balances",
		Description: "List balances, newest first. Use this to orient before asking about a specific balance. " +
			"Filter by currency, ledger or identity when the question names one.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args listBalancesArgs) (*mcp.CallToolResult, any, error) {
		query := url.Values{}
		limit := args.Limit
		if limit <= 0 {
			limit = 10
		}
		query.Set("limit", fmt.Sprint(limit))
		query.Set("offset", fmt.Sprint(args.Offset))
		if args.Currency != "" {
			query.Set("currency_eq", strings.ToUpper(strings.TrimSpace(args.Currency)))
		}
		if args.LedgerID != "" {
			query.Set("ledger_id_eq", strings.TrimSpace(args.LedgerID))
		}
		if args.IdentityID != "" {
			query.Set("identity_id_eq", strings.TrimSpace(args.IdentityID))
		}
		result, err := client.get(ctx, "/balances", query)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "get_balance",
		Description: "Fetch one balance with its current credit and debit totals. " +
			"Use include to embed the identity or ledger in the same answer.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args getBalanceArgs) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(args.BalanceID) == "" {
			return nil, nil, fmt.Errorf("balance_id is required")
		}
		query := url.Values{}
		for _, include := range args.Include {
			if trimmed := strings.TrimSpace(include); trimmed != "" {
				query.Add("include", trimmed)
			}
		}
		result, err := client.get(ctx, "/balances/"+url.PathEscape(args.BalanceID), query)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "balance_at",
		Description: "Reconstruct a balance as of a past instant. This is the correct tool for " +
			"\"what was the balance on the 1st\" — the current balance is the wrong answer to that question.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args balanceAtArgs) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(args.BalanceID) == "" || strings.TrimSpace(args.Timestamp) == "" {
			return nil, nil, fmt.Errorf("balance_id and timestamp are required")
		}
		query := url.Values{}
		query.Set("timestamp", strings.TrimSpace(args.Timestamp))
		result, err := client.get(ctx, "/balances/"+url.PathEscape(args.BalanceID)+"/at", query)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "balance_lineage",
		Description: "Show where the money in a balance came from: the postings and their sources. " +
			"Use this for \"why is this balance this number\" instead of guessing from transactions.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args balanceIDArgs) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(args.BalanceID) == "" {
			return nil, nil, fmt.Errorf("balance_id is required")
		}
		result, err := client.get(ctx, "/balances/"+url.PathEscape(args.BalanceID)+"/lineage", nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_transactions",
		Description: "List recent transactions, newest first. Use get_transaction for the postings of one.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args listTransactionsArgs) (*mcp.CallToolResult, any, error) {
		query := url.Values{}
		limit := args.Limit
		if limit <= 0 {
			limit = 20
		}
		query.Set("limit", fmt.Sprint(limit))
		query.Set("offset", fmt.Sprint(args.Offset))
		result, err := client.get(ctx, "/transactions", query)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_transaction",
		Description: "Fetch one transaction with its postings. Every posting is a debit and a credit that must sum to zero.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args transactionIDArgs) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(args.TransactionID) == "" {
			return nil, nil, fmt.Errorf("transaction_id is required")
		}
		result, err := client.get(ctx, "/transactions/"+url.PathEscape(args.TransactionID), nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "find_transaction_by_reference",
		Description: "Find the transaction posted under an idempotency reference. " +
			"Use this to answer \"did this charge already post\" without listing everything.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args referenceArgs) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(args.Reference) == "" {
			return nil, nil, fmt.Errorf("reference is required")
		}
		result, err := client.get(ctx, "/transactions/reference/"+url.PathEscape(args.Reference), nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "get_workflow_run",
		Description: "Show the journal of a workflow run: each step, its attempt, and what it did. " +
			"This is the tool for \"what happened in this run\" and for diagnosing a stuck or compensated run.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args runIDArgs) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(args.RunID) == "" {
			return nil, nil, fmt.Errorf("run_id is required")
		}
		result, err := client.get(ctx, "/workflow-runs/"+url.PathEscape(args.RunID)+"/steps", nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_reconciliation_exceptions",
		Description: "List the items a reconciliation run could not match, each with its explanation. " +
			"This is where a difference between the provider and the ledger becomes a named cause instead of a number.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args reconciliationRunArgs) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(args.RunID) == "" {
			return nil, nil, fmt.Errorf("run_id is required")
		}
		result, err := client.get(ctx, "/reconciliation/runs/"+url.PathEscape(args.RunID)+"/exceptions", nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "explain_reconciliation_pair",
		Description: "Show why a pair matched: the rule, the amounts, the dates and the explanation the engine recorded. " +
			"Use this before telling anyone a match is correct.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args pairIDArgs) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(args.PairID) == "" {
			return nil, nil, fmt.Errorf("pair_id is required")
		}
		result, err := client.get(ctx, "/reconciliation/pairs/"+url.PathEscape(args.PairID), nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(result)
	})
}

func main() {
	// MCP uses stdout for the protocol, so every diagnostic goes to stderr.
	log.SetOutput(os.Stderr)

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

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "tract",
		Version: "0.1.0",
	}, &mcp.ServerOptions{
		Instructions: "Read-only access to a Tract ledger. Prefer balance_lineage and " +
			"explain_reconciliation_pair over inference: they return the reason, not just the number. " +
			"Nothing here can move money.",
	})
	addTools(server, client)

	log.Printf("tract-mcp: serving %s over stdio (read-only)", baseURL)
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("tract-mcp: %v", err)
	}
}
