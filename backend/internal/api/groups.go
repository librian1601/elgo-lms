package api

// CourseGroups gives the forum, gradebook, attendance, assignment and quiz modules
// what they need to know about course groups, so that none of them reads the
// tables of the course module.

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/attendance"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// GroupReader is the part of the course repository CourseGroups reads.
type GroupReader interface {
	CourseGetter
	ListUserGroupIDs(ctx context.Context, courseID, userID uuid.UUID) ([]uuid.UUID, error)
	ListGroupMemberIDs(ctx context.Context, courseID, groupID uuid.UUID) ([]uuid.UUID, error)
	GetGroup(ctx context.Context, courseID, groupID, viewerID uuid.UUID) (course.Group, error)
}

// CourseGroups adapts course groups to the Groups interfaces of other modules.
type CourseGroups struct {
	groups GroupReader
}

var (
	_ forum.Groups      = CourseGroups{}
	_ gradebook.Groups  = CourseGroups{}
	_ attendance.Groups = CourseGroups{}
	_ assignment.Groups = CourseGroups{}
	_ quiz.Groups       = CourseGroups{}
)

// NewCourseGroups creates a CourseGroups.
func NewCourseGroups(groups GroupReader) CourseGroups {
	return CourseGroups{groups: groups}
}

// GroupMode implements forum.Groups.
func (g CourseGroups) GroupMode(ctx context.Context, courseID uuid.UUID) (string, error) {
	found, err := g.groups.GetCourse(ctx, courseID)
	if err != nil {
		return "", fmt.Errorf("api.GroupMode: %w", err)
	}
	return found.GroupMode, nil
}

// ListUserGroupIDs implements forum.Groups.
func (g CourseGroups) ListUserGroupIDs(ctx context.Context, courseID, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := g.groups.ListUserGroupIDs(ctx, courseID, userID)
	if err != nil {
		return nil, fmt.Errorf("api.ListUserGroupIDs: %w", err)
	}
	return ids, nil
}

// GroupExists implements forum.Groups.
func (g CourseGroups) GroupExists(ctx context.Context, courseID, groupID uuid.UUID) (bool, error) {
	_, err := g.groups.GetGroup(ctx, courseID, groupID, uuid.Nil)
	if errors.Is(err, apperr.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("api.GroupExists: %w", err)
	}
	return true, nil
}

// ListGroupMemberIDs implements gradebook.Groups, attendance.Groups and
// assignment.Groups. It is apperr.ErrNotFound when the group is not a live
// group of the course.
func (g CourseGroups) ListGroupMemberIDs(ctx context.Context, courseID, groupID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := g.groups.ListGroupMemberIDs(ctx, courseID, groupID)
	if err != nil {
		return nil, fmt.Errorf("api.ListGroupMemberIDs: %w", err)
	}
	return ids, nil
}
