package validate

import (
	"context"
	"database/sql/driver"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

type Rule interface {
	Validate(value any) error
}

type RuleWithContext interface {
	Rule
	ValidateWithContext(ctx context.Context, value any) error
}

type Validatable interface {
	Validate() error
}

type ValidatableWithContext interface {
	ValidateWithContext(ctx context.Context) error
}

func Validate(value any, rules ...Rule) error {
	return validateValue(nil, value, rules)
}

func ValidateWithContext(ctx context.Context, value any, rules ...Rule) error {
	return validateValue(ctx, value, rules)
}

func validateValue(ctx context.Context, value any, rules []Rule) error {
	for _, rule := range rules {
		if rule == nil {
			continue
		}

		var err error
		if ctx != nil {
			if contextual, ok := rule.(RuleWithContext); ok {
				err = contextual.ValidateWithContext(ctx, value)
			} else {
				err = rule.Validate(value)
			}
		} else {
			err = rule.Validate(value)
		}
		if err != nil {
			return err
		}
	}

	if isNilValue(value) {
		return nil
	}

	if ctx != nil {
		if v, ok := value.(ValidatableWithContext); ok {
			return v.ValidateWithContext(ctx)
		}
	}
	if v, ok := value.(Validatable); ok {
		return v.Validate()
	}

	rv := reflect.ValueOf(value)
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}

	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		return validateEachValue(ctx, rv, false)
	case reflect.Map:
		return validateEachValue(ctx, rv, true)
	}

	return nil
}

func validateEachValue(
	ctx context.Context,
	rv reflect.Value,
	isMap bool,
) error {
	var issues []Issue

	if isMap {
		for _, key := range rv.MapKeys() {
			value := rv.MapIndex(key)
			if isNilReflectValue(value) {
				continue
			}

			err := validateValue(ctx, value.Interface(), nil)
			if err == nil {
				continue
			}

			keyStr := fmt.Sprintf("%v", key.Interface())
			issues = append(
				issues,
				prefixIssues(
					issuesFromError(err),
					keyStr,
					"["+keyStr+"]",
				)...,
			)
		}
	} else {
		for i := 0; i < rv.Len(); i++ {
			value := rv.Index(i)
			if isNilReflectValue(value) {
				continue
			}

			err := validateValue(ctx, value.Interface(), nil)
			if err == nil {
				continue
			}

			key := strconv.Itoa(i)
			issues = append(
				issues,
				prefixIssues(
					issuesFromError(err),
					key,
					"["+key+"]",
				)...,
			)
		}
	}

	if len(issues) == 0 {
		return nil
	}
	return &Errors{Issues: issues}
}

func isNilValue(value any) bool {
	if value == nil {
		return true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return rv.IsNil()
	default:
		return false
	}
}

func isNilReflectValue(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return value.IsNil()
	default:
		return false
	}
}

// Indirect follows pointers/interfaces, SQL Valuers and returns whether the
// value is nil.
func Indirect(value any) (any, bool) {
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Invalid:
		return nil, true
	case reflect.Pointer, reflect.Interface:
		if rv.IsNil() {
			return nil, true
		}
		return Indirect(rv.Elem().Interface())
	case reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		if rv.IsNil() {
			return nil, true
		}
	}

	if valuer, ok := value.(driver.Valuer); ok {
		v, err := valuer.Value()
		if err == nil {
			if v == nil {
				return nil, true
			}
			return Indirect(v)
		}
	}

	return value, false
}

func IsEmpty(value any) bool {
	if value == nil {
		return true
	}

	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String, reflect.Array, reflect.Map, reflect.Slice:
		return rv.Len() == 0
	case reflect.Bool:
		return !rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return rv.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return rv.Float() == 0
	case reflect.Pointer, reflect.Interface:
		if rv.IsNil() {
			return true
		}
		return IsEmpty(rv.Elem().Interface())
	}

	return false
}

func StringOrBytes(value any) (bool, string, bool, []byte) {
	switch v := value.(type) {
	case string:
		return true, v, false, nil
	case []byte:
		return false, "", true, v
	default:
		return false, "", false, nil
	}
}

func trimTagName(raw string) string {
	parts := strings.SplitN(raw, ",", 2)
	return strings.TrimSpace(parts[0])
}
