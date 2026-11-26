package billing

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"os"
	"context"
)

func TestCreateInvoiceAndPaymentLifecycle(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	// 1. Create a Commercial Tax Invoice
	reqBody := CreateInvoiceRequest{
		BranchID:         uuid.MustParse("b1000000-0000-0000-0000-000000000001"),
		WarehouseID:      uuid.MustParse("a1000000-0000-0000-0000-000000000001"),
		CustomerID:       uuid.MustParse("c1000000-0000-0000-0000-000000000001"),
		CustomerName:     "Pacific Rim Wholesalers Ltd",
		CustomerTaxID:    "TAX-992144",
		PaymentTermsDays: 30,
		Notes:            "Commercial supply contract #9901",
		Items: []CreateInvoiceLineItem{
			{
				VariantID:           uuid.MustParse("f1000000-0000-0000-0000-000000000001"),
				SKU:                 "AP-TEE-BLK-XL",
				ProductName:         "Classic Crewneck Tee - XL (Wholesale Box)",
				UOMID:               uuid.MustParse("d1000000-0000-0000-0000-000000000003"),
				UOMCode:             "BOX",
				UOMConversionFactor: decimal.NewFromInt(12),
				Quantity:            decimal.NewFromInt(10),
				UnitPrice:           decimal.NewFromFloat(200.00),
				DiscountAmount:      decimal.NewFromFloat(100.00),
				TaxRatePercent:      decimal.NewFromInt(10), // 10% VAT
			},
		},
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/invoices", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created, got %d: %s", rr.Code, rr.Body.String())
	}

	var createdRes map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &createdRes)
	invData := createdRes["data"].(map[string]interface{})
	invoiceID := invData["id"].(string)

	// Subtotal: 10 * 200 - 100 = 1900. Tax: 190. Total: 2090.
	if invData["total_amount"].(string) != "2090" && invData["total_amount"].(string) != "2090.00" {
		t.Errorf("expected total 2090, got %v", invData["total_amount"])
	}

	// 2. Record Partial Payment of $1,000
	pay1Body, _ := json.Marshal(RecordPaymentRequest{
		Amount:        decimal.NewFromFloat(1000.00),
		PaymentMethod: "bank_transfer",
		ReferenceCode: "WIRE-001",
	})
	reqPay1 := httptest.NewRequest(http.MethodPost, "/invoices/"+invoiceID+"/payments", bytes.NewReader(pay1Body))
	rrPay1 := httptest.NewRecorder()
	router.ServeHTTP(rrPay1, reqPay1)

	if rrPay1.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rrPay1.Code, rrPay1.Body.String())
	}

	var payRes map[string]interface{}
	_ = json.Unmarshal(rrPay1.Body.Bytes(), &payRes)
	payData := payRes["data"].(map[string]interface{})
	invAfterPay1 := payData["invoice"].(map[string]interface{})

	if invAfterPay1["status"] != "partially_paid" {
		t.Errorf("expected status partially_paid, got %v", invAfterPay1["status"])
	}
	if invAfterPay1["balance_due"].(string) != "1090" && invAfterPay1["balance_due"].(string) != "1090.00" {
		t.Errorf("expected balance due 1090, got %v", invAfterPay1["balance_due"])
	}

	// 3. Test Overpayment Protection (attempting $2,000 against $1,090 balance)
	overpayBody, _ := json.Marshal(RecordPaymentRequest{
		Amount:        decimal.NewFromFloat(2000.00),
		PaymentMethod: "bank_transfer",
	})
	reqOverpay := httptest.NewRequest(http.MethodPost, "/invoices/"+invoiceID+"/payments", bytes.NewReader(overpayBody))
	rrOverpay := httptest.NewRecorder()
	router.ServeHTTP(rrOverpay, reqOverpay)

	if rrOverpay.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 Bad Request on overpayment, got %d", rrOverpay.Code)
	}

	// 4. Record Final Settlement of remaining $1,090
	pay2Body, _ := json.Marshal(RecordPaymentRequest{
		Amount:        decimal.NewFromFloat(1090.00),
		PaymentMethod: "cheque",
		ReferenceCode: "CHQ-8821",
	})
	reqPay2 := httptest.NewRequest(http.MethodPost, "/invoices/"+invoiceID+"/payments", bytes.NewReader(pay2Body))
	rrPay2 := httptest.NewRecorder()
	router.ServeHTTP(rrPay2, reqPay2)

	if rrPay2.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rrPay2.Code, rrPay2.Body.String())
	}

	var finalPayRes map[string]interface{}
	_ = json.Unmarshal(rrPay2.Body.Bytes(), &finalPayRes)
	invFinal := finalPayRes["data"].(map[string]interface{})["invoice"].(map[string]interface{})

	if invFinal["status"] != "paid" {
		t.Errorf("expected status paid, got %v", invFinal["status"])
	}
	if invFinal["balance_due"].(string) != "0" && invFinal["balance_due"].(string) != "0.00" {
		t.Errorf("expected balance due 0, got %v", invFinal["balance_due"])
	}
}

