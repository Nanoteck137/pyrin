package spark

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// OpenAPI returns an OpenAPI 3.1 document derived from the API spec.
func (s *APISpec) OpenAPI(title, version string) map[string]any {
	if title == "" {
		title = "Pyrin API"
	}
	if version == "" {
		version = "1.0.0"
	}

	structs := make(map[string]StructType, len(s.Structures))
	for _, st := range s.Structures {
		structs[st.Name] = st
	}

	schemas := make(map[string]any, len(s.Structures)+3)
	for _, st := range s.Structures {
		schemas[st.Name] = structSchema(st)
	}
	schemas["ValidationIssue"] = validationIssueSchema()
	schemas["ValidationDetails"] = map[string]any{
		"type": "object",
		"properties": map[string]any{
			"issues": map[string]any{
				"type":  "array",
				"items": map[string]any{"$ref": "#/components/schemas/ValidationIssue"},
			},
		},
		"required": []string{"issues"},
	}
	schemas["PyrinError"] = map[string]any{
		"type": "object",
		"properties": map[string]any{
			"code":    map[string]any{"type": "integer"},
			"type":    map[string]any{"type": "string"},
			"message": map[string]any{"type": "string"},
			"extra": map[string]any{
				"description": "Error-type specific details; VALIDATION_ERROR uses ValidationDetails",
			},
		},
		"required": []string{"code", "type", "message"},
	}

	paths := make(map[string]any)
	securitySchemes := make(map[string]any)

	for _, endpoint := range s.Endpoints {
		path := openAPIPath(endpoint.Path)
		pathItem, ok := paths[path].(map[string]any)
		if !ok {
			pathItem = make(map[string]any)
			paths[path] = pathItem
		}

		operation := map[string]any{
			"operationId": endpoint.Name,
			"responses":   openAPIResponses(endpoint),
		}
		if len(endpoint.Tags) > 0 {
			operation["tags"] = endpoint.Tags
		}
		if len(endpoint.Security) > 0 {
			security := make([]map[string]any, 0, len(endpoint.Security))
			for _, scheme := range endpoint.Security {
				security = append(security, map[string]any{scheme: []string{}})
				if _, exists := securitySchemes[scheme]; !exists {
					securitySchemes[scheme] = openAPISecurityScheme(scheme)
				}
			}
			operation["security"] = security
		}
		if len(endpoint.Errors) > 0 {
			operation["x-pyrin-errors"] = endpoint.Errors
		}

		params := openAPIParameters(endpoint, structs)
		if len(params) > 0 {
			operation["parameters"] = params
		}

		if requestBody := openAPIRequestBody(endpoint, structs); requestBody != nil {
			operation["requestBody"] = requestBody
		}

		pathItem[strings.ToLower(endpoint.Method)] = operation
	}

	components := map[string]any{
		"schemas": schemas,
	}
	if len(securitySchemes) > 0 {
		components["securitySchemes"] = securitySchemes
	}

	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":   title,
			"version": version,
		},
		"paths":      paths,
		"components": components,
	}
}

