package config

import (
	"os"
	"path/filepath"
	"testing"
)

func paymentsTestConfiguration() *Configuration {
	return &Configuration{
		DataSource: DataSourceConfig{Dns: "postgres://user:pass@localhost:5432/tract"},
		Redis:      RedisConfig{Dns: "redis://localhost:6379"},
	}
}

func TestPaymentsDefaultProviderDefaultsToAbacatePay(t *testing.T) {
	cnf := paymentsTestConfiguration()
	if err := cnf.validateAndAddDefaults(); err != nil {
		t.Fatalf("validateAndAddDefaults: %v", err)
	}
	if got, want := cnf.Payments.DefaultProvider, "abacatepay"; got != want {
		t.Fatalf("DefaultProvider = %q, want %q", got, want)
	}
}

func TestPaymentsDefaultProviderIsTrimmed(t *testing.T) {
	cnf := paymentsTestConfiguration()
	cnf.Payments.DefaultProvider = "  Stripe  "
	if err := cnf.validateAndAddDefaults(); err != nil {
		t.Fatalf("validateAndAddDefaults: %v", err)
	}
	if got, want := cnf.Payments.DefaultProvider, "Stripe"; got != want {
		t.Fatalf("DefaultProvider = %q, want %q", got, want)
	}
}

func TestLoadConfigFromFileReadsPaymentsFromJSON(t *testing.T) {
	unsetEnv(t, "TRACT_PAYMENTS_DEFAULT_PROVIDER")
	path := writePaymentsConfigFile(t, `{
		"data_source": {"dns": "postgres://user:pass@localhost:5432/tract"},
		"redis": {"dns": "redis://localhost:6379"},
		"payments": {"default_provider": " Stripe "}
	}`)

	if err := loadConfigFromFile(path); err != nil {
		t.Fatalf("loadConfigFromFile: %v", err)
	}
	cfg, err := Fetch()
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if got, want := cfg.Payments.DefaultProvider, "Stripe"; got != want {
		t.Fatalf("DefaultProvider = %q, want %q", got, want)
	}
}

func TestLoadConfigFromFileEnvOverridesPaymentsDefaultProvider(t *testing.T) {
	t.Setenv("TRACT_PAYMENTS_DEFAULT_PROVIDER", "  stripe  ")
	path := writePaymentsConfigFile(t, `{
		"data_source": {"dns": "postgres://user:pass@localhost:5432/tract"},
		"redis": {"dns": "redis://localhost:6379"},
		"payments": {"default_provider": "abacatepay"}
	}`)

	if err := loadConfigFromFile(path); err != nil {
		t.Fatalf("loadConfigFromFile: %v", err)
	}
	cfg, err := Fetch()
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if got, want := cfg.Payments.DefaultProvider, "stripe"; got != want {
		t.Fatalf("DefaultProvider = %q, want %q (env must override the file)", got, want)
	}
}

func writePaymentsConfigFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tract.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	return path
}

// unsetEnv removes key for the duration of the test, restoring the previous
// state afterwards. t.Setenv cannot express "absent": an empty value is still a
// set variable and would override the JSON file with "".
func unsetEnv(t *testing.T, key string) {
	t.Helper()
	previous, had := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset %s: %v", key, err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(key, previous)
			return
		}
		_ = os.Unsetenv(key)
	})
}
