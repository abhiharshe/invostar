package catalog

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"
)

func TestCatalogListAndSearch(t *testing.T) {
	h := NewHandler(nil, nil)
	router := h.Routes()

	// 1. List all products
	req := httptest.NewRequest(http.MethodGet, "/products", nil)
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
		t.Errorf("expected at least 2 seeded products, got %d", len(data))
	}

	// 2. Search products by keyword
	searchReq := httptest.NewRequest(http.MethodGet, "/products?q=Coffee", nil)
	searchRr := httptest.NewRecorder()
	router.ServeHTTP(searchRr, searchReq)

	var searchRes map[string]interface{}
	_ = json.Unmarshal(searchRr.Body.Bytes(), &searchRes)
	searchData := searchRes["data"].([]interface{})
	if len(searchData) != 1 {
		t.Errorf("expected exactly 1 match for 'Coffee', got %d", len(searchData))
	}
}

func TestCreateProduct(t *testing.T) {
	h := NewHandler(nil, nil)
	router := h.Routes()

	payload := CreateProductRequest{
		Name:           "Men's Slim Fit Jeans",
		Description:    "Stretch denim casual jeans",
		BaseUOM:        "pcs",
		SKU:            "JEANS-SLIM-32",
		RetailPrice:    decimal.NewFromFloat(49.99),
		WholesalePrice: decimal.NewFromFloat(32.00),
		CostPrice:      decimal.NewFromFloat(18.50),
		InitialStock:   decimal.NewFromInt(80),
		Barcodes:       []string{"890305007788"},
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/products", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created, got %d: %s", rr.Code, rr.Body.String())
	}

	var created ProductDetail
	var res map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	createdBytes, _ := json.Marshal(res["data"])
	_ = json.Unmarshal(createdBytes, &created)

	if created.Name != payload.Name {
		t.Errorf("expected product name %s, got %s", payload.Name, created.Name)
	}

	// Verify the newly created barcode can now be scanned
	scanReq := httptest.NewRequest(http.MethodGet, "/barcode/890305007788", nil)
	scanRr := httptest.NewRecorder()
	router.ServeHTTP(scanRr, scanReq)

	if scanRr.Code != http.StatusOK {
		t.Fatalf("expected scanned barcode to resolve, got %d: %s", scanRr.Code, scanRr.Body.String())
	}
}

func TestLookupBarcode(t *testing.T) {
	h := NewHandler(nil, nil)
	router := h.Routes()

	// Case 1: Primary Barcode Scan (Individual T-Shirt)
	req1 := httptest.NewRequest(http.MethodGet, "/barcode/890103001245", nil)
	rr1 := httptest.NewRecorder()
	router.ServeHTTP(rr1, req1)

	if rr1.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr1.Code)
	}

	var res1 map[string]interface{}
	_ = json.Unmarshal(rr1.Body.Bytes(), &res1)
	item1 := res1["data"].(map[string]interface{})
	if item1["sku"] != "TSHIRT-BLK-M" {
		t.Errorf("expected SKU TSHIRT-BLK-M, got %v", item1["sku"])
	}
	if item1["transaction_uom"] != "pcs" {
		t.Errorf("expected transaction UOM pcs, got %v", item1["transaction_uom"])
	}

	// Case 2: Packaging UOM Barcode Scan (Box of 12 T-Shirts)
	req2 := httptest.NewRequest(http.MethodGet, "/barcode/890103009999", nil)
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, req2)

	if rr2.Code != http.StatusOK {
		t.Fatalf("expected status 200 for packaging barcode, got %d", rr2.Code)
	}

	var res2 map[string]interface{}
	_ = json.Unmarshal(rr2.Body.Bytes(), &res2)
	item2 := res2["data"].(map[string]interface{})
	if item2["transaction_uom"] != "bx" {
		t.Errorf("expected transaction UOM bx, got %v", item2["transaction_uom"])
	}
	if item2["conversion_factor"].(string) != "12" {
		t.Errorf("expected conversion factor 12, got %v", item2["conversion_factor"])
	}

	// Case 3: Non-existent Barcode
	req3 := httptest.NewRequest(http.MethodGet, "/barcode/UNKNOWN-BARCODE-999", nil)
	rr3 := httptest.NewRecorder()
	router.ServeHTTP(rr3, req3)

	if rr3.Code != http.StatusNotFound {
		t.Errorf("expected 404 for unknown barcode, got %d", rr3.Code)
	}
}

