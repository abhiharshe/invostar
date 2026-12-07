package pos

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestOpenAndCloseCashierSession(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	// 1. Open Session
	openPayload := OpenSessionRequest{
		RegisterID:   uuid.New(),
		OpeningFloat: decimal.NewFromInt(200),
		Notes:        "Morning shift",
	}
	openBody, _ := json.Marshal(openPayload)
	openReq := httptest.NewRequest(http.MethodPost, "/sessions/open", bytes.NewReader(openBody))
	openRr := httptest.NewRecorder()
	router.ServeHTTP(openRr, openReq)

	if openRr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for session open, got %d: %s", openRr.Code, openRr.Body.String())
	}

	var openRes map[string]interface{}
	_ = json.Unmarshal(openRr.Body.Bytes(), &openRes)
	sessData := openRes["data"].(map[string]interface{})
	sessionID := sessData["id"].(string)

	// 2. Close Session with Counted Cash ($200 float + 0 sales = $200 expected)
	closePayload := CloseSessionRequest{
		SessionID:   uuid.MustParse(sessionID),
		CountedCash: decimal.NewFromInt(195), // $5 shortage
		Notes:       "Shift end physical count",
	}
	closeBody, _ := json.Marshal(closePayload)
	closeReq := httptest.NewRequest(http.MethodPost, "/sessions/close", bytes.NewReader(closeBody))
	closeRr := httptest.NewRecorder()
	router.ServeHTTP(closeRr, closeReq)

	if closeRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for session close, got %d: %s", closeRr.Code, closeRr.Body.String())
	}

	var closeRes map[string]interface{}
	_ = json.Unmarshal(closeRr.Body.Bytes(), &closeRes)
	closedData := closeRes["data"].(map[string]interface{})
	if closedData["status"] != "closed" {
		t.Errorf("expected closed status, got %v", closedData["status"])
	}
	if closedData["variance"].(string) != "-5" {
		t.Errorf("expected variance -5, got %v", closedData["variance"])
	}
}

func TestCreateOrderAndChangeCalculation(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	regID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	sessID := uuid.MustParse("00000000-0000-0000-0000-000000000010")

	// Order: 2 T-Shirts @ $25 = $50, VAT $5, Total Due $55. Tender: $100 cash. Change: $45.
	orderPayload := CreateOrderRequest{
		RegisterID:   regID,
		SessionID:    sessID,
		CustomerName: "Guest / Walk-In Customer",
		Subtotal:     decimal.NewFromFloat(50.00),
		TaxAmount:    decimal.NewFromFloat(5.00),
		TotalDue:     decimal.NewFromFloat(55.00),
		Items: []OrderItemPayload{
			{
				VariantID:        uuid.New(),
				SKU:              "TSHIRT-01",
				ProductName:      "Classic Cotton Tee",
				Quantity:         decimal.NewFromInt(2),
				UOMCode:          "pcs",
				ConversionFactor: decimal.NewFromInt(1),
				UnitPrice:        decimal.NewFromFloat(25.00),
				LineTotal:        decimal.NewFromFloat(50.00),
			},
		},
		Payments: []PaymentPayload{
			{
				PaymentMethod: "cash",
				Amount:        decimal.NewFromFloat(100.00),
			},
		},
	}

	body, _ := json.Marshal(orderPayload)
	req := httptest.NewRequest(http.MethodPost, "/orders", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for order, got %d: %s", rr.Code, rr.Body.String())
	}

	var res map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	data := res["data"].(map[string]interface{})

	if data["change_given"].(string) != "45" {
		t.Errorf("expected change 45, got %v", data["change_given"])
	}
	if data["customer_name"] != "Guest / Walk-In Customer" {
		t.Errorf("expected Guest customer, got %v", data["customer_name"])
	}
}

func TestBatchSyncIdempotency(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	syncUUID := "sync-test-uuid-9999"
	syncPayload := BatchSyncRequest{
		Orders: []CreateOrderRequest{
			{
				SyncID:   syncUUID,
				TotalDue: decimal.NewFromFloat(25.00),
			},
		},
	}

	body, _ := json.Marshal(syncPayload)

	// First Batch Sync
	req1 := httptest.NewRequest(http.MethodPost, "/sync/batch", bytes.NewReader(body))
	rr1 := httptest.NewRecorder()
	router.ServeHTTP(rr1, req1)

	var res1 map[string]interface{}
	_ = json.Unmarshal(rr1.Body.Bytes(), &res1)
	data1, ok1 := res1["data"].(map[string]interface{})
	if !ok1 || data1["processed_count"].(float64) != 1 {
		t.Errorf("expected 1 processed order on first sync, got %v", res1)
	}

	// Repeated Batch Sync (Idempotent duplicate)
	req2 := httptest.NewRequest(http.MethodPost, "/sync/batch", bytes.NewReader(body))
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, req2)

	var res2 map[string]interface{}
	_ = json.Unmarshal(rr2.Body.Bytes(), &res2)
	data2, ok2 := res2["data"].(map[string]interface{})
	if !ok2 || data2["processed_count"].(float64) != 0 {
		t.Errorf("expected 0 processed on duplicate sync, got %v", res2)
	}
}
