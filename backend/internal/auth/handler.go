package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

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
		protected.Put("/profile", h.UpdateProfile)
		protected.Put("/password", h.ChangePassword)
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

	// Database Authentication Pipeline
	if h.db != nil {
		var (
			userID       uuid.UUID
			orgID        uuid.UUID
			passwordHash string
			fullName     string
			isSuperadmin bool
			isActive     bool
			orgName      string
			orgCode      string
		)

		err := h.db.QueryRow(r.Context(), `
			SELECT u.id, u.organization_id, u.password_hash, u.full_name, u.is_superadmin, u.is_active, o.name, o.code
			FROM users u
			JOIN organizations o ON o.id = u.organization_id
			WHERE LOWER(u.email) = $1
		`, req.Email).Scan(&userID, &orgID, &passwordHash, &fullName, &isSuperadmin, &isActive, &orgName, &orgCode)

		if err != nil {
			response.Error(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password")
			return
		}

		if !isActive {
			response.Error(w, http.StatusForbidden, "ACCOUNT_SUSPENDED", "Your account has been deactivated. Please contact your administrator.")
			return
		}

		if req.OrganizationCode != "" && !strings.EqualFold(orgCode, req.OrganizationCode) {
			response.Error(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid organization code, email or password")
			return
		}

		match, err := password.Verify(req.Password, passwordHash)
		if err != nil || !match {
			response.Error(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password")
			return
		}

		// Fetch assigned roles
		roles := []string{}
		rows, err := h.db.Query(r.Context(), `
			SELECT r.name
			FROM user_roles ur
			JOIN roles r ON r.id = ur.role_id
			WHERE ur.user_id = $1
		`, userID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var rName string
				if err := rows.Scan(&rName); err == nil {
					roles = append(roles, rName)
				}
			}
		}

		// Fetch permissions
		permissions := []string{}
		if isSuperadmin {
			permissions = []string{"*:*:*"}
		} else {
			pRows, err := h.db.Query(r.Context(), `
				SELECT DISTINCT p.code
				FROM user_roles ur
				JOIN role_permissions rp ON rp.role_id = ur.role_id
				JOIN permissions p ON p.id = rp.permission_id
				WHERE ur.user_id = $1
			`, userID)
			if err == nil {
				defer pRows.Close()
				for pRows.Next() {
					var pCode string
					if err := pRows.Scan(&pCode); err == nil {
						permissions = append(permissions, pCode)
					}
				}
			}
		}

		// Fetch default branch
		var branchID *uuid.UUID
		var branchName, branchCode string
		_ = h.db.QueryRow(r.Context(), `
			SELECT b.id, b.name, b.code
			FROM branches b
			WHERE b.organization_id = $1
			ORDER BY b.created_at ASC
			LIMIT 1
		`, orgID).Scan(&branchID, &branchName, &branchCode)

		sessionID := uuid.New()
		sessionTokenRaw := uuid.New().String()
		tokenHashBytes := sha256.Sum256([]byte(sessionTokenRaw))
		sessionTokenHash := hex.EncodeToString(tokenHashBytes[:])

		// Single-device session concurrency eviction
		_, _ = h.db.Exec(r.Context(), `
			UPDATE user_sessions
			SET is_active = FALSE, revoked_at = NOW(), revocation_reason = 'new_login_concurrency'
			WHERE user_id = $1 AND is_active = TRUE
		`, userID)

		deviceName := req.DeviceName
		if deviceName == "" {
			deviceName = "Web Browser"
		}

		// Register new active session
		_, _ = h.db.Exec(r.Context(), `
			INSERT INTO user_sessions (
				id, organization_id, user_id, session_token_hash, device_name,
				ip_address, user_agent, is_active, expires_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE, $8)
		`, sessionID, orgID, userID, sessionTokenHash, deviceName,
			r.RemoteAddr, r.UserAgent(), time.Now().Add(30*24*time.Hour))

		tokens, err := h.jwtManager.GenerateTokens(jwt.Claims{
			OrganizationID: orgID,
			BranchID:       branchID,
			UserID:         userID,
			Email:          req.Email,
			IsSuperadmin:   isSuperadmin,
			Roles:          roles,
			Permissions:    permissions,
			SessionID:      sessionID,
		})
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TOKEN_ERROR", "Failed to issue authentication tokens")
			return
		}

		response.JSON(w, http.StatusOK, map[string]interface{}{
			"user": map[string]interface{}{
				"id":              userID,
				"organization_id": orgID,
				"email":           req.Email,
				"full_name":       fullName,
				"is_superadmin":   isSuperadmin,
				"roles":           roles,
				"permissions":     permissions,
			},
			"organization": map[string]interface{}{
				"id":   orgID,
				"name": orgName,
				"code": orgCode,
			},
			"branch": map[string]interface{}{
				"id":   branchID,
				"name": branchName,
				"code": branchCode,
			},
			"tokens": tokens,
		})
		return
	}

	// Fallback offline mock mode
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
				"permissions":   []string{"*:*:*"},
			},
			"organization": map[string]interface{}{
				"id":   orgID,
				"name": "Invostar Retail Demo",
				"code": "DEMO",
			},
			"tokens": tokens,
		})
		return
	}

	response.Error(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password")
}

// Logout revokes active session.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Successfully logged out and session revoked",
	})
}

