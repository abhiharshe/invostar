package tax

import (
	"testing"

	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
)

func TestRoutePermissions(t *testing.T) {
	any := func(p ...string) []string { return p }
	rbactest.Routes{
		Open: []string{},
		Gated: map[string][]string{
			"GET /categories":     any(rbac.TaxRateView),
			"POST /categories":    any(rbac.TaxRateManage),
			"GET /rates":          any(rbac.TaxRateView),
			"POST /rates":         any(rbac.TaxRateManage),
			"GET /groups":         any(rbac.TaxRateView),
			"POST /groups":        any(rbac.TaxRateManage),
			"PUT /rates/{id}":     any(rbac.TaxRateManage),
			"DELETE /rates/{id}":  any(rbac.TaxRateManage),
			"PUT /groups/{id}":    any(rbac.TaxRateManage),
			"DELETE /groups/{id}": any(rbac.TaxRateManage),
			"POST /calculate":     any(rbac.TaxRateView),
		},
	}.Check(t, NewHandler(nil).Routes())
}
