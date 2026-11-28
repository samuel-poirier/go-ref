package outbox

import (
	"testing"
	"time"
)

func TestNewOutboxMessage(t *testing.T) {
	t.Parallel()
	meta := []byte(`{"queueName":"DataGeneratedEvent"}`)
	payload := []byte(`{"id":"1"}`)
	before := time.Now()

	first := NewOutboxMessage(meta, payload)
	second := NewOutboxMessage(meta, payload)

	if first.ID == second.ID {
		t.Fatal("expected distinct ids")
	}
	if first.TimesAttempted != 0 {
		t.Fatalf("times attempted = %d, want 0", first.TimesAttempted)
	}
	if !first.CreatedAt.Equal(first.ScheduledAt) {
		t.Fatalf("created %s, scheduled %s", first.CreatedAt, first.ScheduledAt)
	}
	if first.CreatedAt.Before(before) || time.Since(first.CreatedAt) > 2*time.Second {
		t.Fatalf("created at %s is not near now", first.CreatedAt)
	}
	if string(first.Metadata) != string(meta) || string(first.Payload) != string(payload) {
		t.Fatalf("message = %#v", first)
	}
}
