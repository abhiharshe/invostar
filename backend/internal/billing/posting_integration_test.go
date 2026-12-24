package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// These tests run the real handler against Postgres inside a dedicated throwaway organization
// (internal/testdb) that is deleted on cleanup, so they never touch other tenants' data. They run
// only when DATABASE_URL is set, and fail (not skip) if it is set but unusable.

type billingFixture struct {
	pool       *pgxpool.Pool
	router     http.Handler
	orgID      uuid.UUID
	branchID   uuid.UUID
	warehouse  uuid.UUID
	customerID uuid.UUID
	variantID  uuid.UUID
	uomID      uuid.UUID
	org        testdb.Org
}

func newBillingFixture(t *testing.T) *billingFixture {
	t.Helper()
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	f := &billingFixture{pool: pool, org: org, orgID: org.ID, branchID: org.BranchID, warehouse: org.WarehouseID}
	f.customerID = org.NewCustomer(t)
	f.variantID, f.uomID = org.NewVariant(t, "SKU-1")
	if _, err := pool.Exec(context.Background(), `INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
		VALUES ($1, $2, $3, 1000)`, org.ID, org.WarehouseID, f.variantID); err != nil {
		t.Fatal(err)
	}
	f.router = NewHandler(pool).Routes()
	return f
}

func (f *billingFixture) call(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: f.orgID, UserID: uuid.New()}))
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

func TestInvoiceCOGSPostsAndCreditNoteRestockReversesCOGS(t *testing.T) {
	f := newBillingFixture(t)
	// Set cost_price = 40 on fixture variant so invoice COGS = 2 * 40 = 80.
	if _, err := f.pool.Exec(context.Background(), `UPDATE product_variants SET cost_price = 40 WHERE id = $1`, f.variantID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(context.Background(), `
		INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
		VALUES ($1, $2, $3, 10) ON CONFLICT (warehouse_id, variant_id) DO UPDATE SET quantity_on_hand = 10
	`, f.orgID, f.warehouse, f.variantID); err != nil {
		t.Fatal(err)
	}

	_, invID := f.createInvoice(t, "0")

	// Verify Dr COGS 80 / Cr Inventory 80 posted under reference_type = 'invoice_cogs'.
	var cogsDeb, invCred decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `
		SELECT
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $2), 0),
			COALESCE(SUM(jl.credit) FILTER (WHERE a.account_number = $3), 0)
		FROM journal_entries je
		JOIN journal_lines jl ON jl.journal_entry_id = je.id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND je.reference_type = 'invoice_cogs' AND je.reference_id = $4`,
		f.orgID, accounting.AcctCOGS, accounting.AcctInventory, invID).Scan(&cogsDeb, &invCred); err != nil {
		t.Fatal(err)
	}
	if !cogsDeb.Equal(decimal.NewFromInt(200)) || !invCred.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected Dr COGS 200 / Cr Inventory 200, got %s / %s", cogsDeb, invCred)
	}

	// Issue credit note for 1 unit with inventory_action = 'restock'.
	rr := f.call(t, http.MethodPost, "/invoices/"+invID+"/credit-notes", CreateCreditNoteRequest{
		Reason: "Damaged box returned",
		Items: []CreateCreditLineItem{
			{
				VariantID:       f.variantID,
				Quantity:        decimal.NewFromInt(1),
				UnitPrice:       decimal.NewFromInt(100),
				TaxAmount:       decimal.Zero,
				InventoryAction: "restock",
			},
		},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create credit note: want 201, got %d: %s", rr.Code, rr.Body.String())
	}

	// The sale took 5 of 10 and the return puts 1 back; and credit_note_restock journal should post Dr Inventory 40 / Cr COGS 40.
	var onHand decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `
		SELECT quantity_on_hand FROM stock_levels WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3
	`, f.orgID, f.warehouse, f.variantID).Scan(&onHand); err != nil {
		t.Fatal(err)
	}
	if !onHand.Equal(decimal.NewFromInt(6)) {
		t.Fatalf("expected stock_levels = 6 after the sale and restock, got %s", onHand)
	}

	var invDeb, cogsCred decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `
		SELECT
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $2), 0),
			COALESCE(SUM(jl.credit) FILTER (WHERE a.account_number = $3), 0)
		FROM journal_entries je
		JOIN journal_lines jl ON jl.journal_entry_id = je.id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND je.reference_type = 'credit_note_restock'`,
		f.orgID, accounting.AcctInventory, accounting.AcctCOGS).Scan(&invDeb, &cogsCred); err != nil {
		t.Fatal(err)
	}
	if !invDeb.Equal(decimal.NewFromInt(40)) || !cogsCred.Equal(decimal.NewFromInt(40)) {
		t.Fatalf("expected Dr Inventory 40 / Cr COGS 40 on restock, got %s / %s", invDeb, cogsCred)
	}
}
