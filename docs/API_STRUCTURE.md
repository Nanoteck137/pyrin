# Pyrin API structure improvements

Status: design + phased implementation. This document tracks structural
improvements to pyrin identified while auditing the Watchbook API
(`watchbook/docs/API_ENDPOINTS.md`).

The goal is to make API contracts declarative in pyrin instead of being rebuilt
in every consuming project: request binding, query/path/header schemas, auth
metadata, response semantics, typed errors, and generated clients should all
come from the same handler definition.

## Current limitations

Today a handler mainly declares `Method`, `Path`, `BodyType`, `ResponseType`
and a `HandlerFunc`. Everything else is manual:

- `Body[T](c)` handles JSON bodies, but path/query/header binding is manual
  (`c.Param`, `URL.Query().Get`, `strconv`/`strconv.Parse...`).
- Query params, path param types, headers, form constraints, auth/security
  requirements, response status codes and per-route errors are missing from
  `spark.APISpec`.
- `ApiHandler.Errors` exists but is not emitted into the generated spec.
- `ApiHandler` always responds with `200` plus the JSON success envelope;
  custom statuses, headers, raw responses and streams required
  `NormalHandler`, which dropped out of typed client/spec generation (normal
  handlers now support metadata/codegen and SSE has a dedicated handler).
- Auth and role checks repeat inside every handler
  (`User(app, c, RequireAdmin)` in Watchbook).
- Raw JSON decoding errors from `Body[T]` become `500` instead of a structured
  `400` validation error.
- Form handlers require a JSON blob in a multipart field named `body`, and the
  generated client takes raw `FormData`.
- Cross-route checks (duplicate names/path conflicts, spec completeness) are
  minimal.

## Design principles

1. **Declarative contract** — if the router uses it, the spec should know about
   it, and generated clients should be able to type it.
2. **Backward compatible by default** — new handler fields/helpers are
   additive; existing handlers and generated clients keep working.
3. **No application-specific policy** — pyrin exposes auth/security hooks and
   metadata, but does not know Watchbook roles or business logic.
4. **One binding/validation path** — path, query, header, JSON body and form
   parsing produce the same structured validation errors.
5. **Raw operations stay first-class** — files, streams, SSE and callbacks can
   declare metadata and use typed clients where applicable.

## 1. Typed request binding

Add struct-tag binding helpers beside `Body[T]`:

```go
type GetJobsRequest struct {
    Page    int    `query:"page,default=0"`
    PerPage int    `query:"perPage,default=50"`
    Status  string `query:"status"`
}

type GetMovieRequest struct {
    MovieID string `path:"movieId"`
}

q, err := pyrin.Query[GetJobsRequest](c)
params, err := pyrin.Params[GetMovieRequest](c)
headers, err := pyrin.Headers[RequestHeaders](c)
```

Supported baseline types: `string`, `bool`, signed/unsigned ints, floats,
pointers to scalars (nil when absent), and slices of scalars for repeated query
values. Tags support `name`, `default=...`, and `-` to skip a field. Binding
runs `Transform()` and `Validate()` using the same validation path as
`Body[T]`.

Metadata fields on handlers:

```go
type ApiHandler struct {
    // existing fields...
    QueryType   any
    ParamsType  any
    HeadersType any
}
```

`FormApiHandler` gets the same request metadata. Missing/optional query and
header fields are allowed; validation (`Validate`) decides requiredness.
Binding/validation failures return `VALIDATION_ERROR` with structured
`extra.issues` (`source`, `field`, `code`, `message`, `params`).

Example design:

```go
root.Register(pyrin.ApiHandler{
    Name:        "GetJobs",
    Method:      http.MethodGet,
    Path:        "/system/jobs",
    QueryType:   GetJobsRequest{},
    ResponseType: GetJobsResponse{},
    HandlerFunc: func(c pyrin.Context) (any, error) {
        req, err := pyrin.Query[GetJobsRequest](c)
        if err != nil {
            return nil, err
        }
        // ...
    },
})
```

## 2. Spec and OpenAPI fidelity

Enrich `spark.Endpoint` and `spark.APISpec` with optional metadata:

```go
type Endpoint struct {
    Type    EndpointType `json:"type"`
    Name    string       `json:"name"`
    Method  string       `json:"method"`
    Path    string       `json:"path"`
    Response string      `json:"response,omitempty"`
    Body     string      `json:"body,omitempty"`

    Query   string   `json:"query,omitempty"`
    Params  string   `json:"params,omitempty"`
    Headers string   `json:"headers,omitempty"`
    Errors  []string `json:"errors,omitempty"`
    Tags    []string `json:"tags,omitempty"`

    Security []string `json:"security,omitempty"`
    Status   int      `json:"status,omitempty"`
    Raw      string   `json:"raw,omitempty"`
}
```

