package scheduler

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"goempty/pkg/redis"

	"github.com/google/uuid"
)

func TestRedisLockedTaskAcrossSchedulers(t *testing.T) {
	addr := os.Getenv("GOEMPTY_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("GOEMPTY_TEST_REDIS_ADDR is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	prefix := "goempty:test:scheduler:" + uuid.NewString() + ":"
	newLocker := func() *redis.Locker {
		client, err := redis.New(ctx, redis.Config{
			Addr: addr, Username: os.Getenv("GOEMPTY_TEST_REDIS_USERNAME"),
			Password: os.Getenv("GOEMPTY_TEST_REDIS_PASSWORD"),
		})
		if err != nil {
			t.Fatal("Redis initialization failed; check the isolated test server")
		}
		t.Cleanup(func() {
			if err := redis.Close(client); err != nil {
				t.Error(err)
			}
		})
		return redis.NewLocker(client, prefix)
	}
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(release)
	const ttl = 2 * time.Second
	first, err := New(Config{Locker: newLocker(), LockTTL: ttl})
	if err != nil {
		t.Fatal(err)
	}
	second, err := New(Config{Locker: newLocker(), LockTTL: ttl})
	if err != nil {
		t.Fatal(err)
	}
	task := testTask{name: "shared", spec: "@every 1h", timeout: time.Second}
	task.run = func(ctx context.Context) error {
		close(entered)
		select {
		case <-release:
		case <-ctx.Done():
		}
		panic("test task panic")
	}
	if err := first.Register(task); err != nil {
		t.Fatal(err)
	}
	secondRuns := 0
	task.run = func(context.Context) error {
		secondRuns++
		return errors.New("test task failure")
	}
	if err := second.Register(task); err != nil {
		t.Fatal(err)
	}
	startTestScheduler(t, first, ctx)
	startTestScheduler(t, second, ctx)
	firstJob := first.cron.Entries()[0].Job
	secondJob := second.cron.Entries()[0].Job
	go func() { firstJob.Run(); close(finished) }()
	awaitSignal(t, entered)
	secondJob.Run()
	if secondRuns != 0 {
		t.Fatal("task ran while the other scheduler held its lock")
	}
	release <- struct{}{}
	awaitSignal(t, finished)
	secondJob.Run()
	if secondRuns != 0 {
		t.Fatal("task ran after the first task exited but before its lock expired")
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for secondRuns == 0 {
		select {
		case <-ctx.Done():
			t.Fatal("task did not run after the lock TTL elapsed")
		case <-ticker.C:
			secondJob.Run()
		}
	}
	secondJob.Run()
	if secondRuns != 1 {
		t.Fatal("task ran again immediately after returning an error")
	}
}

type failingLocker struct {
	t       *testing.T
	wantTTL time.Duration
}

func (l failingLocker) TryLock(ctx context.Context, name string, ttl time.Duration) (bool, error) {
	l.t.Helper()
	if _, ok := ctx.Deadline(); ok {
		l.t.Error("scheduler added a lock acquisition deadline")
	}
	if name != "locked" || ttl != l.wantTTL {
		l.t.Errorf("TryLock(%q, %s), want locked and %s", name, ttl, l.wantTTL)
	}
	return false, errors.New("Redis unavailable")
}

func TestLockedTaskSkipsOnAcquireError(t *testing.T) {
	const lockTTL = 3 * time.Second
	for _, tt := range []struct {
		name    string
		timeout time.Duration
		wantTTL time.Duration
	}{
		{name: "no task timeout", wantTTL: lockTTL},
		{name: "shorter task timeout", timeout: time.Second, wantTTL: lockTTL},
		{name: "longer task timeout", timeout: 5 * time.Second, wantTTL: 5 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := New(Config{Locker: failingLocker{t: t, wantTTL: tt.wantTTL}, LockTTL: lockTTL})
			if err != nil {
				t.Fatal(err)
			}
			task := testTask{name: "locked", spec: "@every 1h", timeout: tt.timeout, run: func(context.Context) error {
				t.Fatal("task ran without acquiring the lock")
				return nil
			}}
			if err := s.Register(task); err != nil {
				t.Fatal(err)
			}
			startTestScheduler(t, s, context.Background())
			s.cron.Entries()[0].Job.Run()
		})
	}
}
