package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChainOrder(t *testing.T) {
	t.Parallel()

	var order []string
	mw := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name+"-in")
				next.ServeHTTP(w, r)
				order = append(order, name+"-out")
			})
		}
	}
	handler := Chain(mw("a"), mw("b"), mw("c"))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		order = append(order, "handler")
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	want := []string{"a-in", "b-in", "c-in", "handler", "c-out", "b-out", "a-out"}
	if len(order) != len(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestChainEmptyReturnsHandler(t *testing.T) {
	t.Parallel()
	var called bool
	handler := Chain()(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if !called {
		t.Fatal("handler was not called")
	}
}

func TestLoggingRecordsRequest(t *testing.T) {
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	tests := []struct {
		name        string
		writeStatus int
		wantStatus  int
	}{
		{name: "default status", wantStatus: http.StatusOK},
		{name: "explicit status", writeStatus: http.StatusNotFound, wantStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf.Reset()
			handler := Logging()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.writeStatus != 0 {
					w.WriteHeader(tt.writeStatus)
				}
				if _, err := w.Write([]byte("ok")); err != nil {
					t.Errorf("write body: %v", err)
				}
			}))
			req := httptest.NewRequest(http.MethodPost, "/health?x=1", nil)
			handler.ServeHTTP(httptest.NewRecorder(), req)

			var record map[string]any
			if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
				t.Fatalf("log %q: %v", buf.String(), err)
			}
			if record["msg"] != "handled request" {
				t.Fatalf("msg = %v", record["msg"])
			}
			if record["method"] != http.MethodPost {
				t.Fatalf("method = %v", record["method"])
			}
			if record["path"] != "/health" {
				t.Fatalf("path = %v", record["path"])
			}
			status, ok := record["status"].(float64)
			if !ok || int(status) != tt.wantStatus {
				t.Fatalf("status = %v, want %d", record["status"], tt.wantStatus)
			}
			if _, ok := record["duration_ns"].(float64); !ok {
				t.Fatalf("duration_ns = %v", record["duration_ns"])
			}
		})
	}
}
