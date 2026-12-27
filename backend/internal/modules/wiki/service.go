package wiki

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// Querier reads wikis, pages, and page versions.
type Querier interface {
	GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ListPages(ctx context.Context, activityID uuid.UUID) ([]Page, error)
	CountPages(ctx context.Context, activityID uuid.UUID) (int, error)
	GetPage(ctx context.Context, activityID, pageID uuid.UUID) (Page, error)
	ListPageVersions(ctx context.Context, pageID uuid.UUID) ([]PageVersion, error)
	GetPageVersion(ctx context.Context, pageID uuid.UUID, versionNumber int) (PageVersion, error)
}

// Tx reads and writes inside one transaction.
type Tx interface {
	Querier
	CreateActivity(ctx context.Context, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
	CreateSettings(ctx context.Context, settings Settings) (Settings, error)
	LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ShareSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	UpdateSettings(ctx context.Context, settings Settings) (Settings, error)
	LockPage(ctx context.Context, activityID, pageID uuid.UUID) (Page, error)
	SlugTaken(ctx context.Context, activityID uuid.UUID, slug string, except uuid.UUID) (bool, error)
	CreatePage(ctx context.Context, page Page) (Page, error)
	UpdatePageVersion(ctx context.Context, activityID, pageID uuid.UUID, title string, versionNumber int) (Page, error)
	SetPageLocked(ctx context.Context, activityID, pageID uuid.UUID, locked bool) (Page, error)
	DeletePage(ctx context.Context, activityID, pageID uuid.UUID) error
	CreatePageVersion(ctx context.Context, version PageVersion) (PageVersion, error)
}

// Store is a Querier that also runs transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Activities answers for the activity module.
type Activities interface {
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error)
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	AnnounceCreated(ctx context.Context, activity Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, activity Activity, actorID uuid.UUID)
}

// Enrolments answers for the course module.
type Enrolments interface {
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// Directory resolves user summaries from iam.
type Directory interface {
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// Publisher publishes domain events after transaction commit.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies are what Service needs. All are required.
type Dependencies struct {
	Store      Store
	Activities Activities
	Enrolments Enrolments
	Directory  Directory
	Publisher  Publisher
	Logger     *slog.Logger
}

// Service implements wiki business rules, concurrency checks, and authorization.
type Service struct {
	store      Store
	activities Activities
	enrolments Enrolments
	directory  Directory
	publisher  Publisher
	logger     *slog.Logger
	now        func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store:      deps.Store,
		activities: deps.Activities,
		enrolments: deps.Enrolments,
		directory:  deps.Directory,
		publisher:  deps.Publisher,
		logger:     deps.Logger,
		now:        time.Now,
	}
}

type access struct {
	member
	activity Activity
	settings Settings
}

func (s *Service) read(ctx context.Context, userID, activityID uuid.UUID) (access, error) {
	act, manage, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return access{}, err
	}
	if act.Kind != KindWiki {
		return access{}, fmt.Errorf("not a wiki: %w", apperr.ErrNotFound)
	}
	settings, err := s.store.GetSettings(ctx, activityID)
	if err != nil {
		return access{}, err
	}
	found := access{member: member{userID: userID, manage: manage}, activity: act, settings: settings}
	if !manage {
		found.enrolled, err = s.enrolments.ActivelyEnrolled(ctx, act.CourseID, userID)
		if err != nil {
			return access{}, err
		}
	}
	return found, nil
}

