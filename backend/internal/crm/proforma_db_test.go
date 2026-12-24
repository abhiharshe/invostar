package crm

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func TestProformaLifecycleAndLedger(t *testing.T) {
	f := newQuoteFixture(t)
	ctx := context.Background()

	// Seed stock so finalization can deduct inventory.
	if _, err := f.pool.Exec(ctx, `
		INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
		VALUES ($1, $2, $3, 10)
	`, f.org.ID, f.org.WarehouseID, f.vari); err != nil {
		t.Fatalf("seeding stock: %v", err)
	}

	// Quotation: 2 * 100 - 10 discount + 5 tax = 195.
	qid := f.create(f.line("2", "100"))

	// Convert quotation to proforma.
	code, data := f.call(f.org, http.MethodPost, "/quotations/"+qid.String()+"/convert-proforma", nil)
	if code != http.StatusCreated {
		t.Fatalf("convert to proforma: %d %s", code, data)
	}
	var pi ProformaInvoice
	if err := json.Unmarshal(data, &pi); err != nil {
		t.Fatal(err)
	}
	if !pi.TotalAmount.Equal(decimal.NewFromInt(195)) || !pi.BalanceDue.Equal(decimal.NewFromInt(195)) || pi.Status != "issued" {
		t.Fatalf("unexpected proforma: %+v", pi)
	}

	// Re-converting the same quotation is refused.
	code, _ = f.call(f.org, http.MethodPost, "/quotations/"+qid.String()+"/convert-proforma", nil)
	if code != http.StatusConflict {
		t.Errorf("second convert-proforma: want 409, got %d", code)
	}

	// Overpayment on proforma is refused.
	code, _ = f.call(f.org, http.MethodPost, "/proforma/"+pi.ID.String()+"/advance-payment", map[string]any{
		"amount": 200, "payment_method": "bank_transfer",
	})
	if code != http.StatusBadRequest {
		t.Errorf("overpayment: want 400, got %d", code)
	}

	// Record advance payment of 50 via bank_transfer.
	code, data = f.call(f.org, http.MethodPost, "/proforma/"+pi.ID.String()+"/advance-payment", map[string]any{
		"amount": 50, "payment_method": "bank_transfer",
	})
	if code != http.StatusOK {
		t.Fatalf("advance payment: %d %s", code, data)
	}
	var advRes struct {
		AdvancePaidAmount decimal.Decimal `json:"advance_paid_amount"`
		BalanceDue        decimal.Decimal `json:"balance_due"`
		Status            string          `json:"status"`
	}
	_ = json.Unmarshal(data, &advRes)
	if !advRes.AdvancePaidAmount.Equal(decimal.NewFromInt(50)) || !advRes.BalanceDue.Equal(decimal.NewFromInt(145)) || advRes.Status != "partially_paid" {
		t.Errorf("unexpected advance result: %+v", advRes)
	}

	// Cross-tenant read/advance/finalize are 404.
	other := testdb.NewOrg(t, f.pool)
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/proforma/" + pi.ID.String(), nil},
		{http.MethodPost, "/proforma/" + pi.ID.String() + "/advance-payment", map[string]any{"amount": 10}},
		{http.MethodPost, "/proforma/" + pi.ID.String() + "/finalize", nil},
	} {
		if c, _ := f.call(other, tc.method, tc.path, tc.body); c != http.StatusNotFound {
			t.Errorf("cross-tenant %s %s: want 404, got %d", tc.method, tc.path, c)
		}
	}

	// Finalize proforma into commercial tax invoice.
	code, data = f.call(f.org, http.MethodPost, "/proforma/"+pi.ID.String()+"/finalize", map[string]any{
		"warehouse_id": f.org.WarehouseID,
	})
	if code != http.StatusOK {
		t.Fatalf("finalize proforma: %d %s", code, data)
	}
	var finRes struct {
		InvoiceID     uuid.UUID       `json:"invoice_id"`
		InvoiceNumber string          `json:"invoice_number"`
		TotalAmount   decimal.Decimal `json:"total_amount"`
		PaidAmount    decimal.Decimal `json:"paid_amount"`
		BalanceDue    decimal.Decimal `json:"balance_due"`
		Status        string          `json:"status"`
	}
	_ = json.Unmarshal(data, &finRes)
	if finRes.InvoiceID == uuid.Nil || !finRes.PaidAmount.Equal(decimal.NewFromInt(50)) || !finRes.BalanceDue.Equal(decimal.NewFromInt(145)) || finRes.Status != "partially_paid" {
		t.Fatalf("unexpected finalize result: %+v", finRes)
	}

	// Double finalize is 409, and advance payment after finalize is 409.
	if c, _ := f.call(f.org, http.MethodPost, "/proforma/"+pi.ID.String()+"/finalize", nil); c != http.StatusConflict {
		t.Errorf("double finalize: want 409, got %d", c)
	}
	if c, _ := f.call(f.org, http.MethodPost, "/proforma/"+pi.ID.String()+"/advance-payment", map[string]any{"amount": 10}); c != http.StatusConflict {
		t.Errorf("advance after finalize: want 409, got %d", c)
	}

	// Verify invoice_items were copied, stock was deducted, and journals were posted.
	var itemCount int
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoice_items WHERE invoice_id = $1`, finRes.InvoiceID).Scan(&itemCount); err != nil || itemCount != 1 {
		t.Errorf("invoice items: count=%d err=%v", itemCount, err)
	}
	var onHand decimal.Decimal
	if err := f.pool.QueryRow(ctx, `SELECT quantity_on_hand FROM stock_levels WHERE warehouse_id = $1 AND variant_id = $2`, f.org.WarehouseID, f.vari).Scan(&onHand); err != nil || !onHand.Equal(decimal.NewFromInt(8)) {
		t.Errorf("stock on hand: got %s err=%v (want 8)", onHand, err)
	}
	var arNet decimal.Decimal
	if err := f.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.debit - jl.credit), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND a.account_number = '1200'
	`, f.org.ID).Scan(&arNet); err != nil || !arNet.Equal(decimal.NewFromInt(145)) {
		t.Errorf("net AR (1200): got %s err=%v (want 145)", arNet, err)
	}

	// Proforma without a quotation cannot be finalized (422).
	code, data = f.call(f.org, http.MethodPost, "/proforma", map[string]any{
		"branch_id": f.org.BranchID, "customer_id": f.cust,
		"subtotal_amount": 100, "tax_amount": 0, "total_amount": 100,
	})
	if code != http.StatusCreated {
		t.Fatalf("create standalone proforma: %d %s", code, data)
	}
	var standalone ProformaInvoice
	_ = json.Unmarshal(data, &standalone)
	if c, _ := f.call(f.org, http.MethodPost, "/proforma/"+standalone.ID.String()+"/finalize", nil); c != http.StatusUnprocessableEntity {
		t.Errorf("finalize standalone proforma: want 422, got %d", c)
	}
}
