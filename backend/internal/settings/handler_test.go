package settings_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/settings"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestSettingsRoutes(t *testing.T) {
	mockAuthMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := authctx.Identity{
				OrganizationID: uuid.MustParse("151ab9cd-c2ae-4c05-97c5-cc2f2a66d85f"),
				UserID:         uuid.MustParse("d32bb8e2-c9ed-4dba-a8b4-6f7be573e0eb"),
				Email:          "admin@invostar.local",
				IsSuperadmin:   true,
			}
			ctx := authctx.WithIdentity(r.Context(), id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	h := settings.NewHandler(nil, mockAuthMiddleware)
	router := h.Routes()

	tests := []struct {
		name           string
		method         string
		url            string
		body           string
		expectedStatus int
	}{
		{
			name:           "Permissions List without DB returns DB_ERROR",
			method:         "GET",
			url:            "/permissions",
			expectedStatus: http.StatusInternalServerError,
		},
		{
			name:           "Create Branch validation error on empty payload",
			method:         "POST",
			url:            "/branches",
			body:           `{}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Create Role validation error on empty name",
			method:         "POST",
			url:            "/roles",
			body:           `{"name":"","permissions":[]}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Create User validation error on missing password",
			method:         "POST",
			url:            "/users",
			body:           `{"email":"staff@invostar.io","full_name":"Staff User"}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Create Fiscal Year invalid date format",
			method:         "POST",
			url:            "/fiscal-years",
			body:           `{"name":"FY2026","start_date":"invalid-date","end_date":"2026-12-31"}`,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Toggle Period Lock invalid status",
			method:         "PATCH",
			url:            "/fiscal-periods/123/lock",
			body:           `{"status":"invalid_status"}`,
			expectedStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req *http.Request
			if tt.body != "" {
				req = httptest.NewRequest(tt.method, tt.url, strings.NewReader(tt.body))
				req.Header.Set("Content-Type", "application/json")
			} else {
				req = httptest.NewRequest(tt.method, tt.url, nil)
			}

			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d. Body: %s", tt.expectedStatus, w.Code, w.Body.String())
			}
		})
	}
}

func TestUnauthenticatedAccess(t *testing.T) {
	// Without identity in context
	h := settings.NewHandler(nil, nil)
	router := h.Routes()

	req := httptest.NewRequest("GET", "/organization", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401 Unauthorized for unauthenticated request, got %d", w.Code)
	}
}

func TestRolePrivilegeEscalationGuard(t *testing.T) {
	roleManagerMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := authctx.Identity{
				OrganizationID: uuid.MustParse("151ab9cd-c2ae-4c05-97c5-cc2f2a66d85f"),
				UserID:         uuid.MustParse("d32bb8e2-c9ed-4dba-a8b4-6f7be573e0eb"),
				Email:          "rolemanager@invostar.local",
				IsSuperadmin:   false,
				Permissions:    []string{"rbac:role:manage", "pos:cart:view"},
			}
			ctx := authctx.WithIdentity(r.Context(), id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	h := settings.NewHandler(nil, roleManagerMW)
	router := h.Routes()

	for _, tc := range []struct {
		name   string
		method string
		url    string
		body   string
	}{
		{
			name:   "CreateRole rejects unheld permission",
			method: "POST",
			url:    "/roles",
			body:   `{"name":"Escalated","permissions":["pos:cart:view","accounting:journal:post"]}`,
		},
		{
			name:   "CreateRole rejects wildcard escalation",
			method: "POST",
			url:    "/roles",
			body:   `{"name":"Wildcard","permissions":["*:*:*"]}`,
		},
		{
			name:   "UpdateRole rejects unheld permission",
			method: "PUT",
			url:    "/roles/11111111-1111-1111-1111-111111111111",
			body:   `{"name":"Escalated","permissions":["accounting:journal:post"]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.url, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("expected 403 Forbidden, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}
