package middleware

import (
	"context"
	"time"

	"goempty/internal/controller/response"
	"goempty/internal/entity"
	"goempty/pkg/log"
	"goempty/pkg/ratelimit"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type RateLimitKeyFunc func(*gin.Context) string

// ByIP shares a quota across routes in scope. Only the peer address is trusted.
func ByIP(scope string) RateLimitKeyFunc {
	return func(c *gin.Context) string { return scope + ":ip:" + c.RemoteIP() }
}

// ByRouteIP separates methods and route templates, ignoring path parameter values.
func ByRouteIP() RateLimitKeyFunc {
	return func(c *gin.Context) string {
		return c.Request.Method + ":" + c.FullPath() + ":ip:" + c.RemoteIP()
	}
}

// RateLimit creates a token bucket at registration and shares quota by key.
func RateLimit(factory *ratelimit.Factory, keyFunc RateLimitKeyFunc) gin.HandlerFunc {
	// NewLimiter only validates these fixed values and performs no I/O.
	limiter, _ := factory.NewLimiter(ratelimit.TokenBucket{
		Rate:   10,
		Period: time.Second,
		Burst:  20,
	})

	return func(c *gin.Context) {
		ctx := c.Request.Context()
		check, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()

		allowed, err := limiter.Allow(check, keyFunc(c))
		if ctx.Err() != nil {
			c.Abort()
			return
		}
		if err != nil {
			log.Error(ctx, "HTTP rate limit check failed", zap.String("route", c.FullPath()), zap.Error(err))
			return
		}
		if !allowed {
			response.RespondError(c, entity.ErrRateLimited)
		}
	}
}
