package procurement

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// Every route must refuse a request that carries no organization, and must never fall back to a
// default tenant.
func TestEveryRouteRejectsAnonymousRequests(t *testing.T) {
	var router http.Handler = NewHandler(nil).Routes()
	walked := 0
	err := chi.Walk(router.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		path := strings.NewReplacer("{id}", "00000000-0000-0000-0000-000000000002", "*", "x").Replace(route)
		path = regexpParams.ReplaceAllString(path, "00000000-0000-0000-0000-000000000002")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader("{}")))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status %d, want 401 without an identity", method, route, rec.Code)
		}
		walked++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if walked == 0 {
		t.Fatal("no routes walked")
	}
}

var regexpParams = regexp.MustCompile(`\{[^}]+\}`)
