package billing

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func TestDeliveryChallanLifecycle(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.invoice(t)

	// Create challan linked to invoice (auto-copies invoice lines).
	rr := f.call(t, http.MethodPost, "/challans", map[string]any{
		"customer_id":    f.customerID,
		"invoice_id":     invID,
		"driver_name":    "Alex Driver",
		"vehicle_number": "TRK-404",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create challan: %d %s", rr.Code, rr.Body.String())
	}
	var created struct {
		Data DeliveryChallan `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &created)
	cid := created.Data.ID.String()
	if created.Data.Status != "draft" || len(created.Data.Items) != 1 {
		t.Fatalf("unexpected challan: %+v", created.Data)
	}

	// Cannot deliver before dispatch (409).
	if rr := f.call(t, http.MethodPost, "/challans/"+cid+"/deliver", map[string]any{"recipient_name": "Bob"}); rr.Code != http.StatusConflict {
		t.Errorf("deliver before dispatch: want 409, got %d", rr.Code)
	}

	// Dispatch challan.
	if rr := f.call(t, http.MethodPost, "/challans/"+cid+"/dispatch", map[string]any{}); rr.Code != http.StatusOK {
		t.Fatalf("dispatch challan: %d %s", rr.Code, rr.Body.String())
	}

	// Cross-tenant read is 404.
	other := newBillingFixture(t)
	if rr := other.call(t, http.MethodGet, "/challans/"+cid, nil); rr.Code != http.StatusNotFound {
		t.Errorf("cross-tenant get challan: want 404, got %d", rr.Code)
	}

	// Deliver requires recipient_name (400).
	if rr := f.call(t, http.MethodPost, "/challans/"+cid+"/deliver", map[string]any{}); rr.Code != http.StatusBadRequest {
		t.Errorf("deliver without recipient: want 400, got %d", rr.Code)
	}

	// Deliver with recipient acknowledgement.
	if rr := f.call(t, http.MethodPost, "/challans/"+cid+"/deliver", map[string]any{
		"recipient_name":        "Jane Receiver",
		"acknowledgement_notes": "Signed in good condition",
	}); rr.Code != http.StatusOK {
		t.Fatalf("deliver challan: %d %s", rr.Code, rr.Body.String())
	}

	// Cannot cancel delivered challan (409).
	if rr := f.call(t, http.MethodPost, "/challans/"+cid+"/cancel", nil); rr.Code != http.StatusConflict {
		t.Errorf("cancel delivered challan: want 409, got %d", rr.Code)
	}

	// Verify GetChallan returns delivered state and items.
	rr = f.call(t, http.MethodGet, "/challans/"+cid, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("get challan: %d %s", rr.Code, rr.Body.String())
	}
	var got struct {
		Data DeliveryChallan `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	if got.Data.Status != "delivered" || got.Data.RecipientName != "Jane Receiver" || got.Data.DeliveredAt == nil {
		t.Errorf("unexpected delivered challan: %+v", got.Data)
	}
}

func TestInvoiceFXGainAndLoss(t *testing.T) {
	f := newBillingFixture(t)

	// Issue EUR invoice @ 1.100000: 100 EUR -> 110.00 base AR.
	rr := f.call(t, http.MethodPost, "/invoices", CreateInvoiceRequest{
		CustomerID:   f.customerID,
		BranchID:     f.org.BranchID,
		WarehouseID:  f.org.WarehouseID,
		CurrencyCode: "EUR",
		ExchangeRate: dec("1.10"),
		Items: []CreateInvoiceLineItem{{
			VariantID: f.variantID, UOMID: f.uomID, Quantity: dec("1"), UnitPrice: dec("100"),
		}},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create EUR invoice: %d %s", rr.Code, rr.Body.String())
	}
	var invRes struct {
		Data Invoice `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &invRes)
	invID := invRes.Data.ID.String()
	if invRes.Data.CurrencyCode != "EUR" || !invRes.Data.ExchangeRate.Equal(dec("1.10")) {
		t.Fatalf("unexpected invoice FX: %s %s", invRes.Data.CurrencyCode, invRes.Data.ExchangeRate)
	}

	// Settle 50 EUR @ 1.20 -> collected 60.00 base vs 55.00 booked -> +5.00 FX Gain (4080).
	rr = f.call(t, http.MethodPost, "/invoices/"+invID+"/payments", RecordPaymentRequest{
		Amount: dec("50"), PaymentMethod: "bank_transfer", ExchangeRate: dec("1.20"),
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("FX gain payment: %d %s", rr.Code, rr.Body.String())
	}

	// Settle remaining 50 EUR @ 1.00 -> collected 50.00 base vs 55.00 booked -> -5.00 FX Loss (6040).
	rr = f.call(t, http.MethodPost, "/invoices/"+invID+"/payments", RecordPaymentRequest{
		Amount: dec("50"), PaymentMethod: "bank_transfer", ExchangeRate: dec("1.00"),
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("FX loss payment: %d %s", rr.Code, rr.Body.String())
	}

	ctx := context.Background()
	var gainSum, lossSum, arNet decimal.Decimal
	_ = f.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.credit - jl.debit), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND a.account_number = '4080'
	`, f.org.ID).Scan(&gainSum)
	_ = f.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.debit - jl.credit), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND a.account_number = '6040'
	`, f.org.ID).Scan(&lossSum)
	_ = f.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.debit - jl.credit), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND a.account_number = '1200'
	`, f.org.ID).Scan(&arNet)

	if !gainSum.Equal(dec("5")) {
		t.Errorf("FX Gain (4080): got %s want 5", gainSum)
	}
	if !lossSum.Equal(dec("5")) {
		t.Errorf("FX Loss (6040): got %s want 5", lossSum)
	}
	if !arNet.IsZero() {
		t.Errorf("AR (1200) after full settlement: got %s want 0", arNet)
	}
	_ = testdb.Org{}
}
