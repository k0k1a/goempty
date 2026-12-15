package cache

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"goempty/pkg/async"
)

type batchStore struct {
	read    []int
	written map[int]int
	err     error
}

func (*batchStore) GetKey(id int) string { return "batch:" + strconv.Itoa(id) }
func (s *batchStore) GetMany(_ context.Context, keys []int) (map[int]int, error) {
	s.read = slices.Clone(keys)
	return map[int]int{1: 0, 9: 90}, s.err
}
func (s *batchStore) SetMany(_ context.Context, values map[int]int) error {
	s.written = values
	return s.err
}
func (*batchStore) DeleteMany(context.Context, []int) error { panic("unexpected delete") }

func TestBatchAside(t *testing.T) {
	s := &batchStore{}
	a := NewBatchAside(s)
	got, err := a.GetOrLoadMany(t.Context(), []int{1, 2, 1, 3, 2}, func(_ context.Context, keys []int) (map[int]int, error) {
		if !slices.Equal(keys, []int{2, 3}) {
			t.Fatalf("misses %v", keys)
		}
		return map[int]int{1: 10, 2: 20, 8: 80}, nil
	})
	if err != nil || !slices.Equal(s.read, []int{1, 2, 3}) || !maps.Equal(got, map[int]int{1: 0, 2: 20}) || !maps.Equal(s.written, map[int]int{2: 20}) {
		t.Fatalf("read %v, got %v, wrote %v, err %v", s.read, got, s.written, err)
	}
	for _, keys := range [][]int{nil, {1}} {
		got, err := a.GetOrLoadMany(t.Context(), keys, nil)
		if err != nil || len(got) != len(keys) {
			t.Fatalf("keys %v: %v, %v", keys, got, err)
		}
	}
}

func TestBatchFailures(t *testing.T) {
	s := &batchStore{err: errors.New("cache unavailable")}
	a := NewBatchAside(s)
	got, err := a.GetOrLoadMany(t.Context(), []int{1}, func(context.Context, []int) (map[int]int, error) { return map[int]int{1: 10}, nil })
	if err != nil || got[1] != 10 || s.written[1] != 10 {
		t.Fatalf("fallback %v, %v", got, err)
	}
	sourceErr := errors.New("load failed")
	s.err = nil
	s.written = nil
	got, err = a.GetOrLoadMany(t.Context(), []int{1, 2}, func(context.Context, []int) (map[int]int, error) { return nil, sourceErr })
	if !errors.Is(err, sourceErr) || got != nil || s.written != nil {
		t.Fatalf("failed load %v, %v", got, err)
	}
}

type refreshStore[V any] struct {
	mu        sync.Mutex
	entry     RefreshEntry[V]
	expiresAt time.Time
	readErr   error
	writes    int
}

func (*refreshStore[V]) GetKey(id int) string { return strconv.Itoa(id) }
func (s *refreshStore[V]) Get(context.Context, int) (RefreshEntry[V], bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.entry, s.readErr == nil && time.Now().Before(s.expiresAt), s.readErr
}
func (s *refreshStore[V]) Set(_ context.Context, _ int, v V) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.entry = RefreshEntry[V]{Value: v, RefreshAt: now.Add(time.Minute)}
	s.expiresAt = now.Add(2 * time.Minute)
	s.writes++
	return nil
}
func (*refreshStore[V]) Delete(context.Context, int) error { panic("unexpected delete") }

