package response

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-playground/validator/v10"
)

func TestWriteJSONOk(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	payload := map[string]string{"data": "hello"}
	if err := WriteJSONOk(rec, payload); err != nil {
		t.Fatalf("WriteJSONOk: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("content type = %q", got)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body["data"] != "hello" {
		t.Fatalf("body = %#v", body)
	}
}

func TestProblemWriters(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		write  func(http.ResponseWriter) error
		status int
		typ    string
		detail string
	}{
		{
			name: "bad request",
			write: func(w http.ResponseWriter) error {
				return WriteJSONBadRequest(w, "missing data", errors.New("data is required"))
			},
			status: http.StatusBadRequest,
			typ:    "https://datatracker.ietf.org/doc/html/rfc9110#section-15.5.1",
			detail: "missing data",
		},
		{
			name:   "not found",
			write:  WriteNotFound,
			status: http.StatusNotFound,
			typ:    "https://datatracker.ietf.org/doc/html/rfc9110#section-15.5.5",
			detail: "object not found",
		},
		{
			name: "internal",
			write: func(w http.ResponseWriter) error {
				return WriteInternalServerError(w, "broker down")
			},
			status: http.StatusInternalServerError,
			typ:    "https://datatracker.ietf.org/doc/html/rfc9110#section-15.6.1",
			detail: "broker down",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			if err := tt.write(rec); err != nil {
				t.Fatalf("write: %v", err)
			}
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d", rec.Code, tt.status)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Fatalf("content type = %q", got)
			}
			var body ErrorModel
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body: %v", err)
			}
			if body.Type != tt.typ || body.Detail != tt.detail || body.Status != tt.status {
				t.Fatalf("problem = %+v", body)
			}
			if body.Title != http.StatusText(tt.status) {
				t.Fatalf("title = %q", body.Title)
			}
		})
	}
}

func TestWriteJSONBadRequestFromValidationErrors(t *testing.T) {
	t.Parallel()
	type body struct {
		Name string `validate:"required"`
	}
	err := validator.New().Struct(body{})
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		t.Fatalf("err = %T %v", err, err)
	}
	rec := httptest.NewRecorder()
	if err := WriteJSONBadRequestFromValidationErrors(rec, verrs); err != nil {
		t.Fatalf("write: %v", err)
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
	var problem ErrorModel
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("body: %v", err)
	}
	if problem.Detail != "validation errors" || len(problem.Errors) != 1 {
		t.Fatalf("problem = %+v", problem)
	}
	if problem.Errors[0].Message == "" {
		t.Fatal("expected a validation message")
	}
}
