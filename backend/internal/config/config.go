// Package config reads the settings of the application from the environment.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidPort is returned when PORT is not a number from 1 to 65535.
var ErrInvalidPort = errors.New("invalid port")

// ErrMissingDatabaseURL is returned when DATABASE_URL is not set.
var ErrMissingDatabaseURL = errors.New("DATABASE_URL is required")

// ErrInvalidMaxConns is returned when DB_MAX_CONNS is not a number from 1 to 100.
var ErrInvalidMaxConns = errors.New("invalid max connections")

// ErrWeakJWTSecret is returned when JWT_SECRET is missing or too short.
var ErrWeakJWTSecret = errors.New("JWT_SECRET must be at least 32 bytes")

// ErrNoOrigins is returned when ALLOWED_ORIGINS is not set.
var ErrNoOrigins = errors.New("ALLOWED_ORIGINS is required")

// ErrInvalidSession is returned for unusable session lifetimes.
var ErrInvalidSession = errors.New("invalid session lifetime")

// Config holds every setting the API needs to start.
type Config struct {
	Port        int
	Version     string
	DatabaseURL string // contains the password: never log it
	DBMaxConns  int32
	JWTSecret   string // signs access tokens: never log it
	// Web pages that may log in, such as http://localhost:15173.
	AllowedOrigins []string
	SessionIdle    time.Duration
	SessionMax     time.Duration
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

	// HS256 needs a long random key, or it can be guessed offline.
	cfg.JWTSecret = getenv("JWT_SECRET")
	if len(cfg.JWTSecret) < 32 {
		return Config{}, ErrWeakJWTSecret
	}

	for _, origin := range strings.Split(getenv("ALLOWED_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, origin)
		}
	}
	if len(cfg.AllowedOrigins) == 0 {
		return Config{}, ErrNoOrigins
	}

	// Durations are written like "168h" (AD-05: 7 days idle, 30 days at most).
	cfg.SessionIdle, cfg.SessionMax = 7*24*time.Hour, 30*24*time.Hour
	for name, dst := range map[string]*time.Duration{"SESSION_IDLE": &cfg.SessionIdle, "SESSION_MAX": &cfg.SessionMax} {
		if raw := getenv(name); raw != "" {
			d, err := time.ParseDuration(raw)
			if err != nil {
				return Config{}, fmt.Errorf("%s=%q: %w", name, raw, ErrInvalidSession)
			}
			*dst = d
		}
	}
	if cfg.SessionIdle < time.Minute || cfg.SessionIdle > cfg.SessionMax {
		return Config{}, ErrInvalidSession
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
