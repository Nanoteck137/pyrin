// Command test is a manual fixture app for exercising pyrin handlers and
// generated clients.
//
// Run the server:
//
//	go run ./cmd/test
//
// Regenerate the spec and example client projects:
//
//	go run ./cmd/test -generate
package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/nanoteck137/pyrin"
	"github.com/nanoteck137/pyrin/spark"
)

func main() {
	addr := flag.String("addr", ":1337", "HTTP listen address")
	generate := flag.Bool(
		"generate",
		false,
		"generate API spec and client projects before serving",
	)
	generateOnly := flag.Bool(
		"generate-only",
		false,
		"generate API spec and client projects then exit",
	)
	specPath := flag.String(
		"spec",
		"work/pyrin.json",
		"output path for the generated API spec",
	)
	projectsDir := flag.String(
		"projects-dir",
		"../pyrin-test-projects",
		"directory containing the generated client test projects",
	)
	flag.Parse()

	router := &spark.Router{}
	registerRoutes(router)

	if *generate || *generateOnly {
		if err := generateClients(router, *specPath, *projectsDir); err != nil {
			slog.Error("failed to generate clients", "err", err)
			os.Exit(1)
		}
		if *generateOnly {
			return
		}
	}

	server := pyrin.NewServer(&pyrin.ServerConfig{
		ErrorCallback: func(err error) {
			slog.Error("API Error", "err", err)
		},
		RegisterHandlers: registerRoutes,
		Middlewares: []pyrin.MiddlewareFunc{
			middleware.Recoverer,
		},
	})

	slog.Info("starting test server", "addr", *addr)
	if err := server.Start(*addr); err != nil {
		slog.Error("failed to start server", "err", err)
		os.Exit(1)
	}
}
