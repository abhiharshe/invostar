package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/auth"
	"github.com/invostar/invostar/internal/billing"
	"github.com/invostar/invostar/internal/catalog"
	"github.com/invostar/invostar/internal/crm"
	"github.com/invostar/invostar/internal/inventory"
	"github.com/invostar/invostar/internal/lookups"
	"github.com/invostar/invostar/internal/onboarding"
	"github.com/invostar/invostar/internal/pos"
	"github.com/invostar/invostar/internal/procurement"
	"github.com/invostar/invostar/internal/promotions"
	"github.com/invostar/invostar/internal/reports"
	"github.com/invostar/invostar/internal/settings"
	"github.com/invostar/invostar/internal/support"
	"github.com/invostar/invostar/internal/tax"
	"github.com/invostar/invostar/pkg/cache"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/jwt"
	"github.com/invostar/invostar/pkg/logger"
	"github.com/invostar/invostar/pkg/mailer"
	"github.com/invostar/invostar/pkg/response"
	"github.com/redis/go-redis/v9"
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

	// Initialize PostgreSQL Connection Pool
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbHost := os.Getenv("DB_HOST")
		if dbHost == "" {
			dbHost = "localhost"
		}
		dbPortStr := os.Getenv("DB_PORT")
		dbPort := 5432
		if p, err := strconv.Atoi(dbPortStr); err == nil && p > 0 {
			dbPort = p
		}
		dbUser := os.Getenv("DB_USER")
		if dbUser == "" {
			dbUser = "invostar"
		}
		dbPass := os.Getenv("DB_PASSWORD")
		dbName := os.Getenv("DB_NAME")
		if dbName == "" {
			dbName = "invostar_db"
		}
		dbSSL := os.Getenv("DB_SSLMODE")
		if dbSSL == "" {
			dbSSL = "disable"
		}
		dbURL = fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s", dbUser, dbPass, dbHost, dbPort, dbName, dbSSL)
	}

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
	pool, err := database.NewPool(dbCtx, database.Config{URL: dbURL})
	dbCancel()
	if err != nil {
		slog.Warn("Failed to connect to PostgreSQL database pool (operating in fallback mock mode)", slog.String("error", err.Error()))
	} else {
		defer pool.Close()
		slog.Info("PostgreSQL connection pool established successfully")
	}

	// Initialize Redis Client & Cache
	redisHost := os.Getenv("REDIS_HOST")
	if redisHost == "" {
		redisHost = "localhost"
	}
	redisPort := os.Getenv("REDIS_PORT")
	if redisPort == "" {
		redisPort = "6379"
	}
	redisPass := os.Getenv("REDIS_PASSWORD")
	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", redisHost, redisPort),
		Password: redisPass,
		DB:       0,
	})
	cacheClient := cache.New(cache.Config{
		Client: rdb,
		Prefix: "invostar:",
	})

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
	r.Use(newCORSMiddleware(os.Getenv("CORS_ALLOWED_ORIGINS"), env))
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
	authHandler := auth.NewHandler(pool, rdb, jwtMgr)

	// Transactional email: requests only enqueue into email_outbox; the worker below sends.
	mailSender, smtpConfigured := mailer.NewFromEnv()
	workerCtx, stopWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	if pool != nil {
		appURL := os.Getenv("FRONTEND_URL")
		if appURL == "" {
			appURL = "http://localhost:3000"
		}
		authHandler.WithMailer(mailer.PoolQueue{Pool: pool}, appURL)
		if !smtpConfigured {
			level := slog.LevelInfo
			if env == "production" {
				level = slog.LevelWarn
			}
			slog.Log(context.Background(), level, "SMTP_HOST/SMTP_FROM not set: queued emails are logged without content and dropped (password reset links will not be delivered)")
		}
		go func() {
			defer close(workerDone)
			mailer.NewWorker(pool, mailSender, mailer.WorkerConfig{}).Run(workerCtx)
		}()
	} else {
		close(workerDone)
	}
	r.Mount("/api/v1/auth", authHandler.Routes())

	onboardingHandler := onboarding.NewHandler(pool, jwtMgr)
	r.Mount("/api/v1/onboarding", onboardingHandler.Routes())

	catalogHandler := catalog.NewHandler(pool, cacheClient, authHandler.AuthMiddleware)
	r.Mount("/api/v1/catalog", catalogHandler.Routes())

	inventoryHandler := inventory.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/inventory", inventoryHandler.Routes())

	posHandler := pos.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/pos", posHandler.Routes())

	promotionsHandler := promotions.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/promotions", promotionsHandler.Routes())

	billingHandler := billing.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/billing", billingHandler.Routes())

	crmHandler := crm.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/crm", crmHandler.Routes())

	procurementHandler := procurement.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/procurement", procurementHandler.Routes())

	taxHandler := tax.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/tax", taxHandler.Routes())

	accountingHandler := accounting.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/accounting", accountingHandler.Routes())

	reportsHandler := reports.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/reports", reportsHandler.Routes())

	supportHandler := support.NewHandler(pool, authHandler.AuthMiddleware).WithRedis(rdb)
	supportHandler.StartHub(context.Background())
	r.Mount("/api/v1/support", supportHandler.Routes())

	lookupsHandler := lookups.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/lookups", lookupsHandler.Routes())

	settingsHandler := settings.NewHandler(pool, authHandler.AuthMiddleware)
	r.Mount("/api/v1/settings", settingsHandler.Routes())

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

	stopWorker()
	select {
	case <-workerDone:
	case <-ctx.Done():
		slog.Warn("Mail worker did not stop before the shutdown deadline")
	}

	if err := server.Shutdown(ctx); err != nil {
		slog.Error("Forced shutdown error", slog.String("error", err.Error()))
	} else {
		slog.Info("API Gateway stopped cleanly")
	}
}

