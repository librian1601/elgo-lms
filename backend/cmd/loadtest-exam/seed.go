package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// quizTimeLimit is long enough that no attempt runs out during a run, so every
// close is a submit by the student.
const quizTimeLimit = 3600

// student is one simulated exam taker.
type student struct {
	Index    int
	UserID   uuid.UUID
	Username string
	Token    string
	// UseWS sends autosaves over the exam WebSocket instead of HTTP.
	UseWS     bool
	AttemptID uuid.UUID
	Started   bool
	Submitted bool
	socket    *examSocket
}

// world is everything seeding created.
type world struct {
	RunID     string
	CourseID  uuid.UUID
	QuizID    uuid.UUID
	Questions []questionSpec
	Students  []*student
	Seeding   time.Duration
}

// forEach runs fn for 0..n-1 with at most limit calls at once, and stops
// starting new ones after the first error.
func forEach(ctx context.Context, n, limit int, fn func(ctx context.Context, i int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	slots := make(chan struct{}, max(limit, 1))
	var wg sync.WaitGroup
	for i := range n {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if err := fn(ctx, i); err != nil {
				cancel(err)
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return ctx.Err()
}

// bootstrapAdmin creates the system admin of the load test database as
// cmd/seed-admin does, through the IAM module.
func bootstrapAdmin(ctx context.Context, env *environment, jwtSecret, email, password string) (err error) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := eventbus.New(logger)
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		err = errors.Join(err, bus.Close(closeCtx))
	}()
	repository := iam.NewRepository(env.pool)
	checker := rbac.NewChecker(repository, rbac.NewRedisCache(env.redis), nil, logger)
	service, err := iam.NewService(ctx, repository, checker, bus, nil, iam.NewTokenIssuer(jwtSecret, time.Hour), time.Hour, logger)
	if err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}
	_, err = service.EnsureAdmin(ctx, iam.NewUser{
		Email: email, Username: "loadtest-admin", FirstName: "Load Test", LastName: "Admin", Password: password,
	})
	if err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}
	return nil
}

// seeder builds the course, quiz and students through the REST API.
type seeder struct {
	api    *api
	opts   options
	logf   func(string, ...any)
	admin  string
	runID  string
	series *series
}

func (s *seeder) call(ctx context.Context, method, path, token string, body, out any) error {
	return s.api.timed(ctx, s.series, method, path, token, body, out)
}

// refreshCookie is the name of the refresh token cookie.
const refreshCookie = "elgo_refresh_token"

// authenticate logs in, then rotates the refresh token rotations times, as a
// browser does every access token lifetime. Each rotation leaves a revoked
// token in the session's family, which the session check of every request
// has to look past. It returns the last access token.
func (s *seeder) authenticate(ctx context.Context, login, password string, rotations int) (string, error) {
	var session generated.SessionResponse
	cookies, err := s.api.send(ctx, request{
		method: http.MethodPost, path: "/api/v1/auth/login",
		body: generated.LoginRequest{Login: login, Password: password}, out: &session,
	})
	if err != nil {
		return "", fmt.Errorf("login %s: %w", login, err)
	}
	for i := range rotations {
		cookie := findCookie(cookies, refreshCookie)
		if cookie == nil {
			return "", fmt.Errorf("login %s: no %s cookie", login, refreshCookie)
		}
		cookies, err = s.api.send(ctx, request{
			method: http.MethodPost, path: "/api/v1/auth/refresh", cookie: cookie, out: &session,
		})
		if err != nil {
			return "", fmt.Errorf("refresh %d of %s: %w", i+1, login, err)
		}
	}
	return session.AccessToken, nil
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		// Sent back as a request cookie, which carries only name and value.
		if cookie.Name == name && cookie.Value != "" {
			return cookie
		}
	}
	return nil
}

// seed prepares one quiz in one course with enrolled, logged in students, each
// with -session-history rotated refresh tokens. It is not measured: the
// Argon2id hashing of sign-ups and logins would drown out the exam engine.
func seed(ctx context.Context, a *api, env *environment, opts options, jwtSecret string, logf func(string, ...any)) (*world, error) {
	started := time.Now()
	runID := fmt.Sprintf("%x", time.Now().Unix())
	adminEmail := "loadtest-admin@loadtest.invalid"
	password, err := randomSecret()
	if err != nil {
		return nil, err
	}
	if err = bootstrapAdmin(ctx, env, jwtSecret, adminEmail, password); err != nil {
		return nil, err
	}
	s := &seeder{api: a, opts: opts, logf: logf, runID: runID, series: newSeries()}
	if s.admin, err = s.authenticate(ctx, adminEmail, password, 0); err != nil {
		return nil, err
	}

	w := &world{RunID: runID, Questions: buildQuestions(opts.questions)}
	sectionID, err := s.course(ctx, w)
	if err != nil {
		return nil, err
	}
	if err = s.quiz(ctx, w, sectionID); err != nil {
		return nil, err
	}
	logf("seeded course %s and quiz %s with %d questions", w.CourseID, w.QuizID, len(w.Questions))

	if w.Students, err = s.students(ctx, w.CourseID, password); err != nil {
		return nil, err
	}
	w.Seeding = time.Since(started)
	return w, nil
}

