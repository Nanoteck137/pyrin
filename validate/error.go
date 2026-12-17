package validate

import (
	"errors"
	"strings"
	"text/template"
)

const (
	CodeRequired = "required"
	CodeNil      = "nil"
	CodeEmpty    = "empty"
	CodeNotNil   = "not_nil"
	CodeMin      = "min"
	CodeMax      = "max"
	CodeLength   = "length"
	CodeIn       = "in"
	CodeNotIn    = "not_in"
	CodeMatch    = "match"
	CodeInvalid  = "invalid"
)

type Error interface {
	error
	Code() string
	Message() string
	Params() map[string]any
	WithMessage(message string) Error
	WithParams(params map[string]any) Error
}

type ErrorObject struct {
	code    string
	message string
	params  map[string]any
}

func NewError(code, message string) ErrorObject {
	return ErrorObject{
		code:    code,
		message: message,
	}
}

func (e ErrorObject) Error() string {
	return renderMessage(e.message, e.params)
}

func (e ErrorObject) Code() string {
	return e.code
}

func (e ErrorObject) Message() string {
	return e.message
}

func (e ErrorObject) Params() map[string]any {
	return cloneParams(e.params)
}

func (e ErrorObject) WithMessage(message string) Error {
	e.message = message
	return e
}

func (e ErrorObject) WithParams(params map[string]any) Error {
	e.params = cloneParams(params)
	return e
}

func (e ErrorObject) WithParam(name string, value any) Error {
	params := cloneParams(e.params)
	if params == nil {
		params = make(map[string]any)
	}
	params[name] = value
	e.params = params
	return e
}

func (e ErrorObject) SetMessage(message string) Error {
	return e.WithMessage(message)
}

func (e ErrorObject) SetParams(params map[string]any) Error {
	return e.WithParams(params)
}

func (e ErrorObject) AddParam(name string, value any) Error {
	return e.WithParam(name, value)
}

func (e ErrorObject) String() string {
	return e.Error()
}

func renderMessage(message string, params map[string]any) string {
	if len(params) == 0 || !strings.Contains(message, "{{") {
		return message
	}

	tmpl, err := template.New("validation-error").Parse(message)
	if err != nil {
		return message
	}

	var b strings.Builder
	if err := tmpl.Execute(&b, params); err != nil {
		return message
	}
	return b.String()
}

func cloneParams(params map[string]any) map[string]any {
	if params == nil {
		return nil
	}
	res := make(map[string]any, len(params))
	for key, value := range params {
		res[key] = value
	}
	return res
}

func withParam(err Error, key string, value any) Error {
	params := cloneParams(err.Params())
	if params == nil {
		params = make(map[string]any)
	}
	params[key] = value
	return err.WithParams(params)
}

// Issue is a single structured validation failure.
type Issue struct {
	Path    []string       `json:"-"`
	Field   string         `json:"field"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Params  map[string]any `json:"params,omitempty"`
	Cause   error          `json:"-"`
}

func (i Issue) Error() string {
	if i.Field != "" {
		return i.Field + ": " + i.Message
	}
	return i.Message
}

func (i Issue) Unwrap() error {
	return i.Cause
}

// Errors is a collection of structured validation issues.
type Errors struct {
	Issues []Issue
}

func (e *Errors) Error() string {
	if e == nil || len(e.Issues) == 0 {
		return ""
	}

	parts := make([]string, 0, len(e.Issues))
	for _, issue := range e.Issues {
		parts = append(parts, issue.Error())
	}
	return strings.Join(parts, "; ") + "."
}

func (e *Errors) Unwrap() []error {
	if e == nil {
		return nil
	}
	var res []error
	for _, issue := range e.Issues {
		if issue.Cause != nil {
			res = append(res, issue.Cause)
		}
	}
	return res
}

func (e *Errors) Len() int {
	if e == nil {
		return 0
	}
	return len(e.Issues)
}

func (e *Errors) Empty() bool {
	return e.Len() == 0
}

func (e *Errors) Fields() map[string][]Issue {
	res := make(map[string][]Issue)
	for _, issue := range e.Issues {
		res[issue.Field] = append(res[issue.Field], issue)
	}
	return res
}

func issuesFromError(err error) []Issue {
	if err == nil {
		return nil
	}

	var errs *Errors
	if errors.As(err, &errs) {
		return append([]Issue(nil), errs.Issues...)
	}

	var validationErr Error
	if errors.As(err, &validationErr) {
		return []Issue{{
			Code:    validationErr.Code(),
			Message: validationErr.Error(),
			Params:  cloneParams(validationErr.Params()),
		}}
	}

	return []Issue{{
		Code:    CodeInvalid,
		Message: err.Error(),
		Cause:   err,
	}}
}

func prefixIssues(issues []Issue, field string, display string) []Issue {
	res := make([]Issue, 0, len(issues))
	for _, issue := range issues {
		next := issue
		next.Path = append([]string{field}, issue.Path...)
		next.Field = joinFieldPath(display, issue.Field)
		res = append(res, next)
	}
	return res
}

func joinFieldPath(parent, child string) string {
	switch {
	case parent == "":
		return child
	case child == "":
		return parent
	case strings.HasPrefix(child, "["):
		return parent + child
	default:
		return parent + "." + child
	}
}
