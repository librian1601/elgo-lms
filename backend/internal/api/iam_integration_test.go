package api

// Integration tests of the HTTP, service and repository layers against a real
// PostgreSQL (TEST_DATABASE_URL, migrated) and Redis (REDIS_ADDR, database
// TEST_REDIS_DB). They are skipped when TEST_DATABASE_URL is not set. Every
// test creates its own users and removes them again; the seeded roles and
// capabilities are only read.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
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
	dbmod "github.com/librian1601/elgo-lms/backend/internal/modules/database"
	"github.com/librian1601/elgo-lms/backend/internal/modules/feedback"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/modules/glossary"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/modules/h5p"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/imscp"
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
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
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
	// The rate limits of the server's defaults, so that the tests show they
	// leave room for ordinary use.
	integrationLoginsPerMinute     = 20
	integrationEnrolmentsPerMinute = 15

	integrationSecret   = "integration-test-secret-of-32-chars!"
	integrationPassword = "integration-password"
	refreshCookie       = "elgo_refresh_token"
	cleanupTimeout      = 10 * time.Second
	// integrationSettleDelay stands in for the delay of the live server.
	integrationSettleDelay = 200 * time.Millisecond
	// bulkCleanupTimeout covers deleting 1,000 users, which fires every foreign
	// key trigger per row and competes for CPU with the parallel -race tests.
	bulkCleanupTimeout = 60 * time.Second
	frontendOrigin     = "http://localhost:5173"
)

// ---- harness ----

type integration struct {
	pool    *pgxpool.Pool
	redis   *redis.Client
	repo    *iam.Repository
	checker *rbac.Checker
	service *iam.Service
	server  *httptest.Server
	bus     *eventbus.Bus
	// uploads is the temporary directory of the file store.
	uploads     string
	activities  *activity.Repository
	quizzes     *quiz.Service
	cohorts     *cohort.Service
	completions *completion.Service
	worker      *worker.Engine
	// trash is the recycle bin; files and reporters let a test run the orphan
	// storage cleanup over the uploads.
	trash     *trash.Service
	files     *storage.LocalStore
	reporters []worker.KeyReporter
	// hub serves the live exam WebSocket, through Redis like in production.
	hub    *realtime.Hub
	limits RateLimits
	// mails holds the emails sent, unless a test connects a real SMTP sender.
	mails *mailbox
	// logins holds the login names the test tried, whose rate limit counters
	// are removed when it ends.
	logins sync.Map
}

// testSetting reads key from the environment or the nearest .env file. Tests run
// in the package directory, so the repository root is three levels up.
func testSetting(t *testing.T, key string) string {
	t.Helper()
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	for _, path := range []string{".env", "../.env", "../../.env", "../../../.env"} {
		values, err := godotenv.Read(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		return values[key]
	}
	return ""
}

// defaultTestRedisDB keeps the tests away from development (REDIS_DB, 0 by
// default) and from the load test (cmd/loadtest-exam, 15 by default).
const defaultTestRedisDB = 14

// testRedisDB is the Redis database of the tests: TEST_REDIS_DB, never the
// REDIS_DB of development, whose permission cache and sessions the tests would
// otherwise read and delete.
func testRedisDB(t *testing.T) int {
	t.Helper()
	parse := func(key string, fallback int) int {
		raw := strings.TrimSpace(testSetting(t, key))
		if raw == "" {
			return fallback
		}
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			t.Fatalf("%s=%q: must be a Redis database number", key, raw)
		}
		return value
	}
	testDB := parse("TEST_REDIS_DB", defaultTestRedisDB)
	// An unset REDIS_DB means database 0 to the server, see platform/config.
	if devDB := parse("REDIS_DB", 0); testDB == devDB {
		t.Fatalf("TEST_REDIS_DB=%d is the Redis database of development (REDIS_DB); choose another one", testDB)
	}
	return testDB
}

