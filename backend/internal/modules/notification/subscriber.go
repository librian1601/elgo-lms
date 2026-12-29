package notification

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/certificate"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

var (
	htmlStripPattern = regexp.MustCompile(`<[^>]*>`)
	wsCollapse       = regexp.MustCompile(`\s+`)
)

// Subscribe registers domain event handlers on bus to create in-app + realtime
// notifications and queue optional email jobs. Returns an unsubscribe callback.
func (s *Service) Subscribe(bus *eventbus.Bus) func() {
	removers := []func(){
		bus.Subscribe(assignment.EventAssignmentCreated, s.handleAssignmentCreated),
		bus.Subscribe(assignment.EventAssignmentGraded, s.handleAssignmentGraded),
		bus.Subscribe(quiz.EventQuizGraded, s.handleQuizGraded),
		bus.Subscribe(course.EventUserEnrolled, s.handleUserEnrolled),
		bus.Subscribe(certificate.EventCertificateIssued, s.handleCertificateIssued),
		bus.Subscribe(forum.EventThreadCreated, s.handleForumThreadCreated),
		bus.Subscribe(site.EventAnnouncementChanged, s.handlePortalAnnouncementChanged),
		bus.Subscribe(site.EventAgendaChanged, s.handlePortalAgendaChanged),
	}
	return func() {
		for _, remove := range removers {
			remove()
		}
	}
}

func (s *Service) isIndonesian(ctx context.Context) bool {
	if s.portal == nil {
		return true
	}
	loc := strings.ToLower(strings.TrimSpace(s.portal.DefaultLocale(ctx)))
	return loc == "" || loc == "id" || strings.HasPrefix(loc, "id-")
}

func (s *Service) pick(ctx context.Context, idText, enText string) string {
	if s.isIndonesian(ctx) {
		return idText
	}
	return enText
}

func (s *Service) handleAssignmentCreated(ctx context.Context, event eventbus.Event) error {
	e, ok := event.(assignment.AssignmentCreated)
	if !ok || s.courses == nil {
		return nil
	}
	recipients, err := s.courses.ListActiveStudentIDs(ctx, e.CourseID)
	if err != nil {
		return fmt.Errorf("notification.handleAssignmentCreated: %w", err)
	}
	courseTitle := s.courseTitle(ctx, e.CourseID)
	actor := e.ActorID
	title := fmt.Sprintf(s.pick(ctx, "Tugas baru: %s", "New assignment: %s"), e.Title)
	body := courseTitle
	if e.DueAt != nil {
		dueStr := e.DueAt.UTC().Format("2006-01-02 15:04 UTC")
		if body != "" {
			body += " · "
		}
		body += fmt.Sprintf(s.pick(ctx, "Tenggat %s", "Due %s"), dueStr)
	}
	return s.Dispatch(ctx, DispatchInput{
		RecipientIDs: recipients,
		ActorID:      &actor,
		Category:     CategoryAssignment,
		EventType:    e.EventName(),
		Title:        title,
		Body:         body,
		LinkURL:      fmt.Sprintf("/courses/%s/activities/%s", e.CourseID, e.ActivityID),
		Metadata: map[string]any{
			"course_id":   e.CourseID.String(),
			"activity_id": e.ActivityID.String(),
		},
	})
}

func (s *Service) handleAssignmentGraded(ctx context.Context, event eventbus.Event) error {
	e, ok := event.(assignment.AssignmentGraded)
	if !ok {
		return nil
	}
	actor := e.GradedBy
	title := fmt.Sprintf(s.pick(ctx, "Tugas dinilai: %s", "Assignment graded: %s"), e.Title)
	body := fmt.Sprintf(s.pick(ctx, "Nilai Anda: %s / %s", "Your score: %s / %s"),
		formatScore(e.Score), formatScore(e.MaxScore))
	if courseTitle := s.courseTitle(ctx, e.CourseID); courseTitle != "" {
		body = courseTitle + " · " + body
	}
	return s.Dispatch(ctx, DispatchInput{
		RecipientIDs: []uuid.UUID{e.UserID},
		ActorID:      &actor,
		Category:     CategoryGrade,
		EventType:    e.EventName(),
		Title:        title,
		Body:         body,
		LinkURL:      fmt.Sprintf("/courses/%s/activities/%s", e.CourseID, e.ActivityID),
		Metadata: map[string]any{
			"course_id":   e.CourseID.String(),
			"activity_id": e.ActivityID.String(),
			"score":       e.Score,
			"max_score":   e.MaxScore,
		},
	})
}

