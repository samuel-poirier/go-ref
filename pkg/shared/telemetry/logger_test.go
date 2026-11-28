package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"testing"
)

type fakeHandler struct {
	enabled bool
	records int
	err     error
	attrs   []string
	group   string
}

func (f *fakeHandler) Enabled(context.Context, slog.Level) bool { return f.enabled }

func (f *fakeHandler) Handle(context.Context, slog.Record) error {
	f.records++
	return f.err
}

func (f *fakeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *f
	for _, attr := range attrs {
		next.attrs = append(next.attrs, attr.Key)
	}
	return &next
}

func (f *fakeHandler) WithGroup(name string) slog.Handler {
	next := *f
	next.group = name
	return &next
}

func TestMultiHandler(t *testing.T) {
	t.Parallel()
	first := &fakeHandler{enabled: false}
	second := &fakeHandler{enabled: true}
	handler := &multiHandler{handlers: []slog.Handler{first, second}}

	if !handler.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("expected enabled when any handler is enabled")
	}
	if (&multiHandler{handlers: []slog.Handler{first}}).Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("expected disabled when every handler is disabled")
	}

	first.err = errors.New("full")
	err := handler.Handle(context.Background(), slog.Record{})
	if !errors.Is(err, first.err) {
		t.Fatalf("err = %v", err)
	}
	if first.records != 1 || second.records != 0 {
		t.Fatalf("records = %d, %d", first.records, second.records)
	}

	first.err = nil
	grouped := handler.WithGroup("request")
	group, ok := grouped.(*multiHandler)
	if !ok || len(group.handlers) != 2 {
		t.Fatalf("group handler = %#v", grouped)
	}
	inner, ok := group.handlers[0].(*fakeHandler)
	if !ok || inner.group != "request" {
		t.Fatalf("inner group = %#v", group.handlers[0])
	}

	withAttrs := handler.WithAttrs([]slog.Attr{slog.String("saga_id", "abc")})
	attributed, ok := withAttrs.(*multiHandler)
	if !ok {
		t.Fatalf("attrs handler = %#v", withAttrs)
	}
	inner, ok = attributed.handlers[1].(*fakeHandler)
	if !ok || len(inner.attrs) != 1 || inner.attrs[0] != "saga_id" {
		t.Fatalf("attrs = %#v", attributed.handlers[1])
	}
}
