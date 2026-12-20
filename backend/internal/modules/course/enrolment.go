package course

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// EnrollmentChanges is the input of UpdateEnrollment; nil fields are unchanged.
type EnrollmentChanges struct {
	RoleSlug *string
	Status   *string
}

// ListEnrollments returns one page of participants and their total number.
// groupID keeps the members of one group of the course. In separate group
// mode, callers without course:enroll_manage see only the participants who
// share a group with them.
func (s *Service) ListEnrollments(ctx context.Context, actorID, courseID uuid.UUID, groupID *uuid.UUID, limit, offset int) ([]EnrollmentDetail, int64, error) {
	course, err := s.courseFor(ctx, actorID, courseID, CapCourseEnrollManage, CapCourseEdit)
	if err != nil {
		return nil, 0, fmt.Errorf("course.ListEnrollments: %w", err)
	}
	page, err := newPage(limit, offset)
	if err != nil {
		return nil, 0, err
	}
	filter, err := s.participantFilter(ctx, actorID, course, groupID)
	if err != nil {
		return nil, 0, fmt.Errorf("course.ListEnrollments: %w", err)
	}
	enrollments, total, err := s.store.ListEnrollments(ctx, courseID, filter, page)
	if err != nil {
		return nil, 0, fmt.Errorf("course.ListEnrollments: %w", err)
	}
	details, err := s.withUsers(ctx, enrollments...)
	if err != nil {
		return nil, 0, fmt.Errorf("course.ListEnrollments: %w", err)
	}
	return details, total, nil
}

// participantFilter applies the group filter of a participant listing and the
// limits of separate group mode.
func (s *Service) participantFilter(ctx context.Context, actorID uuid.UUID, course Course, groupID *uuid.UUID) (GroupFilter, error) {
	filter := GroupFilter{GroupID: groupID}
	if groupID != nil {
		if _, err := s.store.GetGroup(ctx, course.ID, *groupID, actorID); err != nil {
			if errors.Is(err, apperr.ErrNotFound) {
				return GroupFilter{}, apperr.Invalid("group_id", "is not a group of this course")
			}
			return GroupFilter{}, err
		}
	}
	if course.GroupMode != GroupModeSeparate {
		return filter, nil
	}
	manage, err := s.authorizer.Can(ctx, actorID, CapCourseEnrollManage, rbac.ContextCourse, &course.ID)
	if err != nil || manage {
		return filter, err
	}
	mine, err := s.store.ListUserGroupIDs(ctx, course.ID, actorID)
	if err != nil {
		return GroupFilter{}, err
	}
	filter.Restrict, filter.VisibleGroupIDs = true, mine
	return filter, nil
}

// withUsers looks the participants up in one batch.
func (s *Service) withUsers(ctx context.Context, enrollments ...Enrollment) ([]EnrollmentDetail, error) {
	details := make([]EnrollmentDetail, len(enrollments))
	if len(enrollments) == 0 {
		return details, nil
	}
	ids := make([]uuid.UUID, len(enrollments))
	for i, enrollment := range enrollments {
		ids[i] = enrollment.UserID
	}
	users, err := s.directory.Participants(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, enrollment := range enrollments {
		details[i] = EnrollmentDetail{Enrollment: enrollment}
		if user, ok := users[enrollment.UserID]; ok {
			details[i].User = &user
		}
	}
	return details, nil
}

// CreateEnrollment enrols another user. It is not limited by max_students: the
// limit protects against self enrolment, not against the course staff.
func (s *Service) CreateEnrollment(ctx context.Context, actorID, courseID, userID uuid.UUID, roleSlug string) (EnrollmentDetail, error) {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEnrollManage); err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.CreateEnrollment: %w", err)
	}
	if roleSlug == "" {
		roleSlug = RoleStudent
	}
	if err := validRole(roleSlug); err != nil {
		return EnrollmentDetail{}, err
	}
	users, err := s.directory.Participants(ctx, []uuid.UUID{userID})
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.CreateEnrollment: %w", err)
	}
	user, ok := users[userID]
	if !ok || !user.IsActive {
		return EnrollmentDetail{}, apperr.Invalid("user_id", "unknown or inactive user")
	}
	enrollment, err := newEnrollment(courseID, userID, actorID, roleSlug, MethodManual)
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.CreateEnrollment: %w", err)
	}

	err = s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockCourse(ctx, courseID); lockErr != nil {
			return lockErr
		}
		enrollment, err = enrol(ctx, q, enrollment)
		return err
	})
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.CreateEnrollment: %w", err)
	}

	s.invalidate(ctx, userID)
	s.publish(ctx, UserEnrolled{s.enrolmentChange(enrollment, actorID)})
	return EnrollmentDetail{Enrollment: enrollment, User: &user}, nil
}

