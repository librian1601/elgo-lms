// Package app assembles the server: the application of Live Mode, the web
// installer of Setup Mode, and the hand-over from one to the other without a
// restart.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/api"
	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/attendance"
	"github.com/librian1601/elgo-lms/backend/internal/modules/audit"
	"github.com/librian1601/elgo-lms/backend/internal/modules/calendar"
	"github.com/librian1601/elgo-lms/backend/internal/modules/certificate"
	"github.com/librian1601/elgo-lms/backend/internal/modules/choice"
	"github.com/librian1601/elgo-lms/backend/internal/modules/cohort"
	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/coursetransfer"
	"github.com/librian1601/elgo-lms/backend/internal/modules/database"
	"github.com/librian1601/elgo-lms/backend/internal/modules/feedback"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/modules/glossary"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/modules/h5p"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/imscp"
	"github.com/librian1601/elgo-lms/backend/internal/modules/installer"
	"github.com/librian1601/elgo-lms/backend/internal/modules/lesson"
	"github.com/librian1601/elgo-lms/backend/internal/modules/notification"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/modules/stickynotes"
	"github.com/librian1601/elgo-lms/backend/internal/modules/system"
	"github.com/librian1601/elgo-lms/backend/internal/modules/theme"
	"github.com/librian1601/elgo-lms/backend/internal/modules/trash"
	"github.com/librian1601/elgo-lms/backend/internal/modules/wiki"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
	"github.com/librian1601/elgo-lms/backend/internal/platform/casclient"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ldapauth"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/oidcclient"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ratelimit"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/platform/secretbox"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

const (
	startupPingTimeout = 3 * time.Second

	// timerSyncInterval is how often exam clients are sent the authoritative
	// time left.
	timerSyncInterval = 10 * time.Second

	// certificateSettleDelay lets the grade of the last activity reach the
	// gradebook before an automatic certificate takes its snapshot.
	certificateSettleDelay = 2 * time.Second
)

// LiveOptions passes runtime metadata and shared operational hooks into BuildLiveWithOptions.
type LiveOptions struct {
	Version           string
	Commit            string
	HasConfigFile     bool
	Probes            *system.Probes
	Metrics           *system.Metrics
	ClusterKeyPrefix  string
	HeartbeatInterval time.Duration
	HeartbeatTTL      time.Duration
}

// Live is the application of Live Mode: every module, the WebSocket hub, the
// quiz sweeper, the Redis cluster heartbeat, and their connections.
type Live struct {
	handler http.Handler
	logger  *slog.Logger
	cluster *system.Cluster
	probes  *system.Probes

	closeOnce sync.Once
	closeErr  error
	// closers run in reverse order: the sweeper, worker, cluster heartbeat,
	// the hub, the event bus, storage, Redis, then PostgreSQL, so nothing
	// outlives what it depends on.
	closers []func(context.Context) error
}

// Handler serves the API of Live Mode.
func (l *Live) Handler() http.Handler { return l.handler }

// NodeID returns this live instance's cluster node identifier.
func (l *Live) NodeID() string {
	if l.cluster == nil {
		return ""
	}
	return l.cluster.NodeID()
}

// Cluster returns the live cluster heartbeat coordinator.
func (l *Live) Cluster() *system.Cluster { return l.cluster }

// StartDraining marks this instance as draining in both readiness probes and
// the Redis cluster heartbeat so load balancers stop routing new traffic here.
func (l *Live) StartDraining(ctx context.Context) {
	if l.probes != nil {
		l.probes.MarkDraining()
	}
	if l.cluster != nil {
		l.cluster.MarkDraining(ctx)
	}
}

// Close stops the application. Stop the HTTP server first, so that no request
// still uses it. Calling Close again returns the first result.
func (l *Live) Close(ctx context.Context) error {
	l.closeOnce.Do(func() {
		var errs []error
		for _, closeFn := range slices.Backward(l.closers) {
			errs = append(errs, closeFn(ctx))
		}
		l.closeErr = errors.Join(errs...)
	})
	return l.closeErr
}

func (l *Live) onClose(closeFn func(context.Context) error) {
	l.closers = append(l.closers, closeFn)
}

