package rbac

import (
	"net/http"
	"strings"

	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/response"
)

// Match evaluates whether a required permission pattern matches any held permission.
// Supports full wildcard (*), domain wildcards (pos:*), and domain:resource wildcards (pos:cart:*).
func Match(required string, held []string) bool {
	if len(held) == 0 {
		return false
	}

	reqParts := strings.Split(required, ":")

	for _, p := range held {
		if p == "*" || p == "*:*:*" {
			return true
		}
		if p == required {
			return true
		}

		parts := strings.Split(p, ":")
		// Check prefix matches e.g. pos:* or pos:cart:*
		if len(parts) == 2 && parts[1] == "*" {
			if len(reqParts) >= 1 && reqParts[0] == parts[0] {
				return true
			}
		}
		if len(parts) == 3 {
			match0 := parts[0] == "*" || (len(reqParts) >= 1 && parts[0] == reqParts[0])
			match1 := parts[1] == "*" || (len(reqParts) >= 2 && parts[1] == reqParts[1])
			match2 := parts[2] == "*" || (len(reqParts) >= 3 && parts[2] == reqParts[2])

			if match0 && match1 && match2 {
				return true
			}
		}
	}

	return false
}

// RequirePermission HTTP middleware enforces that the authenticated identity holds the required permission.
func RequirePermission(requiredPermission string) func(http.Handler) http.Handler {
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

			if !Match(requiredPermission, id.Permissions) {
				response.Error(w, http.StatusForbidden, "FORBIDDEN", "Insufficient permissions to perform this operation", map[string]string{
					"required_permission": requiredPermission,
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

