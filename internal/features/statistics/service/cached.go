package statistics_service

import (
	"context"
	"time"

	redis_cache "github.com/Tutiu-Maksim/golang-todoapp/internal/core/cache/redis"
	"github.com/Tutiu-Maksim/golang-todoapp/internal/core/domain"
)

type CachedStatisticsService struct {
	service *StatisticsService
	cache   *redis_cache.Cache
}

func NewCachedStatisticsService(service *StatisticsService, cache *redis_cache.Cache) *CachedStatisticsService {
	return &CachedStatisticsService{service: service, cache: cache}
}

func (s *CachedStatisticsService) GetStatistics(
	ctx context.Context, userID *int, from, to *time.Time,
) (domain.Statistics, error) {
	key := "statistics:" + redis_cache.OptionalIntKey(userID) + ":" + timeKey(from) + "/" + timeKey(to)
	return redis_cache.Load(ctx, s.cache, key, func(ctx context.Context) (domain.Statistics, error) {
		return s.service.GetStatistics(ctx, userID, from, to)
	})
}

func timeKey(value *time.Time) string {
	if value == nil {
		return "-"
	}
	return value.UTC().Format(time.RFC3339Nano)
}
