package pyrin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/nanoteck137/pyrin/validate"
)

func newTestContext(
	method string,
	target string,
	headers http.Header,
) *wrapperContext {
	req := httptest.NewRequest(method, target, nil)
	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	return &wrapperContext{
		w: httptest.NewRecorder(),
		r: req,
	}
}

func withPathParams(c *wrapperContext, params map[string]string) {
	routeCtx := chi.NewRouteContext()
	for key, value := range params {
		routeCtx.URLParams.Add(key, value)
	}
	c.r = c.r.WithContext(
		context.WithValue(c.r.Context(), chi.RouteCtxKey, routeCtx),
	)
}

func assertValidationError(t *testing.T, err error, field string) {
	t.Helper()

	apiErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("error = %T (%v), want *Error", err, err)
	}
	if apiErr.Type != ErrTypeValidationError {
		t.Fatalf("error type = %q, want %q", apiErr.Type, ErrTypeValidationError)
	}

	details, ok := apiErr.Extra.(ValidationDetails)
	if !ok {
		t.Fatalf("error extra = %T, want ValidationDetails", apiErr.Extra)
	}
	if field != "" {
		found := false
		for _, issue := range details.Issues {
			if issue.Field == field {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("error issues = %#v, want field %q", details.Issues, field)
		}
	}
}

type queryBindingRequest struct {
	Message    string  `query:"message"`
	Page       int     `query:"page,default=1"`
	Enabled    bool    `query:"enabled"`
	Limit      *int    `query:"limit"`
	Flags      []int   `query:"flag"`
	Missing    string  `query:"missing"`
	MissingPtr *string `query:"missingPtr"`
	Ignored    string  `query:"-"`
	Untagged   string
}

func (q *queryBindingRequest) Transform() {
	q.Message = strings.ToUpper(q.Message)
}

type requiredQueryRequest struct {
	Message string `query:"message"`
}

func (q requiredQueryRequest) Validate() error {
	return validate.ValidateStruct(
		&q,
		validate.Field(&q.Message, validate.Required),
	)
}

func TestQueryBinding(t *testing.T) {
	c := newTestContext(
		http.MethodGet,
		"/?message=hello&page=3&enabled=true&limit=7&flag=1&flag=2",
		nil,
	)
	got, err := Query[queryBindingRequest](c)
	if err != nil {
		t.Fatal(err)
	}

	if got.Message != "HELLO" {
		t.Fatalf("Message = %q, want HELLO", got.Message)
	}
	if got.Page != 3 {
		t.Fatalf("Page = %d, want 3", got.Page)
	}
	if !got.Enabled {
		t.Fatal("Enabled = false, want true")
	}
	if got.Limit == nil || *got.Limit != 7 {
		t.Fatalf("Limit = %v, want 7", got.Limit)
	}
	if len(got.Flags) != 2 || got.Flags[0] != 1 || got.Flags[1] != 2 {
		t.Fatalf("Flags = %#v, want [1 2]", got.Flags)
	}
	if got.Missing != "" {
		t.Fatalf("Missing = %q, want empty", got.Missing)
	}
	if got.MissingPtr != nil {
		t.Fatalf("MissingPtr = %v, want nil", got.MissingPtr)
	}
	if got.Ignored != "" || got.Untagged != "" {
		t.Fatalf("ignored fields were bound: %#v", got)
	}

	defaultCtx := newTestContext(http.MethodGet, "/", nil)
	defaults, err := Query[queryBindingRequest](defaultCtx)
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Page != 1 {
		t.Fatalf("default Page = %d, want 1", defaults.Page)
	}
}

func TestQueryBindingInvalidValue(t *testing.T) {
	c := newTestContext(http.MethodGet, "/?page=not-a-number", nil)
	_, err := Query[queryBindingRequest](c)
	assertValidationError(t, err, "page")
}

func TestQueryBindingValidation(t *testing.T) {
	c := newTestContext(http.MethodGet, "/", nil)
	_, err := Query[requiredQueryRequest](c)
	assertValidationError(t, err, "message")
}

func TestParamsBinding(t *testing.T) {
	type paramsRequest struct {
		ID      int    `path:"id"`
		Slug    string `path:"slug"`
		Default string `path:"missing,default=fallback"`
	}

	c := newTestContext(http.MethodGet, "/", nil)
	withPathParams(c, map[string]string{
		"id":   "42",
		"slug": "example",
	})

	got, err := Params[paramsRequest](c)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 42 || got.Slug != "example" || got.Default != "fallback" {
		t.Fatalf("params = %#v", got)
	}
}

func TestHeadersBinding(t *testing.T) {
	type headersRequest struct {
		RequestID string   `header:"X-Request-Id"`
		Retries   int      `header:"X-Retries,default=3"`
		Tags      []string `header:"X-Tag"`
	}

	headers := http.Header{}
	headers.Set("X-Request-Id", "req-123")
	headers.Add("X-Tag", "a")
	headers.Add("X-Tag", "b")
	c := newTestContext(http.MethodGet, "/", headers)

	got, err := Headers[headersRequest](c)
	if err != nil {
		t.Fatal(err)
	}
	if got.RequestID != "req-123" {
		t.Fatalf("RequestID = %q", got.RequestID)
	}
	if got.Retries != 3 {
		t.Fatalf("Retries = %d, want 3", got.Retries)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "a" || got.Tags[1] != "b" {
		t.Fatalf("Tags = %#v", got.Tags)
	}
}

type bodyBindingRequest struct {
	Name string `json:"name"`
}

func (b *bodyBindingRequest) Transform() {
	b.Name = strings.TrimSpace(b.Name)
}

func (b bodyBindingRequest) Validate() error {
	return validate.ValidateStruct(
		&b,
		validate.Field(&b.Name, validate.Required),
	)
}

func newBodyContext(body string) *wrapperContext {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	return &wrapperContext{
		w: httptest.NewRecorder(),
		r: req,
	}
}

func TestBodyDecodeErrorsAreValidationErrors(t *testing.T) {
	t.Run("malformed json", func(t *testing.T) {
		_, err := Body[bodyBindingRequest](newBodyContext(`{"name":`))
		assertValidationError(t, err, "body")
	})

	t.Run("multiple json values", func(t *testing.T) {
		_, err := Body[bodyBindingRequest](
			newBodyContext(`{"name":"a"} {"name":"b"}`),
		)
		assertValidationError(t, err, "body")
	})

	t.Run("validation error", func(t *testing.T) {
		_, err := Body[bodyBindingRequest](newBodyContext(`{"name":""}`))
		assertValidationError(t, err, "name")
	})
}

func TestBodyTransformAndValidBody(t *testing.T) {
	got, err := Body[bodyBindingRequest](
		newBodyContext(`{"name":"  test  "}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "test" {
		t.Fatalf("Name = %q, want test", got.Name)
	}
}
