package realtime

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/websocket/v2"
)

const (
	snapshotTimeout = 5 * time.Second
	keepAlivePeriod = 25 * time.Second
)

type Handler struct {
	hub      *Hub
	snapshot SnapshotFunc
}

func NewHandler(hub *Hub, snapshot SnapshotFunc) *Handler {
	return &Handler{hub: hub, snapshot: snapshot}
}

func (h *Handler) WebSocket() fiber.Handler {
	return websocket.New(func(conn *websocket.Conn) {
		defer conn.Close()

		machineID := conn.Query("machine")
		messages, unsubscribe := h.hub.Subscribe()
		defer unsubscribe()

		ctx, cancel := context.WithTimeout(context.Background(), snapshotTimeout)
		snapshot, err := h.snapshot(ctx, machineID)
		cancel()
		if err != nil {
			log.Printf("realtime snapshot error machine=%s: %v", machineID, err)
			_ = conn.WriteJSON(Message{
				Type: "error",
				Data: map[string]string{"error": "snapshot_failed"},
			})
			return
		}
		if err := conn.WriteJSON(Message{Type: "snapshot", Data: snapshot}); err != nil {
			return
		}

		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}()

		ping, _ := json.Marshal(Message{Type: "ping"})
		ticker := time.NewTicker(keepAlivePeriod)
		defer ticker.Stop()

		for {
			select {
			case raw, ok := <-messages:
				if !ok {
					return
				}
				if err := conn.WriteMessage(websocket.TextMessage, raw); err != nil {
					return
				}
			case <-ticker.C:
				if err := conn.WriteMessage(websocket.TextMessage, ping); err != nil {
					return
				}
			case <-done:
				return
			}
		}
	})
}
