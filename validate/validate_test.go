package validate

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

func requireErrors(t *testing.T, err error) *Errors {
	t.Helper()
	if err == nil {
		t.Fatal("expected validation error")
	}
	var errs *Errors
	if !errors.As(err, &errs) {
		t.Fatalf("error = %T (%v), want *Errors", err, err)
	}
	return errs
}

func TestErrorObject(t *testing.T) {
	err := NewError("custom", "must be at least {{.min}}").
		WithParam("min", 3)
	if err.Code() != "custom" {
		t.Fatalf("code = %q", err.Code())
	}
	if err.Message() != "must be at least {{.min}}" {
		t.Fatalf("message = %q", err.Message())
	}
	if err.Error() != "must be at least 3" {
		t.Fatalf("rendered = %q", err.Error())
	}
	params := err.Params()
	if params["min"] != 3 {
		t.Fatalf("params = %#v", params)
	}
}

func TestRequiredRule(t *testing.T) {
	tests := []struct {
		name  string
		rule  Rule
		value any
		want  bool
	}{
		{"empty string", Required, "", true},
		{"zero int", Required, 0, true},
		{"nil pointer", Required, (*string)(nil), true},
		{"value", Required, "x", false},
		{"disabled when", Required.When(false), "", false},
		{"enabled when", Required.When(true), "", true},
		{"not nil nil", NotNil, (*string)(nil), true},
		{"not nil value", NotNil, new(string), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.rule.Validate(tc.value)
			if tc.want && err == nil {
				t.Fatal("expected error")
			}
			if !tc.want && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	err := Required.Error("required!").Validate("")
	if err == nil || err.Error() != "required!" {
		t.Fatalf("custom error = %v", err)
	}
}

func TestThresholdRules(t *testing.T) {
	tests := []struct {
		name  string
		rule  ThresholdRule
		value any
		want  bool
	}{
		{"min pass", Min(1), 1, false},
		{"min skip empty", Min(1), 0, false},
		{"min fail value", Min(1), -1, true},
		{"min int64", Min(int64(0)), int64(-1), true},
		{"max pass", Max(10), 10, false},
		{"max fail", Max(10), 11, true},
		{"exclusive min pass", Min(1).Exclusive(), 2, false},
		{"exclusive min fail", Min(1).Exclusive(), 1, true},
		{"exclusive max pass", Max(10).Exclusive(), 9, false},
		{"exclusive max fail", Max(10).Exclusive(), 10, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.rule.Validate(tc.value)
			if tc.want && err == nil {
				t.Fatal("expected error")
			}
			if !tc.want && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	err := Min(5).Validate(2)
	validationErr, ok := err.(Error)
	if !ok {
		t.Fatalf("error = %T", err)
	}
	if validationErr.Code() != CodeMin {
		t.Fatalf("code = %q", validationErr.Code())
	}
	if validationErr.Params()["threshold"] != 5 {
		t.Fatalf("params = %#v", validationErr.Params())
	}
	if !strings.Contains(validationErr.Error(), "5") {
		t.Fatalf("message = %q", validationErr.Error())
	}
}

func TestLengthRules(t *testing.T) {
	tests := []struct {
		name  string
		rule  LengthRule
		value any
		want  bool
	}{
		{"length pass", Length(2, 4), "abc", false},
		{"length too short", Length(2, 4), "a", true},
		{"length too long", Length(2, 4), "abcde", true},
		{"length no max", Length(1, 0), "a", false},
		{"length skip empty", Length(1, 0), "", false},
		{"rune length", RuneLength(0, 2), "åä", false},
		{"rune length too long", RuneLength(0, 2), "åäö", true},
		{"slice length", Length(1, 2), []int{1, 2}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.rule.Validate(tc.value)
			if tc.want && err == nil {
				t.Fatal("expected error")
			}
			if !tc.want && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestInAndMatchRules(t *testing.T) {
	if err := In("a", "b").Validate("a"); err != nil {
		t.Fatal(err)
	}
	if err := In("a", "b").Validate("c"); err == nil {
		t.Fatal("expected in error")
	}
	if err := In("a", "b").Validate(""); err != nil {
		t.Fatalf("empty value should pass: %v", err)
	}
	if err := NotIn("a").Validate("b"); err != nil {
		t.Fatal(err)
	}
	if err := NotIn("a").Validate("a"); err == nil {
		t.Fatal("expected not_in error")
	}

	re := regexp.MustCompile(`^[a-z]+$`)
	if err := Match(re).Validate("abc"); err != nil {
		t.Fatal(err)
	}
	err := Match(re).Error("not valid").Validate("123")
	if err == nil || err.Error() != "not valid" {
		t.Fatalf("match error = %v", err)
	}
}

func TestByAndWhenRules(t *testing.T) {
	cause := errors.New("custom failure")
	err := Validate(
		"value",
		By(func(value any) error { return cause }),
	)
	if !errors.Is(err, cause) {
		t.Fatalf("errors.Is = false for %v", err)
	}

	if err := When(false, Required).Validate(""); err != nil {
		t.Fatalf("when false returned error: %v", err)
	}
	if err := When(true, Required).Validate(""); err == nil {
		t.Fatal("when true did not validate")
	}
	if err := When(false, Required).Else(Required).Validate(""); err == nil {
		t.Fatal("else rule did not validate")
	}
}

type testNested struct {
	City string `json:"city"`
}

func (n testNested) Validate() error {
	return ValidateStruct(&n,
		Field(&n.City, Required),
	)
}

type testPayload struct {
	Name   string       `json:"name" mapstructure:"name"`
	Limit  int          `json:"limit" mapstructure:"limit"`
	Tags   []string     `json:"tags" mapstructure:"tags"`
	Items  []testNested `json:"items" mapstructure:"items"`
	Nested testNested   `json:"nested" mapstructure:"nested"`
}

func TestValidateStructStructuredErrors(t *testing.T) {
	payload := testPayload{
		Limit:  11,
		Tags:   []string{"a"},
		Items:  []testNested{{City: ""}},
		Nested: testNested{City: ""},
	}
	err := ValidateStruct(&payload,
		Field(&payload.Name, Required),
		Field(&payload.Limit, Max(10)),
		Field(&payload.Tags, Length(2, 0)),
		Field(&payload.Items),
		Field(&payload.Nested),
	)
	errs := requireErrors(t, err)
	if errs.Len() != 5 {
		t.Fatalf("issues = %#v", errs.Issues)
	}

	byField := errs.Fields()
	for _, field := range []string{
		"name", "limit", "tags", "items[0].city", "nested.city",
	} {
		if len(byField[field]) == 0 {
			t.Errorf("missing field %q in %#v", field, errs.Issues)
		}
	}
	if len(byField["name"]) > 0 {
		nameIssue := byField["name"][0]
		if nameIssue.Code != CodeRequired ||
			nameIssue.Message != "cannot be blank" ||
			len(nameIssue.Path) != 1 || nameIssue.Path[0] != "Name" {
			t.Fatalf("name issue = %#v", nameIssue)
		}
	}

	payload.Name = "ok"
	err = ValidateStruct(&payload, Field(&payload.Name, Required))
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateStructScopedTag(t *testing.T) {
	type config struct {
		Id   string `mapstructure:"id" json:"json_id"`
		Name string `mapstructure:"name" json:"json_name"`
	}
	cfg := config{}
	err := ValidateStruct(&cfg,
		WithTag("mapstructure"),
		Field(&cfg.Id, Required),
		Field(&cfg.Name, Required),
	)
	errs := requireErrors(t, err)
	byField := errs.Fields()
	if len(byField["id"]) == 0 || len(byField["name"]) == 0 {
		t.Fatalf("issues = %#v", errs.Issues)
	}

	// Global ErrorTag remains compatible.
	oldTag := ErrorTag
	ErrorTag = "mapstructure"
	defer func() { ErrorTag = oldTag }()
	err = ValidateStruct(&cfg, Field(&cfg.Id, Required))
	errs = requireErrors(t, err)
	if errs.Issues[0].Field != "id" {
		t.Fatalf("global tag field = %q", errs.Issues[0].Field)
	}
}

func TestValidateCollectionOfValidatable(t *testing.T) {
	value := []testNested{{City: ""}, {City: "ok"}}
	err := Validate(value)
	errs := requireErrors(t, err)
	if len(errs.Issues) != 1 {
		t.Fatalf("issues = %#v", errs.Issues)
	}
	issue := errs.Issues[0]
	if issue.Field != "[0].city" || issue.Code != CodeRequired {
		t.Fatalf("issue = %#v", issue)
	}
}

type contextValidatable struct {
	OK bool
}

func (c *contextValidatable) ValidateWithContext(ctx context.Context) error {
	if ctx.Value("allow") == true {
		return nil
	}
	return NewError("not_allowed", "not allowed")
}

func TestValidateWithContext(t *testing.T) {
	value := &contextValidatable{}
	if err := ValidateWithContext(
		context.Background(),
		value,
	); err == nil {
		t.Fatal("expected context error")
	}
	ctx := context.WithValue(context.Background(), "allow", true)
	if err := ValidateWithContext(ctx, value); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestIssueCauseAndFormatting(t *testing.T) {
	cause := errors.New("root")
	err := &Errors{Issues: []Issue{
		{Field: "a", Code: CodeRequired, Message: "blank"},
		{Field: "b", Code: CodeInvalid, Message: "bad", Cause: cause},
	}}
	if !strings.Contains(err.Error(), "a: blank; b: bad.") {
		t.Fatalf("error text = %q", err.Error())
	}
	if !errors.Is(err, cause) {
		t.Fatal("errors.Is did not find issue cause")
	}
	if err := Validate(testPayload{Name: "ok"}); err != nil {
		t.Fatalf("valid payload validation = %v", err)
	}
}

func (p testPayload) Validate() error {
	return ValidateStruct(&p,
		Field(&p.Name, Required),
	)
}

var _ = time.Second
