package promotions

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestEvaluatePercentageDiscount(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	variantID := uuid.New().String()
	cartReq := ValidateCartPromotionsRequest{
		CouponCode: "WELCOME10",
		Items: []CartItemInput{
			{
				VariantID: variantID,
				Name:      "Premium Cotton Hoodie",
				Quantity:  decimal.NewFromInt(2),
				UnitPrice: decimal.NewFromFloat(50.00),
				LineTotal: decimal.NewFromFloat(100.00),
			},
		},
		Subtotal: decimal.NewFromFloat(100.00),
	}

	body, _ := json.Marshal(cartReq)
	req := httptest.NewRequest(http.MethodPost, "/evaluate", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rr.Code, rr.Body.String())
	}

	var res struct {
		Success bool                           `json:"success"`
		Data    ValidateCartPromotionsResponse `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !res.Data.CouponValid {
		t.Fatalf("expected coupon to be valid, got false (%s)", res.Data.CouponMessage)
	}

	// 10% on $100 is $10.00
	expectedDiscount := decimal.NewFromFloat(10.00)
	if !res.Data.TotalDiscount.Equal(expectedDiscount) {
		t.Errorf("expected discount %s, got %s", expectedDiscount, res.Data.TotalDiscount)
	}
	expectedFinal := decimal.NewFromFloat(90.00)
	if !res.Data.FinalSubtotal.Equal(expectedFinal) {
		t.Errorf("expected final subtotal %s, got %s", expectedFinal, res.Data.FinalSubtotal)
	}
}

func TestEvaluateFlatDiscount(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	// Clear out coupon so automatic storewide $5 applies
	variantID := uuid.New().String()
	cartReq := ValidateCartPromotionsRequest{
		Items: []CartItemInput{
			{
				VariantID: variantID,
				Name:      "Classic Polo Shirt",
				Quantity:  decimal.NewFromInt(1),
				UnitPrice: decimal.NewFromFloat(35.00),
				LineTotal: decimal.NewFromFloat(35.00),
			},
		},
		Subtotal: decimal.NewFromFloat(35.00),
	}

	body, _ := json.Marshal(cartReq)
	req := httptest.NewRequest(http.MethodPost, "/evaluate", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rr.Code, rr.Body.String())
	}

	var res struct {
		Success bool                           `json:"success"`
		Data    ValidateCartPromotionsResponse `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)

	// Automatic $5 flat savings applies for subtotal >= $30
	expectedDiscount := decimal.NewFromFloat(5.00)
	if !res.Data.TotalDiscount.Equal(expectedDiscount) {
		t.Errorf("expected flat discount %s, got %s", expectedDiscount, res.Data.TotalDiscount)
	}
	expectedFinal := decimal.NewFromFloat(30.00)
	if !res.Data.FinalSubtotal.Equal(expectedFinal) {
		t.Errorf("expected final subtotal %s, got %s", expectedFinal, res.Data.FinalSubtotal)
	}
}

func TestEvaluateBXGYDiscount(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	// 3 units of $20 item -> Buy 2 Get 1 Free -> 1 free ($20 discount)
	variantID := uuid.New().String()
	cartReq := ValidateCartPromotionsRequest{
		Items: []CartItemInput{
			{
				VariantID: variantID,
				Name:      "Summer Graphic Tee",
				Quantity:  decimal.NewFromInt(3),
				UnitPrice: decimal.NewFromFloat(20.00),
				LineTotal: decimal.NewFromFloat(60.00),
			},
		},
		Subtotal: decimal.NewFromFloat(60.00),
	}

	body, _ := json.Marshal(cartReq)
	req := httptest.NewRequest(http.MethodPost, "/evaluate", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rr.Code, rr.Body.String())
	}

	var res struct {
		Success bool                           `json:"success"`
		Data    ValidateCartPromotionsResponse `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)

	// BXGY discount is $20.00
	bxgyFound := false
	for _, ad := range res.Data.AppliedDiscounts {
		if ad.DiscountType == "bxgy" {
			bxgyFound = true
			if !ad.Amount.Equal(decimal.NewFromFloat(20.00)) {
				t.Errorf("expected $20 BXGY discount, got %s", ad.Amount)
			}
		}
	}
	if !bxgyFound {
		t.Errorf("expected BXGY discount to be applied in %+v", res.Data.AppliedDiscounts)
	}
}

func TestInvalidCouponCode(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	cartReq := ValidateCartPromotionsRequest{
		CouponCode: "NONEXISTENT_CODE",
		Items: []CartItemInput{
			{
				VariantID: uuid.New().String(),
				Name:      "Any Item",
				Quantity:  decimal.NewFromInt(1),
				UnitPrice: decimal.NewFromFloat(20.00),
				LineTotal: decimal.NewFromFloat(20.00),
			},
		},
		Subtotal: decimal.NewFromFloat(20.00),
	}

	body, _ := json.Marshal(cartReq)
	req := httptest.NewRequest(http.MethodPost, "/evaluate", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	var res struct {
		Success bool                           `json:"success"`
		Data    ValidateCartPromotionsResponse `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)

	if res.Data.CouponValid {
		t.Errorf("expected coupon to be invalid")
	}
}

