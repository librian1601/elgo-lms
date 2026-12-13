package cohort

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

// Bus is the subscription surface of *eventbus.Bus.
type Bus interface {
	Subscribe(name string, handler eventbus.Handler) (unsubscribe func())
}

// Subscribe registers cohort's post-commit sync handlers on bus so membership
// and cohort-sync mutations reconcile course enrolments solely through the
// Courses Go interface (never by touching enrollments SQL directly).
func (s *Service) Subscribe(bus Bus) (unsubscribe func()) {
	unsubscribers := []func(){
		bus.Subscribe(EventCohortMembersAdded, s.onMembersAdded),
		bus.Subscribe(EventCohortMembersRemoved, s.onMembersRemoved),
		bus.Subscribe(EventCohortSyncCreated, s.onSyncCreated),
		bus.Subscribe(EventCohortSyncDeleted, s.onSyncDeleted),
		bus.Subscribe(EventCohortDeleted, s.onCohortDeleted),
	}
	return func() {
		for _, remove := range unsubscribers {
			remove()
		}
	}
}

func unexpectedEvent(event eventbus.Event) error {
	return fmt.Errorf("cohort: unexpected payload %T for %s", event, event.EventName())
}

func (s *Service) enqueueCohortSync(ctx context.Context, actorID uuid.UUID, payload cohortSyncJobPayload) error {
	var createdBy *uuid.UUID
	if actorID != uuid.Nil {
		id := actorID
		createdBy = &id
	}
	_, err := s.syncEnqueuer.EnqueueAfterCommit(ctx, worker.EnqueueOptions{
		JobType:   worker.JobTypeCohortSync,
		Payload:   payload,
		CreatedBy: createdBy,
	})
	return err
}

func (s *Service) onMembersAdded(ctx context.Context, event eventbus.Event) error {
	added, ok := event.(CohortMembersAdded)
	if !ok {
		return unexpectedEvent(event)
	}
	totalWork := len(added.UserIDs) * len(added.Syncs)
	if s.shouldAsyncSync(totalWork) {
		for _, link := range added.Syncs {
			if err := s.enqueueCohortSync(ctx, added.ActorID, cohortSyncJobPayload{
				Action:   "enrol",
				CourseID: link.CourseID,
				SyncID:   link.ID,
				RoleSlug: link.RoleSlug,
				ActorID:  added.ActorID,
				UserIDs:  added.UserIDs,
			}); err != nil {
				return fmt.Errorf("cohort.onMembersAdded: enqueue course %s: %w", link.CourseID, err)
			}
		}
		return nil
	}
	for _, link := range added.Syncs {
		if err := s.courses.SyncEnrolUsers(ctx, link.CourseID, link.ID, link.RoleSlug, added.ActorID, added.UserIDs); err != nil {
			return fmt.Errorf("cohort.onMembersAdded: course %s: %w", link.CourseID, err)
		}
	}
	return nil
}

func (s *Service) onMembersRemoved(ctx context.Context, event eventbus.Event) error {
	removed, ok := event.(CohortMembersRemoved)
	if !ok {
		return unexpectedEvent(event)
	}
	totalWork := len(removed.UserIDs) * len(removed.Syncs)
	if s.shouldAsyncSync(totalWork) {
		for _, link := range removed.Syncs {
			if err := s.enqueueCohortSync(ctx, removed.ActorID, cohortSyncJobPayload{
				Action:   "unenrol",
				CourseID: link.CourseID,
				SyncID:   link.ID,
				ActorID:  removed.ActorID,
				UserIDs:  removed.UserIDs,
			}); err != nil {
				return fmt.Errorf("cohort.onMembersRemoved: enqueue course %s: %w", link.CourseID, err)
			}
		}
		return nil
	}
	for _, link := range removed.Syncs {
		reassignments, err := s.alternativeReassignments(ctx, link.CourseID, link.ID, removed.UserIDs)
		if err != nil {
			return fmt.Errorf("cohort.onMembersRemoved: course %s: %w", link.CourseID, err)
		}
		if err := s.courses.SyncUnenrolUsers(ctx, link.CourseID, link.ID, removed.ActorID, removed.UserIDs, reassignments); err != nil {
			return fmt.Errorf("cohort.onMembersRemoved: course %s: %w", link.CourseID, err)
		}
	}
	return nil
}

