package cache

import (
	"context"
	"encoding/json"

	"goempty/internal/entity"
	"goempty/pkg/env"

	"github.com/redis/go-redis/v9"
	"github.com/samber/lo"
)

type HelloBatchCache struct {
	redisClient *redis.Client
	prefix      string
}

// NewHelloBatchCache shares the single-query key and value format.
func NewHelloBatchCache(redisClient *redis.Client) *BatchAside[int64, *entity.Greeting] {
	return NewBatchAside[int64, *entity.Greeting](&HelloBatchCache{
		redisClient: redisClient,
		prefix:      env.AppName() + ":" + env.Env() + ":",
	})
}

func (c *HelloBatchCache) GetKey(id int64) string {
	return greetingKey(c.prefix, id)
}

func (c *HelloBatchCache) keys(ids []int64) []string {
	return lo.Map(ids, func(id int64, _ int) string { return c.GetKey(id) })
}

func (c *HelloBatchCache) GetMany(ctx context.Context, ids []int64) (map[int64]*entity.Greeting, error) {
	values, err := c.redisClient.MGet(ctx, c.keys(ids)...).Result()
	if err != nil {
		return nil, err
	}
	hits := make(map[int64]*entity.Greeting, len(ids))
	for i, value := range values {
		if value == nil {
			continue
		}
		var greeting entity.Greeting
		if err := json.Unmarshal([]byte(value.(string)), &greeting); err != nil {
			return nil, err
		}
		hits[ids[i]] = &greeting
	}
	return hits, nil
}

func (c *HelloBatchCache) SetMany(ctx context.Context, greetings map[int64]*entity.Greeting) error {
	_, err := c.redisClient.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		for id, greeting := range greetings {
			data, err := json.Marshal(greeting)
			if err != nil {
				return err
			}
			pipe.Set(ctx, c.GetKey(id), data, greetingTTL)
		}
		return nil
	})
	return err
}

func (c *HelloBatchCache) DeleteMany(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return c.redisClient.Del(ctx, c.keys(ids)...).Err()
}
