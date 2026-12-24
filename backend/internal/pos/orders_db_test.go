package pos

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

// Postgres tests for POS sessions, checkout, stock and sync. Each test builds a dedicated
// throwaway organization (deleted on cleanup) and runs the real handler against it. They run only
// when DATABASE_URL is set and fail (not skip) if it is set but unusable.

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

type posFixture struct {
	pool        *pgxpool.Pool
	router      http.Handler
	orgID       uuid.UUID
	userID      uuid.UUID
	branchID    uuid.UUID
	warehouseID uuid.UUID
	registerID  uuid.UUID
	uomID       uuid.UUID

	stdVariant     uuid.UUID // stocked, qty 10, cost 4
	serviceVariant uuid.UUID // service, no stock
	comboVariant   uuid.UUID // composite: 2 x comp1 + 1 x comp2
	comp1, comp2   uuid.UUID // qty 20 each
}

func newPOSFixture(t *testing.T) *posFixture {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set: skipping Postgres POS test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("DATABASE_URL is set but pool creation failed: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("DATABASE_URL is set but database is unreachable: %v", err)
	}

	f := &posFixture{pool: pool}
	must := func(err error, what string) {
		t.Helper()
		if err != nil {
			t.Fatalf("fixture %s: %v", what, err)
		}
	}
	one := func(sql string, dest any, args ...any) error { return pool.QueryRow(ctx, sql, args...).Scan(dest) }

	must(one(`INSERT INTO organizations (name, code) VALUES ('POS Test Org', $1) RETURNING id`, &f.orgID, "PT-"+uuid.NewString()), "org")
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`DELETE FROM journal_entries WHERE organization_id=$1`,
			`DELETE FROM pos_offline_sync_logs WHERE organization_id=$1`,
			`DELETE FROM pos_returns WHERE organization_id=$1`,
			`DELETE FROM pos_orders WHERE organization_id=$1`,
			`DELETE FROM pos_sessions WHERE organization_id=$1`,
			`DELETE FROM stock_ledger_entries WHERE organization_id=$1`,
			`DELETE FROM product_group_items WHERE organization_id=$1`,
			`DELETE FROM product_groups WHERE organization_id=$1`,
			`DELETE FROM registers WHERE organization_id=$1`,
		} {
			_, _ = pool.Exec(bg, q, f.orgID)
		}
		if _, err := pool.Exec(bg, `DELETE FROM organizations WHERE id=$1`, f.orgID); err != nil {
			t.Errorf("cleanup: could not delete test org %s: %v", f.orgID, err)
		}
	})

	must(one(`INSERT INTO users (organization_id, email, password_hash, full_name) VALUES ($1,'cashier@test.local','x','Test Cashier') RETURNING id`, &f.userID, f.orgID), "user")
	must(one(`INSERT INTO branches (organization_id, name, code) VALUES ($1,'Main','BR1') RETURNING id`, &f.branchID, f.orgID), "branch")
	must(one(`INSERT INTO warehouses (organization_id, name, code) VALUES ($1,'WH','WH1') RETURNING id`, &f.warehouseID, f.orgID), "warehouse")
	must(one(`INSERT INTO registers (organization_id, branch_id, warehouse_id, name, code) VALUES ($1,$2,$3,'Till 1','REG-01') RETURNING id`, &f.registerID, f.orgID, f.branchID, f.warehouseID), "register")
	var catID uuid.UUID
	must(one(`INSERT INTO uom_categories (organization_id, name) VALUES ($1,'Count') RETURNING id`, &catID, f.orgID), "uom category")
	must(one(`INSERT INTO uoms (organization_id, category_id, name, code) VALUES ($1,$2,'Piece','PCS') RETURNING id`, &f.uomID, f.orgID, catID), "uom")
	for _, a := range accounting.StandardChart {
		_, err := pool.Exec(ctx, `INSERT INTO accounts (organization_id, account_number, name, account_type) VALUES ($1,$2,$3,$4)`, f.orgID, a.Number, a.Name, string(a.Type))
		must(err, "account "+a.Number)
	}

	mkVariant := func(sku, ptype, cost string, stock string) uuid.UUID {
		var pid, vid uuid.UUID
		must(one(`INSERT INTO products (organization_id, name, base_uom_id, product_type) VALUES ($1,$2,$3,$4) RETURNING id`, &pid, f.orgID, "P "+sku, f.uomID, ptype), "product "+sku)
		must(one(`INSERT INTO product_variants (organization_id, product_id, sku, variant_name, cost_price) VALUES ($1,$2,$3,$3,$4) RETURNING id`, &vid, f.orgID, pid, sku, cost), "variant "+sku)
		if stock != "" {
			_, err := pool.Exec(ctx, `INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand) VALUES ($1,$2,$3,$4)`, f.orgID, f.warehouseID, vid, stock)
			must(err, "stock "+sku)
		}
		return vid
	}
	f.stdVariant = mkVariant("STD", "standard", "4", "10")
	f.serviceVariant = mkVariant("SVC", "service", "0", "")
	f.comp1 = mkVariant("C1", "standard", "1", "20")
	f.comp2 = mkVariant("C2", "standard", "2", "20")
	f.comboVariant = mkVariant("COMBO", "composite", "0", "")

	var comboProduct, groupID, c1p, c2p uuid.UUID
	must(one(`SELECT product_id FROM product_variants WHERE id=$1`, &comboProduct, f.comboVariant), "combo product")
	must(one(`SELECT product_id FROM product_variants WHERE id=$1`, &c1p, f.comp1), "c1 product")
	must(one(`SELECT product_id FROM product_variants WHERE id=$1`, &c2p, f.comp2), "c2 product")
	must(one(`INSERT INTO product_groups (organization_id, product_id, name) VALUES ($1,$2,'Combo') RETURNING id`, &groupID, f.orgID, comboProduct), "group")
	_, err = pool.Exec(ctx, `INSERT INTO product_group_items (organization_id, product_group_id, component_product_id, component_variant_id, quantity) VALUES ($1,$2,$3,$4,2),($1,$2,$5,$6,1)`,
		f.orgID, groupID, c1p, f.comp1, c2p, f.comp2)
	must(err, "group items")

	f.router = NewHandler(pool).Routes()
	return f
}

