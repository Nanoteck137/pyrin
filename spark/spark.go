package spark

import (
	"encoding/json"
	"os"
)

type Generator interface {
	Generate(apiSpec *APISpec, resolver *Resolver, outputDir string) error
}

type StructField struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	OmitEmpty bool   `json:"omitEmpty"`
	Query     string `json:"query,omitempty"`
	Path      string `json:"path,omitempty"`
	Header    string `json:"header,omitempty"`
	Form      string `json:"form,omitempty"`
}

type StructType struct {
	Name   string        `json:"name"`
	Fields []StructField `json:"fields"`
}

type EndpointType string

const (
	EndpointTypeApi    EndpointType = "api"
	EndpointTypeForm   EndpointType = "form"
	EndpointTypeNormal EndpointType = "normal"
	EndpointTypeSSE    EndpointType = "sse"
)

type FormFileConstraint struct {
	MinCount int   `json:"minCount,omitempty"`
	MaxCount int   `json:"maxCount,omitempty"`
	MaxSize  int64 `json:"maxSize,omitempty"`
}

type Endpoint struct {
	Type       EndpointType                  `json:"type"`
	Name       string                        `json:"name"`
	Method     string                        `json:"method"`
	Path       string                        `json:"path"`
	Response   string                        `json:"response,omitempty"`
	Body       string                        `json:"body,omitempty"`
	Fields     string                        `json:"fields,omitempty"`
	BodyField  string                        `json:"bodyField,omitempty"`
	Files      map[string]FormFileConstraint `json:"files,omitempty"`
	Query      string                        `json:"query,omitempty"`
	Params     string                        `json:"params,omitempty"`
	Headers    string                        `json:"headers,omitempty"`
	Errors     []string                      `json:"errors,omitempty"`
	Tags       []string                      `json:"tags,omitempty"`
	Security   []string                      `json:"security,omitempty"`
	Status     int                           `json:"status,omitempty"`
	Raw        string                        `json:"raw,omitempty"`
	SkipClient bool                          `json:"skipClient,omitempty"`
}

type APISpecVersion int

const (
	APISpecVersion1 APISpecVersion = 1
)

type APISpec struct {
	Version APISpecVersion `json:"version"`

	Structures []StructType `json:"structures"`
	Endpoints  []Endpoint   `json:"endpoints"`
}

func (s *APISpec) SaveToFile(p string) error {
	d, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	err = os.WriteFile(p, d, 0644)
	if err != nil {
		return err
	}

	return err
}
