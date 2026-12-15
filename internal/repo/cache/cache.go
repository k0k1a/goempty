// Package cache defines business cache contracts and their Redis implementations.
package cache

import (
	"context"
	"fmt"
	"maps"
	"sync"
	"time"

	"goempty/pkg/async"
	"goempty/pkg/log"

	"github.com/samber/lo"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

// Cache uses the same business key for lookup, population and invalidation.
type Cache[K, V any] interface {
	// GetKey returns the stable storage key used for deduplication and logging.
	// It must distinguish queries and contain no secrets or private data.
	GetKey(key K) string

	// Get reports a miss as hit=false with no error. A read failure also has hit=false.
	Get(ctx context.Context, key K) (value V, hit bool, err error)
	Set(ctx context.Context, key K, value V) error
	Delete(ctx context.Context, key K) error
}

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
		log.Error(ctx, "Read cache failed", zap.String("key", a.GetKey(key)), zap.Error(err))
	}

	value, err = load(ctx, key)
	if err != nil {
		return zero, err
	}

	if err := a.Set(ctx, key, value); err != nil {
		log.Error(ctx, "Write cache failed", zap.String("key", a.GetKey(key)), zap.Error(err))
	}
	return value, nil
}

// BatchCache returns hits by key, including valid zero values. On read
// failure the entire batch is treated as missing.
type BatchCache[K comparable, V any] interface {
	// GetKey returns the same log-safe storage key used by batch operations.
	GetKey(key K) string
	GetMany(context.Context, []K) (map[K]V, error)
	SetMany(context.Context, map[K]V) error
	DeleteMany(context.Context, []K) error
}

type BatchAside[K comparable, V any] struct {
	BatchCache[K, V]
}

func NewBatchAside[K comparable, V any](c BatchCache[K, V]) *BatchAside[K, V] {
	return &BatchAside[K, V]{BatchCache: c}
}

// GetOrLoadMany loads distinct misses once, in first-request order. Missing
// source rows stay absent. A source error fails the query without a partial result.
func (a *BatchAside[K, V]) GetOrLoadMany(ctx context.Context, keys []K, load func(context.Context, []K) (map[K]V, error)) (map[K]V, error) {
	if len(keys) == 0 {
		return map[K]V{}, nil
	}

	unique := lo.Uniq(keys)
	hits, err := a.GetMany(ctx, unique)
	if err != nil {
		log.Error(ctx, "Read cache batch failed", zap.Int("key_count", len(unique)), zap.Error(err))
		hits = nil
	}

	result := lo.PickByKeys(hits, unique)
	missing := lo.Filter(unique, func(key K, _ int) bool {
		_, hit := hits[key]
		return !hit
	})
	if len(missing) == 0 {
		return result, nil
	}
	values, err := load(ctx, missing)
	if err != nil {
		return nil, err
	}

	fill := lo.PickByKeys(values, missing)
	if len(fill) > 0 {
		if err := a.SetMany(ctx, fill); err != nil {
			log.Error(ctx, "Write cache batch failed", zap.Int("key_count", len(fill)), zap.Error(err))
		}
		maps.Copy(result, fill)
	}
	return result, nil
}

// RefreshEntry is stored with the value under the backend's normal TTL.
// Use a distinct key version when switching from a plain value.
type RefreshEntry[V any] struct {
	Value     V
	RefreshAt time.Time
}

// RefreshCache sets both RefreshAt and the physical TTL on each write.
// RefreshAt must precede expiry. Expired entries and read failures report hit=false.
type RefreshCache[K, V any] interface {
	GetKey(key K) string
	Get(ctx context.Context, key K) (entry RefreshEntry[V], hit bool, err error)
	Set(ctx context.Context, key K, value V) error
	Delete(ctx context.Context, key K) error
}

// AsyncRefresh serves hits until physical expiry. It coordinates loads only
// within this instance and does not serialize invalidation with in-flight writes.
type AsyncRefresh[K, V any] struct {
	RefreshCache[K, V]
	pool       *async.Pool
	refreshing sync.Map
	group      singleflight.Group
}

func NewAsyncRefresh[K, V any](c RefreshCache[K, V], pool *async.Pool) *AsyncRefresh[K, V] {
	return &AsyncRefresh[K, V]{RefreshCache: c, pool: pool}
}

// GetOrLoad may wait for a free worker to accept a refresh, but returns
// the cached value without waiting for the refresh to finish. Do not call
// from a worker of the same pool. The key and load callback must remain
// safe to use after the request ends.
// Concurrent misses wait for the first caller's load even if their own context expires.
func (a *AsyncRefresh[K, V]) GetOrLoad(ctx context.Context, key K, load func(context.Context, K) (V, error)) (V, error) {
	entry, hit, err := a.Get(ctx, key)
	if err == nil && hit {
		if !time.Now().Before(entry.RefreshAt) {
			a.refresh(ctx, key, load)
		}
		return entry.Value, nil
	}

	cacheKey := a.GetKey(key)
	if err != nil {
		log.Error(ctx, "Read cache failed", zap.String("key", cacheKey), zap.Error(err))
	}
	return a.populate(ctx, cacheKey, key, load)
}

func (a *AsyncRefresh[K, V]) refresh(ctx context.Context, key K, load func(context.Context, K) (V, error)) {
	cacheKey := a.GetKey(key)
	if _, busy := a.refreshing.LoadOrStore(cacheKey, struct{}{}); busy {
		return
	}
	err := a.pool.Submit(ctx, "cache.refresh", func(ctx context.Context) error {
		defer a.refreshing.Delete(cacheKey)
		if _, err := a.populate(ctx, cacheKey, key, load); err != nil {
			return fmt.Errorf("refresh cache key %q: %w", cacheKey, err)
		}
		return nil
	})
	if err != nil {
		a.refreshing.Delete(cacheKey)
		log.Error(ctx, "Submit cache refresh failed", zap.String("key", cacheKey), zap.Error(err))
	}
}

func (a *AsyncRefresh[K, V]) populate(ctx context.Context, cacheKey string, key K, load func(context.Context, K) (V, error)) (V, error) {
	result, err, _ := a.group.Do(cacheKey, func() (any, error) {
		value, err := load(ctx, key)
		if err != nil {
			return nil, err
		}
		if err := a.Set(ctx, key, value); err != nil {
			log.Error(ctx, "Write cache failed", zap.String("key", cacheKey), zap.Error(err))
		}
		// Preserve the type through singleflight even when V is a nil interface.
		return &value, nil
	})
	if err != nil {
		var zero V
		return zero, err
	}
	return *result.(*V), nil
}
