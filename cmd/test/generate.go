package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/nanoteck137/pyrin/spark"
	"github.com/nanoteck137/pyrin/spark/dart"
	"github.com/nanoteck137/pyrin/spark/golang"
	"github.com/nanoteck137/pyrin/spark/typescript"
)

func generateClients(
	router *spark.Router,
	specPath string,
	projectsDir string,
) error {
	apiSpec, err := spark.CreateAPISpec(router, spark.NameFilter{})
	if err != nil {
		return fmt.Errorf("create API spec: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(specPath), 0o755); err != nil {
		return fmt.Errorf("create spec directory: %w", err)
	}
	if err := apiSpec.SaveToFile(specPath); err != nil {
		return fmt.Errorf("save API spec: %w", err)
	}
	if err := apiSpec.SaveOpenAPI(
		filepath.Join(filepath.Dir(specPath), "openapi.json"),
		"Pyrin Test API",
		"1.0.0",
	); err != nil {
		return fmt.Errorf("save OpenAPI spec: %w", err)
	}
	if err := apiSpec.SaveMarkdownInventory(
		filepath.Join(filepath.Dir(specPath), "API_ENDPOINTS.md"),
	); err != nil {
		return fmt.Errorf("save endpoint inventory: %w", err)
	}

	resolver, err := spark.CreateResolverFromAPISpec(&apiSpec)
	if err != nil {
		return fmt.Errorf("create resolver: %w", err)
	}

	generators := []struct {
		name string
		dir  string
		gen  spark.Generator
	}{
		{
			name: "typescript",
			dir:  filepath.Join(projectsDir, "typescript", "api"),
			gen:  &typescript.TypescriptGenerator{},
		},
		{
			name: "golang",
			dir:  filepath.Join(projectsDir, "golang", "api"),
			gen:  &golang.GolangGenerator{},
		},
		{
			name: "dart",
			dir:  filepath.Join(projectsDir, "dart", "lib", "api"),
			gen:  &dart.DartGenerator{},
		},
	}

	for _, generator := range generators {
		if err := os.MkdirAll(generator.dir, 0o755); err != nil {
			return fmt.Errorf(
				"create %s output directory: %w",
				generator.name,
				err,
			)
		}
		if err := generator.gen.Generate(
			&apiSpec,
			resolver,
			generator.dir,
		); err != nil {
			return fmt.Errorf("generate %s client: %w", generator.name, err)
		}
	}

	return nil
}
