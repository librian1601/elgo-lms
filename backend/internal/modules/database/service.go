package database

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Querier reads database state.
type Querier interface {
	GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ListFields(ctx context.Context, activityID uuid.UUID) ([]Field, error)
	GetField(ctx context.Context, activityID, fieldID uuid.UUID) (Field, error)
	CountSummary(ctx context.Context, activityID uuid.UUID, includeAllPending bool, viewerID uuid.UUID) (Counts, error)
	GetEntry(ctx context.Context, activityID, entryID uuid.UUID) (Entry, error)
	ListValuesByEntries(ctx context.Context, entryIDs []uuid.UUID) (map[uuid.UUID][]EntryValue, error)
	ListEntries(ctx context.Context, f ListFilter) ([]Entry, int, error)
	GetEntryNeighbors(ctx context.Context, activityID, entryID uuid.UUID, includeAllPending bool, viewerID uuid.UUID) (*uuid.UUID, *uuid.UUID, error)
	ListAllEntriesForExport(ctx context.Context, activityID uuid.UUID) ([]Entry, error)
}

// Tx runs reads and writes inside a single database transaction.
type Tx interface {
	Querier
	CreateActivity(ctx context.Context, a Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
	CreateSettings(ctx context.Context, s Settings) (Settings, error)
	LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	UpdateSettings(ctx context.Context, s Settings) (Settings, error)
	NextFieldPosition(ctx context.Context, activityID uuid.UUID) (int32, error)
	FieldNameTaken(ctx context.Context, activityID uuid.UUID, name string, exceptID uuid.UUID) (bool, error)
	FieldHasValues(ctx context.Context, fieldID uuid.UUID) (bool, error)
	CreateField(ctx context.Context, f Field) (Field, error)
	UpdateField(ctx context.Context, f Field) (Field, error)
	UpdateFieldPosition(ctx context.Context, activityID, fieldID uuid.UUID, position int32) error
	ListFieldStorageKeys(ctx context.Context, fieldID uuid.UUID) ([]string, error)
	DeleteField(ctx context.Context, activityID, fieldID uuid.UUID) error
	CountUserEntries(ctx context.Context, activityID, authorID uuid.UUID) (int64, error)
	CreateEntry(ctx context.Context, e Entry) (Entry, error)
	UpdateEntry(ctx context.Context, e Entry) (Entry, error)
	ListEntryStorageKeys(ctx context.Context, entryID uuid.UUID) ([]string, error)
	DeleteEntry(ctx context.Context, activityID, entryID uuid.UUID) error
	UpsertEntryValue(ctx context.Context, v EntryValue, dateVal *time.Time) (EntryValue, error)
	DeleteEntryValue(ctx context.Context, entryID, fieldID uuid.UUID) error
}

// Store is a Querier that supports transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Activities integrates with modules/activity without cross-module SQL.
type Activities interface {
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error)
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	AnnounceCreated(ctx context.Context, a Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, a Activity, actorID uuid.UUID)
}

// Enrolments checks active course enrolment via modules/course.
type Enrolments interface {
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// CourseLimits reads per-course upload size limits from modules/course.
type CourseLimits interface {
	CourseMaxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error)
}

// Directory resolves user summaries from modules/iam.
type Directory interface {
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// Publisher dispatches post-commit domain events.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies configures Service.
type Dependencies struct {
	Store        Store
	Activities   Activities
	Enrolments   Enrolments
	CourseLimits CourseLimits
	Directory    Directory
	Files        storage.Store
	Publisher    Publisher
	Logger       *slog.Logger
}

// Service implements Database activity business rules and authorization.
type Service struct {
	store        Store
	activities   Activities
	enrolments   Enrolments
	courseLimits CourseLimits
	directory    Directory
	files        storage.Store
	publisher    Publisher
	logger       *slog.Logger
	now          func() time.Time
}

// NewService constructs a Service.
func NewService(deps Dependencies) *Service {
	logger := deps.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{
		store:        deps.Store,
		activities:   deps.Activities,
		enrolments:   deps.Enrolments,
		courseLimits: deps.CourseLimits,
		directory:    deps.Directory,
		files:        deps.Files,
		publisher:    deps.Publisher,
		logger:       logger,
		now:          time.Now,
	}
}

type access struct {
	userID   uuid.UUID
	manage   bool
	enrolled bool
	activity Activity
	settings Settings
}

func (a access) canSee(entry Entry) bool {
	if a.manage || entry.Status == StatusApproved {
		return true
	}
	return entry.AuthorID == a.userID
}

func (a access) canEdit(entry Entry) bool {
	return a.manage || (a.enrolled && entry.AuthorID == a.userID)
}

func (s *Service) read(ctx context.Context, userID, activityID uuid.UUID) (access, error) {
	act, manage, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return access{}, err
	}
	if act.Kind != KindDatabase {
		return access{}, fmt.Errorf("not a database activity: %w", apperr.ErrNotFound)
	}
	settings, err := s.store.GetSettings(ctx, activityID)
	if err != nil {
		return access{}, err
	}
	acc := access{
		userID:   userID,
		manage:   manage,
		activity: act,
		settings: settings,
	}
	if !manage {
		acc.enrolled, err = s.enrolments.ActivelyEnrolled(ctx, act.CourseID, userID)
		if err != nil {
			return access{}, err
		}
	}
	return acc, nil
}

