package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"goempty/pkg/ratelimit"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type rateLimitHook redis.ProcessHook

func (rateLimitHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (rateLimitHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (h rateLimitHook) ProcessHook(redis.ProcessHook) redis.ProcessHook { return redis.ProcessHook(h) }

func TestRateLimit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		proceed bool
	}{
		{"allow", true}, {"reject", false}, {"backend error", true}, {"timeout", true}, {"canceled", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := gin.New()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			client := redis.NewClient(&redis.Options{})
			t.Cleanup(func() { client.Close() })
			client.AddHook(rateLimitHook(func(checkCtx context.Context, cmd redis.Cmder) error {
				key := cmd.Args()[3].(string)
				if !strings.HasSuffix(key, ":token_bucket:GET:/hello/:id:ip:192.0.2.1") {
					t.Fatalf("unexpected key %q", key)
				}
				deadline, ok := checkCtx.Deadline()
				if !ok || time.Until(deadline) > 100*time.Millisecond {
					t.Fatal("missing check timeout")
				}
				switch tc.name {
				case "backend error":
					return errors.New("Redis unavailable")
				case "timeout":
					<-checkCtx.Done()
					return checkCtx.Err()
				case "canceled":
					cancel()
					return context.Canceled
				case "reject":
					cmd.(*redis.Cmd).SetVal(int64(0))
				default:
					cmd.(*redis.Cmd).SetVal(int64(1))
				}
				return nil
			}))
			factory, err := ratelimit.NewFactory(client)
			if err != nil {
				t.Fatal(err)
			}
			called := false
			handler := RateLimit(factory, ByRouteIP())
			engine.GET("/hello/:id", handler, func(c *gin.Context) { called = true; c.Status(http.StatusNoContent) })
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/hello/123", nil)
			req.Header.Set("X-Forwarded-For", "198.51.100.1")
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)
			if called != tc.proceed {
				t.Fatalf("handler called = %v", called)
			}
			if tc.name == "reject" {
				var body struct{ Code int }
				if rec.Code != 400 || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Code != 100007 {
					t.Fatalf("rejection %d %s", rec.Code, rec.Body)
				}
			}
		})
	}
}

func TestRateLimitGroup(t *testing.T) {
	client := redis.NewClient(&redis.Options{})
	t.Cleanup(func() { client.Close() })
	var keys []string
	client.AddHook(rateLimitHook(func(_ context.Context, cmd redis.Cmder) error {
		keys = append(keys, cmd.Args()[3].(string))
		cmd.(*redis.Cmd).SetVal(int64(1))
		return nil
	}))
	factory, err := ratelimit.NewFactory(client)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	group := engine.Group("/api", RateLimit(factory, ByIP("shared")))
	ok := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	group.GET("/items", ok)
	group.GET("/orders", ok)
	engine.GET("/health", ok)

	for _, path := range []string{"/api/items", "/api/orders", "/health"} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
	}
	if len(keys) != 2 || keys[0] != keys[1] || !strings.HasSuffix(keys[0], ":shared:ip:192.0.2.1") {
		t.Fatalf("unexpected group keys: %v", keys)
	}
}
