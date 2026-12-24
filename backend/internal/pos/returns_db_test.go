package pos

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// sell records a cash sale of one line and returns the order and line ids.
func (f *posFixture) sell(t *testing.T, session uuid.UUID, line OrderItemPayload) (orderID, lineID uuid.UUID) {
	t.Helper()
	total := line.LineTotal.String()
	rr := f.order(t, session, []OrderItemPayload{line}, cash(total), line.LineTotal.Sub(line.TaxAmount).String(), line.TaxAmount.String(), total, "")
	if rr.Code != http.StatusCreated {
		t.Fatalf("sell: %d %s", rr.Code, rr.Body.String())
	}
	orderID = uuid.MustParse(idOf(t, rr))
	if err := f.pool.QueryRow(context.Background(), `SELECT id FROM pos_order_items WHERE pos_order_id=$1`, orderID).Scan(&lineID); err != nil {
		t.Fatal(err)
	}
	return orderID, lineID
}

func returnReq(session, line uuid.UUID, qty, action string) ReturnRequest {
	return ReturnRequest{RequestID: uuid.New(), SessionID: session, RefundMethod: "cash", Reason: "Wrong size",
		Items: []ReturnItemRequest{{OrderItemID: line, Quantity: d(qty), InventoryAction: action}}}
}