`CreateAPISpec` registers `QueryType`/`ParamsType`/`HeadersType` structs into
`structures` just like `BodyType`, resolves their names, and includes declared
`Errors`. Later, add:

- OpenAPI 3.1 export generated from `APISpec` (canonical contract used by
  docs and client generators).
- Optional `Description`, `Deprecated`, form fields/files, and error code
  mapping.

This makes generated clients able to type query/path/header parameters instead
of using `ExtraOptions.Query: Record<string, string>`.

## 3. Groups, tags, security and route validation

Added to `pyrin.Group` / route helpers:

- nested groups: `group.Group("/admin", middlewares...)`
- group metadata: `group.WithMetadata(pyrin.GroupMetadata{Tags: ..., Security: ...})`
- handler metadata fields: `Tags`, `Security`, `Status`, `Raw`
- group middleware inheritance through nesting
- registration helpers: `pyrin.Get`, `Post`, `Put`, `Patch`, `Delete` with
  options collected via `pyrin.Option(...)` before the handler argument:
  ```go
  pyrin.Get(
      "Health",
      "/health",
      pyrin.Option(
          pyrin.WithResponseType(HealthResponse{}),
          pyrin.WithTags("system"),
      ),
      func(c pyrin.Context) (any, error) {
          return HealthResponse{Status: "ok"}, nil
      },
  )
  ```
- options: `WithQueryType`, `WithBodyType`, `WithResponseType`, `WithErrors`,
  `WithTags`, `WithSecurity`, `WithStatus`, `WithRaw`, `WithMiddlewares`

Implemented validation in `CreateAPISpec` / `APISpec.Validate`:

- empty endpoint names (`#38`)
- duplicate endpoint names
- duplicate normalized `method+path` routes
- when `ParamsType` is set, path parameters must exist in that type
- invalid/empty methods and paths

Still planned: stricter required metadata options when desired.

Watchbook can then define `admin := api.Group("/", RequireAdmin)` and use
`WithMetadata(GroupMetadata{Security: []string{"bearer"}})` to expose auth
requirements in the spec instead of repeating role checks in each handler.

Cross-reference existing pyrin issues: #38 (empty names), #40 (duplicate names —
done), #41 (handler validation).

## 4. First-class response handling

API handlers can return explicit response semantics instead of forcing
`NormalHandler`:

```go
return pyrin.Created(resource), nil
return pyrin.NoContent(), nil
return pyrin.RawResponse{
    Status:      http.StatusOK,
    ContentType: "video/mp4",
    Reader:      file,
}, nil
return pyrin.Raw("text/plain", []byte("hello")), nil
return pyrin.Stream("application/octet-stream", reader), nil
```

Implemented behavior:

- `Created` returns HTTP 201 with the standard success envelope.
- `NoContent` returns HTTP 204 with no body.
- `RawResponse`/`Raw`/`Stream` bypass the JSON envelope and support status,
  content type, headers, byte bodies and streaming readers.
- Handler `Status` and `Raw` metadata is emitted in `APISpec.Endpoint`.
- `NormalHandler` remains available for untyped/static routes.

Still planned: typed helpers for `202 Accepted`, redirects and cookies, plus
client generation awareness of raw responses.

## 5. Error model improvements

Implemented:

- `ErrorType.DefaultStatus()` maps built-in error types to HTTP statuses.
- Typed constructors: `BadRequest`, `Unauthorized`, `Forbidden`, `NotFound`,
  `Conflict`, `UnprocessableEntity`, `InternalServerError`, `NewError`,
  `NewErrorf`, and `WrapError`.
- `Error` supports `WithCause`, `WithExtra`, `Unwrap`, and `Cause`; causes are
  preserved for logging/tests but never serialized in error responses.
- `errorHandler` uses `errors.As`, so wrapped `*Error` values still map to the
  correct HTTP status and callback.
- `Body[T]`, `Query[T]`, `Params[T]`, `Headers[T]` and `Form[T]` return
  structured validation issues and preserve parse/validation causes.
- `VALIDATION_ERROR` responses carry `extra.issues: []ValidationIssue` with
  `source` (`query`/`path`/`header`/`body`/`form`), wire field path, stable
  code, message and optional params. Parse errors are sanitized while raw
  errors remain server-side causes.
- Form body/file constraints use the same `VALIDATION_ERROR` issue model.
- `ValidationIssue`/`ValidationDetails` schemas are emitted in OpenAPI.
- Declared endpoint errors (`Errors`/`WithErrors`) are emitted in
  `APISpec.Endpoint.Errors`.

