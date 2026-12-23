package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/flfantasy/haris-website-BE/internal/api"
	"github.com/flfantasy/haris-website-BE/internal/auth"
	"github.com/flfantasy/haris-website-BE/internal/session"
	"github.com/flfantasy/haris-website-BE/internal/user"
)

const sessionTTL = 7 * 24 * time.Hour

func main() {
	if err := run(); err != nil {
		slog.Error("server exited", "err", err)
		os.Exit(1)
	}
}

func run() error {
	addr := envOr("ADDR", "127.0.0.1:8080")
	cookieSecure, err := strconv.ParseBool(envOr("COOKIE_SECURE", "true"))
	if err != nil {
		return fmt.Errorf("parse COOKIE_SECURE: %w", err)
	}

	svc, err := auth.NewService(user.NewMemoryStore(), session.NewMemoryStore(), sessionTTL)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewHandler(svc, cookieSecure),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("server listening", "addr", addr, "cookie_secure", cookieSecure)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
