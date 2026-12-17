package pyrin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

var _ Context = (*wrapperContext)(nil)

type wrapperContext struct {
	w http.ResponseWriter
	r *http.Request

	formSpec *FormSpec
}

func (w *wrapperContext) Response() http.ResponseWriter {
	return w.w
}

func (w *wrapperContext) Request() *http.Request {
	return w.r
}

func (w *wrapperContext) Param(name string) string {
	return chi.URLParam(w.r, name)
}

func (w *wrapperContext) checkContentType(expected string) error {
	contentType := w.r.Header.Get("Content-Type")
	if contentType == "" {
		return BadContentType(expected)
	}

	typ, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return BadContentType(expected)
	}

	if typ != expected {
		return BadContentType(expected)
	}

	return nil
}

func FormFiles(c Context, key string) ([]*multipart.FileHeader, error) {
	wrapperContext := c.(*wrapperContext)

	spec := wrapperContext.formSpec

	if spec == nil {
		return nil, errors.New("handler cannot use forms use 'FormApiHandler'")
	}

	_, exists := spec.Files[key]
	if !exists {
		return nil, fmt.Errorf("%s: is not valid, key is not defined in spec", key)
	}

	form := c.Request().MultipartForm
	files := form.File[key]

	return files, nil
}

func Body[T any](c Context) (T, error) {
	var res T

	wrapperContext := c.(*wrapperContext)

	var body io.Reader
	if wrapperContext.formSpec == nil {
		body = c.Request().Body
	} else {
		data := c.Request().FormValue(wrapperContext.formSpec.bodyField())
		body = strings.NewReader(data)
	}

	decoder := json.NewDecoder(body)

	if !decoder.More() {
		return res, EmptyBody()
	}

	err := decoder.Decode(&res)
	if err != nil {
		return res, ValidationError(ValidationIssue{
			Source:  ValidationSourceBody,
			Field:   "body",
			Code:    "invalid_json",
			Message: "must be valid JSON",
		}).WithCause(err)
	}

	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			err = errors.New("multiple JSON values")
		}
		return res, ValidationError(ValidationIssue{
			Source:  ValidationSourceBody,
			Field:   "body",
			Code:    "invalid_json",
			Message: "must contain a single JSON value",
		}).WithCause(err)
	}

	if err := validateRequest(&res, ValidationSourceBody, "json"); err != nil {
		return res, err
	}

	return res, nil
}
