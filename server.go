package pyrin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
)

type serverGroup struct {
	router        chi.Router
	errorHandler  func(err error, w http.ResponseWriter, r *http.Request)
	errorCallback ErrorCallback
	registry      *routeRegistry
	prefix        string
	metadata      GroupMetadata
}

func (g *serverGroup) Register(handlers ...Handler) {
	for _, h := range handlers {
		switch h := h.(type) {
		case ApiHandler:
			handlerFn := func(w http.ResponseWriter, r *http.Request) {
				ctx := &wrapperContext{
					w: w,
					r: r,
				}

				if h.BodyType != nil {
					err := ctx.checkContentType(jsonMimeType)
					if err != nil {
						g.errorHandler(err, w, r)
						return
					}
				}

				data, err := h.HandlerFunc(ctx)
				if err != nil {
					g.errorHandler(err, w, r)
					return
				}

				defaultStatus := h.Status
				if defaultStatus == 0 {
					defaultStatus = http.StatusOK
				}
				writeAPIResult(w, defaultStatus, data)
			}

			g.router.Method(
				h.Method,
				convertPath(h.Path),
				applyMiddlewares(http.HandlerFunc(handlerFn), h.Middlewares),
			)
			g.registry.add(RouteInfo{
				Name:     h.Name,
				Method:   h.Method,
				Path:     joinRoutePaths(g.prefix, h.Path),
				Kind:     RouteKindApi,
				Tags:     mergeStringSlices(g.metadata.Tags, h.Tags),
				Security: mergeStringSlices(g.metadata.Security, h.Security),
				Status:   h.Status,
				Raw:      h.Raw,
				Errors:   append([]ErrorType(nil), h.Errors...),
			})

		case FormApiHandler:
			handlerFn := func(w http.ResponseWriter, r *http.Request) {
				ctx := &wrapperContext{
					w:        w,
					r:        r,
					formSpec: &h.Spec,
				}

				err := ctx.checkContentType(multipartFormMimeType)
				if err != nil {
					g.errorHandler(err, w, r)
					return
				}

				err = r.ParseMultipartForm(defaultMemory)
				if err != nil {
					g.errorHandler(err, w, r)
					return
				}

				err = validateForm(ctx.formSpec, r.MultipartForm)
				if err != nil {
					g.errorHandler(err, w, r)
					return
				}

				data, err := h.HandlerFunc(ctx)
				if err != nil {
					g.errorHandler(err, w, r)
					return
				}

				defaultStatus := h.Status
				if defaultStatus == 0 {
					defaultStatus = http.StatusOK
				}
				writeAPIResult(w, defaultStatus, data)
			}

			g.router.Method(
				h.Method,
				convertPath(h.Path),
				applyMiddlewares(http.HandlerFunc(handlerFn), h.Middlewares),
			)
			g.registry.add(RouteInfo{
				Name:     h.Name,
				Method:   h.Method,
				Path:     joinRoutePaths(g.prefix, h.Path),
				Kind:     RouteKindForm,
				Tags:     mergeStringSlices(g.metadata.Tags, h.Tags),
				Security: mergeStringSlices(g.metadata.Security, h.Security),
				Status:   h.Status,
				Raw:      h.Raw,
				Errors:   append([]ErrorType(nil), h.Errors...),
			})

		case NormalHandler:
			handlerFn := func(w http.ResponseWriter, r *http.Request) {
				ctx := &wrapperContext{
					w: w,
					r: r,
				}

				err := h.HandlerFunc(ctx)
				if err != nil {
					g.errorHandler(err, w, r)
					return
				}
			}

			g.router.Method(
				h.Method,
				convertPath(h.Path),
				applyMiddlewares(http.HandlerFunc(handlerFn), h.Middlewares),
			)
			g.registry.add(RouteInfo{
				Name:     h.Name,
				Method:   h.Method,
				Path:     joinRoutePaths(g.prefix, h.Path),
				Kind:     RouteKindNormal,
				Tags:     mergeStringSlices(g.metadata.Tags, h.Tags),
				Security: mergeStringSlices(g.metadata.Security, h.Security),
				Status:   h.Status,
				Raw:      h.Raw,
			})

		case SSEHandler:
			method := h.Method
			if method == "" {
				method = http.MethodGet
			}
			handlerFn := func(w http.ResponseWriter, r *http.Request) {
				ctx := &wrapperContext{
					w: w,
					r: r,
				}

				stream, err := NewSSEStream(ctx)
				if err != nil {
					g.errorHandler(err, w, r)
					return
				}

				err = h.HandlerFunc(ctx, stream)
				if err != nil {
					if stream.Started() {
						if g.errorCallback != nil {
							g.errorCallback(err)
						}
						return
					}
					g.errorHandler(err, w, r)
				}
			}

			g.router.Method(
				method,
				convertPath(h.Path),
				applyMiddlewares(http.HandlerFunc(handlerFn), h.Middlewares),
			)
			g.registry.add(RouteInfo{
				Name:     h.Name,
				Method:   method,
				Path:     joinRoutePaths(g.prefix, h.Path),
				Kind:     RouteKindSSE,
				Tags:     mergeStringSlices(g.metadata.Tags, h.Tags),
				Security: mergeStringSlices(g.metadata.Security, h.Security),
				Raw:      "text/event-stream",
				Errors:   append([]ErrorType(nil), h.Errors...),
			})
		}
	}
}

