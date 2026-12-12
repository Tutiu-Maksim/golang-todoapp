package redis_cache

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestRedisCache(t *testing.T) {
	addr := os.Getenv("TODOAPP_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TODOAPP_TEST_REDIS_ADDR to run Redis integration tests")
	}

	client := NewClient(Config{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Ping(t.Context()).Err(); err != nil {
		t.Fatal(err)
	}
	const ttl = 5 * time.Minute
	cache := New(client, ttl, "test:"+rand.Text(), zap.NewNop())
	ctx := t.Context()

	calls := 0
	load := func(context.Context) (int, error) {
		calls++
		return calls, nil
	}
	check := func(want int) {
		t.Helper()
		value, err := Load(ctx, cache, "query", load)
		if err != nil || value != want {
			t.Fatalf("Load = %d, %v, want %d, nil", value, err, want)
		}
	}

	check(1)
	check(1)
	key, err := cache.key(ctx, "query")
	if err != nil {
		t.Fatal(err)
	}
	expires, err := client.PTTL(ctx, key).Result()
	if err != nil || expires <= ttl-time.Minute || expires > ttl {
		t.Fatalf("cached entry TTL = %v, %v, want approximately %v", expires, err, ttl)
	}
	if err := client.PExpire(ctx, key, time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		exists, err := client.Exists(ctx, key).Result()
		if err != nil {
			t.Fatal(err)
		}
		if exists == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("cached entry did not expire")
		}
		time.Sleep(time.Millisecond)
	}
	check(2)

	// A database read started in the old generation and completed after a write.
	_, err = Load(ctx, cache, "in-flight", func(ctx context.Context) (int, error) {
		cache.Invalidate(ctx)
		return 123, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	val, err := Load(ctx, cache, "in-flight", load)
	if err != nil || val != 3 {
		t.Fatalf("Load after invalidation = %d, %v, want 3, nil", val, err)
	}
	check(4)
}

func TestRedisCacheFallsBack(t *testing.T) {
	client := NewClient(Config{Addr: "127.0.0.1:6379"})
	// A closed client fails deterministically regardless of local Redis setup.
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	cache := New(client, time.Minute, "test", zap.NewNop())
	cache.Invalidate(t.Context())

	wantErr := errors.New("database error")
	got, err := Load(t.Context(), cache, "query", func(context.Context) (string, error) {
		return "database result", wantErr
	})
	if got != "database result" || !errors.Is(err, wantErr) {
		t.Fatalf("Load = %q, %v, want the database result and error", got, err)
	}
}
