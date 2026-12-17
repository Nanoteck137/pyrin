package main

import (
	"strings"

	"github.com/nanoteck137/pyrin/validate"
)

type EchoQuery struct {
	Message string   `json:"message" query:"message"`
	Limit   int      `json:"limit" query:"limit,default=10"`
	Include []string `json:"include" query:"include"`
	Debug   *bool    `json:"debug" query:"debug"`
}

func (q *EchoQuery) Transform() {
	q.Message = strings.TrimSpace(q.Message)
}

func (q EchoQuery) Validate() error {
	return validate.ValidateStruct(
		&q,
		validate.Field(&q.Limit, validate.Min(1), validate.Max(100)),
	)
}

type EchoParams struct {
	ID string `json:"id" path:"id"`
}

type EchoHeaders struct {
	RequestID string `json:"requestId" header:"X-Request-Id"`
}

type EchoBody struct {
	Payload string `json:"payload"`
}

func (b *EchoBody) Transform() {
	b.Payload = strings.TrimSpace(b.Payload)
}

func (b EchoBody) Validate() error {
	return validate.ValidateStruct(
		&b,
		validate.Field(&b.Payload, validate.Required),
	)
}

type EchoResponse struct {
	ID        string   `json:"id"`
	Message   string   `json:"message"`
	Limit     int      `json:"limit"`
	Include   []string `json:"include"`
	Debug     bool     `json:"debug"`
	RequestID string   `json:"requestId"`
	Payload   string   `json:"payload"`
}

type HealthResponse struct {
	Status string `json:"status"`
}

type UploadFields struct {
	Label string `json:"label" form:"label"`
}

type UploadBody struct {
	Title string `json:"title"`
	Count int    `json:"count"`
}

func (b *UploadBody) Transform() {
	b.Title = strings.TrimSpace(b.Title)
}

func (b UploadBody) Validate() error {
	return validate.ValidateStruct(
		&b,
		validate.Field(&b.Title, validate.Required),
		validate.Field(&b.Count, validate.Min(1)),
	)
}

type UploadFile struct {
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
}

type UploadResponse struct {
	Title string       `json:"title"`
	Count int          `json:"count"`
	Label string       `json:"label"`
	Files []UploadFile `json:"files"`
}
