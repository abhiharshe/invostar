package reports

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

	// Every other report used to answer with built-in sample figures when it had nothing.
	for _, path := range []string{"/sales/returns", "/sales/hourly-heatmap", "/ar/funnel", "/ap/aging", "/ap/3-way-match",
		"/inventory/valuation", "/inventory/low-stock", "/inventory/abc", "/inventory/batch-expiry", "/audit/overrides", "/audit/cash-drawer"} {
		if got := string(f.get(org, path)); got != "[]" {
			t.Errorf("%s should be empty, got %s", path, got)
		}
	}
	if got := string(f.get(org, "/sales/tender")); got != "{}" {
		t.Errorf("tenders should be empty, got %s", got)
	}
	if got := f.raw(org, "/sales/cashier-z"); strings.Contains(got, "cashier_name") {
		t.Errorf("there is no shift to report, got %s", got)
	}
	for _, path := range []string{"/sales/daily", "/dashboard"} {
		if got := string(f.get(org, path)); strings.Contains(got, "148500") {
			t.Errorf("%s shows sample figures: %s", path, got)
		}
	}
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

// sale records a completed POS order of two units at 100 each, paid in cash, on a new shift with a
// 50 float and a 30 safe drop.
func (f *reportFixture) sale(org testdb.Org) {
	f.t.Helper()
	ctx := context.Background()
	id := func(sql string, args ...any) uuid.UUID {
		f.t.Helper()
		var v uuid.UUID
		if err := f.pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			f.t.Fatal(err)
		}
		return v
	}
	category := id(`INSERT INTO uom_categories (organization_id, name) VALUES ($1,'Count') RETURNING id`, org.ID)
	uom := id(`INSERT INTO uoms (organization_id, category_id, name, code, symbol) VALUES ($1,$2,'Piece','PC','pc') RETURNING id`, org.ID, category)
	product := id(`INSERT INTO products (organization_id, name, base_uom_id) VALUES ($1,'Real Widget',$2) RETURNING id`, org.ID, uom)
	variant := id(`INSERT INTO product_variants (organization_id, product_id, sku, variant_name, cost_price, retail_price) VALUES ($1,$2,'WID-1','Default',60,100) RETURNING id`, org.ID, product)
	session := id(`INSERT INTO pos_sessions (organization_id, register_id, cashier_user_id, opening_float, status) VALUES ($1,$2,$3,50,'open') RETURNING id`,
		org.ID, org.RegisterID, org.UserID)
	order := id(`INSERT INTO pos_orders (organization_id, branch_id, warehouse_id, session_id, order_number, subtotal_amount, total_amount, paid_amount)
		VALUES ($1,$2,$3,$4,'POS-1',200,200,200) RETURNING id`, org.ID, org.BranchID, org.WarehouseID, session)
	id(`INSERT INTO pos_order_items (pos_order_id, variant_id, uom_id, quantity, base_quantity, unit_price, line_total) VALUES ($1,$2,$3,2,2,100,200) RETURNING id`, order, variant, uom)
	id(`INSERT INTO pos_order_payments (pos_order_id, payment_method, amount, tendered_amount) VALUES ($1,'cash',200,200) RETURNING id`, order)
	id(`INSERT INTO pos_safe_drops (organization_id, session_id, amount) VALUES ($1,$2,30) RETURNING id`, org.ID, session)
}

func (f *reportFixture) raw(org testdb.Org, path string) string {
	f.t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: org.ID, UserID: org.UserID}))
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, req)
	return rr.Body.String()
}

