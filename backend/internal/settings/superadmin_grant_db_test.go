package settings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

// Managing users must not be enough to make a superadmin, who can download the whole database.
func TestCreateUser_OnlySuperadminCanMakeSuperadmin(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	h := NewHandler(pool, nil)
	email := "escalate-" + uuid.NewString() + "@example.test"
	body := `{"email":"` + email + `","password":"Sup3r-Secret!","full_name":"E","is_superadmin":true}`
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body))
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{
		OrganizationID: org.ID, UserID: uuid.New(), Permissions: []string{"rbac:user:manage"}}))
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d %s", rr.Code, rr.Body.String())
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email = $1`, email).Scan(&n); err != nil || n != 0 {
		t.Fatalf("user was created: %d (%v)", n, err)
	}
}
