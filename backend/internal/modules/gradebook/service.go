package gradebook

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
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Querier is the persistence the service needs.
type Querier interface {
	ListCategories(ctx context.Context, courseID uuid.UUID) ([]Category, error)
	GetCategory(ctx context.Context, id uuid.UUID) (Category, error)
	CreateCategory(ctx context.Context, category Category) (Category, error)
	UpdateCategory(ctx context.Context, category Category) (Category, error)
	// DeleteCategory leaves its items without a category.
	DeleteCategory(ctx context.Context, id uuid.UUID) error

	ListItems(ctx context.Context, courseID uuid.UUID) ([]Item, error)
	GetItem(ctx context.Context, id uuid.UUID) (Item, error)
	// LockItemForShare keeps max_score still until commit.
	LockItemForShare(ctx context.Context, id uuid.UUID) (Item, error)
	LockItemForUpdate(ctx context.Context, id uuid.UUID) (Item, error)
	FindSourceItem(ctx context.Context, sourceType string, sourceID uuid.UUID) (Item, error)
	// CreateSourceItem reports false, and no item, when the source has one.
	CreateSourceItem(ctx context.Context, item Item) (Item, bool, error)
	// CreateManualItem appends the item when position is nil.
	CreateManualItem(ctx context.Context, item Item, position *int32) (Item, error)
	UpdateItem(ctx context.Context, item Item) (Item, error)
	RenameSourceItem(ctx context.Context, id uuid.UUID, title string) error
	DeleteItem(ctx context.Context, id uuid.UUID) error
	DeleteSourceItems(ctx context.Context, sourceType string, sourceID uuid.UUID) (int64, error)
	// RescaleEntries keeps the percentages of the item's scores; call it under
	// LockItemForUpdate.
	RescaleEntries(ctx context.Context, itemID uuid.UUID, oldMax, newMax float64) error
	// RefreshRawScores is RefreshRawScore for every entry of the item that has
	// records; call it under LockItemForUpdate.
	RefreshRawScores(ctx context.Context, itemID uuid.UUID, itemMaxScore float64) error

	// LockEntrySlot serializes the source records of one user for one item
	// until commit.
	LockEntrySlot(ctx context.Context, itemID, userID uuid.UUID) error
	// LatestUserSourceTime returns the newest graded_at among a user's stored
	// source records for an item, or ok=false when none exist.
	LatestUserSourceTime(ctx context.Context, itemID, userID uuid.UUID) (time.Time, bool, error)
	// DeleteUserSources deletes all stored source records of one user for one
	// item; call it under LockEntrySlot before inserting a replaced aggregate.
	DeleteUserSources(ctx context.Context, itemID, userID uuid.UUID) error
	// ClearUserRawScore clears raw_score and source_graded_at for one user on an
	// item and deletes the grade_entries row when no teacher override/feedback
	// remains. Call it under LockEntrySlot.
	ClearUserRawScore(ctx context.Context, itemID, userID uuid.UUID) error
	// RecordSource stores a graded record unless its stored grade is newer, and
	// reports whether it did.
	RecordSource(ctx context.Context, record SourceRecord) (bool, error)
	// RefreshRawScore derives the raw score of the entry from its records: the
	// highest percentage on the scale of itemMaxScore. It creates the entry with
	// entryID if needed and never touches the override or the feedback.
	RefreshRawScore(ctx context.Context, entryID, itemID, userID uuid.UUID, itemMaxScore float64) (Entry, error)
	// GetEntry returns the entry of a user for an item, apperr.ErrNotFound when
	// there is none.
	GetEntry(ctx context.Context, itemID, userID uuid.UUID) (Entry, error)
	// SetOverride creates the entry with entry.ID if needed and replaces its
	// override and feedback only.
	SetOverride(ctx context.Context, entry Entry) (Entry, error)
	ListCourseEntries(ctx context.Context, courseID uuid.UUID) ([]Entry, error)
	ListUserEntries(ctx context.Context, courseID, userID uuid.UUID) ([]Entry, error)
}

