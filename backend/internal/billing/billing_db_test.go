package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/shopspring/decimal"
)

// Postgres integration tests for credit-note journals, tenant-scoped lookups, the safe error
// envelope, quotation conversion and document numbering. They use internal/testdb throwaway
// organizations and are skipped only when DATABASE_URL is unset.

func (f *billingFixture) callAs(t *testing.T, orgID uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: orgID, UserID: uuid.New()}))
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, req)
	return rr
}

func errCode(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	var res struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("response is not JSON: %s", rr.Body.String())
	}
	return res.Error.Code
}

func (f *billingFixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// issue creates an invoice of 5 x 50 with 5% tax (tax 12.50, total 262.50) and returns its id.
func (f *billingFixture) issue(t *testing.T) string {
	t.Helper()
	rr, id := f.createInvoice(t, "0")
	if rr.Code != http.StatusCreated {
		t.Fatalf("create invoice: %d %s", rr.Code, rr.Body.String())
	}
	return id
}

func (f *billingFixture) creditNote(t *testing.T, invID string, req CreateCreditNoteRequest) *httptest.ResponseRecorder {
	t.Helper()
	return f.call(t, http.MethodPost, "/invoices/"+invID+"/credit-notes", req)
}

func (f *billingFixture) creditNoteID(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	var res struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	return res.Data.ID
}

func wantLines(t *testing.T, got []jLine, want map[string][2]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d lines %+v, want %d", len(got), got, len(want))
	}
	for _, l := range got {
		w, ok := want[l.acct]
		if !ok || !l.debit.Equal(decimal.RequireFromString(w[0])) || !l.credit.Equal(decimal.RequireFromString(w[1])) {
			t.Errorf("account %s: debit=%s credit=%s, want %v", l.acct, l.debit, l.credit, w)
		}
	}
}

// ---- Task 1: credit note journals ----

func TestCreditNotePostsBalancedReversalJournal(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.issue(t)

	// 2 x 50 + 5 tax = 105 credited: Dr revenue 100, Dr tax payable 5, Cr AR 105.
	rr := f.creditNote(t, invID, CreateCreditNoteRequest{
		Reason: "returned", AllocateToInvoice: true,
		Items: []CreateCreditLineItem{{VariantID: f.variantID, Quantity: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(50), TaxAmount: decimal.NewFromInt(5)}},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("credit note: %d %s", rr.Code, rr.Body.String())
	}
	cnID := f.creditNoteID(t, rr)
	lines := f.journalFor(t, "credit_note", cnID)
	d, c := sumLines(lines)
	if !d.Equal(c) || !d.Equal(decimal.NewFromInt(105)) {
		t.Fatalf("journal not balanced: debit=%s credit=%s %+v", d, c, lines)
	}
	wantLines(t, lines, map[string][2]string{
		accounting.AcctB2BRevenue:      {"100", "0"},
		accounting.AcctSalesTaxPayable: {"5", "0"},
		accounting.AcctReceivable:      {"0", "105"},
	})
	if n := f.count(t, `SELECT COUNT(*) FROM journal_lines jl JOIN journal_entries je ON je.id=jl.journal_entry_id
		WHERE je.organization_id=$1 AND je.reference_id=$2 AND jl.branch_id=$3`, f.orgID, cnID, f.branchID); n != 3 {
		t.Fatalf("journal lines should carry the invoice branch, got %d", n)
	}
}

func TestCreditNoteAmountOnlyReversesRevenueInFull(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.issue(t)
	rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "price adjustment", Amount: decimal.NewFromInt(40)})
	if rr.Code != http.StatusCreated {
		t.Fatalf("credit note: %d %s", rr.Code, rr.Body.String())
	}
	wantLines(t, f.journalFor(t, "credit_note", f.creditNoteID(t, rr)), map[string][2]string{
		accounting.AcctB2BRevenue: {"40", "0"},
		accounting.AcctReceivable: {"0", "40"},
	})
}

