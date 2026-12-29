package calendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	feedTokenBytes = 32
	feedPathPrefix = "/api/v1/calendar/feed/"
	feedPathSuffix = ".ics"
)

// Dependencies wires a calendar Service. All cross-module reads cross narrow
// Go interfaces so this module never queries another module's tables.
type Dependencies struct {
	Tokens         TokenStore
	Users          UserChecker
	Courses        CourseSource
	Activities     ActivitySource
	Assignments    AssignmentSource
	Quizzes        QuizSource
	Attendance     AttendanceSource
	PortalAgenda   PortalAgendaSource
	CalendarName   CalendarNameSource
	FrontendOrigin string
}

// Service aggregates per-user calendar events and manages personal .ics feeds.
type Service struct {
	tokens         TokenStore
	users          UserChecker
	courses        CourseSource
	activities     ActivitySource
	assignments    AssignmentSource
	quizzes        QuizSource
	attendance     AttendanceSource
	portalAgenda   PortalAgendaSource
	calendarName   CalendarNameSource
	frontendOrigin string
	now            func() time.Time
}

// NewService constructs a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		tokens:         deps.Tokens,
		users:          deps.Users,
		courses:        deps.Courses,
		activities:     deps.Activities,
		assignments:    deps.Assignments,
		quizzes:        deps.Quizzes,
		attendance:     deps.Attendance,
		portalAgenda:   deps.PortalAgenda,
		calendarName:   deps.CalendarName,
		frontendOrigin: strings.TrimRight(strings.TrimSpace(deps.FrontendOrigin), "/"),
		now:            time.Now,
	}
}

// ListEvents returns unified calendar events for userID within the requested
// date window (defaulting to the current UTC month, capped at 180 days).
func (s *Service) ListEvents(ctx context.Context, userID uuid.UUID, query ListQuery) (EventList, error) {
	fromDate, toDate, err := s.resolveDateRange(query.From, query.To)
	if err != nil {
		return EventList{}, err
	}
	typeFilter, err := buildTypeFilter(query.Types)
	if err != nil {
		return EventList{}, err
	}

	fromAt := fromDate.UTC()
	// Inclusive end of the toDate UTC day.
	toAt := toDate.UTC().Add(24*time.Hour - time.Nanosecond)

	events, courses, err := s.aggregate(ctx, userID, fromAt, toAt, query.CourseID, typeFilter)
	if err != nil {
		return EventList{}, fmt.Errorf("calendar.ListEvents: %w", err)
	}
	return EventList{
		From:    fromDate.Format(dateLayout),
		To:      toDate.Format(dateLayout),
		Items:   events,
		Courses: courses,
	}, nil
}

// GetFeedTokenStatus reports whether userID currently has a personal feed token.
func (s *Service) GetFeedTokenStatus(ctx context.Context, userID uuid.UUID) (FeedTokenStatus, error) {
	rec, err := s.tokens.GetFeedTokenByUser(ctx, userID)
	if errors.Is(err, apperr.ErrNotFound) {
		return FeedTokenStatus{HasToken: false}, nil
	}
	if err != nil {
		return FeedTokenStatus{}, fmt.Errorf("calendar.GetFeedTokenStatus: %w", err)
	}
	createdAt := rec.CreatedAt.UTC()
	updatedAt := rec.UpdatedAt.UTC()
	return FeedTokenStatus{
		HasToken:  true,
		CreatedAt: &createdAt,
		UpdatedAt: &updatedAt,
	}, nil
}

// RotateFeedToken creates or rotates a user's 32-byte random feed token,
// storing only its SHA-256 digest and returning the raw token once.
func (s *Service) RotateFeedToken(ctx context.Context, userID uuid.UUID) (FeedTokenIssued, error) {
	buf := make([]byte, feedTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return FeedTokenIssued{}, fmt.Errorf("calendar.RotateFeedToken: generate token: %w", err)
	}
	rawToken := base64.RawURLEncoding.EncodeToString(buf)
	rec, err := s.tokens.UpsertFeedToken(ctx, userID, hashToken(rawToken))
	if err != nil {
		return FeedTokenIssued{}, fmt.Errorf("calendar.RotateFeedToken: %w", err)
	}
	return FeedTokenIssued{
		Token:     rawToken,
		FeedURL:   feedPathPrefix + rawToken + feedPathSuffix,
		CreatedAt: rec.CreatedAt.UTC(),
		UpdatedAt: rec.UpdatedAt.UTC(),
	}, nil
}

