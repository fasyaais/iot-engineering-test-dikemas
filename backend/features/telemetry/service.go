package telemetry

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

func decodePayload(raw []byte) (Payload, error) {
	var payload Payload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return Payload{}, fmt.Errorf("decode telemetry: %w", err)
	}
	if payload.DeviceID == "" {
		return Payload{}, fmt.Errorf("telemetry missing device_id")
	}
	if payload.DeviceStatus == "" {
		return Payload{}, fmt.Errorf("telemetry missing device_status")
	}
	return payload, nil
}

func deviceTime(ts *int64) *time.Time {
	if ts == nil || *ts <= 0 {
		return nil
	}
	t := time.Unix(*ts, 0).UTC()
	return &t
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

func (s *Service) Ingest(ctx context.Context, site, machineID string, raw []byte, receivedAt time.Time) error {
	payload, err := decodePayload(raw)
	if err != nil {
		return err
	}
	if payload.DeviceID != "" && payload.DeviceID != machineID {
		return fmt.Errorf("telemetry device mismatch: topic=%s payload=%s", machineID, payload.DeviceID)
	}

	deviceTS := deviceTime(payload.Timestamp)

	if err := s.machines.Touch(ctx, site, machineID, receivedAt, raw); err != nil {
		return err
	}

	inserted, err := s.repo.Insert(ctx, machineID, payload, deviceTS, receivedAt, raw)
	if err != nil {
		return err
	}

	s.broadcastMachine(ctx, machineID)
	if inserted && s.publisher != nil {
		s.publisher.Broadcast(realtime.Message{
			Type: "telemetry",
			Data: Sample{
				Sequence:     payload.Sequence,
				Timestamp:    deviceTS,
				ReceivedAt:   receivedAt,
				Vibration:    payload.Vibration,
				Current:      payload.Current,
				MotorStatus:  payload.MotorStatus,
				RelayStatus:  payload.RelayStatus,
				ValvePercent: payload.ValvePercent,
				AlarmStatus:  payload.AlarmStatus,
				OutputsOK:    payload.OutputsOK,
				DeviceStatus: payload.DeviceStatus,
			},
		})
	}
	return nil
}

func (s *Service) History(ctx context.Context, machineID string, limit int, from, to *time.Time) ([]Sample, error) {
	if _, err := s.machines.Get(ctx, machineID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 150
	}
	if limit > 1000 {
		limit = 1000
	}
	return s.repo.History(ctx, machineID, limit, from, to)
}
