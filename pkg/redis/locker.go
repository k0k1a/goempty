package redis

import (
	"context"
	"errors"
	"time"

	"goempty/pkg/env"

	"github.com/bsm/redislock"
	goredis "github.com/redis/go-redis/v9"
)

// Locker acquires time-limited locks using a shared Redis client.
type Locker struct {
	client *redislock.Client
	prefix string
}

func NewLocker(client *goredis.Client) *Locker {
	return &Locker{
		client: redislock.New(client),
		prefix: env.AppName() + ":" + env.Env() + ":",
	}
}

// TryLock attempts once with an app- and environment-prefixed key. Redis releases it when ttl elapses.
func (l *Locker) TryLock(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	_, err := l.client.Obtain(ctx, l.prefix+key, ttl, &redislock.Options{RetryStrategy: redislock.NoRetry()})
	if errors.Is(err, redislock.ErrNotObtained) {
		return false, nil
	}
	return err == nil, err
}
