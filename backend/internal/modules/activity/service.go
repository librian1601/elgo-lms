package activity

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// cleanupTimeout bounds the removal of an upload whose activity was not saved.
const cleanupTimeout = 10 * time.Second

// Querier is the persistence the service needs.
type Querier interface {
	HierarchyReader

	GetActivity(ctx context.Context, id uuid.UUID) (Activity, error)
	LockActivity(ctx context.Context, id uuid.UUID) (Activity, error)
	ListCourseActivities(ctx context.Context, courseID uuid.UUID) ([]Activity, error)
	ListCourseResources(ctx context.Context, courseID uuid.UUID) ([]Resource, error)
	// ListSectionActivities returns them in position order.
	ListSectionActivities(ctx context.Context, sectionID uuid.UUID) ([]Activity, error)
	GetResource(ctx context.Context, activityID uuid.UUID) (Resource, error)
	GetPage(ctx context.Context, activityID uuid.UUID) (Page, error)

	// LockPlacement keeps an activity in its section until commit. Take it
	// before LockSection; lockPlaced takes both in the right order.
	LockPlacement(ctx context.Context, activityID uuid.UUID) error
	// LockSection serializes the ordering of a section's activities until commit.
	LockSection(ctx context.Context, sectionID uuid.UUID) error
	// LockLiveSection returns apperr.ErrNotFound unless the section of the
	// course is live, and keeps it from being deleted until commit. It works
	// inside InTx only.
	LockLiveSection(ctx context.Context, courseID, sectionID uuid.UUID) error
	// CreateActivity appends the activity after the others of its section.
	CreateActivity(ctx context.Context, activity Activity) (Activity, error)
	CreateResource(ctx context.Context, resource Resource) (Resource, error)
	CreatePage(ctx context.Context, page Page) (Page, error)
	UpdateActivity(ctx context.Context, activity Activity) (Activity, error)
	UpdateResourceURL(ctx context.Context, activityID uuid.UUID, externalURL string) (Resource, error)
	UpdatePage(ctx context.Context, page Page) (Page, error)
	SoftDeleteActivity(ctx context.Context, id uuid.UUID) error
	CloseActivityGap(ctx context.Context, sectionID uuid.UUID, removedPosition int32) error
	ReorderActivities(ctx context.Context, sectionID uuid.UUID, activityIDs []uuid.UUID) error
	// PlaceActivity puts the activity into a section. The caller holds
	// LockSection on the old and the new one, and renumbers both.
	PlaceActivity(ctx context.Context, id, sectionID uuid.UUID, position int32) error

	// GetDeletedActivity and LockDeletedActivity return apperr.ErrNotFound
	// unless the activity exists and is deleted.
	GetDeletedActivity(ctx context.Context, id uuid.UUID) (Activity, error)
	LockDeletedActivity(ctx context.Context, id uuid.UUID) (Activity, error)
	// RestoreActivity undeletes the activity at the end of its section. The
	// caller holds LockSection.
	RestoreActivity(ctx context.Context, id, sectionID uuid.UUID) (Activity, error)

	ListStarredActivityModules(ctx context.Context, userID uuid.UUID) ([]string, error)
	StarActivityModule(ctx context.Context, userID uuid.UUID, moduleType string) error
	UnstarActivityModule(ctx context.Context, userID uuid.UUID, moduleType string) error

	CreateTextMedia(ctx context.Context, tm TextMedia) (TextMedia, error)
	GetTextMedia(ctx context.Context, activityID uuid.UUID) (TextMedia, error)
	ListCourseTextMedia(ctx context.Context, courseID uuid.UUID) ([]TextMedia, error)
	UpdateTextMedia(ctx context.Context, tm TextMedia) (TextMedia, error)

	LockFolder(ctx context.Context, activityID uuid.UUID) error
	CreateFolderFile(ctx context.Context, file FolderFile) (FolderFile, error)
	ListFolderFiles(ctx context.Context, activityID uuid.UUID) ([]FolderFile, error)
	DeleteFolderFile(ctx context.Context, activityID, fileID uuid.UUID) (FolderFile, error)
	CloseFolderFileGap(ctx context.Context, activityID uuid.UUID, removedPosition int32) error
	ReorderFolderFiles(ctx context.Context, activityID uuid.UUID, fileIDs []uuid.UUID) error

	LockBook(ctx context.Context, activityID uuid.UUID) error
	CreateBookChapter(ctx context.Context, ch BookChapter) (BookChapter, error)
	ListBookChapters(ctx context.Context, activityID uuid.UUID) ([]BookChapter, error)
	LockBookChapter(ctx context.Context, activityID, chapterID uuid.UUID) (BookChapter, error)
	UpdateBookChapter(ctx context.Context, ch BookChapter) (BookChapter, error)
	DeleteBookChapter(ctx context.Context, activityID, chapterID uuid.UUID) (BookChapter, error)
	CloseBookChapterGap(ctx context.Context, activityID uuid.UUID, removedPosition int32) error
	ReorderBookChapters(ctx context.Context, activityID uuid.UUID, chapterIDs []uuid.UUID) error

	CreateCourseMedia(ctx context.Context, media CourseMedia) (CourseMedia, error)
	GetCourseMediaByFilename(ctx context.Context, filename string) (CourseMedia, error)
	DeleteCourseMedia(ctx context.Context, id uuid.UUID) (string, error)
}

