package inventory

import (
	"net/http"
	"testing"

	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
)

func TestRoutePermissions(t *testing.T) {
	any := func(p ...string) []string { return p }
	rbactest.Routes{
		Gated: map[string][]string{
			"GET /stock-matrix": any(rbac.InventoryStockView),
			"GET /batches":      any(rbac.InventoryStockView),
			"GET /ledger":       any(rbac.InventoryLedgerView),
			"GET /transfers": any(rbac.InventoryStockView, rbac.InventoryTransferCreate,
				rbac.InventoryTransferApprove, rbac.InventoryTransferReceive),
			"GET /stocktakes":               any(rbac.InventoryStocktakeManage),
			"GET /stocktakes/{id}":          any(rbac.InventoryStocktakeManage),
			"POST /stocktakes":              any(rbac.InventoryStocktakeManage),
			"PUT /stocktakes/{id}/counts":   any(rbac.InventoryStocktakeManage),
			"POST /stocktakes/{id}/submit":  any(rbac.InventoryStocktakeManage),
			"POST /stocktakes/{id}/approve": any(rbac.InventoryStocktakeManage),
			"POST /stocktakes/{id}/cancel":  any(rbac.InventoryStocktakeManage),
			"POST /adjustments":             any(rbac.InventoryAdjustCreate),
			"POST /transfers":               any(rbac.InventoryTransferCreate),
			"POST /transfers/{id}/dispatch": any(rbac.InventoryTransferApprove),
			"POST /transfers/{id}/receive":  any(rbac.InventoryTransferReceive),
		},
	}.Check(t, NewHandler(nil, func(next http.Handler) http.Handler { return next }).Routes())
}