// SaveOpenAPI writes the derived OpenAPI document as indented JSON.
func (s *APISpec) SaveOpenAPI(
	path string,
	title string,
	version string,
) error {
	data, err := json.MarshalIndent(s.OpenAPI(title, version), "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0644)
}

func structSchema(st StructType) map[string]any {
	properties := make(map[string]any, len(st.Fields))
	var required []string
	for _, field := range st.Fields {
		schema, isPointer := openAPIFieldSchema(field.Type)
		properties[field.Name] = schema
		if !field.OmitEmpty && !isPointer {
			required = append(required, field.Name)
		}
	}
	res := map[string]any{
		"type":       "object",
		"properties": properties,
	}
	if len(required) > 0 {
		res["required"] = required
	}
	return res
}

func openAPIFieldSchema(ty string) (map[string]any, bool) {
	typeSpec, err := ParseTypeSpec(ty)
	if err != nil {
		return map[string]any{"type": "object"}, false
	}
	isPointer := false
	for {
		ptr, ok := typeSpec.(*PtrTypeSpec)
		if !ok {
			break
		}
		isPointer = true
		typeSpec = ptr.Base
	}

	base := openAPITypeSpecSchema(typeSpec)
	if !isPointer {
		return base, false
	}
	return map[string]any{
		"anyOf": []any{
			base,
			map[string]any{"type": "null"},
		},
	}, true
}

func openAPITypeSpecSchema(typeSpec TypeSpec) map[string]any {
	switch t := typeSpec.(type) {
	case *IdentTypeSpec:
		switch t.Ident {
		case "string":
			return map[string]any{"type": "string"}
		case "int":
			return map[string]any{"type": "integer"}
		case "float":
			return map[string]any{"type": "number"}
		case "bool":
			return map[string]any{"type": "boolean"}
		default:
			return map[string]any{
				"$ref": "#/components/schemas/" + t.Ident,
			}
		}
	case *ArrayTypeSpec:
		return map[string]any{
			"type":  "array",
			"items": openAPITypeSpecSchema(t.Element),
		}
	case *MapTypeSpec:
		return map[string]any{
			"type":                 "object",
			"additionalProperties": openAPITypeSpecSchema(t.Value),
		}
	case *PtrTypeSpec:
		return map[string]any{
			"anyOf": []any{
				openAPITypeSpecSchema(t.Base),
				map[string]any{"type": "null"},
			},
		}
	default:
		return map[string]any{"type": "object"}
	}
}

func openAPIPath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ":") {
			parts[i] = "{" + strings.TrimPrefix(part, ":") + "}"
		}
	}
	return strings.Join(parts, "/")
}

func openAPIParameter(
	name string,
	in string,
	fieldType string,
	required bool,
) map[string]any {
	schema, _ := openAPIFieldSchema(fieldType)
	return map[string]any{
		"name":     name,
		"in":       in,
		"required": required,
		"schema":   schema,
	}
}

func openAPIParameters(
	endpoint Endpoint,
	structs map[string]StructType,
) []map[string]any {
	var params []map[string]any

	if paramsType, ok := structs[endpoint.Params]; ok {
		fields := make(map[string]StructField, len(paramsType.Fields))
		for _, field := range paramsType.Fields {
			name := openAPITagName(field.Path, field.Name)
			if name != "" {
				fields[name] = field
			}
		}
		for _, name := range openAPIPathParams(endpoint.Path) {
			fieldType := "string"
			if field, exists := fields[name]; exists {
				fieldType = field.Type
			}
			params = append(params, openAPIParameter(
				name, "path", fieldType, true,
			))
		}
	} else {
		for _, name := range openAPIPathParams(endpoint.Path) {
			params = append(params, openAPIParameter(
				name, "path", "string", true,
			))
		}
	}

	if queryType, ok := structs[endpoint.Query]; ok {
		for _, field := range queryType.Fields {
			name := openAPITagName(field.Query, "")
			if name == "" {
				continue
			}
			param := openAPIParameter(name, "query", field.Type, false)
			if def := openAPITagDefault(field.Query); def != "" {
				param["schema"].(map[string]any)["default"] = def
			}
			params = append(params, param)
		}
	}

	if headersType, ok := structs[endpoint.Headers]; ok {
		for _, field := range headersType.Fields {
			name := openAPITagName(field.Header, "")
			if name == "" {
				continue
			}
			params = append(params, openAPIParameter(
				name, "header", field.Type, false,
			))
		}
	}

	return params
}

func openAPIPathParams(path string) []string {
	var names []string
	for _, part := range strings.Split(path, "/") {
		if strings.HasPrefix(part, ":") {
			names = append(names, strings.TrimPrefix(part, ":"))
		}
	}
	return names
}

func openAPITagPart(raw string) string {
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, ",")
	return strings.TrimSpace(parts[0])
}

func openAPITagName(raw, fallback string) string {
	name := openAPITagPart(raw)
	if name == "" {
		return fallback
	}
	if name == "-" {
		return ""
	}
	return name
}

func openAPITagDefault(raw string) string {
	parts := strings.Split(raw, ",")
	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "default=") {
			return strings.TrimPrefix(part, "default=")
		}
	}
	return ""
}

