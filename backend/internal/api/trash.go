package api

// Adapters of the recycle bin (modules/trash): each entity type is served by
// the module that owns its table, and the stored files of a purge are reported
// by the modules that own them. None of them reads another module's tables.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/certificate"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/database"
	"github.com/librian1601/elgo-lms/backend/internal/modules/h5p"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/imscp"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/modules/trash"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
)

// labelSeparator joins the course and section an activity was in.
const labelSeparator = " › "

// TrashCourses is the part of the course module the recycle bin needs.
type TrashCourses interface {
	ListDeletedCourses(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]course.DeletedCourse, error)
	CountDeletedCourses(ctx context.Context, tx pgx.Tx, pattern string) (int64, error)
	ListCoursesDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error)
	RestoreDeletedCourse(ctx context.Context, id uuid.UUID) error
	LockDeletedCourseInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error)
	PurgeCourseInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error

	ListDeletedSections(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]course.DeletedSection, error)
	CountDeletedSections(ctx context.Context, tx pgx.Tx, pattern string) (int64, error)
	ListSectionsDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error)
	RestoreDeletedSection(ctx context.Context, id uuid.UUID) error
	LockDeletedSectionInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error)
	PurgeSectionInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error

	ListDeletedCategories(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]course.DeletedCategory, error)
	CountDeletedCategories(ctx context.Context, tx pgx.Tx, pattern string) (int64, error)
	ListCategoriesDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error)
	RestoreDeletedCategory(ctx context.Context, id uuid.UUID) error
	LockDeletedCategoryInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error)
	PurgeCategoryInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error

	SectionLabels(ctx context.Context, tx pgx.Tx, sectionIDs []uuid.UUID) (map[uuid.UUID]course.SectionLabel, error)
	CourseImages(ctx context.Context, tx pgx.Tx, courseIDs []uuid.UUID) ([]course.StoredImage, error)
	Creators(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]uuid.UUID, error)
}

// TrashActivities is the part of the activity module the recycle bin needs.
type TrashActivities interface {
	ListDeletedActivities(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]activity.DeletedActivity, error)
	CountDeletedActivities(ctx context.Context, tx pgx.Tx, pattern string) (int64, error)
	ListActivitiesDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error)
	LockDeletedInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (activity.Activity, error)
	PurgeInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error
	ScopeActivities(ctx context.Context, tx pgx.Tx, activityIDs, sectionIDs, courseIDs []uuid.UUID) ([]activity.ScopedActivity, error)
	ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs, sectionIDs, courseIDs []uuid.UUID) ([]activity.StoredFile, error)
	Authors(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]uuid.UUID, error)
}

// ActivityRestorer brings a deleted activity back and announces it.
type ActivityRestorer interface {
	RestoreDeleted(ctx context.Context, actorID, activityID uuid.UUID) error
}

// TrashUsers is the part of the iam module the recycle bin needs.
type TrashUsers interface {
	ListDeletedUsers(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]iam.DeletedUser, error)
	CountDeletedUsers(ctx context.Context, tx pgx.Tx, pattern string) (int64, error)
	ListUsersDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error)
	RestoreDeletedUser(ctx context.Context, id uuid.UUID) error
	LockDeletedUserInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error)
	PurgeUserInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error
	AvatarFiles(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]iam.StoredAvatar, error)
}

// TrashSubmissions is the part of the assignment module the recycle bin needs.
type TrashSubmissions interface {
	ScopeFiles(ctx context.Context, tx pgx.Tx, assignmentIDs, userIDs []uuid.UUID) ([]assignment.SubmissionFile, error)
}

// TrashWorkshops is the part of the workshop module the recycle bin needs.
type TrashWorkshops interface {
	ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs, authorIDs []uuid.UUID) ([]workshop.StoredFile, error)
}

// TrashDatabases is the part of the database module the recycle bin needs.
type TrashDatabases interface {
	ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs, authorIDs []uuid.UUID) ([]database.StoredFile, error)
}

// TrashImscp is the part of the imscp module the recycle bin needs.
type TrashImscp interface {
	ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs []uuid.UUID) ([]imscp.ScopeFile, error)
}

// TrashScorm is the part of the scorm module the recycle bin needs.
type TrashScorm interface {
	ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs []uuid.UUID) ([]scorm.ScopeFile, error)
}

