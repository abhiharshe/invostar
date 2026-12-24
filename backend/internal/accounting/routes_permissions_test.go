package accounting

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
			"GET /accounts":                      any(rbac.AccountingJournalView),
			"POST /accounts":                     any(rbac.AccountingAccountManage),
			"GET /journal-entries":               any(rbac.AccountingJournalView),
			"POST /journal-entries":              any(rbac.AccountingJournalPost),
			"POST /journal-entries/{id}/reverse": any(rbac.AccountingJournalPost),
			"GET /trial-balance":                 any(rbac.AccountingReportFinancial),
			"GET /fiscal-years":                  any(rbac.AccountingJournalView),
			"POST /fiscal-years/{id}/close":      any(rbac.AccountingFiscalYearManage),
			"POST /fixed-assets":                 any(rbac.AccountingAssetManage),
			"GET /fixed-assets":                  any(rbac.AccountingAssetView),
			"POST /fixed-assets/{id}/depreciate": any(rbac.AccountingAssetManage),
			"POST /fixed-assets/{id}/dispose":    any(rbac.AccountingAssetManage),
		},
	}.Check(t, NewHandler(nil).Routes())
}
