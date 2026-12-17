package pyrin

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

type formBindingRequest struct {
	Name  string   `form:"name"`
	Count int      `form:"count,default=2"`
	Tags  []string `form:"tags"`
}

func TestFormBinding(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("name", "demo"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("count", "5"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("tags", "a"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("tags", "b"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}

	got, err := Form[formBindingRequest](&wrapperContext{
		w: httptest.NewRecorder(),
		r: req,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "demo" || got.Count != 5 ||
		len(got.Tags) != 2 || got.Tags[0] != "a" || got.Tags[1] != "b" {
		t.Fatalf("form binding = %#v", got)
	}
}

func TestFormSpecValidation(t *testing.T) {
	spec := &FormSpec{
		BodyType:  struct{}{},
		BodyField: "payload",
		Files: map[string]FormFileSpec{
			"files": {
				NumExpected: 1,
				MaxCount:    2,
				MaxSize:     100,
			},
		},
	}

	t.Run("missing body field uses configured name", func(t *testing.T) {
		err := validateForm(spec, &multipart.Form{
			Value: map[string][]string{},
			File: map[string][]*multipart.FileHeader{
				"files": {{Size: 10}},
			},
		})
		apiErr, ok := err.(*Error)
		if !ok || apiErr.Type != ErrTypeValidationError {
			t.Fatalf("error = %#v", err)
		}
		details := apiErr.Extra.(ValidationDetails)
		if len(details.Issues) != 1 ||
			details.Issues[0].Field != "payload" ||
			details.Issues[0].Source != ValidationSourceForm ||
			details.Issues[0].Code != "required" {
			t.Fatalf("issues = %#v", details.Issues)
		}
	})

	t.Run("too many files", func(t *testing.T) {
		err := validateForm(spec, &multipart.Form{
			Value: map[string][]string{"payload": {"{}"}},
			File: map[string][]*multipart.FileHeader{
				"files": {{Size: 10}, {Size: 10}, {Size: 10}},
			},
		})
		apiErr, ok := err.(*Error)
		if !ok || apiErr.Type != ErrTypeValidationError {
			t.Fatalf("error = %#v", err)
		}
		details := apiErr.Extra.(ValidationDetails)
		if len(details.Issues) != 1 ||
			details.Issues[0].Field != "files" ||
			details.Issues[0].Code != "max_count" {
			t.Fatalf("issues = %#v", details.Issues)
		}
	})

	t.Run("file too large", func(t *testing.T) {
		err := validateForm(spec, &multipart.Form{
			Value: map[string][]string{"payload": {"{}"}},
			File: map[string][]*multipart.FileHeader{
				"files": {{Size: 101}},
			},
		})
		apiErr, ok := err.(*Error)
		if !ok || apiErr.Type != ErrTypeValidationError {
			t.Fatalf("error = %#v", err)
		}
		details := apiErr.Extra.(ValidationDetails)
		if len(details.Issues) != 1 ||
			details.Issues[0].Field != "files" ||
			details.Issues[0].Code != "max_size" {
			t.Fatalf("issues = %#v", details.Issues)
		}
	})

	t.Run("valid", func(t *testing.T) {
		err := validateForm(spec, &multipart.Form{
			Value: map[string][]string{"payload": {"{}"}},
			File: map[string][]*multipart.FileHeader{
				"files": {{Size: 10}, {Size: 20}},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
