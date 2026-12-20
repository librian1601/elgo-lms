package attendance

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Querier is the persistence used inside or outside transactions.
type Querier interface {
	CreateSession(ctx context.Context, s Session) (Session, error)
	GetSession(ctx context.Context, id uuid.UUID) (Session, error)
	LockSession(ctx context.Context, id uuid.UUID) (Session, error)
	ListSessions(ctx context.Context, activityID uuid.UUID) ([]Session, error)
	UpdateSession(ctx context.Context, s Session) (Session, error)
	SoftDeleteSession(ctx context.Context, id uuid.UUID) error
	ListSessionRecords(ctx context.Context, sessionID uuid.UUID) ([]Record, error)
	ListActivityRecords(ctx context.Context, activityID uuid.UUID) ([]Record, error)
	ListUserActivityRecords(ctx context.Context, activityID, userID uuid.UUID) ([]Record, error)
	GetSessionUserRecord(ctx context.Context, sessionID, userID uuid.UUID) (*Record, error)
	UpsertRecord(ctx context.Context, rec Record) (Record, error)
	CreateSelfMarkRecord(ctx context.Context, rec Record) (Record, bool, error)
}

// Store is a Querier that also runs transactions and creates/updates
// attendance activities atomically with their activity row.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
	CreateAttendance(ctx context.Context, activity Activity) (Activity, error)
	UpdateAttendance(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Activities answers for the activity module.
type Activities interface {
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error)
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	AnnounceCreated(ctx context.Context, activity Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, activity Activity, actorID uuid.UUID)
}

// Roster answers for the course module without cross-module SQL joins.
type Roster interface {
	ActiveStudents(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// Groups answers for the course module about the members of its groups.
type Groups interface {
	// ListGroupMemberIDs returns the members of a live group of the course,
	// apperr.ErrNotFound when the group is not one of it.
	ListGroupMemberIDs(ctx context.Context, courseID, groupID uuid.UUID) ([]uuid.UUID, error)
}

// Directory answers for iam. It omits emails the caller of ctx may not see.
type Directory interface {
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies are what Service needs. All are required.
type Dependencies struct {
	Store      Store
	Activities Activities
	Roster     Roster
	Groups     Groups
	Directory  Directory
	Publisher  Publisher
	Logger     *slog.Logger
}

// Service implements Attendance business rules and authorization checks.
type Service struct {
	store      Store
	activities Activities
	roster     Roster
	groups     Groups
	directory  Directory
	publisher  Publisher
	logger     *slog.Logger
	now        func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store:      deps.Store,
		activities: deps.Activities,
		roster:     deps.Roster,
		groups:     deps.Groups,
		directory:  deps.Directory,
		publisher:  deps.Publisher,
		logger:     deps.Logger,
		now:        time.Now,
	}
}

type accessContext struct {
	activity Activity
	manage   bool
	enrolled bool
}

func (s *Service) read(ctx context.Context, userID, activityID uuid.UUID) (accessContext, error) {
	act, manage, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return accessContext{}, err
	}
	if act.Kind != KindAttendance {
		return accessContext{}, fmt.Errorf("not an attendance activity: %w", apperr.ErrNotFound)
	}
	var enrolled bool
	if !manage {
		enrolled, err = s.roster.ActivelyEnrolled(ctx, act.CourseID, userID)
		if err != nil {
			return accessContext{}, err
		}
	}
	return accessContext{activity: act, manage: manage, enrolled: enrolled}, nil
}

// ---- activity ----

// CreateAttendance adds an attendance activity to a section. Requires activity:manage.
func (s *Service) CreateAttendance(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewAttendance) (AttendanceActivity, error) {
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return AttendanceActivity{}, fmt.Errorf("attendance.CreateAttendance: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return AttendanceActivity{}, fmt.Errorf("attendance.CreateAttendance: %w", err)
	}
	created, err := s.store.CreateAttendance(ctx, Activity{
		ID:        id,
		CourseID:  courseID,
		SectionID: sectionID,
		Kind:      KindAttendance,
		Title:     input.Title,
		Summary:   input.Summary,
		IsVisible: input.IsVisible,
		CreatedBy: actorID,
	})
	if err != nil {
		return AttendanceActivity{}, fmt.Errorf("attendance.CreateAttendance: %w", err)
	}
	s.activities.AnnounceCreated(ctx, created, actorID)
	return AttendanceActivity{Activity: created, CanManage: true}, nil
}

// GetAttendance returns an attendance activity the caller may read.
func (s *Service) GetAttendance(ctx context.Context, userID, activityID uuid.UUID) (AttendanceActivity, error) {
	ac, err := s.read(ctx, userID, activityID)
	if err != nil {
		return AttendanceActivity{}, fmt.Errorf("attendance.GetAttendance: %w", err)
	}
	return AttendanceActivity{Activity: ac.activity, CanManage: ac.manage}, nil
}

// UpdateAttendance updates title/summary/visibility. Requires activity:manage.
func (s *Service) UpdateAttendance(ctx context.Context, actorID, activityID uuid.UUID, changes ActivityChanges) (AttendanceActivity, error) {
	ac, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return AttendanceActivity{}, fmt.Errorf("attendance.UpdateAttendance: %w", err)
	}
	if !ac.manage {
		return AttendanceActivity{}, fmt.Errorf("attendance.UpdateAttendance: %w", apperr.ErrForbidden)
	}
	updated, err := s.store.UpdateAttendance(ctx, activityID, changes)
	if err != nil {
		return AttendanceActivity{}, fmt.Errorf("attendance.UpdateAttendance: %w", err)
	}
	s.activities.AnnounceUpdated(ctx, updated, actorID)
	return AttendanceActivity{Activity: updated, CanManage: true}, nil
}