// CreateWiki adds a wiki activity and its initial home page. Requires activity:manage.
func (s *Service) CreateWiki(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewWiki) (Wiki, error) {
	firstTitle, err := checkFirstPageTitle(input.FirstPageTitle)
	if err != nil {
		return Wiki{}, err
	}
	homeSlug, err := checkSlug("", firstTitle, defaultHomeSlug)
	if err != nil {
		return Wiki{}, err
	}
	if err = s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Wiki{}, fmt.Errorf("wiki.CreateWiki: %w", err)
	}
	activityID, err := uuid.NewV7()
	if err != nil {
		return Wiki{}, fmt.Errorf("wiki.CreateWiki: %w", err)
	}
	homePageID, err := uuid.NewV7()
	if err != nil {
		return Wiki{}, fmt.Errorf("wiki.CreateWiki: %w", err)
	}
	versionID, err := uuid.NewV7()
	if err != nil {
		return Wiki{}, fmt.Errorf("wiki.CreateWiki: %w", err)
	}

	created := access{member: member{userID: actorID, manage: true}}
	var homePage Page
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created.activity, txErr = tx.CreateActivity(ctx, Activity{
			ID:        activityID,
			CourseID:  courseID,
			SectionID: sectionID,
			Kind:      KindWiki,
			Title:     input.Title,
			Summary:   input.Summary,
			IsVisible: input.IsVisible,
			CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		created.settings, txErr = tx.CreateSettings(ctx, Settings{
			ActivityID:     activityID,
			FirstPageTitle: firstTitle,
			Locked:         input.Locked,
		})
		if txErr != nil {
			return txErr
		}
		homePage, txErr = tx.CreatePage(ctx, Page{
			ID:                   homePageID,
			ActivityID:           activityID,
			Slug:                 homeSlug,
			Title:                firstTitle,
			IsHome:               true,
			CurrentVersionNumber: 1,
			Locked:               false,
			CreatedBy:            actorID,
		})
		if txErr != nil {
			return txErr
		}
		_, txErr = tx.CreatePageVersion(ctx, PageVersion{
			ID:            versionID,
			PageID:        homePageID,
			VersionNumber: 1,
			ContentHTML:   "",
			EditSummary:   "",
			AuthorID:      actorID,
		})
		return txErr
	})
	if err != nil {
		return Wiki{}, fmt.Errorf("wiki.CreateWiki: %w", err)
	}
	s.activities.AnnounceCreated(ctx, created.activity, actorID)
	return Wiki{
		Activity:      created.activity,
		Settings:      created.settings,
		HomePageID:    homePage.ID,
		CanCreatePage: created.canCreatePage(created.settings),
		CanManage:     created.manage,
		Pages:         []Page{homePage},
	}, nil
}

// GetWiki returns the wiki settings and all pages (ensuring a home page exists).
func (s *Service) GetWiki(ctx context.Context, userID, activityID uuid.UUID) (Wiki, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Wiki{}, fmt.Errorf("wiki.GetWiki: %w", err)
	}
	return s.wikiView(ctx, found)
}

// UpdateWiki updates wiki settings and activity metadata. Requires activity:manage.
func (s *Service) UpdateWiki(ctx context.Context, actorID, activityID uuid.UUID, changes Changes) (Wiki, error) {
	var nextFirstTitle *string
	if changes.FirstPageTitle != nil {
		checked, err := checkFirstPageTitle(*changes.FirstPageTitle)
		if err != nil {
			return Wiki{}, err
		}
		nextFirstTitle = &checked
	}
	updated, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return Wiki{}, fmt.Errorf("wiki.UpdateWiki: %w", err)
	}
	if !updated.manage {
		return Wiki{}, fmt.Errorf("wiki.UpdateWiki: %w", apperr.ErrForbidden)
	}
	err = s.store.InTx(ctx, func(tx Tx) error {
		settings, txErr := tx.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		updated.activity, txErr = tx.UpdateActivity(ctx, activityID, changes.ActivityChanges)
		if txErr != nil {
			return txErr
		}
		if nextFirstTitle != nil {
			settings.FirstPageTitle = *nextFirstTitle
		}
		if changes.Locked != nil {
			settings.Locked = *changes.Locked
		}
		updated.settings, txErr = tx.UpdateSettings(ctx, settings)
		return txErr
	})
	if err != nil {
		return Wiki{}, fmt.Errorf("wiki.UpdateWiki: %w", err)
	}
	s.activities.AnnounceUpdated(ctx, updated.activity, actorID)
	return s.wikiView(ctx, updated)
}

// CreatePage creates a new wiki page and version 1.
func (s *Service) CreatePage(ctx context.Context, userID, activityID uuid.UUID, input CreatePageInput) (PageView, error) {
	title, err := checkPageTitle(input.Title)
	if err != nil {
		return PageView{}, err
	}
	slug, err := checkSlug(input.Slug, title, defaultPageSlug)
	if err != nil {
		return PageView{}, err
	}
	contentHTML, err := checkPageContent(input.ContentHTML)
	if err != nil {
		return PageView{}, err
	}
	editSummary, err := checkEditSummary(input.EditSummary)
	if err != nil {
		return PageView{}, err
	}
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.CreatePage: %w", err)
	}
	pageID, err := uuid.NewV7()
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.CreatePage: %w", err)
	}
	versionID, err := uuid.NewV7()
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.CreatePage: %w", err)
	}
	now := s.now().UTC()
	var createdPage Page
	var createdVersion PageVersion
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if found.settings, txErr = tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		if txErr = found.checkCreatePage(found.settings); txErr != nil {
			return txErr
		}
		count, txErr := tx.CountPages(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if count >= maxPagesPerWiki {
			return errTooManyPages()
		}
		taken, txErr := tx.SlugTaken(ctx, activityID, slug, uuid.Nil)
		if txErr != nil {
			return txErr
		}
		if taken {
			return errSlugExists()
		}
		createdPage, txErr = tx.CreatePage(ctx, Page{
			ID:                   pageID,
			ActivityID:           activityID,
			Slug:                 slug,
			Title:                title,
			IsHome:               false,
			CurrentVersionNumber: 1,
			Locked:               false,
			CreatedBy:            userID,
		})
		if txErr != nil {
			return txErr
		}
		createdVersion, txErr = tx.CreatePageVersion(ctx, PageVersion{
			ID:            versionID,
			PageID:        pageID,
			VersionNumber: 1,
			ContentHTML:   contentHTML,
			EditSummary:   editSummary,
			AuthorID:      userID,
		})
		return txErr
	})
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.CreatePage: %w", err)
	}
	s.publish(ctx, PageSaved{
		ActivityID:    activityID,
		CourseID:      found.activity.CourseID,
		PageID:        createdPage.ID,
		VersionNumber: createdPage.CurrentVersionNumber,
		AuthorID:      userID,
		OccurredAt:    now,
	})
	return s.pageView(ctx, found, createdPage, createdVersion)
}

