package cache

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

type testCache[K comparable, V any] struct {
	values                       map[K]V
	readErr, writeErr, deleteErr error
	writes                       int
}

func (c *testCache[K, V]) String() string { return "test" }

func (c *testCache[K, V]) Get(_ context.Context, key K) (V, bool, error) {
	if c.readErr != nil {
		var zero V
		return zero, false, c.readErr
	}
	value, hit := c.values[key]
	return value, hit, nil
}

func (c *testCache[K, V]) Set(_ context.Context, key K, value V) error {
	c.writes++
	if c.writeErr != nil {
		return c.writeErr
	}
	c.values[key] = value
	return nil
}

func (c *testCache[K, V]) Delete(_ context.Context, key K) error {
	if c.deleteErr != nil {
		return c.deleteErr
	}
	delete(c.values, key)
	return nil
}

func TestAsideGetOrLoad(t *testing.T) {
	failure := errors.New("unavailable")
	for _, tc := range []struct {
		name                         string
		readErr, writeErr, sourceErr error
		wantErr                      error
		calls, writes                int
	}{
		{name: "miss then hit", calls: 1, writes: 1},
		{name: "read failure", readErr: failure, calls: 1, writes: 1},
		{name: "write failure", writeErr: failure, calls: 1, writes: 1},
		{name: "source failure", sourceErr: failure, wantErr: failure, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			dataCache := &testCache[string, int]{values: map[string]int{}, readErr: tc.readErr, writeErr: tc.writeErr}
			aside := NewAside(dataCache)
			calls := 0
			load := func(gotCtx context.Context, key string) (int, error) {
				calls++
				if gotCtx != ctx || key != "active" {
					t.Fatal("unexpected loader arguments")
				}
				return 7, tc.sourceErr
			}
			got, err := aside.GetOrLoad(ctx, "active", load)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if err != nil {
				if got != 0 {
					t.Fatalf("result on failure = %d", got)
				}
			} else {
				if got != 7 {
					t.Fatalf("got %d", got)
				}
				if tc.writeErr == nil {
					dataCache.readErr = nil
					hit, err := aside.GetOrLoad(ctx, "active", load)
					if err != nil || hit != got {
						t.Fatalf("hit = %d, %v", hit, err)
					}
				}
			}
			if calls != tc.calls || dataCache.writes != tc.writes {
				t.Fatalf("queries = %d, writes = %d", calls, dataCache.writes)
			}
		})
	}
}

func TestAsideCompositeKey(t *testing.T) {
	type query struct {
		category string
		page     int
	}
	first := query{"books", 1}
	second := query{"books", 2}
	counts := NewAside(&testCache[query, int]{values: map[query]int{first: 0}})
	calls := 0
	load := func(_ context.Context, q query) (int, error) {
		calls++
		if q != second {
			t.Fatalf("unexpected source query: %+v", q)
		}
		return 7, nil
	}
	for _, tc := range []struct {
		key  query
		want int
	}{
		{first, 0}, {second, 7}, {second, 7}, {first, 0},
	} {
		got, err := counts.GetOrLoad(t.Context(), tc.key, load)
		if err != nil || got != tc.want {
			t.Fatalf("query %+v: got %d, %v, want %d", tc.key, got, err, tc.want)
		}
	}
	if calls != 1 {
		t.Fatalf("queries = %d, want 1", calls)
	}
}

func TestAsideDeleteAndReload(t *testing.T) {
	ctx := t.Context()
	dataCache := &testCache[string, int]{values: map[string]int{}}
	counts := NewAside(dataCache)
	if err := counts.Set(ctx, "active", 7); err != nil {
		t.Fatal(err)
	}
	if got, hit, err := counts.Get(ctx, "active"); err != nil || !hit || got != 7 {
		t.Fatalf("cached count = %d, %t, %v", got, hit, err)
	}
	dataCache.deleteErr = errors.New("delete failed")
	if err := counts.Delete(ctx, "active"); !errors.Is(err, dataCache.deleteErr) {
		t.Fatalf("delete error = %v", err)
	}
	dataCache.deleteErr = nil
	if err := counts.Delete(ctx, "active"); err != nil {
		t.Fatal(err)
	}
	got, err := counts.GetOrLoad(ctx, "active", func(context.Context, string) (int, error) { return 9, nil })
	if err != nil || got != 9 {
		t.Fatalf("reload = %d, %v", got, err)
	}
}

func TestAsideKeepsResultOnCanceledWrite(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	counts := NewAside(&testCache[string, int]{writeErr: fmt.Errorf("set: %w", context.Canceled)})
	got, err := counts.GetOrLoad(ctx, "active", func(context.Context, string) (int, error) {
		cancel()
		return 7, nil
	})
	if err != nil || got != 7 {
		t.Fatalf("result after canceled write = %d, %v, want 7, nil", got, err)
	}
}
