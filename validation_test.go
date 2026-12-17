package pyrin

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/nanoteck137/pyrin/validate"
)

type headerValidationRequest struct {
	RequestID string `json:"requestId" header:"X-Request-Id"`
}

func (r headerValidationRequest) Validate() error {
	return validate.ValidateStruct(&r,
		validate.Field(&r.RequestID, validate.Required),
	)
}

type validationNested struct {
	Name string `json:"name"`
}

func (n validationNested) Validate() error {
	return validate.ValidateStruct(&n,
		validate.Field(&n.Name, validate.Required),
	)
}

type validationBodyRequest struct {
	Items []validationNested `json:"items"`
}

func (b validationBodyRequest) Validate() error {
	return validate.ValidateStruct(&b,
		validate.Field(&b.Items),
	)
}

type validationQueryRequest struct {
	Message string `json:"message" query:"message"`
	Limit   int    `json:"limit" query:"limit"`
}

func (q validationQueryRequest) Validate() error {
	return validate.ValidateStruct(&q,
		validate.Field(&q.Message, validate.Required),
	)
}

func detailsFromError(t *testing.T, err error) ValidationDetails {
	t.Helper()
	apiErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("error = %T (%v), want *Error", err, err)
	}
	if apiErr.Type != ErrTypeValidationError {
		t.Fatalf("error type = %q, want VALIDATION_ERROR", apiErr.Type)
	}
	details, ok := apiErr.Extra.(ValidationDetails)
	if !ok {
		t.Fatalf("extra = %T, want ValidationDetails", apiErr.Extra)
	}
	return details
}

func TestHeaderValidationUsesWireFieldName(t *testing.T) {
	c := newTestContext(http.MethodGet, "/", nil)
	_, err := Headers[headerValidationRequest](c)
	details := detailsFromError(t, err)
	if len(details.Issues) != 1 {
		t.Fatalf("issues = %#v", details.Issues)
	}
	issue := details.Issues[0]
	if issue.Source != ValidationSourceHeader ||
		issue.Field != "X-Request-Id" ||
		issue.Code != validate.CodeRequired ||
		issue.Message != "cannot be blank" {
		t.Fatalf("issue = %#v", issue)
	}
}

func TestBodyNestedValidationIssue(t *testing.T) {
	_, err := Body[validationBodyRequest](
		newBodyContext(`{"items":[{"name":""}]}`),
	)
	details := detailsFromError(t, err)
	if len(details.Issues) != 1 {
		t.Fatalf("issues = %#v", details.Issues)
	}
	issue := details.Issues[0]
	if issue.Source != ValidationSourceBody ||
		issue.Field != "items[0].name" ||
		issue.Code != validate.CodeRequired {
		t.Fatalf("issue = %#v", issue)
	}
}

func TestQueryParseIssueIsSanitized(t *testing.T) {
	c := newTestContext(http.MethodGet, "/?limit=not-a-number", nil)
	_, err := Query[validationQueryRequest](c)
	details := detailsFromError(t, err)
	if len(details.Issues) != 1 {
		t.Fatalf("issues = %#v", details.Issues)
	}
	issue := details.Issues[0]
	if issue.Source != ValidationSourceQuery ||
		issue.Field != "limit" ||
		issue.Code != "invalid_type" ||
		issue.Message != "must be a valid integer" {
		t.Fatalf("issue = %#v", issue)
	}
	apiErr := err.(*Error)
	if apiErr.Unwrap() == nil {
		t.Fatal("parse cause was not preserved")
	}
}

func TestValidationErrorJSONResponse(t *testing.T) {
	server := newTestServer(t, func(router Router) {
		router.Group("/").Register(Get(
			"Validated",
			"/validated",
			nil,
			func(c Context) (any, error) {
				_, err := Query[validationQueryRequest](c)
				if err != nil {
					return nil, err
				}
				return map[string]string{"ok": "yes"}, nil
			},
		))
	})

	rec := serveTestRequest(t, server, http.MethodGet, "/validated")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Success bool `json:"success"`
		Error   struct {
			Code    int               `json:"code"`
			Type    string            `json:"type"`
			Message string            `json:"message"`
			Extra   ValidationDetails `json:"extra"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Success || body.Error.Code != http.StatusBadRequest ||
		body.Error.Type != string(ErrTypeValidationError) {
		t.Fatalf("body = %+v", body)
	}
	if len(body.Error.Extra.Issues) != 1 {
		t.Fatalf("issues = %#v", body.Error.Extra.Issues)
	}
	issue := body.Error.Extra.Issues[0]
	if issue.Source != ValidationSourceQuery ||
		issue.Field != "message" ||
		issue.Code != validate.CodeRequired {
		t.Fatalf("issue = %+v", issue)
	}
}
