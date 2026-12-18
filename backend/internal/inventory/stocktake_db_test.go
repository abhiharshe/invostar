package inventory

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

type stkEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	org    testdb.Org
	router http.Handler
}

func newStkEnv(t *testing.T, pool *pgxpool.Pool, org testdb.Org) *stkEnv {
	h := NewHandler(pool, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authctx.WithIdentity(r.Context(), authctx.Identity{
				IsSuperadmin: true, OrganizationID: org.ID, UserID: uuid.New(),
			})))
		})
	})
	return &stkEnv{t: t, pool: pool, org: org, router: h.Routes()}
}

func (e *stkEnv) do(method, path string, body any) *httptest.ResponseRecorder {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	rr := httptest.NewRecorder()
	e.router.ServeHTTP(rr, req)
	return rr
}

// variant creates a variant in the test org; testdb.NewVariant can only be called once per org
// (fixed UOM category name), so later variants reuse the first one's UOM.
func (e *stkEnv) variant(sku string) uuid.UUID {
	e.t.Helper()
	ctx := context.Background()
	var uomID, productID, variantID uuid.UUID
	err := e.pool.QueryRow(ctx, `SELECT id FROM uoms WHERE organization_id = $1 LIMIT 1`, e.org.ID).Scan(&uomID)
	if err != nil {
		_, uomID = e.org.NewVariant(e.t, sku+"-seed")
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO products (organization_id, name, base_uom_id) VALUES ($1,$2,$3) RETURNING id`, e.org.ID, "Product "+sku, uomID).Scan(&productID); err != nil {
		e.t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO product_variants (organization_id, product_id, sku, variant_name) VALUES ($1,$2,$3,$3) RETURNING id`, e.org.ID, productID, sku).Scan(&variantID); err != nil {
		e.t.Fatal(err)
	}
	return variantID
}

func (e *stkEnv) setStock(variant uuid.UUID, qty int64, cost int64) {
	e.t.Helper()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE product_variants SET cost_price = $2 WHERE id = $1`, variant, cost); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `
		INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand) VALUES ($1,$2,$3,$4)
		ON CONFLICT (warehouse_id, variant_id) DO UPDATE SET quantity_on_hand = $4`,
		e.org.ID, e.org.WarehouseID, variant, qty); err != nil {
		e.t.Fatal(err)
	}
}

func (e *stkEnv) onHand(variant uuid.UUID) decimal.Decimal {
	var q decimal.Decimal
	if err := e.pool.QueryRow(context.Background(), `SELECT quantity_on_hand FROM stock_levels WHERE warehouse_id=$1 AND variant_id=$2`,
		e.org.WarehouseID, variant).Scan(&q); err != nil {
		e.t.Fatal(err)
	}
	return q
}

func (e *stkEnv) create() StocktakeSession {
	e.t.Helper()
	rr := e.do(http.MethodPost, "/stocktakes", CreateStocktakeRequest{WarehouseID: e.org.WarehouseID})
	if rr.Code != http.StatusCreated {
		e.t.Fatalf("create stocktake: %d %s", rr.Code, rr.Body.String())
	}
	return decodeStk(e.t, rr)
}

func decodeStk(t *testing.T, rr *httptest.ResponseRecorder) StocktakeSession {
	var env struct {
		Data StocktakeSession `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	return env.Data
}

func (e *stkEnv) count(id uuid.UUID, v uuid.UUID, qty int64) {
	e.t.Helper()
	rr := e.do(http.MethodPut, "/stocktakes/"+id.String()+"/counts", map[string]any{
		"items": []StocktakeCountItem{{VariantID: v, CountedQty: decimal.NewFromInt(qty)}},
	})
	if rr.Code != http.StatusOK {
		e.t.Fatalf("count: %d %s", rr.Code, rr.Body.String())
	}
}

func (e *stkEnv) action(id uuid.UUID, verb string) *httptest.ResponseRecorder {
	return e.do(http.MethodPost, "/stocktakes/"+id.String()+"/"+verb, nil)
}