// Store is a Querier that can also run transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
}

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
	Scopes(ctx context.Context, userID uuid.UUID, capability string) ([]rbac.ContextRef, error)
}

// Courses answers for the course module, which owns courses and sections.
type Courses interface {
	// CourseSections returns every section of a course, hidden ones included. It
	// returns apperr.ErrNotFound for unknown and deleted courses.
	CourseSections(ctx context.Context, courseID uuid.UUID) ([]Section, error)
	// CourseMaxUploadBytes returns the course's maximum upload size in bytes.
	CourseMaxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error)
	// IsCourseOpen reports whether a live course is published, public, and visible.
	IsCourseOpen(ctx context.Context, courseID uuid.UUID) (bool, error)
}

// Files is the part of storage.Store this module uses.
type Files interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (storage.ObjectInfo, error)
	Open(ctx context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error)
	Delete(ctx context.Context, key string) error
	SignDownloadURL(key string, filename string, ttl time.Duration) (string, error)
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// PrerequisiteGuard checks whether a non-managing learner has completed all
// prerequisites for an activity before opening its content.
type PrerequisiteGuard interface {
	CheckAccess(ctx context.Context, userID, courseID, activityID uuid.UUID) error
}

// Service holds the activity business rules and permission checks.
type Service struct {
	store      Store
	authorizer Authorizer
	resolver   rbac.ContextResolver
	courses    Courses
	files      Files
	publisher  Publisher
	prereqs    PrerequisiteGuard
	registry   *Registry
	logger     *slog.Logger
	now        func() time.Time
}

// SetPrerequisiteGuard registers the optional completion prerequisite guard
// evaluated for non-managing participants inside View.
func (s *Service) SetPrerequisiteGuard(guard PrerequisiteGuard) {
	s.prereqs = guard
}

// NewService creates a Service using DefaultRegistry. resolver is the one the
// authorizer uses.
func NewService(store Store, authorizer Authorizer, resolver rbac.ContextResolver, courses Courses, files Files, publisher Publisher, logger *slog.Logger) *Service {
	return NewServiceWithRegistry(store, authorizer, resolver, courses, files, publisher, DefaultRegistry(), logger)
}

// NewServiceWithRegistry creates a Service backed by an explicit Activity
// Registry. If registry is nil, DefaultRegistry is used.
func NewServiceWithRegistry(store Store, authorizer Authorizer, resolver rbac.ContextResolver, courses Courses, files Files, publisher Publisher, registry *Registry, logger *slog.Logger) *Service {
	if registry == nil {
		registry = DefaultRegistry()
	}
	return &Service{
		store: store, authorizer: authorizer, resolver: resolver, courses: courses,
		files: files, publisher: publisher, registry: registry, logger: logger, now: time.Now,
	}
}

// ---- permissions ----

// access reports what a user may do with the content in a course or activity
// context. Content is for participants and staff only: an open course shows its
// syllabus to anyone, but not its materials, or an enrolment key would protect
// nothing.
func (s *Service) access(ctx context.Context, userID, courseID uuid.UUID, target rbac.ContextRef) (manage, read bool, err error) {
	manage, err = s.authorizer.Can(ctx, userID, CapActivityManage, target.Type, &target.ID)
	if err != nil || manage {
		return manage, manage, err
	}
	read, err = s.authorizer.Can(ctx, userID, CapCourseEdit, rbac.ContextCourse, &courseID)
	if err != nil || read {
		return false, read, err
	}
	read, err = s.holdsBelowSystem(ctx, userID, CapActivityRead, target)
	return false, read, err
}