// ---- sessions ----

// ListSessions lists live sessions of an attendance activity.
func (s *Service) ListSessions(ctx context.Context, userID, activityID uuid.UUID) (SessionList, error) {
	ac, err := s.read(ctx, userID, activityID)
	if err != nil {
		return SessionList{}, fmt.Errorf("attendance.ListSessions: %w", err)
	}
	sessions, err := s.store.ListSessions(ctx, activityID)
	if err != nil {
		return SessionList{}, fmt.Errorf("attendance.ListSessions: %w", err)
	}

	countsBySession := make(map[uuid.UUID]*SessionCounts)
	myRecordBySession := make(map[uuid.UUID]Record)
	if ac.manage {
		records, recErr := s.store.ListActivityRecords(ctx, activityID)
		if recErr != nil {
			return SessionList{}, fmt.Errorf("attendance.ListSessions: %w", recErr)
		}
		for _, rec := range records {
			c := countsBySession[rec.SessionID]
			if c == nil {
				c = &SessionCounts{}
				countsBySession[rec.SessionID] = c
			}
			addStatusCount(c, rec.Status)
		}
	} else {
		records, recErr := s.store.ListUserActivityRecords(ctx, activityID, userID)
		if recErr != nil {
			return SessionList{}, fmt.Errorf("attendance.ListSessions: %w", recErr)
		}
		for _, rec := range records {
			myRecordBySession[rec.SessionID] = rec
		}
	}

	now := s.now().UTC()
	items := make([]SessionView, len(sessions))
	for i, sess := range sessions {
		v := s.sessionView(sess, ac.manage, now)
		if ac.manage {
			c := countsBySession[sess.ID]
			if c == nil {
				c = &SessionCounts{}
			}
			v.Counts = c
		} else if rec, ok := myRecordBySession[sess.ID]; ok {
			r := rec
			v.MyRecord = &r
		}
		items[i] = v
	}
	return SessionList{Items: items, CanManage: ac.manage}, nil
}

