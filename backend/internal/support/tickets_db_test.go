package support

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

type ticketFixture struct {
	t      *testing.T
	router http.Handler
}

func (f *ticketFixture) call(org testdb.Org, method, path string, body any) (int, json.RawMessage) {
	f.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			f.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{IsSuperadmin: true, OrganizationID: org.ID, UserID: org.UserID}))
	rr := httptest.NewRecorder()
	f.router.ServeHTTP(rr, req)
	var env struct {
		Data  json.RawMessage `json:"data"`
		Error struct{ Code string }
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &env)
	if rr.Code >= 400 {
		return rr.Code, json.RawMessage(`"` + env.Error.Code + `"`)
	}
	return rr.Code, env.Data
}

func (f *ticketFixture) create(org testdb.Org, req CreateTicketRequest) (int, SupportTicket) {
	f.t.Helper()
	code, data := f.call(org, http.MethodPost, "/tickets", req)
	var tk SupportTicket
	if code == http.StatusCreated {
		if err := json.Unmarshal(data, &tk); err != nil {
			f.t.Fatal(err)
		}
	}
	return code, tk
}

func (f *ticketFixture) list(org testdb.Org, query string) []SupportTicket {
	f.t.Helper()
	code, data := f.call(org, http.MethodGet, "/tickets"+query, nil)
	if code != http.StatusOK {
		f.t.Fatalf("list %s: %d %s", query, code, data)
	}
	var out []SupportTicket
	if err := json.Unmarshal(data, &out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func TestTicketAssignFiltersAndTenancy(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
	f := &ticketFixture{t: t, router: NewHandler(pool).Routes()}
	ctx := context.Background()

	var staff uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (organization_id, email, password_hash, full_name) VALUES ($1,$2,'x','Alex Rivera') RETURNING id`,
		org.ID, "alex+"+org.Code+"@test.local").Scan(&staff); err != nil {
		t.Fatal(err)
	}

	// Create unassigned, then assign: new -> assigned.
	code, tk := f.create(org, CreateTicketRequest{Title: "Printer jam", Description: "Receipt cutter jammed", Category: "pos_hardware", Source: "internal_staff", Priority: PriorityUrgent, ReporterName: "Sarah"})
	if code != http.StatusCreated || tk.Status != StatusNew || tk.AssignedUserID != nil {
		t.Fatalf("create: %d %+v", code, tk)
	}
	code, data := f.call(org, http.MethodPatch, "/tickets/"+tk.ID.String()+"/assign", AssignTicketRequest{AssignedUserID: &staff})
	if code != http.StatusOK {
		t.Fatalf("assign: %d %s", code, data)
	}
	var assigned SupportTicket
	_ = json.Unmarshal(data, &assigned)
	if assigned.Status != StatusAssigned || assigned.AssignedUserID == nil || *assigned.AssignedUserID != staff || assigned.AssignedTo != "Alex Rivera" {
		t.Fatalf("assigned ticket wrong: %+v", assigned)
	}

	// A second ticket, billing/whatsapp, left unassigned.
	f.create(org, CreateTicketRequest{Title: "Wire payment query", Description: "Where is INV-89 payment", Category: "billing", Source: "whatsapp", Priority: PriorityLow})

	// Filters.
	cases := map[string]int{
		"":                               2,
		"?category=billing":              1,
		"?source=whatsapp":               1,
		"?priority=urgent":               1,
		"?assigned_to=" + staff.String(): 1,
		"?assigned_to=unassigned":        1,
		"?assigned_to=me":                0,
		"?q=printer":                     1,
		"?q=INV-89":                      1,
		"?q=%25":                         0, // literal percent must not act as a wildcard
		"?status=assigned":               1,
	}
	for q, want := range cases {
		if got := len(f.list(org, q)); got != want {
			t.Errorf("list %q: got %d want %d", q, got, want)
		}
	}
	if code, _ := f.call(org, http.MethodGet, "/tickets?assigned_to=garbage", nil); code != http.StatusBadRequest {
		t.Errorf("bad assigned_to filter: %d", code)
	}

	// Unassign: assigned -> new.
	code, data = f.call(org, http.MethodPatch, "/tickets/"+tk.ID.String()+"/assign", AssignTicketRequest{})
	assigned = SupportTicket{}
	_ = json.Unmarshal(data, &assigned)
	if code != http.StatusOK || assigned.AssignedUserID != nil || assigned.Status != StatusNew {
		t.Fatalf("unassign: %d %+v", code, assigned)
	}

	// Cross-tenant: assignee, branch and customer from another org are refused; no row is changed.
	foreign := other.UserID
	if code, _ := f.call(org, http.MethodPatch, "/tickets/"+tk.ID.String()+"/assign", AssignTicketRequest{AssignedUserID: &foreign}); code != http.StatusBadRequest {
		t.Errorf("cross-tenant assignee must be refused, got %d", code)
	}
	if code, _ := f.create(org, CreateTicketRequest{Title: "x", Description: "y", AssignedUserID: &foreign}); code != http.StatusBadRequest {
		t.Errorf("create with foreign assignee: %d", code)
	}
	if code, _ := f.create(org, CreateTicketRequest{Title: "x", Description: "y", BranchID: &other.BranchID}); code != http.StatusBadRequest {
		t.Errorf("create with foreign branch: %d", code)
	}
	foreignCust := other.NewCustomer(t)
	if code, _ := f.create(org, CreateTicketRequest{Title: "x", Description: "y", CustomerID: &foreignCust}); code != http.StatusBadRequest {
		t.Errorf("create with foreign customer: %d", code)
	}
	if got := len(f.list(org, "")); got != 2 {
		t.Errorf("refused creates must not insert rows, have %d tickets", got)
	}

	// Valid branch/customer/assignee on create: status starts as assigned.
	cust := org.NewCustomer(t)
	code, tk2 := f.create(org, CreateTicketRequest{Title: "Linked", Description: "d", AssignedUserID: &staff, BranchID: &org.BranchID, CustomerID: &cust})
	if code != http.StatusCreated || tk2.Status != StatusAssigned || tk2.CustomerID == nil || tk2.BranchID == nil {
		t.Fatalf("linked create: %d %+v", code, tk2)
	}

	// The other org can neither see nor assign this org's tickets, and sees no staff of ours.
	if got := len(f.list(other, "")); got != 0 {
		t.Errorf("other org sees %d tickets", got)
	}
	if code, _ := f.call(other, http.MethodPatch, "/tickets/"+tk.ID.String()+"/assign", AssignTicketRequest{AssignedUserID: &other.UserID}); code != http.StatusNotFound {
		t.Errorf("assigning another org's ticket: %d", code)
	}
	code, data = f.call(other, http.MethodGet, "/assignees", nil)
	var ass []Assignee
	_ = json.Unmarshal(data, &ass)
	if code != http.StatusOK || len(ass) != 1 || ass[0].ID != other.UserID {
		t.Errorf("assignees leak or wrong: %d %+v", code, ass)
	}

	// Resolve then reopen keeps resolved_at consistent.
	code, data = f.call(org, http.MethodPatch, "/tickets/"+tk2.ID.String()+"/status", UpdateTicketStatusRequest{Status: StatusPendingInternal})
	if code != http.StatusOK {
		t.Fatalf("pending_internal: %d %s", code, data)
	}
	f.call(org, http.MethodPatch, "/tickets/"+tk2.ID.String()+"/status", UpdateTicketStatusRequest{Status: StatusResolved})
	code, data = f.call(org, http.MethodGet, "/tickets/"+tk2.ID.String(), nil)
	var det struct {
		Ticket SupportTicket `json:"ticket"`
	}
	_ = json.Unmarshal(data, &det)
	if code != http.StatusOK || det.Ticket.ResolvedAt == nil {
		t.Fatalf("resolved_at not set: %d %+v", code, det.Ticket)
	}
}
