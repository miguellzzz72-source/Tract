package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connectTestServer wires a client session to a server built on the given API
// client, over an in-memory transport.
func connectTestServer(t *testing.T, client *apiClient) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := newServer(client).Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	clientSession, err := mcp.NewClient(&mcp.Implementation{
		Name:    "tract-mcp-test",
		Version: "0",
	}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return clientSession
}

func resultText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			return text.Text
		}
	}
	t.Fatalf("result has no text content: %+v", result)
	return ""
}

func TestToolsOverTheSession(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []string
	)
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.RequestURI())
		mu.Unlock()
		_, _ = w.Write([]byte(`{"balance_id":"bal_1","credit_balance":99}`))
	})
	session := connectTestServer(t, client)
	ctx := context.Background()

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	wantTools := []string{
		"list_balances", "get_balance", "balance_at", "balance_lineage",
		"list_transactions", "get_transaction", "find_transaction_by_reference",
		"get_workflow_run", "list_reconciliation_exceptions", "explain_reconciliation_pair",
		"list_ledgers", "list_identities",
	}
	got := map[string]bool{}
	for _, tool := range listed.Tools {
		got[tool.Name] = true
		if tool.Description == "" {
			t.Errorf("tool %q has no description", tool.Name)
		}
	}
	for _, name := range wantTools {
		if !got[name] {
			t.Errorf("tool %q is missing", name)
		}
	}

	requestCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(requests)
	}

	// A missing required argument is a tool error and must not reach the API.
	missing, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_balance", Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("call with missing args: %v", err)
	}
	if !missing.IsError || !strings.Contains(resultText(t, missing), "balance_id") {
		t.Errorf("missing argument result = %+v, want an error naming balance_id", missing)
	}
	if n := requestCount(); n != 0 {
		t.Fatalf("the API was called %d times for an invalid request", n)
	}

	// A path-traversal shaped id is rejected before it becomes a request.
	traversal, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_balance",
		Arguments: map[string]any{"balance_id": ".."},
	})
	if err != nil {
		t.Fatalf("call with traversal id: %v", err)
	}
	if !traversal.IsError || !strings.Contains(resultText(t, traversal), "not a valid id") {
		t.Errorf("traversal result = %+v, want an invalid-id error", traversal)
	}
	if n := requestCount(); n != 0 {
		t.Fatalf("the API was called %d times for a traversal id", n)
	}

	// A bad timestamp is rejected locally, matching the API's own RFC3339 rule.
	badTime, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "balance_at",
		Arguments: map[string]any{"balance_id": "bal_1", "timestamp": "yesterday"},
	})
	if err != nil {
		t.Fatalf("call with bad timestamp: %v", err)
	}
	if !badTime.IsError || !strings.Contains(resultText(t, badTime), "RFC3339") {
		t.Errorf("bad timestamp result = %+v, want an RFC3339 error", badTime)
	}

	// A negative page is rejected locally too.
	badPage, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_transactions",
		Arguments: map[string]any{"limit": -1},
	})
	if err != nil {
		t.Fatalf("call with negative limit: %v", err)
	}
	if !badPage.IsError {
		t.Errorf("negative limit result = %+v, want an error", badPage)
	}

	// The happy path reaches the API and returns its JSON.
	ok, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_balance",
		Arguments: map[string]any{"balance_id": "bal_1", "include": []string{"identity"}},
	})
	if err != nil {
		t.Fatalf("call get_balance: %v", err)
	}
	if ok.IsError {
		t.Fatalf("get_balance failed: %s", resultText(t, ok))
	}
	if text := resultText(t, ok); !strings.Contains(text, `"balance_id": "bal_1"`) {
		t.Errorf("result = %q, want the API body", text)
	}
	mu.Lock()
	if len(requests) != 1 || requests[0] != "/balances/bal_1?include=identity" {
		t.Errorf("requests = %v, want [/balances/bal_1?include=identity]", requests)
	}
	mu.Unlock()

	// The list tools clamp the page size, use the API's real filter field, and
	// forward limit/offset for endpoints that default to a smaller page.
	listCalls := []struct {
		tool string
		args map[string]any
		want string
	}{
		{"list_balances", map[string]any{"limit": 100000}, "/balances?limit=100&offset=0"},
		{"list_ledgers", map[string]any{"limit": 0, "offset": 5}, "/ledgers?limit=20&offset=5"},
		{"list_identities", map[string]any{"type": "individual", "limit": 500, "offset": 2}, "/identities?identity_type_eq=individual&limit=100&offset=2"},
		{"list_reconciliation_exceptions", map[string]any{"run_id": "run_1", "limit": 30, "offset": 10}, "/reconciliation/runs/run_1/exceptions?limit=30&offset=10"},
	}
	for _, tc := range listCalls {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil {
			t.Fatalf("%s: %v", tc.tool, err)
		}
		if res.IsError {
			t.Fatalf("%s failed: %s", tc.tool, resultText(t, res))
		}
		mu.Lock()
		got := requests[len(requests)-1]
		mu.Unlock()
		if got != tc.want {
			t.Errorf("%s requested %q, want %q", tc.tool, got, tc.want)
		}
	}
}