// GetSession returns one live session.
func (s *Service) GetSession(ctx context.Context, userID, sessionID uuid.UUID) (SessionView, error) {
	sess, ac, err := s.openSession(ctx, userID, sessionID)
	if err != nil {
		return SessionView{}, fmt.Errorf("attendance.GetSession: %w", err)
	}
	v := s.sessionView(sess, ac.manage, s.now().UTC())
	if ac.manage {
		records, recErr := s.store.ListSessionRecords(ctx, sessionID)
		if recErr != nil {
			return SessionView{}, fmt.Errorf("attendance.GetSession: %w", recErr)
		}
		counts := &SessionCounts{}
		for _, rec := range records {
			addStatusCount(counts, rec.Status)
		}
		v.Counts = counts
	} else {
		rec, recErr := s.store.GetSessionUserRecord(ctx, sessionID, userID)
		if recErr != nil {
			return SessionView{}, fmt.Errorf("attendance.GetSession: %w", recErr)
		}
		v.MyRecord = rec
	}
	return v, nil
}

// CreateSession adds a session to an attendance activity. Requires activity:manage.
func (s *Service) CreateSession(ctx context.Context, actorID, activityID uuid.UUID, input NewSession) (SessionView, error) {
	title, err := normalizeTitle(input.Title)
	if err != nil {
		return SessionView{}, err
	}
	description, err := normalizeProse("description", input.Description, maxDescriptionLen)
	if err != nil {
		return SessionView{}, err
	}
	startsAt := input.StartsAt.UTC()
	endsAt := input.EndsAt.UTC()
	if err = validateSessionWindow(startsAt, endsAt); err != nil {
		return SessionView{}, err
	}
	code, err := normalizeCode(input.SelfMarkCode)
	if err != nil {
		return SessionView{}, err
	}

	ac, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return SessionView{}, fmt.Errorf("attendance.CreateSession: %w", err)
	}
	if !ac.manage {
		return SessionView{}, fmt.Errorf("attendance.CreateSession: %w", apperr.ErrForbidden)
	}
	sessionID, err := uuid.NewV7()
	if err != nil {
		return SessionView{}, fmt.Errorf("attendance.CreateSession: %w", err)
	}
	created, err := s.store.CreateSession(ctx, Session{
		ID:            sessionID,
		ActivityID:    activityID,
		Title:         title,
		Description:   description,
		StartsAt:      startsAt,
		EndsAt:        endsAt,
		AllowSelfMark: input.AllowSelfMark,
		SelfMarkCode:  code,
	})
	if err != nil {
		return SessionView{}, fmt.Errorf("attendance.CreateSession: %w", err)
	}

	now := s.now().UTC()
	s.publish(ctx, SessionCreated{SessionChange{
		ActivityID: activityID, CourseID: ac.activity.CourseID,
		SessionID: created.ID, ActorID: actorID, OccurredAt: now,
	}})
	v := s.sessionView(created, true, now)
	v.Counts = &SessionCounts{}
	return v, nil
}

