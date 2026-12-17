package spark

import (
	"fmt"
	"strings"
)

func routeDetails(route Route) (EndpointType, string, string, string, error) {
	switch route := route.(type) {
	case ApiRoute:
		return EndpointTypeApi, route.Name, route.Method, route.Path, nil
	case FormApiRoute:
		return EndpointTypeForm, route.Name, route.Method, route.Path, nil
	case NormalRoute:
		return EndpointTypeNormal, route.Name, route.Method, route.Path, nil
	case SSERoute:
		return EndpointTypeSSE, route.Name, route.Method, route.Path, nil
	default:
		return "", "", "", "", fmt.Errorf("unimplemented route type: %T", route)
	}
}

func normalizeEndpointPath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ":") || (strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}")) {
			parts[i] = ":"
		}
	}
	return strings.Join(parts, "/")
}

func endpointPathParams(path string) []string {
	var names []string
	for _, part := range strings.Split(path, "/") {
		if strings.HasPrefix(part, ":") {
			name := strings.TrimPrefix(part, ":")
			if name != "" {
				names = append(names, name)
			}
			continue
		}
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			name := strings.TrimSuffix(strings.TrimPrefix(part, "{"), "}")
			if name != "" {
				names = append(names, name)
			}
		}
	}
	return names
}

func validateRouteMetadata(router *Router) error {
	seenNames := make(map[string]struct{})
	seenRoutes := make(map[string]string)

	for _, route := range router.Routes {
		kind, name, method, path, err := routeDetails(route)
		if err != nil {
			return err
		}
		if name == "" {
			return fmt.Errorf(
				"%s endpoint %s %s has an empty name",
				kind, method, path,
			)
		}
		if method == "" {
			return fmt.Errorf("endpoint %s has an empty method", name)
		}
		if path == "" || !strings.HasPrefix(path, "/") {
			return fmt.Errorf(
				"endpoint %s has an invalid path %q",
				name, path,
			)
		}
		if _, exists := seenNames[name]; exists {
			return fmt.Errorf("duplicate endpoint name: %s", name)
		}
		seenNames[name] = struct{}{}

		routeKey := strings.ToUpper(method) + " " + normalizeEndpointPath(path)
		if existing, exists := seenRoutes[routeKey]; exists {
			return fmt.Errorf(
				"duplicate endpoint route %s %s: %s and %s",
				method, path, existing, name,
			)
		}
		seenRoutes[routeKey] = name
	}

	return nil
}

// Validate checks endpoint metadata consistency in the API spec.
func (s *APISpec) Validate() error {
	seenNames := make(map[string]struct{})
	seenRoutes := make(map[string]string)

	for _, endpoint := range s.Endpoints {
		if endpoint.Name == "" {
			return fmt.Errorf(
				"%s endpoint %s %s has an empty name",
				endpoint.Type, endpoint.Method, endpoint.Path,
			)
		}
		if endpoint.Method == "" {
			return fmt.Errorf(
				"endpoint %s has an empty method", endpoint.Name,
			)
		}
		if endpoint.Path == "" || !strings.HasPrefix(endpoint.Path, "/") {
			return fmt.Errorf(
				"endpoint %s has an invalid path %q",
				endpoint.Name, endpoint.Path,
			)
		}
		if _, exists := seenNames[endpoint.Name]; exists {
			return fmt.Errorf("duplicate endpoint name: %s", endpoint.Name)
		}
		seenNames[endpoint.Name] = struct{}{}

		routeKey := strings.ToUpper(endpoint.Method) + " " +
			normalizeEndpointPath(endpoint.Path)
		if existing, exists := seenRoutes[routeKey]; exists {
			return fmt.Errorf(
				"duplicate endpoint route %s %s: %s and %s",
				endpoint.Method, endpoint.Path,
				existing, endpoint.Name,
			)
		}
		seenRoutes[routeKey] = endpoint.Name

		if endpoint.Params != "" {
			structType, ok := s.FindStruct(endpoint.Params)
			if !ok {
				return fmt.Errorf(
					"endpoint %s references missing params type %s",
					endpoint.Name, endpoint.Params,
				)
			}
			fields := make(map[string]struct{})
			for _, field := range structType.Fields {
				if name := TagName(field.Path); name != "" {
					fields[name] = struct{}{}
				}
				fields[field.Name] = struct{}{}
			}
			for _, param := range endpointPathParams(endpoint.Path) {
				if _, ok := fields[param]; !ok {
					return fmt.Errorf(
						"endpoint %s path parameter %q missing from %s",
						endpoint.Name, param, endpoint.Params,
					)
				}
			}
		}
	}

	return nil
}