// newIntegration wires the application as cmd/server does. A non-nil resolver
// replaces the real hierarchy with a stub.
func newIntegration(t *testing.T, resolver rbac.ContextResolver) *integration {
	t.Helper()

	databaseURL := testSetting(t, "TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	redisAddr := testSetting(t, "REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	redisDB := testRedisDB(t)

	pool, err := db.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(pool.Close)

	// These tests write and delete rows, so refuse anything but a test database.
	var database string
	var seededRoles int
	if err = pool.QueryRow(t.Context(), "SELECT current_database()").Scan(&database); err != nil {
		t.Fatalf("TEST_DATABASE_URL is unreachable: %v", err)
	}
	if !strings.HasSuffix(database, "_test") {
		t.Fatalf("TEST_DATABASE_URL points at %q; its name must end in _test", database)
	}
	err = pool.QueryRow(t.Context(),
		"SELECT COUNT(*) FROM roles WHERE slug IN ('system_admin', 'course_creator', 'teacher', 'student')",
	).Scan(&seededRoles)
	if err != nil || seededRoles != 4 {
		t.Fatalf("%s is not migrated (seeded roles = %d, err = %v): run goose up on it", database, seededRoles, err)
	}

	redisClient := redis.New(redis.Options{Addr: redisAddr, Password: testSetting(t, "REDIS_PASSWORD"), DB: redisDB})
	t.Cleanup(func() {
		if closeErr := redisClient.Close(); closeErr != nil {
			t.Errorf("close redis: %v", closeErr)
		}
	})
	// The checker would silently fall back to PostgreSQL, so insist on Redis.
	if err = redisClient.HealthCheck(t.Context()); err != nil {
		t.Fatalf("redis at %s: %v", redisAddr, err)
	}

	logger := slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelError}))
	bus := eventbus.New(logger)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if closeErr := bus.Close(ctx); closeErr != nil {
			t.Errorf("close event bus: %v", closeErr)
		}
	})

	repo := iam.NewRepository(pool)
	activityRepo := activity.NewRepository(pool)
	assignmentRepo := assignment.NewRepository(pool, NewAssignmentActivityWriter(activityRepo))
	quizRepo := quiz.NewRepository(pool, NewQuizActivityWriter(activityRepo))
	forumRepo := forum.NewRepository(pool, NewForumActivityWriter(activityRepo))
	choiceRepo := choice.NewRepository(pool, NewChoiceActivityWriter(activityRepo))
	feedbackRepo := feedback.NewRepository(pool, NewFeedbackActivityWriter(activityRepo))
	glossaryRepo := glossary.NewRepository(pool, NewGlossaryActivityWriter(activityRepo))
	stickyNotesRepo := stickynotes.NewRepository(pool, NewStickyNotesActivityWriter(activityRepo))
	wikiRepo := wiki.NewRepository(pool, NewWikiActivityWriter(activityRepo))
	lessonRepo := lesson.NewRepository(pool, NewLessonActivityWriter(activityRepo))
	workshopRepo := workshop.NewRepository(pool, NewWorkshopActivityWriter(activityRepo))
	databaseRepo := dbmod.NewRepository(pool, NewDatabaseActivityWriter(activityRepo))
	imscpRepo := imscp.NewRepository(pool, NewImscpActivityWriter(activityRepo))
	scormRepo := scorm.NewRepository(pool, NewScormActivityWriter(activityRepo))
	h5pRepo := h5p.NewRepository(pool, NewH5pActivityWriter(activityRepo))
	attendanceRepo := attendance.NewRepository(pool, NewAttendanceActivityWriter(activityRepo))
	courseRepo := course.NewRepository(pool, repo, activityRepo)
	activityRepo.SetSectionGuard(courseRepo)
	if resolver == nil {
		resolver = activity.NewContextResolver(activityRepo, course.NewContextResolver(courseRepo))
	}
	// Removed with everything in it when the test ends.
	uploads := t.TempDir()
	files, err := storage.NewLocal(uploads, integrationSecret)
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := files.Close(); closeErr != nil {
			t.Errorf("close storage: %v", closeErr)
		}
	})
	checker := rbac.NewChecker(repo, rbac.NewRedisCache(redisClient), resolver, logger)
	tokens := iam.NewTokenIssuer(integrationSecret, 15*time.Minute)
	service, err := iam.NewService(t.Context(), repo, checker, bus, files, tokens, time.Hour, logger)
	if err != nil {
		t.Fatalf("iam.NewService: %v", err)
	}

	activityService := activity.NewService(activityRepo, checker, resolver,
		NewCourseSections(courseRepo), files, bus, logger)
	courseGroups := NewCourseGroups(courseRepo)
	assignmentService := assignment.NewService(assignment.Dependencies{
		Store:      assignmentRepo,
		Activities: NewAssignmentActivities(activityService),
		Enrolments: NewEnrolments(courseRepo),
		Groups:     courseGroups,
		Courses:    NewCourseSections(courseRepo),
		Directory:  NewAssignmentDirectory(service),
		Authorizer: checker,
		Files:      files,
		Publisher:  bus,
		Logger:     logger,
	})

	hub := realtime.NewHub(realtime.NewRedisBroker(redisClient, logger), logger, realtime.Options{})
	tickets := realtime.NewRedisTicketStore(redisClient)
	quizService := quiz.NewService(quiz.Dependencies{
		Store:      quizRepo,
		Activities: NewQuizActivities(activityService),
		Courses:    NewQuizCourses(courseRepo),
		Enrolments: NewEnrolments(courseRepo),
		Groups:     courseGroups,
		Directory:  NewQuizDirectory(service),
		Authorizer: checker,
		Publisher:  bus,
		Signals:    hub,
		Tickets:    tickets,
		Presence:   quiz.NewRedisPresenceStore(redisClient),
		Media:      NewQuizCourseMedia(activityService),
		Logger:     logger,
	})
	forumService := forum.NewService(forum.Dependencies{
		Store:      forumRepo,
		Activities: NewForumActivities(activityService),
		Enrolments: NewEnrolments(courseRepo),
		Groups:     courseGroups,
		Directory:  NewForumDirectory(service),
		Publisher:  bus,
		Tickets:    tickets,
		Logger:     logger,
	})
	t.Cleanup(forum.Subscribe(bus, hub))
	choiceService := choice.NewService(choice.Dependencies{
		Store:      choiceRepo,
		Activities: NewChoiceActivities(activityService),
		Enrolments: NewEnrolments(courseRepo),
		Directory:  NewChoiceDirectory(service),
		Publisher:  bus,
		Logger:     logger,
	})
	feedbackService := feedback.NewService(feedback.Dependencies{
		Store:      feedbackRepo,
		Activities: NewFeedbackActivities(activityService),
		Enrolments: NewEnrolments(courseRepo),
		Directory:  NewFeedbackDirectory(service),
		Publisher:  bus,
		Logger:     logger,
	})
	glossaryService := glossary.NewService(glossary.Dependencies{
		Store:      glossaryRepo,
		Activities: NewGlossaryActivities(activityService),
		Enrolments: NewEnrolments(courseRepo),
		Directory:  NewGlossaryDirectory(service),
		Publisher:  bus,
		Logger:     logger,
	})
	stickyNotesService := stickynotes.NewService(stickynotes.Dependencies{
		Store:      stickyNotesRepo,
		Activities: NewStickyNotesActivities(activityService),
		Enrolments: NewEnrolments(courseRepo),
		Directory:  NewStickyNotesDirectory(service),
		Publisher:  bus,
		Logger:     logger,
	})
	wikiService := wiki.NewService(wiki.Dependencies{
		Store:      wikiRepo,
		Activities: NewWikiActivities(activityService),
		Enrolments: NewEnrolments(courseRepo),
		Directory:  NewWikiDirectory(service),
		Publisher:  bus,
		Logger:     logger,
	})
	lessonService := lesson.NewService(lesson.Dependencies{
		Store:      lessonRepo,
		Activities: NewLessonActivities(activityService),
		Enrolments: NewEnrolments(courseRepo),
		Directory:  NewLessonDirectory(service),
		Publisher:  bus,
		Logger:     logger,
	})
	workshopService := workshop.NewService(workshop.Dependencies{
		Store:        workshopRepo,
		Activities:   NewWorkshopActivities(activityService),
		Roster:       NewWorkshopRoster(courseRepo),
		CourseLimits: NewCourseSections(courseRepo),
		Directory:    NewWorkshopDirectory(service),
		Files:        files,
		Publisher:    bus,
		Logger:       logger,
	})
	databaseService := dbmod.NewService(dbmod.Dependencies{
		Store:        databaseRepo,
		Activities:   NewDatabaseActivities(activityService),
		Enrolments:   NewEnrolments(courseRepo),
		CourseLimits: NewCourseSections(courseRepo),
		Directory:    NewDatabaseDirectory(service),
		Files:        files,
		Publisher:    bus,
		Logger:       logger,
	})
	packageSigner, err := pkgserve.NewSigner(integrationSecret)
	if err != nil {
		t.Fatalf("pkgserve.NewSigner: %v", err)
	}
	imscpService := imscp.NewService(imscp.Dependencies{
		Store:        imscpRepo,
		Activities:   NewImscpActivities(activityService),
		CourseLimits: NewCourseSections(courseRepo),
		Files:        files,
		Signer:       packageSigner,
		Publisher:    bus,
		Logger:       logger,
	})
	scormService := scorm.NewService(scorm.Dependencies{
		Store:        scormRepo,
		Activities:   NewScormActivities(activityService),
		CourseLimits: NewCourseSections(courseRepo),
		Enrolments:   NewEnrolments(courseRepo),
		Directory:    NewScormDirectory(service),
		Files:        files,
		Signer:       packageSigner,
		Publisher:    bus,
		Logger:       logger,
	})
	h5pService := h5p.NewService(h5p.Dependencies{
		Store:        h5pRepo,
		Activities:   NewH5pActivities(activityService),
		CourseLimits: NewCourseSections(courseRepo),
		Enrolments:   NewEnrolments(courseRepo),
		Directory:    NewH5pDirectory(service),
		Files:        files,
		Signer:       packageSigner,
		Publisher:    bus,
		Logger:       logger,
	})
	attendanceService := attendance.NewService(attendance.Dependencies{
		Store:      attendanceRepo,
		Activities: NewAttendanceActivities(activityService),
		Roster:     NewAttendanceRoster(courseRepo),
		Groups:     courseGroups,
		Directory:  NewAttendanceDirectory(service),
		Publisher:  bus,
		Logger:     logger,
	})
	forumSocket, err := realtime.NewHandler(hub, realtime.HandlerConfig{
		AllowedOrigin: frontendOrigin, Namespace: "forum", Resolver: forum.NewLive(forumService), Tokens: service, Tickets: tickets,
	})
	if err != nil {
		t.Fatalf("realtime.NewHandler: %v", err)
	}
	gradebookService := gradebook.NewService(gradebook.Dependencies{
		Store:      gradebook.NewRepository(pool),
		Courses:    NewGradebookCourses(courseRepo),
		Roster:     NewGradebookRoster(courseRepo),
		Groups:     courseGroups,
		Directory:  NewGradebookDirectory(service),
		Activities: NewGradebookActivities(activityService),
		Authorizer: checker,
		Publisher:  bus,
		Logger:     logger,
	})
	t.Cleanup(gradebookService.Subscribe(bus))
	completionRepo := completion.NewRepository(pool)
	completionService := completion.NewService(completion.Dependencies{
		Store:      completionRepo,
		Authorizer: checker,
		Courses:    NewCompletionCourses(courseRepo),
		Activities: NewCompletionActivities(activityService),
		Roster:     NewCompletionRoster(courseRepo),
		Directory:  NewCompletionDirectory(service),
		Publisher:  bus,
		Logger:     logger,
	})
	activityService.SetPrerequisiteGuard(completionService)
	t.Cleanup(completionService.Subscribe(bus))
	live := quiz.NewLive(quizService)
	hub.SetHooks(live.Hooks())
	socket, err := realtime.NewHandler(hub, realtime.HandlerConfig{
		AllowedOrigin: frontendOrigin, Namespace: "quiz", Resolver: live, Tokens: service, Tickets: tickets,
	})
	if err != nil {
		t.Fatalf("realtime.NewHandler: %v", err)
	}
	proctorSocket, err := realtime.NewHandler(hub, realtime.HandlerConfig{
		AllowedOrigin: frontendOrigin, Namespace: "proctor", Resolver: quiz.NewProctorLive(quizService), Tokens: service, Tickets: tickets,
	})
	if err != nil {
		t.Fatalf("realtime.NewHandler(proctor): %v", err)
	}
	notificationSocket, err := realtime.NewHandler(hub, realtime.HandlerConfig{
		AllowedOrigin: frontendOrigin, Namespace: "notification", Resolver: notification.NewLive(), Tokens: service, Tickets: tickets,
	})
	if err != nil {
		t.Fatalf("realtime.NewHandler(notification): %v", err)
	}
	if err = hub.StartTimerHeartbeat(t.Context(), time.Second, live); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}

	themeService := theme.NewService(theme.Dependencies{
		Store:      theme.NewRepository(pool),
		Cache:      theme.NewRedisCache(redisClient),
		Authorizer: checker,
		Files:      files,
		Publisher:  bus,
		Logger:     logger,
	})
	quizService.SetReportContext(NewQuizReportContext(themeService, courseRepo))
	siteRepo := site.NewRepository(pool)
	siteService := site.NewService(site.Dependencies{
		Store:      siteRepo,
		Portal:     siteRepo,
		Languages:  siteRepo,
		Files:      files,
		Counter:    NewInstitutionCounter(courseRepo, repo),
		Cache:      site.NewRedisCache(redisClient),
		Authorizer: checker,
		Publisher:  bus,
		Logger:     logger,
	})
	service.SetLocaleValidator(siteService)
	secrets, err := secretbox.New(integrationSecret)
	if err != nil {
		t.Fatalf("secretbox.New: %v", err)
	}
	mails := &mailbox{}
	service.SetMail(iam.Mail{
		Box: secrets, NewSender: mails.sender, Site: NewMailSite(themeService, siteService), FrontendOrigin: frontendOrigin,
	})
	t.Cleanup(service.Subscribe(bus))

	courseService := course.NewService(courseRepo, checker, NewDirectory(service), files, bus, logger)
	courseService.SetLocaleValidator(siteService)
	cohortService := cohort.NewService(
		cohort.NewRepository(pool),
		checker,
		NewCohortDirectory(service),
		NewCohortCategories(courseService),
		NewCohortCourses(courseService),
		bus,
		logger,
	)
	t.Cleanup(cohortService.Subscribe(bus))
	service.SetCohorts(NewIAMCohorts(cohortService))

	streamSuffix := uuid.NewString()
	streamKey := "elgo:test:jobs:stream:" + streamSuffix
	dlqKey := "elgo:test:jobs:dlq:" + streamSuffix
	workerEngine := worker.New(worker.NewRepository(pool), redisClient, logger, worker.Options{
		StreamKey:     streamKey,
		DLQStreamKey:  dlqKey,
		GroupName:     "elgo:test:workers:" + streamSuffix,
		Concurrency:   2,
		BaseBackoff:   25 * time.Millisecond,
		MaxBackoff:    100 * time.Millisecond,
		ReadBlock:     50 * time.Millisecond,
		ClaimIdle:     time.Second,
		ClaimInterval: 500 * time.Millisecond,
		Enabled:       true,
	})
	workerEngine.Register(worker.JobTypeIAMUserImport, service.HandleAsyncUserImportJob)
	workerEngine.Register(worker.JobTypeCohortSync, cohortService.HandleCohortSyncJob)
	calendarService := calendar.NewService(NewCalendarDeps(CalendarModules{
		Tokens:         calendar.NewRepository(pool),
		IAM:            service,
		Courses:        courseService,
		Activities:     activityRepo,
		Assignments:    assignmentRepo,
		Quizzes:        quizRepo,
		Attendance:     attendanceRepo,
		SiteRepo:       siteRepo,
		Theme:          themeService,
		FrontendOrigin: frontendOrigin,
	}))
	notificationService := notification.NewService(NewNotificationDeps(NotificationModules{
		Store:        notification.NewRepository(pool),
		Broadcaster:  hub,
		Tickets:      tickets,
		Enqueuer:     workerEngine,
		IAMService:   service,
		IAMRepo:      repo,
		CourseRepo:   courseRepo,
		ActivityRepo: activityRepo,
		ForumRepo:    forumRepo,
		SiteService:  siteService,
		SiteRepo:     siteRepo,
		Logger:       logger,
	}))
	t.Cleanup(notificationService.Subscribe(bus))
	certificateRepo := certificate.NewRepository(pool)
	certificateService := certificate.NewService(NewCertificateDeps(CertificateModules{
		Store:          certificateRepo,
		Authorizer:     checker,
		Courses:        courseRepo,
		Users:          service,
		Profiles:       repo,
		Completion:     completionService,
		Gradebook:      gradebookService,
		Theme:          themeService,
		Site:           siteService,
		Files:          files,
		Publisher:      bus,
		FrontendOrigin: frontendOrigin,
		SettleDelay:    integrationSettleDelay,
		Logger:         logger,
	}))
	t.Cleanup(certificateService.Subscribe(bus))
	auditService := audit.NewService(NewAuditDeps(AuditModules{
		Store:      audit.NewRepository(pool),
		Authorizer: checker,
		Accounts:   repo,
		Courses:    courseRepo,
		Site:       siteService,
		Logger:     logger,
	}))
	t.Cleanup(auditService.Subscribe(bus))
	workerEngine.Register(notification.JobTypeSendEmail, notificationService.HandleSendEmailJob)
	reporters := []worker.KeyReporter{repo, courseRepo, activityRepo, assignmentRepo, workshopRepo, databaseRepo, imscpRepo, scormRepo, h5pRepo, certificateRepo, themeService, siteService}
	workerEngine.Register(worker.JobTypeStorageOrphanCleanup,
		worker.NewOrphanCleaner(files, files, reporters, worker.MinManualCleanupGrace, logger).Handler())
	t.Cleanup(assignmentService.Subscribe(bus))
	t.Cleanup(quizService.Subscribe(bus))
	t.Cleanup(lessonService.Subscribe(bus))
	t.Cleanup(scormService.Subscribe(bus))
	t.Cleanup(workshopService.Subscribe(bus))
	trashModules := TrashModules{
		Courses:      courseRepo,
		Activities:   activityRepo,
		Restorer:     activityService,
		Users:        repo,
		Submissions:  assignmentRepo,
		Workshops:    workshopRepo,
		Databases:    databaseRepo,
		Imscp:        imscpRepo,
		Scorm:        scormRepo,
		H5p:          h5pRepo,
		Questions:    quizRepo,
		Certificates: certificateRepo,
	}
	trashService, err := trash.NewService(trash.Dependencies{
		Store:      trash.NewRepository(pool),
		Authorizer: checker,
		Bins:       NewTrashBins(trashModules),
		Activities: NewTrashActivities(activityRepo),
		Sources:    NewTrashFileSources(trashModules),
		Files:      files,
		Logger:     logger,
	})
	if err != nil {
		t.Fatalf("trash.NewService: %v", err)
	}
	service.SetAsyncImport(workerEngine, NewRedisImportBlobStore(redisClient), integrationSecret)
	cohortService.SetAsyncSync(workerEngine, cohort.DefaultAsyncSyncThreshold)
	if startErr := workerEngine.Start(t.Context()); startErr != nil {
		t.Fatalf("worker.Start: %v", startErr)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if stopErr := workerEngine.Stop(ctx); stopErr != nil {
			t.Errorf("stop worker: %v", stopErr)
		}
		if delErr := redisClient.Del(ctx, streamKey, dlqKey).Err(); delErr != nil {
			t.Errorf("cleanup worker streams: %v", delErr)
		}
	})

	clusterKeyPrefix := "elgo:test:cluster:" + uuid.NewString() + ":nodes:"
	cluster := system.NewCluster(system.ClusterOptions{
		Redis:             redisClient,
		KeyPrefix:         clusterKeyPrefix,
		HeartbeatInterval: 250 * time.Millisecond,
		HeartbeatTTL:      5 * time.Second,
		Version:           "test",
		StorageDriver:     storage.DriverLocal,
		TrustedProxyCount: 0,
		HasConfigFile:     false,
		WSStats:           hub.ConnectionStats,
		BrokerReady:       hub.BrokerReady,
		WorkerStatus:      func() (bool, bool) { return workerEngine.Enabled(), workerEngine.Running() },
		Logger:            logger,
	})
	cluster.Start(t.Context())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if closeErr := cluster.Close(ctx); closeErr != nil {
			t.Errorf("close cluster heartbeat: %v", closeErr)
		}
	})

	probes := system.NewProbes("live", cluster.NodeID(), logger)
	probes.SetLive(cluster.NodeID(), sqlcdb.New(pool), redisClient, files)

	courseTransferService := coursetransfer.NewService(NewCourseTransferDeps(CourseTransferModules{
		Pool:           pool,
		Authorizer:     checker,
		Files:          files,
		CourseRepo:     courseRepo,
		CourseSvc:      courseService,
		ActivityRepo:   activityRepo,
		ActivitySvc:    activityService,
		QuizRepo:       quizRepo,
		CompletionRepo: completionRepo,
		AssignmentRepo: assignmentRepo,
		AssignmentSvc:  assignmentService,
		ForumRepo:      forumRepo,
		ChoiceRepo:     choiceRepo,
		FeedbackRepo:   feedbackRepo,
		GlossaryRepo:   glossaryRepo,
		StickyRepo:     stickyNotesRepo,
		WikiRepo:       wikiRepo,
		LessonRepo:     lessonRepo,
		LessonSvc:      lessonService,
		WorkshopRepo:   workshopRepo,
		WorkshopSvc:    workshopService,
		DatabaseRepo:   databaseRepo,
		ImscpRepo:      imscpRepo,
		ImscpSvc:       imscpService,
		ScormRepo:      scormRepo,
		ScormSvc:       scormService,
		H5pRepo:        h5pRepo,
		H5pSvc:         h5pService,
		AppVersion:     "test",
	}), logger)

	limits := NewRateLimits(ratelimit.New(ratelimit.NewRedisCounter(redisClient), logger),
		integrationLoginsPerMinute, integrationEnrolmentsPerMinute)
	router := httpserver.NewRouter(logger, frontendOrigin)
	router.Get(system.HealthzPath, probes.ServeHealthz)
	router.Get(system.ReadyzPath, probes.ServeReadyz)
	Mount(router, NewServer(
		system.NewHandler(sqlcdb.New(pool), redisClient, logger).WithCluster(checker, cluster),
		iam.NewHandler(service, false),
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
		dbmod.NewHandler(databaseService, logger),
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
		files,
	), service, limits, logger)
	MountExamSocket(router, socket)
	MountProctorSocket(router, proctorSocket)
	MountForumSocket(router, forumSocket)
	MountNotificationSocket(router, notificationSocket)
	MountPackages(router, pkgserve.NewHandler(pkgserve.Options{
		Signer:         packageSigner,
		Sources:        map[string]pkgserve.Source{imscp.KindImscp: imscpService, scorm.KindScorm: scormService, h5p.KindH5p: h5pService},
		Files:          files,
		FrontendOrigin: frontendOrigin,
		Logger:         logger,
	}))
	// httptest listens on a random loopback port.
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	// Runs before the server, Redis and the bus are closed.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if closeErr := hub.Close(ctx); closeErr != nil {
			t.Errorf("close hub: %v", closeErr)
		}
	})
	select {
	case <-hub.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("the realtime hub never subscribed to Redis")
	}

	it := &integration{
		activities: activityRepo,
		pool:       pool, redis: redisClient, repo: repo, checker: checker, service: service, server: server, bus: bus,
		uploads: uploads, quizzes: quizService, cohorts: cohortService, completions: completionService, worker: workerEngine,
		hub: hub, limits: limits, mails: mails, trash: trashService, files: files, reporters: reporters,
	}
	// Runs before Redis is closed.
	t.Cleanup(func() { it.removeLoginCounters(t) })
	return it
}