// TrashH5p is the part of the h5p module the recycle bin needs.
type TrashH5p interface {
	ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs []uuid.UUID) ([]h5p.ScopeFile, error)
}

// TrashCertificates is the part of the certificate module the recycle bin needs.
type TrashCertificates interface {
	Backgrounds(ctx context.Context, tx pgx.Tx, courseIDs []uuid.UUID) ([]certificate.StoredBackground, error)
}

// TrashQuestionBank is the part of the quiz module the recycle bin needs.
type TrashQuestionBank interface {
	PurgeCourseBankInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) error
	Authors(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]uuid.UUID, error)
}

// Authors finds which accounts still author something; they cannot be purged.
type Authors interface {
	Authors(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]uuid.UUID, error)
}

// TrashModules are the modules the recycle bin is assembled from.
type TrashModules struct {
	Courses     TrashCourses
	Activities  TrashActivities
	Restorer    ActivityRestorer
	Users       TrashUsers
	Submissions TrashSubmissions
	Workshops   TrashWorkshops
	Databases   TrashDatabases
	Imscp       TrashImscp
	Scorm       TrashScorm
	H5p         TrashH5p
	Questions   TrashQuestionBank

	Certificates TrashCertificates
}

// NewTrashBins returns a bin for every entity type.
func NewTrashBins(m TrashModules) map[trash.EntityType]trash.Bin {
	return map[trash.EntityType]trash.Bin{
		trash.TypeCourse:   courseBin{courses: m.Courses, bank: m.Questions},
		trash.TypeSection:  sectionBin{courses: m.Courses},
		trash.TypeActivity: activityBin{activities: m.Activities, restorer: m.Restorer, courses: m.Courses},
		trash.TypeCategory: categoryBin{courses: m.Courses},
		trash.TypeUser: userBin{users: m.Users, authors: []Authors{
			creatorsOf{m.Courses}, m.Activities, m.Questions,
		}},
	}
}

// NewTrashActivities adapts the activity module to trash.Activities.
func NewTrashActivities(activities TrashActivities) trash.Activities {
	return trashScope{activities: activities}
}

// NewTrashFileSources returns the modules that report stored files.
func NewTrashFileSources(m TrashModules) []trash.FileSource {
	sources := []trash.FileSource{
		courseImageFiles{courses: m.Courses},
		activityFiles{activities: m.Activities},
		submissionFiles{submissions: m.Submissions},
		avatarFiles{users: m.Users},
	}
	if m.Workshops != nil {
		sources = append(sources, workshopFiles{workshops: m.Workshops})
	}
	if m.Databases != nil {
		sources = append(sources, databaseFiles{databases: m.Databases})
	}
	if m.Imscp != nil {
		sources = append(sources, imscpFiles{packages: m.Imscp})
	}
	if m.Scorm != nil {
		sources = append(sources, scormFiles{packages: m.Scorm})
	}
	if m.H5p != nil {
		sources = append(sources, h5pFiles{packages: m.H5p})
	}
	if m.Certificates != nil {
		sources = append(sources, certificateFiles{certificates: m.Certificates})
	}
	return sources
}

func blockerIf(blocked bool, code string) string {
	if blocked {
		return code
	}
	return ""
}

// ---- courses ----

type courseBin struct {
	courses TrashCourses
	bank    TrashQuestionBank
}

func (b courseBin) List(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]trash.Entry, error) {
	found, err := b.courses.ListDeletedCourses(ctx, tx, pattern, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("api.courseBin.List: %w", err)
	}
	entries := make([]trash.Entry, len(found))
	for i, c := range found {
		blocker := blockerIf(c.CodeTaken, trash.CodeCodeConflict)
		if !c.CategoryLive {
			blocker = trash.CodeParentDeleted
		}
		entries[i] = trash.Entry{
			ID: c.ID, Title: c.Title, Subtitle: c.Code, ParentLabel: c.CategoryName,
			DeletedAt: c.DeletedAt, RestoreBlocker: blocker,
		}
	}
	return entries, nil
}

func (b courseBin) Count(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	return b.courses.CountDeletedCourses(ctx, tx, pattern)
}

func (b courseBin) DeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	return b.courses.ListCoursesDeletedBefore(ctx, tx, cutoff, limit)
}

func (b courseBin) Restore(ctx context.Context, _, id uuid.UUID) error {
	return b.courses.RestoreDeletedCourse(ctx, id)
}

