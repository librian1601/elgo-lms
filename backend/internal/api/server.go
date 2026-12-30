// Package api composes the module handlers into the single strict server that
// oapi-codegen generates, and mounts it with authentication.
package api

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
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
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

const (
	maxBodyBytes = 1 << 20
	// maxUploadBytes leaves room for the other form fields and the boundaries.
	maxUploadBytes = max(activity.MaxFileSize, assignment.MaxFileSizeLimit) + maxBodyBytes
	// maxPackageUploadBytes caps content package uploads.
	maxPackageUploadBytes = max(imscp.MaxPackageBytes, scorm.MaxPackageBytes, h5p.MaxPackageBytes) + maxBodyBytes
	// maxLogoUploadBytes caps theme logo multipart bodies tightly around 2 MiB.
	maxLogoUploadBytes = theme.MaxLogoSize + maxBodyBytes
	// maxHomepageMediaUploadBytes does the same for images of the home page.
	maxHomepageMediaUploadBytes = site.MaxHomepageMediaSize + maxBodyBytes
	// maxAvatarUploadBytes does the same for user pictures.
	maxAvatarUploadBytes = iam.MaxAvatarSize + maxBodyBytes
	// maxCourseImageUploadBytes caps course cover image uploads tightly around 2 MiB.
	maxCourseImageUploadBytes = course.MaxImageSize + maxBodyBytes
	// maxCourseMediaUploadBytes caps inline course media raster uploads tightly around 2 MiB.
	maxCourseMediaUploadBytes = activity.MaxInlineMediaSize + maxBodyBytes
	// maxFolderUploadBytes caps multi-file folder multipart uploads tightly around MaxFolderTotalBytes.
	maxFolderUploadBytes = activity.MaxFolderTotalBytes + maxBodyBytes
	// maxDatabaseEntryUploadBytes caps multi-field database entry multipart uploads.
	maxDatabaseEntryUploadBytes = database.MaxEntryUploadTotal + maxBodyBytes
	// maxCSVUploadBytes caps bulk CSV import multipart bodies tightly around 2 MiB.
	maxCSVUploadBytes = iam.MaxImportSize + maxBodyBytes
	// maxQuestionImportUploadBytes caps question bank import multipart bodies tightly around 5 MiB.
	maxQuestionImportUploadBytes = quiz.MaxImportSize + maxBodyBytes
	// maxLanguagePackBodyBytes caps JSON language pack imports at 2 MiB + small metadata headroom.
	maxLanguagePackBodyBytes = site.MaxLanguagePackBytes + (64 << 10)
	// maxCourseBackupUploadBytes caps portable .elgo course backup restores at 100 MiB + form headroom.
	maxCourseBackupUploadBytes = coursetransfer.MaxBackupBytes + maxBodyBytes
	// maxCertificateBackgroundUploadBytes caps certificate background images at 10 MiB + form headroom.
	maxCertificateBackgroundUploadBytes = certificate.MaxBackgroundSize + maxBodyBytes
	// transferTimeout replaces the server's timeouts, which are too short for
	// moving a file over a slow connection or running synchronous bulk imports.
	transferTimeout = 5 * time.Minute

	uploadRoute             = "POST /api/v1/courses/{courseId}/sections/{sectionId}/activities/file"
	folderUploadRoute       = "POST /api/v1/activities/{id}/folder/files"
	folderZipRoute          = "GET /api/v1/activities/{id}/folder/download-zip"
	submissionRoute         = "PUT /api/v1/assignments/{id}/submissions/me"
	workshopSubmissionRoute = "PUT /api/v1/workshops/{activityId}/submission"
	logoUploadRoute         = "POST /api/v1/theme/logo"
	logoGetRoute            = "GET /api/v1/theme/logo/{filename}"
	downloadRoute           = "GET " + storage.DownloadPath
	courseImageUploadRoute  = "POST /api/v1/courses/{courseId}/image"
	courseImageGetRoute     = "GET /api/v1/course-images/{filename}"
	courseMediaUploadRoute  = "POST /api/v1/courses/{courseId}/media"
	courseMediaGetRoute     = "GET /api/v1/course-media/{filename}"

	userAvatarRoute            = "POST /api/v1/users/{id}/avatar"
	accountAvatarRoute         = "POST /api/v1/account/avatar"
	avatarGetRoute             = "GET /api/v1/avatars/{filename}"
	userImportPreviewRoute     = "POST /api/v1/users/import/preview"
	userImportRoute            = "POST /api/v1/users/import"
	userImportAsyncRoute       = "POST /api/v1/users/import/async"
	questionImportPreviewRoute = "POST /api/v1/courses/{courseId}/questions/import/preview"
	questionImportRoute        = "POST /api/v1/courses/{courseId}/questions/import"
	questionExportRoute        = "GET /api/v1/courses/{courseId}/questions/export"
	languageBundleRoute        = "GET /api/v1/languages/{code}/bundle"
	adminLanguageUpsertRoute   = "PUT /api/v1/admin/languages/{code}"
	meRoute                    = "GET /api/v1/auth/me"
	// Emptying the recycle bin purges and deletes files one item at a time.
	emptyTrashRoute       = "POST /api/v1/admin/trash/empty"
	courseCloneRoute      = "POST /api/v1/courses/{id}/clone"
	courseBackupRoute     = "POST /api/v1/courses/{id}/backup"
	courseRestoreRoute    = "POST /api/v1/courses/restore"
	quizReportExportRoute = "GET /api/v1/quizzes/{id}/reports/export"
	auditExportRoute      = "GET /api/v1/admin/audit-logs/export"

	homepageMediaUploadRoute         = "POST /api/v1/admin/portal/homepage/media"
	certificateBackgroundUploadRoute = "POST /api/v1/courses/{courseId}/certificate/template/background"
	certificatePreviewRoute          = "POST /api/v1/courses/{courseId}/certificate/template/preview-pdf"
	certificateDownloadRoute         = "GET /api/v1/certificates/{id}/download"
)