// holdsBelowSystem reports whether a grant of the capability in a category,
// course or activity covers the target. System-wide grants do not count: the
// student role carries activity:read, and a student assigned at system level must
// not read every course. Staff are covered by activity:manage and course:edit.
func (s *Service) holdsBelowSystem(ctx context.Context, userID uuid.UUID, capability string, target rbac.ContextRef) (bool, error) {
	scopes, err := s.authorizer.Scopes(ctx, userID, capability)
	if err != nil {
		return false, err
	}
	scopes = slices.DeleteFunc(slices.Clone(scopes), func(scope rbac.ContextRef) bool {
		return scope.Type == rbac.ContextSystem
	})
	if len(scopes) == 0 {
		return false, nil
	}
	if slices.Contains(scopes, target) {
		return true, nil
	}
	ancestors, err := s.resolver.ResolveAncestors(ctx, target.Type, target.ID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(ancestors, func(ancestor rbac.ContextRef) bool {
		return slices.Contains(scopes, ancestor)
	}), nil
}

func (s *Service) requireManage(ctx context.Context, userID uuid.UUID, contextType rbac.ContextType, contextID uuid.UUID) error {
	allowed, err := s.authorizer.Can(ctx, userID, CapActivityManage, contextType, &contextID)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("activity: missing %s: %w", CapActivityManage, apperr.ErrForbidden)
	}
	return nil
}

// section returns the section of a live course.
func (s *Service) section(ctx context.Context, courseID, sectionID uuid.UUID) (Section, error) {
	sections, err := s.courses.CourseSections(ctx, courseID)
	if err != nil {
		return Section{}, err
	}
	i := slices.IndexFunc(sections, func(section Section) bool { return section.ID == sectionID })
	if i < 0 {
		return Section{}, fmt.Errorf("activity: section: %w", apperr.ErrNotFound)
	}
	return sections[i], nil
}

// AuthorizeSection checks that the user may manage the activities of a section.
// Handlers call it before accepting a large body.
func (s *Service) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	sections, err := s.courses.CourseSections(ctx, courseID)
	if err != nil {
		return fmt.Errorf("activity.AuthorizeSection: %w", err)
	}
	if err = s.requireManage(ctx, actorID, rbac.ContextCourse, courseID); err != nil {
		return fmt.Errorf("activity.AuthorizeSection: %w", err)
	}
	if !slices.ContainsFunc(sections, func(section Section) bool { return section.ID == sectionID }) {
		return fmt.Errorf("activity.AuthorizeSection: section: %w", apperr.ErrNotFound)
	}
	return nil
}

// manageable loads an activity of a live course for a user who may manage it.
func (s *Service) manageable(ctx context.Context, actorID, activityID uuid.UUID) (Activity, error) {
	activity, err := s.store.GetActivity(ctx, activityID)
	if err != nil {
		return Activity{}, err
	}
	if _, err = s.section(ctx, activity.CourseID, activity.SectionID); err != nil {
		return Activity{}, err
	}
	if err = s.requireManage(ctx, actorID, rbac.ContextActivity, activity.ID); err != nil {
		return Activity{}, err
	}
	return activity, nil
}

// ---- for modules that add a kind of activity ----

// Find returns a live activity of a live course, without checking permissions.
func (s *Service) Find(ctx context.Context, activityID uuid.UUID) (Activity, error) {
	activity, _, err := s.find(ctx, activityID)
	if err != nil {
		return Activity{}, fmt.Errorf("activity.Find: %w", err)
	}
	return activity, nil
}

func (s *Service) find(ctx context.Context, activityID uuid.UUID) (Activity, Section, error) {
	activity, err := s.store.GetActivity(ctx, activityID)
	if err != nil {
		return Activity{}, Section{}, err
	}
	section, err := s.section(ctx, activity.CourseID, activity.SectionID)
	if err != nil {
		return Activity{}, Section{}, err
	}
	return activity, section, nil
}

// View returns an activity the user may read, and whether they may manage it. It
// is an apperr.ErrNotFound if it is hidden from them.
func (s *Service) View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error) {
	activity, section, err := s.find(ctx, activityID)
	if err != nil {
		return Activity{}, false, fmt.Errorf("activity.View: %w", err)
	}
	manage, read, err := s.access(ctx, userID, activity.CourseID, rbac.ContextRef{Type: rbac.ContextActivity, ID: activity.ID})
	if err != nil {
		return Activity{}, false, fmt.Errorf("activity.View: %w", err)
	}
	if !read {
		return Activity{}, false, fmt.Errorf("activity.View: %w", apperr.ErrForbidden)
	}
	if !manage && (!activity.IsVisible || !section.IsVisible) {
		return Activity{}, false, fmt.Errorf("activity.View: hidden: %w", apperr.ErrNotFound)
	}
	if !manage && s.prereqs != nil {
		if err = s.prereqs.CheckAccess(ctx, userID, activity.CourseID, activity.ID); err != nil {
			return Activity{}, false, fmt.Errorf("activity.View: %w", err)
		}
	}
	return activity, manage, nil
}

