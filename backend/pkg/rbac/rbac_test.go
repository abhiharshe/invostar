package rbac_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		name     string
		required string
		held     []string
		expected bool
	}{
		{
			name:     "Exact match",
			required: "pos:cart:discount",
			held:     []string{"pos:cart:discount"},
			expected: true,
		},
		{
			name:     "Global wildcard *",
			required: "pos:cart:discount",
			held:     []string{"*"},
			expected: true,
		},
		{
			name:     "Global 3-star wildcard *:*:*",
			required: "accounting:journal:post",
			held:     []string{"*:*:*"},
			expected: true,
		},
		{
			name:     "Domain wildcard pos:*",
			required: "pos:cart:discount",
			held:     []string{"pos:*"},
			expected: true,
		},
		{
			name:     "Resource wildcard pos:cart:*",
			required: "pos:cart:price_override",
			held:     []string{"pos:cart:*"},
			expected: true,
		},
		{
			name:     "Resource wildcard mismatch",
			required: "inventory:stock:view",
			held:     []string{"pos:cart:*"},
			expected: false,
		},
		{
			name:     "Empty held permissions",
			required: "pos:cart:view",
			held:     nil,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rbac.Match(tt.required, tt.held)
			if got != tt.expected {
				t.Errorf("Match(%s, %v) = %v; expected %v", tt.required, tt.held, got, tt.expected)
			}
		})
	}
}

func TestRequirePermissionMiddleware(t *testing.T) {
	middleware := rbac.RequirePermission("pos:cart:void")
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	// Case 1: No identity in context -> 401
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest("POST", "/api/cart/void", nil)
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized, got %d", rec1.Code)
	}

	// Case 2: Identity without permission -> 403
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("POST", "/api/cart/void", nil)
	idNoPerm := authctx.Identity{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		Permissions:    []string{"pos:cart:view"},
	}
	req2 = req2.WithContext(authctx.WithIdentity(req2.Context(), idNoPerm))
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden, got %d", rec2.Code)
	}

	// Case 3: Identity with permission -> 200
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("POST", "/api/cart/void", nil)
	idWithPerm := authctx.Identity{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		Permissions:    []string{"pos:cart:void"},
	}
	req3 = req3.WithContext(authctx.WithIdentity(req3.Context(), idWithPerm))
	handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Errorf("expected 200 OK, got %d", rec3.Code)
	}

	// Case 4: Superadmin bypass -> 200
	rec4 := httptest.NewRecorder()
	req4 := httptest.NewRequest("POST", "/api/cart/void", nil)
	superID := authctx.Identity{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		IsSuperadmin:   true,
	}
	req4 = req4.WithContext(authctx.WithIdentity(req4.Context(), superID))
	handler.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK {
		t.Errorf("expected 200 OK for superadmin, got %d", rec4.Code)
	}
}

