package user_service

import (
	"context"
	"strconv"

	redis_cache "github.com/Tutiu-Maksim/golang-todoapp/internal/core/cache/redis"
	"github.com/Tutiu-Maksim/golang-todoapp/internal/core/domain"
)

type CachedUsersService struct {
	service *UsersService
	cache   *redis_cache.Cache
}

func NewCachedUsersService(service *UsersService, cache *redis_cache.Cache) *CachedUsersService {
	return &CachedUsersService{service: service, cache: cache}
}

func (s *CachedUsersService) GetUser(ctx context.Context, id int) (domain.User, error) {
	return redis_cache.Load(ctx, s.cache, "user:"+strconv.Itoa(id), func(ctx context.Context) (domain.User, error) {
		return s.service.GetUser(ctx, id)
	})
}

func (s *CachedUsersService) GetUsers(ctx context.Context, limit, offset *int) ([]domain.User, error) {
	key := "list:" + redis_cache.OptionalIntKey(limit) + ":" + redis_cache.OptionalIntKey(offset)
	return redis_cache.Load(ctx, s.cache, key, func(ctx context.Context) ([]domain.User, error) {
		return s.service.GetUsers(ctx, limit, offset)
	})
}

func (s *CachedUsersService) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	created, err := s.service.CreateUser(ctx, user)
	if err == nil {
		s.cache.Invalidate(ctx)
	}
	return created, err
}

func (s *CachedUsersService) PatchUser(ctx context.Context, id int, patch domain.UserPatch) (domain.User, error) {
	updated, err := s.service.PatchUser(ctx, id, patch)
	if err == nil {
		s.cache.Invalidate(ctx)
	}
	return updated, err
}

func (s *CachedUsersService) DeleteUser(ctx context.Context, id int) error {
	err := s.service.DeleteUser(ctx, id)
	if err == nil {
		s.cache.Invalidate(ctx)
	}
	return err
}
