package main

import (
	"fmt"
	"net/http"
	"os"

	"github.com/nanoteck137/pyrin"
)

const errEchoNotFound pyrin.ErrorType = "ECHO_NOT_FOUND"

func registerRoutes(router pyrin.Router) {
	root := router.Group("/")
	root.Register(pyrin.NormalHandler{
		Name:   "GetReadme",
		Method: http.MethodGet,
		Path:   "/file",
		HandlerFunc: func(c pyrin.Context) error {
			return pyrin.ServeFile(c, os.DirFS("."), "README.md")
		},
	})

	api := router.Group("/api/v1").WithMetadata(pyrin.GroupMetadata{
		Tags: []string{"test"},
	})
	api.Register(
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
		),
		pyrin.Post(
			"Echo",
			"/echo/:id",
			pyrin.Option(
				pyrin.WithQueryType(EchoQuery{}),
				pyrin.WithParamsType(EchoParams{}),
				pyrin.WithHeadersType(EchoHeaders{}),
				pyrin.WithBodyType(EchoBody{}),
				pyrin.WithResponseType(EchoResponse{}),
				pyrin.WithErrors(errEchoNotFound),
				pyrin.WithTags("echo"),
			),
			func(c pyrin.Context) (any, error) {
				params, err := pyrin.Params[EchoParams](c)
				if err != nil {
					return nil, err
				}

				query, err := pyrin.Query[EchoQuery](c)
				if err != nil {
					return nil, err
				}

				headers, err := pyrin.Headers[EchoHeaders](c)
				if err != nil {
					return nil, err
				}

				body, err := pyrin.Body[EchoBody](c)
				if err != nil {
					return nil, err
				}

				if params.ID == "missing" {
					return nil, pyrin.NotFound(
						errEchoNotFound,
						"echo item not found",
					)
				}

				include := query.Include
				if include == nil {
					include = []string{}
				}
				debug := false
				if query.Debug != nil {
					debug = *query.Debug
				}

				return EchoResponse{
					ID:        params.ID,
					Message:   query.Message,
					Limit:     query.Limit,
					Include:   include,
					Debug:     debug,
					RequestID: headers.RequestID,
					Payload:   body.Payload,
				}, nil
			},
		),
		pyrin.NormalHandler{
			Name:        "RawEcho",
			Method:      http.MethodGet,
			Path:        "/raw/:id",
			ParamsType:  EchoParams{},
			QueryType:   EchoQuery{},
			HeadersType: EchoHeaders{},
			Raw:         "text/plain",
			Errors:      []pyrin.ErrorType{errEchoNotFound},
			HandlerFunc: func(c pyrin.Context) error {
				params, err := pyrin.Params[EchoParams](c)
				if err != nil {
					return err
				}
				query, err := pyrin.Query[EchoQuery](c)
				if err != nil {
					return err
				}
				headers, err := pyrin.Headers[EchoHeaders](c)
				if err != nil {
					return err
				}
				if params.ID == "missing" {
					return pyrin.NotFound(errEchoNotFound, "raw item not found")
				}
				c.Response().Header().Set("Content-Type", "text/plain")
				_, err = fmt.Fprintf(
					c.Response(),
					"raw id=%s message=%s requestId=%s\n",
					params.ID,
					query.Message,
					headers.RequestID,
				)
				return err
			},
		},
		pyrin.NormalHandler{
			Name:       "InternalOnly",
			Method:     http.MethodGet,
			Path:       "/internal",
			Status:     http.StatusNoContent,
			Raw:        "text/plain",
			SkipClient: true,
			HandlerFunc: func(c pyrin.Context) error {
				c.Response().WriteHeader(http.StatusNoContent)
				return nil
			},
		},
		pyrin.SSEHandler{
			Name:        "Events",
			Path:        "/events",
			QueryType:   EchoQuery{},
			HeadersType: EchoHeaders{},
			Errors:      []pyrin.ErrorType{errEchoNotFound},
			HandlerFunc: func(c pyrin.Context, stream *pyrin.SSEStream) error {
				query, err := pyrin.Query[EchoQuery](c)
				if err != nil {
					return err
				}
				headers, err := pyrin.Headers[EchoHeaders](c)
				if err != nil {
					return err
				}
				if query.Message == "missing" {
					return pyrin.NotFound(errEchoNotFound, "events not found")
				}
				if err := stream.Send(pyrin.SSEEvent{
					ID:    "1",
					Event: "connected",
					Data:  stream.LastEventID(),
				}); err != nil {
					return err
				}
				if err := stream.SendJSON("echo", map[string]string{
					"message":   query.Message,
					"requestId": headers.RequestID,
				}); err != nil {
					return err
				}
				if err := stream.Comment("ping"); err != nil {
					return err
				}
				return stream.Send(pyrin.SSEEvent{
					ID:    "2",
					Event: "multiline",
					Data:  "line1\nline2",
				})
			},
		},
		pyrin.FormApiHandler{
			Name:         "Upload",
			Method:       http.MethodPost,
			Path:         "/upload",
			ResponseType: UploadResponse{},
			Status:       http.StatusCreated,
			Spec: pyrin.FormSpec{
				BodyType:   UploadBody{},
				FieldsType: UploadFields{},
				Files: map[string]pyrin.FormFileSpec{
					"files": {
						NumExpected: 1,
						MaxCount:    2,
						MaxSize:     1 << 20,
					},
				},
			},
			HandlerFunc: func(c pyrin.Context) (any, error) {
				body, err := pyrin.Body[UploadBody](c)
				if err != nil {
					return nil, err
				}

				fields, err := pyrin.Form[UploadFields](c)
				if err != nil {
					return nil, err
				}

				files, err := pyrin.FormFiles(c, "files")
				if err != nil {
					return nil, err
				}

				res := UploadResponse{
					Title: body.Title,
					Count: body.Count,
					Label: fields.Label,
					Files: make([]UploadFile, 0, len(files)),
				}
				for _, file := range files {
					res.Files = append(res.Files, UploadFile{
						Filename: file.Filename,
						Size:     file.Size,
					})
				}

				return pyrin.Created(res), nil
			},
		},
	)
}
