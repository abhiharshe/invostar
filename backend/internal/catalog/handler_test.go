package catalog

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/auth"
	"github.com/invostar/invostar/pkg/jwt"
	"github.com/shopspring/decimal"
)

func TestCatalogListAndSearch(t *testing.T) {
	h := NewHandler(nil, nil, mockAuth)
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
	h := NewHandler(nil, nil, mockAuth)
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
	h := NewHandler(nil, nil, mockAuth)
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

func TestCatalogCategoriesBrandsAndUOMs(t *testing.T) {
	h := NewHandler(nil, nil, mockAuth)
	router := h.Routes()

	for _, ep := range []string{"/categories", "/brands", "/uoms"} {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 on %s, got %d: %s", ep, rr.Code, rr.Body.String())
		}
		var res map[string]interface{}
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatalf("failed to parse %s: %v", ep, err)
		}
		items, ok := res["data"].([]interface{})
		if !ok || len(items) == 0 {
			t.Errorf("expected non-empty data list on %s, got %v", ep, res["data"])
		}
	}
}

func TestProductUpdateUOMConversionsAndArchive(t *testing.T) {
	h := NewHandler(nil, nil, mockAuth)
	router := h.Routes()

	// Create product
	createBody, _ := json.Marshal(CreateProductRequest{
		Name:        "Thermal Paper Roll 80mm",
		SKU:         "TPR-80MM",
		BaseUOM:     "pcs",
		RetailPrice: decimal.NewFromFloat(2.50),
		CostPrice:   decimal.NewFromFloat(1.10),
	})
	createReq := httptest.NewRequest(http.MethodPost, "/products", bytes.NewReader(createBody))
	createRr := httptest.NewRecorder()
	router.ServeHTTP(createRr, createReq)
	if createRr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", createRr.Code)
	}
	var createRes struct {
		Data ProductDetail `json:"data"`
	}
	_ = json.Unmarshal(createRr.Body.Bytes(), &createRes)
	pid := createRes.Data.ID.String()

	// Update product
	newRetail := decimal.NewFromFloat(3.00)
	updateBody, _ := json.Marshal(UpdateProductRequest{
		Name:        "Thermal Paper Roll 80mm (BPA Free)",
		RetailPrice: &newRetail,
	})
	upReq := httptest.NewRequest(http.MethodPut, "/products/"+pid, bytes.NewReader(updateBody))
	upRr := httptest.NewRecorder()
	router.ServeHTTP(upRr, upReq)
	if upRr.Code != http.StatusOK {
		t.Fatalf("expected 200 on update, got %d: %s", upRr.Code, upRr.Body.String())
	}

	// Upsert UOM conversion
	packPrice := decimal.NewFromFloat(65.00)
	uomBody, _ := json.Marshal(UpsertProductUOMRequest{
		UOMCode:          "CTN",
		ConversionFactor: decimal.NewFromInt(24),
		CustomPrice:      &packPrice,
		Barcode:          "890999000111",
	})
	uomReq := httptest.NewRequest(http.MethodPost, "/products/"+pid+"/uoms", bytes.NewReader(uomBody))
	uomRr := httptest.NewRecorder()
	router.ServeHTTP(uomRr, uomReq)
	if uomRr.Code != http.StatusOK {
		t.Fatalf("expected 200 on uom upsert, got %d: %s", uomRr.Code, uomRr.Body.String())
	}
	var uomRes struct {
		Data ProductDetail `json:"data"`
	}
	_ = json.Unmarshal(uomRr.Body.Bytes(), &uomRes)
	if len(uomRes.Data.UOMConversions) != 1 || uomRes.Data.UOMConversions[0].UOMCode != "CTN" {
		t.Fatalf("expected CTN conversion attached, got %+v", uomRes.Data.UOMConversions)
	}

	// Delete UOM conversion
	delUomReq := httptest.NewRequest(http.MethodDelete, "/products/"+pid+"/uoms/CTN", nil)
	delUomRr := httptest.NewRecorder()
	router.ServeHTTP(delUomRr, delUomReq)
	if delUomRr.Code != http.StatusOK {
		t.Fatalf("expected 200 on uom delete, got %d", delUomRr.Code)
	}

	// Delete/Archive Product
	delReq := httptest.NewRequest(http.MethodDelete, "/products/"+pid, nil)
	delRr := httptest.NewRecorder()
	router.ServeHTTP(delRr, delReq)
	if delRr.Code != http.StatusOK {
		t.Fatalf("expected 200 on archive, got %d", delRr.Code)
	}
}