// removeLoginCounters deletes the rate limit counters of the logins the test
// tried. httptest clients connect from the loopback address.
func (it *integration) removeLoginCounters(t *testing.T) {
	t.Helper()
	var keys []string
	it.logins.Range(func(stored, _ any) bool {
		login, ok := stored.(string)
		if !ok {
			t.Errorf("login %v is not a string", stored)
			return true
		}
		for _, address := range []string{"127.0.0.1", "::1"} {
			keys = append(keys, ratelimit.KeyPrefix+it.limits.Login.Name+":"+loginKey(address, login))
		}
		return true
	})
	if len(keys) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if err := it.redis.Del(ctx, keys...).Err(); err != nil {
		t.Errorf("delete login counters: %v", err)
	}
}

type account struct {
	ID       uuid.UUID
	Email    string
	Username string
}

// uniqueName is safe to use as a username and as a search tag.
func uniqueName() string {
	return "it" + strings.ReplaceAll(uuid.NewString(), "-", "")
}

// createAccount stores a user with integrationPassword and, if roleSlug is set,
// that role in the system context.
func (it *integration) createAccount(t *testing.T, roleSlug string) account {
	t.Helper()

	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	name := uniqueName()
	created := account{ID: id, Email: name + "@Example.test", Username: name}
	hash, err := iam.HashPassword(t.Context(), integrationPassword)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	it.removeAfterTest(t, id)
	verifiedAt := time.Now()
	_, err = it.repo.CreateUser(t.Context(), iam.User{
		ID: id, Email: created.Email, Username: name, FirstName: "Integration", LastName: name,
		PasswordHash: hash, AuthMethod: iam.AuthManual, EmailVisibility: iam.EmailVisibleToCourseParticipants,
		EmailVerifiedAt: &verifiedAt, ApprovalStatus: iam.ApprovalApproved,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if roleSlug == "" {
		return created
	}

	role, err := it.repo.GetRoleBySlug(t.Context(), roleSlug)
	if err != nil {
		t.Fatalf("role %s: %v", roleSlug, err)
	}
	assignmentID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	_, err = it.repo.CreateRoleAssignment(t.Context(), iam.RoleAssignment{
		ID: assignmentID, UserID: id, RoleID: role.ID, ContextType: rbac.ContextSystem,
	})
	if err != nil {
		t.Fatalf("assign %s: %v", roleSlug, err)
	}
	return created
}

// removeAfterTest deletes the user, cascading to tokens and role assignments,
// and the user's cached permissions.
func (it *integration) removeAfterTest(t *testing.T, userID uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		// t.Context is already cancelled during cleanup.
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()

		if _, err := it.pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID); err != nil {
			t.Errorf("delete user %s: %v", userID, err)
		}
		keys := append(it.scanKeys(ctx, t, "rbac:s:"+userID.String()+":*"), "rbac:v:"+userID.String())
		// The self enrolment and password change counters of the user.
		for _, rule := range []ratelimit.Rule{it.limits.Enrol, it.limits.Password} {
			keys = append(keys, it.scanKeys(ctx, t, ratelimit.KeyPrefix+rule.Name+":"+userID.String()+":*")...)
		}
		if err := it.redis.Del(ctx, keys...).Err(); err != nil {
			t.Errorf("delete cache of %s: %v", userID, err)
		}
	})
}

