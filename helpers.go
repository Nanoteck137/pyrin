package pyrin

import "net/http"

// ApiOption configures an ApiHandler created with the registration helpers.
type ApiOption func(*ApiHandler)

// Option groups route options so they can be declared before the handler.
func Option(options ...ApiOption) []ApiOption {
	return append([]ApiOption(nil), options...)
}

// WithResponseType sets the handler's response type.
func WithResponseType(responseType any) ApiOption {
	return func(h *ApiHandler) {
		h.ResponseType = responseType
	}
}

// WithBodyType sets the handler's request body type.
func WithBodyType(bodyType any) ApiOption {
	return func(h *ApiHandler) {
		h.BodyType = bodyType
	}
}

// WithQueryType sets the handler's query parameter type.
func WithQueryType(queryType any) ApiOption {
	return func(h *ApiHandler) {
		h.QueryType = queryType
	}
}

// WithParamsType sets the handler's path parameter type.
func WithParamsType(paramsType any) ApiOption {
	return func(h *ApiHandler) {
		h.ParamsType = paramsType
	}
}

// WithHeadersType sets the handler's request header type.
func WithHeadersType(headersType any) ApiOption {
	return func(h *ApiHandler) {
		h.HeadersType = headersType
	}
}

// WithErrors sets the handler's declared error types.
func WithErrors(errorTypes ...ErrorType) ApiOption {
	return func(h *ApiHandler) {
		h.Errors = append([]ErrorType(nil), errorTypes...)
	}
}

// WithTags sets the handler's spec tags.
func WithTags(tags ...string) ApiOption {
	return func(h *ApiHandler) {
		h.Tags = append([]string(nil), tags...)
	}
}

// WithSecurity sets the handler's security schemes in the spec.
func WithSecurity(security ...string) ApiOption {
	return func(h *ApiHandler) {
		h.Security = append([]string(nil), security...)
	}
}

// WithStatus sets the handler's declared success status code.
func WithStatus(status int) ApiOption {
	return func(h *ApiHandler) {
		h.Status = status
	}
}

// WithRaw sets the handler's declared raw response description/content type.
func WithRaw(raw string) ApiOption {
	return func(h *ApiHandler) {
		h.Raw = raw
	}
}

// WithMiddlewares adds middlewares to the handler.
func WithMiddlewares(middlewares ...MiddlewareFunc) ApiOption {
	return func(h *ApiHandler) {
		h.Middlewares = append(h.Middlewares, middlewares...)
	}
}

func newApiHandler(
	method string,
	name string,
	path string,
	options []ApiOption,
	handler ApiHandlerFunc,
) ApiHandler {
	h := ApiHandler{
		Name:        name,
		Method:      method,
		Path:        path,
		HandlerFunc: handler,
	}
	for _, option := range options {
		if option != nil {
			option(&h)
		}
	}
	return h
}

// Get creates a GET ApiHandler.
func Get(
	name string,
	path string,
	options []ApiOption,
	handler ApiHandlerFunc,
) ApiHandler {
	return newApiHandler(http.MethodGet, name, path, options, handler)
}

// Post creates a POST ApiHandler.
func Post(
	name string,
	path string,
	options []ApiOption,
	handler ApiHandlerFunc,
) ApiHandler {
	return newApiHandler(http.MethodPost, name, path, options, handler)
}

// Put creates a PUT ApiHandler.
func Put(
	name string,
	path string,
	options []ApiOption,
	handler ApiHandlerFunc,
) ApiHandler {
	return newApiHandler(http.MethodPut, name, path, options, handler)
}

// Patch creates a PATCH ApiHandler.
func Patch(
	name string,
	path string,
	options []ApiOption,
	handler ApiHandlerFunc,
) ApiHandler {
	return newApiHandler(http.MethodPatch, name, path, options, handler)
}

// Delete creates a DELETE ApiHandler.
func Delete(
	name string,
	path string,
	options []ApiOption,
	handler ApiHandlerFunc,
) ApiHandler {
	return newApiHandler(http.MethodDelete, name, path, options, handler)
}
