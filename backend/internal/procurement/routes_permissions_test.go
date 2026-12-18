package procurement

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
			"GET /purchase-orders":                any(rbac.ProcurementPoView),
			"POST /purchase-orders":               any(rbac.ProcurementPoCreate),
			"GET /purchase-orders/{id}":           any(rbac.ProcurementPoView),
			"POST /purchase-orders/{id}/grn":      any(rbac.ProcurementGrnCreate),
			"GET /grns":                           any(rbac.ProcurementGrnView),
			"GET /vendor-bills":                   any(rbac.ProcurementBillView),
			"POST /vendor-bills":                  any(rbac.ProcurementBillRecord),
			"POST /vendor-bills/{id}/payments":    any(rbac.ProcurementBillRecord),
			"POST /vendor-bills/{id}/debit-notes": any(rbac.ProcurementDebitNoteCreate),
			"GET /debit-notes":                    any(rbac.ProcurementBillView),
			"GET /vendors":                        any(rbac.ProcurementVendorView),
			"POST /vendors":                       any(rbac.ProcurementVendorManage),
			"PUT /vendors/{id}":                   any(rbac.ProcurementVendorManage),
			"DELETE /vendors/{id}":                any(rbac.ProcurementVendorManage),
		},
	}.Check(t, NewHandler(nil).Routes())
}