// GetPage returns a wiki page along with its latest version content.
func (s *Service) GetPage(ctx context.Context, userID, activityID, pageID uuid.UUID) (PageView, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.GetPage: %w", err)
	}
	page, err := s.store.GetPage(ctx, activityID, pageID)
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.GetPage: %w", err)
	}
	version, err := s.store.GetPageVersion(ctx, page.ID, page.CurrentVersionNumber)
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.GetPage: %w", err)
	}
	return s.pageView(ctx, found, page, version)
}

// UpdatePage saves a new page version using optimistic concurrency (`expected_version`).
func (s *Service) UpdatePage(ctx context.Context, userID, activityID, pageID uuid.UUID, input UpdatePageInput) (PageView, error) {
	if err := checkExpectedVersion(input.ExpectedVersion); err != nil {
		return PageView{}, err
	}
	title, err := checkPageTitle(input.Title)
	if err != nil {
		return PageView{}, err
	}
	contentHTML, err := checkPageContent(input.ContentHTML)
	if err != nil {
		return PageView{}, err
	}
	editSummary, err := checkEditSummary(input.EditSummary)
	if err != nil {
		return PageView{}, err
	}
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.UpdatePage: %w", err)
	}
	versionID, err := uuid.NewV7()
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.UpdatePage: %w", err)
	}
	now := s.now().UTC()
	var updatedPage Page
	var createdVersion PageVersion
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if found.settings, txErr = tx.ShareSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		page, txErr := tx.LockPage(ctx, activityID, pageID)
		if txErr != nil {
			return txErr
		}
		if txErr = found.checkEditPage(found.settings, page); txErr != nil {
			return txErr
		}
		if page.CurrentVersionNumber != input.ExpectedVersion {
			return errVersionConflict(page.CurrentVersionNumber)
		}
		nextVersion := page.CurrentVersionNumber + 1
		updatedPage, txErr = tx.UpdatePageVersion(ctx, activityID, pageID, title, nextVersion)
		if txErr != nil {
			return txErr
		}
		createdVersion, txErr = tx.CreatePageVersion(ctx, PageVersion{
			ID:            versionID,
			PageID:        pageID,
			VersionNumber: nextVersion,
			ContentHTML:   contentHTML,
			EditSummary:   editSummary,
			AuthorID:      userID,
		})
		return txErr
	})
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.UpdatePage: %w", err)
	}
	s.publish(ctx, PageSaved{
		ActivityID:    activityID,
		CourseID:      found.activity.CourseID,
		PageID:        updatedPage.ID,
		VersionNumber: updatedPage.CurrentVersionNumber,
		AuthorID:      userID,
		OccurredAt:    now,
	})
	return s.pageView(ctx, found, updatedPage, createdVersion)
}

// SetPageLock locks or unlocks an individual wiki page. Requires activity:manage.
func (s *Service) SetPageLock(ctx context.Context, actorID, activityID, pageID uuid.UUID, locked bool) (PageView, error) {
	found, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.SetPageLock: %w", err)
	}
	if !found.manage {
		return PageView{}, fmt.Errorf("wiki.SetPageLock: %w", apperr.ErrForbidden)
	}
	var updatedPage Page
	var currentVersion PageVersion
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if _, txErr = tx.ShareSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		if _, txErr = tx.LockPage(ctx, activityID, pageID); txErr != nil {
			return txErr
		}
		updatedPage, txErr = tx.SetPageLocked(ctx, activityID, pageID, locked)
		if txErr != nil {
			return txErr
		}
		currentVersion, txErr = tx.GetPageVersion(ctx, pageID, updatedPage.CurrentVersionNumber)
		return txErr
	})
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.SetPageLock: %w", err)
	}
	return s.pageView(ctx, found, updatedPage, currentVersion)
}

