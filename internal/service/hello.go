package service

import (
	"goempty/internal/entity"
	"goempty/internal/repo/cache"
	"goempty/internal/repo/db"
	"goempty/internal/repo/publisher"
)

// HelloService provides greeting operations.
type HelloService struct {
	helloRepo             db.HelloRepository
	helloPublisher        HelloEventPublisher
	helloMessagePublisher publisher.HelloMessagePublisher
	helloCache            *cache.Aside[int64, *entity.Greeting]
	helloBatchCache       *cache.BatchAside[int64, *entity.Greeting]
	helloRefreshCache     *cache.AsyncRefresh[int64, *entity.Greeting]
}

// NewHelloService creates a service with its repository, cache and publishers.
func NewHelloService(
	helloRepo db.HelloRepository,
	helloPublisher HelloEventPublisher,
	helloMessagePublisher publisher.HelloMessagePublisher,
	helloCache *cache.Aside[int64, *entity.Greeting],
	helloBatchCache *cache.BatchAside[int64, *entity.Greeting],
	helloRefreshCache *cache.AsyncRefresh[int64, *entity.Greeting],
) *HelloService {
	return &HelloService{
		helloRepo:             helloRepo,
		helloPublisher:        helloPublisher,
		helloMessagePublisher: helloMessagePublisher,
		helloCache:            helloCache,
		helloBatchCache:       helloBatchCache,
		helloRefreshCache:     helloRefreshCache,
	}
}

// Hello returns the repository's greeting.
func (s *HelloService) Hello() string {
	return s.helloRepo.Hello()
}