// CourseActivities returns all non-deleted activities of courseID without
// permission filtering, for internal cross-module adapters such as completion.
func (s *Service) CourseActivities(ctx context.Context, courseID uuid.UUID) ([]Activity, error) {
	activities, err := s.store.ListCourseActivities(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("activity.CourseActivities: %w", err)
	}
	return activities, nil
}

// AnnounceCreated publishes activity.created for an activity another module
// added. Call it after the commit.
func (s *Service) AnnounceCreated(ctx context.Context, activity Activity, actorID uuid.UUID) {
	s.publish(ctx, ActivityCreated{s.change(activity, actorID)})
}

// AnnounceUpdated is AnnounceCreated for activity.updated.
func (s *Service) AnnounceUpdated(ctx context.Context, activity Activity, actorID uuid.UUID) {
	s.publish(ctx, ActivityUpdated{s.change(activity, actorID)})
}

// ---- reading ----

// ListActivities returns the activities of a course, ordered by section and then
// position. Callers who cannot manage them do not get the hidden ones, nor those
// of hidden sections.
func (s *Service) ListActivities(ctx context.Context, userID, courseID uuid.UUID) ([]Item, error) {
	sections, err := s.courses.CourseSections(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("activity.ListActivities: %w", err)
	}
	manage, read, err := s.access(ctx, userID, courseID, rbac.ContextRef{Type: rbac.ContextCourse, ID: courseID})
	if err != nil {
		return nil, fmt.Errorf("activity.ListActivities: %w", err)
	}
	if !read {
		return nil, fmt.Errorf("activity.ListActivities: %w", apperr.ErrForbidden)
	}
	activities, err := s.store.ListCourseActivities(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("activity.ListActivities: %w", err)
	}
	items, err := s.items(ctx, courseID, activities)
	if err != nil {
		return nil, fmt.Errorf("activity.ListActivities: %w", err)
	}

	bySection := make(map[uuid.UUID]Section, len(sections))
	for _, section := range sections {
		bySection[section.ID] = section
	}
	items = slices.DeleteFunc(items, func(item Item) bool {
		section, ok := bySection[item.SectionID]
		return !ok || (!manage && (!item.IsVisible || !section.IsVisible))
	})
	// Stable: activities stay in position order inside their section.
	slices.SortStableFunc(items, func(a, b Item) int {
		return int(bySection[a.SectionID].Position - bySection[b.SectionID].Position)
	})
	return items, nil
}

// items adds the resource and inline text_media details to a list of activities
// of one course.
func (s *Service) items(ctx context.Context, courseID uuid.UUID, activities []Activity) ([]Item, error) {
	resources, err := s.store.ListCourseResources(ctx, courseID)
	if err != nil {
		return nil, err
	}
	byActivity := make(map[uuid.UUID]Resource, len(resources))
	for _, resource := range resources {
		byActivity[resource.ActivityID] = resource
	}
	textMedias, err := s.store.ListCourseTextMedia(ctx, courseID)
	if err != nil {
		return nil, err
	}
	textMediaByActivity := make(map[uuid.UUID]TextMedia, len(textMedias))
	for _, tm := range textMedias {
		textMediaByActivity[tm.ActivityID] = tm
	}
	items := make([]Item, len(activities))
	for i, activity := range activities {
		items[i] = Item{Activity: activity}
		if resource, ok := byActivity[activity.ID]; ok {
			items[i].Resource = &resource
		}
		if tm, ok := textMediaByActivity[activity.ID]; ok {
			items[i].TextMedia = &tm
		}
	}
	return items, nil
}

// GetActivity returns one activity with its content.
func (s *Service) GetActivity(ctx context.Context, userID, activityID uuid.UUID) (Detail, error) {
	activity, manage, err := s.View(ctx, userID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("activity.GetActivity: %w", err)
	}
	detail, err := content(ctx, s.store, activity)
	if err != nil {
		return Detail{}, fmt.Errorf("activity.GetActivity: %w", err)
	}
	if err = s.hydrateDetail(ctx, &detail, manage); err != nil {
		return Detail{}, fmt.Errorf("activity.GetActivity: %w", err)
	}
	return detail, nil
}

func (s *Service) hydrateDetail(ctx context.Context, detail *Detail, manage bool) error {
	if err := s.sign(detail); err != nil {
		return err
	}
	switch detail.Kind {
	case KindFolder:
		files, err := s.store.ListFolderFiles(ctx, detail.ID)
		if err != nil {
			return err
		}
		signed, err := s.signFolderFiles(files)
		if err != nil {
			return err
		}
		detail.FolderFiles = signed
	case KindBook:
		chapters, err := s.store.ListBookChapters(ctx, detail.ID)
		if err != nil {
			return err
		}
		detail.BookChapters = visibleChapters(chapters, manage)
	}
	return nil
}

