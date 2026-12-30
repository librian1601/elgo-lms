package activity

import (
	"bytes"
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// MoveActivity puts an activity at targetPosition of a section of its course,
// which may be the one it is in. Positions past the end put it last. The
// sections involved are renumbered from 0 without gaps in the same transaction.
// Moving an activity to where it already is changes nothing.
func (s *Service) MoveActivity(ctx context.Context, actorID, activityID, targetSectionID uuid.UUID, targetPosition int) (Item, error) {
	if targetPosition < 0 {
		return Item{}, apperr.Invalid("target_position", "must not be negative")
	}
	if err := s.authorizeMove(ctx, actorID, activityID, targetSectionID); err != nil {
		return Item{}, fmt.Errorf("activity.MoveActivity: %w", err)
	}

	var moved Activity
	changed := false
	err := s.store.InTx(ctx, func(q Querier) error {
		current, err := lockPlaced(ctx, q, activityID, targetSectionID)
		if err != nil {
			return err
		}
		if current.SectionID != targetSectionID {
			// The section was checked before the transaction began and may
			// have been deleted since.
			if err = q.LockLiveSection(ctx, current.CourseID, targetSectionID); err != nil {
				return err
			}
		}
		if current, err = q.LockActivity(ctx, activityID); err != nil {
			return err
		}
		if current.SectionID == targetSectionID {
			changed, err = moveWithinSection(ctx, q, current, targetPosition)
		} else {
			changed, err = true, moveAcrossSections(ctx, q, current, targetSectionID, targetPosition)
		}
		if err != nil {
			return err
		}
		moved, err = q.GetActivity(ctx, activityID)
		return err
	})
	if err != nil {
		return Item{}, fmt.Errorf("activity.MoveActivity: %w", err)
	}
	if changed {
		s.publish(ctx, ActivityUpdated{s.change(moved, actorID)})
	}
	detail, err := content(ctx, s.store, moved)
	if err != nil {
		return Item{}, fmt.Errorf("activity.MoveActivity: %w", err)
	}
	return Item{Activity: moved, Resource: detail.Resource, TextMedia: detail.TextMedia}, nil
}

// authorizeMove checks that the user may arrange the activity, with
// activity:manage on it or course:edit on its course, and that the target is a
// section of the same live course. The permission comes first, so that nobody
// else learns which sections exist.
func (s *Service) authorizeMove(ctx context.Context, actorID, activityID, targetSectionID uuid.UUID) error {
	activity, _, err := s.find(ctx, activityID)
	if err != nil {
		return err
	}
	allowed, err := s.authorizer.Can(ctx, actorID, CapActivityManage, rbac.ContextActivity, &activity.ID)
	if err != nil {
		return err
	}
	if !allowed {
		if allowed, err = s.authorizer.Can(ctx, actorID, CapCourseEdit, rbac.ContextCourse, &activity.CourseID); err != nil {
			return err
		}
	}
	if !allowed {
		return fmt.Errorf("missing %s or %s: %w", CapActivityManage, CapCourseEdit, apperr.ErrForbidden)
	}
	_, err = s.section(ctx, activity.CourseID, targetSectionID)
	return err
}

// lockPlaced locks the ordering of the section an activity is in, and of the
// other sections given, and returns the activity. Its section cannot change
// until commit; what else it holds can, unless the row is locked as well.
//
// Two rules keep concurrent moves from deadlocking. The sections are locked in
// ascending order of their id, so that a move from A to B and one from B to A
// queue up on the same section. And the placement lock comes before them: it is
// what keeps the section read here from changing until it is locked, which
// would otherwise call for another section lock, out of order.
func lockPlaced(ctx context.Context, q Querier, activityID uuid.UUID, others ...uuid.UUID) (Activity, error) {
	if err := q.LockPlacement(ctx, activityID); err != nil {
		return Activity{}, err
	}
	activity, err := q.GetActivity(ctx, activityID)
	if err != nil {
		return Activity{}, err
	}
	sections := append([]uuid.UUID{activity.SectionID}, others...)
	slices.SortFunc(sections, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	for _, sectionID := range slices.Compact(sections) {
		if err = q.LockSection(ctx, sectionID); err != nil {
			return Activity{}, err
		}
	}
	return activity, nil
}

// moveWithinSection reports whether the order changed.
func moveWithinSection(ctx context.Context, q Querier, activity Activity, position int) (bool, error) {
	siblings, err := q.ListSectionActivities(ctx, activity.SectionID)
	if err != nil {
		return false, err
	}
	before := activityIDs(siblings)
	after := insertAt(without(before, activity.ID), activity.ID, position)
	if slices.Equal(before, after) {
		return false, nil
	}
	return true, q.ReorderActivities(ctx, activity.SectionID, after)
}

func moveAcrossSections(ctx context.Context, q Querier, activity Activity, targetSectionID uuid.UUID, position int) error {
	source, err := q.ListSectionActivities(ctx, activity.SectionID)
	if err != nil {
		return err
	}
	target, err := q.ListSectionActivities(ctx, targetSectionID)
	if err != nil {
		return err
	}
	// Last for a moment; the renumbering below gives it its position.
	if err = q.PlaceActivity(ctx, activity.ID, targetSectionID, int32(len(target))); err != nil { // #nosec G115 -- the size of one section
		return err
	}
	if remaining := without(activityIDs(source), activity.ID); len(remaining) > 0 {
		if err = q.ReorderActivities(ctx, activity.SectionID, remaining); err != nil {
			return err
		}
	}
	return q.ReorderActivities(ctx, targetSectionID, insertAt(activityIDs(target), activity.ID, position))
}

func activityIDs(activities []Activity) []uuid.UUID {
	ids := make([]uuid.UUID, len(activities))
	for i, activity := range activities {
		ids[i] = activity.ID
	}
	return ids
}

func without(ids []uuid.UUID, removed uuid.UUID) []uuid.UUID {
	return slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return id == removed })
}

// insertAt puts id at position, or last if that is past the end.
func insertAt(ids []uuid.UUID, id uuid.UUID, position int) []uuid.UUID {
	return slices.Insert(ids, min(position, len(ids)), id)
}