func TestCreditNoteFailsAndRollsBackWhenAccountMissing(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.issue(t)
	if _, err := f.pool.Exec(context.Background(), `UPDATE accounts SET account_number='9998' WHERE organization_id=$1 AND account_number=$2`, f.orgID, accounting.AcctSalesTaxPayable); err != nil {
		t.Fatal(err)
	}
	entriesBefore := f.count(t, `SELECT COUNT(*) FROM journal_entries WHERE organization_id=$1`, f.orgID)

	rr := f.creditNote(t, invID, CreateCreditNoteRequest{
		Reason: "returned", AllocateToInvoice: true,
		Items: []CreateCreditLineItem{{VariantID: f.variantID, Quantity: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(50), TaxAmount: decimal.NewFromInt(2)}},
	})
	if rr.Code != http.StatusInternalServerError || errCode(t, rr) != "JOURNAL_POST_FAILED" {
		t.Fatalf("want 500 JOURNAL_POST_FAILED, got %d %s", rr.Code, rr.Body.String())
	}
	if n := f.count(t, `SELECT COUNT(*) FROM credit_notes WHERE organization_id=$1`, f.orgID); n != 0 {
		t.Fatalf("credit note committed without its journal: %d", n)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM credit_note_items cni JOIN credit_notes cn ON cn.id=cni.credit_note_id WHERE cn.organization_id=$1`, f.orgID); n != 0 {
		t.Fatalf("credit note items committed: %d", n)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM journal_entries WHERE organization_id=$1`, f.orgID); n != entriesBefore {
		t.Fatalf("journal entries changed: %d -> %d", entriesBefore, n)
	}
	var balance decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT balance_due FROM invoices WHERE id=$1`, invID).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if !balance.Equal(decimal.RequireFromString("262.50")) {
		t.Fatalf("invoice balance changed by a rolled-back credit note: %s", balance)
	}
}

func TestCreditNoteValidationAndTenantIsolation(t *testing.T) {
	f := newBillingFixture(t)
	invID := f.issue(t)
	other := testdb.NewOrg(t, f.pool)

	t.Run("other tenant cannot credit this invoice", func(t *testing.T) {
		rr := f.callAs(t, other.ID, http.MethodPost, "/invoices/"+invID+"/credit-notes", CreateCreditNoteRequest{Reason: "x", Amount: decimal.NewFromInt(10)})
		if rr.Code != http.StatusNotFound {
			t.Fatalf("want 404, got %d %s", rr.Code, rr.Body.String())
		}
		if n := f.count(t, `SELECT COUNT(*) FROM credit_notes WHERE invoice_id=$1`, invID); n != 0 {
			t.Fatalf("credit note written for a foreign invoice: %d", n)
		}
		if n := f.count(t, `SELECT COUNT(*) FROM journal_entries WHERE organization_id IN ($1,$2) AND reference_type='credit_note'`, f.orgID, other.ID); n != 0 {
			t.Fatalf("journal written: %d", n)
		}
	})

	t.Run("zero amount rejected", func(t *testing.T) {
		rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "x"})
		if rr.Code != http.StatusBadRequest || errCode(t, rr) != "INVALID_AMOUNT" {
			t.Fatalf("want 400 INVALID_AMOUNT, got %d %s", rr.Code, rr.Body.String())
		}
	})

	t.Run("foreign variant rejected", func(t *testing.T) {
		foreignVariant, _ := other.NewVariant(t, "FOREIGN-1")
		rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "x",
			Items: []CreateCreditLineItem{{VariantID: foreignVariant, Quantity: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(10)}}})
		if rr.Code != http.StatusUnprocessableEntity || errCode(t, rr) != "VARIANT_NOT_FOUND" {
			t.Fatalf("want 422 VARIANT_NOT_FOUND, got %d %s", rr.Code, rr.Body.String())
		}
	})

	t.Run("invoice line from another invoice rejected", func(t *testing.T) {
		otherInv := f.issue(t)
		var foreignItem uuid.UUID
		if err := f.pool.QueryRow(context.Background(), `SELECT id FROM invoice_items WHERE invoice_id=$1`, otherInv).Scan(&foreignItem); err != nil {
			t.Fatal(err)
		}
		rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "x",
			Items: []CreateCreditLineItem{{InvoiceItemID: &foreignItem, VariantID: f.variantID, Quantity: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(10)}}})
		if rr.Code != http.StatusUnprocessableEntity || errCode(t, rr) != "INVOICE_ITEM_NOT_FOUND" {
			t.Fatalf("want 422 INVOICE_ITEM_NOT_FOUND, got %d %s", rr.Code, rr.Body.String())
		}
	})
}

// ---- Task 2: tenant-scoped, deterministic lookups ----

func TestCreateInvoiceRejectsForeignAndMissingReferences(t *testing.T) {
	f := newBillingFixture(t)
	other := testdb.NewOrg(t, f.pool)
	foreignCustomer := other.NewCustomer(t)
	foreignVariant, foreignUOM := other.NewVariant(t, "FOREIGN-1")

	line := func(variant, uom uuid.UUID) CreateInvoiceLineItem {
		return CreateInvoiceLineItem{VariantID: variant, SKU: "S", ProductName: "P", UOMID: uom, UOMCode: "PCS",
			UOMConversionFactor: decimal.NewFromInt(1), Quantity: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(10)}
	}
	base := func() CreateInvoiceRequest {
		return CreateInvoiceRequest{BranchID: f.branchID, WarehouseID: f.warehouse, CustomerID: f.customerID, Items: []CreateInvoiceLineItem{line(f.variantID, f.uomID)}}
	}
	cases := []struct {
		name     string
		mutate   func(*CreateInvoiceRequest)
		wantCode string
	}{
		{"foreign branch", func(r *CreateInvoiceRequest) { r.BranchID = other.BranchID }, "BRANCH_NOT_FOUND"},
		{"foreign warehouse", func(r *CreateInvoiceRequest) { r.WarehouseID = other.WarehouseID }, "WAREHOUSE_NOT_FOUND"},
		{"foreign customer", func(r *CreateInvoiceRequest) { r.CustomerID = foreignCustomer }, "CUSTOMER_NOT_FOUND"},
		{"foreign variant", func(r *CreateInvoiceRequest) { r.Items = []CreateInvoiceLineItem{line(foreignVariant, f.uomID)} }, "VARIANT_NOT_FOUND"},
		{"foreign uom", func(r *CreateInvoiceRequest) { r.Items = []CreateInvoiceLineItem{line(f.variantID, foreignUOM)} }, "UOM_NOT_FOUND"},
		{"missing variant", func(r *CreateInvoiceRequest) { r.Items = []CreateInvoiceLineItem{line(uuid.Nil, f.uomID)} }, "VARIANT_REQUIRED"},
		{"unknown customer", func(r *CreateInvoiceRequest) { r.CustomerID = uuid.New() }, "CUSTOMER_NOT_FOUND"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base()
			tc.mutate(&req)
			rr := f.call(t, http.MethodPost, "/invoices", req)
			if rr.Code != http.StatusUnprocessableEntity || errCode(t, rr) != tc.wantCode {
				t.Fatalf("want 422 %s, got %d %s", tc.wantCode, rr.Code, rr.Body.String())
			}
			if n := f.count(t, `SELECT COUNT(*) FROM invoices WHERE organization_id=$1`, f.orgID); n != 0 {
				t.Fatalf("invoice written despite rejection: %d", n)
			}
		})
	}
}

func TestCreateInvoiceDefaultsAreDeterministicAndTenantScoped(t *testing.T) {
	f := newBillingFixture(t)
	ctx := context.Background()
	var oldestBranch, oldestWarehouse uuid.UUID
	if err := f.pool.QueryRow(ctx, `INSERT INTO branches (organization_id, name, code, created_at) VALUES ($1,'Old','OLD', NOW() - INTERVAL '2 days') RETURNING id`, f.orgID).Scan(&oldestBranch); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `INSERT INTO warehouses (organization_id, name, code, created_at) VALUES ($1,'Old','OLD', NOW() - INTERVAL '2 days') RETURNING id`, f.orgID).Scan(&oldestWarehouse); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand) VALUES ($1,$2,$3,10)`, f.orgID, oldestWarehouse, f.variantID)
	// Another organization owns an even older branch; it must never be chosen.
	other := testdb.NewOrg(t, f.pool)
	if _, err := f.pool.Exec(ctx, `UPDATE branches SET created_at = NOW() - INTERVAL '30 days' WHERE id=$1`, other.BranchID); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		rr := f.call(t, http.MethodPost, "/invoices", CreateInvoiceRequest{CustomerID: f.customerID, Items: []CreateInvoiceLineItem{{
			VariantID: f.variantID, SKU: "S", ProductName: "P", UOMCode: "PCS", UOMConversionFactor: decimal.NewFromInt(1),
			Quantity: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(10)}}}) // no branch, warehouse or UOM given
		if rr.Code != http.StatusCreated {
			t.Fatalf("create: %d %s", rr.Code, rr.Body.String())
		}
	}
	if n := f.count(t, `SELECT COUNT(*) FROM invoices WHERE organization_id=$1 AND branch_id=$2 AND warehouse_id=$3`, f.orgID, oldestBranch, oldestWarehouse); n != 3 {
		t.Fatalf("all defaults should resolve to this org's oldest branch/warehouse, got %d of 3", n)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM invoice_items ii JOIN invoices i ON i.id=ii.invoice_id WHERE i.organization_id=$1 AND ii.uom_id=$2`, f.orgID, f.uomID); n != 3 {
		t.Fatalf("missing UOM should default to the variant's own base UOM, got %d of 3", n)
	}
}

func TestCreateInvoiceWithoutAnyActiveBranchIs422(t *testing.T) {
	f := newBillingFixture(t)
	if _, err := f.pool.Exec(context.Background(), `UPDATE branches SET is_active=FALSE, is_primary=FALSE WHERE organization_id=$1`, f.orgID); err != nil {
		t.Fatal(err)
	}
	rr := f.call(t, http.MethodPost, "/invoices", CreateInvoiceRequest{CustomerID: f.customerID, WarehouseID: f.warehouse, Items: []CreateInvoiceLineItem{{
		VariantID: f.variantID, UOMConversionFactor: decimal.NewFromInt(1), Quantity: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(10)}}})
	if rr.Code != http.StatusUnprocessableEntity || errCode(t, rr) != "NO_BRANCH" {
		t.Fatalf("want 422 NO_BRANCH, got %d %s", rr.Code, rr.Body.String())
	}
}

// ---- Task 3: safe error envelope ----

func TestDatabaseErrorsAreNotLeakedToClients(t *testing.T) {
	f := newBillingFixture(t)
	// A quantity that overflows NUMERIC(15,4) makes the line INSERT fail inside Postgres; the
	// response must not echo the driver/SQL text.
	rr := f.call(t, http.MethodPost, "/invoices", CreateInvoiceRequest{
		BranchID: f.branchID, WarehouseID: f.warehouse, CustomerID: f.customerID, PaymentTermsDays: 30,
		Items: []CreateInvoiceLineItem{{VariantID: f.variantID, UOMConversionFactor: decimal.NewFromInt(1), Quantity: decimal.RequireFromString("1000000000000000"), UnitPrice: decimal.NewFromInt(1)}},
	})
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("want 500 from the forced database error, got %d %s", rr.Code, rr.Body.String())
	}
	body := strings.ToLower(rr.Body.String())
	for _, leak := range []string{"sqlstate", "pgx", "numeric", "overflow", "field", "insert", "violates", "failed to insert"} {
		if strings.Contains(body, leak) {
			t.Fatalf("response leaks %q: %s", leak, rr.Body.String())
		}
	}
	if code := errCode(t, rr); code != "DB_ERROR" {
		t.Fatalf("want DB_ERROR, got %s", code)
	}
}

// ---- Quotation conversion (also an AR-changing document) ----

func (f *billingFixture) quote(t *testing.T) string {
	t.Helper()
	rr := f.call(t, http.MethodPost, "/quotations", Quotation{
		CustomerID: f.customerID, SubtotalAmount: decimal.NewFromInt(100), TaxAmount: decimal.NewFromInt(10), TotalAmount: decimal.NewFromInt(110),
		Items: []QuotationItem{{VariantID: f.variantID, UOMConversionFactor: decimal.NewFromInt(1), Quantity: decimal.NewFromInt(2),
			UnitPrice: decimal.NewFromInt(50), TaxAmount: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(110)}},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create quotation: %d %s", rr.Code, rr.Body.String())
	}
	return f.creditNoteID(t, rr) // same {data:{id}} shape
}

func TestConvertQuotationPostsInvoiceJournalOnce(t *testing.T) {
	f := newBillingFixture(t)
	qID := f.quote(t)

	rr := f.call(t, http.MethodPost, "/quotations/"+qID+"/convert", nil)
	if rr.Code != http.StatusCreated {
		t.Fatalf("convert: %d %s", rr.Code, rr.Body.String())
	}
	invID := f.creditNoteID(t, rr)
	wantLines(t, f.journalFor(t, "invoice", invID), map[string][2]string{
		accounting.AcctReceivable:      {"110", "0"},
		accounting.AcctB2BRevenue:      {"0", "100"},
		accounting.AcctSalesTaxPayable: {"0", "10"},
	})
	if n := f.count(t, `SELECT COUNT(*) FROM invoice_items WHERE invoice_id=$1`, invID); n != 1 {
		t.Fatalf("quotation lines not copied: %d", n)
	}

	again := f.call(t, http.MethodPost, "/quotations/"+qID+"/convert", nil)
	if again.Code != http.StatusConflict || errCode(t, again) != "ALREADY_CONVERTED" {
		t.Fatalf("second convert: want 409 ALREADY_CONVERTED, got %d %s", again.Code, again.Body.String())
	}
	if n := f.count(t, `SELECT COUNT(*) FROM invoices WHERE organization_id=$1`, f.orgID); n != 1 {
		t.Fatalf("a second invoice was created: %d", n)
	}
}

func TestConvertQuotationRollsBackWhenAccountMissing(t *testing.T) {
	f := newBillingFixture(t)
	qID := f.quote(t)
	if _, err := f.pool.Exec(context.Background(), `DELETE FROM accounts WHERE organization_id=$1 AND account_number=$2`, f.orgID, accounting.AcctB2BRevenue); err != nil {
		t.Fatal(err)
	}
	rr := f.call(t, http.MethodPost, "/quotations/"+qID+"/convert", nil)
	if rr.Code != http.StatusInternalServerError || errCode(t, rr) != "JOURNAL_POST_FAILED" {
		t.Fatalf("want 500 JOURNAL_POST_FAILED, got %d %s", rr.Code, rr.Body.String())
	}
	var status string
	if err := f.pool.QueryRow(context.Background(), `SELECT status FROM quotations WHERE id=$1`, qID).Scan(&status); err != nil || status == "converted" {
		t.Fatalf("quotation status after rollback: %q err=%v", status, err)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM invoices WHERE organization_id=$1`, f.orgID); n != 0 {
		t.Fatalf("invoice committed without journal: %d", n)
	}
}

