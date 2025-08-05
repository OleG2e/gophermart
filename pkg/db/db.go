package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"log/slog"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"gophermart/pkg/config"
	"gophermart/pkg/retry"
)

type Pool struct {
	Pool   *pgxpool.Pool
	logger *slog.Logger
}

func NewPoolConn(ctx context.Context, logger *slog.Logger, conf *config.Config) *Pool {
	pool, err := newPoolConn(ctx, conf.DSN)
	if err != nil {
		panic(err)
	}

	return &Pool{
		Pool:   pool,
		logger: logger,
	}
}

func (c *Pool) GetConn(ctx context.Context) *pgxpool.Conn {
	var conn *pgxpool.Conn
	var err error
	_ = retry.Try(func() error {
		conn, err = c.Pool.Acquire(ctx)
		if err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		c.logger.ErrorContext(ctx, "Error acquiring connection", slog.Any("error", err))
		panic(err)
	}

	return conn
}

func newPoolConn(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("error creating db Pool: %w", err)
	}

	err = pool.Ping(ctx)
	if err != nil {
		return nil, fmt.Errorf("error connecting to database: %w", err)
	}

	if err = runMigrations(dsn); err != nil {
		return nil, fmt.Errorf("error running migrations: %w", err)
	}

	return pool, err
}

//go:embed migrations/*.sql
var migrationsDir embed.FS

func runMigrations(dsn string) error {
	d, err := iofs.New(migrationsDir, "migrations")
	if err != nil {
		return fmt.Errorf("failed to return an iofs driver: %w", err)
	}

	m, err := migrate.NewWithSourceInstance("iofs", d, dsn)
	if err != nil {
		return fmt.Errorf("failed to get a new migrate instance: %w", err)
	}

	if err := m.Up(); err != nil {
		if !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("failed to apply migrations to the DB: %w", err)
		}
	}

	return nil
}
