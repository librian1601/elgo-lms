package cohort

import (
	"time"

	"github.com/google/uuid"
)

// Domain event names emitted by the cohort module after transaction commit.
const (
	EventCohortMembersAdded   = "cohort.members_added"
	EventCohortMembersRemoved = "cohort.members_removed"
	EventCohortSyncCreated    = "cohort.sync_created"
	EventCohortSyncDeleted    = "cohort.sync_deleted"
	EventCohortDeleted        = "cohort.deleted"
)

// CohortMembersAdded is published after new members commit to cohort_members.
type CohortMembersAdded struct {
	CohortID   uuid.UUID
	ActorID    uuid.UUID
	UserIDs    []uuid.UUID
	Syncs      []SyncLink
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (CohortMembersAdded) EventName() string { return EventCohortMembersAdded }

// CohortMembersRemoved is published after members are deleted from cohort_members.
type CohortMembersRemoved struct {
	CohortID   uuid.UUID
	ActorID    uuid.UUID
	UserIDs    []uuid.UUID
	Syncs      []SyncLink
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (CohortMembersRemoved) EventName() string { return EventCohortMembersRemoved }

// CohortSyncCreated is published after a course_cohort_syncs row commits.
type CohortSyncCreated struct {
	Sync       SyncLink
	ActorID    uuid.UUID
	MemberIDs  []uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (CohortSyncCreated) EventName() string { return EventCohortSyncCreated }

// CohortSyncDeleted is published after a course_cohort_syncs row is removed.
type CohortSyncDeleted struct {
	Sync       SyncLink
	ActorID    uuid.UUID
	MemberIDs  []uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (CohortSyncDeleted) EventName() string { return EventCohortSyncDeleted }

// CohortDeleted is published after a cohort is soft-deleted and its sync rows
// are removed.
type CohortDeleted struct {
	CohortID     uuid.UUID
	ActorID      uuid.UUID
	RemovedSyncs []SyncLink
	MemberIDs    []uuid.UUID
	OccurredAt   time.Time
}

// EventName implements eventbus.Event.
func (CohortDeleted) EventName() string { return EventCohortDeleted }
