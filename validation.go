package pyrin

import (
	"errors"
	"reflect"
	"strings"

	"github.com/nanoteck137/pyrin/validate"
)

type ValidationSource string

const (
	ValidationSourceQuery  ValidationSource = "query"
	ValidationSourcePath   ValidationSource = "path"
	ValidationSourceHeader ValidationSource = "header"
	ValidationSourceBody   ValidationSource = "body"
	ValidationSourceForm   ValidationSource = "form"
)

// ValidationIssue describes one field/request validation failure.
type ValidationIssue struct {
	Source  ValidationSource `json:"source"`
	Field   string           `json:"field"`
	Code    string           `json:"code"`
	Message string           `json:"message"`
	Params  map[string]any   `json:"params,omitempty"`
}

// ValidationDetails is stored in Error.Extra for VALIDATION_ERROR responses.
type ValidationDetails struct {
	Issues []ValidationIssue `json:"issues"`
}

// ValidationError creates a structured validation error.
func ValidationError(issues ...ValidationIssue) *Error {
	return NewError(ErrTypeValidationError, "Validation failed").
		WithExtra(ValidationDetails{Issues: issues})
}

func validationIssuesFromValidate(
	source ValidationSource,
	tag string,
	typ reflect.Type,
	err error,
) []ValidationIssue {
	if err == nil {
		return nil
	}

	var validationErrors *validate.Errors
	if errors.As(err, &validationErrors) {
		issues := make([]ValidationIssue, 0, len(validationErrors.Issues))
		for _, issue := range validationErrors.Issues {
			field := resolveValidationField(typ, issue.Path, tag)
			if field == "" {
				field = issue.Field
			}
			if field == "" {
				field = "validation"
			}
			issues = append(issues, ValidationIssue{
				Source:  source,
				Field:   field,
				Code:    issue.Code,
				Message: issue.Message,
				Params:  cloneValidationParams(issue.Params),
			})
		}
		return issues
	}

	var validationErr validate.Error
	if errors.As(err, &validationErr) {
		field := resolveValidationField(typ, nil, tag)
		if field == "" {
			field = "validation"
		}
		return []ValidationIssue{{
			Source:  source,
			Field:   field,
			Code:    validationErr.Code,
			Message: validationErr.Error(),
			Params:  cloneValidationParams(validationErr.Params),
		}}
	}

	var validationErrPtr *validate.Error
	if errors.As(err, &validationErrPtr) && validationErrPtr != nil {
		field := resolveValidationField(typ, nil, tag)
		if field == "" {
			field = "validation"
		}
		return []ValidationIssue{{
			Source:  source,
			Field:   field,
			Code:    validationErrPtr.Code,
			Message: validationErrPtr.Error(),
			Params:  cloneValidationParams(validationErrPtr.Params),
		}}
	}

	field := resolveValidationField(typ, nil, tag)
	if field == "" {
		field = "validation"
	}
	return []ValidationIssue{{
		Source:  source,
		Field:   field,
		Code:    validate.CodeInvalid,
		Message: err.Error(),
	}}
}

func cloneValidationParams(params map[string]any) map[string]any {
	if params == nil {
		return nil
	}
	res := make(map[string]any, len(params))
	for key, value := range params {
		res[key] = value
	}
	return res
}

func resolveValidationField(
	typ reflect.Type,
	path []string,
	tag string,
) string {
	if typ == nil || len(path) == 0 {
		return ""
	}
	if tag == "" {
		tag = "json"
	}

	var b strings.Builder
	for _, segment := range path {
		for typ != nil && typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ == nil {
			return ""
		}

		switch typ.Kind() {
		case reflect.Struct:
			field, ok := typ.FieldByName(segment)
			if !ok {
				return ""
			}
			name := validationTagName(field, tag)
			if name == "" {
				name = field.Name
			}
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(name)
			typ = field.Type
		case reflect.Slice, reflect.Array, reflect.Map:
			b.WriteByte('[')
			b.WriteString(segment)
			b.WriteByte(']')
			typ = typ.Elem()
		default:
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(segment)
			return b.String()
		}
	}
	return b.String()
}

func validationTagName(field reflect.StructField, tag string) string {
	raw := field.Tag.Get(tag)
	if raw == "" || raw == "-" {
		return ""
	}
	name := strings.SplitN(raw, ",", 2)[0]
	return strings.TrimSpace(name)
}

func validationBindTypeName(typ reflect.Type) string {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if reflect.PointerTo(typ).Implements(textUnmarshalerType) {
		return "value"
	}
	switch typ.Kind() {
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "integer"
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return "non-negative integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.String:
		return "string"
	case reflect.Slice, reflect.Array:
		return validationBindTypeName(typ.Elem())
	default:
		return "value"
	}
}

func invalidBindIssue(
	source ValidationSource,
	field string,
	typ reflect.Type,
) ValidationIssue {
	return ValidationIssue{
		Source:  source,
		Field:   field,
		Code:    "invalid_type",
		Message: "must be a valid " + validationBindTypeName(typ),
	}
}
