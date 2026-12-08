package realtime

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"my-ple-backend/middleware"
	"my-ple-backend/model"
)

type socketSession struct {
	id    string
	ready bool
}

type Hub struct {
	mu            sync.RWMutex
	broadcastMu   sync.Mutex
	connections   map[string]map[*websocket.Conn]socketSession
	allowedOrigin string
}

func NewHub(allowedOrigin string) *Hub {
	return &Hub{connections: make(map[string]map[*websocket.Conn]socketSession), allowedOrigin: allowedOrigin}
}

type socketSessions interface {
	middleware.SessionStore
	SessionActive(context.Context, string) (bool, error)
}

func (h *Hub) ServeHTTP(database socketSessions, w http.ResponseWriter, r *http.Request) {
	claims, expiresAt, err := middleware.Authenticated(r, database)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Layanan autentikasi tidak tersedia.", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "Autentikasi diperlukan.", http.StatusUnauthorized)
		return
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == h.allowedOrigin }}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { h.remove(claims.ID, conn); _ = conn.Close() }()
	if !h.add(r.Context(), database, claims.ID, claims.SessionID, conn) {
		return
	}
	expires := time.AfterFunc(time.Until(expiresAt), func() { _ = conn.Close() })
	defer expires.Stop()
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (h *Hub) CloseSession(sessionID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, connections := range h.connections {
		for conn, session := range connections {
			if session.id == sessionID {
				delete(connections, conn)
				_ = conn.Close()
			}
		}
	}
}

func (h *Hub) RecheckSessions(ctx context.Context, database socketSessions) {
	h.mu.RLock()
	sessions := make(map[string]bool)
	for _, connections := range h.connections {
		for _, session := range connections {
			sessions[session.id] = true
		}
	}
	h.mu.RUnlock()
	for id := range sessions {
		if active, err := database.SessionActive(ctx, id); err != nil || !active {
			h.CloseSession(id)
		}
	}
}

func (h *Hub) add(ctx context.Context, database socketSessions, userID, sessionID string, conn *websocket.Conn) bool {
	// Register before rechecking so a concurrent revocation cannot miss the new socket.
	h.mu.Lock()
	if h.connections[userID] == nil {
		h.connections[userID] = make(map[*websocket.Conn]socketSession)
	}
	h.connections[userID][conn] = socketSession{id: sessionID}
	h.mu.Unlock()
	active, err := database.SessionActive(ctx, sessionID)
	if err != nil || !active {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.connections[userID][conn]; !ok {
		return false
	}
	h.connections[userID][conn] = socketSession{id: sessionID, ready: true}
	return true
}

func (h *Hub) remove(userID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.connections[userID], conn)
	if len(h.connections[userID]) == 0 {
		delete(h.connections, userID)
	}
}

func (h *Hub) Broadcast(notification model.Notification, excludeUserID string) {
	if notification.Leave != nil || notification.EntityType == "leave_request" || notification.Workspace != nil || notification.Type == "workspace_task" || notification.Type == model.NotificationWorkItemAssigned {
		return
	}
	h.mu.RLock()
	userIDs := make([]string, 0, len(h.connections))
	for id := range h.connections {
		if id != excludeUserID {
			userIDs = append(userIDs, id)
		}
	}
	h.mu.RUnlock()
	h.SendEvent(userIDs, model.NotificationEvent{Event: "notification.created", Notification: notification})
}

func (h *Hub) SendEvent(userIDs []string, event any) {
	h.broadcastMu.Lock()
	defer h.broadcastMu.Unlock()
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	h.mu.RLock()
	targets := []*websocket.Conn{}
	for _, id := range userIDs {
		for c, session := range h.connections[id] {
			if session.ready {
				targets = append(targets, c)
			}
		}
	}
	h.mu.RUnlock()
	for _, c := range targets {
		_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := c.WriteMessage(websocket.TextMessage, payload); err != nil {
			_ = c.Close()
		}
		_ = c.SetWriteDeadline(time.Time{})
	}
}
