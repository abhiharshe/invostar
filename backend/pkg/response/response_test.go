package response_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/invostar/invostar/pkg/response"
)

func TestJSONResponse(t *testing.T) {
	rec := httptest.NewRecorder()
	payload := map[string]string{"greeting": "hello"}

	response.JSON(rec, http.StatusOK, payload)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var res response.Envelope
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !res.Success {
		t.Errorf("expected success to be true")
	}
	dataMap := res.Data.(map[string]interface{})
	if dataMap["greeting"] != "hello" {
		t.Errorf("expected greeting='hello', got %v", dataMap["greeting"])
	}
}

func TestJSONWithMetaResponse(t *testing.T) {
	rec := httptest.NewRecorder()
	items := []string{"item1", "item2"}
	meta := &response.Meta{Page: 1, PerPage: 10, Total: 2, TotalPages: 1}

	response.JSONWithMeta(rec, http.StatusOK, items, meta)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var res response.Envelope
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if res.Meta == nil || res.Meta.Total != 2 {
		t.Errorf("expected meta total=2")
	}
}

func TestErrorResponse(t *testing.T) {
	rec := httptest.NewRecorder()
	response.Error(rec, http.StatusBadRequest, "BAD_INPUT", "Invalid product variant id", map[string]string{"id": "required"})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}

	var res response.Envelope
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if res.Success {
		t.Errorf("expected success to be false")
	}
	if res.Error.Code != "BAD_INPUT" {
		t.Errorf("expected code BAD_INPUT, got %s", res.Error.Code)
	}
}

func TestValidationError(t *testing.T) {
	rec := httptest.NewRecorder()
	fieldErrors := map[string]string{"sku": "SKU cannot be blank"}
	response.ValidationError(rec, fieldErrors)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", rec.Code)
	}

	var res response.Envelope
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if res.Error.Code != "VALIDATION_FAILED" {
		t.Errorf("expected code VALIDATION_FAILED, got %s", res.Error.Code)
	}
}