func (f *posFixture) refund(t *testing.T, order uuid.UUID, req ReturnRequest, wantStatus int) ReturnDetail {
	t.Helper()
	rr := f.call(t, http.MethodPost, "/orders/"+order.String()+"/return", req)
	if rr.Code != wantStatus {
		t.Fatalf("return: status %d, want %d: %s", rr.Code, wantStatus, rr.Body.String())
	}
	var res struct {
		Data ReturnDetail `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res.Data
}

// ledgerNet is debits minus credits on one account across the organization.
func (f *posFixture) ledgerNet(t *testing.T, account string) decimal.Decimal {
	t.Helper()
	var n decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `
		SELECT COALESCE(SUM(l.debit - l.credit), 0) FROM journal_lines l
		JOIN journal_entries e ON e.id = l.journal_entry_id JOIN accounts a ON a.id = l.account_id
		WHERE e.organization_id = $1 AND a.account_number = $2`, f.orgID, account).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPartialReturnsAddUpExactlyAndReverseStockAndJournal(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "100")
	// 3 units charged 10.00 in total: thirds do not divide evenly.
	line := item(f.stdVariant, "3", "3", "1")
	line.LineTotal = d("10")
	order, lineID := f.sell(t, session, line)

	var refunded []decimal.Decimal
	for range 3 {
		refunded = append(refunded, f.refund(t, order, returnReq(session, lineID, "1", "restock"), http.StatusCreated).RefundAmount)
	}
	if sum := refunded[0].Add(refunded[1]).Add(refunded[2]); !sum.Equal(d("10")) {
		t.Fatalf("refunds %v sum to %s, want 10", refunded, sum)
	}
	if got := f.stock(t, f.stdVariant); !got.Equal(d("10")) {
		t.Fatalf("stock = %s, want 10", got)
	}
	for _, account := range []string{"1010", "4010", "2110", "5010", "1300"} {
		if got := f.ledgerNet(t, account); !got.IsZero() {
			t.Errorf("account %s nets to %s after a full return, want 0", account, got)
		}
	}
	f.refund(t, order, returnReq(session, lineID, "1", "restock"), http.StatusConflict)
}

func TestReturnIsIdempotentAndScopedToTheOrganization(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "100")
	order, lineID := f.sell(t, session, item(f.stdVariant, "2", "10", "2"))

	req := returnReq(session, lineID, "1", "restock")
	first := f.refund(t, order, req, http.StatusCreated)
	again := f.refund(t, order, req, http.StatusOK)
	if again.ID != first.ID || f.count(t, `SELECT COUNT(*) FROM pos_returns WHERE organization_id=$1`, f.orgID) != 1 {
		t.Fatalf("retry recorded a second return")
	}
	if got := f.stock(t, f.stdVariant); !got.Equal(d("9")) {
		t.Fatalf("stock = %s, want 9", got)
	}

	other := newPOSFixture(t)
	otherSession := other.openSession(t, "0")
	other.refund(t, order, returnReq(otherSession, lineID, "1", "restock"), http.StatusNotFound)
	rr := other.call(t, http.MethodGet, "/orders", nil)
	if rr.Code != http.StatusOK || !jsonEmptyData(t, rr.Body.Bytes()) {
		t.Fatalf("another organization sees orders: %d %s", rr.Code, rr.Body.String())
	}
}

func jsonEmptyData(t *testing.T, b []byte) bool {
	t.Helper()
	var res struct {
		Data []OrderSummary `json:"data"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	return len(res.Data) == 0
}

func TestCashRefundsReduceTheShiftAndShowInHistory(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "100")
	order, lineID := f.sell(t, session, item(f.stdVariant, "2", "10", "2"))
	f.refund(t, order, returnReq(session, lineID, "1", "write_off"), http.StatusCreated)

	rr := f.call(t, http.MethodGet, "/orders?search=POS&per_page=5", nil)
	var list struct {
		Data []OrderSummary `json:"data"`
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Meta.Total != 1 || !list.Data[0].ReturnedAmount.Equal(d("11")) || !list.Data[0].TotalAmount.Equal(d("22")) {
		t.Fatalf("history = %s", rr.Body.String())
	}

	// float 100 + cash sale 22 - refund 11
	closed := f.call(t, http.MethodPost, "/sessions/close", CloseSessionRequest{SessionID: session, CountedCash: d("111")})
	var res struct {
		Data CashierSessionDetail `json:"data"`
	}
	if err := json.Unmarshal(closed.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !res.Data.Variance.IsZero() || !res.Data.TotalRefunds.Equal(d("11")) {
		t.Fatalf("close = %s", closed.Body.String())
	}
	// A written-off return leaves the goods out of stock, and a closed shift cannot refund.
	if got := f.stock(t, f.stdVariant); !got.Equal(d("8")) {
		t.Fatalf("stock = %s, want 8", got)
	}
	f.refund(t, order, returnReq(session, lineID, "1", "restock"), http.StatusConflict)
}

func TestReturningACompositeRestocksItsComponents(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	order, lineID := f.sell(t, session, item(f.comboVariant, "2", "5", "0"))
	f.refund(t, order, returnReq(session, lineID, "1", "restock"), http.StatusCreated)
	if c1, c2 := f.stock(t, f.comp1), f.stock(t, f.comp2); !c1.Equal(d("18")) || !c2.Equal(d("19")) {
		t.Fatalf("components = %s, %s, want 18, 19", c1, c2)
	}

	// Lines sold before stock was recorded per line cannot be unpicked for a composite.
	if _, err := f.pool.Exec(context.Background(), `UPDATE pos_order_items SET stock_deductions = NULL WHERE id = $1`, lineID); err != nil {
		t.Fatal(err)
	}
	f.refund(t, order, returnReq(session, lineID, "1", "restock"), http.StatusUnprocessableEntity)
	f.refund(t, order, returnReq(session, lineID, "1", "quarantine_damaged"), http.StatusCreated)
}

func TestReturningAServiceOrAnOldStockLine(t *testing.T) {
	f := newPOSFixture(t)
	session := f.openSession(t, "0")
	order, lineID := f.sell(t, session, item(f.serviceVariant, "1", "7", "0"))
	f.refund(t, order, returnReq(session, lineID, "1", "restock"), http.StatusCreated)

	order, lineID = f.sell(t, session, item(f.stdVariant, "1", "10", "0"))
	if _, err := f.pool.Exec(context.Background(), `UPDATE pos_order_items SET stock_deductions = NULL WHERE id = $1`, lineID); err != nil {
		t.Fatal(err)
	}
	f.refund(t, order, returnReq(session, lineID, "1", "restock"), http.StatusCreated)
	if got := f.stock(t, f.stdVariant); !got.Equal(d("10")) {
		t.Fatalf("stock = %s, want 10", got)
	}
}
