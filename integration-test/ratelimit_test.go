package integration_test

import (
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"goempty/pkg/env"
	"goempty/pkg/ratelimit"
	"goempty/pkg/redis"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

func TestRedisRateLimit(t *testing.T) {
	addr := os.Getenv("GOEMPTY_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("GOEMPTY_TEST_REDIS_ADDR is not set")
	}
	ctx := t.Context()
	cfg := redis.Config{Addr: addr, Username: os.Getenv("GOEMPTY_TEST_REDIS_USERNAME"), Password: os.Getenv("GOEMPTY_TEST_REDIS_PASSWORD")}
	newClient := func(t *testing.T) *goredis.Client {
		t.Helper()
		redisClient, err := redis.New(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { redisClient.Close() })
		return redisClient
	}
	client := newClient(t)
	factory, err := ratelimit.NewFactory(client)
	if err != nil {
		t.Fatal(err)
	}
	build := func(t *testing.T, strategy ratelimit.Strategy) *ratelimit.Limiter {
		t.Helper()
		limiter, err := factory.NewLimiter(strategy)
		if err != nil {
			t.Fatal(err)
		}
		return limiter
	}
	newKey := func(t *testing.T, algorithm string) (string, string) {
		scope := "test:" + uuid.NewString()
		redisKey := env.AppName() + ":" + env.Env() + ":ratelimit:v1:" + algorithm + ":" + scope
		t.Cleanup(func() {
			if err := client.Del(ctx, redisKey).Err(); err != nil {
				t.Error(err)
			}
		})
		return scope, redisKey
	}
	check := func(t *testing.T, limiter *ratelimit.Limiter, scope string, want bool) {
		t.Helper()
		allowed, err := limiter.Allow(ctx, scope)
		if err != nil || allowed != want {
			t.Fatalf("Allow = %v, %v, want %v, nil", allowed, err, want)
		}
	}
	t.Run("token bucket", func(t *testing.T) {
		strategy := ratelimit.TokenBucket{Rate: 1, Period: time.Minute, Burst: 2}
		bucket := build(t, &strategy)
		strategy.Burst = 1 // Updating the original config must not affect the limiter.
		scope, bucketKey := newKey(t, "token_bucket")
		check(t, bucket, scope, true)
		check(t, bucket, scope, true)
		check(t, bucket, scope, false)
		otherScope, _ := newKey(t, "token_bucket")
		check(t, bucket, otherScope, true)
		check(t, bucket, scope, false)
		if ttl := client.PTTL(ctx, bucketKey).Val(); ttl <= 0 || ttl > 2*time.Minute {
			t.Fatalf("bucket TTL %v", ttl)
		}
		// Simulate 1.5 tokens, then another half to verify fractional carry.
		advanceRefill := func(elapsed time.Duration) {
			t.Helper()
			if err := client.HIncrBy(ctx, bucketKey, "updated_at", -elapsed.Milliseconds()).Err(); err != nil {
				t.Fatal(err)
			}
		}
		advanceRefill(90 * time.Second)
		check(t, bucket, scope, true)
		check(t, bucket, scope, false)
		advanceRefill(30 * time.Second)
		check(t, bucket, scope, true)
		check(t, bucket, scope, false)
	})
	t.Run("fixed window", func(t *testing.T) {
		for _, offset := range []time.Duration{0, 8 * time.Hour, -5 * time.Hour} {
			fixedWindow := build(t, ratelimit.FixedWindow{Limit: 2, Window: 24 * time.Hour, Offset: offset})
			scope, windowKey := newKey(t, "fixed_window")
			check(t, fixedWindow, scope, true)
			check(t, fixedWindow, scope, true)
			check(t, fixedWindow, scope, false)
			now, err := client.Time(ctx).Result()
			if err != nil {
				t.Fatal(err)
			}
			wantTTL := 24*time.Hour - now.Add(offset).Sub(now.Add(offset).Truncate(24*time.Hour))
			ttl := client.PTTL(ctx, windowKey).Val()
			if ttl < wantTTL-time.Second || ttl > wantTTL+time.Second {
				t.Fatalf("offset %v: TTL %v want %v", offset, ttl, wantTTL)
			}
		}
	})
	t.Run("fixed window reset", func(t *testing.T) {
		fixedWindow := build(t, ratelimit.FixedWindow{Limit: 1, Window: time.Hour})
		scope, windowKey := newKey(t, "fixed_window")
		check(t, fixedWindow, scope, true)
		check(t, fixedWindow, scope, false)
		// Force expiry in Redis without sleeping until the next hour.
		if expired, err := client.PExpire(ctx, windowKey, 0).Result(); err != nil || !expired {
			t.Fatalf("expire = %v, %v", expired, err)
		}
		check(t, fixedWindow, scope, true)
	})
	t.Run("sliding log", func(t *testing.T) {
		scope, logKey := newKey(t, "sliding_log")
		strategy := ratelimit.SlidingLog{Limit: 100, Window: time.Minute}
		first := build(t, strategy)
		secondFactory, err := ratelimit.NewFactory(newClient(t))
		if err != nil {
			t.Fatal(err)
		}
		second, err := secondFactory.NewLimiter(strategy)
		if err != nil {
			t.Fatal(err)
		}
		limiters := []*ratelimit.Limiter{first, second}
		var wg sync.WaitGroup
		var allowedCount atomic.Int64
		for i := range 1000 {
			wg.Go(func() {
				allowed, err := limiters[i%2].Allow(ctx, scope)
				if err != nil {
					t.Error(err)
					return
				}
				if allowed {
					allowedCount.Add(1)
				}
			})
		}
		wg.Wait()
		if n := client.ZCard(ctx, logKey).Val(); n != 100 || allowedCount.Load() != 100 {
			t.Fatalf("admitted %d, records %d", allowedCount.Load(), n)
		}
		check(t, first, scope, false)
		if ttl := client.PTTL(ctx, logKey).Val(); ttl <= 0 || ttl > time.Minute {
			t.Fatalf("log TTL %v", ttl)
		}
		oldest, err := client.ZRange(ctx, logKey, 0, 0).Result()
		if err != nil {
			t.Fatal(err)
		}
		if err := client.ZAdd(ctx, logKey, goredis.Z{Member: oldest[0], Score: 0}).Err(); err != nil {
			t.Fatal(err)
		}
		check(t, first, scope, true)
		check(t, first, scope, false)
	})
}
