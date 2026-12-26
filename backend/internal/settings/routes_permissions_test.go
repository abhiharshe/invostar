package settings

import (
	"net/http"
	"testing"

	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
)

func TestRoutePermissions(t *testing.T) {
	any := func(p ...string) []string { return p }
	rbactest.Routes{
		Open: []string{
			"GET /organization", "GET /branding", "GET /branches", "GET /warehouses", "GET /registers", "GET /uoms",
		},
		Superadmin: []string{"GET /database/backup", "POST /database/backup"},
		Gated: map[string][]string{
			"PUT /organization": any(rbac.SettingsGeneralManage),

			"PUT /branding":                 any(rbac.SettingsGeneralManage),
			"PUT /branding/logos/{kind}":    any(rbac.SettingsGeneralManage),
			"DELETE /branding/logos/{kind}": any(rbac.SettingsGeneralManage),

			"POST /branches":        any(rbac.SettingsBranchManage),
			"PUT /branches/{id}":    any(rbac.SettingsBranchManage),
			"DELETE /branches/{id}": any(rbac.SettingsBranchManage),

			"POST /warehouses":        any(rbac.SettingsWarehouseManage),
			"PUT /warehouses/{id}":    any(rbac.SettingsWarehouseManage),
			"DELETE /warehouses/{id}": any(rbac.SettingsWarehouseManage),

			"POST /registers":        any(rbac.SettingsRegisterManage),
			"PUT /registers/{id}":    any(rbac.SettingsRegisterManage),
			"DELETE /registers/{id}": any(rbac.SettingsRegisterManage),

			"GET /roles":         any(rbac.RbacRoleManage, rbac.RbacUserManage),
			"POST /roles":        any(rbac.RbacRoleManage),
			"PUT /roles/{id}":    any(rbac.RbacRoleManage),
			"DELETE /roles/{id}": any(rbac.RbacRoleManage),
			"GET /permissions":   any(rbac.RbacRoleManage),

			"GET /users":         any(rbac.RbacUserManage),
			"POST /users":        any(rbac.RbacUserManage),
			"PUT /users/{id}":    any(rbac.RbacUserManage),
			"DELETE /users/{id}": any(rbac.RbacUserManage),

			"POST /uoms":        any(rbac.SettingsUomManage),
			"PUT /uoms/{id}":    any(rbac.SettingsUomManage),
			"DELETE /uoms/{id}": any(rbac.SettingsUomManage),

			"GET /fiscal-years":               any(rbac.AccountingFiscalYearManage, rbac.AccountingPeriodLock),
			"POST /fiscal-years":              any(rbac.AccountingFiscalYearManage),
			"PATCH /fiscal-periods/{id}/lock": any(rbac.AccountingPeriodLock),

			"GET /system": any(rbac.SettingsGeneralManage),
			"PUT /system": any(rbac.SettingsGeneralManage),

			"GET /audit-logs": any(rbac.AuditLogView),
		},
	}.Check(t, NewHandler(nil, func(next http.Handler) http.Handler { return next }).Routes())
}