func (s *Service) handleQuizGraded(ctx context.Context, event eventbus.Event) error {
	e, ok := event.(quiz.QuizGraded)
	if !ok {
		return nil
	}
	title := fmt.Sprintf(s.pick(ctx, "Nilai kuis diperbarui: %s", "Quiz grade updated: %s"), e.Title)
	body := fmt.Sprintf(s.pick(ctx, "Skor: %s / %s", "Score: %s / %s"),
		formatScore(e.Score), formatScore(e.MaxScore))
	if courseTitle := s.courseTitle(ctx, e.CourseID); courseTitle != "" {
		body = courseTitle + " · " + body
	}
	return s.Dispatch(ctx, DispatchInput{
		RecipientIDs: []uuid.UUID{e.UserID},
		ActorID:      e.GradedBy,
		Category:     CategoryGrade,
		EventType:    e.EventName(),
		Title:        title,
		Body:         body,
		LinkURL:      fmt.Sprintf("/courses/%s/activities/%s", e.CourseID, e.ActivityID),
		Metadata: map[string]any{
			"course_id":   e.CourseID.String(),
			"activity_id": e.ActivityID.String(),
			"attempt_id":  e.AttemptID.String(),
			"score":       e.Score,
			"max_score":   e.MaxScore,
		},
	})
}

func (s *Service) handleUserEnrolled(ctx context.Context, event eventbus.Event) error {
	e, ok := event.(course.UserEnrolled)
	if !ok {
		return nil
	}
	actor := e.ActorID
	courseTitle := s.courseTitle(ctx, e.CourseID)
	if courseTitle == "" {
		courseTitle = s.pick(ctx, "kelas baru", "a new course")
	}
	title := fmt.Sprintf(s.pick(ctx, "Terdaftar di kelas: %s", "Enrolled in course: %s"), courseTitle)
	body := fmt.Sprintf(s.pick(ctx, "Anda telah ditambahkan ke %s.", "You have been enrolled in %s."), courseTitle)
	return s.Dispatch(ctx, DispatchInput{
		RecipientIDs: []uuid.UUID{e.UserID},
		ActorID:      &actor,
		Category:     CategoryEnrollment,
		EventType:    e.EventName(),
		Title:        title,
		Body:         body,
		LinkURL:      fmt.Sprintf("/courses/%s", e.CourseID),
		Metadata: map[string]any{
			"course_id": e.CourseID.String(),
			"role_slug": e.RoleSlug,
		},
	})
}

func (s *Service) handleCertificateIssued(ctx context.Context, event eventbus.Event) error {
	e, ok := event.(certificate.CertificateIssued)
	if !ok {
		return nil
	}
	return s.Dispatch(ctx, DispatchInput{
		RecipientIDs: []uuid.UUID{e.UserID},
		ActorID:      e.ActorID,
		Category:     CategoryGrade,
		EventType:    e.EventName(),
		Title:        fmt.Sprintf(s.pick(ctx, "Sertifikat terbit: %s", "Certificate issued: %s"), e.CourseTitle),
		Body: fmt.Sprintf(s.pick(ctx, "Sertifikat Anda dengan kode %s siap diunduh.",
			"Your certificate with the code %s is ready to download."), e.Code),
		LinkURL: "/certificates",
		Metadata: map[string]any{
			"course_id":      e.CourseID.String(),
			"certificate_id": e.CertificateID.String(),
		},
	})
}

func (s *Service) handleForumThreadCreated(ctx context.Context, event eventbus.Event) error {
	e, ok := event.(forum.ThreadCreated)
	if !ok || s.forums == nil || s.courses == nil {
		return nil
	}
	info, err := s.forums.GetThreadInfo(ctx, e.ForumID, e.ThreadID)
	if err != nil {
		s.logger.WarnContext(ctx, "load forum thread for notification", slog.Any("error", err))
		return nil
	}
	var recipients []uuid.UUID
	if info.GroupID != nil {
		recipients, err = s.courses.ListGroupMemberIDs(ctx, info.CourseID, *info.GroupID)
	} else {
		recipients, err = s.courses.ListActiveParticipantIDs(ctx, info.CourseID)
	}
	if err != nil {
		return fmt.Errorf("notification.handleForumThreadCreated: %w", err)
	}

	prefix := s.pick(ctx, "Diskusi baru", "New discussion")
	if info.ForumType == forum.TypeAnnouncements {
		prefix = s.pick(ctx, "Pengumuman kelas", "Course announcement")
	}
	title := fmt.Sprintf("%s: %s", prefix, info.ThreadTitle)
	body := info.ForumTitle
	if courseTitle := s.courseTitle(ctx, info.CourseID); courseTitle != "" {
		body = courseTitle + " · " + info.ForumTitle
	}
	actor := e.ActorID
	return s.Dispatch(ctx, DispatchInput{
		RecipientIDs: recipients,
		ActorID:      &actor,
		Category:     CategoryAnnouncement,
		EventType:    e.EventName(),
		Title:        title,
		Body:         body,
		LinkURL:      fmt.Sprintf("/courses/%s/activities/%s/threads/%s", info.CourseID, info.ForumID, info.ThreadID),
		Metadata: map[string]any{
			"course_id":  info.CourseID.String(),
			"forum_id":   info.ForumID.String(),
			"thread_id":  info.ThreadID.String(),
			"forum_type": info.ForumType,
		},
	})
}