func (s *Service) uploadLimits(ctx context.Context, courseID uuid.UUID) (int64, int64, error) {
	var courseMax int64 = MaxFileSize
	if s.courseLimits != nil {
		limit, err := s.courseLimits.CourseMaxUploadBytes(ctx, courseID)
		if err != nil {
			return 0, 0, fmt.Errorf("database.uploadLimits: %w", err)
		}
		courseMax = limit
	}
	return clampUploadLimit(courseMax), clampImageLimit(courseMax), nil
}

func (s *Service) detailView(ctx context.Context, acc access) (Detail, error) {
	fields, err := s.store.ListFields(ctx, acc.activity.ID)
	if err != nil {
		return Detail{}, err
	}
	counts, err := s.store.CountSummary(ctx, acc.activity.ID, acc.manage, acc.userID)
	if err != nil {
		return Detail{}, err
	}
	maxUpload, maxImage, err := s.uploadLimits(ctx, acc.activity.CourseID)
	if err != nil {
		return Detail{}, err
	}
	now := s.now().UTC()
	winStatus := computeWindowStatus(acc.settings, now)
	canAdd := false
	if len(fields) > 0 {
		if acc.manage {
			canAdd = true
		} else if acc.enrolled && acc.settings.AllowStudentEntries && winStatus == WindowOpen {
			if acc.settings.MaxEntriesPerUser == nil || counts.MyEntriesCount < int(*acc.settings.MaxEntriesPerUser) {
				canAdd = true
			}
		}
	}

	return Detail{
		Activity:       acc.activity,
		Settings:       acc.settings,
		Fields:         fields,
		Counts:         counts,
		CanManage:      acc.manage,
		CanAddEntry:    canAdd,
		WindowStatus:   winStatus,
		MaxUploadBytes: maxUpload,
		MaxImageBytes:  maxImage,
	}, nil
}

// CreateDatabase creates a new database activity in a course section.
func (s *Service) CreateDatabase(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewDatabase) (Detail, error) {
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Detail{}, fmt.Errorf("database.CreateDatabase: %w", err)
	}
	title, err := validateActivityTitle(input.Title)
	if err != nil {
		return Detail{}, err
	}
	reqApp := false
	if input.RequireApproval != nil {
		reqApp = *input.RequireApproval
	}
	allowStud := true
	if input.AllowStudentEntries != nil {
		allowStud = *input.AllowStudentEntries
	}
	activityID, err := uuid.NewV7()
	if err != nil {
		return Detail{}, fmt.Errorf("database.CreateDatabase: %w", err)
	}
	settings := Settings{
		ActivityID:          activityID,
		RequireApproval:     reqApp,
		AllowStudentEntries: allowStud,
		MaxEntriesPerUser:   input.MaxEntriesPerUser,
		OpenAt:              normalizeTime(input.OpenAt),
		CloseAt:             normalizeTime(input.CloseAt),
	}
	if err = validateSettings(settings); err != nil {
		return Detail{}, err
	}

	acc := access{userID: actorID, manage: true}
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		acc.activity, txErr = tx.CreateActivity(ctx, Activity{
			ID:        activityID,
			CourseID:  courseID,
			SectionID: sectionID,
			Kind:      KindDatabase,
			Title:     title,
			Summary:   input.Summary,
			IsVisible: input.IsVisible,
			CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		acc.settings, txErr = tx.CreateSettings(ctx, settings)
		return txErr
	})
	if err != nil {
		return Detail{}, fmt.Errorf("database.CreateDatabase: %w", err)
	}
	s.activities.AnnounceCreated(ctx, acc.activity, actorID)
	return s.detailView(ctx, acc)
}