func TestCatalogAuthAndRBACGuards(t *testing.T) {
	jwtMgr := jwt.New(jwt.Config{
		Secret:    "test-secret-at-least-32-characters-long!",
		AccessTTL: 15 * time.Minute,
	})
	authH := auth.NewHandler(nil, nil, jwtMgr)
	h := NewHandler(nil, nil, authH.AuthMiddleware)
	router := h.Routes()

	// 1. Unauthenticated fails with 401
	unauthReq := httptest.NewRequest(http.MethodGet, "/products", nil)
	unauthRr := httptest.NewRecorder()
	router.ServeHTTP(unauthRr, unauthReq)
	if unauthRr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated request, got %d", unauthRr.Code)
	}

	// 2. Cashier token can read /products and /barcode/... but gets 403 on POST /products
	cashierTokens, _ := jwtMgr.GenerateTokens(jwt.Claims{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		Email:          "cashier@invostar.local",
		Permissions:    []string{"pos:cart:view", "catalog:product:view"}, // as the system Cashier role
	})

	getReq := httptest.NewRequest(http.MethodGet, "/products", nil)
	getReq.Header.Set("Authorization", "Bearer "+cashierTokens.AccessToken)
	getRr := httptest.NewRecorder()
	router.ServeHTTP(getRr, getReq)
	if getRr.Code != http.StatusOK {
		t.Fatalf("expected 200 for cashier catalog read, got %d", getRr.Code)
	}

	createBody, _ := json.Marshal(CreateProductRequest{Name: "Blocked", SKU: "BLK-1", RetailPrice: decimal.NewFromInt(10)})
	postReq := httptest.NewRequest(http.MethodPost, "/products", bytes.NewReader(createBody))
	postReq.Header.Set("Authorization", "Bearer "+cashierTokens.AccessToken)
	postRr := httptest.NewRecorder()
	router.ServeHTTP(postRr, postReq)
	if postRr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cashier POST /products, got %d", postRr.Code)
	}

	// 3. Manager token with catalog:product:create succeeds with 201
	mgrTokens, _ := jwtMgr.GenerateTokens(jwt.Claims{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		Email:          "manager@invostar.local",
		Permissions:    []string{"catalog:product:create"},
	})
	mgrReq := httptest.NewRequest(http.MethodPost, "/products", bytes.NewReader(createBody))
	mgrReq.Header.Set("Authorization", "Bearer "+mgrTokens.AccessToken)
	mgrRr := httptest.NewRecorder()
	router.ServeHTTP(mgrRr, mgrReq)
	if mgrRr.Code != http.StatusCreated {
		t.Fatalf("expected 201 for manager POST /products, got %d: %s", mgrRr.Code, mgrRr.Body.String())
	}
}

