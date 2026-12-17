package spark

import (
	"net/http"
	"strings"
	"testing"

	"github.com/nanoteck137/pyrin"
)

type missingParamParams struct {
	Other string `json:"other" path:"other"`
}

func TestValidateRouteMetadata(t *testing.T) {
	t.Run("empty name", func(t *testing.T) {
		router := &Router{}
		group := router.Group("/api")
		group.Register(pyrin.ApiHandler{
			Method: http.MethodGet,
			Path:   "/empty",
			HandlerFunc: func(c pyrin.Context) (any, error) {
				return nil, nil
			},
		})
		_, err := CreateAPISpec(router, NameFilter{})
		if err == nil || !strings.Contains(err.Error(), "empty name") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("duplicate normalized route", func(t *testing.T) {
		router := &Router{}
		group := router.Group("/api")
		group.Register(
			pyrin.Get("First", "/things/:id", nil, func(c pyrin.Context) (any, error) {
				return nil, nil
			}),
			pyrin.Get("Second", "/things/:thingId", nil, func(c pyrin.Context) (any, error) {
				return nil, nil
			}),
		)
		_, err := CreateAPISpec(router, NameFilter{})
		if err == nil || !strings.Contains(err.Error(), "duplicate endpoint route") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("path param missing from params type", func(t *testing.T) {
		router := &Router{}
		group := router.Group("/api")
		group.Register(pyrin.Get(
			"MissingParam",
			"/things/:id",
			pyrin.Option(pyrin.WithParamsType(missingParamParams{})),
			func(c pyrin.Context) (any, error) {
				return nil, nil
			},
		))
		_, err := CreateAPISpec(router, NameFilter{})
		if err == nil || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestMarkdownInventory(t *testing.T) {
	router := &Router{}
	group := router.Group("/api")
	group.Register(pyrin.Get(
		"InventoryPing",
		"/ping/:id",
		pyrin.Option(
			pyrin.WithResponseType(specTestResponse{}),
			pyrin.WithTags("one", "two"),
		),
		func(c pyrin.Context) (any, error) {
			return nil, nil
		},
	))
	spec, err := CreateAPISpec(router, NameFilter{})
	if err != nil {
		t.Fatal(err)
	}
	md := spec.MarkdownInventory()
	for _, want := range []string{
		"# API Endpoint Inventory",
		"GET",
		"/api/ping/:id",
		"InventoryPing",
		"specTestResponse",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("inventory missing %q:\n%s", want, md)
		}
	}
	path := t.TempDir() + "/API_ENDPOINTS.md"
	if err := spec.SaveMarkdownInventory(path); err != nil {
		t.Fatal(err)
	}
}
