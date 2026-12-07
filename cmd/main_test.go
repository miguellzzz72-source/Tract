

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/miguellzzz72-source/tract/config"
)

// The root pre-run must load the file named by --config. It used to load a
// hard-coded "tract.json" from the working directory instead, so the flag was
// silently ignored and Tract fell back to environment variables.
//
// The env vars keep the old behaviour bootable, so a regression fails on the
// project name assertion rather than on log.Fatal in preRun.
func TestRootCommandHonoursConfigFlag(t *testing.T) {
	dsn := "postgres://postgres:@localhost:5432/tract?sslmode=disable"
	t.Setenv("TRACT_DATA_SOURCE_DNS", dsn)
	t.Setenv("TRACT_REDIS_DNS", "localhost:6379")

	path := filepath.Join(t.TempDir(), "custom.json")
	body, err := json.Marshal(map[string]any{
		"project_name": "config-flag-test",
		"data_source":  map[string]string{"dns": dsn},
		"redis":        map[string]string{"dns": "localhost:6379"},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, body, 0o600))

	cli := NewCLI()
	cli.cmd.SetArgs([]string{"--config", path})
	require.NoError(t, cli.cmd.Execute(), "Postgres and Redis must be running for the cmd test suite")

	cnf, err := config.Fetch()
	require.NoError(t, err)
	assert.Equal(t, "config-flag-test", cnf.ProjectName, "configuration must come from the --config file")
}

func TestRootCommandConfigFlagDefault(t *testing.T) {
	flag := NewCLI().cmd.PersistentFlags().Lookup("config")
	require.NotNil(t, flag)
	assert.Equal(t, "./tract.json", flag.DefValue)
}