func TestAsyncRefresh(t *testing.T) {
	for _, name := range []string{"success", "failure"} {
		t.Run(name, func(t *testing.T) {
			pool, err := async.New(async.Config{Concurrency: 2})
			if err != nil {
				t.Fatal(err)
			}
			if err := pool.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
			defer pool.Stop(context.Background())
			store := &refreshStore[int]{}
			a := NewAsyncRefresh(store, pool)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			v, err := a.GetOrLoad(ctx, 1, func(context.Context, int) (int, error) { return 1, nil })
			if err != nil || v != 1 || store.writes != 1 || !store.entry.RefreshAt.After(time.Now()) {
				t.Fatalf("miss %d, %v, %+v", v, err, store)
			}
			if v, err := a.GetOrLoad(ctx, 1, nil); v != 1 || err != nil {
				t.Fatalf("fresh %d, %v", v, err)
			}
			store.entry.RefreshAt = time.Now().Add(-time.Minute)
			old, expiry := store.entry, store.expiresAt
			release := make(chan struct{})
			var calls atomic.Int32
			load := func(task context.Context, _ int) (int, error) {
				calls.Add(1)
				<-release
				if err := task.Err(); err != nil {
					t.Errorf("refresh canceled: %v", err)
				}
				if name == "failure" {
					return 0, errors.New("source unavailable")
				}
				return 2, nil
			}
			for range 2 {
				if v, err := a.GetOrLoad(ctx, 1, load); v != 1 || err != nil {
					t.Errorf("stale %d, %v", v, err)
				}
			}
			cancel()
			close(release)
			// Wait for the worker before stopping the pool, which cancels tasks.
			deadline := time.Now().Add(2 * time.Second)
			for {
				if _, busy := a.refreshing.Load(store.GetKey(1)); !busy {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("refresh stalled")
				}
				time.Sleep(time.Millisecond)
			}
			if err := pool.Stop(t.Context()); err != nil {
				t.Fatal(err)
			}
			if calls.Load() != 1 {
				t.Fatalf("loads %d", calls.Load())
			}
			if name == "failure" {
				if store.entry != old || store.expiresAt != expiry || store.writes != 1 {
					t.Fatalf("failed refresh extended entry %+v", store)
				}
			} else if store.entry.Value != 2 || store.writes != 2 || !store.entry.RefreshAt.After(time.Now()) {
				t.Fatalf("refresh %+v", store)
			}
		})
	}
}

func TestAsyncRefreshReadFailure(t *testing.T) {
	store := &refreshStore[int]{readErr: errors.New("cache unavailable")}
	a := NewAsyncRefresh(store, nil)
	got, err := a.GetOrLoad(t.Context(), 1, func(context.Context, int) (int, error) {
		return 42, nil
	})
	if err != nil || got != 42 || store.writes != 1 || store.entry.Value != 42 {
		t.Fatalf("fallback = %d, %v, store = %+v", got, err, store)
	}
}

func TestAsyncRefreshConcurrentMiss(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &refreshStore[int]{}
		a := NewAsyncRefresh(store, nil)
		release := make(chan struct{})
		var calls atomic.Int32
		load := func(context.Context, int) (int, error) {
			calls.Add(1)
			<-release
			return 42, nil
		}
		for range 2 {
			go func() {
				if v, err := a.GetOrLoad(t.Context(), 1, load); v != 42 || err != nil {
					t.Errorf("shared miss = %d, %v", v, err)
				}
			}()
		}
		synctest.Wait()
		close(release)
		synctest.Wait()
		if calls.Load() != 1 || store.writes != 1 {
			t.Fatalf("loads = %d, writes = %d", calls.Load(), store.writes)
		}
	})
}

func TestAsyncRefreshExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &refreshStore[any]{}
		a := NewAsyncRefresh(store, nil)
		ctx := t.Context()
		v, err := a.GetOrLoad(ctx, 1, func(context.Context, int) (any, error) { return nil, nil })
		if err != nil || v != nil || store.writes != 1 {
			t.Fatalf("empty result = %v, %v, writes = %d", v, err, store.writes)
		}
		time.Sleep(time.Until(store.expiresAt))
		v, err = a.GetOrLoad(ctx, 1, func(context.Context, int) (any, error) { return 42, nil })
		if err != nil || v != 42 || store.writes != 2 {
			t.Fatalf("expired result = %v, %v, writes = %d", v, err, store.writes)
		}
	})
}
