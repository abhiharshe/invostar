package authctx

import (
	"net/http"

	"github.com/invostar/invostar/pkg/response"
)

// RequireOrganization rejects a request that has no authenticated identity with an organization.
// Domain routers mount it right after the auth middleware so a handler can never run for an
// anonymous caller or fall back to some default tenant: it fails closed with 401.
func RequireOrganization(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := RequireOrganizationID(r.Context()); err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication with an organization is required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// StaticIdentityMiddleware injects a fixed identity into every request. It stands in for the real
// auth middleware in tests of handlers that run without a database.
func StaticIdentityMiddleware(identity Identity) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithIdentity(r.Context(), identity)))
		})
	}
}
