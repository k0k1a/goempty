package db

import (
	"context"

	"goempty/internal/entity"

	"github.com/samber/lo"
)

// HelloRepository supplies greeting data to services.
type HelloRepository interface {
	GetGreeting(ctx context.Context, id int64) (*entity.Greeting, error)
	GetGreetings(ctx context.Context, ids []int64) (map[int64]*entity.Greeting, error)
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

// GetGreetings simulates a batch query over the same single row as GetGreeting.
func (r *HelloRepo) GetGreetings(_ context.Context, ids []int64) (map[int64]*entity.Greeting, error) {
	greetings := make(map[int64]*entity.Greeting)
	if lo.Contains(ids, 1) {
		greetings[1] = &entity.Greeting{ID: 1, Message: r.Hello()}
	}
	return greetings, nil
}