func TestCategoryCRUD(t *testing.T) {
	h := NewHandler(nil, nil, mockAuth)
	router := h.Routes()

	// 1. List initial categories
	listReq := httptest.NewRequest(http.MethodGet, "/categories", nil)
	listRr := httptest.NewRecorder()
	router.ServeHTTP(listRr, listReq)

	if listRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for ListCategories, got %d", listRr.Code)
	}

	var listRes map[string]interface{}
	_ = json.Unmarshal(listRr.Body.Bytes(), &listRes)
	categories := listRes["data"].([]interface{})
	if len(categories) < 3 {
		t.Fatalf("expected at least 3 seeded categories, got %d", len(categories))
	}

	// 2. Create new category
	active := true
	createPayload := CreateCategoryRequest{
		Name:     "Footwear",
		Code:     "CAT-FOOT",
		IsActive: &active,
	}
	createBody, _ := json.Marshal(createPayload)
	createReq := httptest.NewRequest(http.MethodPost, "/categories", bytes.NewReader(createBody))
	createRr := httptest.NewRecorder()
	router.ServeHTTP(createRr, createReq)

	if createRr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for CreateCategory, got %d: %s", createRr.Code, createRr.Body.String())
	}

	var createRes struct {
		Success bool           `json:"success"`
		Data    CategoryDetail `json:"data"`
	}
	_ = json.Unmarshal(createRr.Body.Bytes(), &createRes)
	createdCat := createRes.Data
	if createdCat.Name != "Footwear" || createdCat.Code != "CAT-FOOT" {
		t.Fatalf("unexpected created category: %+v", createdCat)
	}

	// 3. Prevent duplicate category code
	dupReq := httptest.NewRequest(http.MethodPost, "/categories", bytes.NewReader(createBody))
	dupRr := httptest.NewRecorder()
	router.ServeHTTP(dupRr, dupReq)
	if dupRr.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for duplicate category code, got %d", dupRr.Code)
	}

	// 4. Get category by ID
	getReq := httptest.NewRequest(http.MethodGet, "/categories/"+createdCat.ID.String(), nil)
	getRr := httptest.NewRecorder()
	router.ServeHTTP(getRr, getReq)
	if getRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for GetCategory, got %d", getRr.Code)
	}

	// 5. Update category
	updatePayload := UpdateCategoryRequest{
		Name:     "Footwear & Shoes",
		Code:     "CAT-SHOES",
		IsActive: &active,
	}
	updateBody, _ := json.Marshal(updatePayload)
	updateReq := httptest.NewRequest(http.MethodPut, "/categories/"+createdCat.ID.String(), bytes.NewReader(updateBody))
	updateRr := httptest.NewRecorder()
	router.ServeHTTP(updateRr, updateReq)
	if updateRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for UpdateCategory, got %d: %s", updateRr.Code, updateRr.Body.String())
	}

	var updateRes struct {
		Success bool           `json:"success"`
		Data    CategoryDetail `json:"data"`
	}
	_ = json.Unmarshal(updateRr.Body.Bytes(), &updateRes)
	if updateRes.Data.Name != "Footwear & Shoes" || updateRes.Data.Code != "CAT-SHOES" {
		t.Fatalf("unexpected updated category: %+v", updateRes.Data)
	}

	// 6. Delete category
	delReq := httptest.NewRequest(http.MethodDelete, "/categories/"+createdCat.ID.String(), nil)
	delRr := httptest.NewRecorder()
	router.ServeHTTP(delRr, delReq)
	if delRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for DeleteCategory, got %d: %s", delRr.Code, delRr.Body.String())
	}

	// 7. Verify deleted category is 404
	getAgainReq := httptest.NewRequest(http.MethodGet, "/categories/"+createdCat.ID.String(), nil)
	getAgainRr := httptest.NewRecorder()
	router.ServeHTTP(getAgainRr, getAgainReq)
	if getAgainRr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found after deletion, got %d", getAgainRr.Code)
	}

	// 8. Attempt deleting category linked to product (CAT-APP) -> expect 409 Conflict
	apparelID := "c1000000-0000-0000-0000-000000000001"
	delAppReq := httptest.NewRequest(http.MethodDelete, "/categories/"+apparelID, nil)
	delAppRr := httptest.NewRecorder()
	router.ServeHTTP(delAppRr, delAppReq)
	if delAppRr.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for deleting category in use, got %d: %s", delAppRr.Code, delAppRr.Body.String())
	}
}