func (it *integration) scanKeys(ctx context.Context, t *testing.T, pattern string) []string {
	t.Helper()
	var keys []string
	iterator := it.redis.Scan(ctx, 0, pattern, 100).Iterator()
	for key := range iterator.Vals(ctx) {
		keys = append(keys, key)
	}
	if err := iterator.Err(); err != nil {
		t.Errorf("scan %s: %v", pattern, err)
	}
	return keys
}

// ---- HTTP helpers ----

type call struct {
	method, path string
	token        string // Bearer access token
	refresh      string // refresh token cookie
	origin       string // Origin header, for a cross-origin request
	body         any
}

type reply struct {
	status  int
	header  http.Header
	cookies []*http.Cookie
	body    []byte
}

// send is safe to use from any goroutine.
func (it *integration) send(ctx context.Context, c call) (result reply, err error) {
	if login, ok := c.body.(generated.LoginRequest); ok {
		it.logins.Store(login.Login, true)
	}
	var body io.Reader
	if c.body != nil {
		raw, marshalErr := json.Marshal(c.body)
		if marshalErr != nil {
			return reply{}, marshalErr
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, c.method, it.server.URL+c.path, body)
	if err != nil {
		return reply{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.refresh != "" {
		req.AddCookie(&http.Cookie{Name: refreshCookie, Value: c.refresh})
	}
	if c.origin != "" {
		req.Header.Set("Origin", c.origin)
	}

	res, err := it.server.Client().Do(req)
	if err != nil {
		return reply{}, err
	}
	defer func() { err = errors.Join(err, res.Body.Close()) }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return reply{}, err
	}
	return reply{status: res.StatusCode, header: res.Header, cookies: res.Cookies(), body: raw}, nil
}

// expect performs the call and stops the test unless it answers with status.
func (it *integration) expect(t *testing.T, status int, c call) reply {
	t.Helper()
	result, err := it.send(t.Context(), c)
	if err != nil {
		t.Fatalf("%s %s: %v", c.method, c.path, err)
	}
	if result.status != status {
		t.Fatalf("%s %s = %d %s, want %d", c.method, c.path, result.status, result.body, status)
	}
	return result
}

func decode[T any](t *testing.T, r reply) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(r.body, &value); err != nil {
		t.Fatalf("decode %q: %v", r.body, err)
	}
	return value
}

func (r reply) cookie(t *testing.T) *http.Cookie {
	t.Helper()
	if len(r.cookies) != 1 || r.cookies[0].Name != refreshCookie {
		t.Fatalf("cookies = %v, want only %s", r.cookies, refreshCookie)
	}
	return r.cookies[0]
}

func assertSessionCookie(t *testing.T, r reply) {
	t.Helper()
	cookie := r.cookie(t)
	// Secure is off because the handler is built for a non-production APP_ENV.
	if cookie.Value == "" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode ||
		cookie.Path != "/api/v1/auth" || cookie.MaxAge <= 0 || cookie.Secure {
		t.Errorf("session cookie = %s", cookie)
	}
}

func assertClearedCookie(t *testing.T, r reply) {
	t.Helper()
	if cookie := r.cookie(t); cookie.Value != "" || cookie.MaxAge >= 0 || cookie.Path != "/api/v1/auth" {
		t.Errorf("cookie was not cleared: %s", cookie)
	}
}

type session struct{ access, refresh string }

func sessionFrom(t *testing.T, r reply) session {
	t.Helper()
	body := decode[generated.SessionResponse](t, r)
	return session{access: body.AccessToken, refresh: r.cookie(t).Value}
}

func loginCall(login, password string) call {
	return call{method: http.MethodPost, path: "/api/v1/auth/login", body: generated.LoginRequest{Login: login, Password: password}}
}

func (it *integration) login(t *testing.T, login string) session {
	t.Helper()
	return sessionFrom(t, it.expect(t, http.StatusOK, loginCall(login, integrationPassword)))
}

func refreshCall(token string) call {
	return call{method: http.MethodPost, path: "/api/v1/auth/refresh", refresh: token}
}

func meCall(token string) call {
	return call{method: http.MethodGet, path: "/api/v1/auth/me", token: token}
}

func userPath(id uuid.UUID) string { return "/api/v1/users/" + id.String() }

// familyTokens counts the refresh tokens in the family of raw, and how many of
// them are not revoked.
func (it *integration) familyTokens(t *testing.T, raw string) (total, active int) {
	t.Helper()
	sum := sha256.Sum256([]byte(raw))
	err := it.pool.QueryRow(t.Context(), `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE revoked_at IS NULL)
		FROM refresh_tokens
		WHERE family_id = (SELECT family_id FROM refresh_tokens WHERE token_hash = $1)`,
		hex.EncodeToString(sum[:]),
	).Scan(&total, &active)
	if err != nil {
		t.Fatalf("count family: %v", err)
	}
	return total, active
}

// ---- auth flows ----

func TestIntegrationLogin(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	user := it.createAccount(t, "student")

	tests := []struct {
		name, login, password string
		status                int
	}{
		{"email", user.Email, integrationPassword, http.StatusOK},
		{"email in another case", strings.ToUpper(user.Email), integrationPassword, http.StatusOK},
		{"username", user.Username, integrationPassword, http.StatusOK},
		{"wrong password", user.Username, "not-the-password", http.StatusUnauthorized},
		{"unknown account", uniqueName(), integrationPassword, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := it.expect(t, tt.status, loginCall(tt.login, tt.password))
			if tt.status != http.StatusOK {
				if len(result.cookies) != 0 {
					t.Errorf("a failed login set cookies: %v", result.cookies)
				}
				return
			}
			assertSessionCookie(t, result)
			body := decode[generated.SessionResponse](t, result)
			if body.AccessToken == "" || body.ExpiresIn != 900 || body.User.Id != user.ID {
				t.Errorf("session = %+v", body)
			}
			if total, active := it.familyTokens(t, result.cookie(t).Value); total != 1 || active != 1 {
				t.Errorf("stored family = %d tokens, %d active", total, active)
			}
		})
	}
}

