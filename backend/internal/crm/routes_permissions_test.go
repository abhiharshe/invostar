package crm

import (
	"net/http"
	"testing"

	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
)

func TestRoutePermissions(t *testing.T) {
	any := func(p ...string) []string { return p }
	rbactest.Routes{
		Open: []string{},
		Gated: map[string][]string{
			"GET /metrics":                           any(rbac.CrmCustomerView),
			"GET /customers":                         any(rbac.CrmCustomerView),
			"POST /customers":                        any(rbac.CrmCustomerManage),
			"GET /customers/{id}":                    any(rbac.CrmCustomerView),
			"PUT /customers/{id}":                    any(rbac.CrmCustomerManage),
			"DELETE /customers/{id}":                 any(rbac.CrmCustomerManage),
			"GET /quotations":                        any(rbac.InvoicingQuoteView),
			"POST /quotations":                       any(rbac.InvoicingQuoteCreate),
			"GET /quotations/{id}":                   any(rbac.InvoicingQuoteView),
			"PUT /quotations/{id}":                   any(rbac.InvoicingQuoteUpdate),
			"PATCH /quotations/{id}/status":          any(rbac.InvoicingQuoteUpdate),
			"POST /quotations/{id}/convert-proforma": any(rbac.InvoicingProformaManage),
			"POST /quotations/{id}/convert-invoice":  any(rbac.InvoicingInvoiceCreate),
			"GET /proforma":                          any(rbac.InvoicingInvoiceView),
			"POST /proforma":                         any(rbac.InvoicingProformaManage),
			"GET /proforma/{id}":                     any(rbac.InvoicingInvoiceView),
			"POST /proforma/{id}/advance-payment":    any(rbac.InvoicingProformaManage),
			"POST /proforma/{id}/finalize":           any(rbac.InvoicingProformaManage),
		},
	}.Check(t, NewHandler(nil, func(next http.Handler) http.Handler { return next }).Routes())
}
