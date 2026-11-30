package rbac_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
)

var seedPermRow = regexp.MustCompile(`^\s*\('([^']+)', '([^']+)', '([^']+)', '([^']+)', '([^']*)', '([^']*)'\)`)

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(raw)
}

func TestRegistryIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range rbac.Registry {
		if seen[p.Code] {
			t.Errorf("duplicate registry code %s", p.Code)
		}
		seen[p.Code] = true
		if p.Code != p.Domain+":"+p.Resource+":"+p.Action || strings.Count(p.Code, ":") != 2 {
			t.Errorf("%s is not <domain>:<resource>:<action> matching its fields", p.Code)
		}
		if p.Name == "" || p.Description == "" {
			t.Errorf("%s needs a name and description", p.Code)
		}
		if strings.Contains(p.Name+p.Description, "'") {
			t.Errorf("%s: name/description must not contain a single quote (seed parity parsing)", p.Code)
		}
	}
}

// Every `const X = "a:b:c"` in permissions.go must be in Registry and vice versa.
func TestConstantsMatchRegistry(t *testing.T) {
	src := readFile(t, "permissions.go")
	re := regexp.MustCompile(`(?m)^\t\w+\s+= "([a-z_]+:[a-z_]+:[a-z_]+)"$`)
	consts := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(src, -1) {
		if consts[m[1]] {
			t.Errorf("constant for %s declared twice", m[1])
		}
		consts[m[1]] = true
	}
	reg := map[string]bool{}
	for _, p := range rbac.Registry {
		reg[p.Code] = true
		if !consts[p.Code] {
			t.Errorf("registry entry %s has no constant", p.Code)
		}
	}
	for c := range consts {
		if !reg[c] {
			t.Errorf("constant %s is missing from rbac.Registry", c)
		}
	}
	if len(consts) == 0 {
		t.Fatal("no constants parsed from permissions.go")
	}
}

func TestRegistryMatchesSystemSeed(t *testing.T) {
	seed := readFile(t, "../../seeds/01_system_seed.sql")
	got := map[string]rbac.PermissionDef{}
	for _, line := range strings.Split(seed, "\n") {
		m := seedPermRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if _, dup := got[m[1]]; dup {
			t.Errorf("seed defines %s twice", m[1])
		}
		got[m[1]] = rbac.PermissionDef{Code: m[1], Domain: m[2], Resource: m[3], Action: m[4], Name: m[5], Description: m[6]}
	}
	if len(got) == 0 {
		t.Fatal("parsed no permission rows from seed 01")
	}
	for _, p := range rbac.Registry {
		s, ok := got[p.Code]
		if !ok {
			t.Errorf("seed 01 is missing %s", p.Code)
			continue
		}
		if s != p {
			t.Errorf("%s differs: seed=%+v registry=%+v", p.Code, s, p)
		}
		delete(got, p.Code)
	}
	for code := range got {
		t.Errorf("seed 01 contains %s which is not in rbac.Registry", code)
	}
}

func TestSystemRoleGrantsAreValid(t *testing.T) {
	reg := map[string]bool{}
	for _, p := range rbac.Registry {
		reg[p.Code] = true
	}
	if len(rbac.SystemRoles) != 5 || !rbac.SystemRoles[0].AllPermissions {
		t.Fatalf("expected 5 system roles with the Owner first, got %d", len(rbac.SystemRoles))
	}
	for _, r := range rbac.SystemRoles {
		seen := map[string]bool{}
		for _, g := range r.Grants {
			if !reg[g] {
				t.Errorf("role %s grants unknown permission %s", r.Name, g)
			}
			if seen[g] {
				t.Errorf("role %s grants %s twice", r.Name, g)
			}
			seen[g] = true
			if strings.Contains(g, "*") {
				t.Errorf("role %s must not grant a wildcard (%s)", r.Name, g)
			}
		}
		if r.AllPermissions && len(r.Grants) != 0 {
			t.Errorf("%s: AllPermissions roles must not list grants", r.Name)
		}
	}
}

func grantsOf(name string) map[string]bool {
	for _, r := range rbac.SystemRoles {
		if r.Name == name {
			m := map[string]bool{}
			for _, g := range r.Grants {
				m[g] = true
			}
			return m
		}
	}
	return nil
}

