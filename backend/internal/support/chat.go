package support

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
)

type CreateChannelRequest struct {
	Name          string      `json:"name"`
	ChannelType   ChannelType `json:"channel_type"` // branch, department, direct, transaction
	BranchID      *uuid.UUID  `json:"branch_id,omitempty"`
	TargetUserID  *uuid.UUID  `json:"target_user_id,omitempty"` // for 1-on-1 direct messages
	MemberIDs     []uuid.UUID `json:"member_ids,omitempty"`
	ReferenceType string      `json:"reference_type,omitempty"`
	ReferenceID   *uuid.UUID  `json:"reference_id,omitempty"`
	IsPrivate     bool        `json:"is_private"`
}

func (h *Handler) GetChannels(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		h.mockMu.RLock()
		defer h.mockMu.RUnlock()
		list := make([]*ChatChannel, 0, len(h.channels))
		for _, c := range h.channels {
			list = append(list, c)
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	orgID := getOrganizationID(r)
	userID := getUserID(r)
	ctx := r.Context()

	rows, err := h.db.Query(ctx, `
		SELECT cc.id, cc.branch_id, COALESCE(cc.name, ''), cc.channel_type,
		       COALESCE(cc.reference_type, ''), cc.reference_id, cc.is_private, cc.created_at,
		       COALESCE((
		           SELECT COUNT(*)::int
		           FROM chat_messages cm
		           WHERE cm.channel_id = cc.id
		             AND cm.sender_id <> $2
		             AND cm.created_at > COALESCE(ccm.last_read_at, '1970-01-01'::timestamptz)
		       ), 0) AS unread_count
		FROM chat_channels cc
		LEFT JOIN chat_channel_members ccm ON ccm.channel_id = cc.id AND ccm.user_id = $2
		WHERE cc.organization_id = $1
		  AND (cc.is_private = FALSE OR ccm.user_id IS NOT NULL)
		ORDER BY cc.created_at ASC
	`, orgID, userID)
	if err != nil {
		slog.Error("querying chat channels", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load chat channels")
		return
	}
	defer rows.Close()

	list := make([]*ChatChannel, 0)
	for rows.Next() {
		var c ChatChannel
		var cType string
		if err := rows.Scan(
			&c.ID, &c.BranchID, &c.Name, &cType,
			&c.ReferenceType, &c.ReferenceID, &c.IsPrivate, &c.CreatedAt, &c.UnreadCount,
		); err != nil {
			slog.Error("scanning chat channel", "error", err)
			continue
		}
		c.ChannelType = ChannelType(cType)
		list = append(list, &c)
	}

	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) CreateChannel(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}

	var req CreateChannelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body")
		return
	}

	switch req.ChannelType {
	case ChannelBranch, ChannelDepartment, ChannelDirect, ChannelTransaction:
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_CHANNEL_TYPE", "channel_type must be branch, department, direct, or transaction")
		return
	}

	orgID := getOrganizationID(r)
	userID := getUserID(r)
	ctx := r.Context()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start database transaction")
		return
	}
	defer tx.Rollback(ctx)

	name := strings.TrimSpace(req.Name)
	isPrivate := req.IsPrivate

	if req.ChannelType == ChannelDirect {
		if req.TargetUserID == nil || *req.TargetUserID == uuid.Nil {
			response.Error(w, http.StatusBadRequest, "TARGET_USER_REQUIRED", "target_user_id is required for direct messages")
			return
		}
		if *req.TargetUserID == userID || len(req.MemberIDs) > 0 {
			response.Error(w, http.StatusBadRequest, "INVALID_DIRECT_MEMBERS", "A direct message is between you and one other person")
			return
		}
		var targetName string
		err := tx.QueryRow(ctx, `SELECT full_name FROM users WHERE id = $1 AND organization_id = $2 AND is_active = TRUE`, *req.TargetUserID, orgID).Scan(&targetName)
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusUnprocessableEntity, "INVALID_REFERENCE", "The selected user does not exist in this organization")
			return
		}
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to validate target user")
			return
		}
		isPrivate = true
		if name == "" {
			name = "DM: " + targetName
		}

		// Reuse existing 1-on-1 DM channel between caller and target_user_id if one exists.
		var existing ChatChannel
		var cType string
		err = tx.QueryRow(ctx, `
			SELECT cc.id, cc.branch_id, COALESCE(cc.name, ''), cc.channel_type,
			       COALESCE(cc.reference_type, ''), cc.reference_id, cc.is_private, cc.created_at
			FROM chat_channels cc
			JOIN chat_channel_members m1 ON m1.channel_id = cc.id AND m1.user_id = $2
			JOIN chat_channel_members m2 ON m2.channel_id = cc.id AND m2.user_id = $3
			WHERE cc.organization_id = $1 AND cc.channel_type = 'direct'
			LIMIT 1
		`, orgID, userID, *req.TargetUserID).Scan(
			&existing.ID, &existing.BranchID, &existing.Name, &cType,
			&existing.ReferenceType, &existing.ReferenceID, &existing.IsPrivate, &existing.CreatedAt,
		)
		if err == nil {
			existing.ChannelType = ChannelType(cType)
			response.JSON(w, http.StatusOK, existing)
			return
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to check existing DM channel")
			return
		}
	} else {
		if req.ChannelType == ChannelTransaction {
			refType := strings.TrimSpace(req.ReferenceType)
			if refType == "" || req.ReferenceID == nil || *req.ReferenceID == uuid.Nil {
				response.Error(w, http.StatusBadRequest, "REFERENCE_REQUIRED", "reference_type and reference_id are required for transaction threads")
				return
			}
			var existing ChatChannel
			var cType string
			err = tx.QueryRow(ctx, `
				SELECT id, branch_id, COALESCE(name, ''), channel_type,
				       COALESCE(reference_type, ''), reference_id, is_private, created_at
				FROM chat_channels
				WHERE organization_id = $1 AND channel_type = 'transaction'
				  AND reference_type = $2 AND reference_id = $3
				LIMIT 1
			`, orgID, refType, *req.ReferenceID).Scan(
				&existing.ID, &existing.BranchID, &existing.Name, &cType,
				&existing.ReferenceType, &existing.ReferenceID, &existing.IsPrivate, &existing.CreatedAt,
			)
			if err == nil {
				if userID != uuid.Nil {
					_, _ = tx.Exec(ctx, `
						INSERT INTO chat_channel_members (channel_id, user_id, joined_at, last_read_at)
						VALUES ($1, $2, NOW(), NOW())
						ON CONFLICT (channel_id, user_id) DO NOTHING
					`, existing.ID, userID)
				}
				_ = tx.Commit(ctx)
				existing.ChannelType = ChannelType(cType)
				response.JSON(w, http.StatusOK, existing)
				return
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to check existing transaction thread")
				return
			}
			if name == "" {
				name = "Thread: " + refType
			}
		} else if name == "" {
			response.Error(w, http.StatusBadRequest, "NAME_REQUIRED", "Channel name is required")
			return
		}
		if req.BranchID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM branches WHERE id = $1 AND organization_id = $2)`, *req.BranchID, orgID).Scan(&ok); err != nil || !ok {
				response.Error(w, http.StatusUnprocessableEntity, "INVALID_REFERENCE", "The selected branch does not exist")
				return
			}
		}
	}

	channelID := uuid.New()
	var createdAt time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO chat_channels (
			id, organization_id, branch_id, name, channel_type,
			reference_type, reference_id, is_private, created_at
		) VALUES (
			$1, $2, $3, $4, $5,
			NULLIF($6, ''), $7, $8, NOW()
		) RETURNING created_at
	`, channelID, orgID, req.BranchID, name, string(req.ChannelType),
		strings.TrimSpace(req.ReferenceType), req.ReferenceID, isPrivate).Scan(&createdAt)
	if err != nil {
		slog.Error("creating chat channel", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create chat channel")
		return
	}

	members := map[uuid.UUID]bool{}
	if userID != uuid.Nil {
		members[userID] = true
	}
	if req.TargetUserID != nil && *req.TargetUserID != uuid.Nil {
		members[*req.TargetUserID] = true
	}
	for _, mid := range req.MemberIDs {
		if mid == uuid.Nil || members[mid] {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND organization_id = $2 AND is_active = TRUE)`, mid, orgID).Scan(&ok); err != nil || !ok {
			response.Error(w, http.StatusUnprocessableEntity, "INVALID_REFERENCE", "A selected member does not exist in this organization")
			return
		}
		members[mid] = true
	}

	for mid := range members {
		if _, err := tx.Exec(ctx, `
			INSERT INTO chat_channel_members (channel_id, user_id, joined_at, last_read_at)
			VALUES ($1, $2, NOW(), NOW())
			ON CONFLICT (channel_id, user_id) DO NOTHING
		`, channelID, mid); err != nil {
			slog.Error("adding channel member", "error", err, "channel_id", channelID, "user_id", mid)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to add channel members")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit chat channel")
		return
	}

	response.JSON(w, http.StatusCreated, ChatChannel{
		ID:            channelID,
		BranchID:      req.BranchID,
		Name:          name,
		ChannelType:   req.ChannelType,
		ReferenceType: strings.TrimSpace(req.ReferenceType),
		ReferenceID:   req.ReferenceID,
		IsPrivate:     isPrivate,
		UnreadCount:   0,
		CreatedAt:     createdAt,
	})
}

func (h *Handler) ensureChannelAccess(ctx context.Context, orgID, channelID, userID uuid.UUID) (bool, error) {
	var isPrivate bool
	err := h.db.QueryRow(ctx, `SELECT is_private FROM chat_channels WHERE id = $1 AND organization_id = $2`, channelID, orgID).Scan(&isPrivate)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !isPrivate {
		return true, nil
	}
	var member bool
	if err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM chat_channel_members WHERE channel_id = $1 AND user_id = $2)`, channelID, userID).Scan(&member); err != nil {
		return false, err
	}
	return member, nil
}