func applyMiddlewares(
	handler http.Handler,
	middlewares []MiddlewareFunc,
) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}
	return handler
}

type Server struct {
	mux           *chi.Mux
	errorHandler  func(err error, w http.ResponseWriter, r *http.Request)
	errorCallback ErrorCallback
	registry      *routeRegistry
}

type ErrorCallback func(err error)

func errorHandler(err error, w http.ResponseWriter, r *http.Request, errorCallback ErrorCallback) {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		if errorCallback != nil {
			errorCallback(err)
		}

		writeJSON(w, apiErr.Code, ErrorResponse(*apiErr))
		return
	}

	var noContentErr *NoContentError
	if errors.As(err, &noContentErr) {
		w.WriteHeader(noContentErr.Code)
		return
	}

	if errorCallback != nil {
		errorCallback(err)
	}
	writeJSON(w, http.StatusInternalServerError, ErrorResponse(Error{
		Code:    http.StatusInternalServerError,
		Type:    ErrTypeUnknownError,
		Message: "Internal Server Error",
	}))
}

type ServerConfig struct {
	RegisterHandlers func(router Router)
	ErrorCallback    ErrorCallback
	Middlewares      []MiddlewareFunc
}

func NewServer(config *ServerConfig) *Server {
	mux := chi.NewMux()

	errHandler := func(err error, w http.ResponseWriter, r *http.Request) {
		errorHandler(err, w, r, config.ErrorCallback)
	}

	mux.NotFound(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		errHandler(RouteNotFound(), w, r)
	}))

	for _, m := range config.Middlewares {
		mux.Use(m)
	}

	server := &Server{
		mux:           mux,
		errorHandler:  errHandler,
		errorCallback: config.ErrorCallback,
		registry:      &routeRegistry{},
	}
	if config.RegisterHandlers != nil {
		config.RegisterHandlers(server)
	}

	return server
}

