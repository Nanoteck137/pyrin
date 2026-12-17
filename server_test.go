package pyrin

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer(t *testing.T, register func(Router)) *Server {
	t.Helper()
	return NewServer(&ServerConfig{
		RegisterHandlers: register,
	})
}

func serveTestRequest(
	t *testing.T,
	server *Server,
	method string,
	target string,
) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, nil)
	server.ServeHTTP(rec, req)
	return rec
}

func TestNestedGroupsAndMiddleware(t *testing.T) {
	headerMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Admin", "yes")
			next.ServeHTTP(w, r)
		})
	}

	server := newTestServer(t, func(router Router) {
		api := router.Group("/api")
		admin := api.Group("/admin", headerMiddleware)
		admin.Register(Get(
			"AdminPing",
			"/ping",
			nil,
			func(c Context) (any, error) {
				return map[string]string{"status": "ok"}, nil
			},
		))
	})

	rec := serveTestRequest(t, server, http.MethodGet, "/api/admin/ping")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Admin") != "yes" {
		t.Fatalf("X-Admin = %q", rec.Header().Get("X-Admin"))
	}

	var body struct {
		Success bool              `json:"success"`
		Data    map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Success || body.Data["status"] != "ok" {
		t.Fatalf("body = %#v", body)
	}
}

func TestResponseHelpers(t *testing.T) {
	t.Run("created", func(t *testing.T) {
		server := newTestServer(t, func(router Router) {
			router.Group("/").Register(Post(
				"CreateThing",
				"/things",
				nil,
				func(c Context) (any, error) {
					return Created(map[string]string{"id": "1"}), nil
				},
			))
		})
		rec := serveTestRequest(t, server, http.MethodPost, "/things")
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201", rec.Code)
		}
		var body struct {
			Success bool              `json:"success"`
			Data    map[string]string `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if !body.Success || body.Data["id"] != "1" {
			t.Fatalf("body = %#v", body)
		}
	})

	t.Run("no content", func(t *testing.T) {
		server := newTestServer(t, func(router Router) {
			router.Group("/").Register(Delete(
				"DeleteThing",
				"/things/:id",
				nil,
				func(c Context) (any, error) {
					return NoContent(), nil
				},
			))
		})
		rec := serveTestRequest(t, server, http.MethodDelete, "/things/1")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("body = %q, want empty", rec.Body.String())
		}
	})

	t.Run("raw response", func(t *testing.T) {
		server := newTestServer(t, func(router Router) {
			router.Group("/").Register(Get(
				"RawText",
				"/raw",
				nil,
				func(c Context) (any, error) {
					return Raw("text/plain", []byte("hello")), nil
				},
			))
		})
		rec := serveTestRequest(t, server, http.MethodGet, "/raw")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if rec.Header().Get("Content-Type") != "text/plain" {
			t.Fatalf("Content-Type = %q", rec.Header().Get("Content-Type"))
		}
		if rec.Body.String() != "hello" {
			t.Fatalf("body = %q, want hello", rec.Body.String())
		}
	})

	t.Run("stream response", func(t *testing.T) {
		server := newTestServer(t, func(router Router) {
			router.Group("/").Register(Get(
				"StreamText",
				"/stream",
				nil,
				func(c Context) (any, error) {
					return RawResponse{
						Status:      http.StatusAccepted,
						ContentType: "text/plain",
						Headers: http.Header{
							"X-Stream": {"yes"},
						},
						Reader: strings.NewReader("streamed"),
					}, nil
				},
			))
		})
		rec := serveTestRequest(t, server, http.MethodGet, "/stream")
		if rec.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want 202", rec.Code)
		}
		if rec.Header().Get("X-Stream") != "yes" {
			t.Fatalf("X-Stream = %q", rec.Header().Get("X-Stream"))
		}
		body, err := io.ReadAll(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "streamed" {
			t.Fatalf("body = %q, want streamed", body)
		}
	})
}

func TestHandlerMiddlewaresOption(t *testing.T) {
	server := newTestServer(t, func(router Router) {
		router.Group("/").Register(Get(
			"WithMiddleware",
			"/middleware",
			Option(WithMiddlewares(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("X-Handler", "yes")
					next.ServeHTTP(w, r)
				})
			})),
			func(c Context) (any, error) {
				return map[string]string{"ok": "yes"}, nil
			},
		))
	})

	rec := serveTestRequest(t, server, http.MethodGet, "/middleware")
	if rec.Header().Get("X-Handler") != "yes" {
		t.Fatalf("X-Handler = %q", rec.Header().Get("X-Handler"))
	}
}

func TestServerRouteMetadata(t *testing.T) {
	server := newTestServer(t, func(router Router) {
		api := router.Group("/api").WithMetadata(GroupMetadata{
			Tags:     []string{"api"},
			Security: []string{"bearer"},
		})
		admin := api.Group("/admin").WithMetadata(GroupMetadata{
			Tags: []string{"admin"},
		})
		admin.Register(Get(
			"AdminPing",
			"/ping/:id",
			Option(
				WithTags("health"),
				WithSecurity("api-key"),
				WithStatus(http.StatusCreated),
				WithRaw("application/json"),
				WithErrors("ADMIN_ERROR"),
			),
			func(c Context) (any, error) {
				return map[string]string{"ok": "yes"}, nil
			},
		))
	})

	routes := server.Routes()
	if len(routes) != 1 {
		t.Fatalf("routes = %#v, want 1", routes)
	}
	route := routes[0]
	if route.Name != "AdminPing" ||
		route.Method != http.MethodGet ||
		route.Path != "/api/admin/ping/:id" ||
		route.Kind != RouteKindApi ||
		route.Status != http.StatusCreated ||
		route.Raw != "application/json" {
		t.Fatalf("route metadata = %#v", route)
	}
	if strings.Join(route.Tags, ",") != "api,admin,health" {
		t.Fatalf("route tags = %#v", route.Tags)
	}
	if strings.Join(route.Security, ",") != "bearer,api-key" {
		t.Fatalf("route security = %#v", route.Security)
	}
	if len(route.Errors) != 1 || route.Errors[0] != "ADMIN_ERROR" {
		t.Fatalf("route errors = %#v", route.Errors)
	}

	// Returned metadata must be defensive copies.
	route.Tags[0] = "mutated"
	if got := server.Routes()[0].Tags[0]; got != "api" {
		t.Fatalf("route metadata was mutated: %q", got)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/ping/1", nil)
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("Handler status = %d, want 201", rec.Code)
	}
}
