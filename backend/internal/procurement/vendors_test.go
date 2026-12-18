package procurement

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/shopspring/decimal"
)

func doJSON(t *testing.T, h http.Handler, method, path string, body any, org testdb.Org) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	id := org.Identity()
	id.IsSuperadmin = true // permission gating is covered by TestRoutePermissions
	req = req.WithContext(authctx.WithIdentity(req.Context(), id))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func dataOf(t *testing.T, rr *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var res map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	d, _ := res["data"].(map[string]any)
	return d
}

func TestVendorCRUDPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	orgA := testdb.NewOrg(t, pool)
	orgB := testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()

	// Validation
	for name, body := range map[string]map[string]any{
		"empty name":    {"name": "  "},
		"bad email":     {"name": "X", "email": "not-an-email"},
		"negative days": {"name": "X", "payment_terms_days": -1},
	} {
		if rr := doJSON(t, router, http.MethodPost, "/vendors", body, orgA); rr.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d: %s", name, rr.Code, rr.Body.String())
		}
	}

	// Create
	rr := doJSON(t, router, http.MethodPost, "/vendors", map[string]any{
		"name": " Acme Supply ", "tax_id": "TAX-1", "email": "a@acme.test", "phone": "555",
		"payment_terms_days": 45, "address": "1 Main St",
	}, orgA)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	v := dataOf(t, rr)
	id := v["id"].(string)
	if v["name"] != "Acme Supply" || v["address"] != "1 Main St" || v["is_active"] != true || v["payment_terms_days"].(float64) != 45 {
		t.Errorf("unexpected created vendor: %v", v)
	}

	// Update
	rr = doJSON(t, router, http.MethodPut, "/vendors/"+id, map[string]any{"name": "Acme Renamed", "tax_id": "TAX-2"}, orgA)
	if rr.Code != http.StatusOK {
		t.Fatalf("update: expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	v = dataOf(t, rr)
	if v["name"] != "Acme Renamed" || v["payment_terms_days"].(float64) != 45 {
		t.Errorf("update should keep omitted payment terms: %v", v)
	}

	// Tenant isolation: org B cannot update or deactivate org A's vendor
	if rr := doJSON(t, router, http.MethodPut, "/vendors/"+id, map[string]any{"name": "Hijack"}, orgB); rr.Code != http.StatusNotFound {
		t.Errorf("cross-tenant update: expected 404, got %d", rr.Code)
	}
	if rr := doJSON(t, router, http.MethodDelete, "/vendors/"+id, nil, orgB); rr.Code != http.StatusNotFound {
		t.Errorf("cross-tenant deactivate: expected 404, got %d", rr.Code)
	}
	var name string
	var active bool
	_ = pool.QueryRow(t.Context(), `SELECT name, is_active FROM vendors WHERE id = $1`, id).Scan(&name, &active)
	if name != "Acme Renamed" || !active {
		t.Errorf("org B altered org A vendor: %s active=%v", name, active)
	}
	if rr := doJSON(t, router, http.MethodPut, "/vendors/not-a-uuid", map[string]any{"name": "X"}, orgA); rr.Code != http.StatusBadRequest {
		t.Errorf("bad id: expected 400, got %d", rr.Code)
	}

	// Deactivate (soft) then list shows it inactive
	rr = doJSON(t, router, http.MethodDelete, "/vendors/"+id, nil, orgA)
	if rr.Code != http.StatusOK || dataOf(t, rr)["is_active"] != false {
		t.Fatalf("deactivate: got %d: %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, router, http.MethodGet, "/vendors", nil, orgA)
	var list struct {
		Data []map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &list)
	found := false
	for _, it := range list.Data {
		if it["id"] == id {
			found = it["is_active"] == false
		}
	}
	if !found {
		t.Errorf("deactivated vendor missing or still active in list")
	}
	rr = doJSON(t, router, http.MethodGet, "/vendors", nil, orgB)
	_ = json.Unmarshal(rr.Body.Bytes(), &list)
	for _, it := range list.Data {
		if it["id"] == id {
			t.Errorf("org B list leaked org A vendor")
		}
	}
}

func TestVendorBillAndDebitNoteValidationPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	orgA := testdb.NewOrg(t, pool)
	orgB := testdb.NewOrg(t, pool)
	vendorA := orgA.NewVendor(t)
	router := NewHandler(pool).Routes()

	// Cross-tenant vendor reference is rejected
	rr := doJSON(t, router, http.MethodPost, "/vendor-bills", CreateVendorBillRequest{
		VendorID: vendorA, BillNumber: "X-1", TotalAmount: decimal.NewFromInt(10),
	}, orgB)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("cross-tenant vendor bill: expected 400, got %d: %s", rr.Code, rr.Body.String())
	}
	// Zero total rejected
	rr = doJSON(t, router, http.MethodPost, "/vendor-bills", CreateVendorBillRequest{VendorID: vendorA, BillNumber: "X-2"}, orgA)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("zero-total bill: expected 400, got %d", rr.Code)
	}
	// Valid standalone bill
	rr = doJSON(t, router, http.MethodPost, "/vendor-bills", CreateVendorBillRequest{
		VendorID: vendorA, BillNumber: "X-3", TotalAmount: decimal.NewFromInt(100),
	}, orgA)
	if rr.Code != http.StatusCreated {
		t.Fatalf("bill: expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	billID := dataOf(t, rr)["id"].(string)

	// Debit note: invalid amount, cross-tenant bill
	if rr := doJSON(t, router, http.MethodPost, "/vendor-bills/"+billID+"/debit-notes", CreateDebitNoteRequest{Reason: "r"}, orgA); rr.Code != http.StatusBadRequest {
		t.Errorf("zero debit note: expected 400, got %d", rr.Code)
	}
	if rr := doJSON(t, router, http.MethodPost, "/vendor-bills/"+billID+"/debit-notes", CreateDebitNoteRequest{TotalAmount: decimal.NewFromInt(5), Reason: "r"}, orgB); rr.Code != http.StatusNotFound {
		t.Errorf("cross-tenant debit note: expected 404, got %d", rr.Code)
	}
	// Allocated debit note moves the bill to partially_paid
	if rr := doJSON(t, router, http.MethodPost, "/vendor-bills/"+billID+"/debit-notes", CreateDebitNoteRequest{TotalAmount: decimal.NewFromInt(30), Reason: "damaged", AllocateToBill: true}, orgA); rr.Code != http.StatusCreated {
		t.Fatalf("debit note: expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var status string
	_ = pool.QueryRow(t.Context(), `SELECT status FROM vendor_bills WHERE id = $1`, billID).Scan(&status)
	if status != "partially_paid" {
		t.Errorf("expected partially_paid after partial debit note, got %s", status)
	}
}