// acceptsFile reports whether the route receives an uploaded file.
func acceptsFile(route string) bool {
	return route == uploadRoute || route == folderUploadRoute || route == submissionRoute ||
		route == workshopSubmissionRoute || isDatabaseEntryUpload(route) || isPackageUpload(route) ||
		route == logoUploadRoute || route == courseImageUploadRoute || route == courseMediaUploadRoute ||
		route == courseRestoreRoute || route == certificateBackgroundUploadRoute || route == homepageMediaUploadRoute ||
		isAvatarUpload(route) || isCSVImportUpload(route) || isQuestionImportUpload(route)
}

func isDatabaseEntryUpload(route string) bool {
	return route == databaseEntryCreateRoute || route == databaseEntryUpdateRoute
}

func isPackageUpload(route string) bool {
	return route == imscpCreateRoute || route == imscpUpdateRoute || route == scormCreateRoute || route == scormUpdateRoute ||
		route == h5pCreateRoute || route == h5pUpdateRoute
}

func isAvatarUpload(route string) bool {
	return route == userAvatarRoute || route == accountAvatarRoute
}

func isCSVImportUpload(route string) bool {
	return route == userImportPreviewRoute || route == userImportRoute || route == userImportAsyncRoute
}

func isQuestionImportUpload(route string) bool {
	return route == questionImportPreviewRoute || route == questionImportRoute
}

