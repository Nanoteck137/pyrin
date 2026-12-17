package spark

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/nanoteck137/pyrin"
)

type openapiQuery struct {
	Page   int    `json:"page" query:"page,default=1"`
	Status string `json:"status" query:"status"`
}

type openapiParams struct {
	ID int `json:"id" path:"id"`
}

type openapiHeaders struct {
	RequestID string `json:"requestId" header:"X-Request-Id"`
}

type openapiBody struct {
	Name string `json:"name"`
}

type openapiResponse struct {
	OK bool `json:"ok"`
}

type openapiFields struct {
	Label string `json:"label" form:"label"`
}

func TestAPISpecOpenAPI(t *testing.T) {
	router := &Router{}
	api := router.Group("/api/v1").WithMetadata(pyrin.GroupMetadata{
		Tags:     []string{"test"},
		Security: []string{"bearer"},
	})
	api.Register(
		pyrin.Post(
			"CreateThing",
			"/things/:id",
			pyrin.Option(
				pyrin.WithQueryType(openapiQuery{}),
				pyrin.WithParamsType(openapiParams{}),
				pyrin.WithHeadersType(openapiHeaders{}),
				pyrin.WithBodyType(openapiBody{}),
				pyrin.WithResponseType(openapiResponse{}),
				pyrin.WithStatus(http.StatusCreated),
				pyrin.WithErrors("THING_EXISTS"),
			),
			func(c pyrin.Context) (any, error) { return nil, nil },
		),
		pyrin.FormApiHandler{
			Name:         "UploadThing",
			Method:       http.MethodPost,
			Path:         "/upload",
			ResponseType: openapiResponse{},
			Spec: pyrin.FormSpec{
				BodyType:   openapiBody{},
				FieldsType: openapiFields{},
				Files: map[string]pyrin.FormFileSpec{
					"files": {NumExpected: 1, MaxCount: 2, MaxSize: 10},
				},
			},
			HandlerFunc: func(c pyrin.Context) (any, error) { return nil, nil },
		},
	)

	spec, err := CreateAPISpec(router, NameFilter{})
	if err != nil {
		t.Fatal(err)
	}
	doc := spec.OpenAPI("Test API", "2.0.0")
	if doc["openapi"] != "3.1.0" {
		t.Fatalf("openapi = %#v", doc["openapi"])
	}
	info := doc["info"].(map[string]any)
	if info["title"] != "Test API" || info["version"] != "2.0.0" {
		t.Fatalf("info = %#v", info)
	}

	paths := doc["paths"].(map[string]any)
	thingPath, ok := paths["/api/v1/things/{id}"].(map[string]any)
	if !ok {
		t.Fatalf("missing thing path: %#v", paths)
	}
	op := thingPath["post"].(map[string]any)
	if op["operationId"] != "CreateThing" {
		t.Fatalf("operationId = %#v", op["operationId"])
	}
	if len(op["tags"].([]string)) != 1 || op["tags"].([]string)[0] != "test" {
		t.Fatalf("tags = %#v", op["tags"])
	}
	security := op["security"].([]map[string]any)
	if _, exists := security[0]["bearer"]; !exists {
		t.Fatalf("security = %#v", security)
	}
	params := op["parameters"].([]map[string]any)
	var sawPath, sawQuery, sawHeader bool
	for _, param := range params {
		switch param["name"] {
		case "id":
			sawPath = param["in"] == "path" && param["required"] == true
		case "page":
			sawQuery = param["in"] == "query" && param["name"] == "page"
		case "X-Request-Id":
			sawHeader = param["in"] == "header"
		}
	}
	if !sawPath || !sawQuery || !sawHeader {
		t.Fatalf("parameters = %#v", params)
	}
	requestBody := op["requestBody"].(map[string]any)
	if requestBody["required"] != true {
		t.Fatalf("requestBody = %#v", requestBody)
	}
	responses := op["responses"].(map[string]any)
	if _, exists := responses["201"]; !exists {
		t.Fatalf("responses = %#v", responses)
	}
	if _, exists := responses["default"]; !exists {
		t.Fatalf("responses missing default error: %#v", responses)
	}

	uploadOp := paths["/api/v1/upload"].(map[string]any)["post"].(map[string]any)
	uploadBody := uploadOp["requestBody"].(map[string]any)
	content := uploadBody["content"].(map[string]any)
	multipartContent := content["multipart/form-data"].(map[string]any)
	schema := multipartContent["schema"].(map[string]any)
	props := schema["properties"].(map[string]any)
	if _, exists := props["label"]; !exists {
		t.Fatalf("form fields missing from schema: %#v", props)
	}
	if _, exists := props["files"]; !exists {
		t.Fatalf("form files missing from schema: %#v", props)
	}

	components := doc["components"].(map[string]any)
	schemas := components["schemas"].(map[string]any)
	if _, exists := schemas["PyrinError"]; !exists {
		t.Fatalf("missing PyrinError schema: %#v", schemas)
	}
	validationIssue, exists := schemas["ValidationIssue"].(map[string]any)
	if !exists {
		t.Fatalf("missing ValidationIssue schema: %#v", schemas)
	}
	issueProps := validationIssue["properties"].(map[string]any)
	if issueProps["source"] == nil ||
		issueProps["field"] == nil ||
		issueProps["code"] == nil ||
		issueProps["message"] == nil ||
		issueProps["params"] == nil {
		t.Fatalf("ValidationIssue schema = %#v", validationIssue)
	}
	if _, exists := schemas["ValidationDetails"]; !exists {
		t.Fatalf("missing ValidationDetails schema: %#v", schemas)
	}

	path := filepath.Join(t.TempDir(), "openapi.json")
	if err := spec.SaveOpenAPI(path, "Test API", "2.0.0"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["openapi"] != "3.1.0" {
		t.Fatalf("saved openapi = %#v", decoded["openapi"])
	}
}