func TestARejectedOrExpiredQuotationCannotBeConverted(t *testing.T) {
	f := newBillingFixture(t)
	for _, status := range []string{"rejected", "expired"} {
		qID := f.quote(t)
		if _, err := f.pool.Exec(context.Background(), `UPDATE quotations SET status=$2 WHERE id=$1`, qID, status); err != nil {
			t.Fatal(err)
		}
		rr := f.call(t, http.MethodPost, "/quotations/"+qID+"/convert", nil)
		if rr.Code != http.StatusConflict || errCode(t, rr) != "QUOTATION_CLOSED" {
			t.Fatalf("convert a %s quotation: want 409 QUOTATION_CLOSED, got %d %s", status, rr.Code, rr.Body.String())
		}
	}
	if n := f.count(t, `SELECT COUNT(*) FROM invoices WHERE organization_id=$1`, f.orgID); n != 0 {
		t.Fatalf("an invoice was created: %d", n)
	}
}

func TestQuotationOfAnotherTenantCannotBeConverted(t *testing.T) {
	f := newBillingFixture(t)
	qID := f.quote(t)
	other := testdb.NewOrg(t, f.pool)
	rr := f.callAs(t, other.ID, http.MethodPost, "/quotations/"+qID+"/convert", nil)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d %s", rr.Code, rr.Body.String())
	}
}

