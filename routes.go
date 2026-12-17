package pyrin

import (
	"strings"
	"sync"
)

type RouteKind string

const (
	RouteKindApi    RouteKind = "api"
	RouteKindForm   RouteKind = "form"
	RouteKindNormal RouteKind = "normal"
	RouteKindSSE    RouteKind = "sse"
)

// RouteInfo describes a registered HTTP route for runtime introspection.
type RouteInfo struct {
	Name     string
	Method   string
	Path     string
	Kind     RouteKind
	Tags     []string
	Security []string
	Status   int
	Raw      string
	Errors   []ErrorType
}

type routeRegistry struct {
	mu     sync.RWMutex
	routes []RouteInfo
}

func (r *routeRegistry) add(route RouteInfo) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.routes = append(r.routes, cloneRouteInfo(route))
}

func (r *routeRegistry) list() []RouteInfo {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	res := make([]RouteInfo, len(r.routes))
	for i, route := range r.routes {
		res[i] = cloneRouteInfo(route)
	}
	return res
}

func cloneRouteInfo(route RouteInfo) RouteInfo {
	route.Tags = append([]string(nil), route.Tags...)
	route.Security = append([]string(nil), route.Security...)
	route.Errors = append([]ErrorType(nil), route.Errors...)
	return route
}

func joinRoutePaths(prefix, path string) string {
	prefix = strings.TrimRight(prefix, "/")
	path = "/" + strings.TrimLeft(path, "/")
	return prefix + path
}

func mergeStringSlices(groups ...[]string) []string {
	var res []string
	seen := make(map[string]struct{})
	for _, values := range groups {
		for _, value := range values {
			if value == "" {
				continue
			}
			if _, exists := seen[value]; exists {
				continue
			}
			seen[value] = struct{}{}
			res = append(res, value)
		}
	}
	return res
}

func mergeGroupMetadata(a, b GroupMetadata) GroupMetadata {
	return GroupMetadata{
		Tags:     mergeStringSlices(a.Tags, b.Tags),
		Security: mergeStringSlices(a.Security, b.Security),
	}
}
