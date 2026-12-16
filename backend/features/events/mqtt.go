package events

import (
	"context"
	"fmt"
	"strings"
	"time"

	"iotbackend/features/realtime"
)

func (s *Service) HandleMQTT(ctx context.Context, site, machineID string, payload []byte, now time.Time) error {
	return s.Ingest(ctx, site, machineID, payload, now)
}

func (s *Service) HandleAvailabilityMQTT(ctx context.Context, site, machineID string, payload []byte, now time.Time) error {
	status := strings.ToLower(strings.TrimSpace(string(payload)))
	if status != "online" && status != "offline" {
		if strings.Contains(status, "offline") {
			status = "offline"
		} else if strings.Contains(status, "online") {
			status = "online"
		} else {
			return nil
		}
	}

	online := status == "online"
	machine, changed, err := s.machines.SetAvailability(ctx, site, machineID, online, now)
	if err != nil {
		return fmt.Errorf("availability update machine=%s: %w", machineID, err)
	}
	if !changed {
		return nil
	}

	if s.publisher != nil {
		s.publisher.Broadcast(realtime.Message{Type: "machine", Data: machine})
	}

	eventType := "MACHINE_OFFLINE"
	severity := "warning"
	if online {
		eventType = "MACHINE_ONLINE"
		severity = "info"
	}
	return s.Record(ctx, machine.ID, ServerEvent{
		EventID:  fmt.Sprintf("availability-%s-%d", machine.ID, now.UnixNano()),
		Type:     eventType,
		Cause:    "AVAILABILITY",
		Severity: severity,
	}, now)
}
