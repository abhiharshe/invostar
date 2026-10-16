package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/invostar/invostar/internal/auth"
	"github.com/invostar/invostar/pkg/jwt"
	"github.com/invostar/invostar/pkg/logger"
	"github.com/invostar/invostar/pkg/response"
)

func main() {
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}

	port := os.Getenv("AUTH_SERVICE_PORT")
	if port == "" {
		port = "8081"
	}

	appLogger := logger.New(logger.Config{
		Environment: env,
		Level:       slog.LevelInfo,
	})
	slog.SetDefault(appLogger)

	slog.Info("Starting Invostar Identity & Dynamic RBAC Service",
		slog.String("env", env),
		slog.String("port", port),
	)

	// Initialize JWT Manager
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = "invostar_dev_jwt_secret_min_32_chars_long_2026!"
	}
	refreshSecret := os.Getenv("JWT_REFRESH_SECRET")
	if refreshSecret == "" {
		refreshSecret = "invostar_dev_jwt_refresh_secret_min_32_chars_2026!"
	}

	jwtMgr := jwt.New(jwt.Config{
		Secret:        jwtSecret,
		RefreshSecret: refreshSecret,
		Issuer:        "invostar-auth-service",
		Audience:      "invostar-clients",
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    7 * 24 * time.Hour,
	})

	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		response.JSON(w, http.StatusOK, map[string]string{
			"status":  "healthy",
			"service": "invostar-auth-service",
		})
	})

	authHandler := auth.NewHandler(nil, nil, jwtMgr)
	r.Mount("/auth", authHandler.Routes())

	server := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Auth service stopped unexpectedly", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	slog.Info("Auth service listening", slog.String("addr", server.Addr))

	<-shutdown
	slog.Info("Shutting down auth service...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_ = server.Shutdown(ctx)
	slog.Info("Auth service stopped")
}

