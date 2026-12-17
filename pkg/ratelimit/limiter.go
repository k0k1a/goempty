// Package ratelimit shares request quotas across instances through Redis.
package ratelimit

import (
	"context"
	"errors"
	"fmt"

	"goempty/pkg/env"

	"github.com/redis/go-redis/v9"
)

// Factory creates limiters sharing the application's Redis client.
type Factory struct {
	client *redis.Client
	prefix string
}

func NewFactory(client *redis.Client) (*Factory, error) {
	if client == nil {
		return nil, errors.New("ratelimit: Redis client is required")
	}
	return &Factory{client: client, prefix: env.AppName() + ":" + env.Env() + ":ratelimit:v1:"}, nil
}

// NewLimiter validates the strategy and snapshots its configuration.
func (f *Factory) NewLimiter(strategy Strategy) (*Limiter, error) {
	if strategy == nil {
		return nil, errors.New("ratelimit: strategy is required")
	}
	r, err := strategy.build()
	if err != nil {
		return nil, err
	}
	return &Limiter{
		client: f.client,
		prefix: f.prefix + r.algorithm + ":",
		rule:   r,
	}, nil
}

// Limiter is safe for concurrent use. Create it with Factory.NewLimiter.
type Limiter struct {
	client *redis.Client
	prefix string
	rule   rule
}

// Allow consumes one unit for a key containing the rule scope and identity.
func (l *Limiter) Allow(ctx context.Context, key string) (bool, error) {
	if key == "" {
		return false, errors.New("ratelimit: key is required")
	}
	allowed, err := l.rule.script.Run(ctx, l.client, []string{l.prefix + key}, l.rule.args()...).Bool()
	if err != nil {
		return false, fmt.Errorf("ratelimit %s: %w", l.rule.algorithm, err)
	}
	return allowed, nil
}

// Strategy configures an algorithm for Factory.NewLimiter.
// Durations are truncated to milliseconds. Callers must keep counts and
// scaled bucket capacities within the exact integer range of Redis Lua.
type Strategy interface {
	build() (rule, error)
}

type rule struct {
	algorithm string
	script    *redis.Script
	args      func() []any
}

func staticRule(algorithm string, script *redis.Script, args ...any) rule {
	return rule{
		algorithm: algorithm,
		script:    script,
		args:      func() []any { return args },
	}
}
