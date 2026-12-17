package ratelimit

import (
	_ "embed"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed lua/fixed_window.lua
var fixedWindowLua string
var fixedWindowScript = redis.NewScript(fixedWindowLua)

// FixedWindow aligns windows to the Unix epoch with a fixed UTC offset.
// Use Window: 24*time.Hour and Offset: 8*time.Hour for midnight in UTC+8.
type FixedWindow struct {
	Limit  int64
	Window time.Duration
	Offset time.Duration
}

func (w FixedWindow) build() (rule, error) {
	if w.Limit <= 0 || w.Window < time.Millisecond {
		return rule{}, errors.New("ratelimit: invalid fixed window configuration")
	}
	return rule{
		algorithm: "fixed_window",
		script:    fixedWindowScript,
		args: func() []any {
			return []any{w.Limit, w.Window.Milliseconds(), w.Offset.Milliseconds()}
		},
	}, nil
}
