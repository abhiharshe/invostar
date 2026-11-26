package tax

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
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

func TestTaxHandlerMockLifecycle(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	// 1. List Categories
	reqListCat := httptest.NewRequest(http.MethodGet, "/categories", nil)
	rrListCat := httptest.NewRecorder()
	router.ServeHTTP(rrListCat, reqListCat)
	if rrListCat.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rrListCat.Code)
	}

	// 2. Calculate using in-memory mock groups
	calcReq := CalculateRequest{
		Amount:       decimal.NewFromFloat(100.00),
		Mode:         ModeExclusive,
		TaxGroupCode: "INTRA_STATE",
	}
	body, _ := json.Marshal(calcReq)
	reqCalc := httptest.NewRequest(http.MethodPost, "/calculate", bytes.NewReader(body))
	rrCalc := httptest.NewRecorder()
	router.ServeHTTP(rrCalc, reqCalc)

	if rrCalc.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from Calculate, got %d: %s", rrCalc.Code, rrCalc.Body.String())
	}

	var res map[string]interface{}
	_ = json.Unmarshal(rrCalc.Body.Bytes(), &res)
	data := res["data"].(map[string]interface{})
	if data["total_tax"].(string) != "18" && data["total_tax"].(string) != "18.00" {
		t.Errorf("expected total tax 18, got %v", data["total_tax"])
	}
}

