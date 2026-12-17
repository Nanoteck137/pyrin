package spark

import (
	"net/http"
	"strings"

	"github.com/nanoteck137/pyrin"
)

var _ pyrin.Router = (*Router)(nil)

type Router struct {
	Routes []Route
}

func (r *Router) AddRoute(route Route) {
	r.Routes = append(r.Routes, route)
}

func (r *Router) Group(
	prefix string,
	middlewares ...pyrin.MiddlewareFunc,
) pyrin.Group {
	return NewRouteGroup(r, prefix)
}

type Route interface {
	routeType()
}

type ApiRoute struct {
	Name         string
	Path         string
	Method       string
	ErrorTypes   []pyrin.ErrorType
	QueryType    any
	ParamsType   any
	HeadersType  any
	ResponseType any
	BodyType     any
	Tags         []string
	Security     []string
	Status       int
	Raw          string
}

func (r ApiRoute) routeType() {}

type FormApiRoute struct {
	Name         string
	Path         string
	Method       string
	ErrorTypes   []pyrin.ErrorType
	QueryType    any
	ParamsType   any
	HeadersType  any
	ResponseType any
	Spec         pyrin.FormSpec
	Tags         []string
	Security     []string
	Status       int
	Raw          string
}

func (r FormApiRoute) routeType() {}

type NormalRoute struct {
	Name        string
	Path        string
	Method      string
	QueryType   any
	ParamsType  any
	HeadersType any
	ErrorTypes  []pyrin.ErrorType
	Tags        []string
	Security    []string
	Status      int
	Raw         string
	SkipClient  bool
}

func (r NormalRoute) routeType() {}

type SSERoute struct {
	Name        string
	Path        string
	Method      string
	QueryType   any
	ParamsType  any
	HeadersType any
	ErrorTypes  []pyrin.ErrorType
	Tags        []string
	Security    []string
	SkipClient  bool
}

func (r SSERoute) routeType() {}

type RouteGroup struct {
	Router   *Router
	Prefix   string
	Metadata pyrin.GroupMetadata
}

func joinPaths(prefix, path string) string {
	return strings.TrimRight(prefix, "/") + "/" + strings.TrimLeft(path, "/")
}

func NewRouteGroup(router *Router, prefix string) *RouteGroup {
	return &RouteGroup{
		Router: router,
		Prefix: prefix,
	}
}

func (r *RouteGroup) Group(
	prefix string,
	middlewares ...pyrin.MiddlewareFunc,
) pyrin.Group {
	return &RouteGroup{
		Router:   r.Router,
		Prefix:   joinPaths(r.Prefix, prefix),
		Metadata: cloneGroupMetadata(r.Metadata),
	}
}

func (r *RouteGroup) WithMetadata(
	metadata pyrin.GroupMetadata,
) pyrin.Group {
	return &RouteGroup{
		Router: r.Router,
		Prefix: r.Prefix,
		Metadata: pyrin.GroupMetadata{
			Tags:     mergeStrings(r.Metadata.Tags, metadata.Tags),
			Security: mergeStrings(r.Metadata.Security, metadata.Security),
		},
	}
}

func (r *RouteGroup) Register(handlers ...pyrin.Handler) {
	for _, h := range handlers {
		switch h := h.(type) {
		case pyrin.ApiHandler:
			r.Router.AddRoute(ApiRoute{
				Name:         h.Name,
				Path:         joinPaths(r.Prefix, h.Path),
				Method:       h.Method,
				ErrorTypes:   h.Errors,
				QueryType:    h.QueryType,
				ParamsType:   h.ParamsType,
				HeadersType:  h.HeadersType,
				ResponseType: h.ResponseType,
				BodyType:     h.BodyType,
				Tags:         mergeStrings(r.Metadata.Tags, h.Tags),
				Security:     mergeStrings(r.Metadata.Security, h.Security),
				Status:       h.Status,
				Raw:          h.Raw,
			})
		case pyrin.FormApiHandler:
			r.Router.AddRoute(FormApiRoute{
				Name:         h.Name,
				Path:         joinPaths(r.Prefix, h.Path),
				Method:       h.Method,
				ErrorTypes:   h.Errors,
				QueryType:    h.QueryType,
				ParamsType:   h.ParamsType,
				HeadersType:  h.HeadersType,
				ResponseType: h.ResponseType,
				Spec:         h.Spec,
				Tags:         mergeStrings(r.Metadata.Tags, h.Tags),
				Security:     mergeStrings(r.Metadata.Security, h.Security),
				Status:       h.Status,
				Raw:          h.Raw,
			})
		case pyrin.NormalHandler:
			r.Router.AddRoute(NormalRoute{
				Name:        h.Name,
				Path:        joinPaths(r.Prefix, h.Path),
				Method:      h.Method,
				QueryType:   h.QueryType,
				ParamsType:  h.ParamsType,
				HeadersType: h.HeadersType,
				ErrorTypes:  h.Errors,
				Tags:        mergeStrings(r.Metadata.Tags, h.Tags),
				Security:    mergeStrings(r.Metadata.Security, h.Security),
				Status:      h.Status,
				Raw:         h.Raw,
				SkipClient:  h.SkipClient,
			})
		case pyrin.SSEHandler:
			method := h.Method
			if method == "" {
				method = http.MethodGet
			}
			r.Router.AddRoute(SSERoute{
				Name:        h.Name,
				Path:        joinPaths(r.Prefix, h.Path),
				Method:      method,
				QueryType:   h.QueryType,
				ParamsType:  h.ParamsType,
				HeadersType: h.HeadersType,
				ErrorTypes:  h.Errors,
				Tags:        mergeStrings(r.Metadata.Tags, h.Tags),
				Security:    mergeStrings(r.Metadata.Security, h.Security),
				SkipClient:  h.SkipClient,
			})
		}
	}
}

func cloneGroupMetadata(metadata pyrin.GroupMetadata) pyrin.GroupMetadata {
	return pyrin.GroupMetadata{
		Tags:     append([]string(nil), metadata.Tags...),
		Security: append([]string(nil), metadata.Security...),
	}
}

func mergeStrings(groups ...[]string) []string {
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
