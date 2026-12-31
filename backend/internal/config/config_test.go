package config

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	const url = "postgres://localhost/test"
	const origin = "http://localhost:15173"
	// base adds the settings that are the same in every good case.
	base := func(c Config) Config {
		c.DatabaseURL, c.JWTSecret, c.AllowedOrigins = url, "0123456789abcdef0123456789abcdef", []string{origin}
		c.SessionIdle, c.SessionMax = 168*time.Hour, 720*time.Hour
		return c
	}
	const secret = "0123456789abcdef0123456789abcdef"
	// env adds the required DATABASE_URL to the settings of one case.
	env := func(kv ...string) map[string]string {
		m := map[string]string{"DATABASE_URL": url, "JWT_SECRET": secret, "ALLOWED_ORIGINS": origin}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}

	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr error
	}{
		{"defaults", env(), base(Config{Port: 8080, Version: "dev", DBMaxConns: 10}), nil},
		{"from env", env("PORT", "9000", "APP_VERSION", "1.2.0", "DB_MAX_CONNS", "25"),
			base(Config{Port: 9000, Version: "1.2.0", DBMaxConns: 25}), nil},
		{"port not a number", env("PORT", "abc"), Config{}, ErrInvalidPort},
		{"port too large", env("PORT", "70000"), Config{}, ErrInvalidPort},
		{"port zero", env("PORT", "0"), Config{}, ErrInvalidPort},
		{"no database url", nil, Config{}, ErrMissingDatabaseURL},
		{"short secret", env("JWT_SECRET", "short"), Config{}, ErrWeakJWTSecret},
		{"no origins", env("ALLOWED_ORIGINS", " , "), Config{}, ErrNoOrigins},
		{"bad duration", env("SESSION_IDLE", "7 days"), Config{}, ErrInvalidSession},
		{"idle longer than max", env("SESSION_IDLE", "800h"), Config{}, ErrInvalidSession},
		{"zero connections", env("DB_MAX_CONNS", "0"), Config{}, ErrInvalidMaxConns},
		{"too many connections", env("DB_MAX_CONNS", "101"), Config{}, ErrInvalidMaxConns},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(func(key string) string { return tt.env[key] })

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("config = %+v, want %+v", got, tt.want)
			}
		})
	}
}