func TestIntegrationMe(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)

	for _, tt := range []struct {
		role, has, lacks string
	}{
		{"system_admin", "user:manage", ""},
		{"student", "course:read", "user:read"},
	} {
		t.Run(tt.role, func(t *testing.T) {
			user := it.createAccount(t, tt.role)
			me := decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(it.login(t, user.Username).access)))

			if me.Id != user.ID || me.Email != user.Email || me.Username != user.Username || !me.IsActive {
				t.Errorf("profile = %+v", me)
			}
			if len(me.Roles) != 1 || me.Roles[0].RoleSlug != tt.role || me.Roles[0].ContextType != generated.ContextTypeSystem {
				t.Errorf("roles = %+v", me.Roles)
			}
			if !slices.Contains(me.Capabilities, tt.has) || slices.Contains(me.Capabilities, tt.lacks) {
				t.Errorf("capabilities = %v", me.Capabilities)
			}
		})
	}

	t.Run("rejected tokens", func(t *testing.T) {
		user := it.createAccount(t, "")
		valid := it.login(t, user.Username).access
		live := iam.Claims{UserID: user.ID, SessionID: sessionID(t, valid)}
		otherUser := it.createAccount(t, "")

		issue := func(secret string, ttl time.Duration, claims iam.Claims) string {
			t.Helper()
			token, err := iam.NewTokenIssuer(secret, ttl).Issue(claims)
			if err != nil {
				t.Fatalf("issue: %v", err)
			}
			return token
		}
		// A control: the same claims signed properly are accepted.
		it.expect(t, http.StatusOK, meCall(issue(integrationSecret, time.Minute, live)))

		for name, token := range map[string]string{
			"none":         "",
			"garbage":      "not-a-token",
			"truncated":    valid[:len(valid)-5],
			"expired":      issue(integrationSecret, -time.Minute, live),
			"wrong secret": issue("some-other-secret-of-32-characters", time.Minute, live),
			"unknown session": issue(integrationSecret, time.Minute,
				iam.Claims{UserID: user.ID, SessionID: uuid.New()}),
			"session of another user": issue(integrationSecret, time.Minute,
				iam.Claims{UserID: otherUser.ID, SessionID: live.SessionID}),
		} {
			result, err := it.send(t.Context(), meCall(token))
			if err != nil || result.status != http.StatusUnauthorized {
				t.Errorf("%s token = %d, %v", name, result.status, err)
			}
		}
	})
}

