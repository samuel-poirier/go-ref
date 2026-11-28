package outbox

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memPersist struct {
	ctx context.Context
	err error
	got []string
}

func (m *memPersist) CreateOutboxMessage(ctx context.Context, message string) error {
	m.ctx = ctx
	if m.err != nil {
		return m.err
	}
	m.got = append(m.got, message)
	return nil
}

func TestWriterWrite(t *testing.T) {
	t.Parallel()

	t.Run("persists and signals the reader", func(t *testing.T) {
		t.Parallel()
		signal := make(chan struct{}, 1)
		store := &memPersist{}
		w := NewWriter(signal, store)
		ctx := context.WithValue(context.Background(), ctxKey{}, "trace")

		if err := w.Write(ctx, "hello"); err != nil {
			t.Fatalf("Write: %v", err)
		}
		if len(store.got) != 1 || store.got[0] != "hello" {
			t.Fatalf("persisted = %#v", store.got)
		}
		if store.ctx.Value(ctxKey{}) != "trace" {
			t.Fatal("persister did not receive the write context")
		}
		select {
		case <-signal:
		case <-time.After(time.Second):
			t.Fatal("reader was not signaled")
		}
	})

	t.Run("persister error is returned and does not signal", func(t *testing.T) {
		t.Parallel()
		signal := make(chan struct{}, 1)
		want := errors.New("disk full")
		w := NewWriter(signal, &memPersist{err: want})

		err := w.Write(context.Background(), "hello")
		if !errors.Is(err, want) {
			t.Fatalf("err = %v, want %v", err, want)
		}
		select {
		case <-signal:
			t.Fatal("reader was signaled after a failed write")
		default:
		}
	})
}

type ctxKey struct{}