func (s *seeder) course(ctx context.Context, w *world) (uuid.UUID, error) {
	var category generated.Category
	err := s.call(ctx, http.MethodPost, "/api/v1/categories", s.admin, generated.CreateCategoryRequest{
		Name: "Load Test " + s.runID, Slug: "loadtest-" + s.runID,
	}, &category)
	if err != nil {
		return uuid.Nil, fmt.Errorf("create category: %w", err)
	}
	var course generated.CourseDetail
	err = s.call(ctx, http.MethodPost, "/api/v1/courses", s.admin, generated.CreateCourseRequest{
		CategoryId: category.Id, Code: "LT-" + s.runID, Title: "Exam Load Test " + s.runID,
	}, &course)
	if err != nil {
		return uuid.Nil, fmt.Errorf("create course: %w", err)
	}
	w.CourseID = course.Id
	if err = s.call(ctx, http.MethodPost, "/api/v1/courses/"+course.Id.String()+"/publish", s.admin, nil, nil); err != nil {
		return uuid.Nil, fmt.Errorf("publish course: %w", err)
	}
	var section generated.Section
	err = s.call(ctx, http.MethodPost, "/api/v1/courses/"+course.Id.String()+"/sections", s.admin,
		generated.CreateSectionRequest{Title: "Final exam"}, &section)
	if err != nil {
		return uuid.Nil, fmt.Errorf("create section: %w", err)
	}
	return section.Id, nil
}

func (s *seeder) quiz(ctx context.Context, w *world, sectionID uuid.UUID) error {
	coursePath := "/api/v1/courses/" + w.CourseID.String()
	for i := range w.Questions {
		spec := &w.Questions[i]
		var created generated.Question
		err := s.call(ctx, http.MethodPost, coursePath+"/questions", s.admin, generated.CreateQuestionRequest{
			Kind: spec.Kind, Prompt: spec.Prompt, Payload: spec.Payload, DefaultPoints: &spec.Points,
		}, &created)
		if err != nil {
			return fmt.Errorf("create question %d: %w", i+1, err)
		}
		spec.ID = created.Id
	}

	var quiz generated.Quiz
	err := s.call(ctx, http.MethodPost, coursePath+"/sections/"+sectionID.String()+"/quizzes", s.admin,
		generated.CreateQuizRequest{
			Title: "Exam Rush " + s.runID, IsVisible: ptr(true), MaxAttempts: ptr(1),
			MaxScore: ptr(quizMaxScore), TimeLimitSeconds: ptr(quizTimeLimit),
			ShowResultsMode:  ptr(generated.ShowResultsMode("immediately")),
			ShuffleQuestions: ptr(true), ShuffleOptions: ptr(true),
		}, &quiz)
	if err != nil {
		return fmt.Errorf("create quiz: %w", err)
	}
	w.QuizID = quiz.Id

	var request generated.SetQuizQuestionsRequest
	for _, spec := range w.Questions {
		request.Questions = append(request.Questions, struct {
			Points     *float64  `json:"points,omitempty"`
			QuestionId uuid.UUID `json:"question_id"`
		}{Points: ptr(spec.Points), QuestionId: spec.ID})
	}
	if err = s.call(ctx, http.MethodPut, "/api/v1/quizzes/"+quiz.Id.String()+"/questions", s.admin, request, nil); err != nil {
		return fmt.Errorf("set quiz questions: %w", err)
	}
	return nil
}

// students signs up, enrols and logs in every student, in parallel.
func (s *seeder) students(ctx context.Context, courseID uuid.UUID, password string) ([]*student, error) {
	students := make([]*student, s.opts.students)
	wsCount := int(float64(s.opts.students)*s.opts.wsRatio + 0.5)
	var done atomic.Int64
	progress := max(s.opts.students/4, 1)
	err := forEach(ctx, s.opts.students, s.opts.seedConcurrency, func(ctx context.Context, i int) error {
		st := &student{Index: i, Username: fmt.Sprintf("lt%s-%05d", s.runID, i), UseWS: i < wsCount}
		var user generated.UserDetail
		err := s.call(ctx, http.MethodPost, "/api/v1/users", s.admin, generated.CreateUserRequest{
			Email: st.Username + "@loadtest.invalid", Username: st.Username,
			FirstName: "Load Test", LastName: fmt.Sprintf("Student %d", i+1), Password: &password,
		}, &user)
		if err != nil {
			return fmt.Errorf("create student %d: %w", i, err)
		}
		st.UserID = user.Id
		err = s.call(ctx, http.MethodPost, "/api/v1/courses/"+courseID.String()+"/enrollments", s.admin,
			generated.CreateEnrollmentRequest{UserId: user.Id, RoleSlug: ptr(generated.CourseRole("student"))}, nil)
		if err != nil {
			return fmt.Errorf("enrol student %d: %w", i, err)
		}
		if st.Token, err = s.authenticate(ctx, st.Username, password, s.opts.sessionHistory); err != nil {
			return err
		}
		students[i] = st
		if n := done.Add(1); n%int64(progress) == 0 {
			s.logf("seeded %d/%d students", n, s.opts.students)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return students, nil
}
