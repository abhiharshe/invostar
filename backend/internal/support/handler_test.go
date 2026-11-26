package support

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSupportHandlerMock(t *testing.T) {
	h := NewHandler(nil)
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

	// 5. Channels
	reqChan := httptest.NewRequest(http.MethodGet, "/channels", nil)
	rrChan := httptest.NewRecorder()
	router.ServeHTTP(rrChan, reqChan)
	if rrChan.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from get channels, got %d", rrChan.Code)
	}

	// 6. Send Channel Message
	msgReq := SendChatMessageRequest{
		SenderName:  "Marcus Vance",
		SenderRole:  "Manager",
		MessageText: "Hello team",
	}
	mBody, _ := json.Marshal(msgReq)
	reqMsg := httptest.NewRequest(http.MethodPost, "/channels/91000000-0000-0000-0000-000000000001/messages", bytes.NewReader(mBody))
	rrMsg := httptest.NewRecorder()
	router.ServeHTTP(rrMsg, reqMsg)
	if rrMsg.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from send message, got %d", rrMsg.Code)
	}
}

func TestSupportPostgresIntegration(t *testing.T) {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "postgres://ninethree:@localhost:5432/db_invostar?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Skipf("skipping Postgres integration test: pool error: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("skipping Postgres integration test: ping failed: %v", err)
	}

	var orgID, branchID, userID uuid.UUID
	err = pool.QueryRow(ctx, "SELECT id FROM organizations LIMIT 1").Scan(&orgID)
	if err != nil {
		t.Skipf("skipping Postgres integration test: no organizations found: %v", err)
	}
	_ = pool.QueryRow(ctx, "SELECT id FROM branches WHERE organization_id = $1 LIMIT 1", orgID).Scan(&branchID)
	_ = pool.QueryRow(ctx, "SELECT id FROM users WHERE organization_id = $1 LIMIT 1", orgID).Scan(&userID)

	// Ensure a chat channel exists in DB for this org
	channelID := uuid.New()
	_, _ = pool.Exec(ctx, `
		INSERT INTO chat_channels (id, organization_id, branch_id, name, channel_type)
		VALUES ($1, $2, $3, '#general-support', 'branch')
		ON CONFLICT DO NOTHING
	`, channelID, orgID, branchID)

	h := NewHandler(pool)
	router := h.Routes()

	testAuth := authctx.Identity{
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

	// 5. Send message in chat channel
	msgReq := SendChatMessageRequest{
		SenderName:  "Test Staff",
		SenderRole:  "Admin",
		MessageText: "Postgres live channel message",
	}
	mBody, _ := json.Marshal(msgReq)
	reqMsg := httptest.NewRequest(http.MethodPost, "/channels/"+channelID.String()+"/messages", bytes.NewReader(mBody))
	reqMsg = reqMsg.WithContext(authctx.WithIdentity(reqMsg.Context(), testAuth))
	rrMsg := httptest.NewRecorder()
	router.ServeHTTP(rrMsg, reqMsg)

	if rrMsg.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from send message, got %d: %s", rrMsg.Code, rrMsg.Body.String())
	}

	// 6. Get channel messages
	reqHistory := httptest.NewRequest(http.MethodGet, "/channels/"+channelID.String()+"/messages", nil)
	reqHistory = reqHistory.WithContext(authctx.WithIdentity(reqHistory.Context(), testAuth))
	rrHistory := httptest.NewRecorder()
	router.ServeHTTP(rrHistory, reqHistory)

	if rrHistory.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from channel messages, got %d", rrHistory.Code)
	}
}
