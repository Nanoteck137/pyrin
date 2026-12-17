package spark

import (
	"net/http"
	"strings"
	"testing"

	"github.com/nanoteck137/pyrin"
)

type specTestQuery struct {
	Page int `json:"page"`
}

type specTestParams struct {
	ID string `json:"id"`
}

type specTestHeaders struct {
	RequestID string `json:"requestId"`
}

type specTestBody struct {
	Name string `json:"name"`
}

type specTestResponse struct {
	OK bool `json:"ok"`
}

func TestCreateAPISpecEndpointMetadata(t *testing.T) {
	router := &Router{}
	group := router.Group("/api/v1")
	group.Register(pyrin.ApiHandler{
		Name:         "SpecTest",
		Method:       http.MethodPost,
		Path:         "/things/:id",
		QueryType:    specTestQuery{},
		ParamsType:   specTestParams{},
		HeadersType:  specTestHeaders{},
		BodyType:     specTestBody{},
		ResponseType: specTestResponse{},
		Errors:       []pyrin.ErrorType{"NOT_FOUND", "CONFLICT"},
		HandlerFunc: func(c pyrin.Context) (any, error) {
			return nil, nil
		},
	})

	spec, err := CreateAPISpec(router, NameFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Endpoints) != 1 {
		t.Fatalf("endpoints = %d, want 1", len(spec.Endpoints))
	}

	ep := spec.Endpoints[0]
	if ep.Name != "SpecTest" ||
		ep.Query != "specTestQuery" ||
		ep.Params != "specTestParams" ||
		ep.Headers != "specTestHeaders" ||
		ep.Body != "specTestBody" ||
		ep.Response != "specTestResponse" {
		t.Fatalf("endpoint metadata = %#v", ep)
	}
	if len(ep.Errors) != 2 ||
		ep.Errors[0] != "NOT_FOUND" ||
		ep.Errors[1] != "CONFLICT" {
		t.Fatalf("endpoint errors = %#v", ep.Errors)
	}

	wantTypes := map[string]bool{
		"specTestQuery":    false,
		"specTestParams":   false,
		"specTestHeaders":  false,
		"specTestBody":     false,
		"specTestResponse": false,
	}
	for _, st := range spec.Structures {
		if _, exists := wantTypes[st.Name]; exists {
			wantTypes[st.Name] = true
		}
	}
	for name, found := range wantTypes {
		if !found {
			t.Errorf("missing structure %q in %#v", name, spec.Structures)
		}
	}

	resolver, err := CreateResolverFromAPISpec(&spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolver.ResolvedSymbols) == 0 {
		t.Fatal("resolver produced no symbols")
	}
}

func TestCreateAPISpecRejectsDuplicateEndpointNames(t *testing.T) {
	router := &Router{}
	group := router.Group("/api/v1")
	group.Register(
		pyrin.ApiHandler{
			Name:   "Duplicate",
			Method: http.MethodGet,
			Path:   "/one",
			HandlerFunc: func(c pyrin.Context) (any, error) {
				return nil, nil
			},
		},
		pyrin.ApiHandler{
			Name:   "Duplicate",
			Method: http.MethodGet,
			Path:   "/two",
			HandlerFunc: func(c pyrin.Context) (any, error) {
				return nil, nil
			},
		},
	)

	_, err := CreateAPISpec(router, NameFilter{})
	if err == nil {
		t.Fatal("expected duplicate endpoint name error")
	}
	if !strings.Contains(err.Error(), "duplicate endpoint name") {
		t.Fatalf("error = %q", err)
	}
}
