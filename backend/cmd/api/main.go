package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"kioskgo/backend/internal/auth"
	"kioskgo/backend/internal/database"
	"kioskgo/backend/internal/httpapi"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("API stoppat", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	authentication, err := auth.New(ctx, auth.FromEnv(addr))
	if err != nil {
		return err
	}
	if authentication.PublicConfig().Mode == "local" {
		logger.Warn("lokalt utvecklingsläge: inloggning avstängd på loopback")
	}

	poolConfig, err := database.PoolConfigFromEnv()
	if err != nil {
		return err
	}

	poolConfig.MaxConns = 5
	poolConfig.ConnConfig.ConnectTimeout = 3 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return errors.New("kunde inte skapa databasanslutningspool")
	}
	defer pool.Close()

	startupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = pool.Ping(startupCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("kan inte nå PostgreSQL; kontrollera nätverk och databaskonfiguration: %w", err)
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(pool, logger, authentication),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 * 1024,
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("kan inte lyssna på %s: %w", addr, err)
	}

	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.Serve(listener) }()
	logger.Info("API startat", "address", listener.Addr().String())
	select {
	case err := <-serverErrors:
		return err
	case <-ctx.Done():
		logger.Info("stänger API")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		server.Close()
		return fmt.Errorf("kontrollerad avstängning misslyckades: %w", err)
	}
	return nil
}
