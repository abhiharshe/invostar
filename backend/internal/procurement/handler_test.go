package procurement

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
	"github.com/shopspring/decimal"
)

func TestPOLandedCostAndGRNIntake(t *testing.T) {
	h := NewHandler(nil, mockAuth)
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
	h := NewHandler(nil, mockAuth)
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

func TestProcurementPostgresIntegration(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	orgID, warehouseID, userID := org.ID, org.WarehouseID, org.UserID
	vendorID := org.NewVendor(t)
	variantID, uomID := org.NewVariant(t, "COF-ARA-500")

	h := NewHandler(pool)
	router := h.Routes()

	testAuth := authctx.Identity{IsSuperadmin: true,
		OrganizationID: orgID,
		UserID:         userID,
	}

	// 1. Create Purchase Order in PostgreSQL
	poReq := CreatePORequest{
		VendorID:             vendorID,
		VendorName:           "RoastMasters Coffee Import Co",
		WarehouseID:          warehouseID,
		ExpectedDeliveryDays: 14,
		Items: []CreatePOLineItem{
			{
				VariantID:           variantID,
				SKU:                 "COF-ARA-500",
				ProductName:         "Arabica Coffee Beans",
				UOMID:               uomID,
				UOMCode:             "PCS",
				UOMConversionFactor: decimal.NewFromInt(1),
				QuantityOrdered:     decimal.NewFromInt(20),
				UnitCost:            decimal.NewFromFloat(50.00),
			},
		},
	}

	poBody, _ := json.Marshal(poReq)
	reqPO := httptest.NewRequest(http.MethodPost, "/purchase-orders", bytes.NewReader(poBody))
	reqPO = reqPO.WithContext(authctx.WithIdentity(reqPO.Context(), testAuth))
	rrPO := httptest.NewRecorder()
	router.ServeHTTP(rrPO, reqPO)

	if rrPO.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from CreatePurchaseOrder, got %d: %s", rrPO.Code, rrPO.Body.String())
	}

	var poRes map[string]interface{}
	_ = json.Unmarshal(rrPO.Body.Bytes(), &poRes)
	poData := poRes["data"].(map[string]interface{})
	poID := poData["id"].(string)

	defer func() {
		// Cleanup created test records
		_, _ = pool.Exec(context.Background(), "DELETE FROM debit_note_items WHERE debit_note_id IN (SELECT id FROM debit_notes WHERE organization_id = $1)", orgID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM debit_notes WHERE organization_id = $1", orgID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM vendor_bill_payments WHERE organization_id = $1", orgID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM vendor_bills WHERE organization_id = $1", orgID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM grn_items WHERE grn_id IN (SELECT id FROM goods_received_notes WHERE purchase_order_id = $1)", poID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM goods_received_notes WHERE purchase_order_id = $1", poID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM purchase_order_items WHERE purchase_order_id = $1", poID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM purchase_orders WHERE id = $1", poID)
	}()

	// 2. Fetch Purchase Order via GetPurchaseOrder
	reqGetPO := httptest.NewRequest(http.MethodGet, "/purchase-orders/"+poID, nil)
	reqGetPO = reqGetPO.WithContext(authctx.WithIdentity(reqGetPO.Context(), testAuth))
	rrGetPO := httptest.NewRecorder()
	router.ServeHTTP(rrGetPO, reqGetPO)

	if rrGetPO.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from GetPurchaseOrder, got %d: %s", rrGetPO.Code, rrGetPO.Body.String())
	}

	// 3. Receive GRN with Landed Cost ($100 freight, $100 customs = $200 total on 20 units -> $10/unit landed cost, so $50 + $10 = $60 final unit cost)
	grnReq := ReceiveGRNRequest{
		LandedCostFreight: decimal.NewFromFloat(100.00),
		LandedCostCustoms: decimal.NewFromFloat(100.00),
		Items: []ReceiveGRNLineItem{
			{
				VariantID:        variantID,
				QuantityReceived: decimal.NewFromInt(20),
				BatchNumber:      "BATCH-INT-01",
			},
		},
	}
	grnBody, _ := json.Marshal(grnReq)
	reqGRN := httptest.NewRequest(http.MethodPost, "/purchase-orders/"+poID+"/grn", bytes.NewReader(grnBody))
	reqGRN = reqGRN.WithContext(authctx.WithIdentity(reqGRN.Context(), testAuth))
	rrGRN := httptest.NewRecorder()
	router.ServeHTTP(rrGRN, reqGRN)

	if rrGRN.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from ReceiveGRN, got %d: %s", rrGRN.Code, rrGRN.Body.String())
	}

	var grnRes map[string]interface{}
	_ = json.Unmarshal(rrGRN.Body.Bytes(), &grnRes)
	grnData := grnRes["data"].(map[string]interface{})
	grnItems := grnData["items"].([]interface{})
	firstItem := grnItems[0].(map[string]interface{})
	finalCost := firstItem["unit_cost_final"].(string)
	if finalCost != "60" && finalCost != "60.00" && finalCost != "60.0000" {
		t.Errorf("expected unit cost final 60.00 with landed costs, got %v", finalCost)
	}

	// Verify purchase order status updated to 'received' in PostgreSQL
	var poStatus string
	_ = pool.QueryRow(context.Background(), "SELECT status FROM purchase_orders WHERE id = $1", poID).Scan(&poStatus)
	if poStatus != "received" {
		t.Errorf("expected PO status received, got %s", poStatus)
	}

	// 4. Create Vendor Bill with 3-way matching in PostgreSQL
	poUUID := uuid.MustParse(poID)
	billReq := CreateVendorBillRequest{
		PurchaseOrderID:  &poUUID,
		VendorID:         vendorID,
		VendorName:       "RoastMasters Coffee Import Co",
		BillNumber:       "BILL-INT-001",
		PaymentTermsDays: 30,
		TotalAmount:      decimal.NewFromFloat(1100.00),
		BilledItems: []VendorBillBilledItem{
			{
				VariantID: variantID,
				Quantity:  decimal.NewFromInt(20),
				UnitPrice: decimal.NewFromFloat(50.00),
			},
		},
	}
	billBody, _ := json.Marshal(billReq)
	reqBill := httptest.NewRequest(http.MethodPost, "/vendor-bills", bytes.NewReader(billBody))
	reqBill = reqBill.WithContext(authctx.WithIdentity(reqBill.Context(), testAuth))
	rrBill := httptest.NewRecorder()
	router.ServeHTTP(rrBill, reqBill)

	if rrBill.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from CreateVendorBill, got %d: %s", rrBill.Code, rrBill.Body.String())
	}

	var billRes map[string]interface{}
	_ = json.Unmarshal(rrBill.Body.Bytes(), &billRes)
	createdBill := billRes["data"].(map[string]interface{})
	billID := createdBill["id"].(string)

	// 5. Record Disbursement Payment in PostgreSQL
	payReq := RecordVendorPaymentRequest{
		Amount:        decimal.NewFromFloat(500.00),
		PaymentMethod: "bank_transfer",
		ReferenceCode: "WIRE-INT-99",
		Notes:         "Integration partial payment",
	}
	payBody, _ := json.Marshal(payReq)
	reqPay := httptest.NewRequest(http.MethodPost, "/vendor-bills/"+billID+"/payments", bytes.NewReader(payBody))
	reqPay = reqPay.WithContext(authctx.WithIdentity(reqPay.Context(), testAuth))
	rrPay := httptest.NewRecorder()
	router.ServeHTTP(rrPay, reqPay)

	if rrPay.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from RecordVendorPayment, got %d: %s", rrPay.Code, rrPay.Body.String())
	}

	// Verify database record updated directly
	var dbStatus string
	var dbPaid decimal.Decimal
	_ = pool.QueryRow(context.Background(), "SELECT status, paid_amount FROM vendor_bills WHERE id = $1", billID).Scan(&dbStatus, &dbPaid)
	if dbStatus != "partially_paid" {
		t.Errorf("expected bill status partially_paid, got %s", dbStatus)
	}
	if !dbPaid.Equal(decimal.NewFromFloat(500.00)) {
		t.Errorf("expected paid_amount 500, got %s", dbPaid.String())
	}

	// 6. Create Debit Note in PostgreSQL
	dnReq := CreateDebitNoteRequest{
		TotalAmount:    decimal.NewFromFloat(100.00),
		Reason:         "Packaging damage return",
		AllocateToBill: true,
	}
	dnBody, _ := json.Marshal(dnReq)
	reqDN := httptest.NewRequest(http.MethodPost, "/vendor-bills/"+billID+"/debit-notes", bytes.NewReader(dnBody))
	reqDN = reqDN.WithContext(authctx.WithIdentity(reqDN.Context(), testAuth))
	rrDN := httptest.NewRecorder()
	router.ServeHTTP(rrDN, reqDN)

	if rrDN.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from CreateDebitNote, got %d: %s", rrDN.Code, rrDN.Body.String())
	}

	// Verify balanced journals for GRN (1200 Dr 1300 / Cr 2010), Payment (500 Dr 2010 / Cr 1020), Debit Note (100 Dr 2010 / Cr 1300).
	checkJournal := func(refType, drAcct, crAcct string, want decimal.Decimal) {
		t.Helper()
		var dr, cr decimal.Decimal
		err := pool.QueryRow(context.Background(), `
			SELECT
				COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $2), 0),
				COALESCE(SUM(jl.credit) FILTER (WHERE a.account_number = $3), 0)
			FROM journal_entries je
			JOIN journal_lines jl ON jl.journal_entry_id = je.id
			JOIN accounts a ON a.id = jl.account_id
			WHERE je.organization_id = $1 AND je.reference_type = $4`,
			orgID, drAcct, crAcct, refType).Scan(&dr, &cr)
		if err != nil {
			t.Fatalf("querying %s journal: %v", refType, err)
		}
		if !dr.Equal(want) || !cr.Equal(want) {
			t.Fatalf("%s journal: want Dr %s=%s / Cr %s=%s, got %s / %s", refType, drAcct, want, crAcct, want, dr, cr)
		}
	}
	checkJournal("grn", accounting.AcctInventory, accounting.AcctPayable, decimal.NewFromInt(1200))
	checkJournal("vendor_bill_payment", accounting.AcctPayable, accounting.AcctBank, decimal.NewFromInt(500))
	checkJournal("debit_note", accounting.AcctPayable, accounting.AcctInventory, decimal.NewFromInt(100))

	// 7. Verify Lists with tenant boundaries
	for _, path := range []string{"/purchase-orders", "/grns", "/vendor-bills", "/debit-notes"} {
		reqList := httptest.NewRequest(http.MethodGet, path, nil)
		reqList = reqList.WithContext(authctx.WithIdentity(reqList.Context(), testAuth))
		rrList := httptest.NewRecorder()
		router.ServeHTTP(rrList, reqList)
		if rrList.Code != http.StatusOK {
			t.Errorf("expected 200 OK from %s, got %d", path, rrList.Code)
		}
	}
}
