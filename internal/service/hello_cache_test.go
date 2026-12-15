package service

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"goempty/internal/entity"
	"goempty/internal/repo/cache"
	"goempty/internal/repo/db"
)

type greetingCacheStub struct {
	values map[int64]*entity.Greeting
	writes int
}

func (*greetingCacheStub) GetKey(id int64) string { return "greeting:" + strconv.FormatInt(id, 10) }

func (c *greetingCacheStub) Get(_ context.Context, id int64) (*entity.Greeting, bool, error) {
	greeting, hit := c.values[id]
	return greeting, hit, nil
}

func (c *greetingCacheStub) Set(_ context.Context, id int64, greeting *entity.Greeting) error {
	c.values[id] = greeting
	c.writes++
	return nil
}

func (*greetingCacheStub) Delete(context.Context, int64) error { panic("unexpected deletion") }

func TestGetGreeting(t *testing.T) {
	helloCache := &greetingCacheStub{values: map[int64]*entity.Greeting{}}
	helloService := NewHelloService(db.NewHelloRepo(), nil, nil, cache.NewAside(helloCache), nil, nil)
	ctx := t.Context()
	got, err := helloService.GetGreeting(ctx, 1)
	if err != nil || got == nil || *got != (entity.Greeting{ID: 1, Message: "hello"}) {
		t.Fatalf("source = %v, %v", got, err)
	}
	if helloCache.values[1] != got {
		t.Fatal("greeting was not cached under its ID")
	}
	helloCache.values[1] = &entity.Greeting{ID: 1, Message: "cached"}
	if hit, err := helloService.GetGreeting(ctx, 1); err != nil || hit == nil || hit.Message != "cached" {
		t.Fatalf("hit = %v, %v", hit, err)
	}
	if _, err := helloService.GetGreeting(ctx, 2); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("missing greeting: %v", err)
	}
	if helloCache.writes != 1 {
		t.Fatalf("cache writes = %d, want 1", helloCache.writes)
	}
}
