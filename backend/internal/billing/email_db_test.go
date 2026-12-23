package billing

import (
	"context"
	"net/http"
	"testing"
)

func TestInvoiceEmailGoesOnlyToTheCustomer(t *testing.T) {
	f := newBillingFixture(t)
	ctx := context.Background()
	id := f.invoice(t)
	if _, err := f.pool.Exec(ctx, `UPDATE customers SET email='buyer@example.test' WHERE id=$1`, f.customerID); err != nil {
		t.Fatal(err)
	}
	send := func(to string, want int) {
		t.Helper()
		if rr := f.call(t, http.MethodPost, "/invoices/"+id+"/email", EmailInvoiceRequest{To: to}); rr.Code != want {
			t.Errorf("to %q: %d, want %d: %s", to, rr.Code, want, rr.Body.String())
		}
	}
	send("stranger@example.test", http.StatusUnprocessableEntity)
	send("", http.StatusAccepted)
	send("Buyer@example.test", http.StatusAccepted)
	var n int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM email_outbox WHERE organization_id=$1 AND to_address='buyer@example.test'`, f.orgID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("queued = %d, want 2", n)
	}
}