func (b courseBin) Lock(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	return b.courses.LockDeletedCourseInTx(ctx, tx, id)
}

// Purge removes the question bank before the course: see
// quiz.Repository.PurgeCourseBankInTx.
func (b courseBin) Purge(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if err := b.bank.PurgeCourseBankInTx(ctx, tx, id); err != nil {
		return fmt.Errorf("api.courseBin.Purge: %w", err)
	}
	return b.courses.PurgeCourseInTx(ctx, tx, id)
}

// ---- sections ----

type sectionBin struct {
	courses TrashCourses
}

func (b sectionBin) List(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]trash.Entry, error) {
	found, err := b.courses.ListDeletedSections(ctx, tx, pattern, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("api.sectionBin.List: %w", err)
	}
	entries := make([]trash.Entry, len(found))
	for i, s := range found {
		entries[i] = trash.Entry{
			ID: s.ID, Title: s.Title, Subtitle: s.CourseCode, ParentLabel: s.CourseTitle,
			DeletedAt: s.DeletedAt, RestoreBlocker: blockerIf(!s.CourseLive, trash.CodeParentDeleted),
		}
	}
	return entries, nil
}

func (b sectionBin) Count(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	return b.courses.CountDeletedSections(ctx, tx, pattern)
}

func (b sectionBin) DeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	return b.courses.ListSectionsDeletedBefore(ctx, tx, cutoff, limit)
}

func (b sectionBin) Restore(ctx context.Context, _, id uuid.UUID) error {
	return b.courses.RestoreDeletedSection(ctx, id)
}

func (b sectionBin) Lock(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	return b.courses.LockDeletedSectionInTx(ctx, tx, id)
}

func (b sectionBin) Purge(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return b.courses.PurgeSectionInTx(ctx, tx, id)
}

// ---- activities ----

type activityBin struct {
	activities TrashActivities
	restorer   ActivityRestorer
	courses    TrashCourses
}

func (b activityBin) List(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]trash.Entry, error) {
	found, err := b.activities.ListDeletedActivities(ctx, tx, pattern, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("api.activityBin.List: %w", err)
	}
	sectionIDs := make([]uuid.UUID, len(found))
	for i, a := range found {
		sectionIDs[i] = a.SectionID
	}
	labels, err := b.courses.SectionLabels(ctx, tx, sectionIDs)
	if err != nil {
		return nil, fmt.Errorf("api.activityBin.List: %w", err)
	}
	entries := make([]trash.Entry, len(found))
	for i, a := range found {
		label := labels[a.SectionID]
		var parts []string
		for _, part := range []string{label.CourseTitle, label.SectionTitle} {
			if part = strings.TrimSpace(part); part != "" {
				parts = append(parts, part)
			}
		}
		entries[i] = trash.Entry{
			ID: a.ID, Title: a.Title, Subtitle: a.Kind, ParentLabel: strings.Join(parts, labelSeparator),
			DeletedAt:      a.DeletedAt,
			RestoreBlocker: blockerIf(!label.SectionLive || !label.CourseLive, trash.CodeParentDeleted),
		}
	}
	return entries, nil
}

func (b activityBin) Count(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	return b.activities.CountDeletedActivities(ctx, tx, pattern)
}

func (b activityBin) DeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	return b.activities.ListActivitiesDeletedBefore(ctx, tx, cutoff, limit)
}

func (b activityBin) Restore(ctx context.Context, actorID, id uuid.UUID) error {
	return b.restorer.RestoreDeleted(ctx, actorID, id)
}

func (b activityBin) Lock(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	found, err := b.activities.LockDeletedInTx(ctx, tx, id)
	return found.Title, err
}

func (b activityBin) Purge(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return b.activities.PurgeInTx(ctx, tx, id)
}

// ---- categories ----

type categoryBin struct {
	courses TrashCourses
}

func (b categoryBin) List(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]trash.Entry, error) {
	found, err := b.courses.ListDeletedCategories(ctx, tx, pattern, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("api.categoryBin.List: %w", err)
	}
	entries := make([]trash.Entry, len(found))
	for i, c := range found {
		blocker := blockerIf(c.SlugTaken, trash.CodeSlugConflict)
		if !c.ParentLive {
			blocker = trash.CodeParentDeleted
		}
		entry := trash.Entry{
			ID: c.ID, Title: c.Name, Subtitle: c.Slug, DeletedAt: c.DeletedAt,
			RestoreBlocker: blocker, PurgeBlocker: blockerIf(c.InUse, trash.CodeEntityInUse),
		}
		if c.ParentName != nil {
			entry.ParentLabel = *c.ParentName
		}
		entries[i] = entry
	}
	return entries, nil
}

