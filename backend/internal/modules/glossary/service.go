package glossary

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// Querier reads glossaries and their entries.
type Querier interface {
	GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	// CountEntries leaves out the pending entries of everyone but viewer; nil
	// counts them all.
	CountEntries(ctx context.Context, activityID uuid.UUID, viewer *uuid.UUID) (Counts, error)
	GetEntry(ctx context.Context, activityID, entryID uuid.UUID) (Entry, error)
	ListEntries(ctx context.Context, filter Filter) (entries []Entry, total int, err error)
}

// Tx reads and writes inside one transaction.
type Tx interface {
	Querier
	CreateActivity(ctx context.Context, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
	CreateSettings(ctx context.Context, settings Settings) (Settings, error)
	UpdateSettings(ctx context.Context, settings Settings) (Settings, error)
	// LockSettings makes the writes to one glossary wait for one another, so that
	// the rules they are checked against still hold when they commit.
	LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	// ConceptTaken compares without case and leaves the entry except out.
	ConceptTaken(ctx context.Context, activityID uuid.UUID, concept string, except uuid.UUID) (bool, error)
	CreateEntry(ctx context.Context, entry Entry) (Entry, error)
	UpdateEntry(ctx context.Context, entry Entry) (Entry, error)
	DeleteEntry(ctx context.Context, activityID, entryID uuid.UUID) error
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

// Service implements the glossary rules and authorization checks.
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
	activity, manage, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return access{}, err
	}
	if activity.Kind != KindGlossary {
		return access{}, fmt.Errorf("not a glossary: %w", apperr.ErrNotFound)
	}
	settings, err := s.store.GetSettings(ctx, activityID)
	if err != nil {
		return access{}, err
	}
	found := access{member: member{userID: userID, manage: manage}, activity: activity, settings: settings}
	if !manage {
		found.enrolled, err = s.enrolments.ActivelyEnrolled(ctx, activity.CourseID, userID)
		if err != nil {
			return access{}, err
		}
	}
	return found, nil
}

// CreateGlossary adds an empty glossary to a section. Requires activity:manage.
func (s *Service) CreateGlossary(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewGlossary) (Glossary, error) {
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Glossary{}, fmt.Errorf("glossary.CreateGlossary: %w", err)
	}
	activityID, err := uuid.NewV7()
	if err != nil {
		return Glossary{}, fmt.Errorf("glossary.CreateGlossary: %w", err)
	}
	created := access{member: member{userID: actorID, manage: true}}
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created.activity, txErr = tx.CreateActivity(ctx, Activity{
			ID:        activityID,
			CourseID:  courseID,
			SectionID: sectionID,
			Kind:      KindGlossary,
			Title:     input.Title,
			Summary:   input.Summary,
			IsVisible: input.IsVisible,
			CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		created.settings, txErr = tx.CreateSettings(ctx, Settings{
			ActivityID:             activityID,
			RequireApproval:        input.RequireApproval,
			AllowStudentEntries:    input.AllowStudentEntries,
			AllowDuplicateConcepts: input.AllowDuplicateConcepts,
		})
		return txErr
	})
	if err != nil {
		return Glossary{}, fmt.Errorf("glossary.CreateGlossary: %w", err)
	}
	s.activities.AnnounceCreated(ctx, created.activity, actorID)
	return s.view(ctx, created)
}

// GetGlossary returns the settings of a glossary and what the caller may do.
func (s *Service) GetGlossary(ctx context.Context, userID, activityID uuid.UUID) (Glossary, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Glossary{}, fmt.Errorf("glossary.GetGlossary: %w", err)
	}
	return s.view(ctx, found)
}

// UpdateGlossary changes a glossary. Requires activity:manage. The entries there
// are keep their status.
func (s *Service) UpdateGlossary(ctx context.Context, actorID, activityID uuid.UUID, changes Changes) (Glossary, error) {
	updated, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return Glossary{}, fmt.Errorf("glossary.UpdateGlossary: %w", err)
	}
	if !updated.manage {
		return Glossary{}, fmt.Errorf("glossary.UpdateGlossary: %w", apperr.ErrForbidden)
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
		updated.settings, txErr = tx.UpdateSettings(ctx, changes.apply(settings))
		return txErr
	})
	if err != nil {
		return Glossary{}, fmt.Errorf("glossary.UpdateGlossary: %w", err)
	}
	s.activities.AnnounceUpdated(ctx, updated.activity, actorID)
	return s.view(ctx, updated)
}

func (c Changes) apply(settings Settings) Settings {
	if c.RequireApproval != nil {
		settings.RequireApproval = *c.RequireApproval
	}
	if c.AllowStudentEntries != nil {
		settings.AllowStudentEntries = *c.AllowStudentEntries
	}
	if c.AllowDuplicateConcepts != nil {
		settings.AllowDuplicateConcepts = *c.AllowDuplicateConcepts
	}
	return settings
}

