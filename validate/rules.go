package validate

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"time"
	"unicode/utf8"
)

var (
	ErrRequired         = NewError(CodeRequired, "cannot be blank")
	ErrNilOrNotEmpty    = NewError(CodeRequired, "cannot be blank")
	ErrNil              = NewError(CodeNil, "must be blank")
	ErrEmpty            = NewError(CodeEmpty, "must be blank")
	ErrNotNilRequired   = NewError(CodeNotNil, "is required")
	ErrLengthTooLong    = NewError(CodeLength, "the length must be no more than {{.max}}")
	ErrLengthTooShort   = NewError(CodeLength, "the length must be no less than {{.min}}")
	ErrLengthInvalid    = NewError(CodeLength, "the length must be exactly {{.min}}")
	ErrLengthOutOfRange = NewError(
		CodeLength,
		"the length must be between {{.min}} and {{.max}}",
	)
	ErrLengthEmptyRequired = NewError(CodeLength, "the value must be empty")
	ErrInInvalid           = NewError(CodeIn, "must be a valid value")
	ErrNotInInvalid        = NewError(CodeNotIn, "must not be in list")
	ErrMatchInvalid        = NewError(CodeMatch, "must be in a valid format")
)

var Required = RequiredRule{condition: true}

type RequiredRule struct {
	condition bool
	skipNil   bool
	err       Error
}

func (r RequiredRule) Validate(value any) error {
	if !r.condition {
		return nil
	}

	value, isNil := Indirect(value)
	if r.skipNil && !isNil && IsEmpty(value) ||
		!r.skipNil && (isNil || IsEmpty(value)) {
		if r.err.Code != "" {
			return r.err
		}
		if r.skipNil {
			return ErrNilOrNotEmpty
		}
		return ErrRequired
	}
	return nil
}

func (r RequiredRule) When(condition bool) RequiredRule {
	r.condition = condition
	return r
}

func (r RequiredRule) Error(message string) RequiredRule {
	base := r.err
	if base.Code == "" {
		if r.skipNil {
			base = ErrNilOrNotEmpty
		} else {
			base = ErrRequired
		}
	}
	r.err = base.WithMessage(message)
	return r
}

func (r RequiredRule) WithError(err Error) RequiredRule {
	r.err = err
	return r
}

var NotNil = NotNilRule{condition: true}

type NotNilRule struct {
	condition bool
	err       Error
}

func (r NotNilRule) Validate(value any) error {
	if !r.condition {
		return nil
	}

	_, isNil := Indirect(value)
	if isNil {
		if r.err.Code != "" {
			return r.err
		}
		return ErrNotNilRequired
	}
	return nil
}

func (r NotNilRule) When(condition bool) NotNilRule {
	r.condition = condition
	return r
}

func (r NotNilRule) Error(message string) NotNilRule {
	base := r.err
	if base.Code == "" {
		base = ErrNotNilRequired
	}
	r.err = base.WithMessage(message)
	return r
}

func (r NotNilRule) WithError(err Error) NotNilRule {
	r.err = err
	return r
}

var (
	Nil   = AbsentRule{condition: true}
	Empty = AbsentRule{condition: true, skipNil: true}
)

type AbsentRule struct {
	condition bool
	skipNil   bool
	err       Error
}

func (r AbsentRule) Validate(value any) error {
	if !r.condition {
		return nil
	}

	value, isNil := Indirect(value)
	if !r.skipNil && !isNil || r.skipNil && !isNil && !IsEmpty(value) {
		if r.err.Code != "" {
			return r.err
		}
		if r.skipNil {
			return ErrEmpty
		}
		return ErrNil
	}
	return nil
}

func (r AbsentRule) When(condition bool) AbsentRule {
	r.condition = condition
	return r
}

func (r AbsentRule) Error(message string) AbsentRule {
	base := r.err
	if base.Code == "" {
		if r.skipNil {
			base = ErrEmpty
		} else {
			base = ErrNil
		}
	}
	r.err = base.WithMessage(message)
	return r
}

func (r AbsentRule) WithError(err Error) AbsentRule {
	r.err = err
	return r
}

type thresholdOperator int

