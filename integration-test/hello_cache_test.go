package integration_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"goempty/internal/entity"
	"goempty/internal/repo/cache"
	"goempty/internal/repo/db"
	"goempty/internal/service"
	"goempty/pkg/redis"
)

func TestRedisHelloCache(t *testing.T) {
	addr := os.Getenv("GOEMPTY_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("GOEMPTY_TEST_REDIS_ADDR is not set")
	}
	// pkg/env reads the application identity at process startup. Give each run
	// its own namespace while keeping the demo's fixed greeting ID.
	if os.Getenv("GOEMPTY_CACHE_TEST_CHILD") != "1" {
		app := fmt.Sprintf("goempty-test-%d", time.Now().UnixNano())
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRedisHelloCache$")
		cmd.Env = append(os.Environ(), "GOEMPTY_CACHE_TEST_CHILD=1", "APP_NAME="+app, "ENV=integration")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("cache process: %v\n%s", err, output)
		}
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client, err := redis.New(ctx, redis.Config{Addr: addr, Username: os.Getenv("GOEMPTY_TEST_REDIS_USERNAME"), Password: os.Getenv("GOEMPTY_TEST_REDIS_PASSWORD")})
	if err != nil {
		t.Fatal("Redis initialization failed")
	}
	defer client.Close()
	key := os.Getenv("APP_NAME") + ":integration:greeting:v1:1"
	helloCache := cache.NewHelloCache(client)
	helloService := service.NewHelloService(db.NewHelloRepo(), nil, nil, helloCache, nil, nil)
	defer func() {
		if err := client.Del(ctx, key).Err(); err != nil {
			t.Error(err)
		}
	}()
	assertMiss := func() {
		t.Helper()
		if value, hit, err := helloCache.Get(ctx, 1); value != nil || hit || err != nil {
			t.Fatalf("expected cache miss, got %v, %t, %v", value, hit, err)
		}
	}
	checkFill := func() {
		t.Helper()
		want := entity.Greeting{ID: 1, Message: "hello"}
		got, err := helloService.GetGreeting(ctx, 1)
		if err != nil || got == nil || *got != want {
			t.Fatalf("lookup: %v, %v", got, err)
		}
		cached, hit, err := helloCache.Get(ctx, 1)
		if err != nil || !hit || cached == nil || *cached != want {
			t.Fatalf("cache: %v, %t, %v", cached, hit, err)
		}
		ttl, err := client.TTL(ctx, key).Result()
		if err != nil || ttl < 9*time.Minute || ttl > 10*time.Minute {
			t.Fatalf("TTL: %v, %v", ttl, err)
		}
	}
	assertMiss()
	checkFill()
	if err := client.Set(ctx, key, "{", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if value, hit, err := helloCache.Get(ctx, 1); value != nil || hit || err == nil {
		t.Fatalf("invalid JSON: %v, %t, %v", value, hit, err)
	}
	checkFill()
	if err := client.PExpire(ctx, key, time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	assertMiss()
	checkFill()
	if err := helloCache.Delete(ctx, 1); err != nil {
		t.Fatal(err)
	}
	assertMiss()
}