- First-party validation package at `pyrin/validate` replacing the
  `github.com/nanoteck137/validate` fork:
  - same `ValidateStruct`/`Field`/rule syntax
  - structured `Issue`/`Errors` with structural path, display field, code,
    message, params and cause
  - rules return `validate.Error` values with code/message/params/cause
  - scoped `WithTag(...)` field-name selection (defaults to `json`)
  - rules needed by pyrin/Watchbook/Tunebook (`Required`, `Min`, `Max`,
    `Length`/`RuneLength`, `In`/`NotIn`, `Match`, `By`, `When`, `NotNil`,
    `Nil`/`Empty`)

Still planned: context-aware Go requests and request ID/correlation hooks.

Cross-reference existing pyrin issues: #44 (error handling from handlers),
#46 (validation error structures — implemented), #50 (pyrin/validate package).

## 6. Pagination and query conventions

Implemented reusable primitives:

```go
type PageParams struct {
    Page    int `query:"page,default=0"`
    PerPage int `query:"perPage,default=50"`
}

type Page struct {
    Page       int `json:"page"`
    PerPage    int `json:"perPage"`
    TotalItems int `json:"totalItems"`
    TotalPages int `json:"totalPages"`
}
```

`PageParams` has `Offset()` / `Limit()`, and `NewPage(params, totalItems)` builds
`Page`. Consumers can bind `pyrin.Query[pyrin.PageParams](c)` or define their
own filter/sort structs with the same tag system.

## 7. Multipart/form model

Implemented:

- `FormSpec` supports `BodyType`, `FieldsType`, `Files`, and configurable
  `BodyField` (default `"body"`).
- `pyrin.Form[T](c)` binds multipart text fields using `form` tags, with the
  same defaults/validation/causes as other binders.
- `FormFileSpec` supports `NumExpected`, `MaxCount`, and `MaxSize`; server
  validation returns structured `FORM_VALIDATION_ERROR` extras.
- Spec/OpenAPI emit `fields`, `bodyField`, and per-file constraints
  (`minCount`, `maxCount`, `maxSize`).
- Generated Go/TypeScript/Dart form methods accept typed fields/body and files
  and build the multipart body automatically (Go `CreateMultipartBody`,
  TypeScript `FormData`, Dart `FormData`).

Still planned: body size limits beyond file constraints and richer multipart
content-type options.

Cross-reference existing pyrin issue: #47 (generate TypeScript form methods).

## 8. Runtime introspection and testing

Implemented:

- `Server.ServeHTTP`, `Server.Handler()` for `httptest` usage.
- Runtime route metadata through `Server.Routes()` / `RouteInfo` with name,
  method, path, kind, tags, security, status, raw content type and errors.
- Route metadata inherits nested group prefixes, middleware scope and
  group/handler metadata.
- `APISpec.Validate()` and `CreateAPISpec` route validation, plus
  `pyrin validate <spec>`.
- Markdown endpoint inventory from `APISpec.MarkdownInventory()` /
  `SaveMarkdownInventory()` and `pyrin docs <spec>`.

Still planned: context helpers for request-scoped values, reusable test client
helpers, and a CI staleness check that regenerates spec/clients and compares.

Cross-reference existing pyrin issues: #6 (tests), #27 (normal handler
codegen), #22 (SSE — implemented).

## 9. Generated client improvements

Implemented:

- TypeScript: typed query/header params, typed path params, typed form-data
  helper methods using `FormData`, streaming/raw support via base client.
- Go: typed path/query/header params (generated tags + reflection helpers),
  typed multipart helper (`CreateMultipartBody`/`FilePart`), `ApiError.IsType`.
- Dart: typed query/header/path params, typed form-data helper using Dio
  `FormData`/`MultipartFile`, `ApiError.isType`.
- Normal/raw handlers: generated client methods accept typed path/query/header
  params and return raw streaming responses:
  - Go: `*RawResponse` via `RequestRaw` (streaming body, headers/content type,
    standard JSON error envelope decoding on non-2xx)
  - TypeScript: native `Response` via `requestRaw`
  - Dart: `RawResponse` via `requestRaw` using Dio `ResponseType.stream`
  - `NormalHandler.SkipClient` omits handlers from generated methods/URLs
- `APISpec.OpenAPI`/`SaveOpenAPI` and `pyrin openapi` command; `cmd/test`
  writes `openapi.json` and `API_ENDPOINTS.md` alongside `pyrin.json`.
- SSE handlers generate typed streaming client helpers:
  - Go: `SSEStream` / `SSEEvent` via `RequestSSE` with `Next()` and `Close()`
  - TypeScript: `SSEStream` async iterable via `requestSSE`, `ApiError`
  - Dart: `SSEStream` event stream via `requestSSE`
  - `SSEHandler.SkipClient` omits handlers from generated methods/URLs