// Store is a Querier that can also run transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
}

// Courses answers for the course module.
type Courses interface {
	// Find returns a live course, apperr.ErrNotFound for a missing or deleted
	// one.
	Find(ctx context.Context, courseID uuid.UUID) (Course, error)
}

// Roster answers for the course module about enrolments.
type Roster interface {
	// ActiveStudents lists the students with an active enrolment.
	ActiveStudents(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
	// IsActiveStudent reports whether the user is one of them.
	IsActiveStudent(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
	// ActivelyEnrolled reports whether the user has an active enrolment, in
	// any course role.
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// Groups answers for the course module about the members of its groups.
type Groups interface {
	// ListGroupMemberIDs returns the members of a live group of the course,
	// apperr.ErrNotFound when the group is not one of it.
	ListGroupMemberIDs(ctx context.Context, courseID, groupID uuid.UUID) ([]uuid.UUID, error)
}

// Directory looks users up. Unknown and deleted users are absent from the result.
type Directory interface {
	Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Participant, error)
}

// Activities answers for the activity module.
type Activities interface {
	// Live reports whether the activity and its course still exist.
	Live(ctx context.Context, activityID uuid.UUID) (bool, error)
}

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Publisher announces committed changes; *eventbus.Bus satisfies it.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies are what a Service works with. All are required.
type Dependencies struct {
	Store      Store
	Courses    Courses
	Roster     Roster
	Groups     Groups
	Directory  Directory
	Activities Activities
	Authorizer Authorizer
	Publisher  Publisher
	Logger     *slog.Logger
}

// Service holds the gradebook rules and permission checks.
type Service struct {
	store      Store
	courses    Courses
	roster     Roster
	groups     Groups
	directory  Directory
	activities Activities
	authorizer Authorizer
	publisher  Publisher
	logger     *slog.Logger
	now        func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store: deps.Store, courses: deps.Courses, roster: deps.Roster, groups: deps.Groups, directory: deps.Directory,
		activities: deps.Activities, authorizer: deps.Authorizer, publisher: deps.Publisher, logger: deps.Logger, now: time.Now,
	}
}

// errSourceGone reports a grade of an activity that no longer exists.
var errSourceGone = errors.New("gradebook: the activity is gone")

// ---- permissions ----

// authorized loads a live course for a user who holds capability in it. A
// missing course is reported before a missing permission.
func (s *Service) authorized(ctx context.Context, userID, courseID uuid.UUID, capability string) (Course, error) {
	course, err := s.courses.Find(ctx, courseID)
	if err != nil {
		return Course{}, err
	}
	allowed, err := s.authorizer.Can(ctx, userID, capability, rbac.ContextCourse, &courseID)
	if err != nil {
		return Course{}, err
	}
	if !allowed {
		return Course{}, fmt.Errorf("gradebook: missing %s: %w", capability, apperr.ErrForbidden)
	}
	return course, nil
}

// editableItem loads an item for a user who may edit the gradebook.
func (s *Service) editableItem(ctx context.Context, userID, itemID uuid.UUID) (Item, error) {
	item, err := s.store.GetItem(ctx, itemID)
	if err != nil {
		return Item{}, err
	}
	if _, err = s.authorized(ctx, userID, item.CourseID, CapEdit); err != nil {
		return Item{}, err
	}
	return item, nil
}

// editableCategory loads a category for a user who may edit the gradebook.
func (s *Service) editableCategory(ctx context.Context, userID, categoryID uuid.UUID) (Category, error) {
	category, err := s.store.GetCategory(ctx, categoryID)
	if err != nil {
		return Category{}, err
	}
	if _, err = s.authorized(ctx, userID, category.CourseID, CapEdit); err != nil {
		return Category{}, err
	}
	return category, nil
}

// ---- reading ----

// MyGradebook returns the grades of a student, without hidden items.
func (s *Service) MyGradebook(ctx context.Context, userID, courseID uuid.UUID) (StudentView, error) {
	if _, err := s.authorized(ctx, userID, courseID, CapViewOwn); err != nil {
		return StudentView{}, fmt.Errorf("gradebook.MyGradebook: %w", err)
	}
	enrolled, err := s.roster.ActivelyEnrolled(ctx, courseID, userID)
	if err != nil {
		return StudentView{}, fmt.Errorf("gradebook.MyGradebook: %w", err)
	}
	if !enrolled {
		return StudentView{}, fmt.Errorf("gradebook.MyGradebook: not actively enrolled: %w", apperr.ErrForbidden)
	}

	categories, items, err := s.structure(ctx, courseID)
	if err != nil {
		return StudentView{}, fmt.Errorf("gradebook.MyGradebook: %w", err)
	}
	entries, err := s.store.ListUserEntries(ctx, courseID, userID)
	if err != nil {
		return StudentView{}, fmt.Errorf("gradebook.MyGradebook: %w", err)
	}

	visible := slices.DeleteFunc(items, func(item Item) bool { return item.IsHidden })
	mine := make(map[uuid.UUID]Entry, len(entries))
	for _, entry := range entries {
		mine[entry.GradeItemID] = entry
	}
	byItem := make(map[uuid.UUID]Entry, len(visible))
	for _, item := range visible {
		if entry, ok := mine[item.ID]; ok {
			byItem[item.ID] = entry
		}
	}
	return StudentView{
		CourseID: courseID, Categories: categories, Items: visible, Entries: byItem,
		Result: Calculate(categories, visible, Scores(byItem)),
	}, nil
}

// Matrix returns the grades of every actively enrolled student, or of those
// in one group of the course.
func (s *Service) Matrix(ctx context.Context, actorID, courseID uuid.UUID, groupID *uuid.UUID) (Matrix, error) {
	course, err := s.authorized(ctx, actorID, courseID, CapViewAll)
	if err != nil {
		return Matrix{}, fmt.Errorf("gradebook.Matrix: %w", err)
	}
	members, err := s.groupMembers(ctx, courseID, groupID)
	if err != nil {
		return Matrix{}, fmt.Errorf("gradebook.Matrix: %w", err)
	}
	matrix, err := s.matrix(ctx, course, members)
	if err != nil {
		return Matrix{}, fmt.Errorf("gradebook.Matrix: %w", err)
	}
	return matrix, nil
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

// Export renders the matrix, or the part of one group, as CSV.
func (s *Service) Export(ctx context.Context, actorID, courseID uuid.UUID, groupID *uuid.UUID) (Export, error) {
	matrix, err := s.Matrix(ctx, actorID, courseID, groupID)
	if err != nil {
		return Export{}, fmt.Errorf("gradebook.Export: %w", err)
	}
	content, err := csvBytes(matrix)
	if err != nil {
		return Export{}, fmt.Errorf("gradebook.Export: %w", err)
	}
	return Export{Filename: "gradebook-" + matrix.Course.Code + ".csv", Content: content}, nil
}

func (s *Service) structure(ctx context.Context, courseID uuid.UUID) ([]Category, []Item, error) {
	categories, err := s.store.ListCategories(ctx, courseID)
	if err != nil {
		return nil, nil, err
	}
	items, err := s.store.ListItems(ctx, courseID)
	if err != nil {
		return nil, nil, err
	}
	return categories, items, nil
}

// Reports returns the final grade of each of userIDs in courseID with the items
// that make it up, as their own gradebook shows them. It checks no permission of
// a caller: it is for other modules, not for handlers.
func (s *Service) Reports(ctx context.Context, courseID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]Report, error) {
	reports := make(map[uuid.UUID]Report, len(userIDs))
	if len(userIDs) == 0 {
		return reports, nil
	}
	categories, items, err := s.structure(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("gradebook.Reports: %w", err)
	}
	for _, userID := range userIDs {
		entries, err := s.store.ListUserEntries(ctx, courseID, userID)
		if err != nil {
			return nil, fmt.Errorf("gradebook.Reports: %w", err)
		}
		byItem := make(map[uuid.UUID]Entry, len(entries))
		for _, entry := range entries {
			byItem[entry.GradeItemID] = entry
		}
		reports[userID] = newReport(categories, items, Scores(byItem))
	}
	return reports, nil
}

// matrix lists the active students, only those in members when it is not nil.
func (s *Service) matrix(ctx context.Context, course Course, members map[uuid.UUID]bool) (Matrix, error) {
	categories, items, err := s.structure(ctx, course.ID)
	if err != nil {
		return Matrix{}, err
	}
	entries, err := s.store.ListCourseEntries(ctx, course.ID)
	if err != nil {
		return Matrix{}, err
	}
	studentIDs, err := s.roster.ActiveStudents(ctx, course.ID)
	if err != nil {
		return Matrix{}, err
	}
	if members != nil {
		studentIDs = slices.DeleteFunc(studentIDs, func(id uuid.UUID) bool { return !members[id] })
	}
	users, err := s.directory.Participants(ctx, studentIDs)
	if err != nil {
		return Matrix{}, err
	}

	byUser := make(map[uuid.UUID]map[uuid.UUID]Entry, len(studentIDs))
	for _, entry := range entries {
		if byUser[entry.UserID] == nil {
			byUser[entry.UserID] = make(map[uuid.UUID]Entry)
		}
		byUser[entry.UserID][entry.GradeItemID] = entry
	}
	students := make([]StudentRow, 0, len(studentIDs))
	for _, id := range studentIDs {
		user, ok := users[id]
		if !ok {
			continue
		}
		mine := byUser[id]
		if mine == nil {
			mine = map[uuid.UUID]Entry{}
		}
		students = append(students, StudentRow{
			User: user, Entries: mine, Result: Calculate(categories, items, Scores(mine)),
		})
	}
	slices.SortStableFunc(students, func(a, b StudentRow) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.User.FullName), strings.ToLower(b.User.FullName)),
			cmp.Compare(a.User.Username, b.User.Username),
		)
	})
	return Matrix{
		Course: course, Categories: categories, Items: items,
		Nominal: Nominal(categories, items), Students: students,
	}, nil
}