// GetDatabase returns settings, dynamic fields, counts, and caller capabilities.
func (s *Service) GetDatabase(ctx context.Context, userID, activityID uuid.UUID) (Detail, error) {
	acc, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("database.GetDatabase: %w", err)
	}
	return s.detailView(ctx, acc)
}

// UpdateDatabase updates database title, summary, visibility, and settings.
func (s *Service) UpdateDatabase(ctx context.Context, actorID, activityID uuid.UUID, changes DatabaseChanges) (Detail, error) {
	acc, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("database.UpdateDatabase: %w", err)
	}
	if !acc.manage {
		return Detail{}, fmt.Errorf("database.UpdateDatabase: %w", apperr.ErrForbidden)
	}
	if changes.Activity.Title != nil {
		cleanTitle, titleErr := validateActivityTitle(*changes.Activity.Title)
		if titleErr != nil {
			return Detail{}, titleErr
		}
		changes.Activity.Title = &cleanTitle
	}

	err = s.store.InTx(ctx, func(tx Tx) error {
		locked, txErr := tx.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if changes.RequireApproval != nil {
			locked.RequireApproval = *changes.RequireApproval
		}
		if changes.AllowStudentEntries != nil {
			locked.AllowStudentEntries = *changes.AllowStudentEntries
		}
		if changes.MaxEntriesPerUser.Set {
			locked.MaxEntriesPerUser = changes.MaxEntriesPerUser.Value
		}
		if changes.OpenAt.Set {
			locked.OpenAt = normalizeTime(changes.OpenAt.Value)
		}
		if changes.CloseAt.Set {
			locked.CloseAt = normalizeTime(changes.CloseAt.Value)
		}
		if valErr := validateSettings(locked); valErr != nil {
			return valErr
		}
		acc.activity, txErr = tx.UpdateActivity(ctx, activityID, changes.Activity)
		if txErr != nil {
			return txErr
		}
		acc.settings, txErr = tx.UpdateSettings(ctx, locked)
		return txErr
	})
	if err != nil {
		return Detail{}, fmt.Errorf("database.UpdateDatabase: %w", err)
	}
	s.activities.AnnounceUpdated(ctx, acc.activity, actorID)
	return s.detailView(ctx, acc)
}

// CreateField adds a field to the database schema.
func (s *Service) CreateField(ctx context.Context, actorID, activityID uuid.UUID, input FieldInput) (Field, error) {
	clean, err := validateFieldInput(input)
	if err != nil {
		return Field{}, err
	}
	acc, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return Field{}, fmt.Errorf("database.CreateField: %w", err)
	}
	if !acc.manage {
		return Field{}, fmt.Errorf("database.CreateField: %w", apperr.ErrForbidden)
	}
	fieldID, err := uuid.NewV7()
	if err != nil {
		return Field{}, fmt.Errorf("database.CreateField: %w", err)
	}

	var created Field
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		existing, txErr := tx.ListFields(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if len(existing) >= MaxFieldsPerDatabase {
			return apperr.Invalid("fields", "maximum number of fields reached")
		}
		taken, txErr := tx.FieldNameTaken(ctx, activityID, clean.Name, uuid.Nil)
		if txErr != nil {
			return txErr
		}
		if taken {
			return apperr.Conflict(CodeFieldNameTaken, "a field with this name already exists in this database")
		}
		pos, txErr := tx.NextFieldPosition(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		created, txErr = tx.CreateField(ctx, Field{
			ID:          fieldID,
			ActivityID:  activityID,
			Position:    pos,
			Name:        clean.Name,
			FieldType:   clean.FieldType,
			Description: clean.Description,
			Required:    clean.Required,
			ShowInList:  clean.ShowInList,
			Options:     clean.Options,
		})
		return txErr
	})
	if err != nil {
		return Field{}, fmt.Errorf("database.CreateField: %w", err)
	}
	return created, nil
}

