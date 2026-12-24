package crm_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/crm"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestCRMValidationAndRoutes(t *testing.T) {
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

	h := crm.NewHandler(nil, mockAuthMiddleware)
	r := h.Routes()

	t.Run("Create Customer validation error on empty name", func(t *testing.T) {
		body, _ := json.Marshal(crm.CreateCustomerRequest{
			CustomerType: "business",
			Name:         "",
		})
		req := httptest.NewRequest(http.MethodPost, "/customers", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request, got %d", w.Code)
		}
	})

	t.Run("Create Quotation validation error on missing customer", func(t *testing.T) {
		body, _ := json.Marshal(crm.CreateQuotationRequest{
			CustomerID: uuid.Nil,
			BranchID:   uuid.New(),
		})
		req := httptest.NewRequest(http.MethodPost, "/quotations", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request, got %d", w.Code)
		}
	})

	t.Run("Create Proforma validation error on missing branch", func(t *testing.T) {
		body := map[string]interface{}{
			"customer_id": uuid.New(),
			"branch_id":   uuid.Nil,
		}
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/proforma", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request, got %d", w.Code)
		}
	})

	t.Run("Record Advance Payment invalid negative amount", func(t *testing.T) {
		body := map[string]interface{}{
			"amount": -50.00,
		}
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/proforma/"+uuid.New().String()+"/advance-payment", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request, got %d", w.Code)
		}
	})

	t.Run("Update Quotation Status invalid status value", func(t *testing.T) {
		body := map[string]string{
			"status": "non_existent_status",
		}
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPatch, "/quotations/"+uuid.New().String()+"/status", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request, got %d", w.Code)
		}
	})
}

func TestUnauthenticatedCRMRequests(t *testing.T) {
	h := crm.NewHandler(nil, nil)
	r := h.Routes()

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/metrics"},
		{http.MethodGet, "/customers"},
		{http.MethodPost, "/customers"},
		{http.MethodGet, "/quotations"},
		{http.MethodPost, "/quotations"},
		{http.MethodGet, "/proforma"},
	}

	for _, rt := range routes {
		t.Run("Unauthenticated "+rt.method+" "+rt.path, func(t *testing.T) {
			req := httptest.NewRequest(rt.method, rt.path, nil)
			req = req.WithContext(context.Background())
			w := httptest.NewRecorder()

			r.ServeHTTP(w, req)

			if w.Code != http.StatusUnauthorized {
				t.Errorf("expected 401 Unauthorized, got %d for %s %s", w.Code, rt.method, rt.path)
			}
		})
	}
}