// ---- categories ----

// CreateCategory adds a category to a course.
func (s *Service) CreateCategory(ctx context.Context, actorID, courseID uuid.UUID, input NewCategory) (Category, error) {
	category := Category{
		CourseID: courseID, Name: strings.TrimSpace(input.Name),
		Weight: valueOr(input.Weight, 0), SortOrder: valueOr(input.SortOrder, 0),
	}
	if err := checkCategory(category); err != nil {
		return Category{}, err
	}
	if _, err := s.authorized(ctx, actorID, courseID, CapEdit); err != nil {
		return Category{}, fmt.Errorf("gradebook.CreateCategory: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Category{}, fmt.Errorf("gradebook.CreateCategory: %w", err)
	}
	category.ID = id
	created, err := s.store.CreateCategory(ctx, category)
	if err != nil {
		return Category{}, fmt.Errorf("gradebook.CreateCategory: %w", err)
	}
	return created, nil
}

// UpdateCategory changes a category.
func (s *Service) UpdateCategory(ctx context.Context, actorID, categoryID uuid.UUID, changes CategoryChanges) (Category, error) {
	current, err := s.editableCategory(ctx, actorID, categoryID)
	if err != nil {
		return Category{}, fmt.Errorf("gradebook.UpdateCategory: %w", err)
	}
	if changes.Name != nil {
		current.Name = strings.TrimSpace(*changes.Name)
	}
	apply(&current.Weight, changes.Weight)
	apply(&current.SortOrder, changes.SortOrder)
	if err = checkCategory(current); err != nil {
		return Category{}, err
	}
	updated, err := s.store.UpdateCategory(ctx, current)
	if err != nil {
		return Category{}, fmt.Errorf("gradebook.UpdateCategory: %w", err)
	}
	return updated, nil
}

// DeleteCategory removes a category; its items stay, without a category.
func (s *Service) DeleteCategory(ctx context.Context, actorID, categoryID uuid.UUID) error {
	if _, err := s.editableCategory(ctx, actorID, categoryID); err != nil {
		return fmt.Errorf("gradebook.DeleteCategory: %w", err)
	}
	if err := s.store.DeleteCategory(ctx, categoryID); err != nil {
		return fmt.Errorf("gradebook.DeleteCategory: %w", err)
	}
	return nil
}

// ---- items ----

// CreateItem adds a manual item to a course.
func (s *Service) CreateItem(ctx context.Context, actorID, courseID uuid.UUID, input NewItem) (Item, error) {
	item := Item{
		CourseID: courseID, CategoryID: input.CategoryID, SourceType: SourceManual,
		Title: strings.TrimSpace(input.Title), MaxScore: valueOr(input.MaxScore, DefaultMaxScore),
		Weight: valueOr(input.Weight, DefaultItemWeight), IsHidden: valueOr(input.IsHidden, false),
	}
	if err := checkItem(item); err != nil {
		return Item{}, err
	}
	if input.Position != nil && *input.Position < 0 {
		return Item{}, apperr.Invalid("position", "must not be negative")
	}
	if _, err := s.authorized(ctx, actorID, courseID, CapEdit); err != nil {
		return Item{}, fmt.Errorf("gradebook.CreateItem: %w", err)
	}
	if err := s.checkCategoryOf(ctx, courseID, item.CategoryID); err != nil {
		return Item{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Item{}, fmt.Errorf("gradebook.CreateItem: %w", err)
	}
	item.ID = id
	created, err := s.store.CreateManualItem(ctx, item, input.Position)
	if err != nil {
		return Item{}, fmt.Errorf("gradebook.CreateItem: %w", err)
	}
	return created, nil
}

// UpdateItem changes an item. A new maximum score rescales the item's scores,
// so that their percentages stay.
func (s *Service) UpdateItem(ctx context.Context, actorID, itemID uuid.UUID, changes ItemChanges) (Item, error) {
	current, err := s.editableItem(ctx, actorID, itemID)
	if err != nil {
		return Item{}, fmt.Errorf("gradebook.UpdateItem: %w", err)
	}
	if changes.Title != nil && !current.IsManual() {
		return Item{}, apperr.Invalid("title", "follows the assignment, quiz or lesson and cannot be changed here")
	}
	if changes.Position != nil && *changes.Position < 0 {
		return Item{}, apperr.Invalid("position", "must not be negative")
	}
	if changes.CategoryID.Set {
		if err = s.checkCategoryOf(ctx, current.CourseID, changes.CategoryID.Value); err != nil {
			return Item{}, err
		}
	}

	var updated Item
	err = s.store.InTx(ctx, func(q Querier) error {
		locked, txErr := q.LockItemForUpdate(ctx, itemID)
		if txErr != nil {
			return txErr
		}
		next := locked
		if changes.Title != nil {
			next.Title = strings.TrimSpace(*changes.Title)
		}
		if changes.CategoryID.Set {
			next.CategoryID = changes.CategoryID.Value
		}
		apply(&next.MaxScore, changes.MaxScore)
		apply(&next.Weight, changes.Weight)
		apply(&next.IsHidden, changes.IsHidden)
		apply(&next.Position, changes.Position)
		if txErr = checkItem(next); txErr != nil {
			return txErr
		}
		if next.MaxScore != locked.MaxScore {
			if txErr = q.RescaleEntries(ctx, itemID, locked.MaxScore, next.MaxScore); txErr != nil {
				return txErr
			}
		}
		updated, txErr = q.UpdateItem(ctx, next)
		return txErr
	})
	if err != nil {
		return Item{}, fmt.Errorf("gradebook.UpdateItem: %w", err)
	}
	return updated, nil
}

// DeleteItem removes a manual item with its grades. The item of an assignment
// or quiz goes with its activity.
func (s *Service) DeleteItem(ctx context.Context, actorID, itemID uuid.UUID) error {
	item, err := s.editableItem(ctx, actorID, itemID)
	if err != nil {
		return fmt.Errorf("gradebook.DeleteItem: %w", err)
	}
	if !item.IsManual() {
		return apperr.Conflict(CodeItemSourced,
			"The item of an assignment, quiz or lesson is removed with its activity; hide it instead.")
	}
	if err = s.store.DeleteItem(ctx, itemID); err != nil {
		return fmt.Errorf("gradebook.DeleteItem: %w", err)
	}
	return nil
}

func (s *Service) checkCategoryOf(ctx context.Context, courseID uuid.UUID, categoryID *uuid.UUID) error {
	if categoryID == nil {
		return nil
	}
	category, err := s.store.GetCategory(ctx, *categoryID)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && category.CourseID != courseID) {
		return apperr.Invalid("category_id", "is not a category of this course")
	}
	return err
}

// ---- entries ----

// SetEntry sets or removes the override of a student's grade and replaces the
// feedback. It returns the entry and the item it belongs to.
func (s *Service) SetEntry(ctx context.Context, actorID, itemID, userID uuid.UUID, override Override) (Entry, Item, error) {
	if err := checkOverride(override); err != nil {
		return Entry{}, Item{}, err
	}
	item, err := s.editableItem(ctx, actorID, itemID)
	if err != nil {
		return Entry{}, Item{}, fmt.Errorf("gradebook.SetEntry: %w", err)
	}
	student, err := s.roster.IsActiveStudent(ctx, item.CourseID, userID)
	if err != nil {
		return Entry{}, Item{}, fmt.Errorf("gradebook.SetEntry: %w", err)
	}
	if !student {
		return Entry{}, Item{}, fmt.Errorf("gradebook.SetEntry: not an active student: %w", apperr.ErrNotFound)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Entry{}, Item{}, fmt.Errorf("gradebook.SetEntry: %w", err)
	}
	// The precision of the database, so that the response shows what is stored.
	now := s.now().UTC().Truncate(time.Microsecond)

	var previous, saved Entry
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		if item, txErr = q.LockItemForShare(ctx, itemID); txErr != nil {
			return txErr
		}
		// Keeps the previous override still, also while there is no row to lock.
		if txErr = q.LockEntrySlot(ctx, itemID, userID); txErr != nil {
			return txErr
		}
		if previous, txErr = q.GetEntry(ctx, itemID, userID); txErr != nil && !errors.Is(txErr, apperr.ErrNotFound) {
			return txErr
		}
		entry := Entry{ID: id, GradeItemID: itemID, UserID: userID, Feedback: override.Feedback}
		if override.Score != nil {
			if *override.Score > item.MaxScore {
				return apperr.Invalid("override_score", "must not exceed the maximum score of the item")
			}
			entry.OverrideScore, entry.OverriddenBy, entry.OverriddenAt = override.Score, &actorID, &now
		}
		saved, txErr = q.SetOverride(ctx, entry)
		return txErr
	})
	if err != nil {
		return Entry{}, Item{}, fmt.Errorf("gradebook.SetEntry: %w", err)
	}
	if !sameScore(previous.OverrideScore, saved.OverrideScore) {
		s.publish(ctx, GradeOverridden{
			CourseID: item.CourseID, ItemID: item.ID, ItemTitle: item.Title, MaxScore: item.MaxScore, UserID: userID,
			RawScore: saved.RawScore, PreviousOverride: previous.OverrideScore, OverrideScore: saved.OverrideScore,
			ActorID: actorID, OccurredAt: now,
		})
	}
	return saved, item, nil
}