func TestSalesReportsAndExportsUseTheOrganizationsOwnRecords(t *testing.T) {
	f := newReportFixture(t)
	org := testdb.NewOrg(t, f.pool)
	other := testdb.NewOrg(t, f.pool)
	f.sale(org)

	z := f.get(org, "/sales/cashier-z")
	wantDec(t, "cash sales", dec(t, z, "cash_sales"), "200")
	wantDec(t, "expected cash", dec(t, z, "expected_cash"), "220") // 50 float + 200 sales - 30 drop
	if !strings.Contains(string(z), `"Test Cashier"`) || !strings.Contains(string(z), `"variance":null`) {
		t.Errorf("an open shift names its cashier and has no variance: %s", z)
	}

	// No cost has been posted to the journal, so none is estimated.
	daily := f.get(org, "/sales/daily")
	wantDec(t, "daily gross", dec(t, daily, "gross_sales"), "200")
	wantDec(t, "daily COGS", dec(t, daily, "cogs_amount"), "0")
	wantDec(t, "daily units", dec(t, daily, "total_units_sold"), "2")

	// The only product sold is grade A, not C for reaching 100% of the value.
	if abc := string(f.get(org, "/inventory/abc")); !strings.Contains(abc, `"abc_grade":"A"`) {
		t.Errorf("abc = %s", abc)
	}

	slip := f.raw(org, "/export?type=cashier-z&format=thermal")
	for _, want := range []string{"TEST ORG", "Test Cashier", "USD 220.00", "SHIFT STILL OPEN"} {
		if !strings.Contains(slip, want) {
			t.Errorf("slip is missing %q:\n%s", want, slip)
		}
	}
	if csv := f.raw(org, "/export?type=sales-summary&format=csv"); !strings.Contains(csv, "Gross Sales,200.00") {
		t.Errorf("sales CSV = %s", csv)
	}

	if csv := f.raw(other, "/export?type=sales-summary&format=csv"); !strings.Contains(csv, "Gross Sales,0.00") {
		t.Errorf("another organization's CSV = %s", csv)
	}
	if body := f.raw(other, "/export?type=cashier-z&format=thermal"); !strings.Contains(body, "NO_SHIFT") {
		t.Errorf("another organization's slip = %s", body)
	}
}