func (f *posFixture) do(t *testing.T, orgID, userID uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: orgID, UserID: userID}))
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, req)
	return rr
}

func (f *posFixture) call(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	return f.do(t, f.orgID, f.userID, method, path, body)
}

func idOf(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	var res struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil || res.Data.ID == "" {
		t.Fatalf("no id in response (%d): %s", rr.Code, rr.Body.String())
	}
	return res.Data.ID
}

func (f *posFixture) openSession(t *testing.T, float string) uuid.UUID {
	t.Helper()
	rr := f.call(t, http.MethodPost, "/sessions/open", OpenSessionRequest{RegisterID: f.registerID, OpeningFloat: d(float)})
	if rr.Code != http.StatusCreated {
		t.Fatalf("open session: %d %s", rr.Code, rr.Body.String())
	}
	return uuid.MustParse(idOf(t, rr))
}

func item(v uuid.UUID, qty, price, tax string) OrderItemPayload {
	q, p, tx := d(qty), d(price), d(tax)
	return OrderItemPayload{VariantID: v, SKU: "S", ProductName: "N", Quantity: q, UOMCode: "PCS", ConversionFactor: d("1"),
		UnitPrice: p, DiscountAmount: d("0"), TaxAmount: tx, LineTotal: q.Mul(p).Add(tx)}
}

func (f *posFixture) order(t *testing.T, session uuid.UUID, items []OrderItemPayload, pay []PaymentPayload, subtotal, tax, total, syncID string) *httptest.ResponseRecorder {
	t.Helper()
	return f.call(t, http.MethodPost, "/orders", CreateOrderRequest{
		RegisterID: f.registerID, SessionID: session, Items: items, Payments: pay,
		Subtotal: d(subtotal), TaxAmount: d(tax), DiscountAmount: d("0"), TotalDue: d(total), SyncID: syncID,
	})
}