const (
	thresholdGreaterEqual thresholdOperator = iota
	thresholdGreater
	thresholdLessEqual
	thresholdLess
)

type ThresholdRule struct {
	threshold any
	operator  thresholdOperator
	err       Error
}

func Min(threshold any) ThresholdRule {
	return ThresholdRule{
		threshold: threshold,
		operator:  thresholdGreaterEqual,
		err: NewError(
			CodeMin,
			"must be no less than {{.threshold}}",
		),
	}
}

func Max(threshold any) ThresholdRule {
	return ThresholdRule{
		threshold: threshold,
		operator:  thresholdLessEqual,
		err: NewError(
			CodeMax,
			"must be no greater than {{.threshold}}",
		),
	}
}

func (r ThresholdRule) Exclusive() ThresholdRule {
	switch r.operator {
	case thresholdGreaterEqual:
		r.operator = thresholdGreater
		r.err = NewError(CodeMin, "must be greater than {{.threshold}}")
	case thresholdLessEqual:
		r.operator = thresholdLess
		r.err = NewError(CodeMax, "must be less than {{.threshold}}")
	}
	return r
}

func (r ThresholdRule) Error(message string) ThresholdRule {
	r.err = r.err.WithMessage(message)
	return r
}

func (r ThresholdRule) WithError(err Error) ThresholdRule {
	r.err = err
	return r
}

func (r ThresholdRule) Validate(value any) error {
	value, isNil := Indirect(value)
	if isNil || IsEmpty(value) {
		return nil
	}

	cmp, err := compareValues(value, r.threshold)
	if err != nil {
		return err
	}

	valid := false
	switch r.operator {
	case thresholdGreaterEqual:
		valid = cmp >= 0
	case thresholdGreater:
		valid = cmp > 0
	case thresholdLessEqual:
		valid = cmp <= 0
	case thresholdLess:
		valid = cmp < 0
	}
	if valid {
		return nil
	}

	return withParam(r.err, "threshold", r.threshold)
}

func compareValues(value, threshold any) (int, error) {
	if value == nil || threshold == nil {
		return 0, fmt.Errorf("cannot compare nil values")
	}

	value = indirectValue(value)
	threshold = indirectValue(threshold)

	if vt, ok := value.(time.Time); ok {
		tt, ok := threshold.(time.Time)
		if !ok {
			return 0, fmt.Errorf("type not supported: %T", threshold)
		}
		switch {
		case vt.Before(tt):
			return -1, nil
		case vt.After(tt):
			return 1, nil
		default:
			return 0, nil
		}
	}

	vf, ok := numberToFloat(value)
	if !ok {
		return 0, fmt.Errorf("type not supported: %T", value)
	}
	tf, ok := numberToFloat(threshold)
	if !ok {
		return 0, fmt.Errorf("type not supported: %T", threshold)
	}

	switch {
	case vf < tf:
		return -1, nil
	case vf > tf:
		return 1, nil
	default:
		return 0, nil
	}
}

func indirectValue(value any) any {
	resolved, _ := Indirect(value)
	return resolved
}

func numberToFloat(value any) (float64, bool) {
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return float64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		v := rv.Float()
		if math.IsNaN(v) {
			return v, false
		}
		return v, true
	default:
		return 0, false
	}
}

type LengthRule struct {
	min, max int
	rune     bool
	err      Error
}

func Length(min, max int) LengthRule {
	return LengthRule{
		min: min,
		max: max,
		err: buildLengthRuleError(min, max),
	}
}

func RuneLength(min, max int) LengthRule {
	r := Length(min, max)
	r.rune = true
	return r
}

func buildLengthRuleError(min, max int) Error {
	var err Error
	switch {
	case min == 0 && max > 0:
		err = ErrLengthTooLong
	case min > 0 && max == 0:
		err = ErrLengthTooShort
	case min > 0 && max > 0 && min == max:
		err = ErrLengthInvalid
	case min > 0 && max > 0:
		err = ErrLengthOutOfRange
	default:
		err = ErrLengthEmptyRequired
	}
	return err.WithParams(map[string]any{"min": min, "max": max})
}

func (r LengthRule) Error(message string) LengthRule {
	r.err = r.err.WithMessage(message)
	return r
}