func openAPIRequestBody(
	endpoint Endpoint,
	structs map[string]StructType,
) map[string]any {
	if endpoint.Type == EndpointTypeForm {
		properties := make(map[string]any)
		var required []string

		if endpoint.Fields != "" {
			if fieldsType, ok := structs[endpoint.Fields]; ok {
				for _, field := range fieldsType.Fields {
					name := openAPITagName(field.Form, "")
					if name == "" {
						continue
					}
					schema, isPointer := openAPIFieldSchema(field.Type)
					properties[name] = schema
					if !field.OmitEmpty && !isPointer {
						required = append(required, name)
					}
				}
			}
		}

		if endpoint.Body != "" {
			bodyField := endpoint.BodyField
			if bodyField == "" {
				bodyField = "body"
			}
			properties[bodyField] = map[string]any{
				"type":             "string",
				"contentMediaType": "application/json",
				"description":      "JSON body: " + endpoint.Body,
			}
			required = append(required, bodyField)
		}

		var fileNames []string
		for name := range endpoint.Files {
			fileNames = append(fileNames, name)
		}
		sort.Strings(fileNames)
		for _, name := range fileNames {
			constraint := endpoint.Files[name]
			properties[name] = map[string]any{
				"type":   "string",
				"format": "binary",
				"description": fmt.Sprintf(
					"files: min=%d max=%d maxSize=%d",
					constraint.MinCount,
					constraint.MaxCount,
					constraint.MaxSize,
				),
			}
			if constraint.MinCount > 0 {
				required = append(required, name)
			}
		}

		if len(properties) == 0 {
			return nil
		}
		schema := map[string]any{
			"type":       "object",
			"properties": properties,
		}
		if len(required) > 0 {
			schema["required"] = required
		}
		return map[string]any{
			"required": true,
			"content": map[string]any{
				"multipart/form-data": map[string]any{
					"schema": schema,
				},
			},
		}
	}

	if endpoint.Body == "" {
		return nil
	}
	return map[string]any{
		"required": true,
		"content": map[string]any{
			"application/json": map[string]any{
				"schema": map[string]any{
					"$ref": "#/components/schemas/" + endpoint.Body,
				},
			},
		},
	}
}

func openAPIResponses(endpoint Endpoint) map[string]any {
	status := endpoint.Status
	if status == 0 {
		status = 200
	}
	statusKey := strconv.Itoa(status)
	responses := map[string]any{
		"default": map[string]any{
			"description": "Error response (VALIDATION_ERROR uses extra: ValidationDetails)",
			"content": map[string]any{
				"application/json": map[string]any{
					"schema": map[string]any{
						"$ref": "#/components/schemas/PyrinError",
					},
				},
			},
		},
	}

	if status == 204 {
		responses[statusKey] = map[string]any{"description": "No Content"}
		return responses
	}

	if endpoint.Raw != "" {
		responses[statusKey] = map[string]any{
			"description": "Raw response",
			"content": map[string]any{
				endpoint.Raw: map[string]any{
					"schema": rawResponseSchema(endpoint.Raw),
				},
			},
		}
		return responses
	}

	if endpoint.Response != "" {
		responses[statusKey] = map[string]any{
			"description": "Successful response",
			"content": map[string]any{
				"application/json": map[string]any{
					"schema": map[string]any{
						"type":     "object",
						"required": []string{"success", "data"},
						"properties": map[string]any{
							"success": map[string]any{
								"type":  "boolean",
								"const": true,
							},
							"data": map[string]any{
								"$ref": "#/components/schemas/" + endpoint.Response,
							},
						},
					},
				},
			},
		}
		return responses
	}

	responses[statusKey] = map[string]any{"description": "Successful response"}
	return responses
}

func validationIssueSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"source": map[string]any{
				"type": "string",
				"enum": []string{"query", "path", "header", "body", "form"},
			},
			"field":   map[string]any{"type": "string"},
			"code":    map[string]any{"type": "string"},
			"message": map[string]any{"type": "string"},
			"params": map[string]any{
				"type":                 "object",
				"additionalProperties": true,
			},
		},
		"required": []string{"source", "field", "code", "message"},
	}
}

func rawResponseSchema(contentType string) map[string]any {
	if strings.HasPrefix(contentType, "text/") ||
		strings.Contains(contentType, "json") ||
		strings.Contains(contentType, "xml") {
		return map[string]any{"type": "string"}
	}
	return map[string]any{
		"type":   "string",
		"format": "binary",
	}
}

func openAPISecurityScheme(name string) map[string]any {
	if strings.Contains(strings.ToLower(name), "bearer") {
		return map[string]any{
			"type":   "http",
			"scheme": "bearer",
		}
	}
	return map[string]any{
		"type": "apiKey",
		"in":   "header",
		"name": name,
	}
}
