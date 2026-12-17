package ratelimit

import (
	_ "embed"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed lua/token_bucket.lua
var tokenBucketLua string
var tokenBucketScript = redis.NewScript(tokenBucketLua)

// TokenBucket starts with Burst tokens and replenishes Rate tokens per Period.
type TokenBucket struct {
	Rate   int64
	Period time.Duration
	Burst  int64
}

func (b TokenBucket) build() (rule, error) {
	if b.Rate <= 0 || b.Period < time.Millisecond || b.Burst <= 0 {
		return rule{}, errors.New("ratelimit: invalid token bucket configuration")
	}
	// Scale tokens by the period in milliseconds to preserve fractional refills.
	unitsPerToken := b.Period.Milliseconds()
	return rule{
		algorithm: "token_bucket",
		script:    tokenBucketScript,
		args: func() []any {
			return []any{b.Rate, unitsPerToken, b.Burst * unitsPerToken}
		},
	}, nil
}