// RevokeFeedToken deletes the user's personal feed token immediately.
func (s *Service) RevokeFeedToken(ctx context.Context, userID uuid.UUID) error {
	if err := s.tokens.DeleteFeedToken(ctx, userID); err != nil {
		return fmt.Errorf("calendar.RevokeFeedToken: %w", err)
	}
	return nil
}

// RenderFeedICS validates rawToken (without leaking existence or account state),
// aggregates the owner's events for [-30d, +180d], and renders an RFC 5545 feed.
func (s *Service) RenderFeedICS(ctx context.Context, rawToken string) ([]byte, error) {
	token := strings.TrimSpace(rawToken)
	token = strings.TrimSuffix(token, feedPathSuffix)
	if len(token) < 32 || len(token) > 128 {
		return nil, apperr.ErrNotFound
	}
	userID, err := s.tokens.GetFeedUserByTokenHash(ctx, hashToken(token))
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, apperr.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("calendar.RenderFeedICS: %w", err)
	}
	if s.users != nil {
		active, activeErr := s.users.IsUserActive(ctx, userID)
		if activeErr != nil {
			return nil, fmt.Errorf("calendar.RenderFeedICS: %w", activeErr)
		}
		if !active {
			return nil, apperr.ErrNotFound
		}
	}

	now := s.now().UTC()
	fromAt := now.AddDate(0, 0, -FeedLookbackDays)
	toAt := now.AddDate(0, 0, FeedLookaheadDays)

	events, _, err := s.aggregate(ctx, userID, fromAt, toAt, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("calendar.RenderFeedICS: %w", err)
	}

	calName := ""
	if s.calendarName != nil {
		calName = s.calendarName.InstitutionName(ctx)
	}
	return RenderICS(calName, s.frontendOrigin, now, events), nil
}

func (s *Service) resolveDateRange(fromParam, toParam *string) (time.Time, time.Time, error) {
	now := s.now().UTC()
	defaultFrom := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	defaultTo := defaultFrom.AddDate(0, 1, -1)

	fromDate := defaultFrom
	if fromParam != nil && strings.TrimSpace(*fromParam) != "" {
		parsed, err := time.Parse(dateLayout, strings.TrimSpace(*fromParam))
		if err != nil {
			return time.Time{}, time.Time{}, apperr.Invalid("from", "must be in YYYY-MM-DD format")
		}
		fromDate = parsed.UTC()
	}

	toDate := defaultTo
	if toParam != nil && strings.TrimSpace(*toParam) != "" {
		parsed, err := time.Parse(dateLayout, strings.TrimSpace(*toParam))
		if err != nil {
			return time.Time{}, time.Time{}, apperr.Invalid("to", "must be in YYYY-MM-DD format")
		}
		toDate = parsed.UTC()
	} else if fromParam != nil && strings.TrimSpace(*fromParam) != "" {
		// When only `from` is provided, default to the end of `from`'s month.
		toDate = time.Date(fromDate.Year(), fromDate.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, -1)
	}

	if toDate.Before(fromDate) {
		return time.Time{}, time.Time{}, apperr.Invalid("to", "must be on or after from")
	}
	if toDate.Sub(fromDate) > MaxQuerySpanDays*24*time.Hour {
		return time.Time{}, time.Time{}, apperr.Invalid("to", fmt.Sprintf("date range must not exceed %d days", MaxQuerySpanDays))
	}
	return fromDate, toDate, nil
}

func buildTypeFilter(types []SourceType) (map[SourceType]bool, error) {
	if len(types) == 0 {
		return nil, nil
	}
	set := make(map[SourceType]bool, len(types))
	for _, t := range types {
		if !ValidSourceType(t) {
			return nil, apperr.Invalid("types", fmt.Sprintf("unknown source type %q", t))
		}
		set[t] = true
	}
	return set, nil
}

func wantType(filter map[SourceType]bool, st SourceType) bool {
	if len(filter) == 0 {
		return true
	}
	return filter[st]
}