// SelfEnrol enrols the caller as a student of a published course that allows it.
func (s *Service) SelfEnrol(ctx context.Context, userID, courseID uuid.UUID, key string) (EnrollmentDetail, error) {
	// Reject without taking the row lock, so that guessing keys cannot stall
	// the course.
	course, err := s.store.GetCourse(ctx, courseID)
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.SelfEnrol: %w", err)
	}
	if err = checkSelfEnrol(course, key); err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.SelfEnrol: %w", err)
	}
	enrollment, err := newEnrollment(courseID, userID, userID, RoleStudent, MethodSelfEnrolKey)
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.SelfEnrol: %w", err)
	}

	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		// The lock makes counting the seats and taking one a single step.
		course, txErr := q.LockCourse(ctx, courseID)
		if txErr != nil {
			return txErr
		}
		// The settings may have changed since the first check.
		if txErr = checkSelfEnrol(course, key); txErr != nil {
			return txErr
		}
		if txErr = ensureNotEnrolled(ctx, q, courseID, userID); txErr != nil {
			return txErr
		}
		if course.MaxStudents != nil {
			taken, countErr := q.CountOccupiedSeats(ctx, courseID)
			if countErr != nil {
				return countErr
			}
			if taken >= int64(*course.MaxStudents) {
				return apperr.Conflict(CodeCourseFull, "the course has no free places left")
			}
		}
		enrollment, txErr = enrol(ctx, q, enrollment)
		return txErr
	})
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.SelfEnrol: %w", err)
	}

	s.invalidate(ctx, userID)
	s.publish(ctx, UserEnrolled{s.enrolmentChange(enrollment, userID)})
	// The enrolment is committed, so a failed lookup must not report failure.
	details, err := s.withUsers(ctx, enrollment)
	if err != nil {
		s.logger.WarnContext(ctx, "look up participant", slog.Any("error", err))
		return EnrollmentDetail{Enrollment: enrollment}, nil
	}
	return details[0], nil
}

func checkSelfEnrol(course Course, key string) error {
	if course.Status != StatusPublished || !course.Visible || !course.SelfEnrolEnabled {
		return fmt.Errorf("self enrolment is closed: %w", apperr.ErrForbidden)
	}
	// Stored keys are trimmed, so a pasted key with stray spaces still matches.
	if course.EnrollmentKey != nil && !keyMatches(*course.EnrollmentKey, strings.TrimSpace(key)) {
		return apperr.Invalid("enrollment_key", "is incorrect")
	}
	return nil
}

// keyMatches compares digests, so that the time taken reveals neither the
// content nor the length of the key.
func keyMatches(want, got string) bool {
	wantSum := sha256.Sum256([]byte(want))
	gotSum := sha256.Sum256([]byte(got))
	return subtle.ConstantTimeCompare(wantSum[:], gotSum[:]) == 1
}

// ensureNotEnrolled also keeps a suspended user from re-enrolling themselves.
func ensureNotEnrolled(ctx context.Context, q Querier, courseID, userID uuid.UUID) error {
	_, err := q.GetEnrollmentByUser(ctx, courseID, userID)
	if err == nil {
		return apperr.Conflict(CodeAlreadyEnrolled, "you already have an enrolment in this course")
	}
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	return err
}

func newEnrollment(courseID, userID, actorID uuid.UUID, roleSlug, method string) (Enrollment, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Enrollment{}, err
	}
	return Enrollment{
		ID: id, CourseID: courseID, UserID: userID, RoleSlug: roleSlug,
		Status: EnrollmentActive, EnrolMethod: method, EnrolledBy: &actorID,
	}, nil
}

