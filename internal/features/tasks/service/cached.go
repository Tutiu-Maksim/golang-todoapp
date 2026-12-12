package task_service

import (
	"context"
	"strconv"

	redis_cache "github.com/Tutiu-Maksim/golang-todoapp/internal/core/cache/redis"
	"github.com/Tutiu-Maksim/golang-todoapp/internal/core/domain"
)

type CachedTasksService struct {
	service *TasksService
	cache   *redis_cache.Cache
}

func NewCachedTasksService(service *TasksService, cache *redis_cache.Cache) *CachedTasksService {
	return &CachedTasksService{service: service, cache: cache}
}

func (s *CachedTasksService) GetTask(ctx context.Context, id int) (domain.Task, error) {
	return redis_cache.Load(ctx, s.cache, "task:"+strconv.Itoa(id), func(ctx context.Context) (domain.Task, error) {
		return s.service.GetTask(ctx, id)
	})
}

func (s *CachedTasksService) GetTasks(ctx context.Context, userID, limit, offset *int) ([]domain.Task, error) {
	key := "list:" + redis_cache.OptionalIntKey(userID) +
		":" + redis_cache.OptionalIntKey(limit) + ":" + redis_cache.OptionalIntKey(offset)
	return redis_cache.Load(ctx, s.cache, key, func(ctx context.Context) ([]domain.Task, error) {
		return s.service.GetTasks(ctx, userID, limit, offset)
	})
}

func (s *CachedTasksService) CreateTask(ctx context.Context, task domain.Task) (domain.Task, error) {
	created, err := s.service.CreateTask(ctx, task)
	if err == nil {
		s.cache.Invalidate(ctx)
	}
	return created, err
}

func (s *CachedTasksService) PatchTask(ctx context.Context, id int, patch domain.TaskPatch) (domain.Task, error) {
	updated, err := s.service.PatchTask(ctx, id, patch)
	if err == nil {
		s.cache.Invalidate(ctx)
	}
	return updated, err
}

func (s *CachedTasksService) DeleteTask(ctx context.Context, id int) error {
	err := s.service.DeleteTask(ctx, id)
	if err == nil {
		s.cache.Invalidate(ctx)
	}
	return err
}
