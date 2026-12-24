package accounting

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

func TestDoubleEntryBalancedInvariant(t *testing.T) {
	svc := NewService()

	// 1. Unbalanced Entry (Debits $100 != Credits $90)
	unbalancedLines := []JournalLine{
		{AccountID: uuid.New(), AccountNumber: "1010", Debit: decimal.NewFromFloat(100.00), Credit: decimal.Zero},
		{AccountID: uuid.New(), AccountNumber: "4010", Debit: decimal.Zero, Credit: decimal.NewFromFloat(90.00)},
	}

	_, _, err := svc.ValidateBalanced(unbalancedLines)
	if err == nil {
		t.Errorf("expected error for unbalanced journal entry, got nil")
	}

	// 2. Balanced Entry (Debits $100 == Credits $100)
	balancedLines := []JournalLine{
		{AccountID: uuid.New(), AccountNumber: "1010", Debit: decimal.NewFromFloat(100.00), Credit: decimal.Zero},
		{AccountID: uuid.New(), AccountNumber: "4010", Debit: decimal.Zero, Credit: decimal.NewFromFloat(100.00)},
	}

	totalDebit, totalCredit, err := svc.ValidateBalanced(balancedLines)
	if err != nil {
		t.Fatalf("unexpected error for balanced journal entry: %v", err)
	}
	if !totalDebit.Equal(totalCredit) {
		t.Errorf("expected debits to equal credits: %s != %s", totalDebit, totalCredit)
	}
}

func TestJournalReversalWorkflow(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	cashAccID := uuid.MustParse("a1000000-0000-0000-0000-000000001010")
	revenueAccID := uuid.MustParse("a1000000-0000-0000-0000-000000004010")

	// 1. Post a valid balanced journal entry of $250.00
	reqBody := PostJournalEntryRequest{
		EntryDate:     time.Now().UTC(),
		ReferenceType: "manual",
		Narration:     "Manual customer adjustment",
		Lines: []PostJournalLineRequest{
			{AccountID: cashAccID, AccountNumber: "1010", AccountName: "Cash", Debit: decimal.NewFromFloat(250.00), Credit: decimal.Zero},
			{AccountID: revenueAccID, AccountNumber: "4010", AccountName: "Revenue", Debit: decimal.Zero, Credit: decimal.NewFromFloat(250.00)},
		},
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/journal-entries", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rr.Code, rr.Body.String())
	}

	var postRes map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &postRes)
	entryID := postRes["data"].(map[string]interface{})["id"].(string)

	// 2. Issue Reversing Entry
	revReqBody, _ := json.Marshal(ReverseEntryRequest{Reason: "Correction of incorrect account assignment"})
	reqRev := httptest.NewRequest(http.MethodPost, "/journal-entries/"+entryID+"/reverse", bytes.NewReader(revReqBody))
	rrRev := httptest.NewRecorder()
	router.ServeHTTP(rrRev, reqRev)

	if rrRev.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on reversal, got %d: %s", rrRev.Code, rrRev.Body.String())
	}

	var revRes map[string]interface{}
	_ = json.Unmarshal(rrRev.Body.Bytes(), &revRes)
	revData := revRes["data"].(map[string]interface{})
	refType := revData["reference_type"].(string)

	if refType != "reversal" {
		t.Errorf("expected reference_type reversal, got %v", refType)
	}
}

func TestStraightLineDepreciationCalculation(t *testing.T) {
	svc := NewService()

	asset := FixedAsset{
		PurchaseCost:     decimal.NewFromFloat(3600.00),
		SalvageValue:     decimal.NewFromFloat(360.00),
		UsefulLifeMonths: 36,
		CurrentBookValue: decimal.NewFromFloat(3600.00),
	}

	// (3600 - 360) / 36 = 3240 / 36 = $90.00 per month
	monthlyDepr := svc.CalculateStraightLineDepreciation(asset)

	if !monthlyDepr.Equal(decimal.NewFromFloat(90.00)) {
		t.Errorf("expected monthly depreciation 90.00, got %s", monthlyDepr)
	}
}