// ---- Task 4: numbering under concurrency ----

// numberSeq returns the counter segment of PREFIX-YYYYMMDD-NNNN[-XXXX].
func numberSeq(t *testing.T, number string) int {
	t.Helper()
	parts := strings.Split(number, "-")
	if len(parts) < 3 {
		t.Fatalf("unexpected number %q", number)
	}
	n, err := strconv.Atoi(parts[2])
	if err != nil {
		t.Fatalf("number %q: %v", number, err)
	}
	return n
}

func assertSequential(t *testing.T, what string, numbers []string) {
	t.Helper()
	seen := map[int]string{}
	for _, num := range numbers {
		n := numberSeq(t, num)
		if prev, dup := seen[n]; dup {
			t.Fatalf("%s: duplicate sequence %d in %s and %s", what, n, prev, num)
		}
		seen[n] = num
	}
	for n := 1; n <= len(numbers); n++ {
		if _, ok := seen[n]; !ok {
			t.Fatalf("%s: sequence gap at %d (have %v)", what, n, seen)
		}
	}
}

func TestDocumentNumbersAreUniqueUnderConcurrency(t *testing.T) {
	f := newBillingFixture(t)
	const workers = 16

	// Parallel invoices, quotations and (after one invoice exists) credit notes.
	baseInv := f.issue(t)
	var wg sync.WaitGroup
	start := make(chan struct{})
	statuses := make([]int, workers*3)
	for i := 0; i < workers; i++ {
		wg.Add(3)
		go func(i int) {
			defer wg.Done()
			<-start
			rr, _ := f.createInvoice(t, "0")
			statuses[i] = rr.Code
		}(i)
		go func(i int) {
			defer wg.Done()
			<-start
			rr := f.call(t, http.MethodPost, "/quotations", Quotation{CustomerID: f.customerID, TotalAmount: decimal.NewFromInt(10)})
			statuses[workers+i] = rr.Code
		}(i)
		go func(i int) {
			defer wg.Done()
			<-start
			rr := f.creditNote(t, baseInv, CreateCreditNoteRequest{Reason: "c", Amount: decimal.NewFromInt(1)})
			statuses[2*workers+i] = rr.Code
		}(i)
	}
	close(start)
	wg.Wait()
	for i, s := range statuses {
		if s != http.StatusCreated {
			t.Fatalf("request %d returned %d, want 201", i, s)
		}
	}

	column := func(q string) []string {
		rows, err := f.pool.Query(context.Background(), q, f.orgID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	}
	assertSequential(t, "invoice", column(`SELECT invoice_number FROM invoices WHERE organization_id=$1`))
	assertSequential(t, "quotation", column(`SELECT quotation_number FROM quotations WHERE organization_id=$1`))
	assertSequential(t, "credit note", column(`SELECT credit_note_number FROM credit_notes WHERE organization_id=$1`))
	// Every invoice and credit note also posted a journal entry in the same transaction.
	assertSequential(t, "journal entry", column(`SELECT entry_number FROM journal_entries WHERE organization_id=$1`))
}

func TestPaymentNumbersAreUniqueUnderConcurrency(t *testing.T) {
	f := newBillingFixture(t)
	const workers = 10
	invID := f.issue(t)
	var wg sync.WaitGroup
	start := make(chan struct{})
	statuses := make([]int, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			statuses[i] = f.call(t, http.MethodPost, "/invoices/"+invID+"/payments", RecordPaymentRequest{Amount: decimal.NewFromInt(1), PaymentMethod: "cash"}).Code
		}(i)
	}
	close(start)
	wg.Wait()
	for i, s := range statuses {
		if s != http.StatusOK {
			t.Fatalf("payment %d returned %d", i, s)
		}
	}
	rows, err := f.pool.Query(context.Background(), `SELECT payment_number FROM invoice_payments WHERE organization_id=$1`, f.orgID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var nums []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		nums = append(nums, s)
	}
	assertSequential(t, "payment", nums)
}