// DeletePage deletes a non-home wiki page and its version history. Requires activity:manage.
func (s *Service) DeletePage(ctx context.Context, actorID, activityID, pageID uuid.UUID) error {
	found, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return fmt.Errorf("wiki.DeletePage: %w", err)
	}
	if !found.manage {
		return fmt.Errorf("wiki.DeletePage: %w", apperr.ErrForbidden)
	}
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		page, txErr := tx.GetPage(ctx, activityID, pageID)
		if txErr != nil {
			return txErr
		}
		if page.IsHome {
			return errHomePageProtected()
		}
		return tx.DeletePage(ctx, activityID, pageID)
	})
	if err != nil {
		return fmt.Errorf("wiki.DeletePage: %w", err)
	}
	return nil
}

// ListPageVersions returns the full version history of a page, newest first.
func (s *Service) ListPageVersions(ctx context.Context, userID, activityID, pageID uuid.UUID) ([]VersionView, error) {
	if _, err := s.read(ctx, userID, activityID); err != nil {
		return nil, fmt.Errorf("wiki.ListPageVersions: %w", err)
	}
	if _, err := s.store.GetPage(ctx, activityID, pageID); err != nil {
		return nil, fmt.Errorf("wiki.ListPageVersions: %w", err)
	}
	versions, err := s.store.ListPageVersions(ctx, pageID)
	if err != nil {
		return nil, fmt.Errorf("wiki.ListPageVersions: %w", err)
	}
	return s.versionViews(ctx, versions)
}

// GetPageVersion returns one version with its full sanitized HTML content.
func (s *Service) GetPageVersion(ctx context.Context, userID, activityID, pageID uuid.UUID, versionNumber int) (VersionView, error) {
	if versionNumber < 1 {
		return VersionView{}, apperr.Invalid("versionNumber", "must be at least 1")
	}
	if _, err := s.read(ctx, userID, activityID); err != nil {
		return VersionView{}, fmt.Errorf("wiki.GetPageVersion: %w", err)
	}
	if _, err := s.store.GetPage(ctx, activityID, pageID); err != nil {
		return VersionView{}, fmt.Errorf("wiki.GetPageVersion: %w", err)
	}
	version, err := s.store.GetPageVersion(ctx, pageID, versionNumber)
	if err != nil {
		return VersionView{}, fmt.Errorf("wiki.GetPageVersion: %w", err)
	}
	views, err := s.versionViews(ctx, []PageVersion{version})
	if err != nil {
		return VersionView{}, err
	}
	return views[0], nil
}

// RevertPage creates a new version copying targetVersionNumber without deleting
// any history.
func (s *Service) RevertPage(ctx context.Context, userID, activityID, pageID uuid.UUID, targetVersionNumber int, input RevertInput) (PageView, error) {
	if targetVersionNumber < 1 {
		return PageView{}, apperr.Invalid("versionNumber", "must be at least 1")
	}
	if input.ExpectedVersion != nil {
		if err := checkExpectedVersion(*input.ExpectedVersion); err != nil {
			return PageView{}, err
		}
	}
	editSummary, err := checkEditSummary(input.EditSummary)
	if err != nil {
		return PageView{}, err
	}
	if editSummary == "" {
		editSummary = defaultRevertSummary(targetVersionNumber)
	}
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.RevertPage: %w", err)
	}
	versionID, err := uuid.NewV7()
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.RevertPage: %w", err)
	}
	now := s.now().UTC()
	var updatedPage Page
	var createdVersion PageVersion
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if found.settings, txErr = tx.ShareSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		page, txErr := tx.LockPage(ctx, activityID, pageID)
		if txErr != nil {
			return txErr
		}
		if txErr = found.checkEditPage(found.settings, page); txErr != nil {
			return txErr
		}
		if input.ExpectedVersion != nil && page.CurrentVersionNumber != *input.ExpectedVersion {
			return errVersionConflict(page.CurrentVersionNumber)
		}
		target, txErr := tx.GetPageVersion(ctx, pageID, targetVersionNumber)
		if txErr != nil {
			return txErr
		}
		if target.VersionNumber == page.CurrentVersionNumber {
			return errAlreadyCurrent()
		}
		nextVersion := page.CurrentVersionNumber + 1
		updatedPage, txErr = tx.UpdatePageVersion(ctx, activityID, pageID, page.Title, nextVersion)
		if txErr != nil {
			return txErr
		}
		createdVersion, txErr = tx.CreatePageVersion(ctx, PageVersion{
			ID:            versionID,
			PageID:        pageID,
			VersionNumber: nextVersion,
			ContentHTML:   target.ContentHTML,
			EditSummary:   editSummary,
			AuthorID:      userID,
		})
		return txErr
	})
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.RevertPage: %w", err)
	}
	s.publish(ctx, PageSaved{
		ActivityID:    activityID,
		CourseID:      found.activity.CourseID,
		PageID:        updatedPage.ID,
		VersionNumber: updatedPage.CurrentVersionNumber,
		AuthorID:      userID,
		OccurredAt:    now,
	})
	return s.pageView(ctx, found, updatedPage, createdVersion)
}

