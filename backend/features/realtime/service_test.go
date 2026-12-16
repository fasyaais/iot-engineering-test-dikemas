package realtime

import (
	"encoding/json"
	"testing"
)

func TestHubBroadcastsToSubscribers(t *testing.T) {
	hub := NewHub()
	messages, unsubscribe := hub.Subscribe()
	defer unsubscribe()

	hub.Broadcast(Message{Type: "telemetry", Data: map[string]any{"sequence": 1}})

	raw := <-messages
	var decoded Message
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode message: %v", err)
	}
	if decoded.Type != "telemetry" {
		t.Fatalf("message type = %q, want telemetry", decoded.Type)
	}
}

func TestHubUnsubscribeStopsDelivery(t *testing.T) {
	hub := NewHub()
	messages, unsubscribe := hub.Subscribe()
	unsubscribe()

	hub.Broadcast(Message{Type: "event", Data: nil})

	if _, ok := <-messages; ok {
		t.Fatalf("expected subscribed channel to be closed after unsubscribe")
	}
}