func (s *Server) Start(addr string) error {
	return http.ListenAndServe(addr, s.mux)
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// Routes returns a snapshot of all registered route metadata.
func (s *Server) Routes() []RouteInfo {
	return s.registry.list()
}

func (s *Server) Group(
	prefix string,
	middlewares ...MiddlewareFunc,
) Group {
	sub := chi.NewRouter()

	for _, middleware := range middlewares {
		sub.Use(middleware)
	}

	s.mux.Mount(prefix, sub)

	return &serverGroup{
		router:        sub,
		errorHandler:  s.errorHandler,
		errorCallback: s.errorCallback,
		registry:      s.registry,
		prefix:        prefix,
	}
}

func (g *serverGroup) Group(
	prefix string,
	middlewares ...MiddlewareFunc,
) Group {
	sub := chi.NewRouter()

	for _, middleware := range middlewares {
		sub.Use(middleware)
	}

	g.router.Mount(prefix, sub)

	return &serverGroup{
		router:        sub,
		errorHandler:  g.errorHandler,
		errorCallback: g.errorCallback,
		registry:      g.registry,
		prefix:        joinRoutePaths(g.prefix, prefix),
		metadata: GroupMetadata{
			Tags:     append([]string(nil), g.metadata.Tags...),
			Security: append([]string(nil), g.metadata.Security...),
		},
	}
}

func (g *serverGroup) WithMetadata(metadata GroupMetadata) Group {
	return &serverGroup{
		router:        g.router,
		errorHandler:  g.errorHandler,
		errorCallback: g.errorCallback,
		registry:      g.registry,
		prefix:        g.prefix,
		metadata:      mergeGroupMetadata(g.metadata, metadata),
	}
}

func validateForm(spec *FormSpec, form *multipart.Form) error {
	var issues []ValidationIssue

	if spec.BodyType != nil {
		data, exists := form.Value[spec.bodyField()]
		if !exists || len(data) < 1 {
			issues = append(issues, ValidationIssue{
				Source:  ValidationSourceForm,
				Field:   spec.bodyField(),
				Code:    "required",
				Message: "is required",
			})
		}
	}

	fields := make([]string, 0, len(spec.Files))
	for field := range spec.Files {
		fields = append(fields, field)
	}
	sort.Strings(fields)

	for _, field := range fields {
		fileSpec := spec.Files[field]
		files := form.File[field]
		if len(files) < fileSpec.NumExpected {
			issues = append(issues, ValidationIssue{
				Source: ValidationSourceForm,
				Field:  field,
				Code:   "min_count",
				Message: fmt.Sprintf(
					"expected %d or more files, got %d",
					fileSpec.NumExpected,
					len(files),
				),
				Params: map[string]any{
					"min":    fileSpec.NumExpected,
					"actual": len(files),
				},
			})
			continue
		}
		if fileSpec.MaxCount > 0 && len(files) > fileSpec.MaxCount {
			issues = append(issues, ValidationIssue{
				Source: ValidationSourceForm,
				Field:  field,
				Code:   "max_count",
				Message: fmt.Sprintf(
					"expected at most %d files, got %d",
					fileSpec.MaxCount,
					len(files),
				),
				Params: map[string]any{
					"max":    fileSpec.MaxCount,
					"actual": len(files),
				},
			})
			continue
		}
		if fileSpec.MaxSize > 0 {
			for _, file := range files {
				if file.Size > fileSpec.MaxSize {
					issues = append(issues, ValidationIssue{
						Source: ValidationSourceForm,
						Field:  field,
						Code:   "max_size",
						Message: fmt.Sprintf(
							"file exceeds maximum size of %d bytes",
							fileSpec.MaxSize,
						),
						Params: map[string]any{
							"max":    fileSpec.MaxSize,
							"actual": file.Size,
						},
					})
					break
				}
			}
		}
	}

	if len(issues) > 0 {
		return ValidationError(issues...)
	}

	return nil
}

func convertPath(path string) string {
	var b strings.Builder
	b.Grow(len(path) + 8)

	i := 0
	for i < len(path) {
		if path[i] == ':' {
			b.WriteByte('{')
			i++
			for i < len(path) && path[i] != '/' {
				b.WriteByte(path[i])
				i++
			}
			b.WriteByte('}')
		} else {
			b.WriteByte(path[i])
			i++
		}
	}

	return b.String()
}

func writeJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(data)
}

type hookedResponseWriter struct {
	http.ResponseWriter
	got404 bool
}

func (hrw *hookedResponseWriter) WriteHeader(status int) {
	if status == http.StatusNotFound {
		hrw.got404 = true
	} else {
		hrw.ResponseWriter.WriteHeader(status)
	}
}

func (hrw *hookedResponseWriter) Write(p []byte) (int, error) {
	if hrw.got404 {
		return len(p), nil
	}

	return hrw.ResponseWriter.Write(p)
}

func SpaHandler(root fs.FS, indexFilename string) Handler {
	return NormalHandler{
		Method: http.MethodGet,
		Path:   "/*",
		HandlerFunc: func(c Context) error {
			fs := http.FileServer(http.FS(root))

			hookedWriter := &hookedResponseWriter{ResponseWriter: c.Response()}
			fs.ServeHTTP(hookedWriter, c.Request())

			if hookedWriter.got404 {
				accept := c.Request().Header.Get("Accept")
				if !strings.Contains(accept, "text/html") {
					c.Response().WriteHeader(http.StatusNotFound)
					fmt.Fprint(c.Response(), "404 not found")
				} else {
					c.Response().Header().Set("Content-Type", "text/html; charset=utf-8")
					ServeFile(c, root, indexFilename)
				}
			}

			return nil
		},
	}
}

func ServeFile(c Context, filesystem fs.FS, file string) error {
	f, err := filesystem.Open(file)
	if err != nil {
		return NoContentNotFound()
	}
	defer f.Close()

	fi, _ := f.Stat()

	ff, ok := f.(io.ReadSeeker)
	if !ok {
		return errors.New("file does not implement io.ReadSeeker")
	}

	http.ServeContent(c.Response(), c.Request(), fi.Name(), fi.ModTime(), ff)

	return nil
}