func TestQuotationCreationAndConversion(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	// 1. Create a Quotation
	qt := Quotation{
		BranchID:        uuid.MustParse("b1000000-0000-0000-0000-000000000001"),
		CustomerID:      uuid.MustParse("c1000000-0000-0000-0000-000000000001"),
		CustomerName:    "Alpha Global Retail",
		ValidUntil:      time.Now().AddDate(0, 0, 15),
		SubtotalAmount:  decimal.NewFromFloat(1000.00),
		DiscountAmount:  decimal.Zero,
		TaxAmount:       decimal.NewFromFloat(100.00),
		TotalAmount:     decimal.NewFromFloat(1100.00),
		Notes:           "15-day quote",
		Items: []QuotationItem{
			{
				VariantID:           uuid.MustParse("f1000000-0000-0000-0000-000000000001"),
				SKU:                 "SKU-01",
				ProductName:         "Sample Product",
				UOMID:               uuid.MustParse("d1000000-0000-0000-0000-000000000001"),
				UOMCode:             "PCS",
				UOMConversionFactor: decimal.NewFromInt(1),
				Quantity:            decimal.NewFromInt(10),
				UnitPrice:           decimal.NewFromFloat(100.00),
				DiscountAmount:      decimal.Zero,
				TaxAmount:           decimal.NewFromFloat(100.00),
				LineTotal:           decimal.NewFromFloat(1100.00),
			},
		},
	}

	body, _ := json.Marshal(qt)
	req := httptest.NewRequest(http.MethodPost, "/quotations", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created, got %d", rr.Code)
	}

	var res map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	qtID := res["data"].(map[string]interface{})["id"].(string)

	// 2. Convert Quotation to Invoice
	reqConvert := httptest.NewRequest(http.MethodPost, "/quotations/"+qtID+"/convert", nil)
	rrConvert := httptest.NewRecorder()
	router.ServeHTTP(rrConvert, reqConvert)

	if rrConvert.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created on conversion, got %d: %s", rrConvert.Code, rrConvert.Body.String())
	}

	var invRes map[string]interface{}
	_ = json.Unmarshal(rrConvert.Body.Bytes(), &invRes)
	invData := invRes["data"].(map[string]interface{})

	if invData["status"] != "issued" {
		t.Errorf("expected converted invoice status issued, got %v", invData["status"])
	}
	if invData["total_amount"].(string) != "1100" && invData["total_amount"].(string) != "1100.00" {
		t.Errorf("expected total amount 1100, got %v", invData["total_amount"])
	}
}