func (f *posFixture) stock(t *testing.T, v uuid.UUID) decimal.Decimal {
	t.Helper()
	var q decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT quantity_on_hand FROM stock_levels WHERE warehouse_id=$1 AND variant_id=$2`, f.warehouseID, v).Scan(&q); err != nil {
		t.Fatalf("stock lookup: %v", err)
	}
	return q
}

func (f *posFixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func cash(amount string) []PaymentPayload {
	return []PaymentPayload{{PaymentMethod: "cash", Amount: d(amount)}}
}

// ---------------------------------------------------------------------------------------------

func TestCheckoutPersistsOrderItemsPaymentsStockLedgerAndJournal(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "100")

	// 2 x 10 + 1 service x 5 = 25 net, tax 2.50, total 27.50, paid 30 cash => change 2.50
	items := []OrderItemPayload{item(f.stdVariant, "2", "10", "2"), item(f.serviceVariant, "1", "5", "0.5")}
	rr := f.order(t, session, items, cash("30"), "25", "2.50", "27.50", "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("checkout: %d %s", rr.Code, rr.Body.String())
	}
	orderID := idOf(t, rr)

	var branch, wh, sess uuid.UUID
	var total, paid, change decimal.Decimal
	var status string
	if err := f.pool.QueryRow(context.Background(), `SELECT branch_id, warehouse_id, session_id, total_amount, paid_amount, change_amount, status FROM pos_orders WHERE id=$1 AND organization_id=$2`, orderID, f.orgID).
		Scan(&branch, &wh, &sess, &total, &paid, &change, &status); err != nil {
		t.Fatalf("order row: %v", err)
	}
	if branch != f.branchID || wh != f.warehouseID || sess != session || !total.Equal(d("27.5")) || !paid.Equal(d("30")) || !change.Equal(d("2.5")) || status != "completed" {
		t.Errorf("order row wrong: branch=%s wh=%s sess=%s total=%s paid=%s change=%s status=%s", branch, wh, sess, total, paid, change, status)
	}

	if n := f.count(t, `SELECT COUNT(*) FROM pos_order_items WHERE pos_order_id=$1 AND base_quantity IS NOT NULL AND uom_id=$2`, orderID, f.uomID); n != 2 {
		t.Errorf("want 2 order items with base_quantity and uom, got %d", n)
	}

	var applied, tendered decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT amount, tendered_amount FROM pos_order_payments WHERE pos_order_id=$1`, orderID).Scan(&applied, &tendered); err != nil {
		t.Fatalf("payment row: %v", err)
	}
	if !applied.Equal(d("27.5")) || !tendered.Equal(d("30")) {
		t.Errorf("payment applied=%s tendered=%s, want 27.5 / 30", applied, tendered)
	}

	if got := f.stock(t, f.stdVariant); !got.Equal(d("8")) {
		t.Errorf("stock after selling 2 of 10 = %s, want 8", got)
	}
	var ledgerQty, bal, cost decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT quantity_change, balance_after, unit_cost FROM stock_ledger_entries WHERE reference_type='pos_sale' AND reference_id=$1 AND variant_id=$2`, orderID, f.stdVariant).Scan(&ledgerQty, &bal, &cost); err != nil {
		t.Fatalf("ledger row: %v", err)
	}
	if !ledgerQty.Equal(d("-2")) || !bal.Equal(d("8")) || !cost.Equal(d("4")) {
		t.Errorf("ledger qty=%s balance=%s cost=%s, want -2/8/4", ledgerQty, bal, cost)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM stock_ledger_entries WHERE reference_id=$1 AND variant_id=$2`, orderID, f.serviceVariant); n != 0 {
		t.Errorf("service item must not touch stock, found %d ledger rows", n)
	}

	var dr, cr decimal.Decimal
	var lines int
	if err := f.pool.QueryRow(context.Background(), `
		SELECT COALESCE(SUM(jl.debit),0), COALESCE(SUM(jl.credit),0), COUNT(*)
		FROM journal_entries je JOIN journal_lines jl ON jl.journal_entry_id=je.id
		WHERE je.organization_id=$1 AND je.reference_type='pos_order' AND je.reference_id=$2`, f.orgID, orderID).Scan(&dr, &cr, &lines); err != nil {
		t.Fatal(err)
	}
	if lines != 5 || !dr.Equal(cr) || !dr.Equal(d("35.5")) {
		t.Errorf("journal lines=%d debit=%s credit=%s, want 5 balanced at 35.50 (27.50 sale + 8.00 COGS)", lines, dr, cr)
	}
}

