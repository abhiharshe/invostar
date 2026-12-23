package reports

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/shopspring/decimal"
)

func TestReportExportEmailIsForTheOrganizationsUsers(t *testing.T) {
	f := newReportFixture(t)
	org := testdb.NewOrg(t, f.pool)
	other := testdb.NewOrg(t, f.pool)
	send := func(to, report string, want int) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"to": to, "report_type": report})
		req := httptest.NewRequest(http.MethodPost, "/export/email", bytes.NewReader(body))
		req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: org.ID, UserID: org.UserID}))
		rr := httptest.NewRecorder()
		f.router.ServeHTTP(rr, req)
		if rr.Code != want {
			t.Errorf("%s to %s: %d, want %d: %s", report, to, rr.Code, want, rr.Body.String())
		}
	}
	mine := "cashier+" + org.Code + "@test.local"
	send("stranger@example.test", "low_stock", http.StatusUnprocessableEntity)
	send("cashier+"+other.Code+"@test.local", "low_stock", http.StatusUnprocessableEntity)
	send(mine, "nonsense", http.StatusBadRequest)
	send(mine, "abc", http.StatusAccepted)
	var body string
	if err := f.pool.QueryRow(context.Background(), `SELECT body_text FROM email_outbox WHERE organization_id=$1`, org.ID).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "Visit Invostar Reports") {
		t.Errorf("ABC export has no data: %q", body)
	}
}

func TestReportsAddDocumentsUpInBaseCurrency(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	org := testdb.NewOrg(t, f.pool)
	customer := org.NewCustomer(t)
	vendor := org.NewVendor(t)

	f.invoice(org, customer, "BASE", "issued", "100", "100", -10)
	id := f.invoice(org, customer, "EUR", "partially_paid", "100", "60", -10)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE invoices SET currency_code='EUR', exchange_rate=2, tax_amount=10 WHERE id=$1`, id)
	exec(`INSERT INTO invoice_payments (organization_id, invoice_id, payment_number, amount, payment_method) VALUES ($1,$2,'P-1',40,'cash')`, org.ID, id)
	exec(`INSERT INTO vendor_bills (organization_id, vendor_id, bill_number, due_date, total_amount, currency_code, exchange_rate, status)
		VALUES ($1,$2,'B-1',CURRENT_DATE,50,'EUR',2,'unpaid')`, org.ID, vendor)

	var aging []struct {
		Buckets struct {
			Total decimal.Decimal `json:"total_outstanding"`
		} `json:"buckets"`
	}
	raw := f.get(org, "/ar/aging")
	if err := json.Unmarshal(raw, &aging); err != nil || len(aging) != 1 {
		t.Fatalf("aging: %v %s", err, raw)
	}
	wantDec(t, "AR", aging[0].Buckets.Total, "220") // 100 + 60*2
	raw = f.get(org, "/ap/aging")
	if err := json.Unmarshal(raw, &aging); err != nil || len(aging) != 1 {
		t.Fatalf("ap aging: %v %s", err, raw)
	}
	wantDec(t, "AP", aging[0].Buckets.Total, "100")

	var st struct {
		Closing float64 `json:"closing_balance"`
	}
	_ = json.Unmarshal(f.get(org, "/ar/statement?customer_id="+customer.String()), &st)
	if st.Closing != 220 { // 100 + 200 - 80
		t.Errorf("statement closing = %v, want 220", st.Closing)
	}
	wantDec(t, "uncollected AR", dec(t, f.get(org, "/dashboard"), "uncollected_ar"), "220")
}
