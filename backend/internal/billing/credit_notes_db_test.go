package billing

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

// Postgres tests for credit note caps, inventory actions and settlement. The shared fixture
// invoice is 5 x 50 with 5% tax: total 262.50.

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func (f *billingFixture) countCreditNotes(t *testing.T) int {
	t.Helper()
	var n int
	_ = f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM credit_notes WHERE organization_id=$1`, f.orgID).Scan(&n)
	return n
}

func oneLine(qty, price, action string) []CreateCreditLineItem {
	return []CreateCreditLineItem{{VariantID: uuid.Nil, Quantity: dec(qty), UnitPrice: dec(price), InventoryAction: action}}
}

func (f *billingFixture) lines(qty, price, action string) []CreateCreditLineItem {
	l := oneLine(qty, price, action)
	l[0].VariantID = f.variantID
	return l
}

func TestCreditNoteQuantityCappedAtSold(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.invoice(t)

	rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "too many", Items: f.lines("6", "10", "restock")})
	if rr.Code != http.StatusUnprocessableEntity || errCode(t, rr) != "EXCEEDS_SOLD_QUANTITY" {
		t.Fatalf("returning 6 of 5 sold: want 422 EXCEEDS_SOLD_QUANTITY, got %d %s", rr.Code, rr.Body.String())
	}
	if rr = f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "ok", Items: f.lines("3", "10", "restock")}); rr.Code != http.StatusCreated {
		t.Fatalf("first return of 3: %d %s", rr.Code, rr.Body.String())
	}
	// 3 + 3 > 5 sold: refused, and nothing from the refused note persists.
	rr = f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "again", Items: f.lines("3", "10", "restock")})
	if rr.Code != http.StatusUnprocessableEntity || errCode(t, rr) != "EXCEEDS_SOLD_QUANTITY" {
		t.Fatalf("cumulative over-return: want 422, got %d %s", rr.Code, rr.Body.String())
	}
	if n := f.countCreditNotes(t); n != 1 {
		t.Fatalf("want 1 credit note saved, got %d", n)
	}
	if got := f.onHand(t, f.variantID); !got.Equal(dec("998")) { // 1000 - 5 sold + 3 restocked
		t.Fatalf("stock = %s, want 998", got)
	}
	// The remaining 2 can still be returned.
	if rr = f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "rest", Items: f.lines("2", "10", "restock")}); rr.Code != http.StatusCreated {
		t.Fatalf("returning the remaining 2: %d %s", rr.Code, rr.Body.String())
	}
}

func TestCreditNoteLineMustMatchInvoiceLineProduct(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.invoice(t)
	var other uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `INSERT INTO product_variants (organization_id, product_id, sku, variant_name)
		SELECT organization_id, product_id, 'SKU-OTHER', 'SKU-OTHER' FROM product_variants WHERE id = $1 RETURNING id`, f.variantID).Scan(&other); err != nil {
		t.Fatal(err)
	}
	var itemID uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `SELECT id FROM invoice_items WHERE invoice_id=$1`, invID).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	lines := []CreateCreditLineItem{{InvoiceItemID: &itemID, VariantID: other, Quantity: dec("1"), UnitPrice: dec("10")}}
	rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "wrong product", Items: lines})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("variant not matching the invoice line: want 422, got %d %s", rr.Code, rr.Body.String())
	}
}

func TestCreditNoteCumulativeTotalCappedAtInvoice(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.invoice(t)

	if rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "adj", Amount: dec("200")}); rr.Code != http.StatusCreated {
		t.Fatalf("first note: %d %s", rr.Code, rr.Body.String())
	}
	rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "adj 2", Amount: dec("100")})
	if rr.Code != http.StatusBadRequest || errCode(t, rr) != "EXCEEDS_INVOICE" {
		t.Fatalf("200 + 100 > 262.50: want 400 EXCEEDS_INVOICE, got %d %s", rr.Code, rr.Body.String())
	}
	// The remaining 62.50 is still creditable.
	if rr = f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "adj 3", Amount: dec("62.50")}); rr.Code != http.StatusCreated {
		t.Fatalf("remaining 62.50: %d %s", rr.Code, rr.Body.String())
	}
}

func TestCreditNoteInventoryActions(t *testing.T) {
	cases := []struct {
		action       string
		wantStock    string
		wantRestock  bool
		wantInvDebit string
	}{
		{"restock", "997", true, "120"}, // 1000 - 5 + 2; 2 x cost 60
		{"quarantine_damaged", "995", false, "0"},
		{"write_off", "995", false, "0"},
	}
	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			f := newBillingFixture(t)
			if _, err := f.pool.Exec(context.Background(), `UPDATE product_variants SET cost_price = 60 WHERE id = $1`, f.variantID); err != nil {
				t.Fatal(err)
			}
			invID := f.invoice(t)
			rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "return", Items: f.lines("2", "50", tc.action)})
			if rr.Code != http.StatusCreated {
				t.Fatalf("credit note: %d %s", rr.Code, rr.Body.String())
			}
			if got := f.onHand(t, f.variantID); !got.Equal(dec(tc.wantStock)) {
				t.Errorf("stock = %s, want %s", got, tc.wantStock)
			}
			var stored string
			_ = f.pool.QueryRow(context.Background(), `SELECT inventory_action FROM credit_note_items WHERE credit_note_id=$1`, f.creditNoteID(t, rr)).Scan(&stored)
			if stored != tc.action {
				t.Errorf("stored inventory_action %q, want %q", stored, tc.action)
			}
			restock := f.journalFor(t, "credit_note_restock", f.creditNoteID(t, rr))
			if tc.wantRestock {
				d, c := sumLines(restock)
				if len(restock) != 2 || !d.Equal(c) || !d.Equal(dec(tc.wantInvDebit)) {
					t.Errorf("restock journal wrong: %+v", restock)
				}
			} else if len(restock) != 0 {
				t.Errorf("%s must not post an inventory journal, got %+v", tc.action, restock)
			}
			// Revenue is reversed whatever happens to the goods, and always balances.
			d, c := sumLines(f.journalFor(t, "credit_note", f.creditNoteID(t, rr)))
			if !d.Equal(c) || !d.Equal(dec("100")) {
				t.Errorf("credit note journal: debit=%s credit=%s", d, c)
			}
		})
	}
}

func TestCreditNoteRejectsUnknownInventoryActionAndSettlement(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.invoice(t)
	rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "x", Items: f.lines("1", "10", "throw_away")})
	if rr.Code != http.StatusBadRequest || errCode(t, rr) != "INVALID_INVENTORY_ACTION" {
		t.Fatalf("bad action: %d %s", rr.Code, rr.Body.String())
	}
	rr = f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "x", Amount: dec("10"), SettlementMode: "barter"})
	if rr.Code != http.StatusBadRequest || errCode(t, rr) != "INVALID_SETTLEMENT_MODE" {
		t.Fatalf("bad mode: %d %s", rr.Code, rr.Body.String())
	}
	if n := f.countCreditNotes(t); n != 0 {
		t.Fatalf("rejected requests saved %d notes", n)
	}
}

func (f *billingFixture) invoice(t *testing.T) string {
	t.Helper()
	rr, id := f.createInvoice(t, "0")
	if rr.Code != http.StatusCreated {
		t.Fatalf("create invoice: %d %s", rr.Code, rr.Body.String())
	}
	return id
}

func (f *billingFixture) balance(t *testing.T, invID string) decimal.Decimal {
	t.Helper()
	var b decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT balance_due FROM invoices WHERE id=$1`, invID).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func (f *billingFixture) storeCredit(t *testing.T) decimal.Decimal {
	t.Helper()
	var b decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT store_credit_balance FROM customers WHERE id=$1 AND organization_id=$2`, f.customerID, f.orgID).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCreditNoteSettlementModes(t *testing.T) {
	pay := func(f *billingFixture, invID string) {
		t.Helper()
		rr := f.call(t, http.MethodPost, "/invoices/"+invID+"/payments", RecordPaymentRequest{Amount: dec("100"), PaymentMethod: "cash"})
		if rr.Code != http.StatusOK {
			t.Fatalf("payment: %d %s", rr.Code, rr.Body.String())
		}
	}

	t.Run("allocate fully inside the balance", func(t *testing.T) {
		f := newBillingFixture(t)
		invID := f.invoice(t)
		rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "r", Amount: dec("50"), SettlementMode: "allocate"})
		if rr.Code != http.StatusCreated {
			t.Fatalf("%d %s", rr.Code, rr.Body.String())
		}
		if b := f.balance(t, invID); !b.Equal(dec("212.50")) {
			t.Errorf("balance = %s, want 212.50", b)
		}
		if f.storeCredit(t).IsPositive() {
			t.Errorf("no store credit expected")
		}
	})

	t.Run("allocate excess becomes store credit", func(t *testing.T) {
		f := newBillingFixture(t)
		invID := f.invoice(t)
		pay(f, invID) // balance 162.50
		rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "r", Amount: dec("200"), SettlementMode: "allocate"})
		if rr.Code != http.StatusCreated {
			t.Fatalf("%d %s", rr.Code, rr.Body.String())
		}
		if b := f.balance(t, invID); !b.IsZero() {
			t.Errorf("balance = %s, want 0", b)
		}
		if sc := f.storeCredit(t); !sc.Equal(dec("37.50")) {
			t.Errorf("store credit = %s, want 37.50", sc)
		}
	})

	t.Run("store credit leaves the invoice open", func(t *testing.T) {
		f := newBillingFixture(t)
		invID := f.invoice(t)
		rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "r", Amount: dec("80"), SettlementMode: "store_credit"})
		if rr.Code != http.StatusCreated {
			t.Fatalf("%d %s", rr.Code, rr.Body.String())
		}
		if b := f.balance(t, invID); !b.Equal(dec("262.50")) {
			t.Errorf("balance = %s, want 262.50", b)
		}
		if sc := f.storeCredit(t); !sc.Equal(dec("80")) {
			t.Errorf("store credit = %s, want 80", sc)
		}
	})

	t.Run("refund pays back only what was paid, via bank", func(t *testing.T) {
		f := newBillingFixture(t)
		invID := f.invoice(t)
		pay(f, invID) // balance 162.50
		rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "r", Amount: dec("200"), SettlementMode: "refund", RefundMethod: "bank_transfer"})
		if rr.Code != http.StatusCreated {
			t.Fatalf("%d %s", rr.Code, rr.Body.String())
		}
		cnID := f.creditNoteID(t, rr)
		if b := f.balance(t, invID); !b.IsZero() {
			t.Errorf("balance = %s, want 0", b)
		}
		wantLines(t, f.journalFor(t, "credit_note_refund", cnID), map[string][2]string{
			accounting.AcctReceivable: {"37.5", "0"},
			accounting.AcctBank:       {"0", "37.5"},
		})
		var refunded decimal.Decimal
		var status string
		_ = f.pool.QueryRow(context.Background(), `SELECT refunded_amount, status FROM credit_notes WHERE id=$1`, cnID).Scan(&refunded, &status)
		if !refunded.Equal(dec("37.50")) || status != "issued" {
			t.Errorf("refunded=%s status=%s", refunded, status)
		}
		if f.storeCredit(t).IsPositive() {
			t.Errorf("no store credit expected")
		}
	})

	t.Run("cash refund hits cash and refund needs a method", func(t *testing.T) {
		f := newBillingFixture(t)
		invID := f.invoice(t)
		pay(f, invID)
		// Paid 100, invoice balance 162.50; crediting 262.50 refunds 100.
		rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "r", Amount: dec("262.50"), SettlementMode: "refund"})
		if rr.Code != http.StatusBadRequest || errCode(t, rr) != "REFUND_METHOD_REQUIRED" {
			t.Fatalf("want REFUND_METHOD_REQUIRED, got %d %s", rr.Code, rr.Body.String())
		}
		if n := f.countCreditNotes(t); n != 0 {
			t.Fatalf("refused note saved")
		}
		rr = f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "r", Amount: dec("262.50"), SettlementMode: "refund", RefundMethod: "cash"})
		if rr.Code != http.StatusCreated {
			t.Fatalf("%d %s", rr.Code, rr.Body.String())
		}
		wantLines(t, f.journalFor(t, "credit_note_refund", f.creditNoteID(t, rr)), map[string][2]string{
			accounting.AcctReceivable: {"100", "0"},
			accounting.AcctCash:       {"0", "100"},
		})
	})

	t.Run("refund journal failure rolls the note back", func(t *testing.T) {
		f := newBillingFixture(t)
		invID := f.invoice(t)
		pay(f, invID)
		if _, err := f.pool.Exec(context.Background(), `DELETE FROM accounts WHERE organization_id=$1 AND account_number=$2`, f.orgID, accounting.AcctBank); err != nil {
			t.Fatal(err)
		}
		rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "r", Amount: dec("262.50"), SettlementMode: "refund", RefundMethod: "bank_transfer"})
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("want 500, got %d %s", rr.Code, rr.Body.String())
		}
		if n := f.countCreditNotes(t); n != 0 || !f.balance(t, invID).Equal(dec("162.50")) {
			t.Fatalf("partial write: notes=%d balance=%s", n, f.balance(t, invID))
		}
	})
}

func TestCreditNoteTenantIsolation(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.invoice(t)
	rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "r", Amount: dec("10")})
	if rr.Code != http.StatusCreated {
		t.Fatalf("%d %s", rr.Code, rr.Body.String())
	}
	cnID := f.creditNoteID(t, rr)

	other := *f
	other.orgID = testdb.NewOrg(t, f.pool).ID

	if rr := other.creditNote(t, invID, CreateCreditNoteRequest{Reason: "r", Amount: dec("10")}); rr.Code != http.StatusNotFound {
		t.Errorf("crediting another tenant's invoice: want 404, got %d %s", rr.Code, rr.Body.String())
	}
	if rr := other.call(t, http.MethodGet, "/credit-notes/"+cnID, nil); rr.Code != http.StatusNotFound {
		t.Errorf("reading another tenant's credit note: want 404, got %d", rr.Code)
	}
	rr = other.call(t, http.MethodGet, "/credit-notes", nil)
	var list struct {
		Data []json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &list)
	if rr.Code != http.StatusOK || len(list.Data) != 0 {
		t.Errorf("another tenant's list: %d with %d rows", rr.Code, len(list.Data))
	}

	// The owner can read it back with its lines, settlement and invoice number.
	rr = f.call(t, http.MethodGet, "/credit-notes/"+cnID, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("owner read: %d %s", rr.Code, rr.Body.String())
	}
	var got struct {
		Data CreditNote `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	if got.Data.ID.String() != cnID || got.Data.InvoiceNumber == "" || got.Data.CurrencyCode == "" || got.Data.SettlementMode != "store_credit" {
		t.Errorf("unexpected credit note: %+v", got.Data)
	}
}

