package pos

import (
	"net/http"
	"testing"

	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
)

func TestRoutePermissions(t *testing.T) {
	any := func(p ...string) []string { return p }
	rbactest.Routes{
		Gated: map[string][]string{
			"POST /sessions/open":      any(rbac.PosSessionOpen),
			"POST /sessions/close":     any(rbac.PosSessionClose),
			"POST /sessions/safe-drop": any(rbac.PosSessionSafeDrop),
			"GET /sessions/active":     any(rbac.PosCartView),
			"POST /orders":             any(rbac.PosOrderCreate),
			"GET /orders/{id}":         any(rbac.PosOrderView),
			"POST /sync/batch":         any(rbac.PosOrderCreate),

			"GET /orders":              any(rbac.PosOrderView),
			"POST /orders/{id}/return": any(rbac.PosReturnProcess),
		},
	}.Check(t, NewHandler(nil, func(next http.Handler) http.Handler { return next }).Routes())
}