func sameScore(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// publish is called only after a successful commit. Failures are logged because
// the change itself already happened.
func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

// ---- events ----

// RecordGrade feeds a grade of an assignment, quiz or lesson into the gradebook. It
// creates the item of the activity on its first grade. Grades arrive
// asynchronously and in any order: of two grades of one submission or attempt
// the later graded one holds, and a student's entry carries the highest
// percentage among their graded submissions or attempts (for a quiz, the best
// attempt). Overrides are never touched. A grade of an activity, course or
// student that is gone is dropped.
func (s *Service) RecordGrade(ctx context.Context, grade Grade) error {
	if err := checkGrade(grade); err != nil {
		return fmt.Errorf("gradebook.RecordGrade: %w", err)
	}
	item, err := s.sourceItem(ctx, grade.SourceType, grade.CourseID, grade.ActivityID, grade.Title, grade.MaxScore)
	if errors.Is(err, errSourceGone) || errors.Is(err, apperr.ErrNotFound) {
		s.logger.InfoContext(ctx, "grade of a removed activity is dropped",
			slog.String("source_type", grade.SourceType), slog.String("activity_id", grade.ActivityID.String()))
		return nil
	}
	if err != nil {
		return fmt.Errorf("gradebook.RecordGrade: %w", err)
	}
	recordID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("gradebook.RecordGrade: %w", err)
	}
	entryID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("gradebook.RecordGrade: %w", err)
	}

	outdated := false
	err = s.store.InTx(ctx, func(q Querier) error {
		locked, txErr := q.LockItemForShare(ctx, item.ID)
		if txErr != nil {
			return txErr
		}
		if txErr = q.LockEntrySlot(ctx, item.ID, grade.UserID); txErr != nil {
			return txErr
		}
		if grade.ReplaceSources {
			if !grade.ForceReplace {
				latest, hasLatest, latestErr := q.LatestUserSourceTime(ctx, item.ID, grade.UserID)
				if latestErr != nil {
					return latestErr
				}
				if hasLatest && latest.After(grade.GradedAt) {
					outdated = true
					return nil
				}
			}
			if delErr := q.DeleteUserSources(ctx, item.ID, grade.UserID); delErr != nil {
				return delErr
			}
		}
		applied, txErr := q.RecordSource(ctx, SourceRecord{
			ID: recordID, ItemID: item.ID, UserID: grade.UserID, RecordID: grade.RecordID,
			Score: grade.Score, MaxScore: grade.MaxScore, GradedAt: grade.GradedAt,
		})
		if txErr != nil {
			return txErr
		}
		if !applied {
			outdated = true
			return nil
		}
		_, txErr = q.RefreshRawScore(ctx, entryID, item.ID, grade.UserID, locked.MaxScore)
		return txErr
	})
	if errors.Is(err, apperr.ErrNotFound) {
		// The item, its course or the student was removed meanwhile.
		s.logger.InfoContext(ctx, "grade of a removed item or student is dropped",
			slog.String("item_id", item.ID.String()), slog.String("user_id", grade.UserID.String()))
		return nil
	}
	if err != nil {
		return fmt.Errorf("gradebook.RecordGrade: %w", err)
	}
	if outdated {
		s.logger.DebugContext(ctx, "outdated grade is ignored",
			slog.String("item_id", item.ID.String()), slog.String("record_id", grade.RecordID.String()))
	}
	return nil
}