func newCORSMiddleware(allowedOriginsEnv, env string) func(http.Handler) http.Handler {
	var allowedOrigins []string
	allowAll := false
	for _, o := range strings.Split(allowedOriginsEnv, ",") {
		trimmed := strings.TrimSpace(o)
		if trimmed == "" {
			continue
		}
		if trimmed == "*" {
			allowAll = true
		}
		allowedOrigins = append(allowedOrigins, strings.TrimRight(trimmed, "/"))
	}
	if len(allowedOrigins) == 0 && env != "production" {
		allowAll = true
	}

	isOriginAllowed := func(origin string) bool {
		if allowAll || env != "production" {
			return true
		}
		normalized := strings.TrimRight(origin, "/")
		for _, allowed := range allowedOrigins {
			if strings.EqualFold(normalized, allowed) {
				return true
			}
		}
		return false
	}

	baseAllowedHeaders := "Accept, Authorization, Content-Type, Origin, X-Requested-With, X-Correlation-ID, X-Branch-ID, X-Organization-ID, X-Idempotency-Key, X-CSRF-Token, Cache-Control, Pragma"
	allowedMethods := "GET, POST, PUT, PATCH, DELETE, OPTIONS, HEAD"
	exposeHeaders := "Content-Length, Content-Type, X-Correlation-ID, X-RateLimit-Limit, X-RateLimit-Remaining"

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Set("Vary", "Origin")

			allowHeaders := baseAllowedHeaders
			if reqHeaders := strings.TrimSpace(r.Header.Get("Access-Control-Request-Headers")); reqHeaders != "" {
				allowHeaders = baseAllowedHeaders + ", " + reqHeaders
			}

			if origin != "" {
				if isOriginAllowed(origin) {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Access-Control-Allow-Credentials", "true")
					w.Header().Set("Access-Control-Allow-Methods", allowedMethods)
					w.Header().Set("Access-Control-Allow-Headers", allowHeaders)
					w.Header().Set("Access-Control-Expose-Headers", exposeHeaders)
					w.Header().Set("Access-Control-Max-Age", "86400")
				}
			} else if allowAll {
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.Header().Set("Access-Control-Allow-Methods", allowedMethods)
				w.Header().Set("Access-Control-Allow-Headers", allowHeaders)
				w.Header().Set("Access-Control-Expose-Headers", exposeHeaders)
			}

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusOK)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

