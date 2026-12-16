package realtime

import "context"

type Message struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type SnapshotFunc func(ctx context.Context, machineID string) (any, error)
