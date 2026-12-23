package support

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/redis/go-redis/v9"
)

const redisSupportChannel = "invostar:support:events"

// WSEvent is the envelope broadcast over Redis Pub/Sub and WebSockets.
type WSEvent struct {
	Type           string     `json:"type"` // chat:message:receive, chat:typing:indicator, user:presence:update, ticket:status:changed
	OrganizationID uuid.UUID  `json:"organization_id"`
	ChannelID      *uuid.UUID `json:"channel_id,omitempty"`
	TicketID       *uuid.UUID `json:"ticket_id,omitempty"`
	Payload        any        `json:"payload"`
	// Private events reach Members only. Both travel over Redis and are stripped before a client
	// sees the event.
	Private bool        `json:"private,omitempty"`
	Members []uuid.UUID `json:"members,omitempty"`
}

type wsClient struct {
	orgID  uuid.UUID
	userID uuid.UUID
	conn   *websocket.Conn
	send   chan []byte
}

// Hub manages active WebSocket connections per organization and bridges Redis Pub/Sub.
type Hub struct {
	mu      sync.RWMutex
	clients map[uuid.UUID]map[*wsClient]struct{}
	redis   *redis.Client
}

func NewHub(rdb *redis.Client) *Hub {
	return &Hub{
		clients: make(map[uuid.UUID]map[*wsClient]struct{}),
		redis:   rdb,
	}
}

func (h *Hub) SetRedis(rdb *redis.Client) {
	h.mu.Lock()
	h.redis = rdb
	h.mu.Unlock()
}

// StartSubscriber listens on Redis Pub/Sub until ctx is cancelled.
func (h *Hub) StartSubscriber(ctx context.Context) {
	h.mu.RLock()
	rdb := h.redis
	h.mu.RUnlock()
	if rdb == nil {
		return
	}

	pubsub := rdb.Subscribe(ctx, redisSupportChannel)
	go func() {
		defer pubsub.Close()
		ch := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				var ev WSEvent
				if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil {
					continue
				}
				h.dispatchLocal(ev)
			}
		}
	}()
}

// Broadcast publishes an event to Redis Pub/Sub (or dispatches locally if Redis is not wired).
func (h *Hub) Broadcast(ctx context.Context, ev WSEvent) {
	h.mu.RLock()
	rdb := h.redis
	h.mu.RUnlock()

	if rdb != nil {
		if raw, err := json.Marshal(ev); err == nil {
			if err := rdb.Publish(ctx, redisSupportChannel, raw).Err(); err == nil {
				return
			}
		}
	}
	h.dispatchLocal(ev)
}

func (h *Hub) dispatchLocal(ev WSEvent) {
	members := make(map[uuid.UUID]bool, len(ev.Members))
	for _, id := range ev.Members {
		members[id] = true
	}
	private := ev.Private
	ev.Private, ev.Members = false, nil
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	h.mu.RLock()
	orgClients := h.clients[ev.OrganizationID]
	targets := make([]*wsClient, 0, len(orgClients))
	for c := range orgClients {
		if private && !members[c.userID] {
			continue
		}
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	for _, c := range targets {
		select {
		case c.send <- raw:
		default:
			// Slow consumer; drop frame rather than blocking hub.
		}
	}
}

func (h *Hub) register(c *wsClient) {
	h.mu.Lock()
	if h.clients[c.orgID] == nil {
		h.clients[c.orgID] = make(map[*wsClient]struct{})
	}
	h.clients[c.orgID][c] = struct{}{}
	h.mu.Unlock()
}

func (h *Hub) unregister(c *wsClient) {
	h.mu.Lock()
	if m := h.clients[c.orgID]; m != nil {
		delete(m, c)
		if len(m) == 0 {
			delete(h.clients, c.orgID)
		}
	}
	h.mu.Unlock()
}

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// HandleWS upgrades to WebSocket on /api/v1/support/ws?token=<jwt>.
func (h *Handler) HandleWS(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("websocket upgrade failed", "error", err)
		return
	}

	client := &wsClient{
		orgID:  id.OrganizationID,
		userID: id.UserID,
		conn:   conn,
		send:   make(chan []byte, 64),
	}
	h.hub.register(client)

	h.hub.Broadcast(r.Context(), WSEvent{
		Type:           "user:presence:update",
		OrganizationID: id.OrganizationID,
		Payload: map[string]any{
			"user_id": id.UserID,
			"status":  "online",
		},
	})

	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case msg, open := <-client.send:
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if !open {
					_ = conn.WriteMessage(websocket.CloseMessage, []byte{})
					return
				}
				if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
					return
				}
			case <-ticker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			}
		}
	}()

	defer func() {
		h.hub.unregister(client)
		close(client.send)
		_ = conn.Close()
		h.hub.Broadcast(context.Background(), WSEvent{
			Type:           "user:presence:update",
			OrganizationID: id.OrganizationID,
			Payload: map[string]any{
				"user_id": id.UserID,
				"status":  "offline",
			},
		})
	}()

	conn.SetReadLimit(16 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			break
		}
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		var incoming struct {
			Type      string     `json:"type"`
			ChannelID *uuid.UUID `json:"channel_id,omitempty"`
			IsTyping  bool       `json:"is_typing"`
		}
		if json.Unmarshal(raw, &incoming) == nil && incoming.Type == "chat:typing:indicator" && incoming.ChannelID != nil {
			ctx := context.WithoutCancel(r.Context())
			ev := WSEvent{
				Type:           "chat:typing:indicator",
				OrganizationID: id.OrganizationID,
				ChannelID:      incoming.ChannelID,
				Payload: map[string]any{
					"user_id":   id.UserID,
					"is_typing": incoming.IsTyping,
				},
			}
			// The channel id is the client's claim: check it before passing the event on.
			if h.db != nil {
				ok, err := h.ensureChannelAccess(ctx, id.OrganizationID, *incoming.ChannelID, id.UserID)
				if err != nil || !ok {
					continue
				}
				if err := h.addressChannelEvent(ctx, &ev); err != nil {
					slog.Error("addressing typing event", "error", err, "channel_id", incoming.ChannelID)
					continue
				}
			}
			h.hub.Broadcast(ctx, ev)
		}
	}
	<-done
}