func TestPromotionsCRUD(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	// 1. List Promotions
	listReq := httptest.NewRequest(http.MethodGet, "/", nil)
	listRr := httptest.NewRecorder()
	router.ServeHTTP(listRr, listReq)

	if listRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", listRr.Code, listRr.Body.String())
	}

	// 2. Create Promotion
	pct := decimal.NewFromFloat(15.00)
	capVal := decimal.NewFromFloat(30.00)
	createReq := CreatePromotionRequest{
		Name:               "Flash Sale 15% Off",
		PromotionType:      "percentage_discount",
		Priority:           20,
		StartAt:            time.Now().Add(-1 * time.Hour),
		EndAt:              time.Now().Add(48 * time.Hour),
		MinOrderSubtotal:   decimal.NewFromFloat(40.00),
		DiscountPercentage: &pct,
		MaxDiscountCap:     &capVal,
		CouponCode:         "FLASH15",
	}

	body, _ := json.Marshal(createReq)
	cReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	cRr := httptest.NewRecorder()
	router.ServeHTTP(cRr, cReq)

	if cRr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", cRr.Code, cRr.Body.String())
	}

	var createdRes struct {
		Success bool            `json:"success"`
		Data    PromotionDetail `json:"data"`
	}
	_ = json.Unmarshal(cRr.Body.Bytes(), &createdRes)
	createdID := createdRes.Data.ID

	// 3. Get Promotion
	getReq := httptest.NewRequest(http.MethodGet, "/"+createdID.String(), nil)
	getRr := httptest.NewRecorder()
	router.ServeHTTP(getRr, getReq)

	if getRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for GetPromotion, got %d", getRr.Code)
	}

	// 4. Update Promotion
	upName := "Flash Sale 20% Off Super"
	newPct := decimal.NewFromFloat(20.00)
	upReqPayload := UpdatePromotionRequest{
		Name:               upName,
		PromotionType:      "percentage_discount",
		Priority:           25,
		StartAt:            time.Now().Add(-1 * time.Hour),
		EndAt:              time.Now().Add(48 * time.Hour),
		MinOrderSubtotal:   decimal.NewFromFloat(50.00),
		DiscountPercentage: &newPct,
	}
	upBody, _ := json.Marshal(upReqPayload)
	upReq := httptest.NewRequest(http.MethodPut, "/"+createdID.String(), bytes.NewReader(upBody))
	upRr := httptest.NewRecorder()
	router.ServeHTTP(upRr, upReq)

	if upRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for UpdatePromotion, got %d", upRr.Code)
	}

	// 5. Test Coupons Endpoints
	couponReqPayload := CreateCouponRequest{
		PromotionID:        createdID,
		Code:               "SUPER20",
		MaxUsesPerCustomer: 2,
	}
	cpBody, _ := json.Marshal(couponReqPayload)
	cpReq := httptest.NewRequest(http.MethodPost, "/coupons", bytes.NewReader(cpBody))
	cpRr := httptest.NewRecorder()
	router.ServeHTTP(cpRr, cpReq)

	if cpRr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for CreateCoupon, got %d: %s", cpRr.Code, cpRr.Body.String())
	}

	// List Coupons
	cpListReq := httptest.NewRequest(http.MethodGet, "/coupons", nil)
	cpListRr := httptest.NewRecorder()
	router.ServeHTTP(cpListRr, cpListReq)
	if cpListRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for ListCoupons, got %d", cpListRr.Code)
	}

	// 6. Delete Promotion
	delReq := httptest.NewRequest(http.MethodDelete, "/"+createdID.String(), nil)
	delRr := httptest.NewRecorder()
	router.ServeHTTP(delRr, delReq)

	if delRr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for DeletePromotion, got %d", delRr.Code)
	}
}
