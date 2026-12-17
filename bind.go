package pyrin

import (
	"encoding"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/nanoteck137/pyrin/validate"
)

var textUnmarshalerType = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()

// Query binds query string parameters into T using `query` struct tags.
//
// Tag syntax supports a parameter name, `-` to ignore a field, and
// `default=<value>` as an option:
//
//	Page int `query:"page,default=0"`
//
// Supported field types are string, bool, signed/unsigned integers, floats,
// pointers to those types, slices of those types (repeated query values), and
// types implementing encoding.TextUnmarshaler.
func Query[T any](c Context) (T, error) {
	return bindStruct[T](
		c,
		"query",
		ValidationSourceQuery,
		func(c Context, name string) ([]string, bool) {
			values, exists := c.Request().URL.Query()[name]
			return values, exists
		},
	)
}

// Params binds path parameters into T using `path` struct tags.
func Params[T any](c Context) (T, error) {
	return bindStruct[T](
		c,
		"path",
		ValidationSourcePath,
		func(c Context, name string) ([]string, bool) {
			value := c.Param(name)
			if value == "" {
				return nil, false
			}
			return []string{value}, true
		},
	)
}

// Headers binds request headers into T using `header` struct tags.
func Headers[T any](c Context) (T, error) {
	return bindStruct[T](
		c,
		"header",
		ValidationSourceHeader,
		func(c Context, name string) ([]string, bool) {
			values := c.Request().Header.Values(name)
			if len(values) == 0 {
				return nil, false
			}
			return values, true
		},
	)
}

// Form binds multipart form value fields into T using `form` struct tags.
// Files are read separately with FormFiles.
func Form[T any](c Context) (T, error) {
	return bindStruct[T](
		c,
		"form",
		ValidationSourceForm,
		func(c Context, name string) ([]string, bool) {
			req := c.Request()
			if req.MultipartForm != nil {
				values, exists := req.MultipartForm.Value[name]
				if exists {
					return values, true
				}
			}
			if req.PostForm != nil {
				values, exists := req.PostForm[name]
				if exists {
					return values, true
				}
			}
			return nil, false
		},
	)
}

func bindStruct[T any](
	c Context,
	tag string,
	source ValidationSource,
	get func(c Context, name string) ([]string, bool),
) (T, error) {
	var res T

	rv := reflect.ValueOf(&res).Elem()
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			rv.Set(reflect.New(rv.Type().Elem()))
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return res, fmt.Errorf(
			"pyrin: cannot bind %s into %s", tag, rv.Type(),
		)
	}

	var issues []ValidationIssue
	var firstErr error
	typ := rv.Type()
	for i := 0; i < typ.NumField(); i++ {
		sf := typ.Field(i)
		if sf.PkgPath != "" || sf.Anonymous {
			continue
		}

		rawTag := sf.Tag.Get(tag)
		if rawTag == "" || rawTag == "-" {
			continue
		}

		name, opts := parseBindTag(rawTag)
		if name == "" || name == "-" {
			continue
		}

		values, exists := get(c, name)
		if !exists || len(values) == 0 {
			if def, hasDefault := opts["default"]; hasDefault {
				values = []string{def}
				exists = true
			}
		}
		if !exists || len(values) == 0 {
			continue
		}

		fv := rv.Field(i)
		if fv.Kind() == reflect.Slice {
			if err := setBindSlice(fv, values); err != nil {
				issues = append(
					issues,
					invalidBindIssue(source, name, fv.Type()),
				)
				if firstErr == nil {
					firstErr = err
				}
			}
			continue
		}

		if err := setBindValue(fv, values[0]); err != nil {
			issues = append(
				issues,
				invalidBindIssue(source, name, fv.Type()),
			)
			if firstErr == nil {
				firstErr = err
			}
		}
	}

	if len(issues) > 0 {
		return res, ValidationError(issues...).WithCause(firstErr)
	}

	target := any(&res)
	if reflect.ValueOf(res).Kind() == reflect.Pointer {
		target = res
	}
	if err := validateRequest(target, source, tag); err != nil {
		return res, err
	}

	return res, nil
}

func parseBindTag(raw string) (string, map[string]string) {
	parts := strings.Split(raw, ",")
	name := strings.TrimSpace(parts[0])
	opts := make(map[string]string)
	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			opts[strings.TrimSpace(kv[0])] = kv[1]
		} else {
			opts[kv[0]] = "true"
		}
	}
	return name, opts
}

func setBindSlice(fv reflect.Value, values []string) error {
	out := reflect.MakeSlice(fv.Type(), len(values), len(values))
	for i, raw := range values {
		if err := setBindValue(out.Index(i), raw); err != nil {
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}
	fv.Set(out)
	return nil
}

func setBindValue(fv reflect.Value, raw string) error {
	if fv.Kind() == reflect.Pointer {
		if fv.IsNil() {
			fv.Set(reflect.New(fv.Type().Elem()))
		}
		return setBindValue(fv.Elem(), raw)
	}

	if fv.CanAddr() && fv.Addr().Type().Implements(textUnmarshalerType) {
		if err := fv.Addr().Interface().(encoding.TextUnmarshaler).UnmarshalText(
			[]byte(raw),
		); err != nil {
			return err
		}
		return nil
	}

	switch fv.Kind() {
	case reflect.String:
		fv.SetString(raw)
	case reflect.Bool:
		value, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return err
		}
		fv.SetBool(value)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value, err := strconv.ParseInt(
			strings.TrimSpace(raw), 10, fv.Type().Bits(),
		)
		if err != nil {
			return err
		}
		fv.SetInt(value)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		value, err := strconv.ParseUint(
			strings.TrimSpace(raw), 10, fv.Type().Bits(),
		)
		if err != nil {
			return err
		}
		fv.SetUint(value)
	case reflect.Float32, reflect.Float64:
		value, err := strconv.ParseFloat(
			strings.TrimSpace(raw), fv.Type().Bits(),
		)
		if err != nil {
			return err
		}
		fv.SetFloat(value)
	default:
		return fmt.Errorf("unsupported type %s", fv.Type())
	}

	return nil
}

func validateRequest(
	value any,
	source ValidationSource,
	tag string,
) error {
	if t, ok := value.(Transformable); ok {
		t.Transform()
	}

	v, ok := value.(validate.Validatable)
	if !ok {
		return nil
	}

	err := v.Validate()
	if err == nil {
		return nil
	}

	issues := validationIssuesFromValidate(
		source,
		tag,
		reflect.TypeOf(value),
		err,
	)
	return ValidationError(issues...).WithCause(err)
}
