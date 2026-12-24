package authctx

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestRequireOrganization(t *testing.T) {
	called := false
	h := RequireOrganization(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))

	cases := []struct {
		name     string
		identity *Identity
		want     int
		wantCall bool
	}{
		{"no identity", nil, http.StatusUnauthorized, false},
		{"identity without organization", &Identity{UserID: uuid.New()}, http.StatusUnauthorized, false},
		{"identity with organization", &Identity{OrganizationID: uuid.New()}, http.StatusNoContent, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.identity != nil {
				req = req.WithContext(WithIdentity(req.Context(), *tc.identity))
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want || called != tc.wantCall {
				t.Fatalf("status=%d called=%v, want status=%d called=%v", rec.Code, called, tc.want, tc.wantCall)
			}
		})
	}
}
