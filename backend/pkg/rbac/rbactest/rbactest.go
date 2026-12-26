// Package rbactest checks that a router enforces exactly the permissions it is meant to.
package rbactest

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
)

// statusReachedHandler is reported when the handler ran and panicked.
const statusReachedHandler = 599

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// Routes classifies every route of a module router. Keys are "METHOD /chi/pattern", exactly as
// chi.Walk reports them.
type Routes struct {
	// Gated maps a route to the permissions that unlock it (holding any one is enough).
	Gated map[string][]string
	// Open lists routes any authenticated user of the organization may call.
	Open []string
	// Public lists routes that are deliberately reachable without any identity (for example an
	// inbound provider webhook). Their handlers must not depend on the request identity.
	Public []string
	// Superadmin lists routes that no permission unlocks. They are expected to refuse everyone
	// who is not a superadmin.
	Superadmin []string
}

// Check fails the test unless, for the given router (built without auth middleware, so identities
// come from the request context):
//   - every registered route is classified in r.Gated or r.Open, and every classified route exists;
//   - a gated route answers 403 to a user with no permissions and to one with an unrelated
//     permission, and lets each listed permission through;
//   - an open route never answers 403;
//   - nothing answers 200 to a request without an organization.
func (r Routes) Check(t *testing.T, router http.Handler) {
	t.Helper()
	open := map[string]bool{}
	for _, k := range r.Open {
		open[k] = true
	}
	public := map[string]bool{}
	for _, k := range r.Public {
		public[k] = true
	}

	super := map[string]bool{}
	for _, k := range r.Superadmin {
		super[k] = true
	}

	seen := map[string]bool{}
	var walked []string
	err := chi.Walk(router.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		key := method + " " + route
		seen[key] = true
		walked = append(walked, key)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(walked)

	for _, key := range walked {
		_, gated := r.Gated[key]
		classes := 0
		for _, in := range []bool{gated, open[key], public[key], super[key]} {
			if in {
				classes++
			}
		}
		if classes == 0 {
			t.Errorf("route %q is not classified: add it to Gated with its permission, or to Open or Public on purpose", key)
		}
		if classes > 1 {
			t.Errorf("route %q is classified more than once", key)
		}
	}
	for key := range r.Gated {
		if !seen[key] {
			t.Errorf("gated route %q does not exist (stale or mistyped)", key)
		}
	}
	for key := range open {
		if !seen[key] {
			t.Errorf("open route %q does not exist (stale or mistyped)", key)
		}
	}
	for key := range super {
		if !seen[key] {
			t.Errorf("superadmin route %q does not exist (stale or mistyped)", key)
		}
	}
	for key := range public {
		if !seen[key] {
			t.Errorf("public route %q does not exist (stale or mistyped)", key)
		}
	}

	for _, key := range walked {
		if perms, ok := r.Gated[key]; ok {
			call(t, router, key, identity(), http.StatusForbidden, "without any permission")
			call(t, router, key, identity("zz:unrelated:perm"), http.StatusForbidden, "with an unrelated permission")
			for _, p := range perms {
				callNot(t, router, key, identity(p), "with "+p, http.StatusUnauthorized, http.StatusForbidden)
			}
		} else if super[key] {
			call(t, router, key, identity(), http.StatusForbidden, "without any permission")
			call(t, router, key, identity("*:*:*"), http.StatusForbidden, "with every permission but not superadmin")
		} else if public[key] {
			callNot(t, router, key, nil, "without an identity", http.StatusUnauthorized)
		} else {
			callNot(t, router, key, identity(), "as a plain authenticated user", http.StatusUnauthorized, http.StatusForbidden)
		}
	}
}

func identity(perms ...string) *authctx.Identity {
	return &authctx.Identity{OrganizationID: uuid.New(), UserID: uuid.New(), Permissions: perms}
}

func serve(t *testing.T, router http.Handler, key string, id *authctx.Identity) (code int) {
	t.Helper()
	method, route, _ := strings.Cut(key, " ")
	path := pathParam.ReplaceAllString(route, "00000000-0000-0000-0000-000000000002")
	path = strings.ReplaceAll(path, "*", "x")
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	if id != nil {
		req = req.WithContext(authctx.WithIdentity(req.Context(), *id))
	}
	rec := httptest.NewRecorder()
	defer func() {
		// A handler that panics (for example on the nil database of these tests) has necessarily
		// passed the permission check, so it counts as "reached the handler", never as a denial.
		if recover() != nil {
			code = statusReachedHandler
		}
	}()
	router.ServeHTTP(rec, req)
	return rec.Code
}

func call(t *testing.T, router http.Handler, key string, id *authctx.Identity, want int, who string) {
	t.Helper()
	if got := serve(t, router, key, id); got != want {
		t.Errorf("%s %s: status %d, want %d", key, who, got, want)
	}
}

func callNot(t *testing.T, router http.Handler, key string, id *authctx.Identity, who string, banned ...int) {
	t.Helper()
	got := serve(t, router, key, id)
	for _, b := range banned {
		if got == b {
			t.Errorf("%s %s: status %d, want it to pass the permission check", key, who, got)
		}
	}
}
