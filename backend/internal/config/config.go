// Package config loads backend settings from the environment.
//
// A .env file next to the backend working directory is read first as a dev
// convenience (cp .env.example .env); real environment variables always win.
// In production (Docker, CI) everything comes from the environment.
package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every runtime setting for the API server.
type Config struct {
	Addr            string        // HTTP listen address
	DatabaseURL     string        // sqlite://<path> or postgres://<dsn>
	JWTSecret       []byte        // HMAC key for access tokens
	AccessTokenTTL  time.Duration // token lifetime
	CORSOrigins     []string      // browser origins allowed to call the API
	MLEngineURL     string        // base URL of the ML engine service
	MLTimeout       time.Duration // timeout for calls to the ML engine
	UploadDir       string        // where audio answers are stored
	MaxAudioBytes   int64         // size cap for one audio answer
	EphemeralSecret bool          // true when JWT_SECRET was randomly generated
}

// Load reads the configuration, applying safe defaults for local development.
func Load() (Config, error) {
	cfg := Config{
		Addr:           envStr("HTTP_ADDR", ":8080"),
		DatabaseURL:    envStr("DATABASE_URL", "sqlite://data/mockmate.db"),
		CORSOrigins:    splitCSV(envStr("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")),
		MLEngineURL:    strings.TrimRight(envStr("ML_ENGINE_URL", "http://127.0.0.1:8000"), "/"),
		UploadDir:      envStr("UPLOAD_DIR", "uploads"),
		AccessTokenTTL: time.Duration(envInt("ACCESS_TOKEN_TTL_MINUTES", 120)) * time.Minute,
		MLTimeout:      time.Duration(envInt("ML_TIMEOUT_SECONDS", 120)) * time.Second,
		MaxAudioBytes:  int64(envInt("MAX_AUDIO_MB", 10)) * 1024 * 1024,
	}

	switch {
	case strings.HasPrefix(cfg.DatabaseURL, "sqlite://"):
		if len(cfg.DatabaseURL) == len("sqlite://") {
			return cfg, errors.New("DATABASE_URL: sqlite:// requires a file path")
		}
	case strings.HasPrefix(cfg.DatabaseURL, "postgres://"), strings.HasPrefix(cfg.DatabaseURL, "postgresql://"):
		// validated when the connection is opened
	default:
		return cfg, fmt.Errorf("DATABASE_URL must start with sqlite:// or postgres://, got %q", cfg.DatabaseURL)
	}

	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		cfg.JWTSecret = []byte(secret)
	} else {
		// Dev convenience (mirrors the old Python behaviour): a random key
		// keeps the server runnable, but logins reset on every restart.
		key := make([]byte, 48)
		if _, err := rand.Read(key); err != nil {
			return cfg, fmt.Errorf("generate JWT secret: %w", err)
		}
		cfg.JWTSecret = key
		cfg.EphemeralSecret = true
		slog.Warn("JWT_SECRET is not set - using a random key; logins will reset on every restart. Set JWT_SECRET in backend/.env for anything beyond local development.")
	}

	if cfg.AccessTokenTTL <= 0 || cfg.MLTimeout <= 0 || cfg.MaxAudioBytes <= 0 {
		return cfg, errors.New("ACCESS_TOKEN_TTL_MINUTES, ML_TIMEOUT_SECONDS and MAX_AUDIO_MB must be positive")
	}
	return cfg, nil
}

// Dialect returns "sqlite" or "postgres" based on DatabaseURL.
func (c Config) Dialect() string {
	if strings.HasPrefix(c.DatabaseURL, "postgres") {
		return "postgres"
	}
	return "sqlite"
}

// IsOriginAllowed reports whether the browser origin may call the API.
func (c Config) IsOriginAllowed(origin string) bool {
	if len(c.CORSOrigins) == 0 {
		return false
	}
	for _, allowed := range c.CORSOrigins {
		if allowed == "*" || strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

func envStr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func envInt(key string, def int) int {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// LoadDotEnvIfPresent reads a .env file (KEY=VALUE lines, '#' comments) into
// the environment without overriding variables that are already set. It is a
// ~30 line dev convenience - production deployments inject real env vars.
func LoadDotEnvIfPresent(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return // missing .env is fine
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		if os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}