// UpdateField updates a field definition. Rejects field_type changes once values exist.
func (s *Service) UpdateField(ctx context.Context, actorID, activityID, fieldID uuid.UUID, input FieldInput) (Field, error) {
	clean, err := validateFieldInput(input)
	if err != nil {
		return Field{}, err
	}
	acc, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return Field{}, fmt.Errorf("database.UpdateField: %w", err)
	}
	if !acc.manage {
		return Field{}, fmt.Errorf("database.UpdateField: %w", apperr.ErrForbidden)
	}

	var updated Field
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		current, txErr := tx.GetField(ctx, activityID, fieldID)
		if txErr != nil {
			return txErr
		}
		if current.FieldType != clean.FieldType {
			hasValues, checkErr := tx.FieldHasValues(ctx, fieldID)
			if checkErr != nil {
				return checkErr
			}
			if hasValues {
				return apperr.Conflict(CodeFieldTypeLocked,
					"field type cannot be changed because entries already have values for this field")
			}
		}
		taken, txErr := tx.FieldNameTaken(ctx, activityID, clean.Name, fieldID)
		if txErr != nil {
			return txErr
		}
		if taken {
			return apperr.Conflict(CodeFieldNameTaken, "a field with this name already exists in this database")
		}
		updated, txErr = tx.UpdateField(ctx, Field{
			ID:          fieldID,
			ActivityID:  activityID,
			Name:        clean.Name,
			FieldType:   clean.FieldType,
			Description: clean.Description,
			Required:    clean.Required,
			ShowInList:  clean.ShowInList,
			Options:     clean.Options,
		})
		return txErr
	})
	if err != nil {
		return Field{}, fmt.Errorf("database.UpdateField: %w", err)
	}
	return updated, nil
}

// DeleteField removes a field and cleans up any stored files for that field after commit.
func (s *Service) DeleteField(ctx context.Context, actorID, activityID, fieldID uuid.UUID) error {
	acc, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return fmt.Errorf("database.DeleteField: %w", err)
	}
	if !acc.manage {
		return fmt.Errorf("database.DeleteField: %w", apperr.ErrForbidden)
	}

	var removedKeys []string
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		if _, txErr := tx.GetField(ctx, activityID, fieldID); txErr != nil {
			return txErr
		}
		var txErr error
		removedKeys, txErr = tx.ListFieldStorageKeys(ctx, fieldID)
		if txErr != nil {
			return txErr
		}
		return tx.DeleteField(ctx, activityID, fieldID)
	})
	if err != nil {
		return fmt.Errorf("database.DeleteField: %w", err)
	}
	s.deleteFilesBestEffort(ctx, removedKeys)
	return nil
}

// ReorderFields updates field display positions atomically.
func (s *Service) ReorderFields(ctx context.Context, actorID, activityID uuid.UUID, fieldIDs []uuid.UUID) ([]Field, error) {
	acc, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return nil, fmt.Errorf("database.ReorderFields: %w", err)
	}
	if !acc.manage {
		return nil, fmt.Errorf("database.ReorderFields: %w", apperr.ErrForbidden)
	}

	var reordered []Field
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		existing, txErr := tx.ListFields(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if checkErr := checkReorderFieldIDs(existing, fieldIDs); checkErr != nil {
			return checkErr
		}
		for i, id := range fieldIDs {
			pos := int32(i) // #nosec G115 -- bounded by MaxFieldsPerDatabase (60)
			if posErr := tx.UpdateFieldPosition(ctx, activityID, id, pos); posErr != nil {
				return posErr
			}
		}
		reordered, txErr = tx.ListFields(ctx, activityID)
		return txErr
	})
	if err != nil {
		return nil, fmt.Errorf("database.ReorderFields: %w", err)
	}
	return reordered, nil
}

// ListEntries returns a searched, filtered, sorted, paginated list of visible entries.
func (s *Service) ListEntries(ctx context.Context, userID, activityID uuid.UUID, query ListQuery) (EntryPage, error) {
	acc, err := s.read(ctx, userID, activityID)
	if err != nil {
		return EntryPage{}, fmt.Errorf("database.ListEntries: %w", err)
	}
	fields, err := s.store.ListFields(ctx, activityID)
	if err != nil {
		return EntryPage{}, fmt.Errorf("database.ListEntries: %w", err)
	}
	filter, err := resolveListFilter(activityID, userID, acc.manage, fields, query)
	if err != nil {
		return EntryPage{}, err
	}
	entries, total, err := s.store.ListEntries(ctx, filter)
	if err != nil {
		return EntryPage{}, fmt.Errorf("database.ListEntries: %w", err)
	}
	hydrated, err := s.hydrateEntries(ctx, acc, fields, entries)
	if err != nil {
		return EntryPage{}, fmt.Errorf("database.ListEntries: %w", err)
	}
	return EntryPage{
		Items:  hydrated,
		Total:  total,
		Limit:  int(filter.Limit),
		Offset: int(filter.Offset),
	}, nil
}

