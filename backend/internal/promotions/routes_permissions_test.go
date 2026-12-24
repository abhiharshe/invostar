package promotions

import (
	"net/http"
	"testing"

	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
)

func TestRoutePermissions(t *testing.T) {
	any := func(p ...string) []string { return p }
	manage := any(rbac.PromotionsPromotionManage)
	rbactest.Routes{
		// The POS evaluates promotions at checkout and the registry has no view key for them.
		Open: []string{"GET /", "GET /{id}", "GET /coupons", "POST /evaluate"},
		Gated: map[string][]string{
			"POST /": manage, "PUT /{id}": manage, "DELETE /{id}": manage,
			"POST /coupons": manage, "DELETE /coupons/{id}": manage,
		},
	}.Check(t, NewHandler(nil, func(next http.Handler) http.Handler { return next }).Routes())
}