// sessionID reads the sid claim without verifying the token.
func sessionID(t *testing.T, accessToken string) uuid.UUID {
	t.Helper()
	parts := strings.Split(accessToken, ".")
	if len(parts) != 3 {
		t.Fatalf("not a JWT: %q", accessToken)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	var claims struct {
		SessionID uuid.UUID `json:"sid"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatalf("decode claims: %v", err)
	}
	return claims.SessionID
}

func TestIntegrationRefreshRotationAndReuse(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	user := it.createAccount(t, "student")

	first := it.login(t, user.Username)
	otherDevice := it.login(t, user.Username)

	// JWT timestamps have whole seconds: within one second the new access token
	// would be identical to the old one.
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))

	rotated := it.expect(t, http.StatusOK, refreshCall(first.refresh))
	assertSessionCookie(t, rotated)
	second := sessionFrom(t, rotated)
	if second.refresh == first.refresh || second.access == first.access {
		t.Fatal("refresh did not rotate the cookie and the access token")
	}
	// Rotation continues the session, so both access tokens work.
	it.expect(t, http.StatusOK, meCall(first.access))
	it.expect(t, http.StatusOK, meCall(second.access))
	latest := sessionFrom(t, it.expect(t, http.StatusOK, refreshCall(second.refresh)))
	if total, active := it.familyTokens(t, first.refresh); total != 3 || active != 1 {
		t.Errorf("before reuse: %d tokens, %d active", total, active)
	}

	assertClearedCookie(t, it.expect(t, http.StatusUnauthorized, refreshCall(first.refresh)))
	if total, active := it.familyTokens(t, first.refresh); total != 3 || active != 0 {
		t.Errorf("after reuse: %d tokens, %d active; want the family revoked", total, active)
	}
	it.expect(t, http.StatusUnauthorized, refreshCall(latest.refresh))
	it.expect(t, http.StatusUnauthorized, meCall(latest.access))

	it.expect(t, http.StatusOK, meCall(otherDevice.access))
	it.expect(t, http.StatusOK, refreshCall(otherDevice.refresh))

	it.expect(t, http.StatusUnauthorized, refreshCall(""))
	it.expect(t, http.StatusUnauthorized, refreshCall("never-issued"))
}

func TestIntegrationParallelRefresh(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	user := it.createAccount(t, "student")
	original := it.login(t, user.Username)

	const requests = 8
	// Open the connections up front, so that the transactions really overlap.
	var connections []*pgxpool.Conn
	for range min(requests, int(it.pool.Config().MaxConns)) {
		connection, err := it.pool.Acquire(t.Context())
		if err != nil {
			t.Fatalf("acquire: %v", err)
		}
		connections = append(connections, connection)
	}
	for _, connection := range connections {
		connection.Release()
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	replies := make([]reply, requests)
	failures := make([]error, requests)
	for i := range requests {
		wg.Go(func() {
			<-start
			replies[i], failures[i] = it.send(t.Context(), refreshCall(original.refresh))
		})
	}
	close(start)
	wg.Wait()

	var winners []reply
	rejected := 0
	for i, result := range replies {
		if failures[i] != nil {
			t.Fatalf("request %d: %v", i, failures[i])
		}
		switch result.status {
		case http.StatusOK:
			winners = append(winners, result)
		case http.StatusUnauthorized:
			rejected++
		default:
			t.Errorf("request %d = %d %s", i, result.status, result.body)
		}
	}
	if len(winners) != 1 || rejected != requests-1 {
		t.Fatalf("200 = %d, 401 = %d; want 1 and %d", len(winners), rejected, requests-1)
	}

	// Exactly one rotation happened, and the losers revoked its result.
	if total, active := it.familyTokens(t, original.refresh); total != 2 || active != 0 {
		t.Errorf("family = %d tokens, %d active; want 2 and 0", total, active)
	}
	it.expect(t, http.StatusUnauthorized, refreshCall(winners[0].cookie(t).Value))
	it.expect(t, http.StatusUnauthorized, meCall(sessionFrom(t, winners[0]).access))
}

func TestIntegrationLogout(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	user := it.createAccount(t, "student")

	otherDevice := it.login(t, user.Username)
	first := it.login(t, user.Username)
	current := sessionFrom(t, it.expect(t, http.StatusOK, refreshCall(first.refresh)))

	logout := call{method: http.MethodPost, path: "/api/v1/auth/logout", refresh: current.refresh}
	assertClearedCookie(t, it.expect(t, http.StatusNoContent, logout))
	if _, active := it.familyTokens(t, first.refresh); active != 0 {
		t.Errorf("%d tokens of the family survived logout", active)
	}
	it.expect(t, http.StatusUnauthorized, refreshCall(current.refresh))
	// The access tokens of the session end with it, on every endpoint.
	it.expect(t, http.StatusUnauthorized, meCall(current.access))
	it.expect(t, http.StatusUnauthorized, meCall(first.access))
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: "/api/v1/roles", token: current.access})
	it.expect(t, http.StatusOK, meCall(otherDevice.access))
	it.expect(t, http.StatusOK, refreshCall(otherDevice.refresh))

	// Logging out again, or without a cookie, is not an error.
	it.expect(t, http.StatusNoContent, logout)
	it.expect(t, http.StatusNoContent, call{method: http.MethodPost, path: "/api/v1/auth/logout"})
}

func TestIntegrationAccountChangesEndSessions(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username)

	newPassword, suspended, nologin := "a-replacement-password", true, generated.AuthMethod(iam.AuthNoLogin)
	tests := []struct {
		name         string
		method       string
		body         any
		status       int
		loginStatus  int
		nextPassword string
	}{
		{
			"password change", http.MethodPatch, generated.UpdateUserRequest{Password: &newPassword},
			http.StatusOK, http.StatusOK, newPassword,
		},
		{
			"suspension", http.MethodPatch, generated.UpdateUserRequest{Suspended: &suspended},
			http.StatusOK, http.StatusUnauthorized, integrationPassword,
		},
		{
			"switch to nologin", http.MethodPatch, generated.UpdateUserRequest{AuthMethod: &nologin},
			http.StatusOK, http.StatusUnauthorized, integrationPassword,
		},
		{
			"soft delete", http.MethodDelete, nil,
			http.StatusNoContent, http.StatusUnauthorized, integrationPassword,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := it.createAccount(t, "student")
			devices := []session{it.login(t, user.Username), it.login(t, user.Username)}
			it.expect(t, http.StatusOK, meCall(devices[0].access))

			it.expect(t, tt.status, call{method: tt.method, path: userPath(user.ID), token: admin.access, body: tt.body})

			for i, device := range devices {
				for name, c := range map[string]call{"/me": meCall(device.access), "/refresh": refreshCall(device.refresh)} {
					result, err := it.send(t.Context(), c)
					if err != nil || result.status != http.StatusUnauthorized {
						t.Errorf("device %d %s = %d, %v; want 401", i, name, result.status, err)
					}
				}
			}
			it.expect(t, tt.loginStatus, loginCall(user.Username, tt.nextPassword))
			// The administrator's own session is unaffected.
			it.expect(t, http.StatusOK, meCall(admin.access))
		})
	}
}

// ---- user and role administration ----

// createViaAPI posts a user and makes sure it is removed after the test.
func (it *integration) createViaAPI(t *testing.T, status int, token string, body generated.CreateUserRequest) reply {
	t.Helper()
	result, err := it.send(t.Context(), call{method: http.MethodPost, path: "/api/v1/users", token: token, body: body})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	// Registered before the assertion, so an unexpected success is cleaned up too.
	if result.status == http.StatusCreated {
		it.removeAfterTest(t, decode[generated.UserDetail](t, result).Id)
	}
	if result.status != status {
		t.Fatalf("create user = %d %s, want %d", result.status, result.body, status)
	}
	return result
}

// newUserRequest names the user fullName, split as the installer would; a
// one-word name gets a last name too.
func newUserRequest(fullName string) generated.CreateUserRequest {
	name := uniqueName()
	first, last := iam.SplitFullName(fullName)
	if last == "" {
		last = "Tester"
	}
	password := integrationPassword
	return generated.CreateUserRequest{
		Email: name + "@example.test", Username: name, FirstName: first, LastName: last, Password: &password,
	}
}

func (it *integration) listUsers(t *testing.T, token string, query url.Values) generated.UserList {
	t.Helper()
	return decode[generated.UserList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: "/api/v1/users?" + query.Encode(), token: token}))
}

func TestIntegrationUserCRUD(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access

	request := newUserRequest("Created Through API")
	role := "student"
	request.RoleSlug = &role
	created := decode[generated.UserDetail](t, it.createViaAPI(t, http.StatusCreated, admin, request))
	if created.Username != request.Username || !created.IsActive || created.Id.Version() != 7 ||
		len(created.Roles) != 1 || created.Roles[0].RoleSlug != role {
		t.Fatalf("created = %+v", created)
	}
	it.login(t, request.Username)

	var hash string
	if err := it.pool.QueryRow(t.Context(), "SELECT password_hash FROM users WHERE id = $1", created.Id).Scan(&hash); err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Errorf("password is not stored as argon2id: %.12s", hash)
	}

	fetched := decode[generated.UserDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: userPath(created.Id), token: admin}))
	if fetched.Email != request.Email || len(fetched.Roles) != 1 {
		t.Errorf("fetched = %+v", fetched)
	}

	email, firstName, lastName := uniqueName()+"@example.test", "Renamed", "Person"
	updated := decode[generated.UserDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: userPath(created.Id), token: admin,
		body: generated.UpdateUserRequest{Email: &email, FirstName: &firstName, LastName: &lastName},
	}))
	if updated.Email != email || updated.FullName != "Renamed Person" || updated.Username != request.Username ||
		!updated.IsActive || !updated.UpdatedAt.After(created.UpdatedAt) {
		t.Errorf("updated = %+v", updated)
	}
	// Fields left out of a PATCH keep their value, including the password.
	it.login(t, email)

	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: userPath(created.Id), token: admin})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: userPath(created.Id), token: admin})
	it.expect(t, http.StatusNotFound, call{method: http.MethodDelete, path: userPath(created.Id), token: admin})
	if page := it.listUsers(t, admin, url.Values{"search": {request.Username}}); page.Total != 0 || len(page.Items) != 0 {
		t.Errorf("deleted user is listed: %+v", page)
	}
	var softDeleted bool
	if err := it.pool.QueryRow(t.Context(), "SELECT deleted_at IS NOT NULL FROM users WHERE id = $1", created.Id).Scan(&softDeleted); err != nil || !softDeleted {
		t.Errorf("row must remain with deleted_at set: %v, %v", softDeleted, err)
	}

	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: userPath(uuid.New()), token: admin})
}

// A deleted account frees its username and email: a new account can take
// them, in any letter case, and sign in with them, while the deleted account
// never signs in again. Live accounts still hold theirs.
func TestIntegrationDeletedAccountFreesCredentials(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access

	request := newUserRequest("First Holder")
	first := decode[generated.UserDetail](t, it.createViaAPI(t, http.StatusCreated, admin, request))
	firstSession := it.login(t, request.Username)

	reuse := newUserRequest("Second Holder")
	reuse.Email, reuse.Username = strings.ToUpper(request.Email), request.Username
	secondPassword := integrationPassword + "-second"
	reuse.Password = &secondPassword
	// Taken while the first account is live.
	it.createViaAPI(t, http.StatusConflict, admin, reuse)

	importCSV := []byte(csvBOM + "role,email,username,firstname,lastname,password\n" +
		"student," + request.Email + "," + request.Username + ",Imported,Holder,ExplicitPass99!\n")
	importStatus := func() generated.UserImportPreviewRow {
		t.Helper()
		preview := decode[generated.UserImportPreviewResponse](t,
			it.uploadCSV(t, http.StatusOK, userImportPreviewPath, admin, "users.csv", importCSV))
		if len(preview.Rows) != 1 {
			t.Fatalf("preview rows = %+v", preview.Rows)
		}
		return preview.Rows[0]
	}
	if row := importStatus(); row.ErrorCode == nil || *row.ErrorCode != iam.ImportErrAlreadyExists {
		t.Errorf("import of a live account's names = %+v, want %s", row, iam.ImportErrAlreadyExists)
	}

	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: userPath(first.Id), token: admin})
	if row := importStatus(); row.Status != generated.Valid {
		t.Errorf("import of a deleted account's names = %+v, want valid", row)
	}

	second := decode[generated.UserDetail](t, it.createViaAPI(t, http.StatusCreated, admin, reuse))
	if second.Id == first.Id || second.Username != request.Username || !strings.EqualFold(second.Email, request.Email) {
		t.Fatalf("second = %+v", second)
	}
	// Both rows remain; only the first is deleted.
	var deleted, live int
	if err := it.pool.QueryRow(t.Context(), `
		SELECT COUNT(*) FILTER (WHERE deleted_at IS NOT NULL), COUNT(*) FILTER (WHERE deleted_at IS NULL)
		FROM users WHERE LOWER(username) = LOWER($1)`, request.Username).Scan(&deleted, &live); err != nil {
		t.Fatalf("count: %v", err)
	}
	if deleted != 1 || live != 1 {
		t.Errorf("accounts named %s: %d deleted, %d live; want 1 and 1", request.Username, deleted, live)
	}

	// The new account signs in with either name; the old password and the
	// old session lead nowhere.
	for _, login := range []string{request.Username, strings.ToUpper(request.Email)} {
		session := decode[generated.SessionResponse](t, it.expect(t, http.StatusOK, loginCall(login, secondPassword)))
		if session.User.Id != second.Id {
			t.Errorf("login %s signed in as %s, want %s", login, session.User.Id, second.Id)
		}
		it.expect(t, http.StatusUnauthorized, loginCall(login, integrationPassword))
	}
	it.expect(t, http.StatusUnauthorized, meCall(firstSession.access))
	it.expect(t, http.StatusUnauthorized, refreshCall(firstSession.refresh))

	// The names are held again while the second account is live.
	third := newUserRequest("Third Holder")
	third.Email, third.Username = request.Email, strings.ToUpper(request.Username)
	it.createViaAPI(t, http.StatusConflict, admin, third)
	other := decode[generated.UserDetail](t, it.createViaAPI(t, http.StatusCreated, admin, newUserRequest("Other Holder")))
	it.expect(t, http.StatusConflict, call{
		method: http.MethodPatch, path: userPath(other.Id), token: admin,
		body: generated.UpdateUserRequest{Email: &request.Email},
	})
}

func TestIntegrationUserSearchAndPagination(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access

	// The tag keeps users of other tests out of the results.
	tag := uniqueName()
	suffixes := []string{"100% sure", "100X sure", "a_b", "aXb", `c\d`}
	ids := make([]uuid.UUID, len(suffixes))
	for i, suffix := range suffixes {
		result := it.createViaAPI(t, http.StatusCreated, admin, newUserRequest(tag+" "+suffix))
		ids[i] = decode[generated.UserDetail](t, result).Id
	}

	idsOf := func(users []generated.User) []uuid.UUID {
		found := make([]uuid.UUID, len(users))
		for i, user := range users {
			found[i] = user.Id
		}
		return found
	}

	t.Run("pagination, newest first", func(t *testing.T) {
		var seen []uuid.UUID
		for i, size := range []int{2, 2, 1, 0} {
			offset := i * 2
			page := it.listUsers(t, admin, url.Values{"search": {tag}, "limit": {"2"}, "offset": {strconv.Itoa(offset)}})
			if page.Total != 5 || page.Limit != 2 || page.Offset != offset || len(page.Items) != size {
				t.Errorf("offset %d: total = %d, items = %d", offset, page.Total, len(page.Items))
			}
			seen = append(seen, idsOf(page.Items)...)
		}
		want := slices.Clone(ids)
		slices.Reverse(want)
		if !slices.Equal(seen, want) {
			t.Errorf("pages = %v, want %v", seen, want)
		}
	})

	t.Run("wildcards are literal", func(t *testing.T) {
		for search, index := range map[string]int{tag + " 100%": 0, tag + " a_b": 2, tag + ` c\d`: 4} {
			page := it.listUsers(t, admin, url.Values{"search": {search}})
			if page.Total != 1 || !slices.Equal(idsOf(page.Items), []uuid.UUID{ids[index]}) {
				t.Errorf("search %q = %v (total %d)", search, idsOf(page.Items), page.Total)
			}
		}
		for _, search := range []string{tag + "%sure", tag + " ___", "%" + tag} {
			if page := it.listUsers(t, admin, url.Values{"search": {search}}); page.Total != 0 {
				t.Errorf("search %q matched %d users", search, page.Total)
			}
		}
	})

	t.Run("case and fields", func(t *testing.T) {
		if page := it.listUsers(t, admin, url.Values{"search": {strings.ToUpper(tag)}}); page.Total != 5 {
			t.Errorf("full name in upper case: %d", page.Total)
		}
		user := it.createAccount(t, "")
		for _, search := range []string{user.Username, user.Email} {
			page := it.listUsers(t, admin, url.Values{"search": {search}})
			if !slices.Equal(idsOf(page.Items), []uuid.UUID{user.ID}) {
				t.Errorf("search %q = %v", search, idsOf(page.Items))
			}
		}
	})

	t.Run("invalid page", func(t *testing.T) {
		for _, query := range []string{"limit=0", "limit=101", "offset=-1", "limit=abc"} {
			it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: "/api/v1/users?" + query, token: admin})
		}
	})
}

func TestIntegrationRoleAssignments(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access
	user := it.createAccount(t, "student")
	userToken := it.login(t, user.Username).access

	roles := decode[generated.RoleList](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/roles", token: admin}))
	slugs := make([]string, len(roles.Items))
	for i, role := range roles.Items {
		slugs[i] = role.Slug
	}
	for _, slug := range []string{"system_admin", "course_creator", "teacher", "student"} {
		if !slices.Contains(slugs, slug) {
			t.Errorf("roles = %v, missing %s", slugs, slug)
		}
	}

	list := call{method: http.MethodGet, path: "/api/v1/users", token: userToken}
	rolesPath := userPath(user.ID) + "/roles"
	it.expect(t, http.StatusForbidden, list)

	// The permission change applies to the very next request, despite the cache.
	assigned := decode[generated.RoleAssignment](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: rolesPath, token: admin, body: generated.AssignRoleRequest{RoleSlug: "teacher"},
	}))
	if assigned.ContextType != generated.ContextTypeSystem || assigned.ContextId != nil || assigned.RoleSlug != "teacher" {
		t.Errorf("assignment = %+v", assigned)
	}
	it.expect(t, http.StatusOK, list)

	courseType, courseID := generated.ContextTypeCourse, uuid.New()
	scoped := decode[generated.RoleAssignment](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: rolesPath, token: admin,
		body: generated.AssignRoleRequest{RoleSlug: "teacher", ContextType: &courseType, ContextId: &courseID},
	}))
	if scoped.ContextType != courseType || scoped.ContextId == nil || *scoped.ContextId != courseID {
		t.Errorf("scoped assignment = %+v", scoped)
	}

	detail := decode[generated.UserDetail](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: userPath(user.ID), token: admin}))
	if len(detail.Roles) != 3 {
		t.Errorf("roles = %+v", detail.Roles)
	}

	revoke := call{method: http.MethodDelete, path: rolesPath + "/" + assigned.Id.String(), token: admin}
	it.expect(t, http.StatusNoContent, revoke)
	// The remaining course role must not grant access to the system context.
	it.expect(t, http.StatusForbidden, list)
	it.expect(t, http.StatusNotFound, revoke)

	for name, body := range map[string]generated.AssignRoleRequest{
		"unknown role":              {RoleSlug: "wizard"},
		"course without context_id": {RoleSlug: "teacher", ContextType: &courseType},
		"system with a context_id":  {RoleSlug: "teacher", ContextId: &courseID},
	} {
		result, err := it.send(t.Context(), call{method: http.MethodPost, path: rolesPath, token: admin, body: body})
		if err != nil || result.status != http.StatusBadRequest {
			t.Errorf("%s = %d %s, %v", name, result.status, result.body, err)
		}
	}
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodPost, path: userPath(uuid.New()) + "/roles", token: admin,
		body: generated.AssignRoleRequest{RoleSlug: "teacher"},
	})
}

func TestIntegrationGuardrails(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	adminAccount := it.createAccount(t, "system_admin")
	admin := it.login(t, adminAccount.Username).access
	student := it.login(t, it.createAccount(t, "student").Username).access
	target := it.createAccount(t, "student")

	targetDetail := func(t *testing.T) generated.UserDetail {
		t.Helper()
		return decode[generated.UserDetail](t, it.expect(t, http.StatusOK,
			call{method: http.MethodGet, path: userPath(target.ID), token: admin}))
	}
	before := targetDetail(t)

	t.Run("student is forbidden", func(t *testing.T) {
		name, suspended := "Hijacked", true
		forbidden := newUserRequest("Never Created")
		for _, c := range []call{
			{method: http.MethodGet, path: "/api/v1/users"},
			{method: http.MethodPost, path: "/api/v1/users", body: forbidden},
			{method: http.MethodGet, path: userPath(target.ID)},
			{method: http.MethodPatch, path: userPath(target.ID), body: generated.UpdateUserRequest{FirstName: &name, Suspended: &suspended}},
			{method: http.MethodDelete, path: userPath(target.ID)},
			{method: http.MethodGet, path: "/api/v1/roles"},
			{method: http.MethodPost, path: userPath(target.ID) + "/roles", body: generated.AssignRoleRequest{RoleSlug: "system_admin"}},
			{method: http.MethodDelete, path: userPath(target.ID) + "/roles/" + before.Roles[0].Id.String()},
		} {
			c.token = student
			it.expect(t, http.StatusForbidden, c)
		}
		after := targetDetail(t)
		if after.FullName != before.FullName || !after.IsActive || len(after.Roles) != 1 || after.Roles[0].RoleSlug != "student" {
			t.Errorf("a forbidden request changed the target: %+v", after)
		}
		if page := it.listUsers(t, admin, url.Values{"search": {forbidden.Username}}); page.Total != 0 {
			t.Error("a forbidden request created a user")
		}
	})

	t.Run("duplicates conflict", func(t *testing.T) {
		sameEmail := newUserRequest("Duplicate Email")
		sameEmail.Email = strings.ToUpper(target.Email)
		it.createViaAPI(t, http.StatusConflict, admin, sameEmail)

		sameUsername := newUserRequest("Duplicate Username")
		sameUsername.Username = strings.ToUpper(target.Username)
		it.createViaAPI(t, http.StatusConflict, admin, sameUsername)

		email := strings.ToLower(adminAccount.Email)
		it.expect(t, http.StatusConflict, call{
			method: http.MethodPatch, path: userPath(target.ID), token: admin,
			body: generated.UpdateUserRequest{Email: &email},
		})
		it.expect(t, http.StatusConflict, call{
			method: http.MethodPost, path: userPath(target.ID) + "/roles", token: admin,
			body: generated.AssignRoleRequest{RoleSlug: "student"},
		})

		categoryType, categoryID := generated.ContextTypeCategory, uuid.New()
		scoped := call{
			method: http.MethodPost, path: userPath(target.ID) + "/roles", token: admin,
			body: generated.AssignRoleRequest{RoleSlug: "teacher", ContextType: &categoryType, ContextId: &categoryID},
		}
		it.expect(t, http.StatusCreated, scoped)
		it.expect(t, http.StatusConflict, scoped)
	})

	t.Run("admin cannot remove themselves", func(t *testing.T) {
		suspended, nologin := true, generated.AuthMethod(iam.AuthNoLogin)
		it.expect(t, http.StatusConflict, call{
			method: http.MethodPatch, path: userPath(adminAccount.ID), token: admin,
			body: generated.UpdateUserRequest{Suspended: &suspended},
		})
		it.expect(t, http.StatusConflict, call{
			method: http.MethodPatch, path: userPath(adminAccount.ID), token: admin,
			body: generated.UpdateUserRequest{AuthMethod: &nologin},
		})
		it.expect(t, http.StatusConflict, call{method: http.MethodDelete, path: userPath(adminAccount.ID), token: admin})
		it.expect(t, http.StatusOK, meCall(admin))
	})
}

// ---- hierarchical RBAC ----

// courseEdit is held by course_creator and teacher, but not by student.
const courseEdit = "course:edit"

// contextTree is a stub hierarchy: each context maps to its ancestors.
type contextTree map[rbac.ContextRef][]rbac.ContextRef

func (tree contextTree) ResolveAncestors(_ context.Context, contextType rbac.ContextType, id uuid.UUID) ([]rbac.ContextRef, error) {
	return tree[rbac.ContextRef{Type: contextType, ID: id}], nil
}

type hierarchy struct {
	system, category, course, activity, siblingCourse rbac.ContextRef
	tree                                              contextTree
}

// newHierarchy builds category -> course -> activity, and a sibling course that
// belongs to another category.
func newHierarchy() hierarchy {
	ref := func(contextType rbac.ContextType) rbac.ContextRef {
		return rbac.ContextRef{Type: contextType, ID: uuid.New()}
	}
	h := hierarchy{
		system:   rbac.ContextRef{Type: rbac.ContextSystem},
		category: ref(rbac.ContextCategory), course: ref(rbac.ContextCourse),
		activity: ref(rbac.ContextActivity), siblingCourse: ref(rbac.ContextCourse),
	}
	h.tree = contextTree{
		h.course:        {h.category},
		h.activity:      {h.course, h.category},
		h.siblingCourse: {ref(rbac.ContextCategory)},
	}
	return h
}

func contextID(ref rbac.ContextRef) *uuid.UUID {
	if ref.Type == rbac.ContextSystem {
		return nil
	}
	return &ref.ID
}

func (it *integration) canEditCourse(t *testing.T, userID uuid.UUID, ref rbac.ContextRef) bool {
	t.Helper()
	allowed, err := it.checker.Can(t.Context(), userID, courseEdit, ref.Type, contextID(ref))
	if err != nil {
		t.Fatalf("Can(%s, %s): %v", courseEdit, ref.Type, err)
	}
	return allowed
}

func TestIntegrationRBACHierarchy(t *testing.T) {
	t.Parallel()
	h := newHierarchy()
	it := newIntegration(t, h.tree)
	admin := it.createAccount(t, "system_admin")

	targets := []struct {
		name string
		ref  rbac.ContextRef
	}{
		{"system", h.system},
		{"category", h.category},
		{"course", h.course},
		{"activity", h.activity},
		{"siblingCourse", h.siblingCourse},
	}

	tests := []struct {
		name string
		role string
		at   rbac.ContextRef
		want []string // targets where course:edit is allowed
	}{
		{"teacher at system", "teacher", h.system, []string{"system", "category", "course", "activity", "siblingCourse"}},
		{"course_creator at category", "course_creator", h.category, []string{"category", "course", "activity"}},
		{"teacher at category", "teacher", h.category, []string{"category", "course", "activity"}},
		{"teacher at course", "teacher", h.course, []string{"course", "activity"}},
		{"teacher at activity", "teacher", h.activity, []string{"activity"}},
		{"student at system lacks the capability", "student", h.system, nil},
		{"no role", "", h.system, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := it.createAccount(t, "")
			if tt.role != "" {
				_, err := it.service.AssignRole(t.Context(), admin.ID, user.ID, tt.role, tt.at.Type, contextID(tt.at))
				if err != nil {
					t.Fatalf("AssignRole: %v", err)
				}
			}
			// The first round reads PostgreSQL, the second one Redis.
			for _, round := range []string{"cold", "cached"} {
				for _, target := range targets {
					want := slices.Contains(tt.want, target.name)
					if got := it.canEditCourse(t, user.ID, target.ref); got != want {
						t.Errorf("%s: course:edit in %s = %v, want %v", round, target.name, got, want)
					}
				}
			}
		})
	}
}

func TestIntegrationRBACCacheInvalidation(t *testing.T) {
	t.Parallel()
	h := newHierarchy()
	it := newIntegration(t, h.tree)
	admin := it.createAccount(t, "system_admin")
	user := it.createAccount(t, "")

	generation := func() string {
		t.Helper()
		value, found, err := rbac.NewRedisCache(it.redis).Get(t.Context(), "rbac:v:"+user.ID.String())
		if err != nil {
			t.Fatalf("read generation: %v", err)
		}
		if !found {
			return ""
		}
		return value
	}
	assertCached := func(generation string) {
		t.Helper()
		key := "rbac:s:" + user.ID.String() + ":" + generation + ":" + courseEdit
		ttl, err := it.redis.TTL(t.Context(), key).Result()
		if err != nil || ttl <= 0 || ttl > rbac.CacheTTL {
			t.Errorf("%s: ttl = %v, %v; keys = %v", key, ttl, err, it.scanKeys(t.Context(), t, "rbac:s:"+user.ID.String()+":*"))
		}
	}

	if it.canEditCourse(t, user.ID, h.course) {
		t.Fatal("a user without roles is allowed")
	}
	assertCached("0")

	assignment, err := it.service.AssignRole(t.Context(), admin.ID, user.ID, "teacher", h.course.Type, &h.course.ID)
	if err != nil {
		t.Fatalf("AssignRole: %v", err)
	}
	if got := generation(); got != "1" {
		t.Errorf("generation after assign = %q, want 1", got)
	}
	if !it.canEditCourse(t, user.ID, h.course) || !it.canEditCourse(t, user.ID, h.activity) {
		t.Fatal("the assigned role is not visible immediately")
	}
	assertCached("1")

	if err = it.service.RevokeRole(t.Context(), admin.ID, user.ID, assignment.ID); err != nil {
		t.Fatalf("RevokeRole: %v", err)
	}
	if got := generation(); got != "2" {
		t.Errorf("generation after revoke = %q, want 2", got)
	}
	if it.canEditCourse(t, user.ID, h.course) {
		t.Fatal("the revoked role is still effective")
	}

	// Prove that answers really come from Redis: a change that bypasses the
	// service stays invisible until the user is invalidated.
	assignment, err = it.service.AssignRole(t.Context(), admin.ID, user.ID, "teacher", h.course.Type, &h.course.ID)
	if err != nil {
		t.Fatalf("AssignRole: %v", err)
	}
	if !it.canEditCourse(t, user.ID, h.course) {
		t.Fatal("the role was not assigned")
	}
	if err = it.repo.DeleteRoleAssignment(t.Context(), assignment.ID); err != nil {
		t.Fatalf("delete assignment: %v", err)
	}
	if !it.canEditCourse(t, user.ID, h.course) {
		t.Fatal("the answer was not served from the cache")
	}
	if err = it.checker.InvalidateUser(t.Context(), user.ID); err != nil {
		t.Fatalf("InvalidateUser: %v", err)
	}
	if it.canEditCourse(t, user.ID, h.course) {
		t.Fatal("invalidation did not discard the cached grant")
	}
}