// ListEntries searches the entries the caller may see.
func (s *Service) ListEntries(ctx context.Context, userID, activityID uuid.UUID, search Search) (EntryPage, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return EntryPage{}, fmt.Errorf("glossary.ListEntries: %w", err)
	}
	filter, err := found.filter(activityID, search)
	if err != nil {
		return EntryPage{}, err
	}
	entries, total, err := s.store.ListEntries(ctx, filter)
	if err != nil {
		return EntryPage{}, fmt.Errorf("glossary.ListEntries: %w", err)
	}
	items, err := s.entryViews(ctx, found, entries)
	if err != nil {
		return EntryPage{}, fmt.Errorf("glossary.ListEntries: %w", err)
	}
	return EntryPage{Items: items, Total: total, Page: filter.Page}, nil
}

// GetEntry returns one entry the caller may see.
func (s *Service) GetEntry(ctx context.Context, userID, activityID, entryID uuid.UUID) (EntryView, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return EntryView{}, fmt.Errorf("glossary.GetEntry: %w", err)
	}
	entry, err := s.store.GetEntry(ctx, activityID, entryID)
	if err != nil {
		return EntryView{}, fmt.Errorf("glossary.GetEntry: %w", err)
	}
	if !found.canSee(entry) {
		return EntryView{}, fmt.Errorf("glossary.GetEntry: %w", apperr.ErrNotFound)
	}
	return s.entryView(ctx, found, entry)
}

// CreateEntry adds an entry. See member.review for when it waits for approval.
func (s *Service) CreateEntry(ctx context.Context, userID, activityID uuid.UUID, input EntryInput) (EntryView, error) {
	content, err := checkContent(input)
	if err != nil {
		return EntryView{}, err
	}
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return EntryView{}, fmt.Errorf("glossary.CreateEntry: %w", err)
	}
	entryID, err := uuid.NewV7()
	if err != nil {
		return EntryView{}, fmt.Errorf("glossary.CreateEntry: %w", err)
	}
	now := s.now().UTC()
	var created Entry
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if found.settings, txErr = tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		if txErr = found.checkAdd(found.settings); txErr != nil {
			return txErr
		}
		entry := Entry{ID: entryID, ActivityID: activityID, AuthorID: userID, Content: content}
		if txErr = checkConcept(ctx, tx, found.settings, entry); txErr != nil {
			return txErr
		}
		created, txErr = tx.CreateEntry(ctx, found.review(found.settings, entry, now))
		return txErr
	})
	if err != nil {
		return EntryView{}, fmt.Errorf("glossary.CreateEntry: %w", err)
	}
	s.publish(ctx, EntrySubmitted{
		ActivityID: activityID, CourseID: found.activity.CourseID, EntryID: created.ID,
		AuthorID: userID, Status: created.Status, OccurredAt: now,
	})
	return s.entryView(ctx, found, created)
}

// UpdateEntry replaces the content of an entry. A participant changes their own
// ones only, which sends them back for approval when the glossary requires it. A
// manager leaves the status as it is.
func (s *Service) UpdateEntry(ctx context.Context, userID, activityID, entryID uuid.UUID, input EntryInput) (EntryView, error) {
	content, err := checkContent(input)
	if err != nil {
		return EntryView{}, err
	}
	now := s.now().UTC()
	var updated Entry
	var released bool
	found, err := s.change(ctx, userID, activityID, entryID, func(tx Tx, found access, entry Entry) error {
		if txErr := found.checkEdit(found.settings, entry); txErr != nil {
			return txErr
		}
		waited := entry.Status == StatusPending
		entry.Content = content
		if txErr := checkConcept(ctx, tx, found.settings, entry); txErr != nil {
			return txErr
		}
		if !found.manage {
			entry = found.review(found.settings, entry, now)
		}
		var txErr error
		updated, txErr = tx.UpdateEntry(ctx, entry)
		released = waited && updated.Status == StatusApproved
		return txErr
	})
	if err != nil {
		return EntryView{}, fmt.Errorf("glossary.UpdateEntry: %w", err)
	}
	if released {
		s.publishApproved(ctx, found, updated, now)
	}
	return s.entryView(ctx, found, updated)
}

// DeleteEntry removes an entry. Participants remove their own ones only.
func (s *Service) DeleteEntry(ctx context.Context, userID, activityID, entryID uuid.UUID) error {
	_, err := s.change(ctx, userID, activityID, entryID, func(tx Tx, found access, entry Entry) error {
		if txErr := found.checkEdit(found.settings, entry); txErr != nil {
			return txErr
		}
		return tx.DeleteEntry(ctx, activityID, entryID)
	})
	if err != nil {
		return fmt.Errorf("glossary.DeleteEntry: %w", err)
	}
	return nil
}

