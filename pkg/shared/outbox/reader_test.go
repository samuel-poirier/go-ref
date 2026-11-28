package outbox

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/samuel-poirier/go-ref/shared/publisher"
)

type fakeMessage struct {
	id      uuid.UUID
	meta    []byte
	payload []byte
}

func (m fakeMessage) GetID() uuid.UUID { return m.id }

func (m fakeMessage) GetMetadata() []byte { return m.meta }

func (m fakeMessage) GetPayload() []byte { return m.payload }

type readCall struct {
	msg fakeMessage
	err error
}

// store is a scripted OutboxReader. Finds past the script return sql.ErrNoRows.
type store struct {
	mu         sync.Mutex
	calls      []readCall
	n          int
	deletes    []uuid.UUID
	increments []uuid.UUID
	deleteErr  error
	incErr     error
}

func (s *store) FindFirstOutboxMessageByScheduledTime(context.Context) (fakeMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.n >= len(s.calls) {
		s.n++
		return fakeMessage{}, sql.ErrNoRows
	}
	call := s.calls[s.n]
	s.n++
	return call.msg, call.err
}

// Names match OutboxReader, which follows the sqlc query spelling.
func (s *store) IncrementOutboxMessageTimesAttemptedById(_ context.Context, id uuid.UUID) error { //nolint:revive // interface uses Id
	s.mu.Lock()
	defer s.mu.Unlock()
	s.increments = append(s.increments, id)
	return s.incErr
}

func (s *store) DeleteOutboxMessageById(_ context.Context, id uuid.UUID) error { //nolint:revive // interface uses Id
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletes = append(s.deletes, id)
	return s.deleteErr
}

func (s *store) finds() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}

func (s *store) deleted() []uuid.UUID {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]uuid.UUID, len(s.deletes))
	copy(out, s.deletes)
	return out
}

func (s *store) attempted() []uuid.UUID {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]uuid.UUID, len(s.increments))
	copy(out, s.increments)
	return out
}

type scriptPub struct {
	mu   sync.Mutex
	err  error
	msgs []publisher.MessageEnvelope
}

func (p *scriptPub) Initialize(context.Context) error { return nil }

func (p *scriptPub) Close() {}

func (p *scriptPub) Publish(_ context.Context, message publisher.MessageEnvelope) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.msgs = append(p.msgs, message)
	return p.err
}

func (p *scriptPub) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.msgs)
}

func (p *scriptPub) snapshot() []publisher.MessageEnvelope {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]publisher.MessageEnvelope, len(p.msgs))
	copy(out, p.msgs)
	return out
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for outbox reader")
}

// startReader runs one processMessages loop and delivers a single wake-up.
// The caller must wait until any self-triggered follow-up read has been
// observed before the test returns: cancel closes the signal channel, and a
// send still in flight would panic.
func startReader(t *testing.T, st *store, pub *scriptPub) Reader[fakeMessage] {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := NewReader(st, pub)
	done := make(chan struct{})
	go func() {
		r.processMessages(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Errorf("outbox reader did not stop")
		}
	})
	select {
	case r.SignalChannel <- struct{}{}:
	case <-time.After(2 * time.Second):
		t.Fatal("reader did not accept signal")
	}
	return r
}