// TestStdioProtocolFraming drives the server over a newline-delimited stream,
// the way a real MCP client does, and checks that every byte written back is a
// well-formed JSON-RPC message on stdout.
func TestStdioProtocolFraming(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"balance_id":"bal_1"}`))
	})

	ctx, cancel := context.WithCancel(context.Background())
	clientToServerR, clientToServerW := io.Pipe()
	serverToClientR, serverToClientW := io.Pipe()
	defer func() {
		cancel()
		_ = clientToServerW.Close()
		_ = serverToClientW.Close()
	}()

	runDone := make(chan error, 1)
	go func() {
		runDone <- newServer(client).Run(ctx, &mcp.IOTransport{
			Reader: clientToServerR,
			Writer: serverToClientW,
		})
	}()

	lines := make(chan string, 16)
	go func() {
		scanner := bufio.NewScanner(serverToClientR)
		scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()

	send := func(payload string) {
		t.Helper()
		if _, err := fmt.Fprintf(clientToServerW, "%s\n", payload); err != nil {
			t.Fatalf("write %s: %v", payload, err)
		}
	}
	next := func() map[string]any {
		t.Helper()
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatal("the server closed the stream before responding")
			}
			var message map[string]any
			if err := json.Unmarshal([]byte(line), &message); err != nil {
				t.Fatalf("stdout carried a non-JSON line %q: %v", line, err)
			}
			if message["jsonrpc"] != "2.0" {
				t.Fatalf("line %q is not a JSON-RPC 2.0 message", line)
			}
			return message
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for a response line")
			return nil
		}
	}
	expectID := func(message map[string]any, want string) {
		t.Helper()
		got, _ := json.Marshal(message["id"])
		gotID := strings.TrimSpace(string(got))
		if gotID != want {
			t.Fatalf("response id = %s, want %s (message %v)", gotID, want, message)
		}
	}

	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`)
	init := next()
	expectID(init, "1")
	result, ok := init["result"].(map[string]any)
	if !ok {
		t.Fatalf("initialize has no result: %v", init)
	}
	if result["protocolVersion"] != "2025-06-18" {
		t.Errorf("negotiated protocolVersion = %v", result["protocolVersion"])
	}
	serverInfo, _ := result["serverInfo"].(map[string]any)
	if serverInfo["name"] != "tract" {
		t.Errorf("serverInfo.name = %v", serverInfo["name"])
	}
	capabilities, _ := result["capabilities"].(map[string]any)
	if _, ok := capabilities["tools"]; !ok {
		t.Errorf("capabilities = %v, want tools advertised", capabilities)
	}

	// A notification has no id and must not produce a response: the next line
	// must be the answer to the ping that follows it.
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	ping := next()
	expectID(ping, "2")
	if _, hasError := ping["error"]; hasError {
		t.Errorf("ping returned an error: %v", ping)
	}

	send(`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)
	list := next()
	expectID(list, "3")
	listResult, _ := list["result"].(map[string]any)
	tools, _ := listResult["tools"].([]any)
	// 12 as of the ledgers/identities addition; the assertion is here to catch a
	// tool disappearing by accident, not to pin the exact number forever.
	if len(tools) != 12 {
		t.Errorf("tools/list returned %d tools, want 12", len(tools))
	}

	send(`{"jsonrpc":"2.0","id":4,"method":"no/such/method"}`)
	unknown := next()
	expectID(unknown, "4")
	wireErr, ok := unknown["error"].(map[string]any)
	if !ok {
		t.Fatalf("unknown method has no error: %v", unknown)
	}
	if code, _ := wireErr["code"].(float64); code != -32601 {
		t.Errorf("unknown method code = %v, want -32601", wireErr["code"])
	}

	send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"get_balance","arguments":{}}}`)
	badCall := next()
	expectID(badCall, "5")
	callResult, _ := badCall["result"].(map[string]any)
	if isError, _ := callResult["isError"].(bool); !isError {
		t.Errorf("tools/call with missing arguments = %v, want isError", badCall)
	}

	// A malformed frame ends the session; the server must not hang, crash or
	// write anything that is not a JSON-RPC message.
	send(`not json`)
	select {
	case <-runDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not stop after a malformed frame")
	}
	// Drain whatever was written: every line must still be JSON-RPC.
	for line := range lines {
		var message map[string]any
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			t.Fatalf("stdout carried a non-JSON line %q: %v", line, err)
		}
		if message["jsonrpc"] != "2.0" {
			t.Fatalf("line %q is not a JSON-RPC 2.0 message", line)
		}
	}
}

func TestToolCallSurfacesAnAPIErrorAsIsError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	})
	session := connectTestServer(t, client)
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_balance", Arguments: map[string]any{"balance_id": "bal_1"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError || !strings.Contains(resultText(t, res), "401") || !strings.Contains(resultText(t, res), "unauthorized") {
		t.Fatalf("result = %+v, want isError carrying the API's 401 message", res)
	}
}
