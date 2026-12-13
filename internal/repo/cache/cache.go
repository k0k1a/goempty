// Package cache defines business cache contracts and their Redis implementations.
package cache

import (
	"context"
	"fmt"
)

// Cache uses the same business key for lookup, population and invalidation.
type Cache[K, V any] interface {
	fmt.Stringer

	// Get reports a miss as hit=false with no error. A read failure also has hit=false.
	Get(ctx context.Context, key K) (value V, hit bool, err error)
	Set(ctx context.Context, key K, value V) error
	Delete(ctx context.Context, key K) error
}
