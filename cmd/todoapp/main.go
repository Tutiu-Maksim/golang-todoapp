package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	redis_cache "github.com/Tutiu-Maksim/golang-todoapp/internal/core/cache/redis"
	core_config "github.com/Tutiu-Maksim/golang-todoapp/internal/core/config"
	core_logger "github.com/Tutiu-Maksim/golang-todoapp/internal/core/logger"
	core_pgx_pool "github.com/Tutiu-Maksim/golang-todoapp/internal/core/repository/postgres/pool/pgx"
	core_http_middleware "github.com/Tutiu-Maksim/golang-todoapp/internal/core/transport/http/middleware"
	core_http_server "github.com/Tutiu-Maksim/golang-todoapp/internal/core/transport/http/server"
	statistics_postgres_repository "github.com/Tutiu-Maksim/golang-todoapp/internal/features/statistics/repository/postgres"
	statistics_service "github.com/Tutiu-Maksim/golang-todoapp/internal/features/statistics/service"
	statistics_transport_http "github.com/Tutiu-Maksim/golang-todoapp/internal/features/statistics/transport/http"
	task_postgres_repository "github.com/Tutiu-Maksim/golang-todoapp/internal/features/tasks/repository/postgres"
	task_service "github.com/Tutiu-Maksim/golang-todoapp/internal/features/tasks/service"
	tasks_transport_http "github.com/Tutiu-Maksim/golang-todoapp/internal/features/tasks/transport/http"
	users_postgres_repository "github.com/Tutiu-Maksim/golang-todoapp/internal/features/users/repository/postgres"
	user_service "github.com/Tutiu-Maksim/golang-todoapp/internal/features/users/service"
	users_transport_http "github.com/Tutiu-Maksim/golang-todoapp/internal/features/users/transport/http"
	web_repository_fs "github.com/Tutiu-Maksim/golang-todoapp/internal/features/web/repository/file_system"
	web_service "github.com/Tutiu-Maksim/golang-todoapp/internal/features/web/service"
	web_transport_http "github.com/Tutiu-Maksim/golang-todoapp/internal/features/web/transport/http"
	"go.uber.org/zap"

	_ "github.com/Tutiu-Maksim/golang-todoapp/docs"
)

// @title 		Golang Todo API
// @version 	1.0
// @description Todo Application REST-API scheme
// @host 		127.0.0.1:5050
// @BasePath 	/api/v1
func main() {
	cfg := core_config.NewConfigMust()
	time.Local = cfg.TimeZone
	ctx, cancel := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT, syscall.SIGTERM,
	)
	defer cancel()

	logger, err := core_logger.NewLogger(core_logger.NewConfigMust())
	if err != nil {
		fmt.Println("failed to init application logger:", err)
		os.Exit(1)
	}
	defer logger.Close()

	logger.Debug("application time zone", zap.Any("zone", time.Local))

	logger.Debug("initializing postgres connection pool")
	pool, err := core_pgx_pool.NewPool(
		ctx,
		core_pgx_pool.NewConfigMust(),
	)
	if err != nil {
		logger.Fatal("failed to init postgress connection pool", zap.Error(err))
	}
	defer pool.Close()

	redisConfig, err := redis_cache.NewConfig()
	if err != nil {
		logger.Fatal("failed to load Redis config", zap.Error(err))
	}
	redisClient := redis_cache.NewClient(redisConfig)
	defer redisClient.Close()
	usersCache := redis_cache.New(redisClient, redisConfig.CacheTTL, "users", logger.Logger)
	tasksCache := redis_cache.New(redisClient, redisConfig.CacheTTL, "tasks", logger.Logger)

	logger.Debug("initializing feature", zap.String("feature", "users"))
	usersRepository := users_postgres_repository.NewUserRepository(pool)
	usersService := user_service.NewUsersService(usersRepository)
	usersTransportHTTP := users_transport_http.NewUserService(user_service.NewCachedUsersService(&usersService, usersCache))

	logger.Debug("initializing feature", zap.String("feature", "tasks"))
	tasksRepository := task_postgres_repository.NewTasksRepository(pool)
	tasksService := task_service.NewTasksService(tasksRepository)
	tasksTransportHTTP := tasks_transport_http.NewTasksHTTPHandler(task_service.NewCachedTasksService(tasksService, tasksCache))

	logger.Debug("initializing feature", zap.String("feature", "statistics"))
	statisticsRepository := statistics_postgres_repository.NewStatisticsRepository(pool)
	statisticsService := statistics_service.NewStatisticsService(statisticsRepository)
	statisticsTransportHTTP := statistics_transport_http.NewStatisticsHTTPHandler(
		statistics_service.NewCachedStatisticsService(statisticsService, tasksCache),
	)

	logger.Debug("initializing feature", zap.String("feature", "web"))
	webRepository := web_repository_fs.NewWebRepository()
	webService := web_service.NewWebService(webRepository)
	webTransportHTTP := web_transport_http.NewWebHTTPHandler(webService)

	logger.Debug("initializing HTTP server")
	httpServer := core_http_server.NewHTTPServer(
		core_http_server.NewConfigMust(),
		logger,
		core_http_middleware.CORS(),
		core_http_middleware.RequestID(),
		core_http_middleware.Logger(logger),
		core_http_middleware.Trace(),
		core_http_middleware.Panic(),
	)
	apiVersionRouter := core_http_server.NewAPIVersionRouter(core_http_server.ApiVersion1)
	apiVersionRouter.RegisterRoutes(usersTransportHTTP.Routes()...)
	apiVersionRouter.RegisterRoutes(tasksTransportHTTP.Routes()...)
	apiVersionRouter.RegisterRoutes(statisticsTransportHTTP.Routes()...)

	httpServer.RegisterAPIRouters(apiVersionRouter)
	httpServer.RegisterSwagger()

	httpServer.RegisterRouters(webTransportHTTP.Routes()...)

	if err := httpServer.Run(ctx); err != nil {
		logger.Error("HTTP server run error", zap.Error(err))
	}
}
