package pos

import (
	"context"
	"net/http"
	"testing"
)

func TestPOSReturnRestocksTheBatch(t *testing.T) {
	f := newPOSFixture(t)
	ctx := context.Background()
	session := f.openSession(t, "100")
	line := item(f.stdVariant, "2", "10", "0")
	if _, err := f.pool.Exec(ctx, `INSERT INTO stock_batches (organization_id, warehouse_id, variant_id, batch_number, quantity_on_hand)
		VALUES ($1,$2,$3,'LOT-P',5)`, f.orgID, f.warehouseID, f.stdVariant); err != nil {
		t.Fatal(err)
	}
	order, lineID := f.sell(t, session, line)
	f.refund(t, order, returnReq(session, lineID, "1", actionRestock), http.StatusCreated)
	var q string
	if err := f.pool.QueryRow(ctx, `SELECT quantity_on_hand::float8::text FROM stock_batches WHERE organization_id=$1`, f.orgID).Scan(&q); err != nil {
		t.Fatal(err)
	}
	if q != "4" {
		t.Errorf("LOT-P = %s, want 4", q)
	}
}