func TestStocktakeApprovalPostsBalancedJournalsAndLedger(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	e := newStkEnv(t, pool, org)
	short := e.variant("STK-SHORT")
	over := e.variant("STK-OVER")
	same := e.variant("STK-SAME")
	e.setStock(short, 10, 12)
	e.setStock(over, 4, 5)
	e.setStock(same, 7, 3)

	s := e.create()
	if s.Status != "counting" || s.LineCount != 3 {
		t.Fatalf("want counting with 3 lines, got %s/%d", s.Status, s.LineCount)
	}
	// Blind: no expected quantity while counting.
	rr := e.do(http.MethodGet, "/stocktakes/"+s.ID.String(), nil)
	for _, l := range decodeStk(t, rr).Lines {
		if l.ExpectedQty != nil || l.VarianceQty != nil {
			t.Fatalf("expected quantities must be hidden while counting, got %+v", l)
		}
	}
	// Manual adjustments are frozen for the warehouse.
	adj := e.do(http.MethodPost, "/adjustments", CreateAdjustmentRequest{WarehouseID: org.WarehouseID, VariantID: same, QuantityAdjusted: decimal.NewFromInt(1)})
	if adj.Code != http.StatusConflict {
		t.Fatalf("adjustment during stocktake: want 409, got %d %s", adj.Code, adj.Body.String())
	}
	// A second session for the same warehouse is refused.
	if rr := e.do(http.MethodPost, "/stocktakes", CreateStocktakeRequest{WarehouseID: org.WarehouseID}); rr.Code != http.StatusConflict {
		t.Fatalf("second open session: want 409, got %d", rr.Code)
	}

	e.count(s.ID, short, 8) // -2 @12 = 24 shrinkage
	e.count(s.ID, over, 7)  // +3 @5 = 15 surplus
	e.count(s.ID, same, 7)  // no variance
	if rr := e.action(s.ID, "approve"); rr.Code != http.StatusConflict {
		t.Fatalf("approve before submit: want 409, got %d", rr.Code)
	}
	if rr := e.action(s.ID, "submit"); rr.Code != http.StatusOK {
		t.Fatalf("submit: %d %s", rr.Code, rr.Body.String())
	}
	if rr := e.do(http.MethodPut, "/stocktakes/"+s.ID.String()+"/counts", map[string]any{"items": []StocktakeCountItem{{VariantID: same, CountedQty: decimal.NewFromInt(1)}}}); rr.Code != http.StatusConflict {
		t.Fatalf("count after submit: want 409, got %d", rr.Code)
	}
	review := decodeStk(t, e.do(http.MethodGet, "/stocktakes/"+s.ID.String(), nil))
	for _, l := range review.Lines {
		if l.ExpectedQty == nil || l.CurrentQty == nil {
			t.Fatalf("review must show expected and current quantities: %+v", l)
		}
	}

	if rr := e.action(s.ID, "approve"); rr.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rr.Code, rr.Body.String())
	}
	if got := e.onHand(short); !got.Equal(decimal.NewFromInt(8)) {
		t.Fatalf("short on hand want 8, got %s", got)
	}
	if got := e.onHand(over); !got.Equal(decimal.NewFromInt(7)) {
		t.Fatalf("over on hand want 7, got %s", got)
	}
	if got := e.onHand(same); !got.Equal(decimal.NewFromInt(7)) {
		t.Fatalf("same on hand want 7, got %s", got)
	}

	var entries, ledger int
	var debit, credit, shrinkDr, shrinkCr decimal.Decimal
	ctx := context.Background()
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT je.id), COALESCE(SUM(jl.debit),0), COALESCE(SUM(jl.credit),0),
		       COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $2),0),
		       COALESCE(SUM(jl.credit) FILTER (WHERE a.account_number = $2),0)
		FROM journal_entries je JOIN journal_lines jl ON jl.journal_entry_id = je.id JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND je.reference_type = 'stock_adjustment'`,
		org.ID, accounting.AcctInventoryShrinkage).Scan(&entries, &debit, &credit, &shrinkDr, &shrinkCr); err != nil {
		t.Fatal(err)
	}
	if entries != 2 || !debit.Equal(credit) || !debit.Equal(decimal.NewFromInt(39)) {
		t.Fatalf("journals: want 2 balanced entries totalling 39, got %d entries Dr %s Cr %s", entries, debit, credit)
	}
	if !shrinkDr.Equal(decimal.NewFromInt(24)) || !shrinkCr.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("6030: want Dr 24 / Cr 15, got %s / %s", shrinkDr, shrinkCr)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_ledger_entries WHERE organization_id=$1 AND reference_type='adjustment'`, org.ID).Scan(&ledger); err != nil || ledger != 2 {
		t.Fatalf("want 2 stock ledger rows, got %d (%v)", ledger, err)
	}

	// Double approve is refused and posts nothing more.
	if rr := e.action(s.ID, "approve"); rr.Code != http.StatusConflict {
		t.Fatalf("double approve: want 409, got %d", rr.Code)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_ledger_entries WHERE organization_id=$1 AND reference_type='adjustment'`, org.ID).Scan(&ledger); err != nil || ledger != 2 {
		t.Fatalf("double approve changed ledger: %d", ledger)
	}
	// Cancel after approval is refused; warehouse is unfrozen again.
	if rr := e.action(s.ID, "cancel"); rr.Code != http.StatusConflict {
		t.Fatalf("cancel approved: want 409, got %d", rr.Code)
	}
	if rr := e.do(http.MethodPost, "/adjustments", CreateAdjustmentRequest{WarehouseID: org.WarehouseID, VariantID: same, QuantityAdjusted: decimal.NewFromInt(1)}); rr.Code != http.StatusCreated {
		t.Fatalf("adjustment after approval: want 201, got %d %s", rr.Code, rr.Body.String())
	}
}

func TestStocktakeNegativeStockRollsBackApproval(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	e := newStkEnv(t, pool, org)
	a := e.variant("STK-NEG-A")
	b := e.variant("STK-NEG-B")
	e.setStock(a, 10, 2)
	e.setStock(b, 10, 2)

	s := e.create()
	e.count(s.ID, a, 12) // +2, fine
	e.count(s.ID, b, 0)  // -10
	if rr := e.action(s.ID, "submit"); rr.Code != http.StatusOK {
		t.Fatalf("submit: %d", rr.Code)
	}
	// A sale drains B after the snapshot, so applying -10 would go negative.
	if _, err := pool.Exec(context.Background(), `UPDATE stock_levels SET quantity_on_hand = 4 WHERE warehouse_id=$1 AND variant_id=$2`, org.WarehouseID, b); err != nil {
		t.Fatal(err)
	}
	rr := e.action(s.ID, "approve")
	if rr.Code != http.StatusConflict {
		t.Fatalf("approve: want 409, got %d %s", rr.Code, rr.Body.String())
	}
	if got := e.onHand(a); !got.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("variant A must be untouched after rollback, got %s", got)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM journal_entries WHERE organization_id=$1 AND reference_type='stock_adjustment'`, org.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("no journals expected after rollback, got %d (%v)", n, err)
	}
	if st := decodeStk(t, e.do(http.MethodGet, "/stocktakes/"+s.ID.String(), nil)).Status; st != "submitted" {
		t.Fatalf("session must remain submitted, got %s", st)
	}
	// Cancel unfreezes the warehouse and touches nothing.
	if rr := e.action(s.ID, "cancel"); rr.Code != http.StatusOK {
		t.Fatalf("cancel: %d", rr.Code)
	}
	if rr := e.do(http.MethodPost, "/stocktakes", CreateStocktakeRequest{WarehouseID: org.WarehouseID}); rr.Code != http.StatusCreated {
		t.Fatalf("new session after cancel: want 201, got %d", rr.Code)
	}
}

