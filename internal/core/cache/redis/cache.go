package redis_cache

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type Cache struct {
	client *redis.Client
	ttl    time.Duration
	prefix string
	logger *zap.Logger

	invalidationMu sync.Mutex
	pending        atomic.Bool
}

func New(client *redis.Client, ttl time.Duration, scope string, logger *zap.Logger) *Cache {
	return &Cache{
		client: client,
		ttl:    ttl,
		prefix: "todoapp:v1:" + scope + ":",
		logger: logger.With(zap.String("cache_scope", scope)),
	}
}

func Load[T any](ctx context.Context, cache *Cache, query string, load func(context.Context) (T, error)) (T, error) {
	readCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	key, err := cache.key(readCtx, query)
	var value T
	if err == nil {
		var data []byte
		data, err = cache.client.Get(readCtx, key).Bytes()
		if err == nil {
			err = json.Unmarshal(data, &value)
		}
	}
	cancel()
	if err == nil {
		return value, nil
	}
	if !errors.Is(err, redis.Nil) {
		cache.logger.Debug("Redis cache read failed", zap.Error(err))
	}

	value, err = load(ctx)
	if err != nil || key == "" {
		return value, err
	}

	if err := cache.store(ctx, key, value); err != nil {
		cache.logger.Debug("Redis cache write failed", zap.Error(err))
	}
	return value, nil
}

func (c *Cache) store(ctx context.Context, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	return c.client.Set(ctx, key, data, c.ttl).Err()
}

func (c *Cache) key(ctx context.Context, query string) (string, error) {
	if c.pending.Load() {
		if err := c.refreshGeneration(ctx, false); err != nil {
			return "", err
		}
	}

	generationKey := c.prefix + "generation"
	generation, err := c.client.Get(ctx, generationKey).Result()
	if errors.Is(err, redis.Nil) {
		generation = rand.Text()
		var created bool
		created, err = c.client.SetNX(ctx, generationKey, generation, 0).Result()
		if err == nil && !created {
			generation, err = c.client.Get(ctx, generationKey).Result()
		}
	}
	if err != nil {
		return "", err
	}
	return c.prefix + generation + ":" + query, nil
}

func (c *Cache) Invalidate(ctx context.Context) {
	// The database write succeeded even if the client has already disconnected.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), operationTimeout)
	defer cancel()
	if err := c.refreshGeneration(ctx, true); err != nil {
		c.logger.Warn("Redis cache invalidation failed", zap.Error(err))
	}
}

func (c *Cache) refreshGeneration(ctx context.Context, force bool) error {
	c.invalidationMu.Lock()
	defer c.invalidationMu.Unlock()
	if !force && !c.pending.Load() {
		return nil
	}

	// A reader in flight can fill its old generation without restoring stale data.
	err := c.client.Set(ctx, c.prefix+"generation", rand.Text(), 0).Err()
	c.pending.Store(err != nil)
	return err
}

func OptionalIntKey(value *int) string {
	if value == nil {
		return "-"
	}
	return strconv.Itoa(*value)
}