// enrol stores the enrolment and grants its course role. Call it inside a
// transaction. A second enrolment of the same user is an apperr.ErrConflict.
func enrol(ctx context.Context, q Querier, enrollment Enrollment) (Enrollment, error) {
	created, err := q.CreateEnrollment(ctx, enrollment)
	if err != nil {
		return Enrollment{}, err
	}
	if err := q.GrantCourseRole(ctx, created.UserID, created.CourseID, created.RoleSlug); err != nil {
		return Enrollment{}, err
	}
	return created, nil
}

// UpdateEnrollment changes the role or status and keeps the course role in step.
func (s *Service) UpdateEnrollment(ctx context.Context, actorID, courseID, enrollmentID uuid.UUID, changes EnrollmentChanges) (EnrollmentDetail, error) {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEnrollManage); err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.UpdateEnrollment: %w", err)
	}
	if changes.RoleSlug != nil {
		if err := validRole(*changes.RoleSlug); err != nil {
			return EnrollmentDetail{}, err
		}
	}
	if changes.Status != nil {
		if err := validEnrollmentStatus(*changes.Status); err != nil {
			return EnrollmentDetail{}, err
		}
	}

	var updated Enrollment
	err := s.store.InTx(ctx, func(q Querier) error {
		if _, err := q.LockCourse(ctx, courseID); err != nil {
			return err
		}
		enrollment, err := q.GetEnrollment(ctx, courseID, enrollmentID)
		if err != nil {
			return err
		}
		before := enrollment.grantedRole()
		apply(&enrollment.RoleSlug, changes.RoleSlug)
		apply(&enrollment.Status, changes.Status)
		if updated, err = q.UpdateEnrollment(ctx, enrollment); err != nil {
			return err
		}
		after := updated.grantedRole()
		if before == after {
			return nil
		}
		if before != "" {
			if err := q.RevokeCourseRole(ctx, updated.UserID, courseID, before); err != nil {
				return err
			}
		}
		if after != "" {
			return q.GrantCourseRole(ctx, updated.UserID, courseID, after)
		}
		return nil
	})
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.UpdateEnrollment: %w", err)
	}

	s.invalidate(ctx, updated.UserID)
	details, err := s.withUsers(ctx, updated)
	if err != nil {
		s.logger.WarnContext(ctx, "look up participant", slog.Any("error", err))
		return EnrollmentDetail{Enrollment: updated}, nil
	}
	return details[0], nil
}

// DeleteEnrollment unenrols a user and takes the course role away.
func (s *Service) DeleteEnrollment(ctx context.Context, actorID, courseID, enrollmentID uuid.UUID) error {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEnrollManage); err != nil {
		return fmt.Errorf("course.DeleteEnrollment: %w", err)
	}
	var removed Enrollment
	err := s.store.InTx(ctx, func(q Querier) error {
		if _, err := q.LockCourse(ctx, courseID); err != nil {
			return err
		}
		enrollment, err := q.GetEnrollment(ctx, courseID, enrollmentID)
		if err != nil {
			return err
		}
		removed = enrollment
		if err := q.DeleteEnrollment(ctx, courseID, enrollmentID); err != nil {
			return err
		}
		// No membership may outlive the enrolment.
		if err := q.RemoveUserFromGroups(ctx, courseID, enrollment.UserID); err != nil {
			return err
		}
		if role := enrollment.grantedRole(); role != "" {
			return q.RevokeCourseRole(ctx, enrollment.UserID, courseID, role)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("course.DeleteEnrollment: %w", err)
	}

	s.invalidate(ctx, removed.UserID)
	s.publish(ctx, UserUnenrolled{s.enrolmentChange(removed, actorID)})
	return nil
}

const (
	minCandidateQueryLen = 2
	maxCandidatePageSize = 20
)

// SearchEnrollmentCandidates searches active, non-suspended accounts who are
// not yet enrolled in courseID. Requires course:enroll_manage on the course
// (does not require global user:read).
func (s *Service) SearchEnrollmentCandidates(ctx context.Context, actorID, courseID uuid.UUID,
	query string, limit, offset int,
) ([]Participant, int64, error) {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEnrollManage); err != nil {
		return nil, 0, fmt.Errorf("course.SearchEnrollmentCandidates: %w", err)
	}
	query = strings.TrimSpace(query)
	length := utf8.RuneCountInString(query)
	if !validText(query) || length < minCandidateQueryLen || length > maxSearchLen {
		return nil, 0, apperr.Invalid("q", fmt.Sprintf("must be between %d and %d characters", minCandidateQueryLen, maxSearchLen))
	}
	if limit < 1 || limit > maxCandidatePageSize {
		return nil, 0, apperr.Invalid("limit", fmt.Sprintf("must be between 1 and %d", maxCandidatePageSize))
	}
	if offset < 0 || offset > math.MaxInt32 {
		return nil, 0, apperr.Invalid("offset", "is out of range")
	}

	enrolledIDs, err := s.store.ListEnrolledUserIDs(ctx, courseID)
	if err != nil {
		return nil, 0, fmt.Errorf("course.SearchEnrollmentCandidates: %w", err)
	}
	candidates, total, err := s.directory.SearchCandidates(ctx, query, enrolledIDs, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("course.SearchEnrollmentCandidates: %w", err)
	}
	return candidates, total, nil
}

