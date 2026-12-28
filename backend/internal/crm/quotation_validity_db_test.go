package crm

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestALapsedQuotationCannotBeAcceptedOrConverted(t *testing.T) {
	f := newQuoteFixture(t)
	ctx := context.Background()
	lapse := func(id uuid.UUID, status string) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `UPDATE quotations SET valid_until = CURRENT_DATE - 1, status = $2 WHERE id = $1`, id, status); err != nil {
			t.Fatal(err)
		}
	}
	call := func(method, path string, body any) int {
		code, _ := f.call(f.org, method, path, body)
		return code
	}

	sent := f.create(f.line("1", "100"))
	lapse(sent, "sent")
	for name, code := range map[string]int{
		"accept":   call(http.MethodPatch, "/quotations/"+sent.String()+"/status", map[string]any{"status": "accepted"}),
		"invoice":  call(http.MethodPost, "/quotations/"+sent.String()+"/convert-invoice", nil),
		"proforma": call(http.MethodPost, "/quotations/"+sent.String()+"/convert-proforma", nil),
		"direct proforma": call(http.MethodPost, "/proforma", map[string]any{
			"branch_id": f.org.BranchID, "customer_id": f.cust, "quotation_id": sent,
		}),
	} {
		if code != http.StatusConflict {
			t.Errorf("%s on a lapsed quotation: want 409, got %d", name, code)
		}
	}

	// Accepted in time: the date no longer matters.
	accepted := f.create(f.line("1", "100"))
	lapse(accepted, "accepted")
	code, data := f.call(f.org, http.MethodPost, "/quotations/"+accepted.String()+"/convert-proforma", nil)
	if code != http.StatusCreated {
		t.Fatalf("accepted quotation to proforma: %d %s", code, data)
	}

	// The proforma carries the quotation's lines, named for printing.
	var pi ProformaInvoice
	if err := json.Unmarshal(data, &pi); err != nil {
		t.Fatal(err)
	}
	code, data = f.call(f.org, http.MethodGet, "/proforma/"+pi.ID.String(), nil)
	if code != http.StatusOK {
		t.Fatalf("reading proforma: %d %s", code, data)
	}
	if err := json.Unmarshal(data, &pi); err != nil {
		t.Fatal(err)
	}
	if len(pi.Items) != 1 || pi.Items[0].ProductName == "" {
		t.Errorf("proforma lines: %+v", pi.Items)
	}
}
