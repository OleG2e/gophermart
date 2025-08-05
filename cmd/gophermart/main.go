package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"gophermart/internal/adapters/api/rest"
	orderRepo "gophermart/internal/order/repository"
	userRepo "gophermart/internal/user/repository"
	"gophermart/internal/user/service"
	"gophermart/pkg/config"
	"gophermart/pkg/db"
	"gophermart/pkg/network"
)

func main() {
	fx.New(
		fx.WithLogger(func(log *slog.Logger) fxevent.Logger {
			return &fxevent.SlogLogger{Logger: log}
		}),
		fx.Provide(db.NewPoolConn),
		fx.Provide(context.Background),
		fx.Provide(newConfig),
		fx.Provide(newLogger),
		fx.Provide(network.NewResponse),
		fx.Provide(userRepo.NewRepository),
		fx.Provide(orderRepo.NewRepository),
		fx.Provide(service.NewAuthService),
		fx.Provide(service.NewCookieService),
		fx.Provide(rest.NewRouter),
		fx.Provide(newHTTPServer),
		fx.Invoke(func(*http.Server) {}),
	).Run()
}

func newHTTPServer(
	lc fx.Lifecycle,
	mux *chi.Mux,
	logger *slog.Logger,
	conf *config.Config,
) *http.Server {
	srv := &http.Server{
		Addr:    conf.GetAddress(),
		Handler: mux,
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			logger.Info("http server listening on " + srv.Addr)

			go func() {
				if srvErr := srv.ListenAndServe(); srvErr != nil {
					logger.ErrorContext(ctx, "http server start error", slog.Any("error", srvErr))
					if errShutdown := srv.Shutdown(ctx); errShutdown != nil {
						logger.ErrorContext(
							ctx,
							"http server shutdown error",
							slog.Any("error", errShutdown),
						)
					}
				}
			}()

			return nil
		},
	})

	return srv
}

func newLogger(conf *config.Config) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: conf.GetLogLevel(),
	}))
}

func newConfig(ctx context.Context) (*config.Config, error) {
	return config.NewConfig(ctx, "../../pkg/config")
}
