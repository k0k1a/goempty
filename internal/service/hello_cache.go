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

// GetGreetings loads only distinct misses and omits absent rows.
func (s *HelloService) GetGreetings(ctx context.Context, ids []int64) (map[int64]*entity.Greeting, error) {
	greetings, err := s.helloBatchCache.GetOrLoadMany(ctx, ids, s.helloRepo.GetGreetings)
	if err != nil {
		log.Error(ctx, "Query greetings failed", zap.Int("id_count", len(ids)), zap.Error(err))
	}
	return greetings, err
}

// GetGreetingWithRefresh serves a cached greeting while the shared pool refreshes it.
func (s *HelloService) GetGreetingWithRefresh(ctx context.Context, id int64) (*entity.Greeting, error) {
	greeting, err := s.helloRefreshCache.GetOrLoad(ctx, id, s.helloRepo.GetGreeting)
	if err != nil && !errors.Is(err, entity.ErrNotFound) {
		log.Error(ctx, "Query greeting failed", zap.Int64("id", id), zap.Error(err))
	}
	return greeting, err
}