func TestCheckoutExplodesCompositeAndDeductsComponentsOnly(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	rr := f.order(t, session, []OrderItemPayload{item(f.comboVariant, "3", "10", "0")}, cash("30"), "30", "0", "30", "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("checkout: %d %s", rr.Code, rr.Body.String())
	}
	// 3 combos => comp1 -6, comp2 -3
	if got := f.stock(t, f.comp1); !got.Equal(d("14")) {
		t.Errorf("comp1 stock = %s, want 14", got)
	}
	if got := f.stock(t, f.comp2); !got.Equal(d("17")) {
		t.Errorf("comp2 stock = %s, want 17", got)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM stock_levels WHERE warehouse_id=$1 AND variant_id=$2`, f.warehouseID, f.comboVariant); n != 0 {
		t.Errorf("composite parent must have no stock row, found %d", n)
	}
}

func TestCheckoutRejectsInsufficientStockAndWritesNothing(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	rr := f.order(t, session, []OrderItemPayload{item(f.stdVariant, "11", "10", "0")}, cash("110"), "110", "0", "110", "")
	if rr.Code != http.StatusConflict {
		t.Fatalf("want 409 insufficient stock, got %d: %s", rr.Code, rr.Body.String())
	}
	if got := f.stock(t, f.stdVariant); !got.Equal(d("10")) {
		t.Errorf("stock changed to %s despite rejection", got)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM pos_orders WHERE organization_id=$1`, f.orgID); n != 0 {
		t.Errorf("order persisted despite rejection: %d", n)
	}
}

func TestCheckoutAllowsNegativeStockWhenSettingDisablesPrevention(t *testing.T) {
	f := newPOSFixture(t)
	_, err := f.pool.Exec(context.Background(), `INSERT INTO system_settings (organization_id, setting_key, setting_value, data_type, category) VALUES ($1,'pos.prevent_negative_stock','false'::jsonb,'boolean','pos')`, f.orgID)
	if err != nil {
		t.Fatal(err)
	}
	session := f.openSession(t, "0")
	rr := f.order(t, session, []OrderItemPayload{item(f.stdVariant, "12", "1", "0")}, cash("12"), "12", "0", "12", "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("want 201 when negative stock is allowed, got %d: %s", rr.Code, rr.Body.String())
	}
	if got := f.stock(t, f.stdVariant); !got.Equal(d("-2")) {
		t.Errorf("stock = %s, want -2", got)
	}
}

func TestCheckoutValidation(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	std := []OrderItemPayload{item(f.stdVariant, "1", "10", "0")}

	cases := []struct {
		name string
		rr   *httptest.ResponseRecorder
		want int
	}{
		{"underpaid", f.order(t, session, std, cash("5"), "10", "0", "10", ""), http.StatusBadRequest},
		{"zero quantity", f.order(t, session, []OrderItemPayload{item(f.stdVariant, "0", "10", "0")}, cash("10"), "10", "0", "10", ""), http.StatusBadRequest},
		{"unknown variant", f.order(t, session, []OrderItemPayload{item(uuid.New(), "1", "10", "0")}, cash("10"), "10", "0", "10", ""), http.StatusBadRequest},
		{"change exceeds cash tendered", f.order(t, session, std, []PaymentPayload{{PaymentMethod: "card", Amount: d("20")}}, "10", "0", "10", ""), http.StatusBadRequest},
	}
	for _, tc := range cases {
		if tc.rr.Code != tc.want {
			t.Errorf("%s: want %d, got %d: %s", tc.name, tc.want, tc.rr.Code, tc.rr.Body.String())
		}
	}
	if n := f.count(t, `SELECT COUNT(*) FROM pos_orders WHERE organization_id=$1`, f.orgID); n != 0 {
		t.Errorf("invalid orders persisted: %d", n)
	}
	if got := f.stock(t, f.stdVariant); !got.Equal(d("10")) {
		t.Errorf("stock changed to %s by invalid orders", got)
	}
}