// content loads the detail row that belongs to the kind.
func content(ctx context.Context, q Querier, activity Activity) (Detail, error) {
	detail := Detail{Activity: activity}
	switch activity.Kind {
	case KindResource:
		resource, err := q.GetResource(ctx, activity.ID)
		if err != nil {
			return Detail{}, err
		}
		detail.Resource = &resource
	case KindPage:
		page, err := q.GetPage(ctx, activity.ID)
		if err != nil {
			return Detail{}, err
		}
		detail.Page = &page
	case KindTextMedia:
		tm, err := q.GetTextMedia(ctx, activity.ID)
		if err != nil {
			return Detail{}, err
		}
		detail.TextMedia = &tm
	}
	return detail, nil
}

// sign adds a download URL to a file resource. Call it only after the caller was
// allowed to read the activity: the URL works without further checks.
func (s *Service) sign(detail *Detail) error {
	resource := detail.Resource
	if resource == nil || resource.Type != ResourceFile || resource.StorageKey == nil || resource.FileName == nil {
		return nil
	}
	url, err := s.files.SignDownloadURL(*resource.StorageKey, *resource.FileName, DownloadTTL)
	if err != nil {
		return err
	}
	detail.DownloadURL = url
	detail.DownloadExpiresAt = s.now().Add(DownloadTTL).UTC()
	return nil
}

// ---- writing ----

// CreateActivity appends a page or a link to a section.
func (s *Service) CreateActivity(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewActivity) (Detail, error) {
	activity, err := normalizeActivity(Activity{
		CourseID: courseID, SectionID: sectionID, Kind: input.Kind, Title: input.Title,
		Summary: input.Summary, IsVisible: input.IsVisible, CreatedBy: actorID,
	})
	if err != nil {
		return Detail{}, err
	}

	var page *Page
	var resource *Resource
	var textMedia *TextMedia
	switch input.Kind {
	case KindPage:
		if !s.registry.IsAvailable(ModuleTypePage) {
			return Detail{}, apperr.Invalid("kind", "activity module is not available")
		}
		if input.ExternalURL != nil {
			return Detail{}, apperr.Invalid("external_url", "does not apply to a page")
		}
		normalized, pageErr := normalizePage(Page{
			Format: valueOr(input.Format, FormatMarkdown), Body: valueOr(input.Body, ""),
		})
		if pageErr != nil {
			return Detail{}, pageErr
		}
		page = &normalized
	case KindResource:
		if !s.registry.IsAvailable(ModuleTypeURL) {
			return Detail{}, apperr.Invalid("kind", "activity module is not available")
		}
		if input.Format != nil || input.Body != nil {
			return Detail{}, apperr.Invalid("body", "does not apply to a resource")
		}
		link, linkErr := externalURL(valueOr(input.ExternalURL, ""))
		if linkErr != nil {
			return Detail{}, linkErr
		}
		resource = &Resource{Type: ResourceURL, ExternalURL: &link}
	case KindTextMedia:
		if !s.registry.IsAvailable(ModuleTypeTextMedia) {
			return Detail{}, apperr.Invalid("kind", "activity module is not available")
		}
		if input.ExternalURL != nil {
			return Detail{}, apperr.Invalid("external_url", "does not apply to a text_media activity")
		}
		if input.Format != nil {
			return Detail{}, apperr.Invalid("content_format", "does not apply to a text_media activity")
		}
		rawBody := valueOr(input.Body, "")
		if bodyErr := prose("body", rawBody, maxBodyLen); bodyErr != nil {
			return Detail{}, bodyErr
		}
		textMedia = &TextMedia{ContentHTML: sanitize.HTML(rawBody)}
	case KindFolder:
		if !s.registry.IsAvailable(ModuleTypeFolder) {
			return Detail{}, apperr.Invalid("kind", "activity module is not available")
		}
		if input.ExternalURL != nil {
			return Detail{}, apperr.Invalid("external_url", "does not apply to a folder")
		}
		if input.Format != nil || input.Body != nil {
			return Detail{}, apperr.Invalid("body", "does not apply to a folder")
		}
	case KindBook:
		if !s.registry.IsAvailable(ModuleTypeBook) {
			return Detail{}, apperr.Invalid("kind", "activity module is not available")
		}
		if input.ExternalURL != nil {
			return Detail{}, apperr.Invalid("external_url", "does not apply to a book")
		}
		if input.Format != nil || input.Body != nil {
			return Detail{}, apperr.Invalid("body", "does not apply to a book")
		}
	default:
		return Detail{}, apperr.Invalid("kind", "must be page, resource, text_media, folder or book")
	}

	if err = s.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Detail{}, fmt.Errorf("activity.CreateActivity: %w", err)
	}
	if activity.ID, err = uuid.NewV7(); err != nil {
		return Detail{}, fmt.Errorf("activity.CreateActivity: %w", err)
	}
	var detail Detail
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		detail, txErr = insert(ctx, q, activity, resource, page, textMedia)
		return txErr
	})
	if err != nil {
		return Detail{}, fmt.Errorf("activity.CreateActivity: %w", err)
	}
	if detail.Kind == KindFolder {
		detail.FolderFiles = []FolderFileItem{}
	}
	if detail.Kind == KindBook {
		detail.BookChapters = []BookChapter{}
	}
	s.publish(ctx, ActivityCreated{s.change(detail.Activity, actorID)})
	return detail, nil
}

