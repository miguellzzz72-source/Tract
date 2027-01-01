package api

import "testing"

// A monitor asks /health all day and a browser asks for the files of the console. Neither
// may keep the database awake.
func TestOnlyUseCountsAsUse(t *testing.T) {
	for route, want := range map[string]bool{
		"": false, "/": false, "/health": false, "/metrics": false, "/app": false, "/app/*filepath": false, "/studio/*filepath": false,
		"/mcp": false, "/oauth/authorize": false, "/oauth/token": false, "/.well-known/oauth-authorization-server": false, "/console/assistants": true,
		"/transactions": true, "/console/auth/login": true, "/reconciliation/webhooks/:provider": true, "/accounts": true, "/api-keys": true,
	} {
		if got := usesTract(route); got != want {
			t.Errorf("%q counts as use = %v, want %v", route, got, want)
		}
	}
}