// UpdateSession edits a session. Requires activity:manage.
func (s *Service) UpdateSession(ctx context.Context, actorID, sessionID uuid.UUID, changes SessionChanges) (SessionView, error) {
	sess, ac, err := s.openSession(ctx, actorID, sessionID)
	if err != nil {
		return SessionView{}, fmt.Errorf("attendance.UpdateSession: %w", err)
	}
	if !ac.manage {
		return SessionView{}, fmt.Errorf("attendance.UpdateSession: %w", apperr.ErrForbidden)
	}

	next := sess
	if changes.Title != nil {
		title, tErr := normalizeTitle(*changes.Title)
		if tErr != nil {
			return SessionView{}, tErr
		}
		next.Title = title
	}
	if changes.Description != nil {
		desc, dErr := normalizeProse("description", *changes.Description, maxDescriptionLen)
		if dErr != nil {
			return SessionView{}, dErr
		}
		next.Description = desc
	}
	if changes.StartsAt != nil {
		next.StartsAt = changes.StartsAt.UTC()
	}
	if changes.EndsAt != nil {
		next.EndsAt = changes.EndsAt.UTC()
	}
	if err = validateSessionWindow(next.StartsAt, next.EndsAt); err != nil {
		return SessionView{}, err
	}
	if changes.AllowSelfMark != nil {
		next.AllowSelfMark = *changes.AllowSelfMark
	}
	if changes.SelfMarkCode.Set {
		code, cErr := normalizeCode(changes.SelfMarkCode.Value)
		if cErr != nil {
			return SessionView{}, cErr
		}
		next.SelfMarkCode = code
	}

	updated, err := s.store.UpdateSession(ctx, next)
	if err != nil {
		return SessionView{}, fmt.Errorf("attendance.UpdateSession: %w", err)
	}
	now := s.now().UTC()
	s.publish(ctx, SessionUpdated{SessionChange{
		ActivityID: ac.activity.ID, CourseID: ac.activity.CourseID,
		SessionID: updated.ID, ActorID: actorID, OccurredAt: now,
	}})
	records, err := s.store.ListSessionRecords(ctx, sessionID)
	if err != nil {
		return SessionView{}, fmt.Errorf("attendance.UpdateSession: %w", err)
	}
	counts := &SessionCounts{}
	for _, rec := range records {
		addStatusCount(counts, rec.Status)
	}
	v := s.sessionView(updated, true, now)
	v.Counts = counts
	return v, nil
}

// DeleteSession soft-deletes a session. Requires activity:manage.
func (s *Service) DeleteSession(ctx context.Context, actorID, sessionID uuid.UUID) error {
	sess, ac, err := s.openSession(ctx, actorID, sessionID)
	if err != nil {
		return fmt.Errorf("attendance.DeleteSession: %w", err)
	}
	if !ac.manage {
		return fmt.Errorf("attendance.DeleteSession: %w", apperr.ErrForbidden)
	}
	if err = s.store.SoftDeleteSession(ctx, sess.ID); err != nil {
		return fmt.Errorf("attendance.DeleteSession: %w", err)
	}
	s.publish(ctx, SessionDeleted{SessionChange{
		ActivityID: ac.activity.ID, CourseID: ac.activity.CourseID,
		SessionID: sess.ID, ActorID: actorID, OccurredAt: s.now().UTC(),
	}})
	return nil
}

// ---- roll-call & self-mark ----

// ListSessionRecords returns the full roll-call roster and existing records
// for a session, or the part of one group of the course. Requires
// activity:manage.
func (s *Service) ListSessionRecords(ctx context.Context, actorID, sessionID uuid.UUID, groupID *uuid.UUID) (SessionRecordsView, error) {
	sess, ac, err := s.openSession(ctx, actorID, sessionID)
	if err != nil {
		return SessionRecordsView{}, fmt.Errorf("attendance.ListSessionRecords: %w", err)
	}
	if !ac.manage {
		return SessionRecordsView{}, fmt.Errorf("attendance.ListSessionRecords: %w", apperr.ErrForbidden)
	}
	members, err := s.groupMembers(ctx, ac.activity.CourseID, groupID)
	if err != nil {
		return SessionRecordsView{}, fmt.Errorf("attendance.ListSessionRecords: %w", err)
	}
	return s.buildSessionRecordsView(ctx, sess, ac.activity.CourseID, members)
}

// groupMembers returns the members of a group of the course as a set, and nil
// when there is no group to filter by.
func (s *Service) groupMembers(ctx context.Context, courseID uuid.UUID, groupID *uuid.UUID) (map[uuid.UUID]bool, error) {
	if groupID == nil {
		return nil, nil
	}
	ids, err := s.groups.ListGroupMemberIDs(ctx, courseID, *groupID)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, apperr.Invalid("group_id", "is not a group of this course")
	}
	if err != nil {
		return nil, err
	}
	members := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		members[id] = true
	}
	return members, nil
}