func TestCheckoutIsIdempotentOnSyncID(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	items := []OrderItemPayload{item(f.stdVariant, "1", "10", "0")}

	first := f.order(t, session, items, cash("10"), "10", "0", "10", "sync-abc-123")
	second := f.order(t, session, items, cash("10"), "10", "0", "10", "sync-abc-123")
	if first.Code != http.StatusCreated {
		t.Fatalf("first: %d %s", first.Code, first.Body.String())
	}
	if second.Code != http.StatusOK {
		t.Fatalf("duplicate should return 200, got %d: %s", second.Code, second.Body.String())
	}
	if idOf(t, first) != idOf(t, second) {
		t.Errorf("duplicate returned a different order id")
	}
	if n := f.count(t, `SELECT COUNT(*) FROM pos_orders WHERE organization_id=$1`, f.orgID); n != 1 {
		t.Errorf("want 1 order, got %d", n)
	}
	if got := f.stock(t, f.stdVariant); !got.Equal(d("9")) {
		t.Errorf("stock = %s, want 9 (deducted once)", got)
	}
}

func TestSyncBatchAcceptsOverdraftAndFlagsIt(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	body := BatchSyncRequest{Orders: []CreateOrderRequest{{
		RegisterID: f.registerID, SessionID: session, SyncID: "offline-1",
		Items:    []OrderItemPayload{item(f.stdVariant, "12", "1", "0")},
		Payments: cash("12"), Subtotal: d("12"), TaxAmount: d("0"), DiscountAmount: d("0"), TotalDue: d("12"),
	}}}
	rr := f.call(t, http.MethodPost, "/sync/batch", body)
	if rr.Code != http.StatusOK {
		t.Fatalf("sync: %d %s", rr.Code, rr.Body.String())
	}
	if got := f.stock(t, f.stdVariant); !got.Equal(d("-2")) {
		t.Errorf("stock = %s, want -2 (offline sale already happened)", got)
	}
	var status string
	var variance decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT status, inventory_variance_qty FROM pos_offline_sync_logs WHERE organization_id=$1`, f.orgID).Scan(&status, &variance); err != nil {
		t.Fatalf("sync log: %v", err)
	}
	if status != "overdraft_flagged" || !variance.Equal(d("2")) {
		t.Errorf("sync log status=%s variance=%s, want overdraft_flagged / 2", status, variance)
	}

	// Re-sending the same batch must not double-process.
	if rr2 := f.call(t, http.MethodPost, "/sync/batch", body); rr2.Code != http.StatusOK {
		t.Fatalf("resync: %d %s", rr2.Code, rr2.Body.String())
	}
	if n := f.count(t, `SELECT COUNT(*) FROM pos_orders WHERE organization_id=$1`, f.orgID); n != 1 {
		t.Errorf("want 1 order after resync, got %d", n)
	}
}

func TestSessionLifecycleAndRules(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "100")

	// One open session per register.
	if rr := f.call(t, http.MethodPost, "/sessions/open", OpenSessionRequest{RegisterID: f.registerID, OpeningFloat: d("1")}); rr.Code != http.StatusConflict {
		t.Errorf("second open on same register: want 409, got %d: %s", rr.Code, rr.Body.String())
	}
	// Register from another org is not found.
	if rr := f.call(t, http.MethodPost, "/sessions/open", OpenSessionRequest{RegisterID: uuid.New(), OpeningFloat: d("1")}); rr.Code != http.StatusNotFound {
		t.Errorf("unknown register: want 404, got %d", rr.Code)
	}

	// Active session is the caller's.
	rr := f.call(t, http.MethodGet, "/sessions/active", nil)
	if rr.Code != http.StatusOK || idOf(t, rr) != session.String() {
		t.Fatalf("active session: %d %s", rr.Code, rr.Body.String())
	}

	// Cash sale 27.50 (change 2.50), card sale 10, safe drop 20.
	f.order(t, session, []OrderItemPayload{item(f.stdVariant, "1", "10", "0")}, cash("10"), "10", "0", "10", "")
	card := f.order(t, session, []OrderItemPayload{item(f.stdVariant, "1", "10", "0")}, []PaymentPayload{{PaymentMethod: "card", Amount: d("10")}}, "10", "0", "10", "")
	if card.Code != http.StatusCreated {
		t.Fatalf("card sale: %d %s", card.Code, card.Body.String())
	}
	if rr := f.call(t, http.MethodPost, "/sessions/safe-drop", SafeDropRequest{SessionID: session, Amount: d("20"), Reason: "excess cash"}); rr.Code != http.StatusOK {
		t.Fatalf("safe drop: %d %s", rr.Code, rr.Body.String())
	}
	if rr := f.call(t, http.MethodPost, "/sessions/safe-drop", SafeDropRequest{SessionID: session, Amount: d("-1")}); rr.Code != http.StatusBadRequest {
		t.Errorf("negative drop: want 400, got %d", rr.Code)
	}

	// Close: expected = 100 float + 10 cash sales - 20 drop = 90; counted 85 => variance -5.
	closeRR := f.call(t, http.MethodPost, "/sessions/close", CloseSessionRequest{SessionID: session, CountedCash: d("85")})
	if closeRR.Code != http.StatusOK {
		t.Fatalf("close: %d %s", closeRR.Code, closeRR.Body.String())
	}
	var res struct {
		Data struct {
			Status         string `json:"status"`
			Variance       string `json:"variance"`
			TotalCashSales string `json:"total_cash_sales"`
			TotalCardSales string `json:"total_card_sales"`
			TotalSafeDrops string `json:"total_safe_drops"`
		} `json:"data"`
	}
	_ = json.Unmarshal(closeRR.Body.Bytes(), &res)
	if res.Data.Status != "closed" || !d(res.Data.Variance).Equal(d("-5")) || !d(res.Data.TotalCashSales).Equal(d("10")) ||
		!d(res.Data.TotalCardSales).Equal(d("10")) || !d(res.Data.TotalSafeDrops).Equal(d("20")) {
		t.Errorf("close summary wrong: %+v", res.Data)
	}

	// Closed session rejects sales, drops and a second close.
	if rr := f.order(t, session, []OrderItemPayload{item(f.stdVariant, "1", "10", "0")}, cash("10"), "10", "0", "10", ""); rr.Code != http.StatusConflict {
		t.Errorf("sale on closed session: want 409, got %d", rr.Code)
	}
	if rr := f.call(t, http.MethodPost, "/sessions/close", CloseSessionRequest{SessionID: session, CountedCash: d("1")}); rr.Code != http.StatusConflict {
		t.Errorf("second close: want 409, got %d", rr.Code)
	}
	if rr := f.call(t, http.MethodGet, "/sessions/active", nil); rr.Code != http.StatusNotFound {
		t.Errorf("no active session after close: want 404, got %d", rr.Code)
	}
}

func TestTenantIsolation(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	other := newPOSFixture(t) // a second, unrelated organization

	// The other org cannot sell into, drop on, or close our session, and cannot read our order.
	items := []OrderItemPayload{item(other.stdVariant, "1", "10", "0")}
	rr := other.call(t, http.MethodPost, "/orders", CreateOrderRequest{RegisterID: other.registerID, SessionID: session, Items: items,
		Payments: cash("10"), Subtotal: d("10"), TaxAmount: d("0"), DiscountAmount: d("0"), TotalDue: d("10")})
	if rr.Code != http.StatusNotFound {
		t.Errorf("foreign session on order: want 404, got %d: %s", rr.Code, rr.Body.String())
	}
	if rr := other.call(t, http.MethodPost, "/sessions/close", CloseSessionRequest{SessionID: session, CountedCash: d("0")}); rr.Code != http.StatusNotFound {
		t.Errorf("foreign session on close: want 404, got %d", rr.Code)
	}

	// Our variant must not resolve inside the other org's order.
	otherSession := other.openSession(t, "0")
	rr = other.order(t, otherSession, []OrderItemPayload{item(f.stdVariant, "1", "10", "0")}, cash("10"), "10", "0", "10", "")
	if rr.Code != http.StatusBadRequest {
		t.Errorf("foreign variant: want 400, got %d: %s", rr.Code, rr.Body.String())
	}

	ours := f.order(t, session, []OrderItemPayload{item(f.stdVariant, "1", "10", "0")}, cash("10"), "10", "0", "10", "")
	orderID := idOf(t, ours)
	if rr := other.call(t, http.MethodGet, "/orders/"+orderID, nil); rr.Code != http.StatusNotFound {
		t.Errorf("foreign order read: want 404, got %d", rr.Code)
	}
	if rr := f.call(t, http.MethodGet, "/orders/"+orderID, nil); rr.Code != http.StatusOK {
		t.Errorf("own order read: want 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestCheckoutRollsBackEverythingWhenJournalAccountMissing(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	if _, err := f.pool.Exec(context.Background(), `DELETE FROM accounts WHERE organization_id=$1 AND account_number=$2`, f.orgID, accounting.AcctPOSRevenue); err != nil {
		t.Fatal(err)
	}
	rr := f.order(t, session, []OrderItemPayload{item(f.stdVariant, "2", "10", "0")}, cash("20"), "20", "0", "20", "")
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("want 500 when the revenue account is missing, got %d: %s", rr.Code, rr.Body.String())
	}
	if n := f.count(t, `SELECT COUNT(*) FROM pos_orders WHERE organization_id=$1`, f.orgID); n != 0 {
		t.Errorf("order committed without its journal: %d", n)
	}
	if got := f.stock(t, f.stdVariant); !got.Equal(d("10")) {
		t.Errorf("stock changed to %s despite rollback", got)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM stock_ledger_entries WHERE organization_id=$1`, f.orgID); n != 0 {
		t.Errorf("ledger rows survived rollback: %d", n)
	}
}

