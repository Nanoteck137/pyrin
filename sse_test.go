package pyrin

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSSEStreamFormatting(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/events", nil)
	req.Header.Set("Last-Event-ID", "last-1")
	rec := httptest.NewRecorder()
	ctx := &wrapperContext{w: rec, r: req}

	stream, err := NewSSEStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stream.LastEventID() != "last-1" {
		t.Fatalf("LastEventID = %q", stream.LastEventID())
	}
	if stream.Started() {
		t.Fatal("stream started before any event was sent")
	}

	if err := stream.Send(SSEEvent{
		ID:    "1",
		Event: "update",
		Data:  "line1\nline2",
		Retry: 5 * time.Second,
	}); err != nil {
		t.Fatal(err)
	}
	if !stream.Started() {
		t.Fatal("stream not started after Send")
	}
	if err := stream.Comment("ping"); err != nil {
		t.Fatal(err)
	}
	if err := stream.SendJSON("json", map[string]string{"ok": "yes"}); err != nil {
		t.Fatal(err)
	}

	header := rec.Header()
	if got := header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := header.Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := header.Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering = %q", got)
	}

	want := "id: 1\n" +
		"event: update\n" +
		"retry: 5000\n" +
		"data: line1\n" +
		"data: line2\n" +
		"\n" +
		": ping\n" +
		"\n" +
		"event: json\n" +
		"data: {\"ok\":\"yes\"}\n" +
		"\n"
	if got := rec.Body.String(); got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}

func TestSSEHandler(t *testing.T) {
	type sseQuery struct {
		Name string `json:"name" query:"name"`
		Fail bool   `json:"fail" query:"fail"`
	}

	server := newTestServer(t, func(router Router) {
		api := router.Group("/api")
		api.Register(SSEHandler{
			Name:      "Events",
			Path:      "/events",
			QueryType: sseQuery{},
			Tags:      []string{"events"},
			Security:  []string{"bearer"},
			HandlerFunc: func(c Context, stream *SSEStream) error {
				query, err := Query[sseQuery](c)
				if err != nil {
					return err
				}
				if query.Fail {
					return NotFound("TEST_NOT_FOUND", "no events")
				}
				return stream.SendJSON("hello", map[string]string{
					"name": query.Name,
				})
			},
		})
	})

	t.Run("success", func(t *testing.T) {
		rec := serveTestRequest(
			t, server, http.MethodGet, "/api/events?name=pat",
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
			t.Fatalf("Content-Type = %q", got)
		}
		want := "event: hello\ndata: {\"name\":\"pat\"}\n\n"
		if got := rec.Body.String(); got != want {
			t.Fatalf("body = %q, want %q", got, want)
		}
	})

	t.Run("error before stream starts", func(t *testing.T) {
		rec := serveTestRequest(
			t, server, http.MethodGet, "/api/events?fail=true",
		)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); !strings.Contains(
			got, "application/json",
		) {
			t.Fatalf("Content-Type = %q", got)
		}
		if !strings.Contains(rec.Body.String(), "TEST_NOT_FOUND") {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})

	routes := server.Routes()
	if len(routes) != 1 {
		t.Fatalf("routes = %#v, want 1", routes)
	}
	route := routes[0]
	if route.Name != "Events" ||
		route.Method != http.MethodGet ||
		route.Path != "/api/events" ||
		route.Kind != RouteKindSSE ||
		route.Raw != "text/event-stream" {
		t.Fatalf("route metadata = %#v", route)
	}
	if strings.Join(route.Tags, ",") != "events" {
		t.Fatalf("route tags = %#v", route.Tags)
	}
}

func TestSSEHandlerStopsOnDisconnect(t *testing.T) {
	done := make(chan struct{})
	server := newTestServer(t, func(router Router) {
		router.Group("/").Register(SSEHandler{
			Name: "Disconnect",
			Path: "/events",
			HandlerFunc: func(c Context, stream *SSEStream) error {
				if err := stream.Send(SSEEvent{Data: "ready"}); err != nil {
					return err
				}
				<-c.Request().Context().Done()
				close(done)
				return nil
			},
		})
	})

	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	req, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		ts.URL+"/events",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil {
		resp.Body.Close()
		t.Fatal(err)
	}
	if line != "data: ready\n" {
		resp.Body.Close()
		t.Fatalf("first line = %q", line)
	}
	resp.Body.Close()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not stop after client disconnect")
	}
}