// PutSessionRecords saves bulk attendance records for a session inside a
// single transaction. Requires activity:manage.
func (s *Service) PutSessionRecords(ctx context.Context, actorID, sessionID uuid.UUID, inputs []RecordInput) (SessionRecordsView, error) {
	validated, err := validateBulkRecords(inputs)
	if err != nil {
		return SessionRecordsView{}, err
	}
	sess, ac, err := s.openSession(ctx, actorID, sessionID)
	if err != nil {
		return SessionRecordsView{}, fmt.Errorf("attendance.PutSessionRecords: %w", err)
	}
	if !ac.manage {
		return SessionRecordsView{}, fmt.Errorf("attendance.PutSessionRecords: %w", apperr.ErrForbidden)
	}

	// Only active course students (or users who already have a record in this
	// session) may be marked.
	studentIDs, err := s.roster.ActiveStudents(ctx, ac.activity.CourseID)
	if err != nil {
		return SessionRecordsView{}, fmt.Errorf("attendance.PutSessionRecords: %w", err)
	}
	existingRecords, err := s.store.ListSessionRecords(ctx, sessionID)
	if err != nil {
		return SessionRecordsView{}, fmt.Errorf("attendance.PutSessionRecords: %w", err)
	}
	allowedUsers := make(map[uuid.UUID]struct{}, len(studentIDs)+len(existingRecords))
	for _, id := range studentIDs {
		allowedUsers[id] = struct{}{}
	}
	for _, rec := range existingRecords {
		allowedUsers[rec.UserID] = struct{}{}
	}
	for i, item := range validated {
		if _, ok := allowedUsers[item.UserID]; !ok {
			return SessionRecordsView{}, apperr.Invalid(fmt.Sprintf("records[%d].user_id", i), "is not an enrolled student in this course")
		}
	}

	now := s.now().UTC()
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockSession(ctx, sessionID); lockErr != nil {
			return lockErr
		}
		for _, item := range validated {
			recID, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			if _, upsertErr := q.UpsertRecord(ctx, Record{
				ID:         recID,
				SessionID:  sessionID,
				UserID:     item.UserID,
				Status:     item.Status,
				Remarks:    item.Remarks,
				MarkedBy:   actorID,
				MarkedAt:   now,
				SelfMarked: false,
			}); upsertErr != nil {
				return upsertErr
			}
		}
		return nil
	})
	if err != nil {
		return SessionRecordsView{}, fmt.Errorf("attendance.PutSessionRecords: %w", err)
	}

	s.publish(ctx, RecordsSaved{
		ActivityID: ac.activity.ID, CourseID: ac.activity.CourseID,
		SessionID: sess.ID, ActorID: actorID, Count: len(validated), OccurredAt: now,
	})
	return s.buildSessionRecordsView(ctx, sess, ac.activity.CourseID, nil)
}

// SelfMark records an actively enrolled student's own attendance during an
// active self-mark session window, verifying the optional PIN in constant time.
func (s *Service) SelfMark(ctx context.Context, userID, sessionID uuid.UUID, code string) (Record, error) {
	sess, ac, err := s.openSession(ctx, userID, sessionID)
	if err != nil {
		return Record{}, fmt.Errorf("attendance.SelfMark: %w", err)
	}
	if !ac.enrolled {
		return Record{}, fmt.Errorf("attendance.SelfMark: %w", apperr.ErrForbidden)
	}
	if !sess.AllowSelfMark {
		return Record{}, apperr.Conflict("attendance_self_mark_disabled", "self-marking is not enabled for this session")
	}
	now := s.now().UTC()
	if !isSelfMarkOpen(sess, now) {
		return Record{}, apperr.Conflict("attendance_self_mark_closed", "self-marking is only open during the session window")
	}
	if !verifySelfMarkCode(sess.SelfMarkCode, code) {
		return Record{}, apperr.Forbidden("invalid_attendance_code", "the attendance PIN is incorrect")
	}

	recID, err := uuid.NewV7()
	if err != nil {
		return Record{}, fmt.Errorf("attendance.SelfMark: %w", err)
	}
	created, inserted, err := s.store.CreateSelfMarkRecord(ctx, Record{
		ID:         recID,
		SessionID:  sess.ID,
		UserID:     userID,
		Status:     StatusPresent,
		MarkedBy:   userID,
		MarkedAt:   now,
		SelfMarked: true,
	})
	if err != nil {
		return Record{}, fmt.Errorf("attendance.SelfMark: %w", err)
	}
	if !inserted {
		return Record{}, apperr.Conflict("attendance_already_marked", "attendance for this session has already been recorded")
	}

	s.publish(ctx, SelfMarked{
		ActivityID: ac.activity.ID, CourseID: ac.activity.CourseID,
		SessionID: sess.ID, UserID: userID, OccurredAt: now,
	})
	return created, nil
}

