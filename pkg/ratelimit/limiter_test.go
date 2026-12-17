package ratelimit

import (
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func newTestFactory(t *testing.T) *Factory {
	t.Helper()
	client := redis.NewClient(&redis.Options{})
	t.Cleanup(func() { client.Close() })
	factory, err := NewFactory(client)
	if err != nil {
		t.Fatal(err)
	}
	return factory
}

func TestInvalidStrategies(t *testing.T) {
	factory := newTestFactory(t)
	for name, strategy := range map[string]Strategy{
		"missing strategy": nil,
		"zero rate":        TokenBucket{Period: time.Second, Burst: 1},
		"empty bucket":     TokenBucket{Rate: 1, Period: time.Second},
		"short period":     TokenBucket{Rate: 1, Period: time.Microsecond, Burst: 1},
		"zero limit":       SlidingLog{Window: time.Second},
		"short window":     SlidingLog{Limit: 1, Window: time.Microsecond},
		"negative limit":   FixedWindow{Limit: -1, Window: time.Hour},
		"zero window":      FixedWindow{Limit: 1},
	} {
		t.Run(name, func(t *testing.T) {
			if limiter, err := factory.NewLimiter(strategy); err == nil || limiter != nil {
				t.Error("accepted invalid rule")
			}
		})
	}
}

func TestStrategyBoundaries(t *testing.T) {
	factory := newTestFactory(t)
	for _, strategy := range []Strategy{
		TokenBucket{Rate: 1, Period: time.Millisecond, Burst: 1},
		FixedWindow{Limit: 1, Window: time.Millisecond, Offset: 24*time.Hour + time.Microsecond},
		SlidingLog{Limit: 1, Window: 1500 * time.Microsecond},
	} {
		if _, err := factory.NewLimiter(strategy); err != nil {
			t.Errorf("%T: %v", strategy, err)
		}
	}
}

func TestInvalidLimiterInputs(t *testing.T) {
	if _, err := NewFactory(nil); err == nil {
		t.Error("accepted nil client")
	}
	limiter, err := newTestFactory(t).NewLimiter(FixedWindow{Limit: 1, Window: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = limiter.Allow(t.Context(), ""); err == nil {
		t.Error("accepted empty key")
	}
}