func (b categoryBin) Count(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	return b.courses.CountDeletedCategories(ctx, tx, pattern)
}

func (b categoryBin) DeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	return b.courses.ListCategoriesDeletedBefore(ctx, tx, cutoff, limit)
}

func (b categoryBin) Restore(ctx context.Context, _, id uuid.UUID) error {
	return b.courses.RestoreDeletedCategory(ctx, id)
}

func (b categoryBin) Lock(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	return b.courses.LockDeletedCategoryInTx(ctx, tx, id)
}

func (b categoryBin) Purge(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return b.courses.PurgeCategoryInTx(ctx, tx, id)
}

// ---- accounts ----

type userBin struct {
	users   TrashUsers
	authors []Authors
}

// creatorsOf names the course module's Creators as Authors.
type creatorsOf struct{ courses TrashCourses }

func (c creatorsOf) Authors(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	return c.courses.Creators(ctx, tx, userIDs)
}

func (b userBin) List(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]trash.Entry, error) {
	found, err := b.users.ListDeletedUsers(ctx, tx, pattern, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("api.userBin.List: %w", err)
	}
	ids := make([]uuid.UUID, len(found))
	for i, u := range found {
		ids[i] = u.ID
	}
	inUse := make(map[uuid.UUID]bool)
	for _, authors := range b.authors {
		named, err := authors.Authors(ctx, tx, ids)
		if err != nil {
			return nil, fmt.Errorf("api.userBin.List: %w", err)
		}
		for _, id := range named {
			inUse[id] = true
		}
	}
	entries := make([]trash.Entry, len(found))
	for i, u := range found {
		title := strings.TrimSpace(u.FullName)
		if title == "" {
			title = u.Username
		}
		blocker := blockerIf(u.UsernameTaken, trash.CodeUsernameConflict)
		if u.EmailTaken {
			blocker = trash.CodeEmailConflict
		}
		entries[i] = trash.Entry{
			ID: u.ID, Title: title, Subtitle: u.Email + " · " + u.Username, DeletedAt: u.DeletedAt,
			RestoreBlocker: blocker, PurgeBlocker: blockerIf(inUse[u.ID], trash.CodeEntityInUse),
		}
	}
	return entries, nil
}

func (b userBin) Count(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	return b.users.CountDeletedUsers(ctx, tx, pattern)
}

func (b userBin) DeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	return b.users.ListUsersDeletedBefore(ctx, tx, cutoff, limit)
}

func (b userBin) Restore(ctx context.Context, _, id uuid.UUID) error {
	return b.users.RestoreDeletedUser(ctx, id)
}

func (b userBin) Lock(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	return b.users.LockDeletedUserInTx(ctx, tx, id)
}

func (b userBin) Purge(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return b.users.PurgeUserInTx(ctx, tx, id)
}

// ---- files ----

type trashScope struct {
	activities TrashActivities
}

func (s trashScope) ScopeActivities(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.ScopedActivity, error) {
	found, err := s.activities.ScopeActivities(ctx, tx, scope.ActivityIDs, scope.SectionIDs, scope.CourseIDs)
	if err != nil {
		return nil, fmt.Errorf("api.trashScope: %w", err)
	}
	scoped := make([]trash.ScopedActivity, len(found))
	for i, a := range found {
		scoped[i] = trash.ScopedActivity{ID: a.ID, CourseID: a.CourseID, SectionID: a.SectionID}
	}
	return scoped, nil
}

type courseImageFiles struct{ courses TrashCourses }