// ---- summary & export ----

// GetSummary computes per-student attendance counts and percentages. Staff see
// all enrolled students, or the members of one group; regular participants
// see only themselves and may not filter.
func (s *Service) GetSummary(ctx context.Context, userID, activityID uuid.UUID, groupID *uuid.UUID) (Summary, error) {
	ac, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Summary{}, fmt.Errorf("attendance.GetSummary: %w", err)
	}
	if groupID != nil && !ac.manage {
		return Summary{}, fmt.Errorf("attendance.GetSummary: group filter: %w", apperr.ErrForbidden)
	}
	sessions, err := s.store.ListSessions(ctx, activityID)
	if err != nil {
		return Summary{}, fmt.Errorf("attendance.GetSummary: %w", err)
	}
	if ac.manage {
		members, groupErr := s.groupMembers(ctx, ac.activity.CourseID, groupID)
		if groupErr != nil {
			return Summary{}, fmt.Errorf("attendance.GetSummary: %w", groupErr)
		}
		records, recErr := s.store.ListActivityRecords(ctx, activityID)
		if recErr != nil {
			return Summary{}, fmt.Errorf("attendance.GetSummary: %w", recErr)
		}
		students, sumErr := s.summarizeCourse(ctx, ac.activity.CourseID, len(sessions), records, members)
		if sumErr != nil {
			return Summary{}, fmt.Errorf("attendance.GetSummary: %w", sumErr)
		}
		return Summary{
			ActivityID: activityID, TotalSessions: len(sessions), CanManage: true, Students: students,
		}, nil
	}

	records, err := s.store.ListUserActivityRecords(ctx, activityID, userID)
	if err != nil {
		return Summary{}, fmt.Errorf("attendance.GetSummary: %w", err)
	}
	people, err := s.directory.People(ctx, []uuid.UUID{userID})
	if err != nil {
		return Summary{}, fmt.Errorf("attendance.GetSummary: %w", err)
	}
	st := summarizeStudent(userID, people[userID], len(sessions), records)
	return Summary{
		ActivityID: activityID, TotalSessions: len(sessions), CanManage: false, Students: []StudentSummary{st},
	}, nil
}

// ExportCSV renders the attendance summary matrix, or the part of one group of
// the course, as UTF-8 BOM CSV with formula-safe escaping. Requires
// activity:manage.
func (s *Service) ExportCSV(ctx context.Context, actorID, activityID uuid.UUID, groupID *uuid.UUID) (CSVExport, error) {
	ac, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("attendance.ExportCSV: %w", err)
	}
	if !ac.manage {
		return CSVExport{}, fmt.Errorf("attendance.ExportCSV: %w", apperr.ErrForbidden)
	}
	members, err := s.groupMembers(ctx, ac.activity.CourseID, groupID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("attendance.ExportCSV: %w", err)
	}
	sessions, err := s.store.ListSessions(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("attendance.ExportCSV: %w", err)
	}
	records, err := s.store.ListActivityRecords(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("attendance.ExportCSV: %w", err)
	}
	students, err := s.summarizeCourse(ctx, ac.activity.CourseID, len(sessions), records, members)
	if err != nil {
		return CSVExport{}, fmt.Errorf("attendance.ExportCSV: %w", err)
	}
	content, err := csvBytes(sessions, students, records)
	if err != nil {
		return CSVExport{}, fmt.Errorf("attendance.ExportCSV: %w", err)
	}
	slug := storage.SanitizeFilename(ac.activity.Title)
	if slug == "" {
		slug = "attendance"
	}
	return CSVExport{
		Filename: fmt.Sprintf("attendance-%s.csv", slug),
		Content:  content,
	}, nil
}

