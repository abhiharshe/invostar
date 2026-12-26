package support

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestSupportHandlerMock(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	// 1. Get Tickets
	reqGet := httptest.NewRequest(http.MethodGet, "/tickets", nil)
	rrGet := httptest.NewRecorder()
	router.ServeHTTP(rrGet, reqGet)
	if rrGet.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from get tickets, got %d", rrGet.Code)
	}

	// 2. Create Ticket
	createReq := CreateTicketRequest{
		Title:        "Mock test ticket",
		Description:  "Detailed description of test issue",
		Category:     "billing",
		Source:       "internal_staff",
		Priority:     PriorityHigh,
		ReporterName: "Tester",
	}
	body, _ := json.Marshal(createReq)
	reqCreate := httptest.NewRequest(http.MethodPost, "/tickets", bytes.NewReader(body))
	rrCreate := httptest.NewRecorder()
	router.ServeHTTP(rrCreate, reqCreate)
	if rrCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from create ticket, got %d: %s", rrCreate.Code, rrCreate.Body.String())
	}

	var resp struct {
		Success bool          `json:"success"`
		Data    SupportTicket `json:"data"`
	}
	_ = json.Unmarshal(rrCreate.Body.Bytes(), &resp)
	created := resp.Data

	// 3. Post Comment
	commentReq := PostCommentRequest{
		AuthorName:     "Agent 1",
		CommentText:    "Investigating the billing record",
		IsInternalNote: false,
	}
	cBody, _ := json.Marshal(commentReq)
	reqComment := httptest.NewRequest(http.MethodPost, "/tickets/"+created.ID.String()+"/comments", bytes.NewReader(cBody))
	rrComment := httptest.NewRecorder()
	router.ServeHTTP(rrComment, reqComment)
	if rrComment.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from post comment, got %d", rrComment.Code)
	}

	// 4. Update Status
	statusReq := UpdateTicketStatusRequest{
		Status: StatusAssigned,
	}
	sBody, _ := json.Marshal(statusReq)
	reqStatus := httptest.NewRequest(http.MethodPatch, "/tickets/"+created.ID.String()+"/status", bytes.NewReader(sBody))
	rrStatus := httptest.NewRecorder()
	router.ServeHTTP(rrStatus, reqStatus)
	if rrStatus.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from update status, got %d: %s", rrStatus.Code, rrStatus.Body.String())
	}
}

func TestSupportPostgresIntegration(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	orgID, userID := org.ID, org.UserID

	h := NewHandler(pool)
	router := h.Routes()

	testAuth := authctx.Identity{IsSuperadmin: true,
		OrganizationID: orgID,
		UserID:         userID,
	}

	// 1. Create ticket in PostgreSQL
	createReq := CreateTicketRequest{
		Title:        "Postgres Integration Ticket",
		Description:  "Testing database persistence of support tickets",
		Category:     "pos_hardware",
		Source:       "internal_staff",
		Priority:     PriorityHigh,
		ReporterName: "Integration Test Suite",
	}
	body, _ := json.Marshal(createReq)
	reqCreate := httptest.NewRequest(http.MethodPost, "/tickets", bytes.NewReader(body))
	reqCreate = reqCreate.WithContext(authctx.WithIdentity(reqCreate.Context(), testAuth))
	rrCreate := httptest.NewRecorder()
	router.ServeHTTP(rrCreate, reqCreate)

	if rrCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from create ticket, got %d: %s", rrCreate.Code, rrCreate.Body.String())
	}

	var resp struct {
		Success bool          `json:"success"`
		Data    SupportTicket `json:"data"`
	}
	_ = json.Unmarshal(rrCreate.Body.Bytes(), &resp)
	created := resp.Data

	// 2. Add comment
	commentReq := PostCommentRequest{
		AuthorName:     "Support Specialist",
		CommentText:    "Database comment inserted successfully",
		IsInternalNote: true,
	}
	cBody, _ := json.Marshal(commentReq)
	reqComment := httptest.NewRequest(http.MethodPost, "/tickets/"+created.ID.String()+"/comments", bytes.NewReader(cBody))
	reqComment = reqComment.WithContext(authctx.WithIdentity(reqComment.Context(), testAuth))
	rrComment := httptest.NewRecorder()
	router.ServeHTTP(rrComment, reqComment)

	if rrComment.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from comment, got %d: %s", rrComment.Code, rrComment.Body.String())
	}

	// 3. Update Status
	statusReq := UpdateTicketStatusRequest{
		Status: StatusAssigned,
	}
	sBody, _ := json.Marshal(statusReq)
	reqStatus := httptest.NewRequest(http.MethodPatch, "/tickets/"+created.ID.String()+"/status", bytes.NewReader(sBody))
	reqStatus = reqStatus.WithContext(authctx.WithIdentity(reqStatus.Context(), testAuth))
	rrStatus := httptest.NewRecorder()
	router.ServeHTTP(rrStatus, reqStatus)

	if rrStatus.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from status update, got %d: %s", rrStatus.Code, rrStatus.Body.String())
	}

	// 4. Get Ticket Details (including comments)
	reqDetails := httptest.NewRequest(http.MethodGet, "/tickets/"+created.ID.String(), nil)
	reqDetails = reqDetails.WithContext(authctx.WithIdentity(reqDetails.Context(), testAuth))
	rrDetails := httptest.NewRecorder()
	router.ServeHTTP(rrDetails, reqDetails)

	if rrDetails.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from ticket details, got %d", rrDetails.Code)
	}
}