func TestStocktakeCrossTenantIsolation(t *testing.T) {
	pool := testdb.NewPool(t)
	orgA := testdb.NewOrg(t, pool)
	orgB := testdb.NewOrg(t, pool)
	a := newStkEnv(t, pool, orgA)
	b := newStkEnv(t, pool, orgB)
	v := a.variant("STK-ISO")
	a.setStock(v, 5, 1)
	s := a.create()

	id := s.ID.String()
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/stocktakes/" + id},
		{http.MethodPut, "/stocktakes/" + id + "/counts"},
		{http.MethodPost, "/stocktakes/" + id + "/submit"},
		{http.MethodPost, "/stocktakes/" + id + "/approve"},
		{http.MethodPost, "/stocktakes/" + id + "/cancel"},
	} {
		var body any
		if c.method == http.MethodPut {
			body = map[string]any{"items": []StocktakeCountItem{{VariantID: v, CountedQty: decimal.NewFromInt(1)}}}
		}
		if rr := b.do(c.method, c.path, body); rr.Code != http.StatusNotFound {
			t.Errorf("%s %s from other tenant: want 404, got %d", c.method, c.path, rr.Code)
		}
	}
	// B cannot open a session on A's warehouse either.
	if rr := b.do(http.MethodPost, "/stocktakes", CreateStocktakeRequest{WarehouseID: orgA.WarehouseID}); rr.Code != http.StatusNotFound {
		t.Errorf("create on foreign warehouse: want 404, got %d", rr.Code)
	}
	var list struct {
		Data []StocktakeSession `json:"data"`
	}
	_ = json.Unmarshal(b.do(http.MethodGet, "/stocktakes", nil).Body.Bytes(), &list)
	if len(list.Data) != 0 {
		t.Errorf("other tenant list must be empty, got %d", len(list.Data))
	}
}
