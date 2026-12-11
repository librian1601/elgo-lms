// Command server runs the elgo-lms HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/api"
	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/modules/system"
	"github.com/librian1601/elgo-lms/backend/internal/modules/theme"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ratelimit"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	startupPingTimeout = 3 * time.Second
	shutdownTimeout    = 15 * time.Second

	// timerSyncInterval is how often exam clients are sent the authoritative
	// time left.
	timerSyncInterval = 10 * time.Second

	readHeaderTimeout = 5 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 120 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// After the first signal, restore the default so a second one kills at once.
	context.AfterFunc(ctx, stop)

	err := run(ctx)
	stop()
	if err != nil {
		slog.Error("server stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

// run serves until ctx is cancelled, then shuts down: HTTP server first, then the
// quiz sweeper, the WebSocket hub, event bus, Redis and PostgreSQL, so nothing
// outlives what it depends on.
func run(ctx context.Context) error {
	// The server is started from the repository root or from backend/.
	cfg, err := config.Load(".env", "../.env")
	if err != nil {
		return err
	}

	logger := newLogger(cfg.AppEnv)
	slog.SetDefault(logger)
	redis.SetLogger(logger)

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		pool.Close()
		logger.Info("postgres pool closed")
	}()

	redisClient := redis.New(redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.RedisDB})
	defer func() {
		if closeErr := redisClient.Close(); closeErr != nil {
			logger.Error("close redis", slog.Any("error", closeErr))
			return
		}
		logger.Info("redis client closed")
	}()

	// Unreachable dependencies do not stop startup: /api/v1/health reports them
	// and both clients reconnect on their own.
	pingCtx, cancelPing := context.WithTimeout(ctx, startupPingTimeout)
	defer cancelPing()
	if pingErr := db.Ping(pingCtx, pool); pingErr != nil {
		logger.Warn("postgres is unreachable", slog.Any("error", pingErr))
	}
	if pingErr := redisClient.HealthCheck(pingCtx); pingErr != nil {
		logger.Warn("redis is unreachable", slog.Any("error", pingErr))
	}

	files, err := storage.New(storage.Options{
		Driver: cfg.StorageDriver, LocalDir: cfg.StorageLocalDir, SigningSecret: cfg.StorageSigningSecret,
		S3: storage.S3Options{Bucket: cfg.StorageS3Bucket, Region: cfg.StorageS3Region, Endpoint: cfg.StorageS3Endpoint},
	})
	if err != nil {
		return err
	}
	if closer, ok := files.(io.Closer); ok {
		defer func() {
			if closeErr := closer.Close(); closeErr != nil {
				logger.Error("close storage", slog.Any("error", closeErr))
			}
		}()
	}
	// nil for stores that serve their own signed URLs.
	downloads, selfServed := files.(storage.SelfServed)
	logger.Info("storage ready", slog.String("driver", cfg.StorageDriver), slog.Bool("self_served", selfServed))

	bus := eventbus.New(logger)
	broker := realtime.NewRedisBroker(redisClient, logger)
	// The hub is stopped by Close, not by ctx, so that shutdown stays ordered.
	hub := realtime.NewHub(broker, logger, realtime.Options{}) //nolint:contextcheck // see above
	// serve closes the hub; this covers the startup errors before it. Closing
	// twice is harmless.
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		if closeErr := hub.Close(closeCtx); closeErr != nil {
			logger.Error("close realtime hub", slog.Any("error", closeErr))
		}
	}()

	iamRepository := iam.NewRepository(pool)
	// The course and activity modules own the hierarchy of the contexts.
	activityRepository := activity.NewRepository(pool)
	assignmentRepository := assignment.NewRepository(pool, api.NewAssignmentActivityWriter(activityRepository))
	quizRepository := quiz.NewRepository(pool, api.NewQuizActivityWriter(activityRepository))
	courseRepository := course.NewRepository(pool, iamRepository, activityRepository,
		api.NewSectionRecords(activityRepository, assignmentRepository, quizRepository))
	resolver := activity.NewContextResolver(activityRepository, course.NewContextResolver(courseRepository))
	checker := rbac.NewChecker(iamRepository, rbac.NewRedisCache(redisClient), resolver, logger)
	tokens := iam.NewTokenIssuer(cfg.JWTSecret, cfg.JWTAccessTTL)
	iamService, err := iam.NewService(ctx, iamRepository, checker, bus, tokens, cfg.JWTRefreshTTL, logger)
	if err != nil {
		return err
	}

	courseService := course.NewService(courseRepository, checker,
		api.NewDirectory(iamRepository), bus, logger)
	activityService := activity.NewService(activityRepository, checker, resolver,
		api.NewCourseSections(courseRepository), files, bus, logger)
	assignmentService := assignment.NewService(assignment.Dependencies{
		Store:      assignmentRepository,
		Activities: api.NewAssignmentActivities(activityService),
		Enrolments: api.NewEnrolments(courseRepository),
		Directory:  api.NewAssignmentDirectory(iamRepository),
		Authorizer: checker,
		Files:      files,
		Publisher:  bus,
		Logger:     logger,
	})
	tickets := realtime.NewRedisTicketStore(redisClient)
	quizService := quiz.NewService(quiz.Dependencies{
		Store:      quizRepository,
		Activities: api.NewQuizActivities(activityService),
		Courses:    api.NewQuizCourses(courseRepository),
		Enrolments: api.NewEnrolments(courseRepository),
		Directory:  api.NewQuizDirectory(iamRepository),
		Authorizer: checker,
		Publisher:  bus,
		Signals:    hub,
		Tickets:    tickets,
		Logger:     logger,
	})

	gradebookService := gradebook.NewService(gradebook.Dependencies{
		Store:      gradebook.NewRepository(pool),
		Courses:    api.NewGradebookCourses(courseRepository),
		Roster:     api.NewGradebookRoster(courseRepository),
		Directory:  api.NewGradebookDirectory(iamRepository),
		Activities: api.NewGradebookActivities(activityService),
		Authorizer: checker,
		Logger:     logger,
	})
	// The gradebook follows the grades of assignments and quizzes. The bus
	// outlives every publisher, so the subscriptions are never removed.
	gradebookService.Subscribe(bus)

	live := quiz.NewLive(quizService)
	hub.SetHooks(live.Hooks())
	examSocket, err := realtime.NewHandler(hub, realtime.HandlerConfig{
		AllowedOrigin: cfg.FrontendOrigin, Resolver: live, Tokens: iamService, Tickets: tickets,
	})
	if err != nil {
		return err
	}
	// Like the hub, the heartbeat ends when the hub is closed.
	err = hub.StartTimerHeartbeat(context.WithoutCancel(ctx), timerSyncInterval, live)
	if err != nil {
		return err
	}

	themeService := theme.NewService(theme.Dependencies{
		Store:      theme.NewRepository(pool),
		Cache:      theme.NewRedisCache(redisClient),
		Authorizer: checker,
		Files:      files,
		Publisher:  bus,
		Logger:     logger,
	})
	siteService := site.NewService(site.Dependencies{
		Store:      site.NewRepository(pool),
		Cache:      site.NewRedisCache(redisClient),
		Authorizer: checker,
		Publisher:  bus,
		Logger:     logger,
	})

	limits := api.NewRateLimits(ratelimit.New(ratelimit.NewRedisCounter(redisClient), logger),
		cfg.RateLimitLoginPerMinute, cfg.RateLimitEnrolPerMinute)
	router := httpserver.NewRouter(logger, cfg.FrontendOrigin)
	api.Mount(router, api.NewServer(
		system.NewHandler(sqlcdb.New(pool), redisClient, logger),
		iam.NewHandler(iamService, cfg.AppEnv == config.EnvProduction),
		course.NewHandler(courseService),
		activity.NewHandler(activityService, logger),
		assignment.NewHandler(assignmentService, logger),
		quiz.NewHandler(quizService),
		gradebook.NewHandler(gradebookService),
		theme.NewHandler(themeService, logger),
		site.NewHandler(siteService),
		downloads,
	), iamService, limits, logger)
	api.MountExamSocket(router, examSocket)

	server := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", fmt.Sprintf(":%d", cfg.AppPort))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger.Info("server listening", slog.String("addr", listener.Addr().String()), slog.String("env", cfg.AppEnv))

	// The sweeper closes the attempts of students who left before their time
	// ran out. serve stops it after the HTTP server.
	sweepCtx, cancelSweep := context.WithCancel(context.WithoutCancel(ctx))
	sweeping := make(chan struct{})
	go func() {
		defer close(sweeping)
		quiz.NewSweeper(quizService, quiz.SweepInterval, logger).Run(sweepCtx)
	}()
	stopSweeper := func() {
		cancelSweep()
		<-sweeping
	}
	defer stopSweeper()

	return serve(ctx, logger, server, listener, stopSweeper, hub, bus)
}

func serve(ctx context.Context, logger *slog.Logger, server *http.Server, listener net.Listener,
	stopSweeper func(), hub *realtime.Hub, bus *eventbus.Bus,
) error {
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	var result error
	select {
	case err := <-serveErr:
		result = fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	// ctx is already cancelled here, so shutdown needs its own deadline.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		// Drop the remaining connections to release their database connections.
		result = errors.Join(result, fmt.Errorf("shutdown http server: %w", err), server.Close())
	} else {
		logger.Info("http server stopped")
	}
	// A sweep that is cut short rolls back and is redone by the next instance to
	// run. It stops before the hub and the bus, which announce what it closed.
	stopSweeper()
	logger.Info("quiz sweeper stopped")
	// Shutdown does not touch hijacked connections: the hub closes them, and
	// waits for running hooks, which may still publish events.
	if err := hub.Close(shutdownCtx); err != nil {
		result = errors.Join(result, err)
	} else {
		logger.Info("realtime hub closed")
	}
	if err := bus.Close(shutdownCtx); err != nil {
		result = errors.Join(result, err)
	}
	return result
}

// newLogger writes JSON in production and text otherwise.
func newLogger(env string) *slog.Logger {
	if env == config.EnvProduction {
		return slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
