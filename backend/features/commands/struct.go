package commands

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrNotFound       = errors.New("command not found")
	ErrMachineOffline = errors.New("machine offline")
	ErrInvalidCommand = errors.New("invalid command")
	ErrPublish        = errors.New("publish command failed")
)

type Publisher interface {
	Publish(ctx context.Context, topic string, payload []byte, qos byte, retained bool) error
}

type Command struct {
	ID        string          `json:"id"`
	MachineID string          `json:"machineId"`
	Command   string          `json:"command"`
	Value     json.RawMessage `json:"value"`
	Status    string          `json:"status"`
	Reason    string          `json:"reason"`
	IssuedAt  time.Time       `json:"issuedAt"`
	ExpiresAt time.Time       `json:"expiresAt"`
	SentAt    *time.Time      `json:"sentAt,omitempty"`
	AckedAt   *time.Time      `json:"ackedAt,omitempty"`
	State     *string         `json:"state,omitempty"`
}

type CreateRequest struct {
	Command    string `json:"command"`
	Value      any    `json:"value"`
	TTLSeconds *int   `json:"ttlSeconds"`
}

type commandPayload struct {
	CommandID string `json:"command_id"`
	DeviceID  string `json:"device_id"`
	Command   string `json:"command"`
	Value     any    `json:"value"`
	Timestamp int64  `json:"timestamp"`
}