func TestBillingPostgresIntegration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://ninethree:@localhost:5432/db_invostar?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Skipf("skipping Postgres integration test: pool error: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("skipping Postgres integration test: ping failed: %v", err)
	}

	// Fetch valid seeded references
	var orgID, branchID, customerID, warehouseID, variantID, uomID uuid.UUID
	err = pool.QueryRow(ctx, "SELECT id FROM organizations LIMIT 1").Scan(&orgID)
	if err != nil {
		t.Skipf("skipping Postgres integration test: no organizations found: %v", err)
	}
	_ = pool.QueryRow(ctx, "SELECT id FROM branches WHERE organization_id = $1 LIMIT 1", orgID).Scan(&branchID)
	_ = pool.QueryRow(ctx, "SELECT id FROM customers WHERE organization_id = $1 LIMIT 1", orgID).Scan(&customerID)
	_ = pool.QueryRow(ctx, "SELECT id FROM warehouses WHERE organization_id = $1 LIMIT 1", orgID).Scan(&warehouseID)
	_ = pool.QueryRow(ctx, "SELECT id FROM product_variants LIMIT 1").Scan(&variantID)
	_ = pool.QueryRow(ctx, "SELECT id FROM uoms LIMIT 1").Scan(&uomID)

	if branchID == uuid.Nil || customerID == uuid.Nil || variantID == uuid.Nil || uomID == uuid.Nil {
		t.Skip("skipping Postgres integration test: missing required foreign key entities")
	}

	h := NewHandler(pool)
	router := h.Routes()

	// 1. Create Invoice in PostgreSQL
	invReq := CreateInvoiceRequest{
		BranchID:         branchID,
		WarehouseID:      warehouseID,
		CustomerID:       customerID,
		PaymentTermsDays: 15,
		Notes:            "Postgres Integration Test Invoice",
		Items: []CreateInvoiceLineItem{
			{
				VariantID:           variantID,
				SKU:                 "COF-ARA-500",
				ProductName:         "Arabica Coffee Beans",
				UOMID:               uomID,
				UOMCode:             "PCS",
				UOMConversionFactor: decimal.NewFromInt(1),
				Quantity:            decimal.NewFromInt(5),
				UnitPrice:           decimal.NewFromFloat(50.00),
				DiscountAmount:      decimal.Zero,
				TaxRatePercent:      decimal.NewFromInt(5),
			},
		},
	}

	body, _ := json.Marshal(invReq)
	req := httptest.NewRequest(http.MethodPost, "/invoices", bytes.NewReader(body))
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
	}))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created from Postgres, got %d: %s", rr.Code, rr.Body.String())
	}

	var res map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	createdInv := res["data"].(map[string]interface{})
	invoiceID := createdInv["id"].(string)

	defer func() {
		// Cleanup created test records
		_, _ = pool.Exec(context.Background(), "DELETE FROM credit_note_items WHERE credit_note_id IN (SELECT id FROM credit_notes WHERE invoice_id = $1)", invoiceID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM credit_notes WHERE invoice_id = $1", invoiceID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM invoice_payments WHERE invoice_id = $1", invoiceID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM invoice_items WHERE invoice_id = $1", invoiceID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM invoices WHERE id = $1", invoiceID)
	}()

	// Subtotal: 5 * 50 = 250. Tax: 5% of 250 = 12.50. Total: 262.50
	if total, ok := createdInv["total_amount"].(string); !ok || (total != "262.5" && total != "262.50") {
		t.Errorf("expected total 262.50, got %v", createdInv["total_amount"])
	}

	// 2. Fetch Invoice from PostgreSQL via GetInvoice
	reqGet := httptest.NewRequest(http.MethodGet, "/invoices/"+invoiceID, nil)
	reqGet = reqGet.WithContext(authctx.WithIdentity(reqGet.Context(), authctx.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
	}))
	rrGet := httptest.NewRecorder()
	router.ServeHTTP(rrGet, reqGet)

	if rrGet.Code != http.StatusOK {
		t.Fatalf("expected status 200 from GetInvoice, got %d: %s", rrGet.Code, rrGet.Body.String())
	}

	// 3. Record Partial Payment in PostgreSQL
	payReq := RecordPaymentRequest{
		Amount:        decimal.NewFromFloat(100.00),
		PaymentMethod: "cash",
		ReferenceCode: "CASH-INT-01",
	}
	payBody, _ := json.Marshal(payReq)
	reqPay := httptest.NewRequest(http.MethodPost, "/invoices/"+invoiceID+"/payments", bytes.NewReader(payBody))
	reqPay = reqPay.WithContext(authctx.WithIdentity(reqPay.Context(), authctx.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
	}))
	rrPay := httptest.NewRecorder()
	router.ServeHTTP(rrPay, reqPay)

	if rrPay.Code != http.StatusOK {
		t.Fatalf("expected status 200 from RecordPayment, got %d: %s", rrPay.Code, rrPay.Body.String())
	}

	// Verify database record updated directly
	var dbStatus string
	var dbPaid, dbBalance decimal.Decimal
	err = pool.QueryRow(context.Background(), "SELECT status, paid_amount, balance_due FROM invoices WHERE id = $1", invoiceID).Scan(&dbStatus, &dbPaid, &dbBalance)
	if err != nil {
		t.Fatalf("failed to query invoice from DB: %v", err)
	}
	if dbStatus != "partially_paid" {
		t.Errorf("expected dbStatus partially_paid, got %s", dbStatus)
	}
	if !dbPaid.Equal(decimal.NewFromFloat(100.00)) {
		t.Errorf("expected dbPaid 100.00, got %s", dbPaid.String())
	}
	if !dbBalance.Equal(decimal.NewFromFloat(162.50)) {
		t.Errorf("expected dbBalance 162.50, got %s", dbBalance.String())
	}

	// 4. List Invoices with tenant boundary
	reqList := httptest.NewRequest(http.MethodGet, "/invoices", nil)
	reqList = reqList.WithContext(authctx.WithIdentity(reqList.Context(), authctx.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
	}))
	rrList := httptest.NewRecorder()
	router.ServeHTTP(rrList, reqList)

	if rrList.Code != http.StatusOK {
		t.Fatalf("expected status 200 from ListInvoices, got %d: %s", rrList.Code, rrList.Body.String())
	}

	// 5. Create Credit Note against invoice in PostgreSQL
	invUUID := uuid.MustParse(invoiceID)
	cnReq := CreateCreditNoteRequest{
		InvoiceID: invUUID,
		Reason:    "Integration test damage return",
		Items: []CreateCreditLineItem{
			{
				VariantID:       variantID,
				Quantity:        decimal.NewFromInt(1),
				UnitPrice:       decimal.NewFromFloat(50.00),
				TaxAmount:       decimal.NewFromFloat(2.50),
				InventoryAction: "restock",
			},
		},
	}
	cnBody, _ := json.Marshal(cnReq)
	reqCN := httptest.NewRequest(http.MethodPost, "/invoices/"+invoiceID+"/credit-notes", bytes.NewReader(cnBody))
	reqCN = reqCN.WithContext(authctx.WithIdentity(reqCN.Context(), authctx.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
	}))
	rrCN := httptest.NewRecorder()
	router.ServeHTTP(rrCN, reqCN)

	if rrCN.Code != http.StatusCreated {
		t.Fatalf("expected status 201 from CreateCreditNote, got %d: %s", rrCN.Code, rrCN.Body.String())
	}
}
