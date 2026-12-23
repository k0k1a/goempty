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

type HelloCache struct {
	redisClient *redis.Client
	prefix      string
}

func NewHelloCache(redisClient *redis.Client) *Aside[int64, *entity.Greeting] {
	return NewAside[int64, *entity.Greeting](&HelloCache{
		redisClient: redisClient,
		prefix:      env.AppName() + ":" + env.Env() + ":",
	})
}

func greetingKey(prefix string, id int64) string {
	return fmt.Sprintf("%sgreeting:v1:%d", prefix, id)
}

func (c *HelloCache) GetKey(id int64) string {
	return greetingKey(c.prefix, id)
}

func (c *HelloCache) Get(ctx context.Context, id int64) (*entity.Greeting, bool, error) {
	data, err := c.redisClient.Get(ctx, c.GetKey(id)).Bytes()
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

func (c *HelloCache) Set(ctx context.Context, id int64, greeting *entity.Greeting) error {
	data, err := json.Marshal(greeting)
	if err != nil {
		return err
	}
	return c.redisClient.Set(ctx, c.GetKey(id), data, greetingTTL).Err()
}

func (c *HelloCache) Delete(ctx context.Context, id int64) error {
	return c.redisClient.Del(ctx, c.GetKey(id)).Err()
}
