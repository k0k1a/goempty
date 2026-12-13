package db

import (
	"context"

	"goempty/internal/entity"
)

// HelloRepository supplies greeting data to services.
type HelloRepository interface {
	GetGreeting(ctx context.Context, id int64) (*entity.Greeting, error)
	Hello() string
}

// HelloRepo supplies a fixed greeting without external storage.
type HelloRepo struct{}

// NewHelloRepo creates the greeting repository.
func NewHelloRepo() *HelloRepo {
	return &HelloRepo{}
}

// Hello returns the demo greeting.
func (r *HelloRepo) Hello() string {
	return "hello"
}

// GetGreeting simulates a data source with one record.
func (r *HelloRepo) GetGreeting(_ context.Context, id int64) (*entity.Greeting, error) {
	if id != 1 {
		return nil, entity.ErrNotFound
	}
	return &entity.Greeting{ID: id, Message: r.Hello()}, nil
}