func TestTaxPostgresIntegration(t *testing.T) {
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

	var orgID uuid.UUID
	err = pool.QueryRow(ctx, "SELECT id FROM organizations LIMIT 1").Scan(&orgID)
	if err != nil {
		t.Skipf("skipping Postgres integration test: no organizations found: %v", err)
	}

	h := NewHandler(pool)
	router := h.Routes()

	testAuth := authctx.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
	}

	// 1. Create Tax Category in PostgreSQL
	catReq := TaxCategory{
		Name:        "IT Equipment & SaaS Services",
		Code:        "IT_SERVICES_INT",
		Description: "Integration test tax bracket",
		IsActive:    true,
	}
	catBody, _ := json.Marshal(catReq)
	reqCat := httptest.NewRequest(http.MethodPost, "/categories", bytes.NewReader(catBody))
	reqCat = reqCat.WithContext(authctx.WithIdentity(reqCat.Context(), testAuth))
	rrCat := httptest.NewRecorder()
	router.ServeHTTP(rrCat, reqCat)

	if rrCat.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from CreateCategory, got %d: %s", rrCat.Code, rrCat.Body.String())
	}

	var catRes map[string]interface{}
	_ = json.Unmarshal(rrCat.Body.Bytes(), &catRes)
	createdCat := catRes["data"].(map[string]interface{})
	catID := uuid.MustParse(createdCat["id"].(string))

	defer func() {
		// Cleanup created test records
		_, _ = pool.Exec(context.Background(), "DELETE FROM tax_group_items WHERE tax_group_id IN (SELECT id FROM tax_groups WHERE code = 'IT_GROUP_INT')")
		_, _ = pool.Exec(context.Background(), "DELETE FROM tax_groups WHERE code = 'IT_GROUP_INT' AND organization_id = $1", orgID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM tax_rates WHERE code IN ('IT_GST_12', 'IT_SUR_3') AND organization_id = $1", orgID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM tax_categories WHERE id = $1", catID)
	}()

	// 2. Create Tax Rates in PostgreSQL
	rate1Req := TaxRate{
		TaxCategoryID: catID,
		Name:          "IT Base GST (12%)",
		Code:          "IT_GST_12",
		Rate:          decimal.NewFromFloat(12.0),
		IsCompound:    false,
	}
	r1Body, _ := json.Marshal(rate1Req)
	reqR1 := httptest.NewRequest(http.MethodPost, "/rates", bytes.NewReader(r1Body))
	reqR1 = reqR1.WithContext(authctx.WithIdentity(reqR1.Context(), testAuth))
	rrR1 := httptest.NewRecorder()
	router.ServeHTTP(rrR1, reqR1)

	if rrR1.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from CreateRate 1, got %d: %s", rrR1.Code, rrR1.Body.String())
	}

	var r1Res map[string]interface{}
	_ = json.Unmarshal(rrR1.Body.Bytes(), &r1Res)
	r1ID := uuid.MustParse(r1Res["data"].(map[string]interface{})["id"].(string))

	rate2Req := TaxRate{
		TaxCategoryID:    catID,
		Name:             "IT Surcharge (3% Compound)",
		Code:             "IT_SUR_3",
		Rate:             decimal.NewFromFloat(3.0),
		IsCompound:       true,
		CompoundPriority: 1,
	}
	r2Body, _ := json.Marshal(rate2Req)
	reqR2 := httptest.NewRequest(http.MethodPost, "/rates", bytes.NewReader(r2Body))
	reqR2 = reqR2.WithContext(authctx.WithIdentity(reqR2.Context(), testAuth))
	rrR2 := httptest.NewRecorder()
	router.ServeHTTP(rrR2, reqR2)

	if rrR2.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from CreateRate 2, got %d: %s", rrR2.Code, rrR2.Body.String())
	}

	var r2Res map[string]interface{}
	_ = json.Unmarshal(rrR2.Body.Bytes(), &r2Res)
	r2ID := uuid.MustParse(r2Res["data"].(map[string]interface{})["id"].(string))

	// 3. Create Tax Group linking both rates in PostgreSQL
	groupReq := TaxGroup{
		Name:               "IT Services Composite Tax",
		Code:               "IT_GROUP_INT",
		IsInclusiveDefault: false,
		Rates: []TaxGroupItem{
			{TaxRateID: r1ID, SequenceOrder: 1},
			{TaxRateID: r2ID, SequenceOrder: 2},
		},
	}
	grpBody, _ := json.Marshal(groupReq)
	reqGrp := httptest.NewRequest(http.MethodPost, "/groups", bytes.NewReader(grpBody))
	reqGrp = reqGrp.WithContext(authctx.WithIdentity(reqGrp.Context(), testAuth))
	rrGrp := httptest.NewRecorder()
	router.ServeHTTP(rrGrp, reqGrp)

	if rrGrp.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from CreateGroup, got %d: %s", rrGrp.Code, rrGrp.Body.String())
	}

	// 4. Verify Lists
	for _, path := range []string{"/categories", "/rates", "/groups"} {
		reqList := httptest.NewRequest(http.MethodGet, path, nil)
		reqList = reqList.WithContext(authctx.WithIdentity(reqList.Context(), testAuth))
		rrList := httptest.NewRecorder()
		router.ServeHTTP(rrList, reqList)
		if rrList.Code != http.StatusOK {
			t.Errorf("expected 200 OK from %s, got %d", path, rrList.Code)
		}
	}

	// 5. Calculate taxes using PostgreSQL-persisted tax group
	// Base amount: 1000. Rate 1 (12%): 120. Compound base: 1120. Rate 2 (3% of 1120): 33.60. Total tax: 153.60. Total: 1153.60
	calcReq := CalculateRequest{
		Amount:       decimal.NewFromFloat(1000.00),
		Mode:         ModeExclusive,
		TaxGroupCode: "IT_GROUP_INT",
	}
	calcBody, _ := json.Marshal(calcReq)
	reqCalc := httptest.NewRequest(http.MethodPost, "/calculate", bytes.NewReader(calcBody))
	reqCalc = reqCalc.WithContext(authctx.WithIdentity(reqCalc.Context(), testAuth))
	rrCalc := httptest.NewRecorder()
	router.ServeHTTP(rrCalc, reqCalc)

	if rrCalc.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from Calculate, got %d: %s", rrCalc.Code, rrCalc.Body.String())
	}

	var calcRes map[string]interface{}
	_ = json.Unmarshal(rrCalc.Body.Bytes(), &calcRes)
	calcData := calcRes["data"].(map[string]interface{})
	totalTax := calcData["total_tax"].(string)
	if totalTax != "153.6" && totalTax != "153.60" {
		t.Errorf("expected total tax 153.60 from compound DB calculation, got %v", totalTax)
	}
}
