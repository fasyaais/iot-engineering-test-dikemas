package events

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"iotbackend/features/machines"
	"iotbackend/features/realtime"
)

type Service struct {
	repo      *Repository
	machines  *machines.Service
	publisher realtime.Broadcaster
}

func NewService(repo *Repository, machinesService *machines.Service, publisher realtime.Broadcaster) *Service {
	return &Service{repo: repo, machines: machinesService, publisher: publisher}
}

func (s *Service) broadcastMachine(ctx context.Context, machineID string) {
	if s.publisher == nil {
		return
	}
	machine, err := s.machines.Get(ctx, machineID)
	if err != nil {
		return
	}
	s.publisher.Broadcast(realtime.Message{Type: "machine", Data: machine})
}

func (s *Service) broadcastEvent(event Event) {
	if s.publisher == nil {
		return
	}
	s.publisher.Broadcast(realtime.Message{Type: "event", Data: event})
}

func (s *Service) Ingest(ctx context.Context, site, machineID string, raw []byte, receivedAt time.Time) error {
	var payload Payload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if payload.EventID == "" || payload.Type == "" {
		return fmt.Errorf("event missing eventId or type")
	}
	if payload.DeviceID != "" && payload.DeviceID != machineID {
		return fmt.Errorf("event device mismatch: topic=%s payload=%s", machineID, payload.DeviceID)
	}
	if err := s.machines.Ensure(ctx, site, machineID); err != nil {
		return err
	}

	var ts *time.Time
	if payload.TS != nil && *payload.TS > 0 {
		t := time.UnixMilli(*payload.TS).UTC()
		ts = &t
	}
	severity := payload.Severity
	if severity == "" {
		severity = "info"
	}

	inserted, err := s.repo.Insert(ctx, machineID, payload.EventID, ts, receivedAt,
		payload.Type, payload.Cause, severity, payload.Value, raw)
	if err != nil {
		return err
	}

	s.broadcastMachine(ctx, machineID)
	if inserted {
		eventTime := receivedAt
		if ts != nil {
			eventTime = *ts
		}
		s.broadcastEvent(Event{
			EventID:  payload.EventID,
			TS:       eventTime,
			Received: receivedAt,
			Type:     payload.Type,
			Cause:    payload.Cause,
			Severity: severity,
			Value:    payload.Value,
		})
	}
	return nil
}

func (s *Service) Record(ctx context.Context, machineID string, event ServerEvent, at time.Time) error {
	payload, err := json.Marshal(map[string]any{
		"schema":   1,
		"deviceId": machineID,
		"eventId":  event.EventID,
		"ts":       at.UnixMilli(),
		"type":     event.Type,
		"cause":    event.Cause,
		"severity": event.Severity,
		"value":    event.Value,
	})
	if err != nil {
		return fmt.Errorf("encode server event: %w", err)
	}
	inserted, err := s.repo.Insert(ctx, machineID, event.EventID, &at, at,
		event.Type, event.Cause, event.Severity, event.Value, payload)
	if err != nil {
		return err
	}
	if inserted {
		s.broadcastEvent(Event{
			EventID:  event.EventID,
			TS:       at,
			Received: at,
			Type:     event.Type,
			Cause:    event.Cause,
			Severity: event.Severity,
			Value:    event.Value,
		})
	}
	return nil
}

func (s *Service) RecordMachineOffline(ctx context.Context, machineID string, at time.Time) error {
	return s.Record(ctx, machineID, ServerEvent{
		EventID:  fmt.Sprintf("timeout-%s-%d", machineID, at.UnixNano()),
		Type:     "MACHINE_OFFLINE",
		Cause:    "HEARTBEAT_TIMEOUT",
		Severity: "warning",
	}, at)
}

func (s *Service) List(ctx context.Context, machineID string, limit int) ([]Event, error) {
	if _, err := s.machines.Get(ctx, machineID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	return s.repo.List(ctx, machineID, limit)
}
