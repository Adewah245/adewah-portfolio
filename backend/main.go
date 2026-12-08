package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"adewah-portfolio/backend/config"
	"adewah-portfolio/backend/database"
	"adewah-portfolio/backend/handlers"
	"adewah-portfolio/backend/middleware"
	"adewah-portfolio/backend/router"
)

const shutdownTimeout = 10 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) == 2 && os.Args[1] == "admin:init" {
		if err := setupInitialAdmin(logger); err != nil {
			logger.Error("administrator setup failed", "error", err)
			os.Exit(1)
		}
		return
	}
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	store, err := database.Open(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		return err
	}
	if store != nil {
		defer func() {
			if err := store.Close(); err != nil {
				logger.Error("close database", "error", err)
			}
		}()
	}

	var apiStore handlers.Store
	if store != nil {
		apiStore = store
	}
	api := handlers.New(apiStore, logger, handlers.Options{
		AnalyticsHashKey: []byte(cfg.AnalyticsHashKey),
		AllowedOrigins:   cfg.AllowedOrigins,
		CookieSecure:     cfg.CookieSecure,
	})
	handler := router.New(cfg, api)
	handler = middleware.CORS(cfg.AllowedOrigins)(handler)
	handler = middleware.Recover(logger)(handler)
	handler = middleware.Logging(logger)(handler)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("server listening", "address", server.Addr)
		err := server.ListenAndServe()
		if !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("listen and serve: %w", err)
			return
		}
		serverErrors <- nil
	}()

	select {
	case err := <-serverErrors:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful server shutdown: %w", err)
		}
		if err := <-serverErrors; err != nil {
			return err
		}
		return nil
	}
}