// routeAccess lists the operations of api/openapi.yaml that anonymous callers may
// use: public ones have no `security`, optional ones also allow the empty
// requirement. Every other route requires a Bearer token, so new endpoints are
// protected by default. Session routes are the only ones a user who must
// change their password can reach.
var routeAccess = map[string]iam.Access{
	"GET /api/v1/health":            iam.AccessPublic,
	"GET /api/v1/theme":             iam.AccessPublic,
	"GET /api/v1/site":              iam.AccessPublic,   // Home and Login need the default locale before sign-in.
	"GET /api/v1/site/legal/{slug}": iam.AccessPublic,   // Public Privacy Policy & Terms of Service pages.
	languageBundleRoute:             iam.AccessOptional, // Public for active packs; system:manage may also export disabled packs.
	logoGetRoute:                    iam.AccessPublic,
	loginRoute:                      iam.AccessPublic,
	// Self-registration & password reset, which start before there is a session.
	"GET /api/v1/auth/config":        iam.AccessPublic,
	registerRoute:                    iam.AccessPublic,
	"POST /api/v1/auth/verify-email": iam.AccessPublic,
	resendVerificationRoute:          iam.AccessPublic,
	forgotPasswordRoute:              iam.AccessPublic,
	resetPasswordRoute:               iam.AccessPublic,
	// Signing in with Google, Generic OIDC, LDAP / AD, and CAS.
	oauthStartRoute:                          iam.AccessPublic,
	"GET /api/v1/auth/oauth/google/callback": iam.AccessPublic,
	oidcStartRoute:                           iam.AccessPublic,
	"GET /api/v1/auth/oidc/callback":         iam.AccessPublic,
	ldapLoginRoute:                           iam.AccessPublic,
	casStartRoute:                            iam.AccessPublic,
	"GET /api/v1/auth/cas/callback":          iam.AccessPublic,
	"POST /api/v1/auth/refresh":              iam.AccessPublic,
	"POST /api/v1/auth/logout":               iam.AccessPublic,
	"GET /api/v1/categories":                 iam.AccessOptional,
	// The public home page; drafts are added for system:manage only.
	"GET /api/v1/portal/announcements": iam.AccessOptional,
	"GET /api/v1/portal/agenda":        iam.AccessOptional,
	// The home page layout is the same for everybody.
	"GET /api/v1/portal/homepage":             iam.AccessPublic,
	"GET /api/v1/portal/homepage/media/{key}": iam.AccessPublic,
	"GET /api/v1/courses":                     iam.AccessOptional,
	"GET /api/v1/courses/{id}":                iam.AccessOptional,
	courseImageGetRoute:                       iam.AccessOptional,
	courseMediaGetRoute:                       iam.AccessOptional,
	// Authorized by the signature in the URL instead of a token.
	downloadRoute: iam.AccessPublic,
	// Pictures are shown by <img>, which sends no token; their names are random.
	avatarGetRoute: iam.AccessPublic,
	// Personal RFC 5545 .ics calendar feed authenticated by SHA-256 token hash
	// and strictly rate-limited per client IP.
	calendarFeedICSRoute: iam.AccessPublic,
	// Anyone who holds a certificate may check it, for example by its QR code.
	certificateVerifyRoute: iam.AccessPublic,
	// What a user who must change their password may still do.
	meRoute:       iam.AccessSession,
	passwordRoute: iam.AccessSession,
}

// The aliases give the embedded handlers distinct field names.
type (
	systemHandler         = system.Handler
	iamHandler            = iam.Handler
	cohortHandler         = cohort.Handler
	courseHandler         = course.Handler
	courseTransferHandler = coursetransfer.Handler
	activityHandler       = activity.Handler
	assignmentHandler     = assignment.Handler
	quizHandler           = quiz.Handler
	gradebookHandler      = gradebook.Handler
	themeHandler          = theme.Handler
	siteHandler           = site.Handler
	forumHandler          = forum.Handler
	choiceHandler         = choice.Handler
	attendanceHandler     = attendance.Handler
	feedbackHandler       = feedback.Handler
	glossaryHandler       = glossary.Handler
	stickyNotesHandler    = stickynotes.Handler
	wikiHandler           = wiki.Handler
	lessonHandler         = lesson.Handler
	workshopHandler       = workshop.Handler
	databaseHandler       = database.Handler
	imscpHandler          = imscp.Handler
	scormHandler          = scorm.Handler
	h5pHandler            = h5p.Handler
	completionHandler     = completion.Handler
	calendarHandler       = calendar.Handler
	notificationHandler   = notification.Handler
	certificateHandler    = certificate.Handler
	auditHandler          = audit.Handler
	workerHandler         = worker.Handler
	trashHandler          = trash.Handler
)

