package rest

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/go-chi/httplog/v3"
	"gophermart/internal/user/service"
)

func Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, cookieErr := r.Cookie(service.AccessTokenCookieName)
		if cookieErr != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func Logger(next http.Handler) http.Handler {
	isLocalhost := true
	logFormat := httplog.SchemaECS.Concise(isLocalhost)

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: logFormat.ReplaceAttr,
	}))

	return httplog.RequestLogger(logger, &httplog.Options{
		Level:         slog.LevelInfo,
		Schema:        httplog.SchemaECS,
		RecoverPanics: true,
		LogRequestHeaders: []string{
			"Content-Type",
			"Origin",
			"Accept",
			"Cookie",
			"Authorization",
			"Accept-Encoding",
			"User-Agent",
		},
		LogResponseHeaders: []string{
			"Content-Type",
			"Content-Encoding",
			"Set-Cookie",
		},
		LogBodyContentTypes: []string{
			"application/json",
			"application/xml",
			"text/plain",
			"text/csv",
			"application/x-www-form-urlencoded",
			"",
		},
		LogBodyMaxLen: 1024,
	})(next)
}
