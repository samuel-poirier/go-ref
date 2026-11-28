package commands

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

func TestCreateProcessedItemRejectsEmptyData(t *testing.T) {
	err := commands{}.CreateProcessedItem(context.Background(), CreateProcessedItemCommand{})
	if err == nil {
		t.Fatal("expected a validation error")
	}
}

func TestSagaCreateRejectsEmptyData(t *testing.T) {
	id, err := commands{}.SagaCreate(context.Background(), SagaCreateCommand{})
	if err == nil {
		t.Fatal("expected a validation error")
	}
	if id != uuid.Nil {
		t.Fatalf("id = %s, want nil", id)
	}
}

func TestSetProcessItemFunc(t *testing.T) {
	restore := SetProcessItemFunc(func(data string) (bool, string, string) {
		return false, "", "forced:" + data
	})
	t.Cleanup(restore)

	ok, processed, reason := processItemOutcome("abc")
	if ok || processed != "" || reason != "forced:abc" {
		t.Fatalf("outcome = %v %q %q", ok, processed, reason)
	}

	SetProcessItemFunc(nil)
	processMu.Lock()
	current := processItem
	processMu.Unlock()
	if reflect.ValueOf(current).Pointer() != reflect.ValueOf(simulateProcessing).Pointer() {
		t.Fatal("nil did not restore the default simulator")
	}
}