// GetEntry returns one entry with all fields and prev/next navigation IDs.
func (s *Service) GetEntry(ctx context.Context, userID, activityID, entryID uuid.UUID) (EntryDetail, error) {
	acc, err := s.read(ctx, userID, activityID)
	if err != nil {
		return EntryDetail{}, fmt.Errorf("database.GetEntry: %w", err)
	}
	entry, err := s.store.GetEntry(ctx, activityID, entryID)
	if err != nil {
		return EntryDetail{}, fmt.Errorf("database.GetEntry: %w", err)
	}
	if !acc.canSee(entry) {
		return EntryDetail{}, fmt.Errorf("database.GetEntry: %w", apperr.ErrNotFound)
	}
	fields, err := s.store.ListFields(ctx, activityID)
	if err != nil {
		return EntryDetail{}, fmt.Errorf("database.GetEntry: %w", err)
	}
	hydrated, err := s.hydrateEntries(ctx, acc, fields, []Entry{entry})
	if err != nil {
		return EntryDetail{}, fmt.Errorf("database.GetEntry: %w", err)
	}
	prevID, nextID, err := s.store.GetEntryNeighbors(ctx, activityID, entryID, acc.manage, userID)
	if err != nil {
		return EntryDetail{}, fmt.Errorf("database.GetEntry: %w", err)
	}
	return EntryDetail{
		Entry:           hydrated[0],
		Fields:          fields,
		PreviousEntryID: prevID,
		NextEntryID:     nextID,
	}, nil
}

// CreateEntry validates all dynamic field values, stores uploaded files/images,
// enforces student entry policy / window / max_entries_per_user under lock, and
// publishes EntrySubmitted post-commit.
func (s *Service) CreateEntry(ctx context.Context, userID, activityID uuid.UUID, input EntryInput) (Entry, error) {
	acc, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Entry{}, fmt.Errorf("database.CreateEntry: %w", err)
	}
	if !acc.manage && !acc.enrolled {
		return Entry{}, fmt.Errorf("database.CreateEntry: %w", apperr.ErrForbidden)
	}
	maxUpload, maxImage, err := s.uploadLimits(ctx, acc.activity.CourseID)
	if err != nil {
		return Entry{}, fmt.Errorf("database.CreateEntry: %w", err)
	}

	entryID, err := uuid.NewV7()
	if err != nil {
		return Entry{}, fmt.Errorf("database.CreateEntry: %w", err)
	}

	now := s.now().UTC()
	var (
		created      Entry
		fields       []Field
		uploadedKeys []string
	)
	err = s.store.InTx(ctx, func(tx Tx) error {
		locked, txErr := tx.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		acc.settings = locked

		fields, txErr = tx.ListFields(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if len(fields) == 0 {
			return apperr.Conflict(CodeNoFields, "this database has no fields defined yet")
		}

		if !acc.manage {
			if !locked.AllowStudentEntries {
				return apperr.Conflict(CodeStudentEntriesDisabled, "participants cannot add entries to this database")
			}
			switch computeWindowStatus(locked, now) {
			case WindowNotOpen:
				return apperr.Conflict(CodeNotOpen, "this database is not open for entries yet")
			case WindowClosed:
				return apperr.Conflict(CodeClosed, "this database is closed for new entries")
			}
			if locked.MaxEntriesPerUser != nil {
				cnt, cntErr := tx.CountUserEntries(ctx, activityID, userID)
				if cntErr != nil {
					return cntErr
				}
				if cnt >= int64(*locked.MaxEntriesPerUser) {
					return apperr.Conflict(CodeMaxEntriesReached, "you have reached the maximum number of entries allowed")
				}
			}
		}

		validated, valErr := validateEntryValues(fields, input, nil, maxUpload, maxImage)
		if valErr != nil {
			return valErr
		}

		uploadedKeys, txErr = s.persistEntryUploads(ctx, acc.activity.CourseID, activityID, entryID, validated)
		if txErr != nil {
			return txErr
		}

		status := StatusApproved
		var approvedBy *uuid.UUID
		var approvedAt *time.Time
		if !acc.manage && locked.RequireApproval {
			status = StatusPending
		} else if acc.manage {
			uid := userID
			t := now
			approvedBy = &uid
			approvedAt = &t
		}

		created, txErr = tx.CreateEntry(ctx, Entry{
			ID:         entryID,
			ActivityID: activityID,
			AuthorID:   userID,
			Status:     status,
			ApprovedBy: approvedBy,
			ApprovedAt: approvedAt,
		})
		if txErr != nil {
			return txErr
		}
		return s.writeValidatedValues(ctx, tx, entryID, validated)
	})
	if err != nil {
		// Roll back any uploaded storage objects if the DB transaction failed.
		s.deleteFilesBestEffort(ctx, uploadedKeys)
		return Entry{}, fmt.Errorf("database.CreateEntry: %w", err)
	}

	s.publish(ctx, EntrySubmitted{
		ActivityID: activityID,
		CourseID:   acc.activity.CourseID,
		EntryID:    created.ID,
		AuthorID:   userID,
		Status:     created.Status,
		OccurredAt: now,
	})

	hydrated, err := s.hydrateEntries(ctx, acc, fields, []Entry{created})
	if err != nil {
		return Entry{}, fmt.Errorf("database.CreateEntry: %w", err)
	}
	return hydrated[0], nil
}