// Server delegates each operation to the module that owns it.
type Server struct {
	*systemHandler
	*iamHandler
	*cohortHandler
	*courseHandler
	*courseTransferHandler
	*activityHandler
	*assignmentHandler
	*quizHandler
	*gradebookHandler
	*themeHandler
	*siteHandler
	*forumHandler
	*choiceHandler
	*attendanceHandler
	*feedbackHandler
	*glossaryHandler
	*stickyNotesHandler
	*wikiHandler
	*lessonHandler
	*workshopHandler
	*databaseHandler
	*imscpHandler
	*scormHandler
	*h5pHandler
	*completionHandler
	*calendarHandler
	*notificationHandler
	*certificateHandler
	*auditHandler
	*workerHandler
	*trashHandler
	downloadHandler
}

var _ generated.StrictServerInterface = (*Server)(nil)

// NewServer composes the module handlers. downloads is nil when the object store
// serves its own signed URLs.
func NewServer(systemModule *system.Handler, iamModule *iam.Handler, cohortModule *cohort.Handler,
	courseModule *course.Handler, courseTransferModule *coursetransfer.Handler, activityModule *activity.Handler, assignmentModule *assignment.Handler,
	quizModule *quiz.Handler, gradebookModule *gradebook.Handler, themeModule *theme.Handler,
	siteModule *site.Handler, forumModule *forum.Handler, choiceModule *choice.Handler,
	attendanceModule *attendance.Handler, feedbackModule *feedback.Handler,
	glossaryModule *glossary.Handler, stickyNotesModule *stickynotes.Handler, wikiModule *wiki.Handler,
	lessonModule *lesson.Handler, workshopModule *workshop.Handler, databaseModule *database.Handler,
	imscpModule *imscp.Handler, scormModule *scorm.Handler, h5pModule *h5p.Handler,
	completionModule *completion.Handler, calendarModule *calendar.Handler, notificationModule *notification.Handler,
	certificateModule *certificate.Handler, auditModule *audit.Handler, workerModule *worker.Handler, trashModule *trash.Handler,
	downloads storage.SelfServed) *Server {
	return &Server{
		systemHandler: systemModule, iamHandler: iamModule, cohortHandler: cohortModule,
		courseHandler: courseModule, courseTransferHandler: courseTransferModule, activityHandler: activityModule, assignmentHandler: assignmentModule,
		quizHandler: quizModule, gradebookHandler: gradebookModule, themeHandler: themeModule,
		siteHandler: siteModule, forumHandler: forumModule, choiceHandler: choiceModule,
		attendanceHandler: attendanceModule, feedbackHandler: feedbackModule,
		glossaryHandler: glossaryModule, stickyNotesHandler: stickyNotesModule, wikiHandler: wikiModule,
		lessonHandler: lessonModule, workshopHandler: workshopModule, databaseHandler: databaseModule,
		imscpHandler: imscpModule, scormHandler: scormModule, h5pHandler: h5pModule,
		completionHandler: completionModule, calendarHandler: calendarModule, notificationHandler: notificationModule,
		certificateHandler: certificateModule, auditHandler: auditModule, workerHandler: workerModule, trashHandler: trashModule,
		downloadHandler: downloadHandler{files: downloads},
	}
}

// MountExamSocket registers the live exam WebSocket of quiz attempts. It stays
// outside api/openapi.yaml and the Bearer middleware: the handler authenticates
// the upgrade itself, with a ticket from issueQuizAttemptTicket.
func MountExamSocket(router chi.Router, socket http.Handler) {
	router.Method(http.MethodGet, quiz.SocketRoute, socket)
}

// MountProctorSocket registers the live proctoring WebSocket of a quiz. Like
// the exam socket it stays outside the Bearer middleware and authenticates the
// upgrade with a single-use ticket from issueQuizProctorTicket.
func MountProctorSocket(router chi.Router, socket http.Handler) {
	router.Method(http.MethodGet, quiz.ProctorSocketRoute, socket)
}

