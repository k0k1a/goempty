package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"goempty/internal/entity"
	"goempty/pkg/env"

	"github.com/redis/go-redis/v9"
)

const greetingTTL = 10 * time.Minute

type HelloCache interface {
	Cache[int64, *entity.Greeting]
}

type RedisHelloCache struct {
	redisClient *redis.Client
	prefix      string
}

func NewRedisHelloCache(redisClient *redis.Client) *RedisHelloCache {
	return &RedisHelloCache{
		redisClient: redisClient,
		prefix:      env.AppName() + ":" + env.Env(),
	}
}

func (c *RedisHelloCache) String() string {
	return "greeting"
}

func (c *RedisHelloCache) getKey(id int64) string {
	return fmt.Sprintf("%s:greeting:v1:%d", c.prefix, id)
}

func (c *RedisHelloCache) Get(ctx context.Context, id int64) (*entity.Greeting, bool, error) {
	data, err := c.redisClient.Get(ctx, c.getKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var greeting entity.Greeting
	if err := json.Unmarshal(data, &greeting); err != nil {
		return nil, false, err
	}
	return &greeting, true, nil
}

func (c *RedisHelloCache) Set(ctx context.Context, id int64, greeting *entity.Greeting) error {
	data, err := json.Marshal(greeting)
	if err != nil {
		return err
	}
	return c.redisClient.Set(ctx, c.getKey(id), data, greetingTTL).Err()
}

func (c *RedisHelloCache) Delete(ctx context.Context, id int64) error {
	return c.redisClient.Del(ctx, c.getKey(id)).Err()
}
