package events_test

import (
	"encoding/json"
	"testing"
	"unicode/utf8"

	"github.com/samuel-poirier/go-ref/events"
)

func TestEventJSONContract(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value any
		keys  []string
	}{
		{
			name:  "data generated",
			value: events.DataGeneratedEvent{ID: "id-1", Data: "hello"},
			keys:  []string{"id", "data"},
		},
		{
			name:  "data processed",
			value: events.DataProcessedEvent{ID: "id-2", Data: "done"},
			keys:  []string{"id", "data"},
		},
		{
			name:  "start saga",
			value: events.StartItemSagaCommand{SagaID: "saga-1", Data: "item"},
			keys:  []string{"saga_id", "data"},
		},
		{
			name:  "process item",
			value: events.ProcessItemCommand{SagaID: "saga-1", Data: "item"},
			keys:  []string{"saga_id", "data"},
		},
		{
			name:  "compensate",
			value: events.CompensateProcessItemCommand{SagaID: "saga-1"},
			keys:  []string{"saga_id"},
		},
		{
			name:  "succeeded",
			value: events.ItemProcessedSucceededEvent{SagaID: "saga-1", ProcessedData: "processed:item"},
			keys:  []string{"saga_id", "processed_data"},
		},
		{
			name:  "failed",
			value: events.ItemProcessedFailedEvent{SagaID: "saga-1", Reason: "simulated failure"},
			keys:  []string{"saga_id", "reason"},
		},
		{
			name:  "compensated",
			value: events.ProcessItemCompensatedEvent{SagaID: "saga-1"},
			keys:  []string{"saga_id"},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raw, err := json.Marshal(tt.value)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var object map[string]any
			if err := json.Unmarshal(raw, &object); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if len(object) != len(tt.keys) {
				t.Fatalf("keys = %#v, want %v", object, tt.keys)
			}
			for _, key := range tt.keys {
				if _, ok := object[key]; !ok {
					t.Fatalf("missing %q in %s", key, raw)
				}
			}
			again, err := json.Marshal(tt.value)
			if err != nil {
				t.Fatalf("remarshal: %v", err)
			}
			if string(again) != string(raw) {
				t.Fatalf("unstable json %s vs %s", again, raw)
			}
		})
	}
}

func TestSagaStepNames(t *testing.T) {
	t.Parallel()
	if events.StepProcessItem != "process_item" {
		t.Fatalf("process step = %q", events.StepProcessItem)
	}
	if events.StepCompensateProcessItem != "compensate_process_item" {
		t.Fatalf("compensate step = %q", events.StepCompensateProcessItem)
	}
}

func FuzzDataGeneratedEventRoundTrip(f *testing.F) {
	f.Add("id-1", "hello")
	f.Add("", "")
	f.Fuzz(func(t *testing.T, id, data string) {
		if !utf8.ValidString(id) || !utf8.ValidString(data) {
			return
		}
		in := events.DataGeneratedEvent{ID: id, Data: data}
		raw, err := json.Marshal(in)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var out events.DataGeneratedEvent
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if out != in {
			t.Fatalf("got %+v, want %+v", out, in)
		}
	})
}

func FuzzUnmarshalEvents(f *testing.F) {
	f.Add([]byte(`{"id":"a","data":"b"}`))
	f.Add([]byte(`{"saga_id":"s","processed_data":"p"}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`[]`))
	f.Add([]byte(``))
	f.Fuzz(func(t *testing.T, raw []byte) {
		targets := []any{
			new(events.DataGeneratedEvent),
			new(events.DataProcessedEvent),
			new(events.StartItemSagaCommand),
			new(events.ProcessItemCommand),
			new(events.CompensateProcessItemCommand),
			new(events.ItemProcessedSucceededEvent),
			new(events.ItemProcessedFailedEvent),
			new(events.ProcessItemCompensatedEvent),
		}
		for _, target := range targets {
			if err := json.Unmarshal(raw, target); err != nil {
				continue
			}
			if _, err := json.Marshal(target); err != nil {
				t.Fatalf("remarshal: %v", err)
			}
		}
	})
}

var (
	benchRaw   []byte
	benchEvent events.DataGeneratedEvent
)

func BenchmarkDataGeneratedEventJSON(b *testing.B) {
	event := events.DataGeneratedEvent{
		ID:   "018f3b2e-7c1a-7b2e-8c1a-7b2e8c1a7b2e",
		Data: "PUBLISHED FROM HELLO WORLD ENDPOINT",
	}
	raw, err := json.Marshal(event)
	if err != nil {
		b.Fatal(err)
	}

	b.Run("marshal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			benchRaw, err = json.Marshal(event)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("unmarshal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := json.Unmarshal(raw, &benchEvent); err != nil {
				b.Fatal(err)
			}
		}
	})
}
