package crm

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type quoteFixture struct {
	t      *testing.T
	pool   *pgxpool.Pool
	router http.Handler
	org    testdb.Org
	cust   uuid.UUID
	vari   uuid.UUID
	uom    uuid.UUID
}

func newQuoteFixture(t *testing.T) *quoteFixture {
	t.Helper()
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	v, u := org.NewVariant(t, "QT-SKU")
	return &quoteFixture{
		t: t, pool: pool, org: org, cust: org.NewCustomer(t), vari: v, uom: u,
		router: NewHandler(pool, func(next http.Handler) http.Handler { return next }).Routes(),
	}
}

func (f *quoteFixture) call(org testdb.Org, method, path string, body any) (int, json.RawMessage) {
	f.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			f.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: org.ID, UserID: org.UserID}))
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, req)
	var env struct {
		Data  json.RawMessage `json:"data"`
		Error struct{ Code string }
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &env)
	if rr.Code >= 400 {
		return rr.Code, json.RawMessage(`"` + env.Error.Code + `"`)
	}
	return rr.Code, env.Data
}

func (f *quoteFixture) line(qty, price string) map[string]any {
	return map[string]any{
		"variant_id": f.vari, "uom_id": f.uom, "uom_conversion_factor": 1,
		"quantity": json.Number(qty), "unit_price": json.Number(price), "discount_amount": 0, "tax_amount": 0,
	}
}

func (f *quoteFixture) body(items ...map[string]any) map[string]any {
	return map[string]any{
		"customer_id": f.cust, "branch_id": f.org.BranchID,
		"valid_until":     time.Now().AddDate(0, 0, 30).Format("2006-01-02"),
		"discount_amount": json.Number("10"), "tax_amount": json.Number("5"),
		"items": items,
	}
}

func (f *quoteFixture) create(items ...map[string]any) uuid.UUID {
	f.t.Helper()
	code, data := f.call(f.org, http.MethodPost, "/quotations", f.body(items...))
	if code != http.StatusCreated {
		f.t.Fatalf("create quotation: %d %s", code, data)
	}
	var q struct{ ID uuid.UUID }
	if err := json.Unmarshal(data, &q); err != nil {
		f.t.Fatal(err)
	}
	return q.ID
}

type savedQuote struct {
	Total decimal.Decimal
	Lines int
	Qty   decimal.Decimal
}

func (f *quoteFixture) saved(id uuid.UUID) savedQuote {
	f.t.Helper()
	var s savedQuote
	err := f.pool.QueryRow(context.Background(), `
		SELECT q.total_amount, (SELECT COUNT(*) FROM quotation_items WHERE quotation_id = q.id),
		       COALESCE((SELECT SUM(quantity) FROM quotation_items WHERE quotation_id = q.id), 0)
		FROM quotations q WHERE q.id = $1`, id).Scan(&s.Total, &s.Lines, &s.Qty)
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *quoteFixture) setStatus(id uuid.UUID, status string) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), `UPDATE quotations SET status = $2 WHERE id = $1`, id, status); err != nil {
		f.t.Fatal(err)
	}
}

func wantTotal(t *testing.T, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(decimal.RequireFromString(want)) {
		t.Fatalf("total = %s, want %s", got, want)
	}
}

