package validate

import (
	"context"
	"fmt"
	"reflect"
)

// ErrorTag is kept for compatibility. Prefer WithTag for scoped tag selection.
var ErrorTag = "json"

type StructOption interface {
	structOption()
}

type FieldRules struct {
	fieldPtr any
	rules    []Rule
}

func (f *FieldRules) structOption() {}

type tagOption string

func (t tagOption) structOption() {}

// WithTag selects the struct tag used for display field names for this
// ValidateStruct call without mutating global ErrorTag.
func WithTag(tag string) StructOption {
	return tagOption(tag)
}

func Field(fieldPtr any, rules ...Rule) *FieldRules {
	return &FieldRules{
		fieldPtr: fieldPtr,
		rules:    rules,
	}
}

func ValidateStruct(structPtr any, options ...StructOption) error {
	return ValidateStructWithContext(nil, structPtr, options...)
}

func ValidateStructWithContext(
	ctx context.Context,
	structPtr any,
	options ...StructOption,
) error {
	value := reflect.ValueOf(structPtr)
	if value.Kind() != reflect.Pointer ||
		!value.IsNil() && value.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("validate: only a pointer to a struct can be validated")
	}
	if value.IsNil() {
		return nil
	}

	structValue := value.Elem()
	tag := ErrorTag
	var fields []*FieldRules
	for _, option := range options {
		switch opt := option.(type) {
		case tagOption:
			tag = string(opt)
		case *FieldRules:
			if opt != nil {
				fields = append(fields, opt)
			}
		}
	}

	var issues []Issue
	for _, fieldRules := range fields {
		field, path, err := findStructField(structValue, fieldRules.fieldPtr)
		if err != nil {
			return err
		}

		fieldValue := fieldValueByIndex(structValue, path)
		if !fieldValue.IsValid() {
			return fmt.Errorf("validate: field not found")
		}

		display := displayFieldName(field, tag)
		err = validateValue(ctx, fieldValue.Interface(), fieldRules.rules)
		if err == nil {
			continue
		}

		issues = append(
			issues,
			prefixIssues(issuesFromError(err), field.Name, display)...,
		)
	}

	if len(issues) == 0 {
		return nil
	}
	return &Errors{Issues: issues}
}

func findStructField(
	structValue reflect.Value,
	fieldPtr any,
) (*reflect.StructField, []int, error) {
	fv := reflect.ValueOf(fieldPtr)
	if fv.Kind() != reflect.Pointer || fv.IsNil() {
		return nil, nil, fmt.Errorf("validate: field must be a non-nil pointer")
	}

	ptr := fv.Pointer()
	field, path := findFieldByAddress(structValue, ptr, nil)
	if field == nil {
		return nil, nil, fmt.Errorf("validate: field not found in struct")
	}
	return field, path, nil
}

func findFieldByAddress(
	structValue reflect.Value,
	ptr uintptr,
	prefix []int,
) (*reflect.StructField, []int) {
	typ := structValue.Type()
	for i := typ.NumField() - 1; i >= 0; i-- {
		sf := typ.Field(i)
		fieldValue := structValue.Field(i)
		path := append(append([]int(nil), prefix...), i)

		if fieldValue.CanAddr() && fieldValue.Addr().Pointer() == ptr {
			return &sf, path
		}

		if sf.Anonymous && sf.Type.Kind() == reflect.Struct {
			if found, foundPath := findFieldByAddress(
				fieldValue,
				ptr,
				path,
			); found != nil {
				return found, foundPath
			}
		} else if sf.Anonymous && sf.Type.Kind() == reflect.Pointer &&
			sf.Type.Elem().Kind() == reflect.Struct && !fieldValue.IsNil() {
			if found, foundPath := findFieldByAddress(
				fieldValue.Elem(),
				ptr,
				path,
			); found != nil {
				return found, foundPath
			}
		}
	}
	return nil, nil
}

func fieldValueByIndex(structValue reflect.Value, path []int) reflect.Value {
	value := structValue
	for _, index := range path {
		if value.Kind() == reflect.Pointer {
			if value.IsNil() {
				return reflect.Value{}
			}
			value = value.Elem()
		}
		value = value.Field(index)
	}
	return value
}

func displayFieldName(field *reflect.StructField, tag string) string {
	if tag != "" {
		if raw := field.Tag.Get(tag); raw != "" && raw != "-" {
			if name := trimTagName(raw); name != "" {
				return name
			}
		}
	}
	return field.Name
}
