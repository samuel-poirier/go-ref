package publisher_test

import (
	"encoding/json"
	"testing"

	"github.com/samuel-poirier/go-ref/shared/publisher"
)

type sampleEvent struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

func TestNewMessageEnvelope(t *testing.T) {
	t.Parallel()
	in := sampleEvent{ID: "1", Data: "hello"}
	got, err := publisher.NewMessageEnvelope(in)
	if err != nil {
		t.Fatalf("NewMessageEnvelope: %v", err)
	}
	if got.QueueName != "sampleEvent" {
		t.Fatalf("queue = %q", got.QueueName)
	}
	var meta map[string]string
	if err := json.Unmarshal(got.Metadata, &meta); err != nil {
		t.Fatalf("metadata: %v", err)
	}
	if meta["queueName"] != "sampleEvent" {
		t.Fatalf("metadata = %#v", meta)
	}
	var payload sampleEvent
	if err := json.Unmarshal(got.Message, &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if payload != in {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestNewMessageEnvelopeRejectsUnmarshalableValue(t *testing.T) {
	t.Parallel()
	_, err := publisher.NewMessageEnvelope(make(chan int))
	if err == nil {
		t.Fatal("expected marshal error")
	}
}