func (s courseImageFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	images, err := s.courses.CourseImages(ctx, tx, scope.CourseIDs)
	if err != nil {
		return nil, fmt.Errorf("api.courseImageFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(images))
	for i, image := range images {
		files[i] = trash.StoredFile{Key: image.Key, CourseID: image.CourseID}
	}
	return files, nil
}

type certificateFiles struct{ certificates TrashCertificates }

func (s certificateFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	backgrounds, err := s.certificates.Backgrounds(ctx, tx, scope.CourseIDs)
	if err != nil {
		return nil, fmt.Errorf("api.certificateFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(backgrounds))
	for i, background := range backgrounds {
		files[i] = trash.StoredFile{Key: background.Key, CourseID: background.CourseID}
	}
	return files, nil
}

type activityFiles struct{ activities TrashActivities }

func (s activityFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	if len(scope.ActivityIDs) == 0 && len(scope.SectionIDs) == 0 && len(scope.CourseIDs) == 0 {
		return nil, nil
	}
	found, err := s.activities.ScopeFiles(ctx, tx, scope.ActivityIDs, scope.SectionIDs, scope.CourseIDs)
	if err != nil {
		return nil, fmt.Errorf("api.activityFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(found))
	for i, f := range found {
		files[i] = trash.StoredFile{
			Key: f.Key, Size: f.Size, CourseID: f.CourseID, SectionID: f.SectionID, ActivityID: f.ActivityID,
		}
	}
	return files, nil
}

type submissionFiles struct{ submissions TrashSubmissions }

func (s submissionFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	found, err := s.submissions.ScopeFiles(ctx, tx, scope.ActivityIDs, scope.UserIDs)
	if err != nil {
		return nil, fmt.Errorf("api.submissionFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(found))
	for i, f := range found {
		files[i] = trash.StoredFile{Key: f.Key, Size: f.Size, ActivityID: f.AssignmentID, UserID: f.UserID}
	}
	return files, nil
}

type workshopFiles struct{ workshops TrashWorkshops }

func (s workshopFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	found, err := s.workshops.ScopeFiles(ctx, tx, scope.ActivityIDs, scope.UserIDs)
	if err != nil {
		return nil, fmt.Errorf("api.workshopFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(found))
	for i, f := range found {
		files[i] = trash.StoredFile{Key: f.Key, Size: f.Size, ActivityID: f.ActivityID, UserID: f.AuthorID}
	}
	return files, nil
}

type databaseFiles struct{ databases TrashDatabases }

func (s databaseFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	found, err := s.databases.ScopeFiles(ctx, tx, scope.ActivityIDs, scope.UserIDs)
	if err != nil {
		return nil, fmt.Errorf("api.databaseFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(found))
	for i, f := range found {
		files[i] = trash.StoredFile{Key: f.Key, Size: f.Size, ActivityID: f.ActivityID, UserID: f.AuthorID}
	}
	return files, nil
}

type imscpFiles struct{ packages TrashImscp }

// Files reports packages by activity only: they belong to the course, not to
// the teacher who uploaded them.
func (s imscpFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	found, err := s.packages.ScopeFiles(ctx, tx, scope.ActivityIDs)
	if err != nil {
		return nil, fmt.Errorf("api.imscpFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(found))
	for i, f := range found {
		files[i] = trash.StoredFile{Key: f.File.Key, Size: f.File.Size, ActivityID: f.ActivityID}
	}
	return files, nil
}

type scormFiles struct{ packages TrashScorm }

// Files reports packages by activity only, like imscpFiles.
func (s scormFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	found, err := s.packages.ScopeFiles(ctx, tx, scope.ActivityIDs)
	if err != nil {
		return nil, fmt.Errorf("api.scormFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(found))
	for i, f := range found {
		files[i] = trash.StoredFile{Key: f.File.Key, Size: f.File.Size, ActivityID: f.ActivityID}
	}
	return files, nil
}

type h5pFiles struct{ packages TrashH5p }

// Files reports packages by activity only, like imscpFiles.
func (s h5pFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	found, err := s.packages.ScopeFiles(ctx, tx, scope.ActivityIDs)
	if err != nil {
		return nil, fmt.Errorf("api.h5pFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(found))
	for i, f := range found {
		files[i] = trash.StoredFile{Key: f.File.Key, Size: f.File.Size, ActivityID: f.ActivityID}
	}
	return files, nil
}

type avatarFiles struct{ users TrashUsers }

func (s avatarFiles) Files(ctx context.Context, tx pgx.Tx, scope trash.Scope) ([]trash.StoredFile, error) {
	avatars, err := s.users.AvatarFiles(ctx, tx, scope.UserIDs)
	if err != nil {
		return nil, fmt.Errorf("api.avatarFiles: %w", err)
	}
	files := make([]trash.StoredFile, len(avatars))
	for i, avatar := range avatars {
		files[i] = trash.StoredFile{Key: avatar.Key, UserID: avatar.UserID}
	}
	return files, nil
}
