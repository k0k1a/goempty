package cache

import (
	"context"

	"goempty/pkg/log"

	"go.uber.org/zap"
)

// Aside shares a cache across queries without retaining request state.
type Aside[K, V any] struct {
	Cache[K, V]
}

// NewAside binds the cache once when constructing a service.
func NewAside[K, V any](c Cache[K, V]) *Aside[K, V] {
	return &Aside[K, V]{Cache: c}
}

// GetOrLoad loads on a miss or cache failure and caches every successful result.
// The key must include all query conditions that affect the result.
func (a *Aside[K, V]) GetOrLoad(ctx context.Context, key K, load func(context.Context, K) (V, error)) (V, error) {
	var zero V
	value, hit, err := a.Get(ctx, key)
	if hit {
		return value, nil
	}
	if err != nil {
		log.Error(ctx, "Read cache failed", zap.Stringer("cache", a), zap.Error(err))
	}

	value, err = load(ctx, key)
	if err != nil {
		return zero, err
	}

	if err := a.Set(ctx, key, value); err != nil {
		log.Error(ctx, "Write cache failed", zap.Stringer("cache", a), zap.Error(err))
	}
	return value, nil
}