func (s *Service) wikiView(ctx context.Context, found access) (Wiki, error) {
	pages, err := s.store.ListPages(ctx, found.activity.ID)
	if err != nil {
		return Wiki{}, fmt.Errorf("wiki.wikiView: %w", err)
	}
	if len(pages) == 0 {
		pages, err = s.ensureHomePage(ctx, found)
		if err != nil {
			return Wiki{}, fmt.Errorf("wiki.wikiView: %w", err)
		}
	}
	homeID := pages[0].ID
	for _, p := range pages {
		if p.IsHome {
			homeID = p.ID
			break
		}
	}
	return Wiki{
		Activity:      found.activity,
		Settings:      found.settings,
		HomePageID:    homeID,
		CanCreatePage: found.canCreatePage(found.settings),
		CanManage:     found.manage,
		Pages:         pages,
	}, nil
}

// ensureHomePage creates the initial home page if a wiki was provisioned
// without one.
func (s *Service) ensureHomePage(ctx context.Context, found access) ([]Page, error) {
	homePageID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	versionID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	var pages []Page
	err = s.store.InTx(ctx, func(tx Tx) error {
		settings, txErr := tx.LockSettings(ctx, found.activity.ID)
		if txErr != nil {
			return txErr
		}
		pages, txErr = tx.ListPages(ctx, found.activity.ID)
		if txErr != nil || len(pages) > 0 {
			return txErr
		}
		homeSlug, txErr := checkSlug("", settings.FirstPageTitle, defaultHomeSlug)
		if txErr != nil {
			homeSlug = defaultHomeSlug
		}
		home, txErr := tx.CreatePage(ctx, Page{
			ID:                   homePageID,
			ActivityID:           found.activity.ID,
			Slug:                 homeSlug,
			Title:                settings.FirstPageTitle,
			IsHome:               true,
			CurrentVersionNumber: 1,
			Locked:               false,
			CreatedBy:            found.activity.CreatedBy,
		})
		if txErr != nil {
			return txErr
		}
		if _, txErr = tx.CreatePageVersion(ctx, PageVersion{
			ID:            versionID,
			PageID:        homePageID,
			VersionNumber: 1,
			ContentHTML:   "",
			EditSummary:   "",
			AuthorID:      found.activity.CreatedBy,
		}); txErr != nil {
			return txErr
		}
		pages = []Page{home}
		return nil
	})
	return pages, err
}

func (s *Service) pageView(ctx context.Context, found access, page Page, version PageVersion) (PageView, error) {
	people, err := s.directory.People(ctx, []uuid.UUID{version.AuthorID})
	if err != nil {
		return PageView{}, fmt.Errorf("wiki.pageView: %w", err)
	}
	view := PageView{
		Page:        page,
		ContentHTML: version.ContentHTML,
		EditSummary: version.EditSummary,
		CanEdit:     found.canEditPage(found.settings, page),
		CanLock:     found.manage,
		CanDelete:   found.manage && !page.IsHome,
	}
	if person, known := people[version.AuthorID]; known {
		view.Author = &person
	}
	return view, nil
}

func (s *Service) versionViews(ctx context.Context, versions []PageVersion) ([]VersionView, error) {
	views := make([]VersionView, len(versions))
	if len(versions) == 0 {
		return views, nil
	}
	seen := make(map[uuid.UUID]bool, len(versions))
	ids := make([]uuid.UUID, 0, len(versions))
	for _, v := range versions {
		if !seen[v.AuthorID] {
			seen[v.AuthorID] = true
			ids = append(ids, v.AuthorID)
		}
	}
	people, err := s.directory.People(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("wiki.versionViews: %w", err)
	}
	for i, v := range versions {
		views[i] = VersionView{PageVersion: v}
		if person, known := people[v.AuthorID]; known {
			views[i].Author = &person
		}
	}
	return views, nil
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "wiki: publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
