package network

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"gophermart/pkg/config"
)

type Response struct {
	logger *slog.Logger
	conf   *config.Config
}

func NewResponse(logger *slog.Logger, conf *config.Config) *Response {
	return &Response{
		logger: logger,
		conf:   conf,
	}
}

func (resp *Response) BadRequestError(writer http.ResponseWriter, e string) {
	http.Error(writer, e, http.StatusBadRequest)
}

func (resp *Response) ServerError(writer http.ResponseWriter, e string) {
	http.Error(writer, e, http.StatusInternalServerError)
}

func (resp *Response) Send(
	ctx context.Context,
	writer http.ResponseWriter,
	statusCode int,
	data any,
) {
	writer.Header().Add("Content-Type", "application/json")
	writer.WriteHeader(statusCode)

	if data == nil {
		return
	}

	marshData, err := json.Marshal(data)
	if err != nil {
		resp.logger.ErrorContext(ctx, "error encoding response", slog.Any("error", err))

		return
	}

	_, err = writer.Write(marshData)
	if err != nil {
		resp.logger.ErrorContext(ctx, "write response error", slog.Any("error", err))

		return
	}
}
