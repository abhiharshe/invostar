package onboarding

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/invostar/invostar/pkg/jwt"
)

func setupTestHandler() *Handler {
	jwtMgr := jwt.New(jwt.Config{
		Secret:        "test_secret_key_at_least_32_bytes_long!!",
		RefreshSecret: "test_refresh_key_at_least_32_bytes_long!",
		Issuer:        "test-issuer",
		Audience:      "test-aud",
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    7 * 24 * time.Hour,
	})
	return NewHandler(nil, jwtMgr)
}

func TestGetStatus(t *testing.T) {
	h := setupTestHandler()
	router := h.Routes()

	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var res map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	data := res["data"].(map[string]interface{})
	if data["initialized"] != false {
		t.Errorf("expected initialized to be false, got %v", data["initialized"])
	}
	if data["can_onboard"] != true {
		t.Errorf("expected can_onboard to be true, got %v", data["can_onboard"])
	}
}

func TestSetupValidationErrors(t *testing.T) {
	h := setupTestHandler()
	router := h.Routes()

	tests := []struct {
		name         string
		payload      map[string]interface{}
		expectedCode int
		expectedErr  string
	}{
		{
			name: "Missing Organization Name",
			payload: map[string]interface{}{
				"organization_name": "",
				"admin_email":       "admin@test.com",
				"admin_password":    "StrongPassw0rd!2026",
			},
			expectedCode: http.StatusBadRequest,
			expectedErr:  "VALIDATION_ERROR",
		},
		{
			name: "Invalid Admin Email",
			payload: map[string]interface{}{
				"organization_name": "Test Org",
				"admin_email":       "not-an-email",
				"admin_password":    "StrongPassw0rd!2026",
			},
			expectedCode: http.StatusBadRequest,
			expectedErr:  "VALIDATION_ERROR",
		},
		{
			name: "Weak Admin Password",
			payload: map[string]interface{}{
				"organization_name": "Test Org",
				"admin_email":       "admin@test.com",
				"admin_password":    "123",
			},
			expectedCode: http.StatusBadRequest,
			expectedErr:  "WEAK_PASSWORD",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.payload)
			req := httptest.NewRequest(http.MethodPost, "/setup", bytes.NewReader(body))
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)

			if rr.Code != tt.expectedCode {
				t.Errorf("expected status %d, got %d: %s", tt.expectedCode, rr.Code, rr.Body.String())
			}

			var res map[string]interface{}
			_ = json.Unmarshal(rr.Body.Bytes(), &res)
			errObj, ok := res["error"].(map[string]interface{})
			if !ok || errObj["code"] != tt.expectedErr {
				t.Errorf("expected error code %s, got %v", tt.expectedErr, res)
			}
		})
	}
}

func TestSetupSuccessAndConflict(t *testing.T) {
	h := setupTestHandler()
	router := h.Routes()

	payload := map[string]interface{}{
		"organization_name":       "Apex Supermarket Group",
		"organization_code":       "APEX-01",
		"currency_code":           "USD",
		"currency_symbol":         "$",
		"tax_scheme":              "vat",
		"fiscal_year_start_month": 1,
		"branch_name":             "Apex Midtown Store",
		"branch_code":             "BR-MID01",
		"warehouse_name":          "Apex Midtown Warehouse",
		"register_name":           "Counter Register 01",
		"admin_name":              "Sarah Connor",
		"admin_email":             "sarah@apexgroup.io",
		"admin_password":          "ApexSecretPassword@2026",
		"catalog_template":        "grocery",
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/setup", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", rr.Code, rr.Body.String())
	}

	var res map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	data := res["data"].(map[string]interface{})
	if data["success"] != true {
		t.Errorf("expected success true, got %v", data["success"])
	}

	tokens := data["tokens"].(map[string]interface{})
	if tokens["access_token"] == "" {
		t.Error("expected non-empty access_token")
	}

	// Verify Subsequent Setup returns 409 Conflict
	req2 := httptest.NewRequest(http.MethodPost, "/setup", bytes.NewReader(body))
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, req2)

	if rr2.Code != http.StatusConflict {
		t.Fatalf("expected status 409 Conflict for second setup, got %d", rr2.Code)
	}

	// Verify Status now returns initialized: true
	reqStatus := httptest.NewRequest(http.MethodGet, "/status", nil)
	rrStatus := httptest.NewRecorder()
	router.ServeHTTP(rrStatus, reqStatus)

	var statusRes map[string]interface{}
	_ = json.Unmarshal(rrStatus.Body.Bytes(), &statusRes)
	statusData := statusRes["data"].(map[string]interface{})
	if statusData["initialized"] != true {
		t.Errorf("expected initialized to be true after setup, got %v", statusData["initialized"])
	}
	if statusData["can_onboard"] != false {
		t.Errorf("expected can_onboard to be false after setup, got %v", statusData["can_onboard"])
	}
}

