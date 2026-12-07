package accounting

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"
)

func TestAccountingHandlerMock(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	// 1. List Accounts
	reqList := httptest.NewRequest(http.MethodGet, "/accounts", nil)
	rrList := httptest.NewRecorder()
	router.ServeHTTP(rrList, reqList)
	if rrList.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rrList.Code)
	}

	// 2. Post Unbalanced Entry (Should fail 400)
	unbalancedReq := PostJournalEntryRequest{
		Narration: "Unbalanced test",
		Lines: []PostJournalLineRequest{
			{AccountNumber: "1010", Debit: decimal.NewFromFloat(100.00), Credit: decimal.Zero},
			{AccountNumber: "4010", Debit: decimal.Zero, Credit: decimal.NewFromFloat(50.00)},
		},
	}
	body, _ := json.Marshal(unbalancedReq)
	reqUnbalanced := httptest.NewRequest(http.MethodPost, "/journal-entries", bytes.NewReader(body))
	rrUnbalanced := httptest.NewRecorder()
	router.ServeHTTP(rrUnbalanced, reqUnbalanced)
	if rrUnbalanced.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request on unbalanced entry, got %d", rrUnbalanced.Code)
	}

	// 3. Post Balanced Entry (Should succeed 201)
	balancedReq := PostJournalEntryRequest{
		Narration: "Balanced test",
		Lines: []PostJournalLineRequest{
			{AccountNumber: "1010", Debit: decimal.NewFromFloat(100.00), Credit: decimal.Zero},
			{AccountNumber: "4010", Debit: decimal.Zero, Credit: decimal.NewFromFloat(100.00)},
		},
	}
	bBody, _ := json.Marshal(balancedReq)
	reqBalanced := httptest.NewRequest(http.MethodPost, "/journal-entries", bytes.NewReader(bBody))
	rrBalanced := httptest.NewRecorder()
	router.ServeHTTP(rrBalanced, reqBalanced)
	if rrBalanced.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on balanced entry, got %d: %s", rrBalanced.Code, rrBalanced.Body.String())
	}
}
