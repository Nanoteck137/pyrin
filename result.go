package pyrin

import (
	"io"
	"net/http"
)

type apiResult struct {
	status int
	data   any
}

// Created returns a response result with HTTP 201 and the standard success
// envelope.
func Created(data any) any {
	return apiResult{
		status: http.StatusCreated,
		data:   data,
	}
}

// NoContent returns a response result with HTTP 204 and no body.
func NoContent() any {
	return apiResult{status: http.StatusNoContent}
}

// RawResponse writes a raw response instead of the JSON success envelope.
type RawResponse struct {
	Status      int
	ContentType string
	Headers     http.Header
	Body        []byte
	Reader      io.Reader
}

// Raw creates a raw response from bytes.
func Raw(contentType string, body []byte) RawResponse {
	return RawResponse{
		Status:      http.StatusOK,
		ContentType: contentType,
		Body:        body,
	}
}

// Stream creates a raw streaming response.
func Stream(contentType string, reader io.Reader) RawResponse {
	return RawResponse{
		Status:      http.StatusOK,
		ContentType: contentType,
		Reader:      reader,
	}
}

func writeAPIResult(
	w http.ResponseWriter,
	defaultStatus int,
	data any,
) {
	switch result := data.(type) {
	case RawResponse:
		writeRawResponse(w, result)
	case *RawResponse:
		if result == nil {
			writeJSON(w, defaultStatus, SuccessResponse(nil))
			return
		}
		writeRawResponse(w, *result)
	case apiResult:
		status := result.status
		if status == 0 {
			status = defaultStatus
		}
		if status == http.StatusNoContent {
			w.WriteHeader(status)
			return
		}
		writeJSON(w, status, SuccessResponse(result.data))
	default:
		writeJSON(w, defaultStatus, SuccessResponse(data))
	}
}

func writeRawResponse(w http.ResponseWriter, raw RawResponse) {
	for key, values := range raw.Headers {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	if raw.ContentType != "" && w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", raw.ContentType)
	}

	status := raw.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)

	if raw.Reader != nil {
		_, _ = io.Copy(w, raw.Reader)
		return
	}
	if len(raw.Body) > 0 {
		_, _ = w.Write(raw.Body)
	}
}
