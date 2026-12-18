// Command api is the MockMATE backend: a small, typed Go API server that owns
// authentication, persistence and the interview lifecycle, and delegates all
// ML work to the separate ml_engine service.
//
//	./api            # reads backend/.env if present, listens on :8080
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/s7-project/mockinterview-initial/backend/internal/auth"
	"github.com/s7-project/mockinterview-initial/backend/internal/config"
	"github.com/s7-project/mockinterview-initial/backend/internal/database"
	"github.com/s7-project/mockinterview-initial/backend/internal/httpapi"
	"github.com/s7-project/mockinterview-initial/backend/internal/mlengine"
	"github.com/s7-project/mockinterview-initial/backend/internal/repository"
	"github.com/s7-project/mockinterview-initial/backend/internal/service"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	// Dev convenience: backend/.env seeds the environment (never overrides it).
	if _, err := os.Stat(".env"); err == nil {
		config.LoadDotEnvIfPresent(".env")
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Shut down cleanly on Ctrl+C / docker stop.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := database.Migrate(db, cfg.Dialect()); err != nil {
		return err
	}

	// Ensure the SQLite parent directory / uploads directory exist.
	if cfg.Dialect() == "sqlite" {
		if dir := filepath.Dir(strings.TrimPrefix(cfg.DatabaseURL, "sqlite://")); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
	}
	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		return err
	}

	users := repository.NewUsers(db)
	interviews := repository.NewInterviews(db)
	ml := mlengine.New(cfg.MLEngineURL, cfg.MLTimeout)
	tokens := auth.NewTokens(cfg.JWTSecret, cfg.AccessTokenTTL)

	handler := httpapi.NewServer(httpapi.Deps{
		Config:      cfg,
		Tokens:      tokens,
		AuthService: service.NewAuthService(users, tokens),
		Interviews:  service.NewInterviewService(interviews, ml, cfg.UploadDir, cfg.MaxAudioBytes, logger),
		ML:          ml,
		Logger:      logger,
		PingDB: func() error {
			pingCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			return db.PingContext(pingCtx)
		},
	})

	srv := &http.Server{
		Addr: cfg.Addr,
		// Timeouts: audio uploads can be slow to read; the ML engine can take
		// a while to transcribe, so the write timeout stays generous.
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		Handler:           handler,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("backend listening",
			"addr", cfg.Addr,
			"version", httpapi.Version,
			"database", cfg.Dialect(),
			"ml_engine", ml.BaseURL())
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}