// CategoryExists reports whether an active (non-deleted) category exists.
func (s *Service) CategoryExists(ctx context.Context, categoryID uuid.UUID) (bool, error) {
	_, err := s.store.GetCategory(ctx, categoryID)
	if errors.Is(err, apperr.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("course.CategoryExists: %w", err)
	}
	return true, nil
}

// ListCategorySubtrees returns ids and every active descendant category below them.
func (s *Service) ListCategorySubtrees(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	subtrees, err := s.store.ListCategorySubtrees(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("course.ListCategorySubtrees: %w", err)
	}
	return subtrees, nil
}

// CourseCategoryChain returns the course's category ID followed by its active
// ancestor category IDs (nearest first). Returns apperr.ErrNotFound if the
// course does not exist or is soft-deleted.
func (s *Service) CourseCategoryChain(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	categoryID, err := s.store.GetCourseCategoryID(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("course.CourseCategoryChain: %w", err)
	}
	ancestors, err := s.store.ListCategoryAncestors(ctx, categoryID)
	if err != nil {
		return nil, fmt.Errorf("course.CourseCategoryChain: %w", err)
	}
	chain := make([]uuid.UUID, 0, 1+len(ancestors))
	chain = append(chain, categoryID)
	chain = append(chain, ancestors...)
	return chain, nil
}

// SyncEnrolUsers idempotently enrols active users into courseID via
// cohort_sync. Already-enrolled users (manual, self-enrol, or another sync)
// and suspended/deleted users are left untouched.
func (s *Service) SyncEnrolUsers(ctx context.Context, courseID, syncID uuid.UUID, roleSlug string,
	actorID uuid.UUID, userIDs []uuid.UUID,
) error {
	if err := validRole(roleSlug); err != nil {
		return fmt.Errorf("course.SyncEnrolUsers: %w", err)
	}
	if len(userIDs) == 0 {
		return nil
	}
	users, err := s.directory.Participants(ctx, userIDs)
	if err != nil {
		return fmt.Errorf("course.SyncEnrolUsers: %w", err)
	}
	activeIDs := make([]uuid.UUID, 0, len(userIDs))
	seen := make(map[uuid.UUID]struct{}, len(userIDs))
	for _, uid := range userIDs {
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		if u, ok := users[uid]; ok && u.IsActive {
			activeIDs = append(activeIDs, uid)
		}
	}
	if len(activeIDs) == 0 {
		return nil
	}

	var enrolledBy *uuid.UUID
	if actorID != uuid.Nil {
		id := actorID
		enrolledBy = &id
	}
	var created []Enrollment
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockCourse(ctx, courseID); lockErr != nil {
			if errors.Is(lockErr, apperr.ErrNotFound) {
				return nil
			}
			return lockErr
		}
		existingIDs, listErr := q.ListEnrolledUserIDs(ctx, courseID)
		if listErr != nil {
			return listErr
		}
		existing := make(map[uuid.UUID]struct{}, len(existingIDs))
		for _, id := range existingIDs {
			existing[id] = struct{}{}
		}
		for _, uid := range activeIDs {
			if _, ok := existing[uid]; ok {
				continue
			}
			enrolID, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			sid := syncID
			item, enrolErr := enrol(ctx, q, Enrollment{
				ID: enrolID, CourseID: courseID, UserID: uid,
				RoleSlug: roleSlug, Status: EnrollmentActive,
				EnrolMethod: MethodCohortSync, CohortSyncID: &sid,
				EnrolledBy: enrolledBy,
			})
			if enrolErr != nil {
				return enrolErr
			}
			existing[uid] = struct{}{}
			created = append(created, item)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("course.SyncEnrolUsers: %w", err)
	}

	for _, item := range created {
		s.invalidate(ctx, item.UserID)
		s.publish(ctx, UserEnrolled{s.enrolmentChange(item, actorID)})
	}
	return nil
}