// ---- helpers ----

func (s *Service) openSession(ctx context.Context, userID, sessionID uuid.UUID) (Session, accessContext, error) {
	sess, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return Session{}, accessContext{}, err
	}
	ac, err := s.read(ctx, userID, sess.ActivityID)
	if err != nil {
		return Session{}, accessContext{}, err
	}
	return sess, ac, nil
}

func (s *Service) sessionView(sess Session, manage bool, now time.Time) SessionView {
	v := SessionView{
		Session:           sess,
		RequiresCode:      sess.SelfMarkCode != nil,
		IsOpenForSelfMark: isSelfMarkOpen(sess, now),
	}
	if manage && sess.SelfMarkCode != nil {
		code := *sess.SelfMarkCode
		v.VisibleCode = &code
	}
	return v
}

// buildSessionRecordsView lists the active students and everyone with a record
// in the session, only those in members when it is not nil.
func (s *Service) buildSessionRecordsView(ctx context.Context, sess Session, courseID uuid.UUID, members map[uuid.UUID]bool) (SessionRecordsView, error) {
	studentIDs, err := s.roster.ActiveStudents(ctx, courseID)
	if err != nil {
		return SessionRecordsView{}, fmt.Errorf("attendance.buildSessionRecordsView: %w", err)
	}
	records, err := s.store.ListSessionRecords(ctx, sess.ID)
	if err != nil {
		return SessionRecordsView{}, fmt.Errorf("attendance.buildSessionRecordsView: %w", err)
	}
	if members != nil {
		studentIDs = slices.DeleteFunc(studentIDs, func(id uuid.UUID) bool { return !members[id] })
		records = slices.DeleteFunc(records, func(rec Record) bool { return !members[rec.UserID] })
	}
	byUser := make(map[uuid.UUID]Record, len(records))
	allSet := make(map[uuid.UUID]struct{}, len(studentIDs)+len(records))
	for _, id := range studentIDs {
		allSet[id] = struct{}{}
	}
	counts := &SessionCounts{}
	for _, rec := range records {
		byUser[rec.UserID] = rec
		allSet[rec.UserID] = struct{}{}
		addStatusCount(counts, rec.Status)
	}
	allIDs := make([]uuid.UUID, 0, len(allSet))
	for id := range allSet {
		allIDs = append(allIDs, id)
	}
	people, err := s.directory.People(ctx, allIDs)
	if err != nil {
		return SessionRecordsView{}, fmt.Errorf("attendance.buildSessionRecordsView: %w", err)
	}

	items := make([]RosterEntry, 0, len(allIDs))
	for _, uid := range allIDs {
		p := people[uid]
		fullName := p.FullName
		if fullName == "" {
			fullName = uid.String()
		}
		entry := RosterEntry{
			UserID:    uid,
			Username:  p.Username,
			FullName:  fullName,
			Email:     p.Email,
			AvatarURL: p.AvatarURL,
		}
		if rec, ok := byUser[uid]; ok {
			status := rec.Status
			markedBy := rec.MarkedBy
			markedAt := rec.MarkedAt
			entry.Status = &status
			entry.Remarks = rec.Remarks
			entry.MarkedBy = &markedBy
			entry.MarkedAt = &markedAt
			entry.SelfMarked = rec.SelfMarked
		}
		items = append(items, entry)
	}
	slices.SortFunc(items, func(a, b RosterEntry) int {
		if c := cmp.Compare(strings.ToLower(a.FullName), strings.ToLower(b.FullName)); c != 0 {
			return c
		}
		if c := cmp.Compare(strings.ToLower(a.Username), strings.ToLower(b.Username)); c != 0 {
			return c
		}
		return slices.Compare(a.UserID[:], b.UserID[:])
	})

	sv := s.sessionView(sess, true, s.now().UTC())
	sv.Counts = counts
	return SessionRecordsView{Session: sv, Items: items}, nil
}

