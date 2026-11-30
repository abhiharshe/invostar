package rbac

import (
	"net/http"

	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/response"
)

// RequireAnyPermission enforces that the authenticated identity holds at least one of the given
// permissions. Use it for shared reads (e.g. GET /settings/roles needs rbac:role:manage OR
// rbac:user:manage because the user form lists roles).
func RequireAnyPermission(permissions ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := authctx.FromContext(r.Context())
			if !ok {
				response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
				return
			}

			if id.IsSuperadmin {
				next.ServeHTTP(w, r)
				return
			}

			for _, p := range permissions {
				if Match(p, id.Permissions) {
					next.ServeHTTP(w, r)
					return
				}
			}

			response.Error(w, http.StatusForbidden, "FORBIDDEN", "Insufficient permissions to perform this operation", map[string]any{
				"required_any_permission": permissions,
			})
		})
	}
}