// ApproveEntry shows an entry that waits for approval to everyone. Requires
// activity:manage.
func (s *Service) ApproveEntry(ctx context.Context, actorID, activityID, entryID uuid.UUID) (EntryView, error) {
	now := s.now().UTC()
	var approved Entry
	found, err := s.decide(ctx, actorID, activityID, entryID, func(tx Tx, found access, entry Entry) error {
		var txErr error
		approved, txErr = tx.UpdateEntry(ctx, found.review(found.settings, entry, now))
		return txErr
	})
	if err != nil {
		return EntryView{}, fmt.Errorf("glossary.ApproveEntry: %w", err)
	}
	s.publishApproved(ctx, found, approved, now)
	return s.entryView(ctx, found, approved)
}

// RejectEntry deletes an entry that waits for approval. Requires
// activity:manage.
func (s *Service) RejectEntry(ctx context.Context, actorID, activityID, entryID uuid.UUID) error {
	_, err := s.decide(ctx, actorID, activityID, entryID, func(tx Tx, _ access, _ Entry) error {
		return tx.DeleteEntry(ctx, activityID, entryID)
	})
	if err != nil {
		return fmt.Errorf("glossary.RejectEntry: %w", err)
	}
	return nil
}

// change runs fn with an entry and the settings as they are while no one else
// writes to the glossary.
func (s *Service) change(ctx context.Context, userID, activityID, entryID uuid.UUID, fn func(Tx, access, Entry) error) (access, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return access{}, err
	}
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if found.settings, txErr = tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		entry, txErr := tx.GetEntry(ctx, activityID, entryID)
		if txErr != nil {
			return txErr
		}
		return fn(tx, found, entry)
	})
	return found, err
}

// decide is change for a manager's decision on a pending entry.
func (s *Service) decide(ctx context.Context, actorID, activityID, entryID uuid.UUID, fn func(Tx, access, Entry) error) (access, error) {
	return s.change(ctx, actorID, activityID, entryID, func(tx Tx, found access, entry Entry) error {
		switch {
		case !found.canSee(entry):
			return apperr.ErrNotFound
		case !found.manage:
			return apperr.ErrForbidden
		case entry.Status != StatusPending:
			return errNotPending()
		}
		return fn(tx, found, entry)
	})
}

// checkConcept refuses a concept another entry has, unless the glossary allows
// it. The caller holds the lock of the settings.
func checkConcept(ctx context.Context, tx Tx, settings Settings, entry Entry) error {
	if settings.AllowDuplicateConcepts {
		return nil
	}
	taken, err := tx.ConceptTaken(ctx, entry.ActivityID, entry.Concept, entry.ID)
	if err != nil {
		return err
	}
	if taken {
		return apperr.Conflict(CodeConceptExists, "this concept is in the glossary already or waits for approval")
	}
	return nil
}

func (s *Service) view(ctx context.Context, found access) (Glossary, error) {
	counts, err := s.store.CountEntries(ctx, found.activity.ID, found.viewer())
	if err != nil {
		return Glossary{}, fmt.Errorf("glossary.view: %w", err)
	}
	return Glossary{
		Activity:    found.activity,
		Settings:    found.settings,
		Counts:      counts,
		CanAddEntry: found.canAdd(found.settings),
		CanManage:   found.manage,
	}, nil
}

func (s *Service) entryView(ctx context.Context, found access, entry Entry) (EntryView, error) {
	views, err := s.entryViews(ctx, found, []Entry{entry})
	if err != nil {
		return EntryView{}, err
	}
	return views[0], nil
}

func (s *Service) entryViews(ctx context.Context, found access, entries []Entry) ([]EntryView, error) {
	views := make([]EntryView, len(entries))
	if len(entries) == 0 {
		return views, nil
	}
	seen := make(map[uuid.UUID]bool, len(entries))
	ids := make([]uuid.UUID, 0, len(entries))
	for _, entry := range entries {
		if !seen[entry.AuthorID] {
			seen[entry.AuthorID] = true
			ids = append(ids, entry.AuthorID)
		}
	}
	people, err := s.directory.People(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("glossary.entryViews: %w", err)
	}
	for i, entry := range entries {
		views[i] = EntryView{
			Entry:      entry,
			CanEdit:    found.canEdit(found.settings, entry),
			CanApprove: found.canApprove(entry),
		}
		if person, known := people[entry.AuthorID]; known {
			views[i].Author = &person
		}
	}
	return views, nil
}

func (s *Service) publishApproved(ctx context.Context, found access, entry Entry, now time.Time) {
	s.publish(ctx, EntryApproved{
		ActivityID: found.activity.ID, CourseID: found.activity.CourseID, EntryID: entry.ID,
		AuthorID: entry.AuthorID, OccurredAt: now,
	})
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "glossary: publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
