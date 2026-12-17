package spark

import (
	"encoding/json"
	"os"
)

type Generator interface {
	Generate(serverDef *ServerDef, resolver *Resolver, outputDir string) error
}

type StructFieldDef struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	OmitEmpty bool   `json:"omitEmpty"`
}

type StructDef struct {
	Name   string           `json:"name"`
	Fields []StructFieldDef `json:"fields"`
}

type EndpointType string

const (
	EndpointTypeApi    EndpointType = "api"
	EndpointTypeForm   EndpointType = "form"
	EndpointTypeNormal EndpointType = "normal"
)

type Endpoint struct {
	Type     EndpointType `json:"type"`
	Name     string       `json:"name"`
	Method   string       `json:"method"`
	Path     string       `json:"path"`
	Response string       `json:"response,omitempty"`
	Body     string       `json:"body,omitempty"`
	// TODO(patrik): Add form constrains
}

type ServerDefVersion int

const (
	ServerDefVersion1 ServerDefVersion = 1
)

type ServerDef struct {
	Version ServerDefVersion `json:"version"`

	Structures []StructDef `json:"structures"`
	Endpoints  []Endpoint  `json:"endpoints"`
}

func (s *ServerDef) SaveToFile(p string) error {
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