// UpdateEntry edits an existing database entry. Participant edits revert status
// to pending when require_approval is enabled; manager edits keep status intact.
func (s *Service) UpdateEntry(ctx context.Context, userID, activityID, entryID uuid.UUID, input EntryInput) (Entry, error) {
	acc, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Entry{}, fmt.Errorf("database.UpdateEntry: %w", err)
	}
	maxUpload, maxImage, err := s.uploadLimits(ctx, acc.activity.CourseID)
	if err != nil {
		return Entry{}, fmt.Errorf("database.UpdateEntry: %w", err)
	}

	now := s.now().UTC()
	var (
		updated      Entry
		fields       []Field
		uploadedKeys []string
		replacedKeys []string
	)
	err = s.store.InTx(ctx, func(tx Tx) error {
		locked, txErr := tx.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		acc.settings = locked

		current, txErr := tx.GetEntry(ctx, activityID, entryID)
		if txErr != nil {
			return txErr
		}
		if !acc.canSee(current) {
			return apperr.ErrNotFound
		}
		if !acc.canEdit(current) {
			return apperr.ErrForbidden
		}
		if !acc.manage {
			if !locked.AllowStudentEntries {
				return apperr.Conflict(CodeStudentEntriesDisabled, "participants cannot edit entries in this database")
			}
			switch computeWindowStatus(locked, now) {
			case WindowNotOpen:
				return apperr.Conflict(CodeNotOpen, "this database is not open for edits yet")
			case WindowClosed:
				return apperr.Conflict(CodeClosed, "this database is closed for edits")
			}
		}

		fields, txErr = tx.ListFields(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		valMap, txErr := tx.ListValuesByEntries(ctx, []uuid.UUID{entryID})
		if txErr != nil {
			return txErr
		}
		existingByField := make(map[uuid.UUID]EntryValue, len(valMap[entryID]))
		for _, v := range valMap[entryID] {
			existingByField[v.FieldID] = v
		}

		validated, valErr := validateEntryValues(fields, input, existingByField, maxUpload, maxImage)
		if valErr != nil {
			return valErr
		}

		uploadedKeys, txErr = s.persistEntryUploads(ctx, acc.activity.CourseID, activityID, entryID, validated)
		if txErr != nil {
			return txErr
		}
		for _, v := range validated {
			if v.ReplacedKey != "" {
				replacedKeys = append(replacedKeys, v.ReplacedKey)
			}
		}

		if !acc.manage && locked.RequireApproval {
			current.Status = StatusPending
			current.ApprovedBy = nil
			current.ApprovedAt = nil
		}

		updated, txErr = tx.UpdateEntry(ctx, current)
		if txErr != nil {
			return txErr
		}
		return s.writeValidatedValues(ctx, tx, entryID, validated)
	})
	if err != nil {
		s.deleteFilesBestEffort(ctx, uploadedKeys)
		return Entry{}, fmt.Errorf("database.UpdateEntry: %w", err)
	}
	s.deleteFilesBestEffort(ctx, replacedKeys)

	hydrated, err := s.hydrateEntries(ctx, acc, fields, []Entry{updated})
	if err != nil {
		return Entry{}, fmt.Errorf("database.UpdateEntry: %w", err)
	}
	return hydrated[0], nil
}

