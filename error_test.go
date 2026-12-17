package pyrin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestErrorTypeDefaultStatus(t *testing.T) {
	cases := map[ErrorType]int{
		ErrTypeUnknownError:        http.StatusInternalServerError,
		ErrTypeRouteNotFound:       http.StatusNotFound,
		ErrTypeValidationError:     http.StatusBadRequest,
		ErrTypeFormValidationError: http.StatusBadRequest,
		ErrTypeEmptyBody:           http.StatusBadRequest,
		ErrTypeBadContentType:      http.StatusBadRequest,
		"UNKNOWN_CUSTOM":           http.StatusInternalServerError,
	}
	for errorType, want := range cases {
		if got := errorType.DefaultStatus(); got != want {
			t.Errorf("%s.DefaultStatus() = %d, want %d", errorType, got, want)
		}
	}
}

func TestErrorConstructors(t *testing.T) {
	const custom ErrorType = "CUSTOM_ERROR"

	cases := []struct {
		name string
		err  *Error
		code int
	}{
		{"bad request", BadRequest(custom, "bad"), 400},
		{"unauthorized", Unauthorized(custom, "no auth"), 401},
		{"forbidden", Forbidden(custom, "nope"), 403},
		{"not found", NotFound(custom, "missing"), 404},
		{"conflict", Conflict(custom, "taken"), 409},
		{"unprocessable", UnprocessableEntity(custom, "invalid"), 422},
		{"internal", InternalServerError(custom, "failed"), 500},
		{"new", NewError(custom, "plain"), 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err.Code != tc.code {
				t.Fatalf("Code = %d, want %d", tc.err.Code, tc.code)
			}
			if tc.err.Type != custom {
				t.Fatalf("Type = %q, want %q", tc.err.Type, custom)
			}
			if tc.err.Message == "" {
				t.Fatal("Message is empty")
			}
		})
	}

	cause := errors.New("root cause")
	err := BadRequest(custom, "bad").WithCause(cause).WithExtra(map[string]string{
		"field": "invalid",
	})
	if !errors.Is(err, cause) {
		t.Fatal("errors.Is did not find cause")
	}
	if err.Cause() != cause {
		t.Fatal("Cause() did not return cause")
	}
	extra, ok := err.Extra.(map[string]string)
	if !ok || extra["field"] != "invalid" {
		t.Fatalf("Extra = %#v", err.Extra)
	}

	wrapped := WrapError(custom, "wrapped", cause)
	if !errors.Is(wrapped, cause) {
		t.Fatal("WrapError did not preserve cause")
	}
	if got := NewErrorf(custom, "value %d", 7); got.Message != "value 7" {
		t.Fatalf("NewErrorf message = %q", got.Message)
	}
}

func TestErrorHandlerPreservesDeclaredAndWrappedErrors(t *testing.T) {
	const custom ErrorType = "CUSTOM_ERROR"

	cause := errors.New("root cause")
	var callbackErr error

	server := NewServer(&ServerConfig{
		ErrorCallback: func(err error) {
			callbackErr = err
		},
		RegisterHandlers: func(router Router) {
			router.Group("/").Register(Get(
				"Fail",
				"/fail",
				nil,
				func(c Context) (any, error) {
					return nil, fmt.Errorf(
						"outer: %w",
						BadRequest(custom, "bad request").WithCause(cause),
					)
				},
			))
		},
	})

	rec := serveTestRequest(t, server, http.MethodGet, "/fail")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !errors.Is(callbackErr, cause) {
		t.Fatal("callback error did not preserve cause")
	}

	var body struct {
		Success bool `json:"success"`
		Error   struct {
			Code    int    `json:"code"`
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Success || body.Error.Code != 400 ||
		body.Error.Type != string(custom) ||
		body.Error.Message != "bad request" {
		t.Fatalf("body = %+v", body)
	}
}

func TestBindingErrorsPreserveCause(t *testing.T) {
	c := newTestContext(http.MethodGet, "/?page=invalid", nil)
	_, err := Query[queryBindingRequest](c)
	apiErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("error = %T", err)
	}
	if apiErr.Unwrap() == nil {
		t.Fatal("query binding error did not preserve cause")
	}

	_, err = Body[bodyBindingRequest](newBodyContext(`{"name":`))
	apiErr, ok = err.(*Error)
	if !ok {
		t.Fatalf("error = %T", err)
	}
	if apiErr.Unwrap() == nil {
		t.Fatal("body decode error did not preserve cause")
	}
}
