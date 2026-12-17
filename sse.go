package pyrin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// SSEEvent is a single server-sent event.
type SSEEvent struct {
	ID    string
	Event string
	Data  string
	Retry time.Duration
}

// SSEStream writes server-sent events to an HTTP response.
type SSEStream struct {
	c  Context
	w  http.ResponseWriter
	rc *http.ResponseController

	mu      sync.Mutex
	started bool
}

// NewSSEStream prepares an SSE response and returns a stream for writing
// events. Headers are set immediately; the response status is committed on
// the first Send/Comment.
func NewSSEStream(c Context) (*SSEStream, error) {
	w := c.Response()
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")

	return &SSEStream{
		c:  c,
		w:  w,
		rc: http.NewResponseController(w),
	}, nil
}

// LastEventID returns the reconnect Last-Event-ID request header.
func (s *SSEStream) LastEventID() string {
	return s.c.Request().Header.Get("Last-Event-ID")
}

// Started reports whether any event or comment has been written.
func (s *SSEStream) Started() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

// Send writes and flushes one SSE event.
func (s *SSEStream) Send(event SSEEvent) error {
	var b strings.Builder
	if event.ID != "" {
		fmt.Fprintf(&b, "id: %s\n", sanitizeSSEField(event.ID))
	}
	if event.Event != "" {
		fmt.Fprintf(&b, "event: %s\n", sanitizeSSEField(event.Event))
	}
	if event.Retry > 0 {
		fmt.Fprintf(&b, "retry: %d\n", event.Retry.Milliseconds())
	}
	for _, line := range strings.Split(event.Data, "\n") {
		fmt.Fprintf(&b, "data: %s\n", line)
	}
	b.WriteString("\n")

	return s.write([]byte(b.String()))
}

// SendJSON marshals data as JSON and sends it as an event.
func (s *SSEStream) SendJSON(event string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.Send(SSEEvent{
		Event: event,
		Data:  string(payload),
	})
}

// Comment writes and flushes an SSE comment line, useful for keepalives.
func (s *SSEStream) Comment(text string) error {
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		fmt.Fprintf(&b, ": %s\n", sanitizeSSEField(line))
	}
	b.WriteString("\n")
	return s.write([]byte(b.String()))
}

func (s *SSEStream) write(payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.c.Request().Context().Err(); err != nil {
		return err
	}

	s.started = true
	if _, err := s.w.Write(payload); err != nil {
		return err
	}
	return s.rc.Flush()
}

func sanitizeSSEField(value string) string {
	value = strings.ReplaceAll(value, "\r\n", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.ReplaceAll(value, "\r", " ")
}
