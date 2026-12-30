package config

import (
	"errors"
	"testing"
)

func TestLoad(t *testing.T) {
	const url = "postgres://localhost/test"
	// env adds the required DATABASE_URL to the settings of one case.
	env := func(kv ...string) map[string]string {
		m := map[string]string{"DATABASE_URL": url}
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
		{"defaults", env(), Config{Port: 8080, Version: "dev", DatabaseURL: url, DBMaxConns: 10}, nil},
		{"from env", env("PORT", "9000", "APP_VERSION", "1.2.0", "DB_MAX_CONNS", "25"),
			Config{Port: 9000, Version: "1.2.0", DatabaseURL: url, DBMaxConns: 25}, nil},
		{"port not a number", env("PORT", "abc"), Config{}, ErrInvalidPort},
		{"port too large", env("PORT", "70000"), Config{}, ErrInvalidPort},
		{"port zero", env("PORT", "0"), Config{}, ErrInvalidPort},
		{"no database url", nil, Config{}, ErrMissingDatabaseURL},
		{"zero connections", env("DB_MAX_CONNS", "0"), Config{}, ErrInvalidMaxConns},
		{"too many connections", env("DB_MAX_CONNS", "101"), Config{}, ErrInvalidMaxConns},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(func(key string) string { return tt.env[key] })

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("config = %+v, want %+v", got, tt.want)
			}
		})
	}
}