// addressChannelEvent limits an event about a private channel to that channel's members.
func (h *Handler) addressChannelEvent(ctx context.Context, ev *WSEvent) error {
	return h.db.QueryRow(ctx, `
		SELECT cc.is_private, ARRAY(SELECT m.user_id FROM chat_channel_members m WHERE m.channel_id = cc.id)
		FROM chat_channels cc
		WHERE cc.id = $1 AND cc.organization_id = $2
	`, *ev.ChannelID, ev.OrganizationID).Scan(&ev.Private, &ev.Members)
}

func (h *Handler) GetChannelMessages(w http.ResponseWriter, r *http.Request) {
	channelID := chi.URLParam(r, "id")

	if h.db == nil {
		h.mockMu.RLock()
		defer h.mockMu.RUnlock()
		messages := h.channelMsgs[channelID]
		if messages == nil {
			messages = make([]*ChatMessage, 0)
		}
		response.JSON(w, http.StatusOK, messages)
		return
	}

	cID, err := uuid.Parse(channelID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_CHANNEL_ID", "Invalid channel UUID")
		return
	}

	orgID := getOrganizationID(r)
	userID := getUserID(r)
	ctx := r.Context()

	ok, err := h.ensureChannelAccess(ctx, orgID, cID, userID)
	if err != nil {
		slog.Error("checking channel access", "error", err, "channel_id", cID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to verify channel access")
		return
	}
	if !ok {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Chat channel not found")
		return
	}

	rows, err := h.db.Query(ctx, `
		SELECT cm.id, cm.channel_id, cm.sender_id, COALESCE(u.full_name, 'Staff'),
		       COALESCE((SELECT r.name FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id LIMIT 1), 'Staff'),
		       cm.message_text, COALESCE(cm.attachments, '[]'::jsonb), cm.created_at
		FROM chat_messages cm
		LEFT JOIN users u ON u.id = cm.sender_id
		WHERE cm.channel_id = $1
		ORDER BY cm.created_at ASC
	`, cID)
	if err != nil {
		slog.Error("querying channel messages", "error", err, "channel_id", cID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load channel messages")
		return
	}
	defer rows.Close()

	messages := make([]*ChatMessage, 0)
	for rows.Next() {
		var msg ChatMessage
		var attRaw []byte
		if err := rows.Scan(&msg.ID, &msg.ChannelID, &msg.SenderID, &msg.SenderName, &msg.SenderRole, &msg.MessageText, &attRaw, &msg.CreatedAt); err != nil {
			slog.Error("scanning channel message", "error", err)
			continue
		}
		if len(attRaw) > 0 {
			_ = json.Unmarshal(attRaw, &msg.Attachments)
		}
		if msg.Attachments == nil {
			msg.Attachments = []ChatAttachment{}
		}
		messages = append(messages, &msg)
	}

	response.JSON(w, http.StatusOK, messages)
}

func (h *Handler) SendChannelMessage(w http.ResponseWriter, r *http.Request) {
	channelID := chi.URLParam(r, "id")

	var req SendChatMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body: "+err.Error())
		return
	}
	if strings.TrimSpace(req.MessageText) == "" && len(req.Attachments) == 0 && strings.TrimSpace(req.Attachment) == "" {
		response.Error(w, http.StatusBadRequest, "EMPTY_MESSAGE", "message text or attachment is required")
		return
	}

	cID, err := uuid.Parse(channelID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_CHANNEL_ID", "invalid channel UUID")
		return
	}

	attachments := req.Attachments
	if len(attachments) == 0 && strings.TrimSpace(req.Attachment) != "" {
		attachments = []ChatAttachment{{Name: "Attachment", URL: strings.TrimSpace(req.Attachment)}}
	}
	if attachments == nil {
		attachments = []ChatAttachment{}
	}

	if h.db == nil {
		h.mockMu.Lock()
		defer h.mockMu.Unlock()
		msg := &ChatMessage{
			ID:          uuid.New(),
			ChannelID:   cID,
			SenderName:  req.SenderName,
			SenderRole:  req.SenderRole,
			MessageText: req.MessageText,
			Attachment:  req.Attachment,
			Attachments: attachments,
			CreatedAt:   time.Now(),
		}
		h.channelMsgs[channelID] = append(h.channelMsgs[channelID], msg)
		response.JSON(w, http.StatusCreated, msg)
		return
	}

	orgID := getOrganizationID(r)
	userID := getUserID(r)
	ctx := r.Context()

	ok, err := h.ensureChannelAccess(ctx, orgID, cID, userID)
	if err != nil {
		slog.Error("checking channel access", "error", err, "channel_id", cID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to verify channel access")
		return
	}
	if !ok {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Chat channel not found")
		return
	}

	senderID := userID
	var senderName string
	if senderID != uuid.Nil {
		_ = h.db.QueryRow(ctx, `SELECT full_name FROM users WHERE id = $1 AND organization_id = $2`, senderID, orgID).Scan(&senderName)
	}
	if senderName == "" {
		_ = h.db.QueryRow(ctx, `SELECT id, full_name FROM users WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&senderID, &senderName)
	}
	if senderName == "" {
		senderName = req.SenderName
	}

	attJSON, err := json.Marshal(attachments)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ATTACHMENTS", "Invalid attachments")
		return
	}

	now := time.Now().UTC()
	msgID := uuid.New()
	if _, err := h.db.Exec(ctx, `
		INSERT INTO chat_messages (
			id, channel_id, sender_id, message_text, attachments, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7)
	`, msgID, cID, senderID, req.MessageText, string(attJSON), now, now); err != nil {
		slog.Error("inserting chat message", "error", err, "channel_id", cID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to save chat message")
		return
	}

	// Sender has read up to their own message.
	if senderID != uuid.Nil {
		_, _ = h.db.Exec(ctx, `
			INSERT INTO chat_channel_members (channel_id, user_id, joined_at, last_read_at)
			VALUES ($1, $2, NOW(), $3)
			ON CONFLICT (channel_id, user_id) DO UPDATE SET last_read_at = EXCLUDED.last_read_at
		`, cID, senderID, now)
	}

	msg := &ChatMessage{
		ID:          msgID,
		ChannelID:   cID,
		SenderID:    senderID,
		SenderName:  senderName,
		SenderRole:  req.SenderRole,
		MessageText: req.MessageText,
		Attachment:  req.Attachment,
		Attachments: attachments,
		CreatedAt:   now,
	}
	ev := WSEvent{Type: "chat:message:receive", OrganizationID: orgID, ChannelID: &cID, Payload: msg}
	// The message is saved either way; without its audience it is not pushed.
	if err := h.addressChannelEvent(ctx, &ev); err != nil {
		slog.Error("addressing chat event", "error", err, "channel_id", cID)
	} else {
		h.hub.Broadcast(ctx, ev)
	}
	response.JSON(w, http.StatusCreated, msg)
}

func (h *Handler) MarkChannelRead(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.JSON(w, http.StatusOK, map[string]any{"unread_count": 0})
		return
	}

	cID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_CHANNEL_ID", "Invalid channel UUID")
		return
	}

	orgID := getOrganizationID(r)
	userID := getUserID(r)
	ctx := r.Context()

	ok, err := h.ensureChannelAccess(ctx, orgID, cID, userID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to verify channel access")
		return
	}
	if !ok {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Chat channel not found")
		return
	}

	if userID != uuid.Nil {
		if _, err := h.db.Exec(ctx, `
			INSERT INTO chat_channel_members (channel_id, user_id, joined_at, last_read_at)
			VALUES ($1, $2, NOW(), NOW())
			ON CONFLICT (channel_id, user_id) DO UPDATE SET last_read_at = NOW()
		`, cID, userID); err != nil {
			slog.Error("marking channel read", "error", err, "channel_id", cID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to mark channel read")
			return
		}
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"channel_id":   cID,
		"unread_count": 0,
	})
}
