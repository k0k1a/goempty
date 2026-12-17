package ratelimit

import (
	_ "embed"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

//go:embed lua/sliding_log.lua
var slidingLogLua string
var slidingLogScript = redis.NewScript(slidingLogLua)

// SlidingLog counts successful admissions in (now-Window, now].
type SlidingLog struct {
	Limit  int64
	Window time.Duration
}

func (s SlidingLog) build() (rule, error) {
	if s.Limit <= 0 || s.Window < time.Millisecond {
		return rule{}, errors.New("ratelimit: invalid sliding log configuration")
	}
	windowMS := s.Window.Milliseconds()
	// Each admission needs a distinct member even for equal timestamps.
	return rule{
		algorithm: "sliding_log",
		script:    slidingLogScript,
		args: func() []any {
			return []any{s.Limit, windowMS, uuid.NewString()}
		},
	}, nil
}