func (s *Service) aggregate(
	ctx context.Context,
	userID uuid.UUID,
	fromAt, toAt time.Time,
	courseFilter *uuid.UUID,
	typeFilter map[SourceType]bool,
) ([]Event, []CourseOption, error) {
	var allCourses []CourseSummary
	if s.courses != nil {
		var err error
		allCourses, err = s.courses.ListUserCourses(ctx, userID)
		if err != nil {
			return nil, nil, err
		}
	}

	courseOptions := make([]CourseOption, len(allCourses))
	courseByID := make(map[uuid.UUID]CourseSummary, len(allCourses))
	selectedCourseIDs := make([]uuid.UUID, 0, len(allCourses))
	for i, c := range allCourses {
		courseOptions[i] = CourseOption{ID: c.ID, Code: c.Code, Title: c.Title}
		courseByID[c.ID] = c
		if courseFilter == nil || *courseFilter == c.ID {
			selectedCourseIDs = append(selectedCourseIDs, c.ID)
		}
	}

	events := make([]Event, 0, 16)

	// Determine which activity kinds are needed.
	wantAssign := wantType(typeFilter, SourceAssignmentDue)
	wantQuiz := wantType(typeFilter, SourceQuizOpen) || wantType(typeFilter, SourceQuizClose)
	wantAttend := wantType(typeFilter, SourceAttendanceSession)

	var kinds []string
	if wantAssign {
		kinds = append(kinds, "assignment")
	}
	if wantQuiz {
		kinds = append(kinds, "quiz")
	}
	if wantAttend {
		kinds = append(kinds, "attendance")
	}

	if s.activities != nil && len(selectedCourseIDs) > 0 && len(kinds) > 0 {
		acts, err := s.activities.ListActivities(ctx, selectedCourseIDs, kinds)
		if err != nil {
			return nil, nil, err
		}

		actByID := make(map[uuid.UUID]ActivitySummary, len(acts))
		var assignIDs, quizIDs, attendIDs []uuid.UUID
		for _, act := range acts {
			course, ok := courseByID[act.CourseID]
			if !ok {
				continue
			}
			// Enforce strict learner visibility: hidden activities OR activities
			// inside hidden sections are never leaked to learners.
			if !course.CanViewHidden {
				if !act.IsVisible {
					continue
				}
				if _, secVisible := course.VisibleSectionIDs[act.SectionID]; !secVisible {
					continue
				}
			}
			actByID[act.ID] = act
			switch act.Kind {
			case "assignment":
				assignIDs = append(assignIDs, act.ID)
			case "quiz":
				quizIDs = append(quizIDs, act.ID)
			case "attendance":
				attendIDs = append(attendIDs, act.ID)
			}
		}

		if wantAssign && s.assignments != nil && len(assignIDs) > 0 {
			items, err := s.assignments.ListAssignmentsDue(ctx, assignIDs, fromAt, toAt)
			if err != nil {
				return nil, nil, err
			}
			for _, item := range items {
				act, ok := actByID[item.ActivityID]
				if !ok {
					continue
				}
				c := courseByID[act.CourseID]
				courseID := act.CourseID
				actID := act.ID
				desc := plainPreview(act.Summary)
				if desc == "" {
					desc = plainPreview(item.Instructions)
				}
				events = append(events, Event{
					ID:          fmt.Sprintf("%s:%s", SourceAssignmentDue, act.ID),
					SourceType:  SourceAssignmentDue,
					Title:       act.Title,
					Description: desc,
					StartsAt:    item.DueAt.UTC(),
					AllDay:      false,
					CourseID:    &courseID,
					CourseCode:  c.Code,
					CourseTitle: c.Title,
					ActivityID:  &actID,
					LinkURL:     fmt.Sprintf("/courses/%s/activities/%s", act.CourseID, act.ID),
				})
			}
		}

		if wantQuiz && s.quizzes != nil && len(quizIDs) > 0 {
			items, err := s.quizzes.ListQuizWindows(ctx, quizIDs, fromAt, toAt)
			if err != nil {
				return nil, nil, err
			}
			for _, item := range items {
				act, ok := actByID[item.ActivityID]
				if !ok {
					continue
				}
				c := courseByID[act.CourseID]
				courseID := act.CourseID
				actID := act.ID
				desc := plainPreview(act.Summary)
				if desc == "" {
					desc = plainPreview(item.Instructions)
				}
				link := fmt.Sprintf("/courses/%s/activities/%s", act.CourseID, act.ID)
				if wantType(typeFilter, SourceQuizOpen) && item.OpenAt != nil && !item.OpenAt.Before(fromAt) && !item.OpenAt.After(toAt) {
					var endsAt *time.Time
					if item.CloseAt != nil && !item.CloseAt.Before(*item.OpenAt) {
						t := item.CloseAt.UTC()
						endsAt = &t
					}
					events = append(events, Event{
						ID:          fmt.Sprintf("%s:%s", SourceQuizOpen, act.ID),
						SourceType:  SourceQuizOpen,
						Title:       act.Title,
						Description: desc,
						StartsAt:    item.OpenAt.UTC(),
						EndsAt:      endsAt,
						AllDay:      false,
						CourseID:    &courseID,
						CourseCode:  c.Code,
						CourseTitle: c.Title,
						ActivityID:  &actID,
						LinkURL:     link,
					})
				}
				if wantType(typeFilter, SourceQuizClose) && item.CloseAt != nil && !item.CloseAt.Before(fromAt) && !item.CloseAt.After(toAt) {
					events = append(events, Event{
						ID:          fmt.Sprintf("%s:%s", SourceQuizClose, act.ID),
						SourceType:  SourceQuizClose,
						Title:       act.Title,
						Description: desc,
						StartsAt:    item.CloseAt.UTC(),
						AllDay:      false,
						CourseID:    &courseID,
						CourseCode:  c.Code,
						CourseTitle: c.Title,
						ActivityID:  &actID,
						LinkURL:     link,
					})
				}
			}
		}

		if wantAttend && s.attendance != nil && len(attendIDs) > 0 {
			sessions, err := s.attendance.ListAttendanceSessions(ctx, attendIDs, fromAt, toAt)
			if err != nil {
				return nil, nil, err
			}
			for _, sess := range sessions {
				act, ok := actByID[sess.ActivityID]
				if !ok {
					continue
				}
				c := courseByID[act.CourseID]
				courseID := act.CourseID
				actID := act.ID
				title := strings.TrimSpace(sess.Title)
				if title == "" {
					title = act.Title
				} else if act.Title != "" && !strings.EqualFold(title, act.Title) {
					title = act.Title + " — " + title
				}
				endsAt := sess.EndsAt.UTC()
				events = append(events, Event{
					ID:          fmt.Sprintf("%s:%s", SourceAttendanceSession, sess.SessionID),
					SourceType:  SourceAttendanceSession,
					Title:       title,
					Description: plainPreview(sess.Description),
					StartsAt:    sess.StartsAt.UTC(),
					EndsAt:      &endsAt,
					AllDay:      false,
					CourseID:    &courseID,
					CourseCode:  c.Code,
					CourseTitle: c.Title,
					ActivityID:  &actID,
					LinkURL:     fmt.Sprintf("/courses/%s/activities/%s", act.CourseID, act.ID),
				})
			}
		}
	}

	// Include published portal agenda items when not filtering by a specific course.
	if courseFilter == nil && wantType(typeFilter, SourcePortalAgenda) && s.portalAgenda != nil {
		agendaItems, err := s.portalAgenda.ListPortalAgenda(ctx, fromAt, toAt)
		if err != nil {
			return nil, nil, err
		}
		for _, item := range agendaItems {
			desc := plainPreview(item.Description)
			if loc := strings.TrimSpace(item.Location); loc != "" {
				if desc != "" {
					desc = loc + " · " + desc
				} else {
					desc = loc
				}
			}
			events = append(events, Event{
				ID:          fmt.Sprintf("%s:%s", SourcePortalAgenda, item.ID),
				SourceType:  SourcePortalAgenda,
				Title:       item.Title,
				Description: desc,
				StartsAt:    item.StartsAt.UTC(),
				EndsAt:      item.EndsAt,
				AllDay:      false,
				LinkURL:     "/#pengumuman",
			})
		}
	}

	slices.SortFunc(events, func(a, b Event) int {
		if cmp := a.StartsAt.Compare(b.StartsAt); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})

	return events, courseOptions, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
