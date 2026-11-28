package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/samuel-poirier/go-ref/consumer/internal/config"
)

func unsetenv(t *testing.T, key string) {
	t.Helper()
	value, ok := os.LookupEnv(key)
	require.NoError(t, os.Unsetenv(key))
	t.Cleanup(func() {
		if !ok {
			return
		}
		if err := os.Setenv(key, value); err != nil {
			t.Errorf("restore %s: %v", key, err)
		}
	})
}

func clearDatabaseEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"POSTGRES_USER",
		"POSTGRES_PASSWORD",
		"POSTGRES_PASSWORD_FILE",
		"POSTGRES_HOST",
		"POSTGRES_PORT",
		"POSTGRES_DB",
		"POSTGRES_SSLMODE",
	} {
		unsetenv(t, key)
	}
}

func TestDatabaseValidate(t *testing.T) {
	valid := config.Database{
		Username: "demo",
		Password: "user",
		Host:     "localhost",
		Port:     5432,
		DBName:   "demo_pub_sub",
		SSLMode:  "disable",
	}
	require.NoError(t, valid.Validate())
	require.Equal(t,
		"postgresql://demo:user@localhost:5432/demo_pub_sub?sslmode=disable",
		valid.URL(),
	)

	tests := []struct {
		name    string
		mutate  func(*config.Database)
		message string
	}{
		{name: "database name", mutate: func(c *config.Database) { c.DBName = "" }, message: "invalid database name"},
		{name: "host", mutate: func(c *config.Database) { c.Host = "" }, message: "invalid host"},
		{name: "username", mutate: func(c *config.Database) { c.Username = "" }, message: "invalid username"},
		{name: "password", mutate: func(c *config.Database) { c.Password = "" }, message: "invalid password"},
		{name: "port", mutate: func(c *config.Database) { c.Port = 0 }, message: "invalid port"},
		{name: "sslmode", mutate: func(c *config.Database) { c.SSLMode = "" }, message: "invalid sslmode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			tt.mutate(&cfg)
			err := cfg.Validate()
			require.EqualError(t, err, tt.message)
		})
	}
}

func TestNewDatabase(t *testing.T) {
	clearDatabaseEnv(t)
	setValid := func(t *testing.T) {
		t.Helper()
		t.Setenv("POSTGRES_USER", "demo")
		t.Setenv("POSTGRES_PASSWORD", "user")
		t.Setenv("POSTGRES_HOST", "db")
		t.Setenv("POSTGRES_PORT", "5432")
		t.Setenv("POSTGRES_DB", "demo_pub_sub")
		t.Setenv("POSTGRES_SSLMODE", "disable")
	}
	setValid(t)

	got, err := config.NewDatabase()
	require.NoError(t, err)
	require.Equal(t, "demo", got.Username)
	require.Equal(t, "user", got.Password)
	require.Equal(t, uint16(5432), got.Port)

	t.Run("password file", func(t *testing.T) {
		unsetenv(t, "POSTGRES_PASSWORD")
		path := filepath.Join(t.TempDir(), "password")
		require.NoError(t, os.WriteFile(path, []byte("s3cret\n"), 0o600))
		t.Setenv("POSTGRES_PASSWORD_FILE", path)
		got, err := config.NewDatabase()
		require.NoError(t, err)
		require.Equal(t, "s3cret", got.Password)
	})

	t.Run("missing user", func(t *testing.T) {
		unsetenv(t, "POSTGRES_USER")
		_, err := config.NewDatabase()
		require.ErrorContains(t, err, "no POSTGRES_USER env variable set")
	})

	t.Run("invalid port", func(t *testing.T) {
		t.Setenv("POSTGRES_PORT", "nope")
		_, err := config.NewDatabase()
		require.ErrorContains(t, err, "failed to convert port to int")
	})
}
