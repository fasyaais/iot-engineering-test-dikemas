package telemetry

import (
	"context"
	"time"
)

func (s *Service) HandleMQTT(ctx context.Context, site, machineID string, payload []byte, now time.Time) error {
	return s.Ingest(ctx, site, machineID, payload, now)
}
