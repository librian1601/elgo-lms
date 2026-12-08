package course

import (
	"time"

	"github.com/google/uuid"
)

// Names of the events published by this module.
const (
	EventCourseCreated   = "course.created"
	EventCoursePublished = "course.published"
	EventCourseArchived  = "course.archived"
	EventUserEnrolled    = "course.enrolled"
	EventUserUnenrolled  = "course.unenrolled"
)

// CourseCreated is published after a course was created.
type CourseCreated struct {
	CourseID   uuid.UUID
	CategoryID uuid.UUID
	Code       string
	Title      string
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (CourseCreated) EventName() string { return EventCourseCreated }

// StatusChange describes a course moving to another state.
type StatusChange struct {
	CourseID   uuid.UUID
	CategoryID uuid.UUID
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// CoursePublished is published after a course became published.
type CoursePublished struct{ StatusChange }

// EventName implements eventbus.Event.
func (CoursePublished) EventName() string { return EventCoursePublished }

// CourseArchived is published after a course was archived.
type CourseArchived struct{ StatusChange }

// EventName implements eventbus.Event.
func (CourseArchived) EventName() string { return EventCourseArchived }

// EnrolmentChange describes a user joining or leaving a course.
type EnrolmentChange struct {
	EnrollmentID uuid.UUID
	CourseID     uuid.UUID
	UserID       uuid.UUID
	RoleSlug     string
	EnrolMethod  string
	ActorID      uuid.UUID
	OccurredAt   time.Time
}

// UserEnrolled is published after a user was enrolled.
type UserEnrolled struct{ EnrolmentChange }

// EventName implements eventbus.Event.
func (UserEnrolled) EventName() string { return EventUserEnrolled }

// UserUnenrolled is published after an enrolment was removed.
type UserUnenrolled struct{ EnrolmentChange }

// EventName implements eventbus.Event.
func (UserUnenrolled) EventName() string { return EventUserUnenrolled }