// DeleteEntry removes an entry (author or instructor) and cleans up its files post-commit.
func (s *Service) DeleteEntry(ctx context.Context, userID, activityID, entryID uuid.UUID) error {
	acc, err := s.read(ctx, userID, activityID)
	if err != nil {
		return fmt.Errorf("database.DeleteEntry: %w", err)
	}
	var removedKeys []string
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		current, txErr := tx.GetEntry(ctx, activityID, entryID)
		if txErr != nil {
			return txErr
		}
		if !acc.canSee(current) {
			return apperr.ErrNotFound
		}
		if !acc.canEdit(current) {
			return apperr.ErrForbidden
		}
		removedKeys, txErr = tx.ListEntryStorageKeys(ctx, entryID)
		if txErr != nil {
			return txErr
		}
		return tx.DeleteEntry(ctx, activityID, entryID)
	})
	if err != nil {
		return fmt.Errorf("database.DeleteEntry: %w", err)
	}
	s.deleteFilesBestEffort(ctx, removedKeys)
	return nil
}

// ApproveEntry transitions a pending entry to approved and publishes EntryApproved post-commit.
func (s *Service) ApproveEntry(ctx context.Context, actorID, activityID, entryID uuid.UUID) (Entry, error) {
	acc, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return Entry{}, fmt.Errorf("database.ApproveEntry: %w", err)
	}
	if !acc.manage {
		return Entry{}, fmt.Errorf("database.ApproveEntry: %w", apperr.ErrForbidden)
	}

	now := s.now().UTC()
	var (
		approved     Entry
		transitioned bool
		fields       []Field
	)
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		current, txErr := tx.GetEntry(ctx, activityID, entryID)
		if txErr != nil {
			return txErr
		}
		fields, txErr = tx.ListFields(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if current.Status == StatusApproved {
			approved = current
			return nil
		}
		uid := actorID
		t := now
		current.Status = StatusApproved
		current.ApprovedBy = &uid
		current.ApprovedAt = &t
		approved, txErr = tx.UpdateEntry(ctx, current)
		transitioned = txErr == nil
		return txErr
	})
	if err != nil {
		return Entry{}, fmt.Errorf("database.ApproveEntry: %w", err)
	}
	if transitioned {
		s.publish(ctx, EntryApproved{
			ActivityID: activityID,
			CourseID:   acc.activity.CourseID,
			EntryID:    approved.ID,
			AuthorID:   approved.AuthorID,
			OccurredAt: now,
		})
	}
	hydrated, err := s.hydrateEntries(ctx, acc, fields, []Entry{approved})
	if err != nil {
		return Entry{}, fmt.Errorf("database.ApproveEntry: %w", err)
	}
	return hydrated[0], nil
}

// ExportCSV builds a formula-safe CSV of all entries in a database activity.
func (s *Service) ExportCSV(ctx context.Context, actorID, activityID uuid.UUID) ([]byte, string, error) {
	acc, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return nil, "", fmt.Errorf("database.ExportCSV: %w", err)
	}
	if !acc.manage {
		return nil, "", fmt.Errorf("database.ExportCSV: %w", apperr.ErrForbidden)
	}
	fields, err := s.store.ListFields(ctx, activityID)
	if err != nil {
		return nil, "", fmt.Errorf("database.ExportCSV: %w", err)
	}
	entries, err := s.store.ListAllEntriesForExport(ctx, activityID)
	if err != nil {
		return nil, "", fmt.Errorf("database.ExportCSV: %w", err)
	}
	hydrated, err := s.hydrateEntries(ctx, acc, fields, entries)
	if err != nil {
		return nil, "", fmt.Errorf("database.ExportCSV: %w", err)
	}
	data, err := ExportEntriesCSV(fields, hydrated)
	if err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("database-%s.csv", activityID.String()[:8])
	return data, filename, nil
}