// BuildLive wires the application on cfg with default LiveOptions.
func BuildLive(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Live, error) {
	return BuildLiveWithOptions(ctx, cfg, logger, LiveOptions{})
}

// BuildLiveWithOptions wires the application on cfg and opts. Background work
// started here ends with Close, never with ctx, so that shutdown stays ordered.
// On error, everything already started is closed again.
func BuildLiveWithOptions(ctx context.Context, cfg config.Config, logger *slog.Logger, opts LiveOptions) (_ *Live, err error) {
	live := &Live{logger: logger, probes: opts.Probes}
	defer func() {
		if err != nil {
			err = errors.Join(err, live.Close(context.WithoutCancel(ctx)))
		}
	}()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	live.onClose(func(context.Context) error {
		pool.Close()
		logger.Info("postgres pool closed")
		return nil
	})
	if cfg.AutoMigrate {
		if migErr := installer.Migrate(ctx, pool, logger); migErr != nil {
			return nil, fmt.Errorf("auto-migrate: %w", migErr)
		}
	}

	redisClient := redis.New(redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.RedisDB})
	live.onClose(func(context.Context) error {
		if closeErr := redisClient.Close(); closeErr != nil {
			return closeErr
		}
		logger.Info("redis client closed")
		return nil
	})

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

	files, err := storage.New(StorageOptions(cfg))
	if err != nil {
		return nil, err
	}
	if closer, ok := files.(io.Closer); ok {
		live.onClose(func(context.Context) error { return closer.Close() })
	}
	// nil for stores that serve their own signed URLs.
	downloads, selfServed := files.(storage.SelfServed)
	logger.Info("storage ready", slog.String("driver", cfg.StorageDriver), slog.Bool("self_served", selfServed))

	bus := eventbus.New(logger)
	live.onClose(bus.Close)
	broker := realtime.NewRedisBroker(redisClient, logger)
	// The hub is stopped by Close, not by ctx, so that shutdown stays ordered.
	hub := realtime.NewHub(broker, logger, realtime.Options{}) //nolint:contextcheck // see above
	live.onClose(func(closeCtx context.Context) error {
		// Shutdown does not touch hijacked connections: the hub closes them,
		// and waits for running hooks, which may still publish events.
		if closeErr := hub.Close(closeCtx); closeErr != nil {
			return closeErr
		}
		logger.Info("realtime hub closed")
		return nil
	})

	iamRepository := iam.NewRepository(pool)
	// The course and activity modules own the hierarchy of the contexts.
	activityRepository := activity.NewRepository(pool)
	assignmentRepository := assignment.NewRepository(pool, api.NewAssignmentActivityWriter(activityRepository))
	quizRepository := quiz.NewRepository(pool, api.NewQuizActivityWriter(activityRepository))
	forumRepository := forum.NewRepository(pool, api.NewForumActivityWriter(activityRepository))
	choiceRepository := choice.NewRepository(pool, api.NewChoiceActivityWriter(activityRepository))
	feedbackRepository := feedback.NewRepository(pool, api.NewFeedbackActivityWriter(activityRepository))
	glossaryRepository := glossary.NewRepository(pool, api.NewGlossaryActivityWriter(activityRepository))
	stickyNotesRepository := stickynotes.NewRepository(pool, api.NewStickyNotesActivityWriter(activityRepository))
	wikiRepository := wiki.NewRepository(pool, api.NewWikiActivityWriter(activityRepository))
	lessonRepository := lesson.NewRepository(pool, api.NewLessonActivityWriter(activityRepository))
	workshopRepository := workshop.NewRepository(pool, api.NewWorkshopActivityWriter(activityRepository))
	databaseRepository := database.NewRepository(pool, api.NewDatabaseActivityWriter(activityRepository))
	imscpRepository := imscp.NewRepository(pool, api.NewImscpActivityWriter(activityRepository))
	scormRepository := scorm.NewRepository(pool, api.NewScormActivityWriter(activityRepository))
	h5pRepository := h5p.NewRepository(pool, api.NewH5pActivityWriter(activityRepository))
	attendanceRepository := attendance.NewRepository(pool, api.NewAttendanceActivityWriter(activityRepository))
	courseRepository := course.NewRepository(pool, iamRepository, activityRepository)
	// Adding an activity asks the course module whether its section is live.
	activityRepository.SetSectionGuard(courseRepository)
	resolver := activity.NewContextResolver(activityRepository, course.NewContextResolver(courseRepository))
	checker := rbac.NewChecker(iamRepository, rbac.NewRedisCache(redisClient), resolver, logger)
	tokens := iam.NewTokenIssuer(cfg.JWTSecret, cfg.JWTAccessTTL)
	iamService, err := iam.NewService(ctx, iamRepository, checker, bus, files, tokens, cfg.JWTRefreshTTL, logger)
	if err != nil {
		return nil, err
	}

	courseService := course.NewService(courseRepository, checker,
		api.NewDirectory(iamService), files, bus, logger)
	cohortService := cohort.NewService(
		cohort.NewRepository(pool),
		checker,
		api.NewCohortDirectory(iamService),
		api.NewCohortCategories(courseService),
		api.NewCohortCourses(courseService),
		bus,
		logger,
	)
	cohortService.Subscribe(bus)
	iamService.SetCohorts(api.NewIAMCohorts(cohortService))
	activityService := activity.NewService(activityRepository, checker, resolver,
		api.NewCourseSections(courseRepository), files, bus, logger)
	// Forum, gradebook, attendance and assignment read course groups through it.
	courseGroups := api.NewCourseGroups(courseRepository)
	assignmentService := assignment.NewService(assignment.Dependencies{
		Store:      assignmentRepository,
		Activities: api.NewAssignmentActivities(activityService),
		Enrolments: api.NewEnrolments(courseRepository),
		Groups:     courseGroups,
		Courses:    api.NewCourseSections(courseRepository),
		Directory:  api.NewAssignmentDirectory(iamService),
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
		Groups:     courseGroups,
		Directory:  api.NewQuizDirectory(iamService),
		Authorizer: checker,
		Publisher:  bus,
		Signals:    hub,
		Tickets:    tickets,
		Presence:   quiz.NewRedisPresenceStore(redisClient),
		Media:      api.NewQuizCourseMedia(activityService),
		Logger:     logger,
	})

	forumService := forum.NewService(forum.Dependencies{
		Store:      forumRepository,
		Activities: api.NewForumActivities(activityService),
		Enrolments: api.NewEnrolments(courseRepository),
		Groups:     courseGroups,
		Directory:  api.NewForumDirectory(iamService),
		Publisher:  bus,
		Tickets:    tickets,
		Logger:     logger,
	})
	// Committed changes of a forum reach the readers who have it open.
	forum.Subscribe(bus, hub)

	choiceService := choice.NewService(choice.Dependencies{
		Store:      choiceRepository,
		Activities: api.NewChoiceActivities(activityService),
		Enrolments: api.NewEnrolments(courseRepository),
		Directory:  api.NewChoiceDirectory(iamService),
		Publisher:  bus,
		Logger:     logger,
	})
	feedbackService := feedback.NewService(feedback.Dependencies{
		Store:      feedbackRepository,
		Activities: api.NewFeedbackActivities(activityService),
		Enrolments: api.NewEnrolments(courseRepository),
		Directory:  api.NewFeedbackDirectory(iamService),
		Publisher:  bus,
		Logger:     logger,
	})
	glossaryService := glossary.NewService(glossary.Dependencies{
		Store:      glossaryRepository,
		Activities: api.NewGlossaryActivities(activityService),
		Enrolments: api.NewEnrolments(courseRepository),
		Directory:  api.NewGlossaryDirectory(iamService),
		Publisher:  bus,
		Logger:     logger,
	})
	stickyNotesService := stickynotes.NewService(stickynotes.Dependencies{
		Store:      stickyNotesRepository,
		Activities: api.NewStickyNotesActivities(activityService),
		Enrolments: api.NewEnrolments(courseRepository),
		Directory:  api.NewStickyNotesDirectory(iamService),
		Publisher:  bus,
		Logger:     logger,
	})
	wikiService := wiki.NewService(wiki.Dependencies{
		Store:      wikiRepository,
		Activities: api.NewWikiActivities(activityService),
		Enrolments: api.NewEnrolments(courseRepository),
		Directory:  api.NewWikiDirectory(iamService),
		Publisher:  bus,
		Logger:     logger,
	})
	lessonService := lesson.NewService(lesson.Dependencies{
		Store:      lessonRepository,
		Activities: api.NewLessonActivities(activityService),
		Enrolments: api.NewEnrolments(courseRepository),
		Directory:  api.NewLessonDirectory(iamService),
		Publisher:  bus,
		Logger:     logger,
	})
	workshopService := workshop.NewService(workshop.Dependencies{
		Store:        workshopRepository,
		Activities:   api.NewWorkshopActivities(activityService),
		Roster:       api.NewWorkshopRoster(courseRepository),
		CourseLimits: api.NewCourseSections(courseRepository),
		Directory:    api.NewWorkshopDirectory(iamService),
		Files:        files,
		Publisher:    bus,
		Logger:       logger,
	})
	databaseService := database.NewService(database.Dependencies{
		Store:        databaseRepository,
		Activities:   api.NewDatabaseActivities(activityService),
		Enrolments:   api.NewEnrolments(courseRepository),
		CourseLimits: api.NewCourseSections(courseRepository),
		Directory:    api.NewDatabaseDirectory(iamService),
		Files:        files,
		Publisher:    bus,
		Logger:       logger,
	})
	// A purpose of its own keeps launch tokens apart from download URLs.
	packageSigner, err := pkgserve.NewSigner(cfg.StorageSigningSecret)
	if err != nil {
		return nil, err
	}
	imscpService := imscp.NewService(imscp.Dependencies{
		Store:        imscpRepository,
		Activities:   api.NewImscpActivities(activityService),
		CourseLimits: api.NewCourseSections(courseRepository),
		Files:        files,
		Signer:       packageSigner,
		Publisher:    bus,
		Logger:       logger,
	})
	scormService := scorm.NewService(scorm.Dependencies{
		Store:        scormRepository,
		Activities:   api.NewScormActivities(activityService),
		CourseLimits: api.NewCourseSections(courseRepository),
		Enrolments:   api.NewEnrolments(courseRepository),
		Directory:    api.NewScormDirectory(iamService),
		Files:        files,
		Signer:       packageSigner,
		Publisher:    bus,
		Logger:       logger,
	})
	h5pService := h5p.NewService(h5p.Dependencies{
		Store:        h5pRepository,
		Activities:   api.NewH5pActivities(activityService),
		CourseLimits: api.NewCourseSections(courseRepository),
		Enrolments:   api.NewEnrolments(courseRepository),
		Directory:    api.NewH5pDirectory(iamService),
		Files:        files,
		Signer:       packageSigner,
		Publisher:    bus,
		Logger:       logger,
	})
	attendanceService := attendance.NewService(attendance.Dependencies{
		Store:      attendanceRepository,
		Activities: api.NewAttendanceActivities(activityService),
		Roster:     api.NewAttendanceRoster(courseRepository),
		Groups:     courseGroups,
		Directory:  api.NewAttendanceDirectory(iamService),
		Publisher:  bus,
		Logger:     logger,
	})

	gradebookService := gradebook.NewService(gradebook.Dependencies{
		Store:      gradebook.NewRepository(pool),
		Courses:    api.NewGradebookCourses(courseRepository),
		Roster:     api.NewGradebookRoster(courseRepository),
		Groups:     courseGroups,
		Directory:  api.NewGradebookDirectory(iamService),
		Activities: api.NewGradebookActivities(activityService),
		Authorizer: checker,
		Publisher:  bus,
		Logger:     logger,
	})
	// The gradebook follows the grades of assignments, quizzes and lessons. The bus
	// outlives every publisher, so the subscriptions are never removed.
	gradebookService.Subscribe(bus)

	completionRepository := completion.NewRepository(pool)
	completionService := completion.NewService(completion.Dependencies{
		Store:      completionRepository,
		Authorizer: checker,
		Courses:    api.NewCompletionCourses(courseRepository),
		Activities: api.NewCompletionActivities(activityService),
		Roster:     api.NewCompletionRoster(courseRepository),
		Directory:  api.NewCompletionDirectory(iamService),
		Publisher:  bus,
		Logger:     logger,
	})
	activityService.SetPrerequisiteGuard(completionService)
	completionService.Subscribe(bus)
	// A graded activity restored from the recycle bin announces its grades again,
	// for the gradebook dropped its column on deletion.
	assignmentService.Subscribe(bus)
	quizService.Subscribe(bus)
	lessonService.Subscribe(bus)
	workshopService.Subscribe(bus)
	scormService.Subscribe(bus)

	exams := quiz.NewLive(quizService)
	hub.SetHooks(exams.Hooks())
	examSocket, err := realtime.NewHandler(hub, realtime.HandlerConfig{
		AllowedOrigin: cfg.FrontendOrigin, Namespace: "quiz", Resolver: exams, Tokens: iamService, Tickets: tickets,
	})
	if err != nil {
		return nil, err
	}
	proctorSocket, err := realtime.NewHandler(hub, realtime.HandlerConfig{
		AllowedOrigin: cfg.FrontendOrigin, Namespace: "proctor", Resolver: quiz.NewProctorLive(quizService), Tokens: iamService, Tickets: tickets,
	})
	if err != nil {
		return nil, err
	}
	forumSocket, err := realtime.NewHandler(hub, realtime.HandlerConfig{
		AllowedOrigin: cfg.FrontendOrigin, Namespace: "forum", Resolver: forum.NewLive(forumService), Tokens: iamService, Tickets: tickets,
	})
	if err != nil {
		return nil, err
	}
	notificationSocket, err := realtime.NewHandler(hub, realtime.HandlerConfig{
		AllowedOrigin: cfg.FrontendOrigin, Namespace: "notification", Resolver: notification.NewLive(), Tokens: iamService, Tickets: tickets,
	})
	if err != nil {
		return nil, err
	}
	// Like the hub, the heartbeat ends when the hub is closed.
	err = hub.StartTimerHeartbeat(context.WithoutCancel(ctx), timerSyncInterval, exams)
	if err != nil {
		return nil, err
	}

	themeService := theme.NewService(theme.Dependencies{
		Store:      theme.NewRepository(pool),
		Cache:      theme.NewRedisCache(redisClient),
		Authorizer: checker,
		Files:      files,
		Publisher:  bus,
		Logger:     logger,
	})
	quizService.SetReportContext(api.NewQuizReportContext(themeService, courseRepository))
	siteRepository := site.NewRepository(pool)
	siteService := site.NewService(site.Dependencies{
		Store:      siteRepository,
		Portal:     siteRepository,
		Languages:  siteRepository,
		Files:      files,
		Counter:    api.NewInstitutionCounter(courseRepository, iamRepository),
		Cache:      site.NewRedisCache(redisClient),
		Authorizer: checker,
		Publisher:  bus,
		Logger:     logger,
	})
	iamService.SetLocaleValidator(siteService)
	secrets, err := secretbox.New(cfg.JWTSecret)
	if err != nil {
		return nil, err
	}
	iamService.SetMail(iam.Mail{
		Box:            secrets,
		NewSender:      func(c mailer.Config) mailer.Sender { return mailer.NewSMTPSender(c) },
		Site:           api.NewMailSite(themeService, siteService),
		FrontendOrigin: cfg.FrontendOrigin,
	})
	oauthStates := iam.NewRedisOAuthStates(redisClient)
	iamService.SetGoogleOAuth(iam.GoogleOAuth{
		Client:         googleoidc.New(googleoidc.Options{}),
		States:         oauthStates,
		RedirectURI:    iam.GoogleRedirectURI(cfg.APIOrigin),
		FrontendOrigin: cfg.FrontendOrigin,
	})
	iamService.SetEnterpriseAuth(iam.EnterpriseAuth{
		OIDC:            oidcclient.New(oidcclient.Options{}),
		LDAP:            ldapauth.New(nil),
		CAS:             casclient.New(nil),
		States:          oauthStates,
		OIDCRedirectURI: iam.OIDCRedirectURI(cfg.APIOrigin),
		CASCallbackURI:  iam.CASCallbackURI(cfg.APIOrigin),
		FrontendOrigin:  cfg.FrontendOrigin,
	})
	iamService.Subscribe(bus)
	courseService.SetLocaleValidator(siteService)

	workerEngine := worker.New(worker.NewRepository(pool), redisClient, logger, worker.Options{
		Enabled:     cfg.WorkerEnabled,
		Concurrency: cfg.WorkerConcurrency,
	})
	calendarService := calendar.NewService(api.NewCalendarDeps(api.CalendarModules{
		Tokens:         calendar.NewRepository(pool),
		IAM:            iamService,
		Courses:        courseService,
		Activities:     activityRepository,
		Assignments:    assignmentRepository,
		Quizzes:        quizRepository,
		Attendance:     attendanceRepository,
		SiteRepo:       siteRepository,
		Theme:          themeService,
		FrontendOrigin: cfg.FrontendOrigin,
	}))
	notificationService := notification.NewService(api.NewNotificationDeps(api.NotificationModules{
		Store:        notification.NewRepository(pool),
		Broadcaster:  hub,
		Tickets:      tickets,
		Enqueuer:     workerEngine,
		IAMService:   iamService,
		IAMRepo:      iamRepository,
		CourseRepo:   courseRepository,
		ActivityRepo: activityRepository,
		ForumRepo:    forumRepository,
		SiteService:  siteService,
		SiteRepo:     siteRepository,
		Logger:       logger,
	}))
	notificationService.Subscribe(bus)
	certificateRepository := certificate.NewRepository(pool)
	certificateService := certificate.NewService(api.NewCertificateDeps(api.CertificateModules{
		Store:          certificateRepository,
		Authorizer:     checker,
		Courses:        courseRepository,
		Users:          iamService,
		Profiles:       iamRepository,
		Completion:     completionService,
		Gradebook:      gradebookService,
		Theme:          themeService,
		Site:           siteService,
		Files:          files,
		Publisher:      bus,
		FrontendOrigin: cfg.FrontendOrigin,
		SettleDelay:    certificateSettleDelay,
		Logger:         logger,
	}))
	certificateService.Subscribe(bus)
	auditService := audit.NewService(api.NewAuditDeps(api.AuditModules{
		Store:      audit.NewRepository(pool),
		Authorizer: checker,
		Accounts:   iamRepository,
		Courses:    courseRepository,
		Site:       siteService,
		Logger:     logger,
	}))
	auditService.Subscribe(bus)
	workerEngine.Register(worker.JobTypeIAMUserImport, iamService.HandleAsyncUserImportJob)
	workerEngine.Register(worker.JobTypeCohortSync, cohortService.HandleCohortSyncJob)
	workerEngine.Register(notification.JobTypeSendEmail, notificationService.HandleSendEmailJob)
	iamService.SetAsyncImport(workerEngine, api.NewRedisImportBlobStore(redisClient), cfg.JWTSecret)
	cohortService.SetAsyncSync(workerEngine, cohort.DefaultAsyncSyncThreshold)
	if lister, ok := files.(storage.Lister); ok {
		// Rows in the recycle bin still reference their files, so a restore
		// finds them; a purge deletes them.
		reporters := []worker.KeyReporter{
			iamRepository,
			courseRepository,
			activityRepository,
			assignmentRepository,
			workshopRepository,
			databaseRepository,
			imscpRepository,
			scormRepository,
			h5pRepository,
			certificateRepository,
			themeService,
			siteService,
		}
		cleaner := worker.NewOrphanCleaner(lister, files, reporters, cfg.OrphanCleanupGrace, logger)
		// The job is what an administrator starts by hand: it never takes
		// files younger than MinManualCleanupGrace, whatever the setting.
		manualCleaner := worker.NewOrphanCleaner(lister, files, reporters,
			max(cfg.OrphanCleanupGrace, worker.MinManualCleanupGrace), logger)
		workerEngine.Register(worker.JobTypeStorageOrphanCleanup, manualCleaner.Handler())
		if cfg.OrphanCleanupInterval > 0 {
			workerEngine.Schedule("orphan_cleanup", "elgo:lock:orphan_cleanup", cfg.OrphanCleanupInterval, 0, func(taskCtx context.Context) error {
				_, runErr := cleaner.Run(taskCtx)
				return runErr
			})
		}
	}

	trashModules := api.TrashModules{
		Courses:      courseRepository,
		Activities:   activityRepository,
		Restorer:     activityService,
		Users:        iamRepository,
		Submissions:  assignmentRepository,
		Workshops:    workshopRepository,
		Databases:    databaseRepository,
		Imscp:        imscpRepository,
		Scorm:        scormRepository,
		H5p:          h5pRepository,
		Questions:    quizRepository,
		Certificates: certificateRepository,
	}
	trashService, err := trash.NewService(trash.Dependencies{
		Store:      trash.NewRepository(pool),
		Authorizer: checker,
		Bins:       api.NewTrashBins(trashModules),
		Activities: api.NewTrashActivities(activityRepository),
		Sources:    api.NewTrashFileSources(trashModules),
		Files:      files,
		Logger:     logger,
	})
	if err != nil {
		return nil, err
	}
	workerEngine.Schedule("trash_auto_purge", "elgo:lock:trash_auto_purge", trash.AutoPurgeInterval, 0, func(taskCtx context.Context) error {
		_, purgeErr := trashService.AutoPurge(taskCtx)
		return purgeErr
	})

	limits := api.NewRateLimits(ratelimit.New(ratelimit.NewRedisCounter(redisClient), logger),
		cfg.RateLimitLoginPerMinute, cfg.RateLimitEnrolPerMinute, cfg.TrustedProxies...)
	cluster := system.NewCluster(system.ClusterOptions{
		Redis:             redisClient,
		KeyPrefix:         opts.ClusterKeyPrefix,
		HeartbeatInterval: opts.HeartbeatInterval,
		HeartbeatTTL:      opts.HeartbeatTTL,
		NodeID:            cfg.NodeID,
		PodName:           cfg.PodName,
		PodNamespace:      cfg.PodNamespace,
		Version:           opts.Version,
		StorageDriver:     cfg.StorageDriver,
		TrustedProxyCount: len(cfg.TrustedProxies),
		HasConfigFile:     opts.HasConfigFile,
		WSStats:           hub.ConnectionStats,
		BrokerReady:       hub.BrokerReady,
		WorkerStatus:      func() (bool, bool) { return workerEngine.Enabled(), workerEngine.Running() },
		Logger:            logger,
	})
	live.cluster = cluster
	cluster.Start(context.WithoutCancel(ctx))
	live.onClose(func(closeCtx context.Context) error {
		if closeErr := cluster.Close(closeCtx); closeErr != nil {
			return closeErr
		}
		logger.Info("cluster heartbeat stopped")
		return nil
	})

	var storageHealth storage.HealthChecker
	if hc, ok := files.(storage.HealthChecker); ok {
		storageHealth = hc
	}
	if opts.Probes != nil {
		opts.Probes.SetLive(cluster.NodeID(), sqlcdb.New(pool), redisClient, storageHealth)
	}
	if opts.Metrics != nil {
		opts.Metrics.BindLive(
			func() bool { return opts.Probes == nil || !opts.Probes.IsDraining() },
			hub.ConnectionStats,
			func() (bool, bool) { return workerEngine.Enabled(), workerEngine.Running() },
		)
	}

	courseTransferService := coursetransfer.NewService(api.NewCourseTransferDeps(api.CourseTransferModules{
		Pool:           pool,
		Authorizer:     checker,
		Files:          files,
		CourseRepo:     courseRepository,
		CourseSvc:      courseService,
		ActivityRepo:   activityRepository,
		ActivitySvc:    activityService,
		QuizRepo:       quizRepository,
		CompletionRepo: completionRepository,
		AssignmentRepo: assignmentRepository,
		AssignmentSvc:  assignmentService,
		ForumRepo:      forumRepository,
		ChoiceRepo:     choiceRepository,
		FeedbackRepo:   feedbackRepository,
		GlossaryRepo:   glossaryRepository,
		StickyRepo:     stickyNotesRepository,
		WikiRepo:       wikiRepository,
		LessonRepo:     lessonRepository,
		LessonSvc:      lessonService,
		WorkshopRepo:   workshopRepository,
		WorkshopSvc:    workshopService,
		DatabaseRepo:   databaseRepository,
		ImscpRepo:      imscpRepository,
		ImscpSvc:       imscpService,
		ScormRepo:      scormRepository,
		ScormSvc:       scormService,
		H5pRepo:        h5pRepository,
		H5pSvc:         h5pService,
		AppVersion:     opts.Version,
	}), logger)

	router := httpserver.NewRouter(logger, cfg.FrontendOrigin, cfg.TrustedProxies...)
	api.Mount(router, api.NewServer(
		system.NewHandler(sqlcdb.New(pool), redisClient, logger).WithCluster(checker, cluster),
		iam.NewHandler(iamService, cfg.AppEnv == config.EnvProduction),
		cohort.NewHandler(cohortService),
		course.NewHandler(courseService),
		coursetransfer.NewHandler(courseTransferService, logger),
		activity.NewHandler(activityService, logger),
		assignment.NewHandler(assignmentService, logger),
		quiz.NewHandler(quizService),
		gradebook.NewHandler(gradebookService),
		theme.NewHandler(themeService, logger),
		site.NewHandler(siteService),
		forum.NewHandler(forumService),
		choice.NewHandler(choiceService),
		attendance.NewHandler(attendanceService),
		feedback.NewHandler(feedbackService),
		glossary.NewHandler(glossaryService),
		stickynotes.NewHandler(stickyNotesService),
		wiki.NewHandler(wikiService),
		lesson.NewHandler(lessonService),
		workshop.NewHandler(workshopService, logger),
		database.NewHandler(databaseService, logger),
		imscp.NewHandler(imscpService, logger),
		scorm.NewHandler(scormService, logger),
		h5p.NewHandler(h5pService, logger),
		completion.NewHandler(completionService),
		calendar.NewHandler(calendarService),
		notification.NewHandler(notificationService),
		certificate.NewHandler(certificateService),
		audit.NewHandler(auditService, logger),
		worker.NewHandler(workerEngine, checker),
		trash.NewHandler(trashService),
		downloads,
	), iamService, limits, logger)
	api.MountExamSocket(router, examSocket)
	api.MountProctorSocket(router, proctorSocket)
	api.MountForumSocket(router, forumSocket)
	api.MountNotificationSocket(router, notificationSocket)
	api.MountPackages(router, pkgserve.NewHandler(pkgserve.Options{
		Signer:         packageSigner,
		Sources:        map[string]pkgserve.Source{imscp.KindImscp: imscpService, scorm.KindScorm: scormService, h5p.KindH5p: h5pService},
		Files:          files,
		FrontendOrigin: cfg.FrontendOrigin,
		Logger:         logger,
	}))
	live.handler = router

	// Start the background worker and register its graceful drain closer so
	// in-flight jobs finish before Redis, storage, event bus, and Postgres close.
	if startErr := workerEngine.Start(context.WithoutCancel(ctx)); startErr != nil {
		return nil, startErr
	}
	live.onClose(func(closeCtx context.Context) error {
		if stopErr := workerEngine.Stop(closeCtx); stopErr != nil {
			return stopErr
		}
		logger.Info("background worker stopped")
		return nil
	})

	// The sweeper closes the attempts of students who left before their time
	// ran out. It stops first: a sweep that is cut short rolls back and is
	// redone by the next instance, and the hub and the bus announce what it
	// closed.
	sweepCtx, cancelSweep := context.WithCancel(context.WithoutCancel(ctx))
	sweeping := make(chan struct{})
	go func() {
		defer close(sweeping)
		quiz.NewSweeper(quizService, quiz.SweepInterval, logger).Run(sweepCtx)
	}()
	live.onClose(func(context.Context) error {
		cancelSweep()
		<-sweeping
		logger.Info("quiz sweeper stopped")
		return nil
	})

	return live, nil
}

// StorageOptions selects the file storage that cfg describes.
func StorageOptions(cfg config.Config) storage.Options {
	return storage.Options{
		Driver: cfg.StorageDriver, LocalDir: cfg.StorageLocalDir, SigningSecret: cfg.StorageSigningSecret,
		S3: storage.S3Options{
			Endpoint:        cfg.StorageS3Endpoint,
			Region:          cfg.StorageS3Region,
			Bucket:          cfg.StorageS3Bucket,
			AccessKeyID:     cfg.StorageS3AccessKeyID,
			SecretAccessKey: cfg.StorageS3SecretAccessKey,
			Prefix:          cfg.StorageS3Prefix,
			ForcePathStyle:  cfg.StorageS3ForcePathStyle,
		},
	}
}