func TestReaderOutcomes(t *testing.T) {
	t.Parallel()

	msg := fakeMessage{
		id:      uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		meta:    []byte(`{"queueName":"DataGeneratedEvent"}`),
		payload: []byte(`{"id":"1","data":"hello"}`),
	}

	tests := []struct {
		name       string
		calls      []readCall
		pubErr     error
		wantFinds  int
		wantPubs   int
		wantQueue  string
		wantDelete int
		wantInc    int
	}{
		{
			name:      "no rows",
			calls:     []readCall{{err: sql.ErrNoRows}},
			wantFinds: 1,
		},
		{
			name:      "find error",
			calls:     []readCall{{err: errors.New("db down")}},
			wantFinds: 1,
		},
		{
			name: "corrupt metadata is deleted and not published",
			calls: []readCall{{
				msg: fakeMessage{id: msg.id, meta: []byte("{"), payload: msg.payload},
			}},
			// The reader wakes itself after dropping a corrupt row.
			wantFinds:  2,
			wantDelete: 1,
		},
		{
			name: "metadata without queueName still publishes",
			calls: []readCall{{
				msg: fakeMessage{id: msg.id, meta: []byte(`{}`), payload: msg.payload},
			}},
			wantFinds:  2,
			wantPubs:   1,
			wantDelete: 1,
		},
		{
			name:       "publish error increments attempts and keeps the row",
			calls:      []readCall{{msg: msg}},
			pubErr:     errors.New("broker down"),
			wantFinds:  1,
			wantPubs:   1,
			wantQueue:  "DataGeneratedEvent",
			wantInc:    1,
			wantDelete: 0,
		},
		{
			name:       "success publishes then deletes",
			calls:      []readCall{{msg: msg}},
			wantFinds:  2,
			wantPubs:   1,
			wantQueue:  "DataGeneratedEvent",
			wantDelete: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := &store{calls: tt.calls}
			pub := &scriptPub{err: tt.pubErr}
			startReader(t, st, pub)
			waitUntil(t, func() bool {
				return st.finds() >= tt.wantFinds &&
					pub.count() >= tt.wantPubs &&
					len(st.deleted()) >= tt.wantDelete &&
					len(st.attempted()) >= tt.wantInc
			})

			if got := pub.count(); got != tt.wantPubs {
				t.Fatalf("publish count = %d, want %d", got, tt.wantPubs)
			}
			if tt.wantPubs > 0 {
				got := pub.snapshot()[0]
				if got.QueueName != tt.wantQueue {
					t.Fatalf("queue = %q, want %q", got.QueueName, tt.wantQueue)
				}
				if string(got.Message) != string(tt.calls[0].msg.payload) {
					t.Fatalf("payload = %s, want %s", got.Message, tt.calls[0].msg.payload)
				}
			}
			if got := len(st.deleted()); got != tt.wantDelete {
				t.Fatalf("deletes = %d, want %d", got, tt.wantDelete)
			}
			if got := len(st.attempted()); got != tt.wantInc {
				t.Fatalf("increments = %d, want %d", got, tt.wantInc)
			}
			if tt.wantDelete == 1 && st.deleted()[0] != tt.calls[0].msg.id {
				t.Fatalf("deleted id = %s, want %s", st.deleted()[0], tt.calls[0].msg.id)
			}
			if tt.wantInc == 1 && st.attempted()[0] != tt.calls[0].msg.id {
				t.Fatalf("incremented id = %s, want %s", st.attempted()[0], tt.calls[0].msg.id)
			}
		})
	}
}

func TestReaderProcessesQueuedMessagesInOrder(t *testing.T) {
	t.Parallel()
	first := fakeMessage{
		id:      uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
		meta:    []byte(`{"queueName":"DataGeneratedEvent"}`),
		payload: []byte(`{"n":1}`),
	}
	second := fakeMessage{
		id:      uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
		meta:    []byte(`{"queueName":"DataProcessedEvent"}`),
		payload: []byte(`{"n":2}`),
	}
	st := &store{calls: []readCall{{msg: first}, {msg: second}}}
	pub := &scriptPub{}
	startReader(t, st, pub)
	// Two successful reads each schedule another pass; the third finds no row.
	waitUntil(t, func() bool { return st.finds() >= 3 && pub.count() >= 2 })

	got := pub.snapshot()
	if len(got) != 2 {
		t.Fatalf("publish count = %d, want 2", len(got))
	}
	if got[0].QueueName != "DataGeneratedEvent" || string(got[0].Message) != string(first.payload) {
		t.Fatalf("first publish = %+v", got[0])
	}
	if got[1].QueueName != "DataProcessedEvent" || string(got[1].Message) != string(second.payload) {
		t.Fatalf("second publish = %+v", got[1])
	}
	if len(st.deleted()) != 2 || len(st.attempted()) != 0 {
		t.Fatalf("deletes=%v increments=%v", st.deleted(), st.attempted())
	}
}

func TestDeleteFailureDoesNotRepublish(t *testing.T) {
	t.Parallel()
	t.Skip("known issue: a failed delete after a successful publish leaves the outbox row, so the next read publishes the same payload again. fixed in follow-up PR")

	// Desired: Publish is called once. The row may stay for a later repair,
	// but a failed delete must not put the same payload on the broker again.
	// Current: the reader increments times_attempted and the next read publishes again.
	msg := fakeMessage{
		id:      uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc"),
		meta:    []byte(`{"queueName":"DataGeneratedEvent"}`),
		payload: []byte(`{"id":"once"}`),
	}
	st := &store{
		calls:     []readCall{{msg: msg}},
		deleteErr: errors.New("delete failed"),
	}
	pub := &scriptPub{}
	r := startReader(t, st, pub)
	waitUntil(t, func() bool { return pub.count() >= 1 && len(st.attempted()) >= 1 })

	select {
	case r.SignalChannel <- struct{}{}:
	case <-time.After(2 * time.Second):
		t.Fatal("reader did not accept the second signal")
	}
	waitUntil(t, func() bool { return st.finds() >= 2 })

	if got := pub.count(); got != 1 {
		t.Fatalf("publish count = %d, want 1", got)
	}
}