func TestSplitCreditSettlement(t *testing.T) {
	cases := []struct {
		mode                       string
		total, balance             string
		wantAlloc, wantRef, wantSC string
	}{
		{"allocate", "50", "100", "50", "0", "0"},
		{"allocate", "150", "100", "100", "0", "50"},
		{"refund", "150", "100", "100", "50", "0"},
		{"refund", "50", "0", "0", "50", "0"},
		{"store_credit", "50", "100", "0", "0", "50"},
	}
	for _, tc := range cases {
		a, r, s := splitCreditSettlement(tc.mode, dec(tc.total), dec(tc.balance))
		if !a.Equal(dec(tc.wantAlloc)) || !r.Equal(dec(tc.wantRef)) || !s.Equal(dec(tc.wantSC)) {
			t.Errorf("%s total=%s balance=%s: got %s/%s/%s", tc.mode, tc.total, tc.balance, a, r, s)
		}
	}
}

func TestSpendStoreCreditOnInvoice(t *testing.T) {
	f := newBillingFixture(t)
	inv1 := f.invoice(t) // total 100

	// Issue a 60 store_credit credit note on inv1.
	rr := f.creditNote(t, inv1, CreateCreditNoteRequest{
		Reason: "Goodwill credit", Amount: dec("60"), SettlementMode: "store_credit",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create store credit note: %d %s", rr.Code, rr.Body.String())
	}
	if sc := f.storeCredit(t); !sc.Equal(dec("60")) {
		t.Fatalf("store credit balance: got %s want 60", sc)
	}

	// Issue a second invoice for 100 and pay 40 using store_credit.
	inv2 := f.invoice(t)
	rr = f.call(t, http.MethodPost, "/invoices/"+inv2+"/payments", RecordPaymentRequest{
		Amount: dec("40"), PaymentMethod: "store_credit", ReferenceCode: "SC-USE-1",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("pay with store credit: %d %s", rr.Code, rr.Body.String())
	}
	if sc := f.storeCredit(t); !sc.Equal(dec("20")) {
		t.Errorf("remaining store credit: got %s want 20", sc)
	}
	var paid, bal decimal.Decimal
	var status string
	if err := f.pool.QueryRow(context.Background(), `SELECT paid_amount, balance_due, status FROM invoices WHERE id=$1`, inv2).Scan(&paid, &bal, &status); err != nil {
		t.Fatal(err)
	}
	if !paid.Equal(dec("40")) || !bal.Equal(dec("222.50")) || status != "partially_paid" {
		t.Errorf("inv2 after store credit: paid=%s bal=%s status=%s", paid, bal, status)
	}

	// Spending more than remaining store credit (20) fails with 422.
	rr = f.call(t, http.MethodPost, "/invoices/"+inv2+"/payments", RecordPaymentRequest{
		Amount: dec("25"), PaymentMethod: "store_credit",
	})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("overdraft store credit: want 422, got %d %s", rr.Code, rr.Body.String())
	}
}
