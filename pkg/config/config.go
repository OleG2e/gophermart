package config

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/caarlos0/env/v11"
	"github.com/pelletier/go-toml/v2"
)

type (
	Config struct {
		Common               *Common
		JWT                  *JWT
		LogLevel             string `env:"LOG_LEVEL"`
		Address              string `env:"RUN_ADDRESS"`
		AccrualSystemAddress string `env:"ACCRUAL_SYSTEM_ADDRESS"`
		DSN                  string `env:"DATABASE_URI"`
		JwtPublicKey         []byte
		JwtPrivateKey        []byte
	}
	JWT struct {
		AccessTokenTTL int    `toml:"access_token_ttl"`
		Issuer         string `toml:"issuer"`
	}
	Common struct {
		Domain string `toml:"domain"`
	}
)

func NewConfig(ctx context.Context, confPath string) (*Config, error) {
	c := &Config{
		JWT:    &JWT{},
		Common: &Common{},
	}

	err := env.Parse(c)
	logger := slog.Default()
	logger.InfoContext(ctx, "init env config",
		slog.String("RUN_ADDRESS", os.Getenv("LOG_LEVEL")),
		slog.String("DATABASE_URI", os.Getenv("DATABASE_URI")),
		slog.String("ACCRUAL_SYSTEM_ADDRESS", os.Getenv("ACCRUAL_SYSTEM_ADDRESS")),
	)

	if err != nil {
		return nil, fmt.Errorf("parse env config error: %w", err)
	}

	var addr, logLevel, dsn, asa string

	flag.StringVar(&logLevel, "log_level", "debug", "LOG_LEVEL: уровень логирования")
	flag.StringVar(&addr, "a", "localhost:8080", "RUN_ADDRESS: адрес и порт запуска сервиса")
	flag.StringVar(&dsn, "d", "", "DATABASE_URI: адрес подключения к базе данных")
	flag.StringVar(&asa, "r", "", "ACCRUAL_SYSTEM_ADDRESS: адрес системы расчёта начислений")

	flag.Parse()

	logger.InfoContext(ctx, "init flags config",
		slog.String("RUN_ADDRESS", addr),
		slog.String("DATABASE_URI", dsn),
		slog.String("ACCRUAL_SYSTEM_ADDRESS", asa),
		slog.String("LOG_LEVEL", logLevel),
	)

	if c.LogLevel == "" {
		c.LogLevel = logLevel
	}

	if c.Address == "" {
		c.Address = addr
	}

	if c.AccrualSystemAddress == "" {
		c.AccrualSystemAddress = asa
	}

	if c.DSN == "" {
		c.DSN = dsn
	}

	logger.InfoContext(ctx, "final app params",
		slog.String("DATABASE_URI", c.DSN),
		slog.String("ACCRUAL_SYSTEM_ADDRESS", c.AccrualSystemAddress),
		slog.String("RUN_ADDRESS", c.Address),
		slog.String("LOG_LEVEL", c.LogLevel),
	)

	parseErr := c.parseConfigFile(confPath)
	if parseErr != nil {
		return nil, parseErr
	}

	return c, nil
}

func (c *Config) GetJWT() *JWT {
	return c.JWT
}

func (c *Config) GetDomain() string {
	return c.Common.Domain
}

func (c *Config) GetLogLevel() slog.Level {
	return parseLogLevel(c.LogLevel)
}

func (c *Config) GetAddress() string {
	return c.Address
}

func (c *Config) parseConfigFile(configPath string) error {
	file, fileErr := os.ReadFile(configPath + "/config.toml")

	if fileErr != nil {
		return fmt.Errorf("read config file error: %w", fileErr)
	}

	parseErr := toml.Unmarshal(file, &c)

	if parseErr != nil {
		return fmt.Errorf("parse config file error: %w", fileErr)
	}

	privateJwtFile, privateJwtErr := os.ReadFile(configPath + "/keys/jwtRS256.key")

	if privateJwtErr != nil {
		return fmt.Errorf("read jwt private key error: %w", privateJwtErr)
	}

	c.JwtPrivateKey = privateJwtFile

	publicJwtFile, publicJwtErr := os.ReadFile(configPath + "/keys/jwtRS256.key.pub")
	if publicJwtErr != nil {
		return fmt.Errorf("read jwt public key error: %w", publicJwtErr)
	}

	c.JwtPublicKey = publicJwtFile

	return nil
}

func parseLogLevel(lvl string) slog.Level {
	switch lvl {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