func (s *Service) persistEntryUploads(
	ctx context.Context,
	courseID, activityID, entryID uuid.UUID,
	validated []validatedValue,
) ([]string, error) {
	var keys []string
	for i := range validated {
		up := validated[i].Upload
		if up == nil {
			continue
		}
		if s.files == nil {
			return keys, apperr.Invalid("file", "file storage is unavailable")
		}
		objID, err := uuid.NewV7()
		if err != nil {
			return keys, err
		}
		key := fmt.Sprintf("courses/%s/databases/%s/entries/%s/%s%s",
			courseID.String(), activityID.String(), entryID.String(), objID.String(), up.Ext)
		info, err := s.files.Put(ctx, key, bytes.NewReader(up.Data), int64(len(up.Data)), up.ContentType)
		if err != nil {
			return keys, fmt.Errorf("database.persistEntryUploads: %w", err)
		}
		keys = append(keys, key)
		validated[i].KeepFile = &FileValue{
			Key:      key,
			FileName: up.FileName,
			FileSize: info.Size,
			MimeType: up.ContentType,
		}
	}
	return keys, nil
}

func (s *Service) writeValidatedValues(ctx context.Context, tx Tx, entryID uuid.UUID, validated []validatedValue) error {
	for _, v := range validated {
		if v.Empty {
			if err := tx.DeleteEntryValue(ctx, entryID, v.Field.ID); err != nil {
				return err
			}
			continue
		}
		valID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		_, err = tx.UpsertEntryValue(ctx, EntryValue{
			ID:           valID,
			EntryID:      entryID,
			FieldID:      v.Field.ID,
			FieldType:    v.Field.FieldType,
			ValueText:    v.ValueText,
			ValueNumber:  v.ValueNumber,
			ValueBool:    v.ValueBool,
			ValueOptions: v.ValueOptions,
			File:         v.KeepFile,
		}, v.ValueDate)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) hydrateEntries(ctx context.Context, acc access, fields []Field, entries []Entry) ([]Entry, error) {
	if len(entries) == 0 {
		return []Entry{}, nil
	}
	entryIDs := make([]uuid.UUID, len(entries))
	userIDSet := make(map[uuid.UUID]struct{}, len(entries)*2)
	for i, e := range entries {
		entryIDs[i] = e.ID
		userIDSet[e.AuthorID] = struct{}{}
		if e.ApprovedBy != nil {
			userIDSet[*e.ApprovedBy] = struct{}{}
		}
	}
	userIDs := make([]uuid.UUID, 0, len(userIDSet))
	for id := range userIDSet {
		userIDs = append(userIDs, id)
	}

	people, err := s.directory.People(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	valMap, err := s.store.ListValuesByEntries(ctx, entryIDs)
	if err != nil {
		return nil, err
	}

	fieldTypeByID := make(map[uuid.UUID]string, len(fields))
	for _, f := range fields {
		fieldTypeByID[f.ID] = f.FieldType
	}

	out := make([]Entry, len(entries))
	for i, e := range entries {
		author, ok := people[e.AuthorID]
		if !ok {
			author = Person{ID: e.AuthorID, FullName: "Unknown user"}
		}
		e.Author = author
		if e.ApprovedBy != nil {
			if ap, found := people[*e.ApprovedBy]; found {
				e.Approver = &ap
			}
		}
		e.CanEdit = acc.canEdit(e)
		e.CanDelete = acc.canEdit(e)
		e.CanApprove = acc.manage && e.Status == StatusPending

		byField := make(map[uuid.UUID]EntryValue, len(valMap[e.ID]))
		for _, v := range valMap[e.ID] {
			if ft, exists := fieldTypeByID[v.FieldID]; exists {
				v.FieldType = ft
			}
			if v.File != nil && v.File.Key != "" && s.files != nil {
				signedURL, signErr := s.files.SignDownloadURL(v.File.Key, v.File.FileName, DownloadTTL)
				if signErr != nil {
					return nil, fmt.Errorf("database.hydrateEntries sign %s: %w", v.File.Key, signErr)
				}
				v.File.DownloadURL = signedURL
				v.File.DownloadExpiresAt = s.now().UTC().Add(DownloadTTL)
			}
			byField[v.FieldID] = v
		}

		orderedVals := make([]EntryValue, 0, len(byField))
		for _, f := range fields {
			if v, exists := byField[f.ID]; exists {
				orderedVals = append(orderedVals, v)
			}
		}
		e.Values = orderedVals
		out[i] = e
	}
	return out, nil
}

func (s *Service) deleteFilesBestEffort(ctx context.Context, keys []string) {
	if s.files == nil || len(keys) == 0 {
		return
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if err := s.files.Delete(ctx, key); err != nil {
			s.logger.WarnContext(ctx, "database best-effort file delete failed",
				slog.String("key", key), slog.Any("error", err))
		}
	}
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "database publish event failed",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
