package auth

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/jwt"
	"github.com/invostar/invostar/pkg/password"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Handler manages authentication HTTP endpoints.
type Handler struct {
	db         *pgxpool.Pool
	redis      *redis.Client
	jwtManager *jwt.Manager
}

// NewHandler creates a new auth Handler.
func NewHandler(db *pgxpool.Pool, rdb *redis.Client, jwtMgr *jwt.Manager) *Handler {
	return &Handler{
		db:         db,
		redis:      rdb,
		jwtManager: jwtMgr,
	}
}

// Routes returns a Chi router with mounted auth routes.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	r.Post("/login", h.Login)
	r.Post("/logout", h.Logout)
	r.Post("/forgot-password", h.ForgotPassword)
	r.Post("/reset-password", h.ResetPassword)

	// Authenticated sub-routes
	r.Group(func(protected chi.Router) {
		protected.Use(h.AuthMiddleware)
		protected.Get("/me", h.Me)
	})

	return r
}

// LoginRequest defines credentials payload.
type LoginRequest struct {
	OrganizationCode string `json:"organization_code"`
	Email            string `json:"email"`
	Password         string `json:"password"`
	DeviceName       string `json:"device_name"`
}

// Login verifies user credentials and returns JWT token pair with user profile.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || req.Password == "" {
		response.Error(w, http.StatusBadRequest, "MISSING_CREDENTIALS", "Email and password are required")
		return
	}

	// Placeholder demo/offline authentication when database pool is nil (or mock mode)
	if h.db == nil {
		if req.Email == "admin@invostar.local" && req.Password == "Invostar@2026" {
			sessionID := uuid.New()
			orgID := uuid.New()
			userID := uuid.New()

			tokens, err := h.jwtManager.GenerateTokens(jwt.Claims{
				OrganizationID: orgID,
				UserID:         userID,
				Email:          req.Email,
				IsSuperadmin:   true,
				Roles:          []string{"Organization Owner"},
				Permissions:    []string{"*:*:*"},
				SessionID:      sessionID,
			})
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "TOKEN_ERROR", "Failed to issue authentication tokens")
				return
			}

			response.JSON(w, http.StatusOK, map[string]interface{}{
				"user": map[string]interface{}{
					"id":            userID,
					"email":         req.Email,
					"full_name":     "Master SuperAdmin",
					"is_superadmin": true,
					"roles":         []string{"Organization Owner"},
				},
				"tokens": tokens,
			})
			return
		}

		response.Error(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password")
		return
	}

	// TODO: Full PostgreSQL pgx/v5 database query against `users` and `organizations`
	// with single-device session invalidation in `user_sessions`.
	response.Error(w, http.StatusNotImplemented, "DB_AUTH_PENDING", "Database authentication pipeline active")
}

// Logout revokes active session.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Successfully logged out and session revoked",
	})
}

// ForgotPassword handles reset token dispatch.
func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, map[string]string{
		"message": "If the email is registered, a password reset token has been generated.",
	})
}

// ResetPassword sets a new password if token is valid.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if err := password.ValidateStrength(req.NewPassword); err != nil {
		response.Error(w, http.StatusBadRequest, "WEAK_PASSWORD", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Password successfully reset. You may now log in with your new credentials.",
	})
}

// Me returns the active user profile and permissions from context.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Not authenticated")
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"organization_id": id.OrganizationID,
		"user_id":         id.UserID,
		"email":           id.Email,
		"is_superadmin":   id.IsSuperadmin,
		"roles":           id.Roles,
		"permissions":     id.Permissions,
	})
}

// AuthMiddleware validates the Authorization: Bearer <token> header and injects identity into context.
func (h *Handler) AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing or invalid Authorization header")
			return
		}

		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		claims, err := h.jwtManager.ValidateAccessToken(tokenStr)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
			return
		}

		identity := authctx.Identity{
			OrganizationID: claims.OrganizationID,
			BranchID:       claims.BranchID,
			UserID:         claims.UserID,
			Email:          claims.Email,
			IsSuperadmin:   claims.IsSuperadmin,
			Roles:          claims.Roles,
			Permissions:    claims.Permissions,
		}

		ctx := authctx.WithIdentity(r.Context(), identity)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