- Validation error structures are generated in all client base templates:
  - Go: `ValidationIssue`, `ValidationDetails`, `ValidationSource`,
    `ApiError.IsValidationError()` / `ValidationIssues()`
  - TypeScript: zod schemas/types, `validationIssuesFromError`,
    `ApiError.isValidationError` / `validationIssues()`
  - Dart: `ValidationIssue`, `ValidationDetails`,
    `ApiError.isValidationError` / `validationIssues`

Still planned: context-aware Go requests and per-endpoint typed error unions.

## 10. Server-sent events

Implemented:

- `pyrin.SSEHandler` (defaults to `GET`, supports `QueryType`/`ParamsType`/
  `HeadersType`, errors, tags, security and `SkipClient`).
- `pyrin.SSEStream` with `Send`, `SendJSON`, `Comment`, `LastEventID` and
  `Started`; flushes after every event/comment and sets `text/event-stream`,
  `no-cache`, `keep-alive` and `X-Accel-Buffering: no` headers.
- Errors before the first event use the normal JSON error response; errors
  after streaming starts are passed to `ErrorCallback` without corrupting the
  event stream.
- Spec/schema/OpenAPI endpoint type `sse` with `text/event-stream` response.
- Generated Go/TypeScript/Dart clients parse SSE events (id, event,
  multi-line data, retry, comments, CRLF/LF and chunk boundaries) and decode
  non-2xx JSON error envelopes.

## Phased implementation plan

### Phase 1 — Request binding and spec metadata (implemented)
- [x] Add `Query`, `Params`, `Headers` binding helpers with reflection/tag
      parsing, defaults, slices/pointers, `Transform`/`Validate`.
- [x] Add `QueryType`, `ParamsType`, `HeadersType` fields to handlers/routes.
- [x] Emit query/params/headers/errors metadata in `APISpec`/`Endpoint`.
- [x] Wrap JSON decode errors into structured validation errors.
- [x] Validate duplicate endpoint names in `CreateAPISpec`.
- [x] Add unit tests for binding, metadata extraction, error mapping.

The `cmd/test` fixture app was also split into focused files
(`main.go`, `routes.go`, `types.go`, `generate.go`) and demonstrates typed
query/path/header/body/form binding and client generation (`-generate`,
`-generate-only`).

### Phase 2 — Groups, security metadata, response helper (implemented)
- [x] Nested groups, tags/security metadata, registration helpers.
- [x] `Created`/`NoContent`/`RawResponse` response model + spec metadata.
- [x] Middleware/auth metadata support via group metadata, handler metadata,
      and `WithMiddlewares`.

### Phase 3 — Error model cleanup (implemented core)
- [x] Error type default status map / constructors.
- [x] Preserve error causes; unify validation errors across all binders.
- [x] Declare endpoint errors in `APISpec` (`Errors` / `WithErrors`).
- [ ] Typed client error mapping and request ID/correlation hooks (moved to
      client generation phase).

### Phase 4 — Form, OpenAPI and client generation (implemented core)
- [x] Typed multipart request model (`FieldsType`, `BodyField`, `Form[T]`,
  file constraints) and client form helpers.
- [x] OpenAPI 3.1 export (`APISpec.OpenAPI`, `SaveOpenAPI`, `pyrin openapi`).
- [x] Typed query/path/header params in generated Go/TS/Dart clients.
- [x] Pagination primitives (`PageParams`, `Page`, `NewPage`).
- [x] `ApiError.IsType` / `isType` helpers for declared errors.
- [ ] Remaining follow-ups: richer per-endpoint client error unions, body size
      limits, context-aware Go requests.

### Phase 5 — Introspection, testing and docs generation (implemented core)
- [x] Runtime route metadata (`Server.Routes`, `RouteInfo`) and
      `ServeHTTP`/`Handler` `httptest` support.
- [x] Spec validation (`APISpec.Validate`, `pyrin validate`) and route
      validation tests.
- [x] Generated endpoint inventory (`MarkdownInventory`, `pyrin docs`) and
      OpenAPI output.
- [x] Normal/raw handler metadata (`QueryType`/`ParamsType`/`HeadersType`,
      `Raw`, `Status`, `Errors`, `SkipClient`) and raw/streaming client codegen
      (`#27`).
- [x] `SSEHandler`, server stream helpers and Go/TypeScript/Dart SSE client
      parsers/codegen (`#22`).
- [ ] Remaining: request-scoped context helpers, CI staleness check,
      documentation site/HTML rendering of OpenAPI.

## Compatibility

All Phase 1 changes should be additive: existing handlers, `Body[T]`,
`NormalHandler`, `misc/pyrin.json`, and existing generated clients continue to
work. New fields use `omitempty` so older consumers can ignore them. Version
bumps remain a separate release step.