// summarizeCourse summarizes the active students and everyone with a record,
// only those in members when it is not nil.
func (s *Service) summarizeCourse(ctx context.Context, courseID uuid.UUID, totalSessions int, records []Record, members map[uuid.UUID]bool) ([]StudentSummary, error) {
	studentIDs, err := s.roster.ActiveStudents(ctx, courseID)
	if err != nil {
		return nil, err
	}
	if members != nil {
		studentIDs = slices.DeleteFunc(studentIDs, func(id uuid.UUID) bool { return !members[id] })
		records = slices.DeleteFunc(slices.Clone(records), func(rec Record) bool { return !members[rec.UserID] })
	}
	recordsByUser := make(map[uuid.UUID][]Record)
	allSet := make(map[uuid.UUID]struct{}, len(studentIDs))
	for _, id := range studentIDs {
		allSet[id] = struct{}{}
	}
	for _, rec := range records {
		recordsByUser[rec.UserID] = append(recordsByUser[rec.UserID], rec)
		allSet[rec.UserID] = struct{}{}
	}
	allIDs := make([]uuid.UUID, 0, len(allSet))
	for id := range allSet {
		allIDs = append(allIDs, id)
	}
	people, err := s.directory.People(ctx, allIDs)
	if err != nil {
		return nil, err
	}

	summaries := make([]StudentSummary, 0, len(allIDs))
	for _, uid := range allIDs {
		summaries = append(summaries, summarizeStudent(uid, people[uid], totalSessions, recordsByUser[uid]))
	}
	slices.SortFunc(summaries, func(a, b StudentSummary) int {
		if c := cmp.Compare(strings.ToLower(a.FullName), strings.ToLower(b.FullName)); c != 0 {
			return c
		}
		if c := cmp.Compare(strings.ToLower(a.Username), strings.ToLower(b.Username)); c != 0 {
			return c
		}
		return slices.Compare(a.UserID[:], b.UserID[:])
	})
	return summaries, nil
}

func summarizeStudent(userID uuid.UUID, p Person, totalSessions int, records []Record) StudentSummary {
	var present, late, excused, absent int
	for _, rec := range records {
		switch rec.Status {
		case StatusPresent:
			present++
		case StatusLate:
			late++
		case StatusExcused:
			excused++
		case StatusAbsent:
			absent++
		}
	}
	taken := present + late + excused + absent
	unmarked := max(totalSessions-taken, 0)
	fullName := p.FullName
	if fullName == "" {
		fullName = userID.String()
	}
	return StudentSummary{
		UserID:         userID,
		Username:       p.Username,
		FullName:       fullName,
		Email:          p.Email,
		AvatarURL:      p.AvatarURL,
		PresentCount:   present,
		LateCount:      late,
		ExcusedCount:   excused,
		AbsentCount:    absent,
		UnmarkedCount:  unmarked,
		AttendanceRate: attendanceRate(present, late, excused, absent),
	}
}

func addStatusCount(c *SessionCounts, status string) {
	switch status {
	case StatusPresent:
		c.Present++
	case StatusLate:
		c.Late++
	case StatusExcused:
		c.Excused++
	case StatusAbsent:
		c.Absent++
	}
	c.TotalMarked++
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "attendance: publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
