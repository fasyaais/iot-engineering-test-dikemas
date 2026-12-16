package machines

import (
	"context"
	"log"
	"time"

	"iotbackend/features/realtime"
)

type OfflineEventRecorder interface {
	RecordMachineOffline(ctx context.Context, machineID string, at time.Time) error
}

func RunOfflineSweeper(ctx context.Context, service *Service, recorder OfflineEventRecorder,
	notifier realtime.Broadcaster, offlineAfter, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now().UTC()
			cutoff := now.Add(-offlineAfter)
			stale, err := service.MarkStaleOffline(ctx, cutoff)
			if err != nil {
				log.Printf("offline sweeper error: %v", err)
				continue
			}
			for _, machine := range stale {
				if notifier != nil {
					notifier.Broadcast(realtime.Message{Type: "machine", Data: machine})
				}
				_ = recorder.RecordMachineOffline(ctx, machine.ID, now)
				log.Printf("machine %s marked offline after %.0fs without telemetry", machine.ID,
					offlineAfter.Seconds())
			}
		}
	}
}
