package gradebook

import (
	"time"

	"github.com/google/uuid"
)

// EventGradeOverridden names the event published by this module.
const EventGradeOverridden = "gradebook.grade_overridden"

// GradeOverridden is published after a teacher set, changed or removed the
// override of a grade. Scores are on the scale of MaxScore.
type GradeOverridden struct {
	CourseID  uuid.UUID
	ItemID    uuid.UUID
	ItemTitle string
	MaxScore  float64
	UserID    uuid.UUID
	// RawScore is the grade the override replaces, or nil without one.
	RawScore *float64
	// PreviousOverride is nil when the grade was not overridden before.
	PreviousOverride *float64
	// OverrideScore is nil when the override was removed.
	OverrideScore *float64
	ActorID       uuid.UUID
	OccurredAt    time.Time
}

// EventName implements eventbus.Event.
func (GradeOverridden) EventName() string { return EventGradeOverridden }
