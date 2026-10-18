package procurement

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestPOLandedCostAndGRNIntake(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	// 1. Create Purchase Order for 100 units at $50 each = $5,000 subtotal
	poReq := CreatePORequest{
		VendorID:             uuid.MustParse("c2000000-0000-0000-0000-000000000001"),
		VendorName:           "Highland Fabrics & Apparel Mills",
		WarehouseID:          uuid.MustParse("a1000000-0000-0000-0000-000000000001"),
		ExpectedDeliveryDays: 10,
		Items: []CreatePOLineItem{
			{
				VariantID:           uuid.MustParse("f1000000-0000-0000-0000-000000000001"),
				SKU:                 "AP-TEE-BLK-XL",
				ProductName:         "Classic Crewneck Tee - XL (Raw Mills Supply)",
				UOMID:               uuid.MustParse("d1000000-0000-0000-0000-000000000004"),
				UOMCode:             "PCS",
				UOMConversionFactor: decimal.NewFromInt(1),
				QuantityOrdered:     decimal.NewFromInt(100),
				UnitCost:            decimal.NewFromFloat(50.00),
			},
		},
	}

	body, _ := json.Marshal(poReq)
	req := httptest.NewRequest(http.MethodPost, "/purchase-orders", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rr.Code, rr.Body.String())
	}

	var poRes map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &poRes)
	poID := poRes["data"].(map[string]interface{})["id"].(string)

	// 2. Receive GRN with $500 Freight + $500 Customs = $1,000 Total Landed Cost
	// For 100 units, allocated landed cost is $10/unit, so final unit cost should be $50 + $10 = $60.
	grnReq := ReceiveGRNRequest{
		LandedCostFreight: decimal.NewFromFloat(500.00),
		LandedCostCustoms: decimal.NewFromFloat(500.00),
		Items: []ReceiveGRNLineItem{
			{
				VariantID:        uuid.MustParse("f1000000-0000-0000-0000-000000000001"),
				QuantityReceived: decimal.NewFromInt(100),
				BatchNumber:      "LOT-2026-X1",
			},
		},
	}

	grnBody, _ := json.Marshal(grnReq)
	reqGRN := httptest.NewRequest(http.MethodPost, "/purchase-orders/"+poID+"/grn", bytes.NewReader(grnBody))
	rrGRN := httptest.NewRecorder()
	router.ServeHTTP(rrGRN, reqGRN)

	if rrGRN.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rrGRN.Code, rrGRN.Body.String())
	}

	var grnRes map[string]interface{}
	_ = json.Unmarshal(rrGRN.Body.Bytes(), &grnRes)
	grnData := grnRes["data"].(map[string]interface{})
	items := grnData["items"].([]interface{})
	firstItem := items[0].(map[string]interface{})

	unitCostFinal := firstItem["unit_cost_final"].(string)
	if unitCostFinal != "60" && unitCostFinal != "60.00" && unitCostFinal != "60.0000" {
		t.Errorf("expected unit cost final 60 with landed costs, got %v", unitCostFinal)
	}
}

func Test3WayMatchingAndVendorDisbursements(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	poID := uuid.MustParse("b2000000-0000-0000-0000-000000000001") // Sample seeded PO with unit cost 160.00

	// 1. Create a Vendor Bill with Price Variance (> 1% over negotiated PO cost: $175 vs $160)
	billReq := CreateVendorBillRequest{
		PurchaseOrderID:  &poID,
		VendorID:         uuid.MustParse("c2000000-0000-0000-0000-000000000001"),
		VendorName:       "Highland Fabrics & Apparel Mills",
		BillNumber:       "INV-VEND-9921",
		PaymentTermsDays: 30,
		TotalAmount:      decimal.NewFromFloat(8750.00),
		BilledItems: []VendorBillBilledItem{
			{
				VariantID: uuid.MustParse("f1000000-0000-0000-0000-000000000001"),
				Quantity:  decimal.NewFromInt(50),
				UnitPrice: decimal.NewFromFloat(175.00), // Discrepancy: $175 > $160
			},
		},
	}

	body, _ := json.Marshal(billReq)
	req := httptest.NewRequest(http.MethodPost, "/vendor-bills", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rr.Code, rr.Body.String())
	}

	var billRes map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &billRes)
	billData := billRes["data"].(map[string]interface{})
	billID := billData["id"].(string)

	// Verify 3-way matching flagged the price variance
	if billData["is_flagged"] != true {
		t.Errorf("expected vendor bill to be flagged for price variance, got %v", billData["is_flagged"])
	}

	// 2. Record Partial Disbursement of $4,000
	disbReq := RecordVendorPaymentRequest{
		Amount:        decimal.NewFromFloat(4000.00),
		PaymentMethod: "bank_transfer",
		ReferenceCode: "DISB-WIRE-01",
	}
	disbBody, _ := json.Marshal(disbReq)
	reqDisb := httptest.NewRequest(http.MethodPost, "/vendor-bills/"+billID+"/payments", bytes.NewReader(disbBody))
	rrDisb := httptest.NewRecorder()
	router.ServeHTTP(rrDisb, reqDisb)

	if rrDisb.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rrDisb.Code, rrDisb.Body.String())
	}

	var payRes map[string]interface{}
	_ = json.Unmarshal(rrDisb.Body.Bytes(), &payRes)
	updatedBill := payRes["data"].(map[string]interface{})["bill"].(map[string]interface{})

	if updatedBill["status"] != "partially_paid" {
		t.Errorf("expected partially_paid status, got %v", updatedBill["status"])
	}
	if updatedBill["balance_due"].(string) != "4750" && updatedBill["balance_due"].(string) != "4750.00" {
		t.Errorf("expected balance due 4750, got %v", updatedBill["balance_due"])
	}
}