func TestThreeWayMatchListsBillsWithTheirOrderAndReceipt(t *testing.T) {
	f := newReportFixture(t)
	org := testdb.NewOrg(t, f.pool)
	ctx := context.Background()
	var vendor, po uuid.UUID
	if err := f.pool.QueryRow(ctx, `INSERT INTO vendors (organization_id, name) VALUES ($1,'Real Supplier') RETURNING id`, org.ID).Scan(&vendor); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `INSERT INTO purchase_orders (organization_id, warehouse_id, vendor_id, po_number, total_amount)
		VALUES ($1,$2,$3,'PO-1',500) RETURNING id`, org.ID, org.WarehouseID, vendor).Scan(&po); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO vendor_bills (organization_id, vendor_id, purchase_order_id, bill_number, due_date, total_amount)
		VALUES ($1,$2,$3,'BILL-1',CURRENT_DATE,500)`, org.ID, vendor, po); err != nil {
		t.Fatal(err)
	}
	got := string(f.get(org, "/ap/3-way-match"))
	for _, want := range []string{`"PO-1"`, `"BILL-1"`, `"Real Supplier"`, `"NOT_RECEIVED"`} {
		if !strings.Contains(got, want) {
			t.Errorf("3-way match is missing %s: %s", want, got)
		}
	}
}

// Net sales are what was sold less what was refunded or credited, in base currency and before tax.
func TestSalesTotalsDeductReturnsAndCreditNotes(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	org := testdb.NewOrg(t, f.pool)
	other := testdb.NewOrg(t, f.pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var v uuid.UUID
		if err := f.pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// POS: 200 + 20 tax sold, half of it refunded (100 + 10 tax).
	f.sale(org)
	exec(`UPDATE pos_orders SET tax_amount = 20, total_amount = 220, paid_amount = 220 WHERE organization_id = $1`, org.ID)
	ret := id(`INSERT INTO pos_returns (organization_id, branch_id, warehouse_id, session_id, return_number, original_pos_order_id, total_refund_amount, refund_method, reason)
		SELECT organization_id, branch_id, warehouse_id, session_id, 'RET-1', id, 110, 'cash', 'test' FROM pos_orders WHERE organization_id = $1 RETURNING id`, org.ID)
	exec(`INSERT INTO pos_return_items (pos_return_id, variant_id, uom_id, quantity_returned, base_quantity_returned, refund_unit_price, refund_tax_amount, refund_line_total)
		SELECT $1, i.variant_id, i.uom_id, 1, 1, 110, 10, 110 FROM pos_order_items i JOIN pos_orders o ON o.id = i.pos_order_id WHERE o.organization_id = $2`, ret, org.ID)

	// Invoice of 100 + 10 tax at a rate of 2, with one itemised credit note (20 + 2 tax) and one
	// amount-only note of 5, which carries no tax.
	customer := org.NewCustomer(t)
	inv := f.invoice(org, customer, "EUR-1", "issued", "100", "100", 10)
	exec(`UPDATE invoices SET currency_code = 'EUR', exchange_rate = 2, tax_amount = 10, total_amount = 110 WHERE id = $1`, inv)
	note := func(number, total string) uuid.UUID {
		return id(`INSERT INTO credit_notes (organization_id, invoice_id, customer_id, credit_note_number, total_amount) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			org.ID, inv, customer, number, total)
	}
	itemised := note("CRN-1", "22")
	exec(`INSERT INTO credit_note_items (credit_note_id, variant_id, quantity, unit_price, tax_amount, line_total)
		SELECT $1, id, 1, 20, 2, 22 FROM product_variants WHERE organization_id = $2 LIMIT 1`, itemised, org.ID)
	note("CRN-2", "5")

	// Sold 200 + 100*2 = 400; returned 100 + 20*2 + 5*2 = 150; tax 20 + 20 - 10 - 4 = 26.
	check := func(when string, s json.RawMessage, returned, net, tax string) {
		t.Helper()
		wantDec(t, when+" gross", dec(t, s, "gross_sales"), "400")
		wantDec(t, when+" returns", dec(t, s, "returns_amount"), returned)
		wantDec(t, when+" net", dec(t, s, "net_sales"), net)
		wantDec(t, when+" tax", dec(t, s, "tax_amount"), tax)
		wantDec(t, when+" transactions", dec(t, s, "transaction_count"), "2")
		wantDec(t, when+" average basket", dec(t, s, "average_transaction_value"), "200")
	}
	dashboard := func() (summary json.RawMessage, sales float64, tx int) {
		t.Helper()
		var d struct {
			Summary json.RawMessage `json:"summary"`
			Days    []struct {
				Sales float64 `json:"sales"`
				Tx    int     `json:"tx"`
			} `json:"sparkline_sales"`
		}
		if err := json.Unmarshal(f.get(org, "/dashboard"), &d); err != nil || len(d.Days) != 7 {
			t.Fatalf("dashboard: %v, %d days", err, len(d.Days))
		}
		return d.Summary, d.Days[6].Sales, d.Days[6].Tx
	}
	check("today", f.get(org, "/sales/daily"), "150", "250", "26")
	summary, sales, tx := dashboard()
	check("all time", summary, "150", "250", "26")
	if sales != 276 || tx != 2 { // 220 + 220 sold less 110 + 44 + 10 given back
		t.Errorf("today on the chart = %v in %d sales, want 276 in 2", sales, tx)
	}
	if csv := f.raw(org, "/export?type=sales-summary&format=csv"); !strings.Contains(csv, "Returns and Credit Notes,150.00") || !strings.Contains(csv, "Net Sales,250.00") {
		t.Errorf("sales CSV = %s", csv)
	}

	// A refund counts on the day it was made, not on the day of the sale.
	exec(`UPDATE pos_returns SET created_at = NOW() - INTERVAL '30 days' WHERE id = $1`, ret)
	check("today without the old refund", f.get(org, "/sales/daily"), "50", "350", "36")

	// The POS figures leave the invoice out, and follow the day of the sale.
	exec(`UPDATE pos_orders SET subtotal_amount = 300 WHERE organization_id = $1`, org.ID)
	daily := f.get(org, "/sales/daily")
	wantDec(t, "POS orders today", dec(t, daily, "pos_order_count"), "1")
	wantDec(t, "POS average today", dec(t, daily, "pos_average_order_value"), "300")
	exec(`UPDATE pos_orders SET created_at = NOW() - INTERVAL '3 days' WHERE organization_id = $1`, org.ID)
	daily = f.get(org, "/sales/daily")
	wantDec(t, "POS orders today without the old sale", dec(t, daily, "pos_order_count"), "0")
	wantDec(t, "POS average without sales", dec(t, daily, "pos_average_order_value"), "0")
	summary, _, _ = dashboard()
	wantDec(t, "POS orders, all time", dec(t, summary, "pos_order_count"), "1")

	wantDec(t, "other tenant returns", dec(t, f.get(other, "/sales/daily"), "returns_amount"), "0")
}