func (r LengthRule) WithError(err Error) LengthRule {
	r.err = err
	return r
}

func (r LengthRule) Validate(value any) error {
	value, isNil := Indirect(value)
	if isNil || IsEmpty(value) {
		return nil
	}

	length, err := lengthOfValue(value, r.rune)
	if err != nil {
		return err
	}

	if r.min > 0 && length < r.min ||
		r.max > 0 && length > r.max ||
		r.min == 0 && r.max == 0 && length > 0 {
		return r.err
	}
	return nil
}

func lengthOfValue(value any, runes bool) (int, error) {
	switch v := value.(type) {
	case string:
		if runes {
			return utf8.RuneCountInString(v), nil
		}
		return len(v), nil
	case []byte:
		if runes {
			return utf8.RuneCount(v), nil
		}
		return len(v), nil
	}

	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		if runes {
			return utf8.RuneCountInString(rv.String()), nil
		}
		return rv.Len(), nil
	case reflect.Slice, reflect.Map, reflect.Array:
		return rv.Len(), nil
	default:
		return 0, fmt.Errorf("cannot get the length of %T", value)
	}
}

type InRule struct {
	elements []any
	err      Error
}

func In(values ...any) InRule {
	return InRule{
		elements: values,
		err:      ErrInInvalid,
	}
}

func (r InRule) Validate(value any) error {
	value, isNil := Indirect(value)
	if isNil || IsEmpty(value) {
		return nil
	}

	for _, element := range r.elements {
		if reflect.DeepEqual(element, value) {
			return nil
		}
	}
	return r.err
}

func (r InRule) Error(message string) InRule {
	r.err = r.err.WithMessage(message)
	return r
}

func (r InRule) WithError(err Error) InRule {
	r.err = err
	return r
}

type NotInRule struct {
	elements []any
	err      Error
}

func NotIn(values ...any) NotInRule {
	return NotInRule{
		elements: values,
		err:      ErrNotInInvalid,
	}
}

func (r NotInRule) Validate(value any) error {
	value, isNil := Indirect(value)
	if isNil || IsEmpty(value) {
		return nil
	}

	for _, element := range r.elements {
		if reflect.DeepEqual(element, value) {
			return r.err
		}
	}
	return nil
}

func (r NotInRule) Error(message string) NotInRule {
	r.err = r.err.WithMessage(message)
	return r
}

func (r NotInRule) WithError(err Error) NotInRule {
	r.err = err
	return r
}

type MatchRule struct {
	re  *regexp.Regexp
	err Error
}

func Match(re *regexp.Regexp) MatchRule {
	return MatchRule{
		re:  re,
		err: ErrMatchInvalid,
	}
}

func (r MatchRule) Validate(value any) error {
	value, isNil := Indirect(value)
	if isNil {
		return nil
	}

	isString, str, isBytes, bs := StringOrBytes(value)
	if isString && (str == "" || r.re.MatchString(str)) {
		return nil
	}
	if isBytes && (len(bs) == 0 || r.re.Match(bs)) {
		return nil
	}
	return r.err
}

func (r MatchRule) Error(message string) MatchRule {
	r.err = r.err.WithMessage(message)
	return r
}

func (r MatchRule) WithError(err Error) MatchRule {
	r.err = err
	return r
}

type RuleFunc func(value any) error

func (f RuleFunc) Validate(value any) error {
	return f(value)
}

func By(fn func(value any) error) Rule {
	return RuleFunc(fn)
}

type WhenRule struct {
	condition bool
	rules     []Rule
	elseRules []Rule
}

func When(condition bool, rules ...Rule) WhenRule {
	return WhenRule{
		condition: condition,
		rules:     rules,
	}
}

func (r WhenRule) Validate(value any) error {
	return r.ValidateWithContext(nil, value)
}

func (r WhenRule) ValidateWithContext(ctx context.Context, value any) error {
	if r.condition {
		return ValidateWithContext(ctx, value, r.rules...)
	}
	return ValidateWithContext(ctx, value, r.elseRules...)
}

func (r WhenRule) Else(rules ...Rule) WhenRule {
	r.elseRules = rules
	return r
}