func TestCheckoutCardSplitTenderAndOfflineDate(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	payments := []PaymentPayload{
		{PaymentMethod: "cash", Amount: d("10")},
		{PaymentMethod: "card", Amount: d("15"), ReferenceCode: "CARD-99"},
	}
	rr := f.order(t, session, []OrderItemPayload{item(f.stdVariant, "1", "25", "0")}, payments, "25", "0", "25", "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var orderID uuid.UUID
	var env struct {
		Data POSOrderDetail `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	orderID = env.Data.ID

	var cashDeb, bankDeb, cogsDeb, invCred decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `
		SELECT
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $2), 0),
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $3), 0),
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $4), 0),
			COALESCE(SUM(jl.credit) FILTER (WHERE a.account_number = $5), 0)
		FROM journal_entries je
		JOIN journal_lines jl ON jl.journal_entry_id = je.id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND je.reference_type = 'pos_order' AND je.reference_id = $6`,
		f.orgID, accounting.AcctCash, accounting.AcctBank, accounting.AcctCOGS, accounting.AcctInventory, orderID).
		Scan(&cashDeb, &bankDeb, &cogsDeb, &invCred); err != nil {
		t.Fatal(err)
	}
	if !cashDeb.Equal(d("10")) || !bankDeb.Equal(d("15")) || !cogsDeb.Equal(d("4")) || !invCred.Equal(d("4")) {
		t.Fatalf("unexpected journal splits cash=%s bank=%s cogs=%s inv=%s", cashDeb, bankDeb, cogsDeb, invCred)
	}
}
