package service

import (
	"goempty/internal/repo/db"
	"goempty/internal/repo/publisher"
)

// HelloService provides greeting operations.
type HelloService struct {
	helloRepo             db.HelloRepository
	helloPublisher        HelloEventPublisher
	helloMessagePublisher publisher.HelloMessagePublisher
}

// NewHelloService creates a service with its repository and publishers.
func NewHelloService(
	helloRepo db.HelloRepository,
	helloPublisher HelloEventPublisher,
	helloMessagePublisher publisher.HelloMessagePublisher,
) *HelloService {
	return &HelloService{
		helloRepo:             helloRepo,
		helloPublisher:        helloPublisher,
		helloMessagePublisher: helloMessagePublisher,
	}
}

// Hello returns the repository's greeting.
func (s *HelloService) Hello() string {
	return s.helloRepo.Hello()
}
