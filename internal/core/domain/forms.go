package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func NewFormByRequest(r *http.Request, form *any) (*any, error) {
	var bodyBuffer bytes.Buffer
	r.Body = io.NopCloser(io.TeeReader(r.Body, &bodyBuffer))

	decodeErr := json.NewDecoder(r.Body).Decode(&form)

	r.Body = io.NopCloser(&bodyBuffer)

	if errors.Is(decodeErr, io.EOF) {
		decodeErr = nil
	}

	return form, decodeErr
}

func NewFormArrayByRequest(r *http.Request, forms []any) ([]any, error) {
	var bodyBuffer bytes.Buffer
	r.Body = io.NopCloser(io.TeeReader(r.Body, &bodyBuffer))

	decodeErr := json.NewDecoder(r.Body).Decode(&forms)

	r.Body = io.NopCloser(&bodyBuffer)

	if errors.Is(decodeErr, io.EOF) {
		decodeErr = nil
	}

	return forms, decodeErr
}