// ClearUserSourceGrade removes all source records for userID on sourceID's
// grade item and clears the derived raw score (deleting the entry row entirely
// when no manual teacher override or feedback exists).
func (s *Service) ClearUserSourceGrade(ctx context.Context, sourceType string, activityID, userID uuid.UUID) error {
	item, err := s.store.FindSourceItem(ctx, sourceType, activityID)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("gradebook.ClearUserSourceGrade: %w", err)
	}
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, txErr := q.LockItemForShare(ctx, item.ID); txErr != nil {
			return txErr
		}
		if txErr := q.LockEntrySlot(ctx, item.ID, userID); txErr != nil {
			return txErr
		}
		if txErr := q.DeleteUserSources(ctx, item.ID, userID); txErr != nil {
			return txErr
		}
		return q.ClearUserRawScore(ctx, item.ID, userID)
	})
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("gradebook.ClearUserSourceGrade: %w", err)
	}
	return nil
}

// EnsureItem gives a new assignment or lesson its item before anyone is graded, so that
// teachers can place and weigh it right away.
func (s *Service) EnsureItem(ctx context.Context, sourceType string, courseID, activityID uuid.UUID, title string, maxScore float64) error {
	if maxScore <= 0 || maxScore > MaxScoreLimit {
		return fmt.Errorf("gradebook.EnsureItem: max score %v: %w", maxScore, apperr.ErrValidation)
	}
	_, err := s.sourceItem(ctx, sourceType, courseID, activityID, title, maxScore)
	if errors.Is(err, errSourceGone) || errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("gradebook.EnsureItem: %w", err)
	}
	return nil
}

