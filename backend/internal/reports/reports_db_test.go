package reports

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type reportFixture struct {
	t      *testing.T
	pool   *pgxpool.Pool
	router http.Handler
}

func newReportFixture(t *testing.T) *reportFixture {
	t.Helper()
	pool := testdb.NewPool(t)
	return &reportFixture{t: t, pool: pool, router: NewHandler(pool).Routes()}
}

// get calls a report as the organization's superadmin and returns the decoded "data" field.
func (f *reportFixture) get(org testdb.Org, path string) json.RawMessage {
	f.t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: org.ID, UserID: org.UserID}))
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		f.t.Fatalf("GET %s: %d %s", path, rr.Code, rr.Body.String())
	}
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		f.t.Fatal(err)
	}
	return env.Data
}

func (f *reportFixture) invoice(org testdb.Org, customer uuid.UUID, number, status string, total, balance string, dueInDays int) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	err := f.pool.QueryRow(context.Background(), `
		INSERT INTO invoices (organization_id, branch_id, warehouse_id, invoice_number, customer_id, due_date,
		                      subtotal_amount, total_amount, paid_amount, balance_due, status)
		VALUES ($1,$2,$3,$4,$5, CURRENT_DATE + $6::int, $7, $7, $7::numeric - $8::numeric, $8, $9) RETURNING id`,
		org.ID, org.BranchID, org.WarehouseID, number, customer, dueInDays, total, balance, status).Scan(&id)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func dec(t *testing.T, raw json.RawMessage, field string) decimal.Decimal {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decoding %s: %v (%s)", field, err, raw)
	}
	v, ok := m[field]
	if !ok {
		t.Fatalf("no field %q in %s", field, raw)
	}
	var s json.Number
	if err := json.Unmarshal(v, &s); err != nil {
		t.Fatalf("field %q is not a number: %s", field, v)
	}
	d, err := decimal.NewFromString(s.String())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func wantDec(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(decimal.RequireFromString(want)) {
		t.Errorf("%s = %s, want %s", what, got, want)
	}
}

// post books a balanced entry through the accounting service, as the document handlers do.
func (f *reportFixture) postBooks(org testdb.Org) {
	f.t.Helper()
	ctx := context.Background()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	svc := accounting.NewService()
	branch := org.BranchID
	// Sale of 250 + 12.50 tax on credit, its cost of 100, and 40 of rent paid in cash.
	if _, err := svc.PostSaleTx(ctx, tx, org.ID, "invoice", uuid.New(), "sale", &branch,
		accounting.AcctReceivable, accounting.AcctB2BRevenue, decimal.RequireFromString("262.50"), decimal.RequireFromString("12.50")); err != nil {
		f.t.Fatal(err)
	}
	if _, err := svc.PostCOGSAtTx(ctx, tx, org.ID, "invoice_cogs", uuid.New(), "cogs", &branch,
		decimal.NewFromInt(100), false, time.Now().UTC(), accounting.PostOptions{}); err != nil {
		f.t.Fatal(err)
	}
	if _, err := svc.PostJournalEntryAtTx(ctx, tx, org.ID, "expense", uuid.New(), "rent", &branch, []accounting.JournalLine{
		{AccountID: org.AccountID(f.t, accounting.AcctRent), Debit: decimal.NewFromInt(40)},
		{AccountID: org.AccountID(f.t, accounting.AcctCash), Credit: decimal.NewFromInt(40)},
	}, time.Now().UTC(), accounting.PostOptions{}); err != nil {
		f.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		f.t.Fatal(err)
	}
}

// An organization with no documents must see empty reports, never another tenant's or demo figures.
func TestReportsAreEmptyForAnOrganizationWithNoData(t *testing.T) {
	f := newReportFixture(t)
	org := testdb.NewOrg(t, f.pool)

	var aging []json.RawMessage
	if err := json.Unmarshal(f.get(org, "/ar/aging"), &aging); err != nil || len(aging) != 0 {
		t.Errorf("AR aging should be empty, got %d rows (err %v)", len(aging), err)
	}

	pnl := f.get(org, "/financial/pnl")
	wantDec(t, "P&L net sales", dec(t, pnl, "net_sales_revenue"), "0")
	wantDec(t, "P&L net profit", dec(t, pnl, "net_profit"), "0")

	bs := f.get(org, "/financial/balance-sheet")
	wantDec(t, "balance sheet total assets", dec(t, bs, "total_assets"), "0")

	var st struct {
		CustomerName string            `json:"customer_name"`
		Closing      float64           `json:"closing_balance"`
		Txs          []json.RawMessage `json:"transactions"`
	}
	if err := json.Unmarshal(f.get(org, "/ar/statement"), &st); err != nil {
		t.Fatal(err)
	}
	if st.CustomerName == "Apex Retailers Ltd" || len(st.Txs) != 0 || st.Closing != 0 {
		t.Errorf("statement should be empty, got %+v", st)
	}

	tax := f.get(org, "/tax/net-liability")
	wantDec(t, "net tax liability", dec(t, tax, "net_tax_payable"), "0")
}

