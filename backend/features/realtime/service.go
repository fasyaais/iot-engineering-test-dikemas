package realtime

import (
	"encoding/json"
	"log"
	"sync"
)

type Broadcaster interface {
	Broadcast(msg Message)
}

type subscriber struct {
	messages chan []byte
}

type Hub struct {
	mu          sync.RWMutex
	subscribers map[*subscriber]struct{}
}

func NewHub() *Hub {
	return &Hub{subscribers: make(map[*subscriber]struct{})}
}

func (h *Hub) Subscribe() (<-chan []byte, func()) {
	sub := &subscriber{messages: make(chan []byte, 64)}
	h.mu.Lock()
	h.subscribers[sub] = struct{}{}
	h.mu.Unlock()

	return sub.messages, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.subscribers[sub]; !ok {
			return
		}
		delete(h.subscribers, sub)
		close(sub.messages)
	}
}

func (h *Hub) Broadcast(msg Message) {
	raw, err := json.Marshal(msg)
	if err != nil {
		log.Printf("realtime encode error type=%s: %v", msg.Type, err)
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	for sub := range h.subscribers {
		select {
		case sub.messages <- raw:
		default:
			log.Printf("realtime subscriber buffer full, dropping type=%s", msg.Type)
		}
	}
}