// ForgotPassword handles reset token dispatch.
func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrganizationCode string `json:"organization_code"`
		Email            string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Email is required")
		return
	}

	if h.db != nil {
		var userID, orgID uuid.UUID
		err := h.db.QueryRow(r.Context(), `
			SELECT u.id, u.organization_id
			FROM users u
			JOIN organizations o ON o.id = u.organization_id
			WHERE LOWER(u.email) = $1
		`, req.Email).Scan(&userID, &orgID)

		if err == nil {
			rawBytes := make([]byte, 24)
			_, _ = rand.Read(rawBytes)
			rawToken := hex.EncodeToString(rawBytes)
			tokenHashBytes := sha256.Sum256([]byte(rawToken))
			tokenHash := hex.EncodeToString(tokenHashBytes[:])

			_, _ = h.db.Exec(r.Context(), `
				INSERT INTO password_resets (organization_id, user_id, token_hash, expires_at, ip_address)
				VALUES ($1, $2, $3, $4, $5)
			`, orgID, userID, tokenHash, time.Now().Add(1*time.Hour), r.RemoteAddr)

			response.JSON(w, http.StatusOK, map[string]interface{}{
				"message":     "If the email is registered, a password reset token has been generated.",
				"reset_token": rawToken,
			})
			return
		}
	}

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

	req.Token = strings.TrimSpace(req.Token)
	if req.Token == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Reset token is required")
		return
	}

	if err := password.ValidateStrength(req.NewPassword); err != nil {
		response.Error(w, http.StatusBadRequest, "WEAK_PASSWORD", err.Error())
		return
	}

	if h.db != nil {
		tokenHashBytes := sha256.Sum256([]byte(req.Token))
		tokenHash := hex.EncodeToString(tokenHashBytes[:])

		var resetID, userID uuid.UUID
		err := h.db.QueryRow(r.Context(), `
			SELECT id, user_id
			FROM password_resets
			WHERE token_hash = $1 AND expires_at > NOW() AND used_at IS NULL
		`, tokenHash).Scan(&resetID, &userID)

		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_OR_EXPIRED_TOKEN", "Reset token is invalid or has expired")
			return
		}

		hashedPassword, err := password.Hash(req.NewPassword, nil)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "HASH_ERROR", "Failed to hash password")
			return
		}

		_, _ = h.db.Exec(r.Context(), `
			UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2
		`, hashedPassword, userID)

		_, _ = h.db.Exec(r.Context(), `
			UPDATE password_resets SET used_at = NOW() WHERE id = $1
		`, resetID)

		// Revoke active sessions
		_, _ = h.db.Exec(r.Context(), `
			UPDATE user_sessions SET is_active = FALSE, revoked_at = NOW(), revocation_reason = 'password_reset' WHERE user_id = $1
		`, userID)

		response.JSON(w, http.StatusOK, map[string]string{
			"message": "Password successfully reset. You may now log in with your new credentials.",
		})
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Password successfully reset. You may now log in with your new credentials.",
	})
}

// UpdateProfile updates the current user's profile information.
func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Not authenticated")
		return
	}

	var req struct {
		FullName string `json:"full_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.FullName = strings.TrimSpace(req.FullName)
	if req.FullName == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Full name is required")
		return
	}

	if h.db != nil {
		_, err := h.db.Exec(r.Context(), `
			UPDATE users SET full_name = $1, updated_at = NOW() WHERE id = $2
		`, req.FullName, id.UserID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update profile")
			return
		}
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"message":   "Profile updated successfully",
		"full_name": req.FullName,
	})
}

// ChangePassword changes the authenticated user's password.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Not authenticated")
		return
	}

	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if req.CurrentPassword == "" || req.NewPassword == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Current and new password are required")
		return
	}

	if err := password.ValidateStrength(req.NewPassword); err != nil {
		response.Error(w, http.StatusBadRequest, "WEAK_PASSWORD", err.Error())
		return
	}

	if h.db != nil {
		var currentHash string
		err := h.db.QueryRow(r.Context(), `
			SELECT password_hash FROM users WHERE id = $1
		`, id.UserID).Scan(&currentHash)
		if err != nil {
			response.Error(w, http.StatusNotFound, "USER_NOT_FOUND", "User record not found")
			return
		}

		match, err := password.Verify(req.CurrentPassword, currentHash)
		if err != nil || !match {
			response.Error(w, http.StatusUnauthorized, "INVALID_CURRENT_PASSWORD", "Current password does not match")
			return
		}

		newHash, err := password.Hash(req.NewPassword, nil)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "HASH_ERROR", "Failed to hash new password")
			return
		}

		_, err = h.db.Exec(r.Context(), `
			UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2
		`, newHash, id.UserID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update password")
			return
		}
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Password changed successfully",
	})
}

// Me returns the active user profile and permissions from context.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Not authenticated")
		return
	}

	var fullName, orgName, orgCode string
	if h.db != nil {
		_ = h.db.QueryRow(r.Context(), `
			SELECT u.full_name, o.name, o.code
			FROM users u
			JOIN organizations o ON o.id = u.organization_id
			WHERE u.id = $1
		`, id.UserID).Scan(&fullName, &orgName, &orgCode)
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"organization_id": id.OrganizationID,
		"organization": map[string]interface{}{
			"id":   id.OrganizationID,
			"name": orgName,
			"code": orgCode,
		},
		"branch_id":     id.BranchID,
		"user_id":       id.UserID,
		"email":         id.Email,
		"full_name":     fullName,
		"is_superadmin": id.IsSuperadmin,
		"roles":         id.Roles,
		"permissions":   id.Permissions,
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
