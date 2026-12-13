package service

import (
	"context"
	"errors"

	"goempty/internal/entity"
	"goempty/pkg/log"

	"go.uber.org/zap"
)

// GetGreeting uses Redis as a best-effort cache for the repository.
func (s *HelloService) GetGreeting(ctx context.Context, id int64) (*entity.Greeting, error) {
	greeting, err := s.helloCache.GetOrLoad(ctx, id, s.helloRepo.GetGreeting)
	if err != nil && !errors.Is(err, entity.ErrNotFound) {
		log.Error(ctx, "Query greeting failed", zap.Int64("id", id), zap.Error(err))
	}
	return greeting, err
}
