package pyrin

import (
	"fmt"
	"net/http"
)

const (
	ErrTypeUnknownError        ErrorType = "UNKNOWN_ERROR"
	ErrTypeRouteNotFound       ErrorType = "ROUTE_NOT_FOUND"
	ErrTypeValidationError     ErrorType = "VALIDATION_ERROR"
	ErrTypeFormValidationError ErrorType = "FORM_VALIDATION_ERROR"
	ErrTypeEmptyBody           ErrorType = "EMPTY_BODY_ERROR"
	ErrTypeBadContentType      ErrorType = "BAD_CONTENT_TYPE_ERROR"
)

var GlobalErrors = []ErrorType{
	ErrTypeUnknownError,
	ErrTypeRouteNotFound,
	ErrTypeValidationError,
	ErrTypeFormValidationError,
	ErrTypeEmptyBody,
	ErrTypeBadContentType,
}

type ErrorType string

func (e ErrorType) String() string {
	return string(e)
}

var defaultErrorStatus = map[ErrorType]int{
	ErrTypeUnknownError:        http.StatusInternalServerError,
	ErrTypeRouteNotFound:       http.StatusNotFound,
	ErrTypeValidationError:     http.StatusBadRequest,
	ErrTypeFormValidationError: http.StatusBadRequest,
	ErrTypeEmptyBody:           http.StatusBadRequest,
	ErrTypeBadContentType:      http.StatusBadRequest,
}

// DefaultStatus returns the default HTTP status code for this error type.
// Custom error types should use one of the typed constructors (or set Code
// explicitly) when their default is not 500.
func (e ErrorType) DefaultStatus() int {
	if code, exists := defaultErrorStatus[e]; exists {
		return code
	}
	return http.StatusInternalServerError
}

type NoContentError struct {
	Code int `json:"code"`
}

func (e *NoContentError) Error() string {
	return fmt.Sprintf("no content error %d", e.Code)
}

type Error struct {
	Code    int       `json:"code"`
	Type    ErrorType `json:"type"`
	Message string    `json:"message"`
	Extra   any       `json:"extra,omitempty"`

	cause error
}

func (e *Error) Error() string {
	return e.Message
}

func (e *Error) Unwrap() error {
	return e.cause
}

func (e *Error) Cause() error {
	return e.cause
}

// WithCause attaches an internal error cause. The cause is available through
// errors.Is/errors.As and Unwrap, but is never serialized to clients.
func (e *Error) WithCause(err error) *Error {
	e.cause = err
	return e
}

// WithExtra attaches structured extra error details.
func (e *Error) WithExtra(extra any) *Error {
	e.Extra = extra
	return e
}

func NewError(errorType ErrorType, message string) *Error {
	if message == "" {
		message = errorType.String()
	}
	return &Error{
		Code:    errorType.DefaultStatus(),
		Type:    errorType,
		Message: message,
	}
}

func NewErrorf(
	errorType ErrorType,
	format string,
	args ...any,
) *Error {
	return NewError(errorType, fmt.Sprintf(format, args...))
}

func WrapError(errorType ErrorType, message string, cause error) *Error {
	return NewError(errorType, message).WithCause(cause)
}

func BadRequest(errorType ErrorType, message string) *Error {
	return newStatusError(http.StatusBadRequest, errorType, message)
}

func Unauthorized(errorType ErrorType, message string) *Error {
	return newStatusError(http.StatusUnauthorized, errorType, message)
}

func Forbidden(errorType ErrorType, message string) *Error {
	return newStatusError(http.StatusForbidden, errorType, message)
}

func NotFound(errorType ErrorType, message string) *Error {
	return newStatusError(http.StatusNotFound, errorType, message)
}

func Conflict(errorType ErrorType, message string) *Error {
	return newStatusError(http.StatusConflict, errorType, message)
}

func UnprocessableEntity(errorType ErrorType, message string) *Error {
	return newStatusError(
		http.StatusUnprocessableEntity,
		errorType,
		message,
	)
}

func InternalServerError(errorType ErrorType, message string) *Error {
	return newStatusError(
		http.StatusInternalServerError,
		errorType,
		message,
	)
}

func newStatusError(code int, errorType ErrorType, message string) *Error {
	if message == "" {
		message = errorType.String()
	}
	return &Error{
		Code:    code,
		Type:    errorType,
		Message: message,
	}
}

type Response struct {
	Success bool   `json:"success"`
	Data    any    `json:"data,omitempty"`
	Error   *Error `json:"error,omitempty"`
}

func SuccessResponse(data any) Response {
	return Response{
		Success: true,
		Data:    data,
	}
}

func ErrorResponse(err Error) Response {
	return Response{
		Success: false,
		Error:   &err,
	}
}

func RouteNotFound() *Error {
	return NewError(ErrTypeRouteNotFound, "Route not found")
}

func ValidationError(extra any) *Error {
	return NewError(ErrTypeValidationError, "Validation error").
		WithExtra(extra)
}

func FormValidationError(extra any) *Error {
	return NewError(ErrTypeFormValidationError, "Form Validation error").
		WithExtra(extra)
}

func EmptyBody() *Error {
	return NewError(ErrTypeEmptyBody, "Empty body")
}

func BadContentType(expected string) *Error {
	return NewError(
		ErrTypeBadContentType,
		"Bad Content-Type expected: "+expected,
	)
}

func NoContentNotFound() *NoContentError {
	return &NoContentError{
		Code: http.StatusNotFound,
	}
}
