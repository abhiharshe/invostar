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
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/auth"
	"github.com/invostar/invostar/internal/billing"
	"github.com/invostar/invostar/internal/catalog"
	"github.com/invostar/invostar/internal/inventory"
	"github.com/invostar/invostar/internal/onboarding"
	"github.com/invostar/invostar/internal/pos"
	"github.com/invostar/invostar/internal/procurement"
	"github.com/invostar/invostar/internal/reports"
	"github.com/invostar/invostar/internal/support"
	"github.com/invostar/invostar/internal/tax"
	"github.com/invostar/invostar/internal/whatsapp"
	"github.com/invostar/invostar/pkg/jwt"
	"github.com/invostar/invostar/pkg/logger"
	"github.com/invostar/invostar/pkg/response"
)

func main() {
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}

	appLogger := logger.New(logger.Config{
		Environment: env,
		Level:       slog.LevelInfo,
	})
	slog.SetDefault(appLogger)

	slog.Info("Starting Invostar API Gateway",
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
		Issuer:        "invostar-gateway",
		Audience:      "invostar-clients",
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    7 * 24 * time.Hour,
	})

	r := chi.NewRouter()

	// Global Middlewares
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	// Security Headers Middleware
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("X-XSS-Protection", "1; mode=block")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			if os.Getenv("APP_ENV") == "production" {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	})

	// CORS Middleware
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-Correlation-ID")

			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusOK)
				return
			}
			next.ServeHTTP(w, r)
		})
	})

	// Health and Liveness Probes
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		response.JSON(w, http.StatusOK, map[string]string{
			"status":  "healthy",
			"service": "invostar-gateway",
			"version": "1.0.0",
		})
	})

	r.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		response.JSON(w, http.StatusOK, map[string]string{
			"status": "ready",
		})
	})

	// Mount Domain Services
	authHandler := auth.NewHandler(nil, nil, jwtMgr)
	r.Mount("/api/v1/auth", authHandler.Routes())

	onboardingHandler := onboarding.NewHandler(nil, jwtMgr)
	r.Mount("/api/v1/onboarding", onboardingHandler.Routes())

	catalogHandler := catalog.NewHandler(nil, nil)
	r.Mount("/api/v1/catalog", catalogHandler.Routes())

	inventoryHandler := inventory.NewHandler(nil)
	r.Mount("/api/v1/inventory", inventoryHandler.Routes())

	posHandler := pos.NewHandler(nil)
	r.Mount("/api/v1/pos", posHandler.Routes())

	billingHandler := billing.NewHandler(nil)
	r.Mount("/api/v1/billing", billingHandler.Routes())

	procurementHandler := procurement.NewHandler(nil)
	r.Mount("/api/v1/procurement", procurementHandler.Routes())

	taxHandler := tax.NewHandler(nil)
	r.Mount("/api/v1/tax", taxHandler.Routes())

	accountingHandler := accounting.NewHandler(nil)
	r.Mount("/api/v1/accounting", accountingHandler.Routes())

	reportsHandler := reports.NewHandler(nil)
	r.Mount("/api/v1/reports", reportsHandler.Routes())

	whatsappHandler := whatsapp.NewHandler(nil)
	r.Mount("/api/v1/whatsapp", whatsappHandler.Routes())

	supportHandler := support.NewHandler(nil)
	r.Mount("/api/v1/support", supportHandler.Routes())

	// HTTP Server Configuration
	server := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Server shutdown channel
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("API Gateway stopped unexpectedly", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	slog.Info("API Gateway ready to accept requests", slog.String("addr", server.Addr))

	<-shutdown
	slog.Info("Shutting down API Gateway gracefully...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		slog.Error("Forced shutdown error", slog.String("error", err.Error()))
	} else {
		slog.Info("API Gateway stopped cleanly")
	}
}