// FollowSource takes over a changed title and maximum of an activity. The item
// keeps a maximum that a teacher has chosen here, which is any but the previous
// one of the activity. Scores keep their percentages, as in UpdateItem.
func (s *Service) FollowSource(ctx context.Context, sourceType string, courseID, activityID uuid.UUID, title string, previousMax, maxScore float64) error {
	if maxScore <= 0 || maxScore > MaxScoreLimit {
		return fmt.Errorf("gradebook.FollowSource: max score %v: %w", maxScore, apperr.ErrValidation)
	}
	item, err := s.sourceItem(ctx, sourceType, courseID, activityID, title, maxScore)
	if errors.Is(err, errSourceGone) || errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("gradebook.FollowSource: %w", err)
	}
	if item.MaxScore != previousMax || item.MaxScore == maxScore {
		return nil
	}
	err = s.store.InTx(ctx, func(q Querier) error {
		locked, txErr := q.LockItemForUpdate(ctx, item.ID)
		if txErr != nil {
			return txErr
		}
		if locked.MaxScore != previousMax {
			return nil
		}
		if txErr = q.RescaleEntries(ctx, item.ID, previousMax, maxScore); txErr != nil {
			return txErr
		}
		// The records are more precise than the scores just rescaled.
		if txErr = q.RefreshRawScores(ctx, item.ID, maxScore); txErr != nil {
			return txErr
		}
		locked.MaxScore = maxScore
		_, txErr = q.UpdateItem(ctx, locked)
		return txErr
	})
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("gradebook.FollowSource: %w", err)
	}
	return nil
}