func TestARAgingAndStatementUseTheOrganizationsInvoices(t *testing.T) {
	f := newReportFixture(t)
	org := testdb.NewOrg(t, f.pool)
	other := testdb.NewOrg(t, f.pool)
	customer := org.NewCustomer(t)

	f.invoice(org, customer, "A-CUR", "issued", "100", "100", -10)                 // 10 days overdue
	f.invoice(org, customer, "B-45", "partially_paid", "300", "200", -45)          // 45 days overdue
	f.invoice(org, customer, "C-100", "issued", "300", "300", -100)                // 100 days overdue
	f.invoice(org, customer, "D-VOID", "cancelled", "999", "0", -5)                // void: never counted
	f.invoice(org, customer, "E-PAID", "paid", "50", "0", -5)                      // settled: no balance
	f.invoice(other, other.NewCustomer(t), "OTHER-1", "issued", "777", "777", -10) // another tenant

	var aging []struct {
		CustomerID uuid.UUID `json:"customer_id"`
		Buckets    struct {
			Current decimal.Decimal `json:"current"`
			D31     decimal.Decimal `json:"days_31_to_60"`
			D61     decimal.Decimal `json:"days_61_to_90"`
			D90     decimal.Decimal `json:"days_90_plus"`
			Total   decimal.Decimal `json:"total_outstanding"`
		} `json:"buckets"`
	}
	if err := json.Unmarshal(f.get(org, "/ar/aging"), &aging); err != nil {
		t.Fatal(err)
	}
	if len(aging) != 1 || aging[0].CustomerID != customer {
		t.Fatalf("want one row for the customer, got %+v", aging)
	}
	b := aging[0].Buckets
	wantDec(t, "current", b.Current, "100")
	wantDec(t, "31-60", b.D31, "200")
	wantDec(t, "61-90", b.D61, "0")
	wantDec(t, "90+", b.D90, "300")
	wantDec(t, "total", b.Total, "600")

	// Statement: the void invoice is left out and a payment reduces the running balance.
	invID := f.invoice(org, customer, "F-STMT", "partially_paid", "120", "70", -1)
	if _, err := f.pool.Exec(context.Background(), `
		INSERT INTO invoice_payments (organization_id, invoice_id, payment_number, amount, payment_method)
		VALUES ($1,$2,'PAY-T1',50,'cash')`, org.ID, invID); err != nil {
		t.Fatal(err)
	}
	var st struct {
		Closing float64 `json:"closing_balance"`
		Txs     []struct {
			Ref string `json:"ref"`
		} `json:"transactions"`
	}
	if err := json.Unmarshal(f.get(org, "/ar/statement?customer_id="+customer.String()), &st); err != nil {
		t.Fatal(err)
	}
	// 100 + 300 + 300 + 50 + 120 invoiced, 50 paid; the void 999 is excluded.
	if st.Closing != 820 {
		t.Errorf("closing balance = %v, want 820", st.Closing)
	}
	for _, tx := range st.Txs {
		if tx.Ref == "D-VOID" {
			t.Errorf("void invoice listed on the statement")
		}
	}

	// The other tenant sees none of this, even when it asks for this customer by id.
	var otherAging []json.RawMessage
	_ = json.Unmarshal(f.get(other, "/ar/aging"), &otherAging)
	if len(otherAging) != 1 {
		t.Errorf("other tenant should see only its own aging row, got %d", len(otherAging))
	}
	req := httptest.NewRequest(http.MethodGet, "/ar/statement?customer_id="+customer.String(), nil)
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: other.ID, UserID: other.UserID}))
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Errorf("another tenant asking for this customer: want 404, got %d %s", rr.Code, rr.Body.String())
	}
}

func TestFinancialStatementsFollowTheJournal(t *testing.T) {
	f := newReportFixture(t)
	org := testdb.NewOrg(t, f.pool)
	other := testdb.NewOrg(t, f.pool)
	f.postBooks(org)

	pnl := f.get(org, "/financial/pnl")
	wantDec(t, "net sales", dec(t, pnl, "net_sales_revenue"), "250")
	wantDec(t, "COGS", dec(t, pnl, "total_cogs"), "100")
	wantDec(t, "gross profit", dec(t, pnl, "gross_profit"), "150")
	wantDec(t, "operating expenses", dec(t, pnl, "total_opex"), "40")
	wantDec(t, "net profit", dec(t, pnl, "net_profit"), "110")

	// Receivable 262.50, inventory -100 and cash -40 against 12.50 tax payable and 110 earned.
	bs := f.get(org, "/financial/balance-sheet")
	wantDec(t, "total assets", dec(t, bs, "total_assets"), "122.50")
	wantDec(t, "total liabilities", dec(t, bs, "total_liabilities"), "12.50")
	wantDec(t, "current year earnings", dec(t, bs, "current_year_earnings"), "110")
	var balanced struct {
		IsBalanced bool `json:"is_balanced"`
	}
	_ = json.Unmarshal(bs, &balanced)
	if !balanced.IsBalanced {
		t.Errorf("balance sheet is not balanced: %s", bs)
	}

	// Another tenant's statements show none of it.
	wantDec(t, "other tenant net profit", dec(t, f.get(other, "/financial/pnl"), "net_profit"), "0")
	wantDec(t, "other tenant assets", dec(t, f.get(other, "/financial/balance-sheet"), "total_assets"), "0")
}