// insert writes an activity and its detail inside a transaction. The section
// was checked before the transaction began, so it is checked again under lock:
// it may have been deleted since.
func insert(ctx context.Context, q Querier, activity Activity, resource *Resource, page *Page, textMedia *TextMedia) (Detail, error) {
	if err := q.LockSection(ctx, activity.SectionID); err != nil {
		return Detail{}, err
	}
	if err := q.LockLiveSection(ctx, activity.CourseID, activity.SectionID); err != nil {
		return Detail{}, err
	}
	created, err := q.CreateActivity(ctx, activity)
	if err != nil {
		return Detail{}, err
	}
	detail := Detail{Activity: created}
	if resource != nil {
		row := *resource
		row.ActivityID = created.ID
		if row, err = q.CreateResource(ctx, row); err != nil {
			return Detail{}, err
		}
		detail.Resource = &row
	}
	if page != nil {
		row := *page
		row.ActivityID = created.ID
		if row, err = q.CreatePage(ctx, row); err != nil {
			return Detail{}, err
		}
		detail.Page = &row
	}
	if textMedia != nil {
		row := *textMedia
		row.ActivityID = created.ID
		if row, err = q.CreateTextMedia(ctx, row); err != nil {
			return Detail{}, err
		}
		detail.TextMedia = &row
	}
	return detail, nil
}

// CreateFileActivity stores a file and appends it to a section. The file is
// written first, so a saved activity always has its file, and removed again if
// the activity cannot be saved.
func (s *Service) CreateFileActivity(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewFile) (Detail, error) {
	if !s.registry.IsAvailable(ModuleTypeFile) {
		return Detail{}, apperr.Invalid("kind", "activity module is not available")
	}
	activity, err := normalizeActivity(Activity{
		CourseID: courseID, SectionID: sectionID, Kind: KindResource, Title: input.Title,
		Summary: input.Summary, IsVisible: input.IsVisible, CreatedBy: actorID,
	})
	if err != nil {
		return Detail{}, err
	}
	filename := storage.SanitizeFilename(input.FileName)
	switch {
	case filename == "":
		return Detail{}, apperr.Invalid("file", "needs a file name")
	case input.Size <= 0:
		return Detail{}, apperr.Invalid("file", "is empty")
	case input.Size > MaxFileSize:
		return Detail{}, apperr.Invalid("file", "must not be larger than 25 MiB")
	}
	if err = s.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Detail{}, fmt.Errorf("activity.CreateFileActivity: %w", err)
	}
	courseLimit, err := s.courses.CourseMaxUploadBytes(ctx, courseID)
	if err != nil {
		return Detail{}, fmt.Errorf("activity.CreateFileActivity: %w", err)
	}
	if courseLimit > 0 && input.Size > min(MaxFileSize, courseLimit) {
		return Detail{}, apperr.Invalid("file", "is larger than this course allows")
	}
	if activity.ID, err = uuid.NewV7(); err != nil {
		return Detail{}, fmt.Errorf("activity.CreateFileActivity: %w", err)
	}

	// The key is built from identifiers only; the file name stays in the database.
	key := fmt.Sprintf("courses/%s/activities/%s/%s", courseID, activity.ID, uuid.NewString())
	contentType := storage.ContentType(input.ContentType, filename)
	if _, err = s.files.Put(ctx, key, input.Content, input.Size, contentType); err != nil {
		return Detail{}, fmt.Errorf("activity.CreateFileActivity: %w", err)
	}
	size := input.Size
	resource := &Resource{
		Type: ResourceFile, StorageKey: &key, FileName: &filename, MimeType: &contentType, FileSize: &size,
	}

	var detail Detail
	committing := false
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		detail, txErr = insert(ctx, q, activity, resource, nil, nil)
		committing = txErr == nil
		return txErr
	})
	if err != nil {
		s.discardUpload(ctx, activity.ID, key, committing)
		return Detail{}, fmt.Errorf("activity.CreateFileActivity: %w", err)
	}

	s.publish(ctx, ActivityCreated{s.change(detail.Activity, actorID)})
	if err = s.sign(&detail); err != nil {
		return Detail{}, fmt.Errorf("activity.CreateFileActivity: %w", err)
	}
	return detail, nil
}