func (s *Service) onSyncCreated(ctx context.Context, event eventbus.Event) error {
	created, ok := event.(CohortSyncCreated)
	if !ok {
		return unexpectedEvent(event)
	}
	if s.shouldAsyncSync(len(created.MemberIDs)) {
		if err := s.enqueueCohortSync(ctx, created.ActorID, cohortSyncJobPayload{
			Action:   "enrol",
			CourseID: created.Sync.CourseID,
			SyncID:   created.Sync.ID,
			RoleSlug: created.Sync.RoleSlug,
			ActorID:  created.ActorID,
			UserIDs:  created.MemberIDs,
		}); err != nil {
			return fmt.Errorf("cohort.onSyncCreated: enqueue course %s: %w", created.Sync.CourseID, err)
		}
		return nil
	}
	if err := s.courses.SyncEnrolUsers(ctx, created.Sync.CourseID, created.Sync.ID, created.Sync.RoleSlug, created.ActorID, created.MemberIDs); err != nil {
		return fmt.Errorf("cohort.onSyncCreated: course %s: %w", created.Sync.CourseID, err)
	}
	return nil
}

func (s *Service) onSyncDeleted(ctx context.Context, event eventbus.Event) error {
	deleted, ok := event.(CohortSyncDeleted)
	if !ok {
		return unexpectedEvent(event)
	}
	if s.shouldAsyncSync(len(deleted.MemberIDs)) {
		if err := s.enqueueCohortSync(ctx, deleted.ActorID, cohortSyncJobPayload{
			Action:    "unenrol",
			CourseID:  deleted.Sync.CourseID,
			SyncID:    deleted.Sync.ID,
			ActorID:   deleted.ActorID,
			MemberIDs: deleted.MemberIDs,
		}); err != nil {
			return fmt.Errorf("cohort.onSyncDeleted: enqueue course %s: %w", deleted.Sync.CourseID, err)
		}
		return nil
	}
	reassignments, err := s.alternativeReassignments(ctx, deleted.Sync.CourseID, deleted.Sync.ID, deleted.MemberIDs)
	if err != nil {
		return fmt.Errorf("cohort.onSyncDeleted: course %s: %w", deleted.Sync.CourseID, err)
	}
	if err := s.courses.SyncUnenrolUsers(ctx, deleted.Sync.CourseID, deleted.Sync.ID, deleted.ActorID, nil, reassignments); err != nil {
		return fmt.Errorf("cohort.onSyncDeleted: course %s: %w", deleted.Sync.CourseID, err)
	}
	return nil
}

func (s *Service) onCohortDeleted(ctx context.Context, event eventbus.Event) error {
	deleted, ok := event.(CohortDeleted)
	if !ok {
		return unexpectedEvent(event)
	}
	totalWork := len(deleted.MemberIDs) * len(deleted.RemovedSyncs)
	if s.shouldAsyncSync(totalWork) {
		for _, link := range deleted.RemovedSyncs {
			if err := s.enqueueCohortSync(ctx, deleted.ActorID, cohortSyncJobPayload{
				Action:    "unenrol",
				CourseID:  link.CourseID,
				SyncID:    link.ID,
				ActorID:   deleted.ActorID,
				MemberIDs: deleted.MemberIDs,
			}); err != nil {
				return fmt.Errorf("cohort.onCohortDeleted: enqueue course %s: %w", link.CourseID, err)
			}
		}
		return nil
	}
	for _, link := range deleted.RemovedSyncs {
		reassignments, err := s.alternativeReassignments(ctx, link.CourseID, link.ID, deleted.MemberIDs)
		if err != nil {
			return fmt.Errorf("cohort.onCohortDeleted: course %s: %w", link.CourseID, err)
		}
		if err := s.courses.SyncUnenrolUsers(ctx, link.CourseID, link.ID, deleted.ActorID, nil, reassignments); err != nil {
			return fmt.Errorf("cohort.onCohortDeleted: course %s: %w", link.CourseID, err)
		}
	}
	return nil
}

func (s *Service) alternativeReassignments(ctx context.Context, courseID, excludeSyncID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]Reassignment, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	alts, err := s.store.ListAlternativeCourseSyncs(ctx, courseID, excludeSyncID, userIDs)
	if err != nil {
		return nil, err
	}
	if len(alts) == 0 {
		return nil, nil
	}
	out := make(map[uuid.UUID]Reassignment, len(alts))
	for _, alt := range alts {
		out[alt.UserID] = Reassignment{NewSyncID: alt.SyncID, RoleSlug: alt.RoleSlug}
	}
	return out, nil
}
