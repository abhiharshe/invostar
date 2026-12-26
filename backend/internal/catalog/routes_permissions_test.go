package catalog

import (
	"net/http"
	"testing"

	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
)

func TestRoutePermissions(t *testing.T) {
	any := func(p ...string) []string { return p }
	view, create := any(rbac.CatalogProductView), any(rbac.CatalogProductCreate)
	edit, del := any(rbac.CatalogProductEdit), any(rbac.CatalogProductDelete)
	rbactest.Routes{
		// Reference lookups that pickers across the app use.
		Open: []string{"GET /categories", "GET /categories/{id}", "GET /brands", "GET /uoms"},
		Gated: map[string][]string{
			"GET /products": view, "GET /products/{id}": view, "GET /barcode/{code}": view,
			"GET /import/template": view, "GET /groups": view, "GET /groups/{id}": view,

			"POST /categories": create, "PUT /categories/{id}": edit, "DELETE /categories/{id}": del,
			"POST /products": create, "POST /import": create, "PUT /products/{id}": edit,
			"POST /products/{id}/uoms": edit, "DELETE /products/{id}/uoms/{uomId}": edit,
			"DELETE /products/{id}":                      del,
			"POST /products/{id}/variants":               create,
			"PUT /products/{id}/variants/{variantId}":    edit,
			"DELETE /products/{id}/variants/{variantId}": del,
			"POST /groups":                               create, "PUT /groups/{id}": edit, "DELETE /groups/{id}": del,
		},
	}.Check(t, NewHandler(nil, nil, func(next http.Handler) http.Handler { return next }).Routes())
}