// Closing a year moves its profit to retained earnings; the reports must still show what was earned.
func TestReportsKeepAClosedYearsFigures(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	org := testdb.NewOrg(t, f.pool)
	svc := accounting.NewService()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var year uuid.UUID
	must(tx.QueryRow(ctx, `INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
		VALUES ($1,'FY2020','FY2020','2020-01-01','2020-12-31','open') RETURNING id`, org.ID).Scan(&year))
	day, branch := time.Date(2020, 6, 1, 0, 0, 0, 0, time.UTC), org.BranchID
	line := func(account, debit, credit string) accounting.JournalLine {
		return accounting.JournalLine{AccountID: org.AccountID(t, account), Debit: decimal.RequireFromString(debit), Credit: decimal.RequireFromString(credit)}
	}
	post := func(ref string, lines ...accounting.JournalLine) {
		t.Helper()
		_, err := svc.PostJournalEntryAtTx(ctx, tx, org.ID, ref, uuid.New(), ref, &branch, lines, day, accounting.PostOptions{})
		must(err)
	}
	post("invoice", line(accounting.AcctReceivable, "250", "0"), line(accounting.AcctB2BRevenue, "0", "250"))
	post("invoice_cogs", line(accounting.AcctCOGS, "100", "0"), line(accounting.AcctInventory, "0", "100"))
	post("expense", line(accounting.AcctRent, "40", "0"), line(accounting.AcctCash, "0", "40"))
	closed, err := svc.CloseFiscalYearTx(ctx, tx, org.ID, year, org.UserID)
	must(err)
	if closed.ClosingJournalEntryID == nil {
		t.Fatal("closing the year posted no entry, so this test proves nothing")
	}
	must(tx.Commit(ctx))

	pnl := f.get(org, "/financial/pnl")
	wantDec(t, "revenue", dec(t, pnl, "net_sales_revenue"), "250")
	wantDec(t, "COGS", dec(t, pnl, "total_cogs"), "100")
	wantDec(t, "operating expenses", dec(t, pnl, "total_opex"), "40")
	wantDec(t, "net profit", dec(t, pnl, "net_profit"), "110")

	var d struct {
		Summary json.RawMessage `json:"summary"`
	}
	must(json.Unmarshal(f.get(org, "/dashboard"), &d))
	wantDec(t, "dashboard COGS", dec(t, d.Summary, "cogs_amount"), "100")
}

