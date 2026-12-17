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

func TestCreateAPISpecGroupMetadataAndHelpers(t *testing.T) {
	router := &Router{}
	api := router.Group("/api/v1").WithMetadata(pyrin.GroupMetadata{
		Tags:     []string{"api"},
		Security: []string{"bearer"},
	})
	admin := api.Group("/admin").WithMetadata(pyrin.GroupMetadata{
		Tags: []string{"admin"},
	})

	api.Register(pyrin.Get(
		"Ping",
		"/ping",
		pyrin.Option(
			pyrin.WithResponseType(specTestResponse{}),
		),
		func(c pyrin.Context) (any, error) {
			return nil, nil
		},
	))
	admin.Register(pyrin.Post(
		"AdminThing",
		"/things",
		pyrin.Option(
			pyrin.WithResponseType(specTestResponse{}),
			pyrin.WithTags("extra"),
			pyrin.WithSecurity("admin"),
			pyrin.WithStatus(http.StatusCreated),
			pyrin.WithRaw("application/json"),
			pyrin.WithErrors("FORBIDDEN"),
		),
		func(c pyrin.Context) (any, error) {
			return nil, nil
		},
	))

	spec, err := CreateAPISpec(router, NameFilter{})
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]Endpoint, len(spec.Endpoints))
	for _, ep := range spec.Endpoints {
		byName[ep.Name] = ep
	}

	ping, ok := byName["Ping"]
	if !ok {
		t.Fatal("missing Ping endpoint")
	}
	if ping.Path != "/api/v1/ping" {
		t.Fatalf("Ping path = %q", ping.Path)
	}
	if strings.Join(ping.Tags, ",") != "api" {
		t.Fatalf("Ping tags = %#v", ping.Tags)
	}
	if strings.Join(ping.Security, ",") != "bearer" {
		t.Fatalf("Ping security = %#v", ping.Security)
	}

	adminThing, ok := byName["AdminThing"]
	if !ok {
		t.Fatal("missing AdminThing endpoint")
	}
	if adminThing.Path != "/api/v1/admin/things" {
		t.Fatalf("AdminThing path = %q", adminThing.Path)
	}
	if strings.Join(adminThing.Tags, ",") != "api,admin,extra" {
		t.Fatalf("AdminThing tags = %#v", adminThing.Tags)
	}
	if strings.Join(adminThing.Security, ",") != "bearer,admin" {
		t.Fatalf("AdminThing security = %#v", adminThing.Security)
	}
	if adminThing.Status != http.StatusCreated {
		t.Fatalf("AdminThing status = %d", adminThing.Status)
	}
	if adminThing.Raw != "application/json" {
		t.Fatalf("AdminThing raw = %q", adminThing.Raw)
	}
	if strings.Join(adminThing.Errors, ",") != "FORBIDDEN" {
		t.Fatalf("AdminThing errors = %#v", adminThing.Errors)
	}
}

func TestCreateAPISpecNormalHandlerMetadata(t *testing.T) {
	router := &Router{}
	group := router.Group("/api")
	group.Register(pyrin.NormalHandler{
		Name:        "RawThing",
		Method:      http.MethodGet,
		Path:        "/raw/:id",
		QueryType:   specTestQuery{},
		ParamsType:  specTestParams{},
		HeadersType: specTestHeaders{},
		Raw:         "text/plain",
		Status:      http.StatusPartialContent,
		Errors:      []pyrin.ErrorType{"RAW_ERROR"},
		HandlerFunc: func(c pyrin.Context) error {
			return nil
		},
	})
	group.Register(pyrin.NormalHandler{
		Name:       "HiddenRaw",
		Method:     http.MethodGet,
		Path:       "/hidden",
		SkipClient: true,
		HandlerFunc: func(c pyrin.Context) error {
			return nil
		},
	})

	spec, err := CreateAPISpec(router, NameFilter{})
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]Endpoint, len(spec.Endpoints))
	for _, ep := range spec.Endpoints {
		byName[ep.Name] = ep
	}

	raw := byName["RawThing"]
	if raw.Query != "specTestQuery" ||
		raw.Params != "specTestParams" ||
		raw.Headers != "specTestHeaders" ||
		raw.Raw != "text/plain" ||
		raw.Status != http.StatusPartialContent ||
		strings.Join(raw.Errors, ",") != "RAW_ERROR" {
		t.Fatalf("raw endpoint = %#v", raw)
	}
	if !byName["HiddenRaw"].SkipClient {
		t.Fatal("HiddenRaw SkipClient = false, want true")
	}
}

func TestCreateAPISpecSSEHandlerMetadata(t *testing.T) {
	router := &Router{}
	group := router.Group("/api")
	group.Register(
		pyrin.SSEHandler{
			Name:        "Events",
			Path:        "/events/:id",
			QueryType:   specTestQuery{},
			ParamsType:  specTestParams{},
			HeadersType: specTestHeaders{},
			Tags:        []string{"events"},
			Security:    []string{"bearer"},
			Errors:      []pyrin.ErrorType{"SSE_ERROR"},
			HandlerFunc: func(c pyrin.Context, stream *pyrin.SSEStream) error {
				return nil
			},
		},
		pyrin.SSEHandler{
			Name:       "HiddenEvents",
			Path:       "/hidden-events",
			SkipClient: true,
			HandlerFunc: func(c pyrin.Context, stream *pyrin.SSEStream) error {
				return nil
			},
		},
	)

	spec, err := CreateAPISpec(router, NameFilter{})
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]Endpoint, len(spec.Endpoints))
	for _, ep := range spec.Endpoints {
		byName[ep.Name] = ep
	}

	events := byName["Events"]
	if events.Type != EndpointTypeSSE ||
		events.Method != http.MethodGet ||
		events.Path != "/api/events/:id" ||
		events.Query != "specTestQuery" ||
		events.Params != "specTestParams" ||
		events.Headers != "specTestHeaders" ||
		events.Raw != "text/event-stream" ||
		strings.Join(events.Tags, ",") != "events" ||
		strings.Join(events.Security, ",") != "bearer" ||
		strings.Join(events.Errors, ",") != "SSE_ERROR" {
		t.Fatalf("sse endpoint = %#v", events)
	}
	if !byName["HiddenEvents"].SkipClient {
		t.Fatal("HiddenEvents SkipClient = false, want true")
	}

	doc := spec.OpenAPI("Test", "1.0.0")
	paths := doc["paths"].(map[string]any)
	op := paths["/api/events/{id}"].(map[string]any)["get"].(map[string]any)
	responses := op["responses"].(map[string]any)
	okResponse := responses["200"].(map[string]any)
	content := okResponse["content"].(map[string]any)
	mediaType, exists := content["text/event-stream"].(map[string]any)
	if !exists {
		t.Fatalf("content = %#v", content)
	}
	schema := mediaType["schema"].(map[string]any)
	if schema["type"] != "string" {
		t.Fatalf("schema = %#v", schema)
	}
	if _, hasFormat := schema["format"]; hasFormat {
		t.Fatalf("sse schema should not be binary: %#v", schema)
	}
}
