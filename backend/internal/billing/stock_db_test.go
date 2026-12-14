package billing

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/shopspring/decimal"
)

func (f *billingFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *billingFixture) onHand(t *testing.T, variantID uuid.UUID) decimal.Decimal {
	t.Helper()
	var q decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(quantity_on_hand), 0) FROM stock_levels
		WHERE organization_id=$1 AND warehouse_id=$2 AND variant_id=$3`, f.orgID, f.warehouse, variantID).Scan(&q); err != nil {
		t.Fatal(err)
	}
	return q
}

func (f *billingFixture) wantOnHand(t *testing.T, variantID uuid.UUID, want int64) {
	t.Helper()
	if got := f.onHand(t, variantID); !got.Equal(decimal.NewFromInt(want)) {
		t.Fatalf("on hand = %s, want %d", got, want)
	}
}

func TestInvoiceTakesStockAndVoidReturnsIt(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.issue(t)
	f.wantOnHand(t, f.variantID, 995)
	if code, e := f.void(t, invID); code != http.StatusOK {
		t.Fatalf("void: %d %s", code, e)
	}
	f.wantOnHand(t, f.variantID, 1000)
	if n := f.count(t, `SELECT COUNT(*) FROM stock_ledger_entries WHERE organization_id=$1 AND reference_id=$2`, f.orgID, invID); n != 2 {
		t.Fatalf("ledger rows = %d, want sale and reversal", n)
	}
}

func TestInvoiceIsRefusedWhenStockIsShort(t *testing.T) {
	f := newBillingFixture(t)
	f.exec(t, `UPDATE stock_levels SET quantity_on_hand = 4 WHERE organization_id=$1`, f.orgID)

	rr, _ := f.createInvoice(t, "0") // 5 units
	if rr.Code != http.StatusConflict || errCode(t, rr) != "INSUFFICIENT_STOCK" {
		t.Fatalf("want 409 INSUFFICIENT_STOCK, got %d %s", rr.Code, rr.Body.String())
	}
	f.wantOnHand(t, f.variantID, 4)
	for _, table := range []string{"invoices", "journal_entries", "stock_ledger_entries"} {
		if n := f.count(t, "SELECT COUNT(*) FROM "+table+" WHERE organization_id=$1", f.orgID); n != 0 {
			t.Fatalf("%s rows left behind: %d", table, n)
		}
	}

	f.exec(t, `INSERT INTO system_settings (organization_id, setting_key, setting_value, data_type, category)
		VALUES ($1, 'pos.prevent_negative_stock', 'false', 'boolean', 'pos')`, f.orgID)
	f.issue(t)
	f.wantOnHand(t, f.variantID, -1)
}

func TestInvoiceMovesCompositeComponentsNotServices(t *testing.T) {
	f := newBillingFixture(t)
	var partProduct, part uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `INSERT INTO products (organization_id, name, base_uom_id)
		VALUES ($1,'Part',$2) RETURNING id`, f.orgID, f.uomID).Scan(&partProduct); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(context.Background(), `INSERT INTO product_variants (organization_id, product_id, sku, variant_name, cost_price)
		VALUES ($1,$2,'PART','PART',4) RETURNING id`, f.orgID, partProduct).Scan(&part); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand) VALUES ($1,$2,$3,100)`, f.orgID, f.warehouse, part)
	var group uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `INSERT INTO product_groups (organization_id, product_id, name, group_type, auto_explode_in_pos)
		SELECT $1, product_id, 'Bundle', 'bundle', TRUE FROM product_variants WHERE id=$2 RETURNING id`, f.orgID, f.variantID).Scan(&group); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `INSERT INTO product_group_items (organization_id, product_group_id, component_product_id, component_variant_id, quantity)
		VALUES ($1,$2,$3,$4,3)`, f.orgID, group, partProduct, part)

	invID := f.issue(t) // 5 bundles of 3 parts
	f.wantOnHand(t, part, 85)
	f.wantOnHand(t, f.variantID, 1000)
	wantLines(t, f.journalFor(t, "invoice_cogs", invID), map[string][2]string{
		accounting.AcctCOGS:      {"60", "0"},
		accounting.AcctInventory: {"0", "60"},
	})

	rr := f.creditNote(t, invID, CreateCreditNoteRequest{
		Reason: "returned",
		Items:  []CreateCreditLineItem{{VariantID: f.variantID, Quantity: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(50)}},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("credit note: %d %s", rr.Code, rr.Body.String())
	}
	f.wantOnHand(t, part, 91)
	f.wantOnHand(t, f.variantID, 1000)

	f.exec(t, `UPDATE product_groups SET is_active = FALSE WHERE id=$1`, group)
	f.exec(t, `UPDATE products SET product_type = 'service' WHERE id = (SELECT product_id FROM product_variants WHERE id=$1)`, f.variantID)
	f.issue(t)
	f.wantOnHand(t, f.variantID, 1000)
}