// The fiscal year filter includes both boundary days and nothing outside them, closed year or not.
func TestProfitAndLossByFiscalYear(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	org, other := testdb.NewOrg(t, f.pool), testdb.NewOrg(t, f.pool)
	svc := accounting.NewService()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tx, err := f.pool.Begin(ctx)
	must(err)
	defer tx.Rollback(ctx)
	newYear := func(o testdb.Org, y string) (id uuid.UUID) {
		t.Helper()
		must(tx.QueryRow(ctx, `INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
			VALUES ($1, 'FY' || $2::text, 'FY' || $2::text, ($2::text || '-01-01')::date, ($2::text || '-12-31')::date, 'open') RETURNING id`, o.ID, y).Scan(&id))
		return id
	}
	y2020, y2021, foreign := newYear(org, "2020"), newYear(org, "2021"), newYear(other, "2020")
	branch := org.BranchID
	post := func(day, debit, credit, amount string) {
		t.Helper()
		on, err := time.Parse(time.DateOnly, day)
		must(err)
		amt := decimal.RequireFromString(amount)
		_, err = svc.PostJournalEntryAtTx(ctx, tx, org.ID, "test", uuid.New(), "test", &branch, []accounting.JournalLine{
			{AccountID: org.AccountID(t, debit), Debit: amt},
			{AccountID: org.AccountID(t, credit), Credit: amt},
		}, on, accounting.PostOptions{})
		must(err)
	}
	post("2019-12-31", accounting.AcctReceivable, accounting.AcctB2BRevenue, "1000")
	post("2020-01-01", accounting.AcctReceivable, accounting.AcctB2BRevenue, "200")
	post("2020-12-31", accounting.AcctReceivable, accounting.AcctB2BRevenue, "50")
	post("2020-06-01", accounting.AcctCOGS, accounting.AcctInventory, "100")
	post("2020-06-01", accounting.AcctRent, accounting.AcctCash, "40")
	post("2021-01-01", accounting.AcctReceivable, accounting.AcctB2BRevenue, "7")
	post("2021-01-01", accounting.AcctCOGS, accounting.AcctInventory, "3")
	post("2021-01-01", accounting.AcctRent, accounting.AcctCash, "2")
	_, err = svc.CloseFiscalYearTx(ctx, tx, org.ID, y2020, org.UserID)
	must(err)
	must(tx.Commit(ctx))

	check := func(query, period, revenue, cogs, opex, profit string) {
		t.Helper()
		pnl := f.get(org, "/financial/pnl"+query)
		wantDec(t, period+" revenue", dec(t, pnl, "net_sales_revenue"), revenue)
		wantDec(t, period+" COGS", dec(t, pnl, "total_cogs"), cogs)
		wantDec(t, period+" expenses", dec(t, pnl, "total_opex"), opex)
		wantDec(t, period+" net profit", dec(t, pnl, "net_profit"), profit)
		var got struct {
			Period string `json:"period"`
		}
		must(json.Unmarshal(pnl, &got))
		if got.Period != period {
			t.Errorf("period = %q, want %q", got.Period, period)
		}
	}
	check("?fiscal_year_id="+y2020.String(), "FY2020", "250", "100", "40", "110")
	check("?fiscal_year_id="+y2021.String(), "FY2021", "7", "3", "2", "2")
	check("", "All time", "1257", "103", "42", "1112")

	for id, want := range map[string]int{"nope": http.StatusBadRequest, uuid.NewString(): http.StatusNotFound, foreign.String(): http.StatusNotFound} {
		req := httptest.NewRequest(http.MethodGet, "/financial/pnl?fiscal_year_id="+id, nil)
		req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: org.ID, UserID: org.UserID}))
		rr := httptest.NewRecorder()
		f.router.ServeHTTP(rr, req)
		if rr.Code != want {
			t.Errorf("fiscal_year_id=%s: status %d, want %d", id, rr.Code, want)
		}
	}
}