// MountForumSocket registers the live WebSocket of forums. Like the exam
// socket it stays outside the Bearer middleware and takes a ticket, from
// issueForumTicket.
func MountForumSocket(router chi.Router, socket http.Handler) {
	router.Method(http.MethodGet, forum.SocketRoute, socket)
}

// MountNotificationSocket registers the live personal WebSocket of
// notifications. Like the exam socket it stays outside the Bearer middleware
// and takes a single-use ticket from issueNotificationRealtimeTicket, binding
// strictly to the caller's own user:<userID> room.
func MountNotificationSocket(router chi.Router, socket http.Handler) {
	router.Method(http.MethodGet, notification.SocketRoute, socket)
}

// Mount registers all API routes on router.
func Mount(router chi.Router, server *Server, authenticator iam.Authenticator, limits RateLimits, logger *slog.Logger) {
	strict := generated.NewStrictHandlerWithOptions(server, nil, generated.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpserver.RequestErrorHandler(logger),
		ResponseErrorHandlerFunc: httpserver.ResponseErrorHandler(logger),
	})
	generated.HandlerWithOptions(strict, generated.ChiServerOptions{
		BaseRouter:       router,
		ErrorHandlerFunc: httpserver.RequestErrorHandler(logger),
		// The last middleware runs first.
		Middlewares: []generated.MiddlewareFunc{
			rateLimit(limits, httpserver.ResponseErrorHandler(logger)),
			extendDeadlines(logger),
			iam.Authenticate(authenticator, accessOf, httpserver.ResponseErrorHandler(logger)),
			limitBody,
		},
	})
}

func routeOf(r *http.Request) string {
	return r.Method + " " + chi.RouteContext(r.Context()).RoutePattern()
}

func accessOf(r *http.Request) iam.Access {
	return routeAccess[routeOf(r)]
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(maxBodyBytes)
		switch route := routeOf(r); {
		case route == logoUploadRoute:
			limit = maxLogoUploadBytes
		case route == courseImageUploadRoute:
			limit = maxCourseImageUploadBytes
		case route == courseMediaUploadRoute:
			limit = maxCourseMediaUploadBytes
		case route == folderUploadRoute:
			limit = maxFolderUploadBytes
		case isDatabaseEntryUpload(route):
			limit = maxDatabaseEntryUploadBytes
		case isPackageUpload(route):
			limit = maxPackageUploadBytes
		case isAvatarUpload(route):
			limit = maxAvatarUploadBytes
		case isCSVImportUpload(route):
			limit = maxCSVUploadBytes
		case isQuestionImportUpload(route):
			limit = maxQuestionImportUploadBytes
		case route == adminLanguageUpsertRoute:
			limit = maxLanguagePackBodyBytes
		case route == courseRestoreRoute:
			limit = maxCourseBackupUploadBytes
		case route == certificateBackgroundUploadRoute:
			limit = maxCertificateBackgroundUploadBytes
		case route == homepageMediaUploadRoute:
			limit = maxHomepageMediaUploadBytes
		case acceptsFile(route):
			limit = maxUploadBytes
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

// extendDeadlines gives file transfers more time. It runs after authentication,
// so anonymous requests cannot hold an upload open.
func extendDeadlines(logger *slog.Logger) generated.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if route := routeOf(r); acceptsFile(route) || route == downloadRoute || route == folderZipRoute || route == questionExportRoute ||
				route == emptyTrashRoute || route == courseCloneRoute || route == courseBackupRoute || route == quizReportExportRoute ||
				route == certificatePreviewRoute || route == certificateDownloadRoute || route == auditExportRoute {
				controller := http.NewResponseController(w)
				deadline := time.Now().Add(transferTimeout)
				err := errors.Join(controller.SetReadDeadline(deadline), controller.SetWriteDeadline(deadline))
				// Test recorders have no connection to set deadlines on.
				if err != nil && !errors.Is(err, http.ErrNotSupported) {
					logger.WarnContext(r.Context(), "extend deadlines", slog.Any("error", err))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