// RemoveSource removes the items of a deleted activity, with their grades.
func (s *Service) RemoveSource(ctx context.Context, sourceType string, activityID uuid.UUID) error {
	removed, err := s.store.DeleteSourceItems(ctx, sourceType, activityID)
	if err != nil {
		return fmt.Errorf("gradebook.RemoveSource: %w", err)
	}
	if removed > 0 {
		s.logger.InfoContext(ctx, "grade items of a deleted activity removed",
			slog.String("activity_id", activityID.String()), slog.Int64("items", removed))
	}
	return nil
}

// sourceItem returns the item of an activity, creating it on first use. The
// title follows the activity's.
func (s *Service) sourceItem(ctx context.Context, sourceType string, courseID, activityID uuid.UUID, title string, maxScore float64) (Item, error) {
	found, err := s.store.FindSourceItem(ctx, sourceType, activityID)
	if err == nil {
		if title != "" && found.Title != title {
			if err = s.store.RenameSourceItem(ctx, found.ID, title); err != nil {
				return Item{}, err
			}
			found.Title = title
		}
		return found, nil
	}
	if !errors.Is(err, apperr.ErrNotFound) {
		return Item{}, err
	}

	// A late event must not bring back the item of a deleted activity.
	live, err := s.activities.Live(ctx, activityID)
	if err != nil {
		return Item{}, err
	}
	if !live {
		return Item{}, errSourceGone
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Item{}, err
	}
	created, ok, err := s.store.CreateSourceItem(ctx, Item{
		ID: id, CourseID: courseID, SourceType: sourceType, SourceID: &activityID,
		Title: title, MaxScore: maxScore,
	})
	if err != nil {
		return Item{}, err
	}
	if ok {
		return created, nil
	}
	// Another event created it at the same moment.
	return s.store.FindSourceItem(ctx, sourceType, activityID)
}

// ---- helpers ----

func apply[T any](target, value *T) {
	if value != nil {
		*target = *value
	}
}

func valueOr[T any](value *T, fallback T) T {
	if value != nil {
		return *value
	}
	return fallback
}