func TestProductTypeService(t *testing.T) {
	h := NewHandler(nil, nil, mockAuth)
	router := h.Routes()

	// 1. Create a service product
	serviceReq := CreateProductRequest{
		Name:         "Alteration & Hemming Service",
		Description:  "Garment tailoring and alteration",
		ProductType:  "service",
		BaseUOM:      "pcs",
		SKU:          "SRV-ALTER-01",
		RetailPrice:  decimal.NewFromFloat(15.00),
		CostPrice:    decimal.NewFromFloat(5.00),
		InitialStock: decimal.NewFromInt(100), // Should be disregarded for service
	}

	body, _ := json.Marshal(serviceReq)
	req := httptest.NewRequest(http.MethodPost, "/products", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for service product, got %d: %s", rr.Code, rr.Body.String())
	}

	var res struct {
		Success bool          `json:"success"`
		Data    ProductDetail `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	prod := res.Data

	if prod.ProductType != "service" {
		t.Errorf("expected product_type 'service', got '%s'", prod.ProductType)
	}
	if !prod.TotalStock.IsZero() {
		t.Errorf("expected 0 total stock for service product, got %s", prod.TotalStock.String())
	}

	// 2. Update service product
	newType := "standard"
	updateReq := UpdateProductRequest{
		Name:        "Alteration Service (Physical kit)",
		ProductType: &newType,
	}
	upBody, _ := json.Marshal(updateReq)
	upHttpReq := httptest.NewRequest(http.MethodPut, "/products/"+prod.ID.String(), bytes.NewReader(upBody))
	upRr := httptest.NewRecorder()
	router.ServeHTTP(upRr, upHttpReq)

	if upRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for update product, got %d: %s", upRr.Code, upRr.Body.String())
	}

	var upRes struct {
		Success bool          `json:"success"`
		Data    ProductDetail `json:"data"`
	}
	_ = json.Unmarshal(upRr.Body.Bytes(), &upRes)
	if upRes.Data.ProductType != "standard" {
		t.Errorf("expected updated product_type 'standard', got '%s'", upRes.Data.ProductType)
	}
}

func TestBulkImport(t *testing.T) {
	h := NewHandler(nil, nil, mockAuth)
	router := h.Routes()

	// 1. Test Download Template
	reqTpl := httptest.NewRequest(http.MethodGet, "/import/template", nil)
	rrTpl := httptest.NewRecorder()
	router.ServeHTTP(rrTpl, reqTpl)

	if rrTpl.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for template download, got %d", rrTpl.Code)
	}
	if !strings.Contains(rrTpl.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("expected text/csv Content-Type, got %s", rrTpl.Header().Get("Content-Type"))
	}
	if !strings.Contains(rrTpl.Body.String(), "Name,SKU,Barcode") {
		t.Fatalf("expected CSV header row in template, got: %s", rrTpl.Body.String())
	}

	// 2. Test Dry Run with valid CSV
	validCSV := `Name,SKU,Barcode,Category,Brand,ProductType,BaseUOM,RetailPrice,CostPrice,InitialStock,WarehouseCode,Description
Wireless Mouse,WM-IMP-01,999111222001,Electronics,Logitech,standard,PCS,29.99,14.50,15,WH-MAIN,Imported mouse
Battery Replacement,SRV-BAT-01,,Services,,service,HRS,40.00,0.00,0,,Battery replacement service
`
	reqDry := httptest.NewRequest(http.MethodPost, "/import?dry_run=true", strings.NewReader(validCSV))
	reqDry.Header.Set("Content-Type", "text/csv")
	rrDry := httptest.NewRecorder()
	router.ServeHTTP(rrDry, reqDry)

	if rrDry.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for dry run, got %d: %s", rrDry.Code, rrDry.Body.String())
	}

	var resDry struct {
		Success bool          `json:"success"`
		Data    ImportSummary `json:"data"`
	}
	if err := json.Unmarshal(rrDry.Body.Bytes(), &resDry); err != nil {
		t.Fatalf("failed to parse dry run response: %v", err)
	}
	if !resDry.Data.DryRun || resDry.Data.ImportedCount != 2 || resDry.Data.FailedCount != 0 {
		t.Fatalf("unexpected dry run summary: %+v", resDry.Data)
	}

	// 3. Test Actual Import
	reqImp := httptest.NewRequest(http.MethodPost, "/import", strings.NewReader(validCSV))
	reqImp.Header.Set("Content-Type", "text/csv")
	rrImp := httptest.NewRecorder()
	router.ServeHTTP(rrImp, reqImp)

	if rrImp.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for live import, got %d: %s", rrImp.Code, rrImp.Body.String())
	}

	var resImp struct {
		Success bool          `json:"success"`
		Data    ImportSummary `json:"data"`
	}
	if err := json.Unmarshal(rrImp.Body.Bytes(), &resImp); err != nil {
		t.Fatalf("failed to parse import response: %v", err)
	}
	if resImp.Data.ImportedCount != 2 || resImp.Data.FailedCount != 0 {
		t.Fatalf("unexpected import summary: %+v", resImp.Data)
	}

	// Verify barcode lookup for imported product
	bcReq := httptest.NewRequest(http.MethodGet, "/barcode/999111222001", nil)
	bcRr := httptest.NewRecorder()
	router.ServeHTTP(bcRr, bcReq)
	if bcRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for barcode lookup of imported product, got %d", bcRr.Code)
	}

	// 4. Test Import with Validation Errors (empty name, invalid price)
	invalidCSV := `Name,SKU,Barcode,Category,Brand,ProductType,BaseUOM,RetailPrice,CostPrice,InitialStock,WarehouseCode,Description
,BAD-SKU-1,,,,,standard,PCS,20.00,10.00,5,,Missing name
Valid Item,BAD-PRICE-2,,,,,standard,PCS,NotANumber,10.00,5,,Invalid price
`
	reqErr := httptest.NewRequest(http.MethodPost, "/import", strings.NewReader(invalidCSV))
	reqErr.Header.Set("Content-Type", "text/csv")
	rrErr := httptest.NewRecorder()
	router.ServeHTTP(rrErr, reqErr)

	if rrErr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for import with partial errors, got %d: %s", rrErr.Code, rrErr.Body.String())
	}

	var resErr struct {
		Success bool          `json:"success"`
		Data    ImportSummary `json:"data"`
	}
	_ = json.Unmarshal(rrErr.Body.Bytes(), &resErr)
	if resErr.Data.FailedCount != 2 {
		t.Fatalf("expected 2 failed rows, got %d (errors: %+v)", resErr.Data.FailedCount, resErr.Data.Errors)
	}
}

func TestProductGroupsCRUD(t *testing.T) {
	h := NewHandler(nil, nil, mockAuth)
	router := h.Routes()

	// 1. List Product Groups
	listReq := httptest.NewRequest(http.MethodGet, "/groups", nil)
	listRr := httptest.NewRecorder()
	router.ServeHTTP(listRr, listReq)

	if listRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for list groups, got %d: %s", listRr.Code, listRr.Body.String())
	}

	var listRes struct {
		Success bool           `json:"success"`
		Data    []ProductGroup `json:"data"`
	}
	if err := json.Unmarshal(listRr.Body.Bytes(), &listRes); err != nil {
		t.Fatalf("failed to decode groups list: %v", err)
	}
	if len(listRes.Data) == 0 {
		t.Fatalf("expected at least 1 seeded group, got 0")
	}

	seededID := listRes.Data[0].ID

	// 2. Get Single Product Group
	getReq := httptest.NewRequest(http.MethodGet, "/groups/"+seededID.String(), nil)
	getRr := httptest.NewRecorder()
	router.ServeHTTP(getRr, getReq)

	if getRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for get group, got %d: %s", getRr.Code, getRr.Body.String())
	}

	var getRes struct {
		Success bool               `json:"success"`
		Data    ProductGroupDetail `json:"data"`
	}
	if err := json.Unmarshal(getRr.Body.Bytes(), &getRes); err != nil {
		t.Fatalf("failed to decode group detail: %v", err)
	}
	if len(getRes.Data.Items) != 2 {
		t.Fatalf("expected 2 items in seeded group, got %d", len(getRes.Data.Items))
	}

	// 3. Create New Product Group
	compP1 := uuid.New()
	compV1 := uuid.New()
	compP2 := uuid.New()
	compV2 := uuid.New()
	price := decimal.NewFromFloat(49.99)

	createPayload := CreateProductGroupRequest{
		Name:               "Weekend Gamer Special Combo",
		Description:        "Bundle combo of gaming peripherals",
		SKU:                "GRP-GAMER-01",
		GroupType:          "combo",
		PricingType:        "fixed",
		FixedRetailPrice:   &price,
		DiscountPercentage: decimal.NewFromFloat(15.00),
		AutoExplodeInPOS:   true,
		Items: []ProductGroupItemRequest{
			{
				ComponentProductID: compP1,
				ComponentVariantID: compV1,
				Quantity:           decimal.NewFromInt(1),
				UnitCostSharePct:   decimal.NewFromFloat(50.00),
				SortOrder:          0,
			},
			{
				ComponentProductID: compP2,
				ComponentVariantID: compV2,
				Quantity:           decimal.NewFromInt(2),
				UnitCostSharePct:   decimal.NewFromFloat(50.00),
				SortOrder:          1,
			},
		},
	}

	body, _ := json.Marshal(createPayload)
	createReq := httptest.NewRequest(http.MethodPost, "/groups", bytes.NewReader(body))
	createRr := httptest.NewRecorder()
	router.ServeHTTP(createRr, createReq)

	if createRr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for CreateProductGroup, got %d: %s", createRr.Code, createRr.Body.String())
	}

	var createdRes struct {
		Success bool               `json:"success"`
		Data    ProductGroupDetail `json:"data"`
	}
	if err := json.Unmarshal(createRr.Body.Bytes(), &createdRes); err != nil {
		t.Fatalf("failed to parse created group: %v", err)
	}

	createdID := createdRes.Data.ID
	if createdRes.Data.Name != "Weekend Gamer Special Combo" || len(createdRes.Data.Items) != 2 {
		t.Fatalf("unexpected created group: %+v", createdRes.Data)
	}

	// 4. Update Product Group
	updatePayload := UpdateProductGroupRequest{
		Name:               "Weekend Gamer Supreme Combo",
		Description:        "Updated gaming bundle description",
		GroupType:          "bundle",
		PricingType:        "fixed",
		DiscountPercentage: decimal.NewFromFloat(20.00),
		AutoExplodeInPOS:   true,
	}
	upBody, _ := json.Marshal(updatePayload)
	upReq := httptest.NewRequest(http.MethodPut, "/groups/"+createdID.String(), bytes.NewReader(upBody))
	upRr := httptest.NewRecorder()
	router.ServeHTTP(upRr, upReq)

	if upRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for UpdateProductGroup, got %d: %s", upRr.Code, upRr.Body.String())
	}

	var upRes struct {
		Success bool               `json:"success"`
		Data    ProductGroupDetail `json:"data"`
	}
	_ = json.Unmarshal(upRr.Body.Bytes(), &upRes)
	if upRes.Data.Name != "Weekend Gamer Supreme Combo" || upRes.Data.GroupType != "bundle" {
		t.Fatalf("unexpected updated group: %+v", upRes.Data)
	}

	// 5. Delete Product Group
	delReq := httptest.NewRequest(http.MethodDelete, "/groups/"+createdID.String(), nil)
	delRr := httptest.NewRecorder()
	router.ServeHTTP(delRr, delReq)

	if delRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for DeleteProductGroup, got %d: %s", delRr.Code, delRr.Body.String())
	}

	// 6. Verify 404 after deletion
	getDeletedReq := httptest.NewRequest(http.MethodGet, "/groups/"+createdID.String(), nil)
	getDeletedRr := httptest.NewRecorder()
	router.ServeHTTP(getDeletedRr, getDeletedReq)

	if getDeletedRr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found after deletion, got %d", getDeletedRr.Code)
	}
}