// The balance sheet includes the chosen day and leaves out everything after it.
func TestBalanceSheetAsOfDate(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	org, other := testdb.NewOrg(t, f.pool), testdb.NewOrg(t, f.pool)
	svc := accounting.NewService()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	branch := org.BranchID
	post := func(day, debit, credit, amount string) {
		t.Helper()
		on, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		amt := decimal.RequireFromString(amount)
		if _, err := svc.PostJournalEntryAtTx(ctx, tx, org.ID, "test", uuid.New(), "test", &branch, []accounting.JournalLine{
			{AccountID: org.AccountID(t, debit), Debit: amt},
			{AccountID: org.AccountID(t, credit), Credit: amt},
		}, on, accounting.PostOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	post("2020-03-30", accounting.AcctCash, accounting.AcctOwnerCapital, "1000")
	post("2020-03-31", accounting.AcctInventory, accounting.AcctPayable, "300") // on the day
	post("2020-04-01", accounting.AcctPayable, accounting.AcctCash, "120")      // the day after
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	check := func(o testdb.Org, query, assets, liabilities, equity string) {
		t.Helper()
		bs := f.get(o, "/financial/balance-sheet"+query)
		wantDec(t, query+" assets", dec(t, bs, "total_assets"), assets)
		wantDec(t, query+" liabilities", dec(t, bs, "total_liabilities"), liabilities)
		wantDec(t, query+" equity", dec(t, bs, "total_equity"), equity)
	}
	check(org, "?as_of=2020-03-29", "0", "0", "0")
	check(org, "?as_of=2020-03-30", "1000", "0", "1000")
	check(org, "?as_of=2020-03-31", "1300", "300", "1000")
	check(org, "?as_of=2020-04-01", "1180", "180", "1000")
	check(org, "", "1180", "180", "1000")
	check(other, "?as_of=2020-04-01", "0", "0", "0")
	if got := string(f.get(org, "/financial/balance-sheet?as_of=2020-03-31")); !strings.Contains(got, `"as_of_date":"2020-03-31T`) {
		t.Errorf("as_of_date is not the chosen day: %s", got)
	}

	req := httptest.NewRequest(http.MethodGet, "/financial/balance-sheet?as_of=31-03-2020", nil)
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: org.ID, UserID: org.UserID}))
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("malformed date: status %d, want 400", rr.Code)
	}
}

