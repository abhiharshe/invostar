package crm

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestNoAdvanceOnAProformaThatCannotBeFinalized(t *testing.T) {
	f := newQuoteFixture(t)
	code, data := f.call(f.org, http.MethodPost, "/proforma", map[string]any{
		"branch_id": f.org.BranchID, "customer_id": f.cust, "total_amount": 100,
	})
	if code != http.StatusCreated {
		t.Fatalf("proforma: %d %s", code, data)
	}
	var pi ProformaInvoice
	if err := json.Unmarshal(data, &pi); err != nil {
		t.Fatal(err)
	}
	if code, data := f.call(f.org, http.MethodPost, "/proforma/"+pi.ID.String()+"/advance-payment", map[string]any{"amount": 10}); code != http.StatusUnprocessableEntity {
		t.Errorf("advance without a quotation: %d %s", code, data)
	}
}
