package commands

import (
	"context"
	"time"
)

func (s *Service) HandleMQTT(ctx context.Context, machineID string, payload []byte, now time.Time) error {
	return s.HandleAck(ctx, machineID, payload, now)
}
