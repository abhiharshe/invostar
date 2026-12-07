package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/billing"
	"github.com/invostar/invostar/internal/procurement"
	"github.com/invostar/invostar/internal/reports"
	"github.com/invostar/invostar/internal/support"
	"github.com/invostar/invostar/internal/tax"
	"github.com/invostar/invostar/internal/whatsapp"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestCORSMiddlewarePreflightWithCustomHeaders(t *testing.T) {
	handler := newCORSMiddleware("http://localhost:3000,http://127.0.0.1:3000", "development")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "content-type,x-branch-id,authorization")

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200 for preflight, got %d", rr.Code)
	}

	if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Errorf("expected Access-Control-Allow-Origin=http://localhost:3000, got %q", got)
	}

	if got := rr.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("expected Access-Control-Allow-Credentials=true, got %q", got)
	}

	allowHeaders := rr.Header().Get("Access-Control-Allow-Headers")
	for _, required := range []string{"X-Branch-ID", "Authorization", "Content-Type", "X-Correlation-ID"} {
		if !strings.Contains(allowHeaders, required) {
			t.Errorf("expected Access-Control-Allow-Headers to contain %q, got %q", required, allowHeaders)
		}
	}
}

func TestCORSMiddlewareProductionRejectsUnlistedOrigin(t *testing.T) {
	handler := newCORSMiddleware("https://app.invostar.io", "production")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/catalog/products", nil)
	req.Header.Set("Origin", "https://evil.example.com")

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected empty Access-Control-Allow-Origin for unlisted origin in production, got %q", got)
	}
}

func TestCORSMiddlewareDevelopmentAllowsLocalhostAnyPort(t *testing.T) {
	handler := newCORSMiddleware("http://localhost:3000", "development")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:3001")

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3001" {
		t.Errorf("expected Access-Control-Allow-Origin=http://localhost:3001, got %q", got)
	}
}

func TestGatewayEnforcesAuthOnAllCoreModules(t *testing.T) {
	mockAuthMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			// Like the real middleware, a valid token carries an organization.
			identity := authctx.Identity{OrganizationID: uuid.New(), UserID: uuid.New()}
			next.ServeHTTP(w, r.WithContext(authctx.WithIdentity(r.Context(), identity)))
		})
	}

	router := chi.NewRouter()

	billingH := billing.NewHandler(nil, mockAuthMiddleware)
	router.Mount("/api/v1/billing", billingH.Routes())

	procurementH := procurement.NewHandler(nil, mockAuthMiddleware)
	router.Mount("/api/v1/procurement", procurementH.Routes())

	taxH := tax.NewHandler(nil, mockAuthMiddleware)
	router.Mount("/api/v1/tax", taxH.Routes())

	accountingH := accounting.NewHandler(nil, mockAuthMiddleware)
	router.Mount("/api/v1/accounting", accountingH.Routes())

	reportsH := reports.NewHandler(nil, mockAuthMiddleware)
	router.Mount("/api/v1/reports", reportsH.Routes())

	whatsappH := whatsapp.NewHandler(nil, mockAuthMiddleware)
	router.Mount("/api/v1/whatsapp", whatsappH.Routes())

	supportH := support.NewHandler(nil, mockAuthMiddleware)
	router.Mount("/api/v1/support", supportH.Routes())

	protectedEndpoints := []string{
		"/api/v1/billing/invoices",
		"/api/v1/procurement/purchase-orders",
		"/api/v1/tax/categories",
		"/api/v1/accounting/accounts",
		"/api/v1/reports/dashboard",
		"/api/v1/whatsapp/messages",
		"/api/v1/support/tickets",
	}

	for _, endpoint := range protectedEndpoints {
		t.Run("Rejects_Unauthenticated_"+endpoint, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, endpoint, nil)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)

			if rr.Code != http.StatusUnauthorized {
				t.Errorf("expected endpoint %s to require auth (status 401), got %d", endpoint, rr.Code)
			}
		})

		t.Run("Allows_Authenticated_"+endpoint, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, endpoint, nil)
			req.Header.Set("Authorization", "Bearer valid_token_123")
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)

			if rr.Code == http.StatusUnauthorized {
				t.Errorf("expected endpoint %s to accept valid auth token, got 401", endpoint)
			}
		})
	}

	// Verify WhatsApp webhook endpoint remains publicly accessible
	t.Run("Public_WhatsApp_Webhook_Permitted", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/whatsapp/webhook?hub.mode=subscribe&hub.verify_token=invostar_wa_verify_secret_2026&hub.challenge=test_challenge", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code == http.StatusUnauthorized {
			t.Errorf("expected whatsapp webhook to be public, got 401 Unauthorized")
		}
	})
}
