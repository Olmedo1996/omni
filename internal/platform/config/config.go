// Package config loads the process configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
)

// Env is the deployment environment. Only Development enables developer conveniences
// such as the development authenticator.
type Env string

// Supported environments. A missing APP_ENV means Production (secure by default).
const (
	Development Env = "development"
	Test        Env = "test"
	Production  Env = "production"
)

// Config is the process configuration.
type Config struct {
	Env         Env
	DatabaseURL string
	// APIHost is the listen address. Development defaults to 127.0.0.1 so the development
	// authenticator is never reachable from the network; other environments listen on all
	// interfaces. Containers set API_HOST=0.0.0.0 (compose publishes only on 127.0.0.1).
	APIHost  string
	APIPort  int
	LogLevel slog.Level
}

// IsDevelopment reports whether developer conveniences may be enabled.
func (c Config) IsDevelopment() bool { return c.Env == Development }

// Load reads the configuration from the process environment.
func Load() (Config, error) { return LoadFrom(os.Getenv) }

// LoadFrom reads the configuration using getenv, so tests can inject values.
func LoadFrom(getenv func(string) string) (Config, error) {
	cfg := Config{APIPort: 8080, LogLevel: slog.LevelInfo}

	switch v := Env(getenv("APP_ENV")); v {
	case "":
		cfg.Env = Production
	case Development, Test, Production:
		cfg.Env = v
	default:
		return Config{}, fmt.Errorf("config: APP_ENV %q is not one of development, test, production", v)
	}

	cfg.DatabaseURL = getenv("DATABASE_URL")
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("config: DATABASE_URL is required")
	}

	cfg.APIHost = getenv("API_HOST")
	if cfg.APIHost == "" && cfg.Env == Development {
		cfg.APIHost = "127.0.0.1"
	}

	if v := getenv("API_PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("config: API_PORT %q is not a valid port", v)
		}
		cfg.APIPort = port
	}

	if v := getenv("LOG_LEVEL"); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			return Config{}, fmt.Errorf("config: LOG_LEVEL %q: %w", v, err)
		}
	}
	return cfg, nil
}