func TestEditingAQuotationReplacesItsLinesAndTotals(t *testing.T) {
	f := newQuoteFixture(t)
	id := f.create(f.line("2", "50"), f.line("1", "20")) // gross 120, -10 +5
	wantTotal(t, f.saved(id).Total, "115")

	code, data := f.call(f.org, http.MethodPut, "/quotations/"+id.String(), f.body(f.line("3", "40")))
	if code != http.StatusOK {
		t.Fatalf("edit: %d %s", code, data)
	}
	s := f.saved(id)
	wantTotal(t, s.Total, "115") // 120 - 10 + 5
	if s.Lines != 1 || !s.Qty.Equal(decimal.NewFromInt(3)) {
		t.Fatalf("lines = %d qty = %s, want the one new line of 3", s.Lines, s.Qty)
	}

	var audits int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM audit_logs WHERE organization_id = $1 AND action = 'quotation.edit' AND resource_id = $2`, f.org.ID, id).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("audit rows = %d, want 1", audits)
	}
}

func TestAFailedEditLeavesTheQuotationAsItWas(t *testing.T) {
	f := newQuoteFixture(t)
	id := f.create(f.line("2", "50"))

	other := testdb.NewOrg(t, f.pool)
	foreignVariant, foreignUOM := other.NewVariant(t, "FOREIGN")
	bad := f.line("1", "10")
	bad["variant_id"], bad["uom_id"] = foreignVariant, foreignUOM

	code, data := f.call(f.org, http.MethodPut, "/quotations/"+id.String(), f.body(f.line("9", "99"), bad))
	if code != http.StatusBadRequest {
		t.Fatalf("a line from another organization: %d %s, want 400", code, data)
	}
	s := f.saved(id)
	wantTotal(t, s.Total, "95") // 100 - 10 + 5, untouched
	if s.Lines != 1 || !s.Qty.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("lines = %d qty = %s, want the original line", s.Lines, s.Qty)
	}
}

func TestOnlyDraftAndSentQuotationsCanBeEdited(t *testing.T) {
	f := newQuoteFixture(t)
	id := f.create(f.line("1", "100"))
	for _, status := range []string{"accepted", "rejected", "expired", "converted"} {
		f.setStatus(id, status)
		if code, data := f.call(f.org, http.MethodPut, "/quotations/"+id.String(), f.body(f.line("5", "5"))); code != http.StatusConflict {
			t.Fatalf("editing a %s quotation: %d %s, want 409", status, code, data)
		}
	}
	f.setStatus(id, "sent")
	if code, data := f.call(f.org, http.MethodPut, "/quotations/"+id.String(), f.body(f.line("5", "5"))); code != http.StatusOK {
		t.Fatalf("editing a sent quotation: %d %s, want 200", code, data)
	}
}

func TestQuotationInputIsValidated(t *testing.T) {
	f := newQuoteFixture(t)
	id := f.create(f.line("1", "100"))
	tooBig := f.body(f.line("1", "5"))
	tooBig["discount_amount"] = json.Number("6")
	cases := map[string]map[string]any{
		"no lines":             f.body(),
		"zero quantity":        f.body(f.line("0", "5")),
		"negative price":       f.body(f.line("1", "-5")),
		"discount above gross": tooBig,
	}
	for name, body := range cases {
		if code, _ := f.call(f.org, http.MethodPut, "/quotations/"+id.String(), body); code != http.StatusBadRequest {
			t.Errorf("%s on edit: %d, want 400", name, code)
		}
		if code, _ := f.call(f.org, http.MethodPost, "/quotations", body); code != http.StatusBadRequest {
			t.Errorf("%s on create: %d, want 400", name, code)
		}
	}
	wantTotal(t, f.saved(id).Total, "95")
}

func TestAQuotationForAnotherOrganizationsCustomerIsRefused(t *testing.T) {
	f := newQuoteFixture(t)
	other := testdb.NewOrg(t, f.pool)
	body := f.body(f.line("1", "10"))
	body["customer_id"] = other.NewCustomer(t)
	if code, data := f.call(f.org, http.MethodPost, "/quotations", body); code != http.StatusBadRequest {
		t.Fatalf("foreign customer: %d %s, want 400", code, data)
	}
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM quotations WHERE organization_id = $1`, f.org.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d quotations saved, want none", n)
	}
}

func TestAnotherOrganizationCannotEditOrMoveAQuotation(t *testing.T) {
	f := newQuoteFixture(t)
	id := f.create(f.line("1", "100"))
	other := testdb.NewOrg(t, f.pool)
	if code, _ := f.call(other, http.MethodPut, "/quotations/"+id.String(), f.body(f.line("1", "100"))); code != http.StatusNotFound {
		t.Fatalf("PUT from another organization: %d, want 404", code)
	}
	if code, _ := f.call(other, http.MethodPatch, "/quotations/"+id.String()+"/status", map[string]string{"status": "sent"}); code != http.StatusNotFound {
		t.Fatalf("PATCH from another organization: %d, want 404", code)
	}
	wantTotal(t, f.saved(id).Total, "95")
}

func TestQuotationStatusFollowsItsLifecycle(t *testing.T) {
	f := newQuoteFixture(t)
	id := f.create(f.line("1", "100"))
	move := func(to string) int {
		code, _ := f.call(f.org, http.MethodPatch, "/quotations/"+id.String()+"/status", map[string]string{"status": to})
		return code
	}
	steps := []struct {
		to   string
		want int
	}{
		{"accepted", http.StatusConflict}, // a draft must be sent first
		{"converted", http.StatusBadRequest},
		{"bogus", http.StatusBadRequest},
		{"sent", http.StatusOK},
		{"accepted", http.StatusOK},
		{"draft", http.StatusConflict}, // accepted is final
		{"rejected", http.StatusConflict},
	}
	for _, s := range steps {
		if got := move(s.to); got != s.want {
			t.Fatalf("-> %s: %d, want %d", s.to, got, s.want)
		}
	}

	id = f.create(f.line("1", "100"))
	for _, s := range []struct {
		to   string
		want int
	}{{"sent", 200}, {"expired", 200}, {"accepted", 409}, {"draft", 200}, {"rejected", 200}, {"draft", 200}} {
		if got := move(s.to); got != s.want {
			t.Fatalf("second quotation -> %s: %d, want %d", s.to, got, s.want)
		}
	}

	f.setStatus(id, "converted")
	if got := move("draft"); got != http.StatusConflict {
		t.Fatalf("converted -> draft: %d, want 409", got)
	}
}
