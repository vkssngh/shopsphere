// Package config reads the settings of the application from the environment.
package config

import (
	"errors"
	"fmt"
	"strconv"
)

// ErrInvalidPort is returned when PORT is not a number from 1 to 65535.
var ErrInvalidPort = errors.New("invalid port")

// ErrMissingDatabaseURL is returned when DATABASE_URL is not set.
var ErrMissingDatabaseURL = errors.New("DATABASE_URL is required")

// ErrInvalidMaxConns is returned when DB_MAX_CONNS is not a number from 1 to 100.
var ErrInvalidMaxConns = errors.New("invalid max connections")

// Config holds every setting the API needs to start.
type Config struct {
	Port        int
	Version     string
	DatabaseURL string // contains the password: never log it
	DBMaxConns  int32
}

// Addr is the address the HTTP server listens on.
func (c Config) Addr() string {
	return fmt.Sprintf(":%d", c.Port)
}

// Load builds a Config. getenv is usually os.Getenv; tests pass their own.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{Port: 8080, Version: "dev", DBMaxConns: 10}

	if raw := getenv("PORT"); raw != "" {
		port, err := strconv.Atoi(raw)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("PORT=%q: %w", raw, ErrInvalidPort)
		}
		cfg.Port = port
	}

	if v := getenv("APP_VERSION"); v != "" {
		cfg.Version = v
	}

	cfg.DatabaseURL = getenv("DATABASE_URL")
	if cfg.DatabaseURL == "" {
		return Config{}, ErrMissingDatabaseURL
	}

	if raw := getenv("DB_MAX_CONNS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return Config{}, fmt.Errorf("DB_MAX_CONNS=%q: %w", raw, ErrInvalidMaxConns)
		}
		cfg.DBMaxConns = int32(n)
	}

	return cfg, nil
}
