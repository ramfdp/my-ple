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
	send  chan []byte
}

type Hub struct {
	mu            sync.RWMutex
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
	send := make(chan []byte, 16)
	go func() {
		for payload := range send {
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				_ = conn.Close()
				return
			}
			_ = conn.SetWriteDeadline(time.Time{})
		}
	}()
	defer func() { h.remove(claims.ID, conn); _ = conn.Close() }()
	if !h.add(r.Context(), database, claims.ID, claims.SessionID, conn, send) {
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
	for userID, connections := range h.connections {
		for conn, session := range connections {
			if session.id == sessionID {
				delete(connections, conn)
				close(session.send)
				_ = conn.Close()
			}
		}
		if len(connections) == 0 {
			delete(h.connections, userID)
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

func (h *Hub) add(ctx context.Context, database socketSessions, userID, sessionID string, conn *websocket.Conn, send chan []byte) bool {
	// Register before rechecking so a concurrent revocation cannot miss the new socket.
	h.mu.Lock()
	if h.connections[userID] == nil {
		h.connections[userID] = make(map[*websocket.Conn]socketSession)
	}
	h.connections[userID][conn] = socketSession{id: sessionID, send: send}
	h.mu.Unlock()
	active, err := database.SessionActive(ctx, sessionID)
	if err != nil || !active {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	session, ok := h.connections[userID][conn]
	if !ok {
		return false
	}
	session.ready = true
	h.connections[userID][conn] = session
	return true
}

func (h *Hub) remove(userID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if session, ok := h.connections[userID][conn]; ok {
		delete(h.connections[userID], conn)
		close(session.send)
	}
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
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, id := range userIDs {
		for c, session := range h.connections[id] {
			if !session.ready {
				continue
			}
			select {
			case session.send <- payload:
			default:
				_ = c.Close()
			}
		}
	}
}
