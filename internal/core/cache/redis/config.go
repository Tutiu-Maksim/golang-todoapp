package redis_cache

import (
	"fmt"
	"time"

	"github.com/kelseyhightower/envconfig"
	"github.com/redis/go-redis/v9"
)

const operationTimeout = 250 * time.Millisecond

type Config struct {
	Addr     string        `envconfig:"ADDR" default:"127.0.0.1:6379"`
	CacheTTL time.Duration `envconfig:"CACHE_TTL" default:"5m"`
}

func NewConfig() (Config, error) {
	var config Config
	if err := envconfig.Process("REDIS", &config); err != nil {
		return Config{}, fmt.Errorf("process Redis config: %w", err)
	}
	if config.CacheTTL <= 0 {
		return Config{}, fmt.Errorf("REDIS_CACHE_TTL must be positive")
	}
	return config, nil
}

func NewClient(config Config) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:                  config.Addr,
		DialTimeout:           operationTimeout,
		DialerRetries:         1,
		ReadTimeout:           operationTimeout,
		WriteTimeout:          operationTimeout,
		PoolTimeout:           operationTimeout,
		MaxRetries:            -1,
		ContextTimeoutEnabled: true,
	})
}