// SyncUnenrolUsers removes enrolments created by cohort_sync syncID (or
// reassigns them to an alternative sync when reassignments specifies one).
// Manual and self-enrol enrolments are never touched. Pass userIDs == nil to
// target every enrolment belonging to syncID.
func (s *Service) SyncUnenrolUsers(ctx context.Context, courseID, syncID, actorID uuid.UUID,
	userIDs []uuid.UUID, reassignments map[uuid.UUID]CohortSyncReassignment,
) error {
	if userIDs != nil && len(userIDs) == 0 {
		return nil
	}
	for _, alt := range reassignments {
		if err := validRole(alt.RoleSlug); err != nil {
			return fmt.Errorf("course.SyncUnenrolUsers: %w", err)
		}
	}

	var removed []Enrollment
	var invalidated []uuid.UUID
	err := s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockCourse(ctx, courseID); lockErr != nil {
			if errors.Is(lockErr, apperr.ErrNotFound) {
				return nil
			}
			return lockErr
		}
		var targets []Enrollment
		var listErr error
		if userIDs == nil {
			targets, listErr = q.ListEnrollmentsByCohortSync(ctx, courseID, syncID)
		} else {
			targets, listErr = q.ListEnrollmentsByCohortSyncAndUsers(ctx, courseID, syncID, userIDs)
		}
		if listErr != nil {
			return listErr
		}

		for _, e := range targets {
			if alt, ok := reassignments[e.UserID]; ok {
				before := e.grantedRole()
				updated, updateErr := q.ReassignCohortSyncEnrollment(ctx, courseID, e.ID, alt.NewSyncID, alt.RoleSlug)
				if updateErr != nil {
					return updateErr
				}
				after := updated.grantedRole()
				if before != after {
					if before != "" {
						if revokeErr := q.RevokeCourseRole(ctx, e.UserID, courseID, before); revokeErr != nil {
							return revokeErr
						}
					}
					if after != "" {
						if grantErr := q.GrantCourseRole(ctx, e.UserID, courseID, after); grantErr != nil {
							return grantErr
						}
					}
					invalidated = append(invalidated, e.UserID)
				}
				continue
			}

			if delErr := q.DeleteEnrollment(ctx, courseID, e.ID); delErr != nil {
				return delErr
			}
			if leaveErr := q.RemoveUserFromGroups(ctx, courseID, e.UserID); leaveErr != nil {
				return leaveErr
			}
			if role := e.grantedRole(); role != "" {
				if revokeErr := q.RevokeCourseRole(ctx, e.UserID, courseID, role); revokeErr != nil {
					return revokeErr
				}
			}
			removed = append(removed, e)
			invalidated = append(invalidated, e.UserID)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("course.SyncUnenrolUsers: %w", err)
	}

	for _, uid := range invalidated {
		s.invalidate(ctx, uid)
	}
	for _, item := range removed {
		s.publish(ctx, UserUnenrolled{s.enrolmentChange(item, actorID)})
	}
	return nil
}

func (s *Service) enrolmentChange(e Enrollment, actorID uuid.UUID) EnrolmentChange {
	return EnrolmentChange{
		EnrollmentID: e.ID, CourseID: e.CourseID, UserID: e.UserID, RoleSlug: e.RoleSlug,
		EnrolMethod: e.EnrolMethod, ActorID: actorID, OccurredAt: s.now().UTC(),
	}
}
