package pyrin

import "net/http"

const formBodyKey = "body"

const jsonMimeType = "application/json"
const multipartFormMimeType = "multipart/form-data"

const defaultMemory = 32 << 20

type Context interface {
	Request() *http.Request
	Response() http.ResponseWriter
	Param(name string) string
}

type Transformable interface {
	Transform()
}

type Handler interface {
	handlerType()
}

type MiddlewareFunc func(http.Handler) http.Handler

type ApiHandlerFunc func(c Context) (any, error)

type ApiHandler struct {
	Name         string
	Method       string
	Path         string
	QueryType    any
	ParamsType   any
	HeadersType  any
	ResponseType any
	BodyType     any
	Errors       []ErrorType
	Tags         []string
	Security     []string
	Status       int
	Raw          string
	Middlewares  []MiddlewareFunc
	HandlerFunc  ApiHandlerFunc
}

func (h ApiHandler) handlerType() {}

type FormFileSpec struct {
	NumExpected int
	MaxCount    int
	MaxSize     int64
}

type FormSpec struct {
	BodyType   any
	FieldsType any
	Files      map[string]FormFileSpec
	BodyField  string
}

func (s *FormSpec) bodyField() string {
	if s != nil && s.BodyField != "" {
		return s.BodyField
	}
	return formBodyKey
}

type FormApiHandler struct {
	Name         string
	Method       string
	Path         string
	QueryType    any
	ParamsType   any
	HeadersType  any
	ResponseType any
	Spec         FormSpec
	Errors       []ErrorType
	Tags         []string
	Security     []string
	Status       int
	Raw          string
	Middlewares  []MiddlewareFunc
	HandlerFunc  ApiHandlerFunc
}

func (h FormApiHandler) handlerType() {}

type NormalHandlerFunc func(c Context) error

type NormalHandler struct {
	Name        string
	Method      string
	Path        string
	QueryType   any
	ParamsType  any
	HeadersType any
	Tags        []string
	Security    []string
	Status      int
	Raw         string
	SkipClient  bool
	Errors      []ErrorType
	Middlewares []MiddlewareFunc
	HandlerFunc NormalHandlerFunc
}

func (h NormalHandler) handlerType() {}

type SSEHandlerFunc func(c Context, stream *SSEStream) error

type SSEHandler struct {
	Name        string
	Method      string
	Path        string
	QueryType   any
	ParamsType  any
	HeadersType any
	Tags        []string
	Security    []string
	SkipClient  bool
	Errors      []ErrorType
	Middlewares []MiddlewareFunc
	HandlerFunc SSEHandlerFunc
}

func (h SSEHandler) handlerType() {}

type GroupMetadata struct {
	Tags     []string
	Security []string
}

type Router interface {
	Group(prefix string, middlewares ...MiddlewareFunc) Group
}

type Group interface {
	Register(handlers ...Handler)
	Group(prefix string, middlewares ...MiddlewareFunc) Group
	WithMetadata(metadata GroupMetadata) Group
}
