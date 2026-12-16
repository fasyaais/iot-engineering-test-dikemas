package machines

import (
	"context"
	"time"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Ensure(ctx context.Context, site, machineID string) error {
	return s.repo.Ensure(ctx, site, machineID)
}

func (s *Service) Touch(ctx context.Context, site, machineID string, at time.Time, snapshot []byte) error {
	return s.repo.Touch(ctx, site, machineID, at, snapshot)
}

func (s *Service) SetAvailability(ctx context.Context, site, machineID string, online bool, at time.Time) (Machine, bool, error) {
	return s.repo.SetAvailability(ctx, site, machineID, online, at)
}

func (s *Service) MarkStaleOffline(ctx context.Context, cutoff time.Time) ([]Machine, error) {
	return s.repo.MarkStaleOffline(ctx, cutoff)
}

func (s *Service) List(ctx context.Context) ([]Machine, error) {
	return s.repo.List(ctx)
}

func (s *Service) Get(ctx context.Context, machineID string) (Machine, error) {
	return s.repo.Get(ctx, machineID)
}
