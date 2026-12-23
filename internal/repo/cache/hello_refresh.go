package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"goempty/internal/entity"
	"goempty/pkg/async"
	"goempty/pkg/env"

	"github.com/redis/go-redis/v9"
)

const greetingRefreshAfter = 5 * time.Minute

type HelloRefreshCache struct {
	redisClient *redis.Client
	prefix      string
}

func NewHelloRefreshCache(redisClient *redis.Client, pool *async.Pool) *AsyncRefresh[int64, *entity.Greeting] {
	return NewAsyncRefresh[int64, *entity.Greeting](&HelloRefreshCache{
		redisClient: redisClient,
		prefix:      env.AppName() + ":" + env.Env() + ":",
	}, pool)
}

func (c *HelloRefreshCache) GetKey(id int64) string {
	// v2 stores the refresh deadline alongside the greeting.
	return fmt.Sprintf("%sgreeting:v2:%d", c.prefix, id)
}

func (c *HelloRefreshCache) Get(ctx context.Context, id int64) (RefreshEntry[*entity.Greeting], bool, error) {
	var entry RefreshEntry[*entity.Greeting]
	data, err := c.redisClient.Get(ctx, c.GetKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return entry, false, nil
	}
	if err != nil {
		return entry, false, err
	}
	if err := json.Unmarshal(data, &entry); err != nil {
		return entry, false, err
	}
	if entry.Value == nil || entry.RefreshAt.IsZero() {
		return entry, false, errors.New("incomplete greeting refresh entry")
	}
	return entry, true, nil
}

func (c *HelloRefreshCache) Set(ctx context.Context, id int64, greeting *entity.Greeting) error {
	data, err := json.Marshal(RefreshEntry[*entity.Greeting]{
		Value:     greeting,
		RefreshAt: time.Now().Add(greetingRefreshAfter),
	})
	if err != nil {
		return err
	}
	return c.redisClient.Set(ctx, c.GetKey(id), data, greetingTTL).Err()
}

func (c *HelloRefreshCache) Delete(ctx context.Context, id int64) error {
	return c.redisClient.Del(ctx, c.GetKey(id)).Err()
}
