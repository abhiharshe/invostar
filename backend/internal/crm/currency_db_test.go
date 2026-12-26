package crm

import (
	"context"
	"net/http"
	"testing"
)

func TestAQuotationWithoutACurrencyUsesTheOrganizations(t *testing.T) {
	f := newQuoteFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `UPDATE organizations SET currency_code = 'INR' WHERE id = $1`, f.org.ID); err != nil {
		t.Fatal(err)
	}
	id := f.create(f.line("1", "100"))
	currency := func() (code string) {
		if err := f.pool.QueryRow(ctx, `SELECT currency_code FROM quotations WHERE id = $1`, id).Scan(&code); err != nil {
			t.Fatal(err)
		}
		return code
	}
	if got := currency(); got != "INR" {
		t.Fatalf("created currency = %s, want INR", got)
	}
	if code, data := f.call(f.org, http.MethodPut, "/quotations/"+id.String(), f.body(f.line("2", "100"))); code != http.StatusOK {
		t.Fatalf("edit: %d %s", code, data)
	}
	if got := currency(); got != "INR" {
		t.Fatalf("edited currency = %s, want INR", got)
	}
}
