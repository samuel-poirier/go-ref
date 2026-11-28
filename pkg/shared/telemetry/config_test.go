package telemetry

import "testing"

func TestNewConfig(t *testing.T) {
	t.Setenv("OTEL_SERVICE_NAME", "")
	t.Setenv("OTEL_SERVICE_VERSION", "")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_ENABLE_STDOUT", "")

	got := NewConfig()
	if got.ServiceName != "unknown-service" || got.ServiceVersion != "1.0.0" {
		t.Fatalf("defaults = %+v", got)
	}
	if got.Environment != "deployment.environment=dev" {
		t.Fatalf("environment = %q", got.Environment)
	}
	if got.OTLPEndpoint != "localhost:4317" {
		t.Fatalf("endpoint = %q", got.OTLPEndpoint)
	}
	if got.EnableStdout {
		t.Fatal("stdout should be disabled by default")
	}

	t.Setenv("OTEL_SERVICE_NAME", "consumer")
	t.Setenv("OTEL_SERVICE_VERSION", "2.0.0")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment=test")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "otel:4317")
	t.Setenv("OTEL_ENABLE_STDOUT", "true")
	got = NewConfig()
	if got.ServiceName != "consumer" || got.ServiceVersion != "2.0.0" {
		t.Fatalf("overrides = %+v", got)
	}
	if got.Environment != "deployment.environment=test" || got.OTLPEndpoint != "otel:4317" {
		t.Fatalf("overrides = %+v", got)
	}
	if !got.EnableStdout {
		t.Fatal("expected stdout exporter")
	}

	// Only the exact string "true" enables stdout.
	t.Setenv("OTEL_ENABLE_STDOUT", "TRUE")
	if NewConfig().EnableStdout {
		t.Fatal("TRUE should not enable stdout")
	}
}