func TestSystemRoleGrantExpectations(t *testing.T) {
	cashier := grantsOf(rbac.RoleCashier)
	for _, p := range rbac.Registry {
		if p.Domain == "pos" && !cashier[p.Code] {
			t.Errorf("Cashier must hold every pos permission, missing %s", p.Code)
		}
	}
	for _, want := range []string{rbac.CrmCustomerView, rbac.ChatMessageView, rbac.ChatMessageSend, rbac.PosOrderView} {
		if !cashier[want] {
			t.Errorf("Cashier missing %s", want)
		}
	}
	for _, denied := range []string{rbac.AccountingJournalPost, rbac.RbacRoleManage, rbac.SettingsGeneralManage, rbac.CatalogPriceViewCost, rbac.ReportsAnalyticsView} {
		if cashier[denied] {
			t.Errorf("Cashier must not hold %s", denied)
		}
	}
	acct := grantsOf(rbac.RoleStaffAccountant)
	for _, p := range rbac.Registry {
		if p.Domain == "accounting" && !acct[p.Code] {
			t.Errorf("Staff Accountant must hold every accounting permission, missing %s", p.Code)
		}
	}
	if grantsOf(rbac.RoleStoreManager)[rbac.AccountingJournalPost] {
		t.Error("Store Manager must not post manual journals")
	}
	if grantsOf(rbac.RoleWarehouseSupervisor)[rbac.InvoicingInvoiceCreate] {
		t.Error("Warehouse Supervisor must not create invoices")
	}
}

// seed 02 carries the same grant table in SQL; the two must not drift.
func TestSeedEssentialRoleGrantsMatch(t *testing.T) {
	seed := readFile(t, "../../seeds/02_essential_seed.sql")
	re := regexp.MustCompile(`(?m)^\s*\('(Store Manager|Cashier|Warehouse Supervisor|Staff Accountant)', '([^']+)'\),?$`)
	got := map[string]map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(seed, -1) {
		if got[m[1]] == nil {
			got[m[1]] = map[string]bool{}
		}
		if got[m[1]][m[2]] {
			t.Errorf("seed 02 grants %s to %s twice", m[2], m[1])
		}
		got[m[1]][m[2]] = true
	}
	for _, r := range rbac.SystemRoles {
		if r.AllPermissions {
			continue
		}
		want := map[string]bool{}
		for _, g := range r.Grants {
			want[g] = true
			if !got[r.Name][g] {
				t.Errorf("seed 02 is missing grant %s -> %s", r.Name, g)
			}
		}
		var extra []string
		for g := range got[r.Name] {
			if !want[g] {
				extra = append(extra, g)
			}
		}
		sort.Strings(extra)
		if len(extra) > 0 {
			t.Errorf("seed 02 grants %s extra permissions %v", r.Name, extra)
		}
	}
}

func TestRequireAnyPermission(t *testing.T) {
	h := rbac.RequireAnyPermission(rbac.RbacRoleManage, rbac.RbacUserManage)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	do := func(id *authctx.Identity) int {
		req := httptest.NewRequest("GET", "/roles", nil)
		if id != nil {
			req = req.WithContext(authctx.WithIdentity(req.Context(), *id))
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := do(nil); c != http.StatusUnauthorized {
		t.Errorf("no identity: want 401, got %d", c)
	}
	if c := do(&authctx.Identity{OrganizationID: uuid.New(), Permissions: []string{rbac.PosCartView}}); c != http.StatusForbidden {
		t.Errorf("unrelated permission: want 403, got %d", c)
	}
	if c := do(&authctx.Identity{OrganizationID: uuid.New(), Permissions: []string{rbac.RbacUserManage}}); c != http.StatusOK {
		t.Errorf("second permission: want 200, got %d", c)
	}
	if c := do(&authctx.Identity{OrganizationID: uuid.New(), Permissions: []string{"rbac:*"}}); c != http.StatusOK {
		t.Errorf("wildcard: want 200, got %d", c)
	}
	if c := do(&authctx.Identity{OrganizationID: uuid.New(), IsSuperadmin: true}); c != http.StatusOK {
		t.Errorf("superadmin: want 200, got %d", c)
	}
}