func TestTaxRankingAndHoursDeductReturns(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	org := testdb.NewOrg(t, f.pool)
	other := testdb.NewOrg(t, f.pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var v uuid.UUID
		if err := f.pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// Two units sold for 200 + 20 tax at 09:00; one is returned at 15:00.
	f.sale(org)
	f.sale(other)
	exec(`UPDATE pos_orders SET tax_amount = 20, total_amount = 220, paid_amount = 220, created_at = CURRENT_DATE + TIME '09:10' WHERE organization_id = $1`, org.ID)
	refund := func(number string) {
		t.Helper()
		ret := id(`INSERT INTO pos_returns (organization_id, branch_id, warehouse_id, session_id, return_number, original_pos_order_id, total_refund_amount, refund_method, reason, created_at)
			SELECT organization_id, branch_id, warehouse_id, session_id, $2, id, 110, 'cash', 'test', CURRENT_DATE + TIME '15:10' FROM pos_orders WHERE organization_id = $1 RETURNING id`, org.ID, number)
		exec(`INSERT INTO pos_return_items (pos_return_id, original_order_item_id, variant_id, uom_id, quantity_returned, base_quantity_returned, refund_unit_price, refund_tax_amount, refund_line_total)
			SELECT $1, i.id, i.variant_id, i.uom_id, 1, 1, 110, 10, 110 FROM pos_order_items i JOIN pos_orders o ON o.id = i.pos_order_id WHERE o.organization_id = $2`, ret, org.ID)
	}
	refund("RET-1")

	// Invoice tax 10 at a rate of 2, credited by 2 of tax; a cancelled invoice's note does not count.
	customer := org.NewCustomer(t)
	credit := func(number, status string) {
		t.Helper()
		inv := f.invoice(org, customer, "INV-"+number, status, "110", "110", 10)
		exec(`UPDATE invoices SET currency_code = 'EUR', exchange_rate = 2, subtotal_amount = 100, tax_amount = 10 WHERE id = $1`, inv)
		note := id(`INSERT INTO credit_notes (organization_id, invoice_id, customer_id, credit_note_number, total_amount) VALUES ($1,$2,$3,$4,22) RETURNING id`, org.ID, inv, customer, "CRN-"+number)
		exec(`INSERT INTO credit_note_items (credit_note_id, variant_id, quantity, unit_price, tax_amount, line_total)
			SELECT $1, id, 1, 20, 2, 22 FROM product_variants WHERE organization_id = $2 LIMIT 1`, note, org.ID)
	}
	credit("1", "issued")
	credit("2", "cancelled")

	// Purchase tax 30 at a rate of 2; one debit note records 3 of tax, the other only an amount.
	vendor := id(`INSERT INTO vendors (organization_id, name) VALUES ($1,'Supplier') RETURNING id`, org.ID)
	exec(`INSERT INTO purchase_orders (organization_id, warehouse_id, vendor_id, po_number, subtotal_amount, tax_amount, total_amount, status, currency_code, exchange_rate)
		VALUES ($1,$2,$3,'PO-1',300,30,330,'received','EUR',2)`, org.ID, org.WarehouseID, vendor)
	bill := id(`INSERT INTO vendor_bills (organization_id, vendor_id, bill_number, due_date, total_amount, currency_code, exchange_rate)
		VALUES ($1,$2,'BILL-1',CURRENT_DATE,330,'EUR',2) RETURNING id`, org.ID, vendor)
	debit := func(number string) uuid.UUID {
		t.Helper()
		return id(`INSERT INTO debit_notes (organization_id, vendor_bill_id, vendor_id, debit_note_number, total_amount) VALUES ($1,$2,$3,$4,33) RETURNING id`, org.ID, bill, vendor, number)
	}
	itemised := debit("DBN-1")
	debit("DBN-2")
	exec(`INSERT INTO debit_note_items (debit_note_id, variant_id, quantity, unit_cost, tax_amount, line_total)
		SELECT $1, id, 1, 30, 3, 33 FROM product_variants WHERE organization_id = $2 LIMIT 1`, itemised, org.ID)

	tax := f.get(org, "/tax/net-liability")
	wantDec(t, "output reversals", dec(t, tax, "output_tax_reversals"), "14") // 10 + 2*2
	wantDec(t, "total output tax", dec(t, tax, "total_output_tax"), "26")     // 20 + 20 - 14
	wantDec(t, "input reversals", dec(t, tax, "input_tax_reversals"), "6")
	wantDec(t, "total input tax", dec(t, tax, "total_input_tax_credit"), "54")
	wantDec(t, "net tax", dec(t, tax, "net_tax_payable"), "-28")
	otherTax := f.get(other, "/tax/net-liability")
	wantDec(t, "other tenant output reversals", dec(t, otherTax, "output_tax_reversals"), "0")
	wantDec(t, "other tenant input reversals", dec(t, otherTax, "input_tax_reversals"), "0")

	list := func(o testdb.Org, path string) []json.RawMessage {
		t.Helper()
		var rows []json.RawMessage
		if err := json.Unmarshal(f.get(o, path), &rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	one := func(o testdb.Org, path string) json.RawMessage {
		t.Helper()
		rows := list(o, path)
		if len(rows) != 1 {
			t.Fatalf("%s: %d rows, want 1", path, len(rows))
		}
		return rows[0]
	}
	hour := one(org, "/sales/hourly-heatmap") // the refund adds no 15:00 row
	wantDec(t, "hourly sales", dec(t, hour, "sales"), "110")
	wantDec(t, "hourly count", dec(t, hour, "count"), "1")
	if !strings.Contains(string(hour), `"09:00"`) {
		t.Errorf("hour = %s", hour)
	}
	ranked := one(org, "/inventory/abc")
	wantDec(t, "units kept", dec(t, ranked, "annual_units_sold"), "1")
	wantDec(t, "value kept", dec(t, ranked, "annual_consumption_value"), "100")
	wantDec(t, "other tenant value", dec(t, one(other, "/inventory/abc"), "annual_consumption_value"), "200")

	refund("RET-2")
	if rows := list(org, "/inventory/abc"); len(rows) != 0 {
		t.Errorf("a fully returned product is still ranked: %s", rows)
	}
}
