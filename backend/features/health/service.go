package health

import (
	"context"
	"time"
)

type Service struct {
	db   Pinger
	mqtt Connectivity
}

func NewService(db Pinger, mqtt Connectivity) *Service {
	return &Service{db: db, mqtt: mqtt}
}

func (s *Service) Check(ctx context.Context) Status {
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := s.db.Ping(checkCtx); err != nil {
		return Status{
			Status:        "degraded",
			Database:      false,
			MQTTConnected: s.mqtt.IsConnected(),
		}
	}
	return Status{
		Status:        "ok",
		Database:      true,
		MQTTConnected: s.mqtt.IsConnected(),
	}
}
