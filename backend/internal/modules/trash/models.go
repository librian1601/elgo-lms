// Package trash is the recycle bin: the courses, sections, activities,
// categories and accounts administrators deleted, which they can bring back or
// purge for good, and the retention after which the background worker purges
// them on its own.
//
// The deleted rows belong to the modules that own their tables, and this
// module reads none of them. Through the interfaces of service.go, which
// internal/api adapts, those modules list their deleted rows, restore them, and
// purge them inside a transaction this module opens, so that a purge and the
// stored files it collects first are one unit. The files are deleted once that
// transaction commits. The only table of the module is trash_settings.
package trash

import (
	"time"

	"github.com/google/uuid"
)

// EntityType names one kind of deleted entity.
type EntityType string

// The entity types of the recycle bin.
const (
	TypeCourse   EntityType = "course"
	TypeSection  EntityType = "section"
	TypeActivity EntityType = "activity"
	TypeCategory EntityType = "category"
	TypeUser     EntityType = "user"
)

// PurgeOrder lists the types children first: an activity before its section, a
// section before its course, a course before its category, and accounts last,
// once the courses and activities that name them as their authors are gone.
var PurgeOrder = []EntityType{TypeActivity, TypeSection, TypeCourse, TypeCategory, TypeUser}

// displayOrder is the order of the types in counts and in a merged listing of
// equal deletion times.
var displayOrder = []EntityType{TypeCourse, TypeSection, TypeActivity, TypeCategory, TypeUser}

// ParseType accepts the name of one entity type.
func ParseType(name string) (EntityType, bool) {
	for _, t := range displayOrder {
		if string(t) == name {
			return t, true
		}
	}
	return "", false
}

// CapSystemManage is required by every operation of the recycle bin.
const CapSystemManage = "system:manage"

// Codes of the conflicts the recycle bin reports. The modules that own the
// rows return them as apperr.ConflictError.
const (
	CodeParentDeleted    = "parent_deleted"
	CodeCodeConflict     = "code_conflict"
	CodeSlugConflict     = "slug_conflict"
	CodeEmailConflict    = "email_conflict"
	CodeUsernameConflict = "username_conflict"
	CodeEntityInUse      = "entity_in_use"
	// CodePurgeFailed reports an unexpected error in an EmptyResult.
	CodePurgeFailed = "purge_failed"
)

// Limits of the requests.
const (
	MaxRetentionDays = 3650
	MaxSearchLength  = 200
	DefaultPageSize  = 20
	MaxPageSize      = 100
	MaxPageOffset    = 10_000
	// MaxReportedFailures bounds EmptyResult.Failures.
	MaxReportedFailures = 50
)

// Entry is what the module that owns a deleted entity tells of it.
type Entry struct {
	ID          uuid.UUID
	Title       string
	Subtitle    string
	ParentLabel string
	DeletedAt   time.Time
	// RestoreBlocker is the code of the conflict a restore would meet now, or "".
	RestoreBlocker string
	// PurgeBlocker is CodeEntityInUse while other rows still need the entity, or "".
	PurgeBlocker string
}

// Item is one row of the recycle bin.
type Item struct {
	Entry
	Type EntityType
	// EstimatedBytes is the recorded size of the stored files a purge of the
	// item deletes.
	EstimatedBytes int64
}

// Query selects a page of the recycle bin. An empty Type lists every type.
type Query struct {
	Type   EntityType
	Search string
	Limit  int
	Offset int
}

// List is one page of the recycle bin, the number of matching items of each
// type, and the recorded size of the distinct stored files that purging the
// whole bin deletes.
type List struct {
	Items            []Item
	Total            int64
	Limit            int
	Offset           int
	Counts           map[EntityType]int64
	ReclaimableBytes int64
}

// Settings is the retention of the recycle bin. RetentionDays 0 never purges on
// its own.
type Settings struct {
	RetentionDays int
	UpdatedBy     *uuid.UUID
	UpdatedAt     *time.Time
}

// EmptyRequest selects what to purge: every type when Type is empty, and only
// what was deleted more than OlderThanDays days ago when that is above 0.
type EmptyRequest struct {
	Type          EntityType
	OlderThanDays int
}

// Failure is an item a purge of the recycle bin skipped, and why.
type Failure struct {
	Type    EntityType
	ID      uuid.UUID
	Title   string
	Code    string
	Message string
}

// EmptyResult reports a purge of many items. Failures holds the first
// MaxReportedFailures of the Skipped ones.
type EmptyResult struct {
	Purged     int
	Skipped    int
	FreedBytes int64
	Failures   []Failure
}

// PurgeResult reports the purge of one item.
type PurgeResult struct {
	Type         EntityType
	ID           uuid.UUID
	FreedBytes   int64
	DeletedFiles int
}

// Scope names what a purge removes, so that the stored files that go with it
// are found: the courses, sections and activities purged with everything in
// them, and the accounts purged with their submissions.
type Scope struct {
	CourseIDs   []uuid.UUID
	SectionIDs  []uuid.UUID
	ActivityIDs []uuid.UUID
	UserIDs     []uuid.UUID
}

func (s Scope) empty() bool {
	return len(s.CourseIDs) == 0 && len(s.SectionIDs) == 0 && len(s.ActivityIDs) == 0 && len(s.UserIDs) == 0
}

// add puts one entity in the scope.
func (s *Scope) add(t EntityType, id uuid.UUID) {
	switch t {
	case TypeCourse:
		s.CourseIDs = append(s.CourseIDs, id)
	case TypeSection:
		s.SectionIDs = append(s.SectionIDs, id)
	case TypeActivity:
		s.ActivityIDs = append(s.ActivityIDs, id)
	case TypeUser:
		s.UserIDs = append(s.UserIDs, id)
	case TypeCategory:
		// A category holds no files: it cannot be purged before its courses.
	}
}

// ScopedActivity is an activity, deleted or not, inside a scope.
type ScopedActivity struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	SectionID uuid.UUID
}

// StoredFile is a stored object and what it belongs to; owners a module does
// not know are uuid.Nil. Size is 0 when the database records none.
type StoredFile struct {
	Key        string
	Size       int64
	CourseID   uuid.UUID
	SectionID  uuid.UUID
	ActivityID uuid.UUID
	UserID     uuid.UUID
}

// ownedBy reports whether purging the entity removes the file.
func (f StoredFile) ownedBy(t EntityType, id uuid.UUID) bool {
	switch t {
	case TypeCourse:
		return f.CourseID == id
	case TypeSection:
		return f.SectionID == id
	case TypeActivity:
		return f.ActivityID == id
	case TypeUser:
		return f.UserID == id
	default:
		return false
	}
}