// discardUpload removes the file of an activity that was not saved. If the
// commit itself failed it may still have reached the database, so the file is
// kept unless the activity is known to be absent.
func (s *Service) discardUpload(ctx context.Context, activityID uuid.UUID, key string, committing bool) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()

	if committing {
		if _, err := s.store.GetActivity(cleanupCtx, activityID); !errors.Is(err, apperr.ErrNotFound) {
			s.logger.ErrorContext(ctx, "keeping upload after an uncertain commit",
				slog.String("storage_key", key), slog.Any("error", err))
			return
		}
	}
	if err := s.files.Delete(cleanupCtx, key); err != nil {
		s.logger.ErrorContext(ctx, "orphaned upload",
			slog.String("storage_key", key), slog.Any("error", err))
	}
}

// UpdateActivity changes an activity. The file of a file resource cannot be
// replaced: delete the activity and upload a new one.
func (s *Service) UpdateActivity(ctx context.Context, actorID, activityID uuid.UUID, changes Changes) (Detail, error) {
	if _, err := s.manageable(ctx, actorID, activityID); err != nil {
		return Detail{}, fmt.Errorf("activity.UpdateActivity: %w", err)
	}

	var detail Detail
	err := s.store.InTx(ctx, func(q Querier) error {
		activity, err := q.LockActivity(ctx, activityID)
		if err != nil {
			return err
		}
		current, err := content(ctx, q, activity)
		if err != nil {
			return err
		}
		apply(&activity.Title, changes.Title)
		apply(&activity.Summary, changes.Summary)
		apply(&activity.IsVisible, changes.IsVisible)
		if activity, err = normalizeActivity(activity); err != nil {
			return err
		}
		if err = updateContent(ctx, q, &current, changes); err != nil {
			return err
		}
		current.Activity, err = q.UpdateActivity(ctx, activity)
		detail = current
		return err
	})
	if err != nil {
		return Detail{}, fmt.Errorf("activity.UpdateActivity: %w", err)
	}
	s.publish(ctx, ActivityUpdated{s.change(detail.Activity, actorID)})
	if err = s.hydrateDetail(ctx, &detail, true); err != nil {
		return Detail{}, fmt.Errorf("activity.UpdateActivity: %w", err)
	}
	return detail, nil
}

// updateContent applies the changes that belong to one kind of content and
// rejects the others.
func updateContent(ctx context.Context, q Querier, detail *Detail, changes Changes) error {
	if changes.ExternalURL != nil {
		if detail.Resource == nil || detail.Resource.Type != ResourceURL {
			return apperr.Invalid("external_url", "applies to link resources only")
		}
		link, err := externalURL(*changes.ExternalURL)
		if err != nil {
			return err
		}
		resource, err := q.UpdateResourceURL(ctx, detail.ID, link)
		if err != nil {
			return err
		}
		detail.Resource = &resource
	}
	if changes.Format == nil && changes.Body == nil {
		return nil
	}
	if detail.TextMedia != nil {
		if changes.Format != nil {
			return apperr.Invalid("content_format", "does not apply to a text_media activity")
		}
		if changes.Body != nil {
			if err := prose("body", *changes.Body, maxBodyLen); err != nil {
				return err
			}
			tm, err := q.UpdateTextMedia(ctx, TextMedia{
				ActivityID:  detail.ID,
				ContentHTML: sanitize.HTML(*changes.Body),
			})
			if err != nil {
				return err
			}
			detail.TextMedia = &tm
		}
		return nil
	}
	if detail.Page == nil {
		return apperr.Invalid("body", "applies to pages and text_media only")
	}
	page := *detail.Page
	apply(&page.Format, changes.Format)
	apply(&page.Body, changes.Body)
	page, err := normalizePage(page)
	if err != nil {
		return err
	}
	if page, err = q.UpdatePage(ctx, page); err != nil {
		return err
	}
	detail.Page = &page
	return nil
}

// DeleteActivity soft deletes an activity and closes the gap in the ordering.
// The file of a file resource is kept with it.
func (s *Service) DeleteActivity(ctx context.Context, actorID, activityID uuid.UUID) error {
	activity, err := s.manageable(ctx, actorID, activityID)
	if err != nil {
		return fmt.Errorf("activity.DeleteActivity: %w", err)
	}
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		// It may have been moved to another section since it was loaded.
		if _, txErr = lockPlaced(ctx, q, activityID); txErr != nil {
			return txErr
		}
		if activity, txErr = q.LockActivity(ctx, activityID); txErr != nil {
			return txErr
		}
		if txErr = q.SoftDeleteActivity(ctx, activityID); txErr != nil {
			return txErr
		}
		return q.CloseActivityGap(ctx, activity.SectionID, activity.Position)
	})
	if err != nil {
		return fmt.Errorf("activity.DeleteActivity: %w", err)
	}
	s.publish(ctx, ActivityDeleted{s.change(activity, actorID)})
	return nil
}

