package reports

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
			"GET /dashboard":               any(rbac.ReportsAnalyticsView),
			"GET /sales/daily":             any(rbac.ReportsAnalyticsView),
			"GET /sales/tender":            any(rbac.ReportsAnalyticsView),
			"GET /sales/returns":           any(rbac.ReportsAnalyticsView),
			"GET /sales/hourly-heatmap":    any(rbac.ReportsAnalyticsView),
			"GET /ar/aging":                any(rbac.ReportsAnalyticsView),
			"GET /ar/statement":            any(rbac.ReportsAnalyticsView),
			"GET /ar/funnel":               any(rbac.ReportsAnalyticsView),
			"GET /ap/aging":                any(rbac.ReportsAnalyticsView),
			"GET /ap/3-way-match":          any(rbac.ReportsAnalyticsView),
			"GET /inventory/valuation":     any(rbac.ReportsAnalyticsView),
			"GET /inventory/low-stock":     any(rbac.ReportsAnalyticsView),
			"GET /inventory/batch-expiry":  any(rbac.ReportsAnalyticsView),
			"GET /inventory/abc":           any(rbac.ReportsAnalyticsView),
			"GET /tax/net-liability":       any(rbac.ReportsAnalyticsView),
			"GET /export":                  any(rbac.ReportsAnalyticsView),
			"POST /export/email":           any(rbac.ReportsAnalyticsView),
			"GET /sales/cashier-z":         any(rbac.ReportsAnalyticsView, rbac.PosSessionClose),
			"GET /financial/pnl":           any(rbac.AccountingReportFinancial),
			"GET /financial/balance-sheet": any(rbac.AccountingReportFinancial),
			"GET /audit/overrides":         any(rbac.AuditLogView),
			"GET /audit/cash-drawer":       any(rbac.AuditLogView),
		},
	}.Check(t, NewHandler(nil).Routes())
}
