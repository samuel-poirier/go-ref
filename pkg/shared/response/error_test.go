package response

import (
	"errors"
	"net/http"
	"testing"
)

func TestErrorDetailError(t *testing.T) {
	t.Parallel()
	plain := &ErrorDetail{Message: "required"}
	if plain.Error() != "required" {
		t.Fatalf("error = %q", plain.Error())
	}
	located := &ErrorDetail{Message: "required", Location: "body.name", Value: ""}
	if located.Error() != "required (body.name: )" {
		t.Fatalf("error = %q", located.Error())
	}
	if located.ErrorDetail() != located {
		t.Fatal("ErrorDetail should return the receiver")
	}
}

func TestErrorModelAddAndStatus(t *testing.T) {
	t.Parallel()
	model := &ErrorModel{Detail: "nope", Status: http.StatusBadRequest}
	if model.Error() != "nope" {
		t.Fatalf("error = %q", model.Error())
	}
	if model.GetStatus() != http.StatusBadRequest {
		t.Fatalf("status = %d", model.GetStatus())
	}
	model.Add(errors.New("plain"))
	model.Add(&ErrorDetail{Message: "typed", Location: "body.id"})
	if len(model.Errors) != 2 {
		t.Fatalf("errors = %+v", model.Errors)
	}
	if model.Errors[0].Message != "plain" || model.Errors[1].Message != "typed" {
		t.Fatalf("errors = %+v", model.Errors)
	}
}

func TestContentType(t *testing.T) {
	t.Parallel()
	model := &ErrorModel{}
	if got := model.ContentType("application/json"); got != "application/problem+json" {
		t.Fatalf("json content type = %q", got)
	}
	if got := model.ContentType("application/cbor"); got != "application/problem+cbor" {
		t.Fatalf("cbor content type = %q", got)
	}
	if got := model.ContentType("text/plain"); got != "text/plain" {
		t.Fatalf("plain content type = %q", got)
	}
}

func TestErrorConstructors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status int
		newErr func(string, ...error) *ErrorModel
	}{
		{"400", http.StatusBadRequest, Error400BadRequest},
		{"401", http.StatusUnauthorized, Error401Unauthorized},
		{"403", http.StatusForbidden, Error403Forbidden},
		{"404", http.StatusNotFound, Error404NotFound},
		{"405", http.StatusMethodNotAllowed, Error405MethodNotAllowed},
		{"406", http.StatusNotAcceptable, Error406NotAcceptable},
		{"409", http.StatusConflict, Error409Conflict},
		{"410", http.StatusGone, Error410Gone},
		{"412", http.StatusPreconditionFailed, Error412PreconditionFailed},
		{"415", http.StatusUnsupportedMediaType, Error415UnsupportedMediaType},
		{"422", http.StatusUnprocessableEntity, Error422UnprocessableEntity},
		{"429", http.StatusTooManyRequests, Error429TooManyRequests},
		{"500", http.StatusInternalServerError, Error500InternalServerError},
		{"501", http.StatusNotImplemented, Error501NotImplemented},
		{"502", http.StatusBadGateway, Error502BadGateway},
		{"503", http.StatusServiceUnavailable, Error503ServiceUnavailable},
		{"504", http.StatusGatewayTimeout, Error504GatewayTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.newErr("detail", errors.New("cause"))
			if got.Status != tt.status || got.Detail != "detail" || got.Title != http.StatusText(tt.status) {
				t.Fatalf("model = %+v", got)
			}
			if len(got.Errors) != 1 || got.Errors[0].Message != "cause" {
				t.Fatalf("errors = %+v", got.Errors)
			}
		})
	}

	notModified := Status304NotModified()
	if notModified.Status != http.StatusNotModified {
		t.Fatalf("status = %d", notModified.Status)
	}
}

func TestNewErrorSkipsNilCause(t *testing.T) {
	t.Parallel()
	got := NewError(http.StatusBadRequest, "bad", nil, errors.New("kept"))
	if len(got.Errors) != 2 {
		t.Fatalf("len = %d", len(got.Errors))
	}
	if got.Errors[0] != nil {
		t.Fatalf("nil cause was materialized: %+v", got.Errors[0])
	}
	if got.Errors[1].Message != "kept" {
		t.Fatalf("errors = %+v", got.Errors)
	}
}

func TestErrorWithHeadersMerges(t *testing.T) {
	t.Parallel()
	base := Error400BadRequest("limited")
	err := ErrorWithHeaders(base, http.Header{"X-Rate-Limit": []string{"10"}})
	err = ErrorWithHeaders(err, http.Header{"X-Rate-Remaining": []string{"0"}, "X-Rate-Limit": []string{"10"}})

	headers, ok := errors.AsType[HeadersError](err)
	if !ok {
		t.Fatalf("type = %T", err)
	}
	got := headers.GetHeaders()
	if len(got["X-Rate-Limit"]) != 2 || got["X-Rate-Remaining"][0] != "0" {
		t.Fatalf("headers = %#v", got)
	}
	if headers.Error() != "limited" {
		t.Fatalf("error = %q", headers.Error())
	}
}