// ReorderActivities puts the activities of a section in the order of
// activityIDs, which must name each of them exactly once.
func (s *Service) ReorderActivities(ctx context.Context, actorID, courseID, sectionID uuid.UUID, activityIDs []uuid.UUID) ([]Item, error) {
	if err := s.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return nil, fmt.Errorf("activity.ReorderActivities: %w", err)
	}
	var reordered, moved []Activity
	err := s.store.InTx(ctx, func(q Querier) error {
		if err := q.LockSection(ctx, sectionID); err != nil {
			return err
		}
		current, err := q.ListSectionActivities(ctx, sectionID)
		if err != nil {
			return err
		}
		if !isPermutation(current, activityIDs) {
			return apperr.Invalid("activity_ids", "must list every activity of the section exactly once")
		}
		if err = q.ReorderActivities(ctx, sectionID, activityIDs); err != nil {
			return err
		}
		if reordered, err = q.ListSectionActivities(ctx, sectionID); err != nil {
			return err
		}
		for i, activity := range reordered {
			if current[i].ID != activity.ID {
				moved = append(moved, activity)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("activity.ReorderActivities: %w", err)
	}
	for _, activity := range moved {
		s.publish(ctx, ActivityUpdated{s.change(activity, actorID)})
	}
	items, err := s.items(ctx, courseID, reordered)
	if err != nil {
		return nil, fmt.Errorf("activity.ReorderActivities: %w", err)
	}
	return items, nil
}

// isPermutation reports whether ids names every activity exactly once.
func isPermutation(activities []Activity, ids []uuid.UUID) bool {
	if len(activities) != len(ids) {
		return false
	}
	remaining := make(map[uuid.UUID]bool, len(activities))
	for _, activity := range activities {
		remaining[activity.ID] = true
	}
	for _, id := range ids {
		if !remaining[id] {
			return false
		}
		delete(remaining, id)
	}
	return true
}

// ---- activity registry & stars ----

// ListActivityModules returns all available modules from the Activity Registry
// in deterministic order, merged with whether userID has starred each module.
func (s *Service) ListActivityModules(ctx context.Context, userID uuid.UUID) ([]ModuleInfo, error) {
	starred, err := s.store.ListStarredActivityModules(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("activity.ListActivityModules: %w", err)
	}
	starredSet := make(map[string]bool, len(starred))
	for _, moduleType := range starred {
		starredSet[moduleType] = true
	}
	available := s.registry.Available()
	items := make([]ModuleInfo, len(available))
	for i, def := range available {
		items[i] = ModuleInfo{
			ModuleDefinition: def,
			Starred:          starredSet[def.Type],
		}
	}
	return items, nil
}

// StarActivityModule idempotently stars an available activity module for userID.
func (s *Service) StarActivityModule(ctx context.Context, userID uuid.UUID, moduleType string) error {
	if !s.registry.IsAvailable(moduleType) {
		return fmt.Errorf("activity.StarActivityModule: unknown module %q: %w", moduleType, apperr.ErrNotFound)
	}
	if err := s.store.StarActivityModule(ctx, userID, moduleType); err != nil {
		return fmt.Errorf("activity.StarActivityModule: %w", err)
	}
	return nil
}

// UnstarActivityModule idempotently removes an available activity module from
// userID's starred list.
func (s *Service) UnstarActivityModule(ctx context.Context, userID uuid.UUID, moduleType string) error {
	if !s.registry.IsAvailable(moduleType) {
		return fmt.Errorf("activity.UnstarActivityModule: unknown module %q: %w", moduleType, apperr.ErrNotFound)
	}
	if err := s.store.UnstarActivityModule(ctx, userID, moduleType); err != nil {
		return fmt.Errorf("activity.UnstarActivityModule: %w", err)
	}
	return nil
}

// ---- helpers ----

func (s *Service) change(activity Activity, actorID uuid.UUID) Change {
	return Change{
		ActivityID: activity.ID, CourseID: activity.CourseID, SectionID: activity.SectionID,
		Kind: activity.Kind, ActorID: actorID, OccurredAt: s.now().UTC(),
	}
}

// publish is called only after a successful commit. Failures are logged because
// the change itself already happened.
func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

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
