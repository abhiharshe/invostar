package inventory

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestGetStockMatrix(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	req := httptest.NewRequest(http.MethodGet, "/stock-matrix", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var res map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	data := res["data"].([]interface{})
	if len(data) < 2 {
		t.Errorf("expected at least 2 seeded stock balances, got %d", len(data))
	}
}

func TestStockAdjustmentAndOverdraftPrevention(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	whID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	varID := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	// Case 1: Valid Adjustment (-10 units for damaged goods)
	payload := CreateAdjustmentRequest{
		WarehouseID:      whID,
		VariantID:        varID,
		QuantityAdjusted: decimal.NewFromInt(-10),
		ReasonCode:       "damaged",
		Notes:            "Water leak damage on shelf B",
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/adjustments", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created, got %d: %s", rr.Code, rr.Body.String())
	}

	// Verify ledger contains the movement
	ledgerReq := httptest.NewRequest(http.MethodGet, "/ledger", nil)
	ledgerRr := httptest.NewRecorder()
	router.ServeHTTP(ledgerRr, ledgerReq)

	var ledgerRes map[string]interface{}
	_ = json.Unmarshal(ledgerRr.Body.Bytes(), &ledgerRes)
	ledgerData := ledgerRes["data"].([]interface{})
	if len(ledgerData) == 0 {
		t.Error("expected stock movement in ledger, got empty")
	}

	// Case 2: Overdraft Prevention (attempting to adjust by -500 when only 110 remains)
	overdraftPayload := CreateAdjustmentRequest{
		WarehouseID:      whID,
		VariantID:        varID,
		QuantityAdjusted: decimal.NewFromInt(-500),
		ReasonCode:       "theft",
	}

	overdraftBody, _ := json.Marshal(overdraftPayload)
	overdraftReq := httptest.NewRequest(http.MethodPost, "/adjustments", bytes.NewReader(overdraftBody))
	overdraftRr := httptest.NewRecorder()
	router.ServeHTTP(overdraftRr, overdraftReq)

	if overdraftRr.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict for overdraft adjustment, got %d", overdraftRr.Code)
	}
}

func TestStockTransferLifecycle(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	whSource := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	whDest := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	varID := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	// 1. Create Draft Transfer
	createPayload := CreateTransferRequest{
		SourceWarehouseID:      whSource,
		DestinationWarehouseID: whDest,
		Notes:                  "Inter-branch replenishment",
		Items: []TransferItemDetail{
			{
				VariantID:          varID,
				SKU:                "TSHIRT-BLK-M",
				VariantName:        "Black / Medium",
				QuantityDispatched: decimal.NewFromInt(20),
				UOMCode:            "pcs",
			},
		},
	}

	body, _ := json.Marshal(createPayload)
	req := httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201 for transfer creation, got %d: %s", rr.Code, rr.Body.String())
	}

	var res map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	created := res["data"].(map[string]interface{})
	transferID := created["id"].(string)

	// 2. Dispatch Transfer
	dispatchReq := httptest.NewRequest(http.MethodPost, "/transfers/"+transferID+"/dispatch", nil)
	dispatchRr := httptest.NewRecorder()
	router.ServeHTTP(dispatchRr, dispatchReq)

	if dispatchRr.Code != http.StatusOK {
		t.Fatalf("expected status 200 for dispatch, got %d: %s", dispatchRr.Code, dispatchRr.Body.String())
	}

	// 3. Receive Transfer at Destination
	receiveReq := httptest.NewRequest(http.MethodPost, "/transfers/"+transferID+"/receive", nil)
	receiveRr := httptest.NewRecorder()
	router.ServeHTTP(receiveRr, receiveReq)

	if receiveRr.Code != http.StatusOK {
		t.Fatalf("expected status 200 for receive, got %d: %s", receiveRr.Code, receiveRr.Body.String())
	}

	var receiveRes map[string]interface{}
	_ = json.Unmarshal(receiveRr.Body.Bytes(), &receiveRes)
	receivedTransfer := receiveRes["data"].(map[string]interface{})
	if receivedTransfer["status"] != "received" {
		t.Errorf("expected status 'received', got %v", receivedTransfer["status"])
	}
}

