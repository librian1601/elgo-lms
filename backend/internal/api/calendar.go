package api

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/attendance"
	"github.com/librian1601/elgo-lms/backend/internal/modules/calendar"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/modules/theme"
)

// CalendarModules collects the owning modules wired into calendar.Service via
// narrow port adapters (zero cross-module SQL joins).
type CalendarModules struct {
	Tokens         calendar.TokenStore
	IAM            *iam.Service
	Courses        *course.Service
	Activities     *activity.Repository
	Assignments    *assignment.Repository
	Quizzes        *quiz.Repository
	Attendance     *attendance.Repository
	SiteRepo       *site.Repository
	Theme          *theme.Service
	FrontendOrigin string
}

// NewCalendarDeps adapts CalendarModules into calendar.Dependencies.
func NewCalendarDeps(m CalendarModules) calendar.Dependencies {
	var users calendar.UserChecker
	if m.IAM != nil {
		users = m.IAM
	}
	var courses calendar.CourseSource
	if m.Courses != nil {
		courses = calendarCourseAdapter{svc: m.Courses}
	}
	var activities calendar.ActivitySource
	if m.Activities != nil {
		activities = calendarActivityAdapter{repo: m.Activities}
	}
	var assignments calendar.AssignmentSource
	if m.Assignments != nil {
		assignments = calendarAssignmentAdapter{repo: m.Assignments}
	}
	var quizzes calendar.QuizSource
	if m.Quizzes != nil {
		quizzes = calendarQuizAdapter{repo: m.Quizzes}
	}
	var attend calendar.AttendanceSource
	if m.Attendance != nil {
		attend = calendarAttendanceAdapter{repo: m.Attendance}
	}
	var agenda calendar.PortalAgendaSource
	if m.SiteRepo != nil {
		agenda = calendarPortalAgendaAdapter{repo: m.SiteRepo}
	}
	var calName calendar.CalendarNameSource
	if m.Theme != nil {
		calName = calendarNameAdapter{svc: m.Theme}
	}
	return calendar.Dependencies{
		Tokens:         m.Tokens,
		Users:          users,
		Courses:        courses,
		Activities:     activities,
		Assignments:    assignments,
		Quizzes:        quizzes,
		Attendance:     attend,
		PortalAgenda:   agenda,
		CalendarName:   calName,
		FrontendOrigin: m.FrontendOrigin,
	}
}

type calendarCourseAdapter struct{ svc *course.Service }

func (a calendarCourseAdapter) ListUserCourses(ctx context.Context, userID uuid.UUID) ([]calendar.CourseSummary, error) {
	rows, err := a.svc.ListCalendarCourses(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]calendar.CourseSummary, len(rows))
	for i, r := range rows {
		out[i] = calendar.CourseSummary{
			ID:                r.ID,
			Code:              r.Code,
			Title:             r.Title,
			CanViewHidden:     r.CanViewHidden,
			VisibleSectionIDs: r.VisibleSectionIDs,
		}
	}
	return out, nil
}

type calendarActivityAdapter struct{ repo *activity.Repository }

func (a calendarActivityAdapter) ListActivities(ctx context.Context, courseIDs []uuid.UUID, kinds []string) ([]calendar.ActivitySummary, error) {
	rows, err := a.repo.ListActivitiesForCalendar(ctx, courseIDs, kinds)
	if err != nil {
		return nil, err
	}
	out := make([]calendar.ActivitySummary, len(rows))
	for i, r := range rows {
		out[i] = calendar.ActivitySummary{
			ID:        r.ID,
			CourseID:  r.CourseID,
			SectionID: r.SectionID,
			Kind:      r.Kind,
			Title:     r.Title,
			Summary:   r.Summary,
			IsVisible: r.IsVisible,
		}
	}
	return out, nil
}

type calendarAssignmentAdapter struct{ repo *assignment.Repository }

func (a calendarAssignmentAdapter) ListAssignmentsDue(ctx context.Context, activityIDs []uuid.UUID, fromAt, toAt time.Time) ([]calendar.AssignmentDueItem, error) {
	rows, err := a.repo.ListForCalendar(ctx, activityIDs, fromAt, toAt)
	if err != nil {
		return nil, err
	}
	out := make([]calendar.AssignmentDueItem, len(rows))
	for i, r := range rows {
		out[i] = calendar.AssignmentDueItem{
			ActivityID:   r.ActivityID,
			Instructions: r.Instructions,
			DueAt:        r.DueAt,
		}
	}
	return out, nil
}

type calendarQuizAdapter struct{ repo *quiz.Repository }

func (a calendarQuizAdapter) ListQuizWindows(ctx context.Context, activityIDs []uuid.UUID, fromAt, toAt time.Time) ([]calendar.QuizWindowItem, error) {
	rows, err := a.repo.ListForCalendar(ctx, activityIDs, fromAt, toAt)
	if err != nil {
		return nil, err
	}
	out := make([]calendar.QuizWindowItem, len(rows))
	for i, r := range rows {
		out[i] = calendar.QuizWindowItem{
			ActivityID:   r.ActivityID,
			Instructions: r.Instructions,
			OpenAt:       r.OpenAt,
			CloseAt:      r.CloseAt,
		}
	}
	return out, nil
}

type calendarAttendanceAdapter struct{ repo *attendance.Repository }

func (a calendarAttendanceAdapter) ListAttendanceSessions(ctx context.Context, activityIDs []uuid.UUID, fromAt, toAt time.Time) ([]calendar.AttendanceSessionItem, error) {
	rows, err := a.repo.ListForCalendar(ctx, activityIDs, fromAt, toAt)
	if err != nil {
		return nil, err
	}
	out := make([]calendar.AttendanceSessionItem, len(rows))
	for i, r := range rows {
		out[i] = calendar.AttendanceSessionItem{
			SessionID:   r.SessionID,
			ActivityID:  r.ActivityID,
			Title:       r.Title,
			Description: r.Description,
			StartsAt:    r.StartsAt,
			EndsAt:      r.EndsAt,
		}
	}
	return out, nil
}

type calendarPortalAgendaAdapter struct{ repo *site.Repository }

func (a calendarPortalAgendaAdapter) ListPortalAgenda(ctx context.Context, fromAt, toAt time.Time) ([]calendar.PortalAgendaItem, error) {
	rows, err := a.repo.ListPublishedAgendaInRange(ctx, fromAt, toAt)
	if err != nil {
		return nil, err
	}
	out := make([]calendar.PortalAgendaItem, len(rows))
	for i, r := range rows {
		out[i] = calendar.PortalAgendaItem{
			ID:          r.ID,
			Title:       r.Title,
			Description: r.Description,
			Location:    r.Location,
			StartsAt:    r.StartsAt,
			EndsAt:      r.EndsAt,
		}
	}
	return out, nil
}

type calendarNameAdapter struct{ svc *theme.Service }

func (a calendarNameAdapter) InstitutionName(ctx context.Context) string {
	cfg, err := a.svc.Get(ctx)
	if err != nil {
		return ""
	}
	return cfg.InstitutionName
}