func (s *Service) handlePortalAnnouncementChanged(ctx context.Context, event eventbus.Event) error {
	e, ok := event.(site.AnnouncementChanged)
	if !ok || e.Action != site.ActionCreated || s.portal == nil || s.users == nil {
		return nil
	}
	item, err := s.portal.GetAnnouncement(ctx, e.ID)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("notification.handlePortalAnnouncementChanged: %w", err)
	}
	if !item.Published {
		return nil
	}
	recipients, err := s.listAllActiveUserIDs(ctx)
	if err != nil {
		return fmt.Errorf("notification.handlePortalAnnouncementChanged: %w", err)
	}
	actor := e.ActorID
	return s.Dispatch(ctx, DispatchInput{
		RecipientIDs: recipients,
		ActorID:      &actor,
		Category:     CategoryAnnouncement,
		EventType:    e.EventName(),
		Title:        fmt.Sprintf(s.pick(ctx, "Pengumuman portal: %s", "Portal announcement: %s"), item.Title),
		Body:         stripHTMLPreview(item.BodyHTML, 180),
		LinkURL:      "/#pengumuman",
		Metadata: map[string]any{
			"announcement_id": item.ID.String(),
		},
	})
}

func (s *Service) handlePortalAgendaChanged(ctx context.Context, event eventbus.Event) error {
	e, ok := event.(site.AgendaChanged)
	if !ok || e.Action != site.ActionCreated || s.portal == nil || s.users == nil {
		return nil
	}
	item, err := s.portal.GetAgendaItem(ctx, e.ID)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("notification.handlePortalAgendaChanged: %w", err)
	}
	if !item.Published {
		return nil
	}
	recipients, err := s.listAllActiveUserIDs(ctx)
	if err != nil {
		return fmt.Errorf("notification.handlePortalAgendaChanged: %w", err)
	}
	body := strings.TrimSpace(item.Description)
	if loc := strings.TrimSpace(item.Location); loc != "" {
		if body != "" {
			body = loc + " · " + body
		} else {
			body = loc
		}
	}
	actor := e.ActorID
	return s.Dispatch(ctx, DispatchInput{
		RecipientIDs: recipients,
		ActorID:      &actor,
		Category:     CategoryAnnouncement,
		EventType:    e.EventName(),
		Title:        fmt.Sprintf(s.pick(ctx, "Agenda baru: %s", "New agenda item: %s"), item.Title),
		Body:         truncateRunes(body, 180),
		LinkURL:      "/calendar",
		Metadata: map[string]any{
			"agenda_id": item.ID.String(),
		},
	})
}

func (s *Service) courseTitle(ctx context.Context, courseID uuid.UUID) string {
	if s.courses == nil {
		return ""
	}
	title, err := s.courses.GetCourseTitle(ctx, courseID)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(title)
}

func (s *Service) listAllActiveUserIDs(ctx context.Context) ([]uuid.UUID, error) {
	const pageSize = 500
	out := make([]uuid.UUID, 0, pageSize)
	for offset := int32(0); len(out) < maxFanOutUsers; offset += pageSize {
		limit := int32(min(pageSize, maxFanOutUsers-len(out))) // #nosec G115 -- bounded by pageSize
		batch, err := s.users.ListActiveUserIDs(ctx, limit, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, batch...)
		if len(batch) < int(limit) {
			break
		}
	}
	return out, nil
}

func formatScore(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func stripHTMLPreview(raw string, maxRunes int) string {
	clean := htmlStripPattern.ReplaceAllString(raw, " ")
	clean = html.UnescapeString(clean)
	clean = strings.TrimSpace(wsCollapse.ReplaceAllString(clean, " "))
	return truncateRunes(clean, maxRunes)
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}
