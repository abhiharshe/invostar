package billing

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
			"GET /invoices":                    any(rbac.InvoicingInvoiceView),
			"POST /invoices":                   any(rbac.InvoicingInvoiceCreate),
			"GET /invoices/{id}":               any(rbac.InvoicingInvoiceView),
			"PUT /invoices/{id}":               any(rbac.InvoicingInvoiceCreate),
			"POST /payments/allocate":          any(rbac.InvoicingPaymentRecord),
			"POST /invoices/{id}/payments":     any(rbac.InvoicingPaymentRecord),
			"POST /invoices/{id}/credit-notes": any(rbac.InvoicingCreditNoteCreate),
			"POST /invoices/{id}/cancel":       any(rbac.InvoicingInvoiceCancel),
			"GET /invoices/{id}/pdf-data":      any(rbac.InvoicingInvoiceView),
			"GET /quotations":                  any(rbac.InvoicingQuoteView),
			"POST /quotations":                 any(rbac.InvoicingQuoteCreate),
			"POST /quotations/{id}/convert":    any(rbac.InvoicingInvoiceCreate),
			"GET /credit-notes":                any(rbac.InvoicingInvoiceView),
			"GET /credit-notes/{id}":           any(rbac.InvoicingInvoiceView),
			"POST /credit-notes":               any(rbac.InvoicingCreditNoteCreate),
		},
	}.Check(t, NewHandler(nil).Routes())
}
