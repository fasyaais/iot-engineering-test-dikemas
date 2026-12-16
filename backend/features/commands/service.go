package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"iotbackend/features/machines"
	"iotbackend/features/realtime"

	"github.com/google/uuid"
)

type Service struct {
	repo       *Repository
	machines   *machines.Service
	publisher  Publisher
	notifier   realtime.Broadcaster
	topicRoot  string
	defaultTTL time.Duration
}

func NewService(repo *Repository, machinesService *machines.Service, publisher Publisher,
	topicRoot string, defaultTTL time.Duration, notifier realtime.Broadcaster) *Service {
	return &Service{
		repo:       repo,
		machines:   machinesService,
		publisher:  publisher,
		notifier:   notifier,
		topicRoot:  topicRoot,
		defaultTTL: defaultTTL,
	}
}

func (s *Service) broadcastCommand(command Command) {
	if s.notifier == nil {
		return
	}
	s.notifier.Broadcast(realtime.Message{Type: "command", Data: command})
}

func normalizeCommand(raw string) (string, bool) {
	normalized := strings.ToUpper(strings.TrimSpace(raw))
	switch normalized {
	case "START", "STOP", "RESET":
		return normalized, true
	default:
		return "", false
	}
}

func (s *Service) Create(ctx context.Context, machineID string, request CreateRequest) (Command, error) {
	commandName, ok := normalizeCommand(request.Command)
	if !ok {
		return Command{}, ErrInvalidCommand
	}

	ttl := s.defaultTTL
	if ttl <= 0 || ttl > 60*time.Second {
		ttl = 10 * time.Second
	}
	if request.TTLSeconds != nil {
		if *request.TTLSeconds < 1 || *request.TTLSeconds > 60 {
			return Command{}, ErrInvalidCommand
		}
		ttl = time.Duration(*request.TTLSeconds) * time.Second
	}

	machine, err := s.machines.Get(ctx, machineID)
	if err != nil {
		return Command{}, err
	}
	if !machine.Online {
		return Command{}, ErrMachineOffline
	}

	valueJSON, err := json.Marshal(request.Value)
	if err != nil {
		return Command{}, ErrInvalidCommand
	}

	id := uuid.NewString()
	now := time.Now().UTC().Truncate(time.Millisecond)
	expiresAt := now.Add(ttl)
	payloadBytes, err := json.Marshal(commandPayload{
		CommandID: id,
		DeviceID:  machineID,
		Command:   commandName,
		Value:     request.Value,
		Timestamp: now.Unix(),
	})
	if err != nil {
		return Command{}, fmt.Errorf("encode command payload: %w", err)
	}

	if err := s.repo.Insert(ctx, id, machineID, commandName, string(valueJSON),
		string(payloadBytes), now, expiresAt); err != nil {
		return Command{}, err
	}

	topic := s.commandTopic(machine.Site, machineID)
	if err := s.publisher.Publish(ctx, topic, payloadBytes, 1, false); err != nil {
		if markErr := s.repo.MarkFailed(ctx, id); markErr != nil {
			return Command{}, fmt.Errorf("%w: %v (mark failed: %v)", ErrPublish, err, markErr)
		}
		return Command{}, fmt.Errorf("%w: %v", ErrPublish, err)
	}

	sentAt := now
	if err := s.repo.MarkSent(ctx, id, sentAt); err != nil {
		return Command{}, err
	}

	command := Command{
		ID:        id,
		MachineID: machineID,
		Command:   commandName,
		Value:     json.RawMessage(valueJSON),
		Status:    "sent",
		Reason:    "",
		IssuedAt:  now,
		ExpiresAt: expiresAt,
		SentAt:    &sentAt,
	}
	s.broadcastCommand(command)
	return command, nil
}

func (s *Service) Get(ctx context.Context, commandID string) (Command, error) {
	if _, err := uuid.Parse(commandID); err != nil {
		return Command{}, ErrNotFound
	}
	return s.repo.Get(ctx, commandID)
}

func (s *Service) ListByMachine(ctx context.Context, machineID string, limit int) ([]Command, error) {
	if _, err := s.machines.Get(ctx, machineID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.ListByMachine(ctx, machineID, limit)
}

func (s *Service) HandleAck(ctx context.Context, machineID string, raw []byte, receivedAt time.Time) error {
	var ack struct {
		CommandID    string `json:"command_id"`
		DeviceID     string `json:"device_id"`
		Status       string `json:"status"`
		Reason       string `json:"reason"`
		DeviceStatus string `json:"device_status"`
	}
	if err := json.Unmarshal(raw, &ack); err != nil {
		return fmt.Errorf("decode ack: %w", err)
	}
	if ack.CommandID == "" {
		return fmt.Errorf("ack missing command_id")
	}
	if _, err := uuid.Parse(ack.CommandID); err != nil {
		return fmt.Errorf("ack invalid command_id: %w", err)
	}
	if ack.DeviceID != "" && ack.DeviceID != machineID {
		return fmt.Errorf("ack device mismatch: topic=%s payload=%s", machineID, ack.DeviceID)
	}
	status := strings.ToLower(strings.TrimSpace(ack.Status))
	if status != "executed" && status != "rejected" {
		return fmt.Errorf("unknown ack status %q", ack.Status)
	}

	changed, err := s.repo.UpdateAck(ctx, ack.CommandID, machineID, status, ack.Reason, ack.DeviceStatus, receivedAt)
	if err != nil {
		return err
	}
	if changed && s.notifier != nil {
		if command, err := s.repo.Get(ctx, ack.CommandID); err == nil {
			s.broadcastCommand(command)
		}
	}
	return nil
}

func (s *Service) commandTopic(site, machineID string) string {
	return s.topicRoot + "/" + site + "/" + machineID + "/command"
}
