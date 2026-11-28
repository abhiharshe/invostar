package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// These tests run the real handler against Postgres inside a dedicated throwaway organization
// that is deleted on cleanup, so they never touch other tenants' data. They run only when
// DATABASE_URL is set, and fail (not skip) if it is set but unusable.

type billingFixture struct {
	pool       *pgxpool.Pool
	router     http.Handler
	orgID      uuid.UUID
	branchID   uuid.UUID
	warehouse  uuid.UUID
	customerID uuid.UUID
	variantID  uuid.UUID
	uomID      uuid.UUID
}

func newBillingFixture(t *testing.T) *billingFixture {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set: skipping Postgres posting test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("DATABASE_URL is set but pool creation failed: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("DATABASE_URL is set but database is unreachable: %v", err)
	}

	f := &billingFixture{pool: pool}
	if err := pool.QueryRow(ctx, `SELECT v.id, v.id FROM product_variants v LIMIT 1`).Scan(&f.variantID, &f.variantID); err != nil {
		t.Skipf("no product variant available (run seeds/03_demo_retail_catalog.sql): %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM uoms LIMIT 1`).Scan(&f.uomID); err != nil {
		t.Skipf("no UOM available (run seeds/01_system_seed.sql): %v", err)
	}

	code := "BT-" + uuid.NewString()
	must := func(err error, what string) {
		t.Helper()
		if err != nil {
			t.Fatalf("fixture %s: %v", what, err)
		}
	}
	must(pool.QueryRow(ctx, `INSERT INTO organizations (name, code) VALUES ('Billing Test Org', $1) RETURNING id`, code).Scan(&f.orgID), "org")
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM journal_entries WHERE organization_id=$1`, f.orgID)
		_, _ = pool.Exec(bg, `DELETE FROM invoice_payments WHERE organization_id=$1`, f.orgID)
		_, _ = pool.Exec(bg, `DELETE FROM invoice_items WHERE invoice_id IN (SELECT id FROM invoices WHERE organization_id=$1)`, f.orgID)
		_, _ = pool.Exec(bg, `DELETE FROM invoices WHERE organization_id=$1`, f.orgID)
		if _, err := pool.Exec(bg, `DELETE FROM organizations WHERE id=$1`, f.orgID); err != nil {
			t.Errorf("cleanup: could not delete test org %s: %v", f.orgID, err)
		}
	})
	must(pool.QueryRow(ctx, `INSERT INTO branches (organization_id, name, code) VALUES ($1,'B','BR1') RETURNING id`, f.orgID).Scan(&f.branchID), "branch")
	must(pool.QueryRow(ctx, `INSERT INTO warehouses (organization_id, name, code) VALUES ($1,'W','WH1') RETURNING id`, f.orgID).Scan(&f.warehouse), "warehouse")
	must(pool.QueryRow(ctx, `INSERT INTO customers (organization_id, name) VALUES ($1,'Cust') RETURNING id`, f.orgID).Scan(&f.customerID), "customer")
	for _, a := range accounting.StandardChart {
		_, err := pool.Exec(ctx, `INSERT INTO accounts (organization_id, account_number, name, account_type) VALUES ($1,$2,$3,$4)`,
			f.orgID, a.Number, a.Name, string(a.Type))
		must(err, "account "+a.Number)
	}

	f.router = NewHandler(pool).Routes()
	return f
}

func (f *billingFixture) call(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{OrganizationID: f.orgID, UserID: uuid.New()}))
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, req)
	return rr
}

func (f *billingFixture) createInvoice(t *testing.T, discount string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	rr := f.call(t, http.MethodPost, "/invoices", CreateInvoiceRequest{
		BranchID: f.branchID, WarehouseID: f.warehouse, CustomerID: f.customerID, PaymentTermsDays: 15,
		Items: []CreateInvoiceLineItem{{
			VariantID: f.variantID, SKU: "SKU-1", ProductName: "Item", UOMID: f.uomID, UOMCode: "PCS",
			UOMConversionFactor: decimal.NewFromInt(1), Quantity: decimal.NewFromInt(5),
			UnitPrice: decimal.NewFromInt(50), DiscountAmount: decimal.RequireFromString(discount),
			TaxRatePercent: decimal.NewFromInt(5),
		}},
	})
	var res struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	return rr, res.Data.ID
}

type jLine struct {
	acct          string
	debit, credit decimal.Decimal
}

func (f *billingFixture) journalFor(t *testing.T, refType string, refID string) []jLine {
	t.Helper()
	rows, err := f.pool.Query(context.Background(), `
		SELECT a.account_number, jl.debit, jl.credit
		FROM journal_entries je
		JOIN journal_lines jl ON jl.journal_entry_id = je.id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND je.reference_type = $2 AND je.reference_id = $3
		ORDER BY a.account_number`, f.orgID, refType, refID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []jLine
	for rows.Next() {
		var l jLine
		if err := rows.Scan(&l.acct, &l.debit, &l.credit); err != nil {
			t.Fatal(err)
		}
		out = append(out, l)
	}
	return out
}

func sumLines(ls []jLine) (d, c decimal.Decimal) {
	for _, l := range ls {
		d, c = d.Add(l.debit), c.Add(l.credit)
	}
	return
}

func TestInvoiceWithDiscountPostsBalancedJournal(t *testing.T) {
	f := newBillingFixture(t)

	// 5 x 50 = 250 gross, 25 discount => 225 net, 5% tax = 11.25, total 236.25
	rr, invID := f.createInvoice(t, "25")
	if rr.Code != http.StatusCreated {
		t.Fatalf("create invoice: %d %s", rr.Code, rr.Body.String())
	}

	lines := f.journalFor(t, "invoice", invID)
	d, c := sumLines(lines)
	if len(lines) != 3 || !d.Equal(c) || !d.Equal(decimal.RequireFromString("236.25")) {
		t.Fatalf("journal not balanced/complete: lines=%+v debit=%s credit=%s", lines, d, c)
	}
	want := map[string][2]string{ // account -> {debit, credit}
		accounting.AcctReceivable:      {"236.25", "0"},
		accounting.AcctB2BRevenue:      {"0", "225"},
		accounting.AcctSalesTaxPayable: {"0", "11.25"},
	}
	for _, l := range lines {
		w, ok := want[l.acct]
		if !ok || !l.debit.Equal(decimal.RequireFromString(w[0])) || !l.credit.Equal(decimal.RequireFromString(w[1])) {
			t.Errorf("account %s: debit=%s credit=%s, want %v", l.acct, l.debit, l.credit, w)
		}
	}
}

func TestInvoiceFailsAndRollsBackWhenTaxAccountMissing(t *testing.T) {
	f := newBillingFixture(t)
	if _, err := f.pool.Exec(context.Background(), `DELETE FROM accounts WHERE organization_id=$1 AND account_number=$2`, f.orgID, accounting.AcctSalesTaxPayable); err != nil {
		t.Fatal(err)
	}

	rr, _ := f.createInvoice(t, "0")
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("want 500 when the tax account is missing, got %d: %s", rr.Code, rr.Body.String())
	}
	var invoices, entries int
	_ = f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM invoices WHERE organization_id=$1`, f.orgID).Scan(&invoices)
	_ = f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM journal_entries WHERE organization_id=$1`, f.orgID).Scan(&entries)
	if invoices != 0 || entries != 0 {
		t.Fatalf("invoice committed without its journal: invoices=%d journal_entries=%d", invoices, entries)
	}
}

func TestPaymentPostsToCashOrBankAgainstReceivable(t *testing.T) {
	cases := []struct {
		method, wantAcct string
	}{
		{"cash", accounting.AcctCash},
		{"bank_transfer", accounting.AcctBank},
	}
	for _, tc := range cases {
		t.Run(tc.method, func(t *testing.T) {
			f := newBillingFixture(t)
			_, invID := f.createInvoice(t, "0")
			rr := f.call(t, http.MethodPost, "/invoices/"+invID+"/payments", RecordPaymentRequest{
				Amount: decimal.NewFromInt(100), PaymentMethod: tc.method,
			})
			if rr.Code != http.StatusOK {
				t.Fatalf("record payment: %d %s", rr.Code, rr.Body.String())
			}
			var payID string
			if err := f.pool.QueryRow(context.Background(), `SELECT id FROM invoice_payments WHERE invoice_id=$1`, invID).Scan(&payID); err != nil {
				t.Fatal(err)
			}
			lines := f.journalFor(t, "payment", payID)
			d, c := sumLines(lines)
			if len(lines) != 2 || !d.Equal(c) || !d.Equal(decimal.NewFromInt(100)) {
				t.Fatalf("payment journal wrong: %+v", lines)
			}
			for _, l := range lines {
				switch l.acct {
				case tc.wantAcct:
					if !l.debit.Equal(decimal.NewFromInt(100)) {
						t.Errorf("%s should be debited 100, got %+v", l.acct, l)
					}
				case accounting.AcctReceivable:
					if !l.credit.Equal(decimal.NewFromInt(100)) {
						t.Errorf("AR should be credited 100, got %+v", l)
					}
				default:
					t.Errorf("unexpected account %s in payment journal", l.acct)
				}
			}
		})
	}
}

func TestPaymentFailsAndRollsBackWhenCashAccountMissing(t *testing.T) {
	f := newBillingFixture(t)
	_, invID := f.createInvoice(t, "0")
	if _, err := f.pool.Exec(context.Background(), `DELETE FROM accounts WHERE organization_id=$1 AND account_number=$2`, f.orgID, accounting.AcctCash); err != nil {
		t.Fatal(err)
	}

	rr := f.call(t, http.MethodPost, "/invoices/"+invID+"/payments", RecordPaymentRequest{Amount: decimal.NewFromInt(100), PaymentMethod: "cash"})
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("want 500 when the cash account is missing, got %d: %s", rr.Code, rr.Body.String())
	}
	var payments int
	var paid decimal.Decimal
	_ = f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id=$1`, invID).Scan(&payments)
	_ = f.pool.QueryRow(context.Background(), `SELECT paid_amount FROM invoices WHERE id=$1`, invID).Scan(&paid)
	if payments != 0 || !paid.IsZero() {
		t.Fatalf("payment persisted without its journal: payments=%d paid_amount=%s", payments, paid)
	}
}
