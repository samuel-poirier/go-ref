package env

import (
	"testing"
)

func TestGetEnvOrDefault(t *testing.T) {
	const key = "GO_REF_TEST_ENV_KEY"
	if got := GetEnvOrDefault("GO_REF_TEST_ENV_UNSET", "fallback"); got != "fallback" {
		t.Fatalf("unset = %q", got)
	}
	t.Setenv(key, "value")
	if got := GetEnvOrDefault(key, "fallback"); got != "value" {
		t.Fatalf("set = %q", got)
	}
	// LookupEnv treats an empty value as present, unlike telemetry's helper.
	t.Setenv(key, "")
	if got := GetEnvOrDefault(key, "fallback"); got != "" {
		t.Fatalf("empty = %q", got)
	}
}
