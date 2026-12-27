package stickynotes

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// Querier reads sticky notes boards, columns, and notes.
type Querier interface {
	GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ListColumns(ctx context.Context, activityID uuid.UUID) ([]Column, error)
	GetColumn(ctx context.Context, activityID, columnID uuid.UUID) (Column, error)
	CountColumns(ctx context.Context, activityID uuid.UUID) (int, error)
	ListNotes(ctx context.Context, activityID, viewerID uuid.UUID) ([]Note, error)
	GetNote(ctx context.Context, activityID, noteID uuid.UUID) (Note, error)
	CountUserNotes(ctx context.Context, activityID, userID uuid.UUID) (int, error)
	GetVoteStats(ctx context.Context, noteID, viewerID uuid.UUID) (voteCount int, myVoted bool, err error)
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
	CreateColumn(ctx context.Context, col Column) (Column, error)
	UpdateColumn(ctx context.Context, col Column) (Column, error)
	DeleteColumn(ctx context.Context, activityID, columnID uuid.UUID) error
	ReorderColumns(ctx context.Context, activityID uuid.UUID, columnIDs []uuid.UUID) error
	LockNote(ctx context.Context, activityID, noteID uuid.UUID) (Note, error)
	CreateNote(ctx context.Context, note Note) (Note, error)
	UpdateNoteBody(ctx context.Context, activityID, noteID uuid.UUID, body string) (Note, error)
	MoveNote(ctx context.Context, activityID, noteID, targetColumnID uuid.UUID, body string, oldColumnID uuid.UUID, oldPosition int32) (Note, error)
	DeleteNote(ctx context.Context, activityID, noteID uuid.UUID) error
	ToggleVote(ctx context.Context, noteID, userID uuid.UUID) (voted bool, voteCount int, err error)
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

// Service implements Sticky Notes rules and authorization checks.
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
	if act.Kind != KindStickyNotes {
		return access{}, fmt.Errorf("not a sticky notes board: %w", apperr.ErrNotFound)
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

// CreateBoard adds a sticky notes activity to a course section. Requires activity:manage.
func (s *Service) CreateBoard(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewBoard) (Board, error) {
	if err := checkMaxNotesPerUser(input.MaxNotesPerUser); err != nil {
		return Board{}, err
	}
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Board{}, fmt.Errorf("stickynotes.CreateBoard: %w", err)
	}
	activityID, err := uuid.NewV7()
	if err != nil {
		return Board{}, fmt.Errorf("stickynotes.CreateBoard: %w", err)
	}
	created := access{member: member{userID: actorID, manage: true}}
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created.activity, txErr = tx.CreateActivity(ctx, Activity{
			ID:        activityID,
			CourseID:  courseID,
			SectionID: sectionID,
			Kind:      KindStickyNotes,
			Title:     input.Title,
			Summary:   input.Summary,
			IsVisible: input.IsVisible,
			CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		created.settings, txErr = tx.CreateSettings(ctx, Settings{
			ActivityID:       activityID,
			AllowVotes:       input.AllowVotes,
			AnonymousAuthors: input.AnonymousAuthors,
			MaxNotesPerUser:  input.MaxNotesPerUser,
			Locked:           input.Locked,
		})
		return txErr
	})
	if err != nil {
		return Board{}, fmt.Errorf("stickynotes.CreateBoard: %w", err)
	}
	s.activities.AnnounceCreated(ctx, created.activity, actorID)
	return s.boardView(ctx, created)
}

// GetBoard returns the board settings, ordered columns, and notes for the caller.
func (s *Service) GetBoard(ctx context.Context, userID, activityID uuid.UUID) (Board, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Board{}, fmt.Errorf("stickynotes.GetBoard: %w", err)
	}
	return s.boardView(ctx, found)
}

// UpdateBoard changes board settings or activity metadata. Requires activity:manage.
func (s *Service) UpdateBoard(ctx context.Context, actorID, activityID uuid.UUID, changes Changes) (Board, error) {
	if changes.MaxNotesPerUser.Set {
		if err := checkMaxNotesPerUser(changes.MaxNotesPerUser.Value); err != nil {
			return Board{}, err
		}
	}
	updated, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return Board{}, fmt.Errorf("stickynotes.UpdateBoard: %w", err)
	}
	if !updated.manage {
		return Board{}, fmt.Errorf("stickynotes.UpdateBoard: %w", apperr.ErrForbidden)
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
		return Board{}, fmt.Errorf("stickynotes.UpdateBoard: %w", err)
	}
	s.activities.AnnounceUpdated(ctx, updated.activity, actorID)
	return s.boardView(ctx, updated)
}

func (c Changes) apply(settings Settings) Settings {
	if c.AllowVotes != nil {
		settings.AllowVotes = *c.AllowVotes
	}
	if c.AnonymousAuthors != nil {
		settings.AnonymousAuthors = *c.AnonymousAuthors
	}
	if c.MaxNotesPerUser.Set {
		settings.MaxNotesPerUser = c.MaxNotesPerUser.Value
	}
	if c.Locked != nil {
		settings.Locked = *c.Locked
	}
	return settings
}

// CreateColumn appends a new column to the board. Requires activity:manage.
func (s *Service) CreateColumn(ctx context.Context, actorID, activityID uuid.UUID, input ColumnInput) (ColumnView, error) {
	title, err := checkColumnTitle(input.Title)
	if err != nil {
		return ColumnView{}, err
	}
	tone, err := checkColumnTone(input.Tone)
	if err != nil {
		return ColumnView{}, err
	}
	found, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return ColumnView{}, fmt.Errorf("stickynotes.CreateColumn: %w", err)
	}
	if !found.manage {
		return ColumnView{}, fmt.Errorf("stickynotes.CreateColumn: %w", apperr.ErrForbidden)
	}
	colID, err := uuid.NewV7()
	if err != nil {
		return ColumnView{}, fmt.Errorf("stickynotes.CreateColumn: %w", err)
	}
	var created Column
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		count, txErr := tx.CountColumns(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if count >= maxColumns {
			return errTooManyColumns()
		}
		created, txErr = tx.CreateColumn(ctx, Column{
			ID: colID, ActivityID: activityID, Title: title, Tone: tone,
		})
		return txErr
	})
	if err != nil {
		return ColumnView{}, fmt.Errorf("stickynotes.CreateColumn: %w", err)
	}
	return ColumnView{Column: created, Notes: []NoteView{}}, nil
}

// UpdateColumn renames or re-tones a column. Requires activity:manage.
func (s *Service) UpdateColumn(ctx context.Context, actorID, activityID, columnID uuid.UUID, changes ColumnChanges) (ColumnView, error) {
	if changes.Title == nil && changes.Tone == nil {
		return ColumnView{}, apperr.Invalid("body", "at least one field is required")
	}
	var nextTitle string
	var nextTone string
	var err error
	if changes.Title != nil {
		nextTitle, err = checkColumnTitle(*changes.Title)
		if err != nil {
			return ColumnView{}, err
		}
	}
	if changes.Tone != nil {
		nextTone, err = checkColumnTone(*changes.Tone)
		if err != nil {
			return ColumnView{}, err
		}
	}
	found, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return ColumnView{}, fmt.Errorf("stickynotes.UpdateColumn: %w", err)
	}
	if !found.manage {
		return ColumnView{}, fmt.Errorf("stickynotes.UpdateColumn: %w", apperr.ErrForbidden)
	}
	var updated Column
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		col, txErr := tx.GetColumn(ctx, activityID, columnID)
		if txErr != nil {
			return txErr
		}
		if changes.Title != nil {
			col.Title = nextTitle
		}
		if changes.Tone != nil {
			col.Tone = nextTone
		}
		updated, txErr = tx.UpdateColumn(ctx, col)
		return txErr
	})
	if err != nil {
		return ColumnView{}, fmt.Errorf("stickynotes.UpdateColumn: %w", err)
	}
	return s.columnView(ctx, found, updated)
}

// DeleteColumn removes a column and all notes inside it. Requires activity:manage.
func (s *Service) DeleteColumn(ctx context.Context, actorID, activityID, columnID uuid.UUID) error {
	found, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return fmt.Errorf("stickynotes.DeleteColumn: %w", err)
	}
	if !found.manage {
		return fmt.Errorf("stickynotes.DeleteColumn: %w", apperr.ErrForbidden)
	}
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		return tx.DeleteColumn(ctx, activityID, columnID)
	})
	if err != nil {
		return fmt.Errorf("stickynotes.DeleteColumn: %w", err)
	}
	return nil
}

// ReorderColumns sets the display order of all columns on the board. Requires activity:manage.
func (s *Service) ReorderColumns(ctx context.Context, actorID, activityID uuid.UUID, columnIDs []uuid.UUID) ([]ColumnView, error) {
	found, err := s.read(ctx, actorID, activityID)
	if err != nil {
		return nil, fmt.Errorf("stickynotes.ReorderColumns: %w", err)
	}
	if !found.manage {
		return nil, fmt.Errorf("stickynotes.ReorderColumns: %w", apperr.ErrForbidden)
	}
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		existing, txErr := tx.ListColumns(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if txErr = checkColumnOrder(existing, columnIDs); txErr != nil {
			return txErr
		}
		return tx.ReorderColumns(ctx, activityID, columnIDs)
	})
	if err != nil {
		return nil, fmt.Errorf("stickynotes.ReorderColumns: %w", err)
	}
	board, err := s.boardView(ctx, found)
	if err != nil {
		return nil, fmt.Errorf("stickynotes.ReorderColumns: %w", err)
	}
	return board.Columns, nil
}

// CreateNote posts a new note to a column and publishes EventNoteCreated after commit.
func (s *Service) CreateNote(ctx context.Context, userID, activityID uuid.UUID, input NoteInput) (NoteView, error) {
	body, err := checkNoteBody(input.Body)
	if err != nil {
		return NoteView{}, err
	}
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return NoteView{}, fmt.Errorf("stickynotes.CreateNote: %w", err)
	}
	noteID, err := uuid.NewV7()
	if err != nil {
		return NoteView{}, fmt.Errorf("stickynotes.CreateNote: %w", err)
	}
	now := s.now().UTC()
	var created Note
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if found.settings, txErr = tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		myCount := 0
		if !found.manage && found.settings.MaxNotesPerUser != nil {
			if myCount, txErr = tx.CountUserNotes(ctx, activityID, userID); txErr != nil {
				return txErr
			}
		}
		if txErr = found.checkAddNote(found.settings, myCount); txErr != nil {
			return txErr
		}
		if _, txErr = tx.GetColumn(ctx, activityID, input.ColumnID); txErr != nil {
			return txErr
		}
		created, txErr = tx.CreateNote(ctx, Note{
			ID:         noteID,
			ActivityID: activityID,
			ColumnID:   input.ColumnID,
			AuthorID:   userID,
			Body:       body,
		})
		return txErr
	})
	if err != nil {
		return NoteView{}, fmt.Errorf("stickynotes.CreateNote: %w", err)
	}
	s.publish(ctx, NoteCreated{
		ActivityID: activityID,
		CourseID:   found.activity.CourseID,
		NoteID:     created.ID,
		ColumnID:   created.ColumnID,
		AuthorID:   userID,
		OccurredAt: now,
	})
	return s.noteView(ctx, found, created)
}

// UpdateNote edits a note's text and/or moves it to another column.
func (s *Service) UpdateNote(ctx context.Context, userID, activityID, noteID uuid.UUID, changes NoteChanges) (NoteView, error) {
	if changes.Body == nil && changes.ColumnID == nil {
		return NoteView{}, apperr.Invalid("body", "at least one field is required")
	}
	var nextBody string
	var err error
	if changes.Body != nil {
		nextBody, err = checkNoteBody(*changes.Body)
		if err != nil {
			return NoteView{}, err
		}
	}
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return NoteView{}, fmt.Errorf("stickynotes.UpdateNote: %w", err)
	}
	var updated Note
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if found.settings, txErr = tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		note, txErr := tx.GetNote(ctx, activityID, noteID)
		if txErr != nil {
			return txErr
		}
		if txErr = found.checkModifyNote(found.settings, note); txErr != nil {
			return txErr
		}
		bodyToWrite := note.Body
		if changes.Body != nil {
			bodyToWrite = nextBody
		}
		if changes.ColumnID != nil && *changes.ColumnID != note.ColumnID {
			if _, txErr = tx.GetColumn(ctx, activityID, *changes.ColumnID); txErr != nil {
				return txErr
			}
			updated, txErr = tx.MoveNote(ctx, activityID, noteID, *changes.ColumnID, bodyToWrite, note.ColumnID, note.Position)
		} else {
			updated, txErr = tx.UpdateNoteBody(ctx, activityID, noteID, bodyToWrite)
		}
		if txErr != nil {
			return txErr
		}
		updated.VoteCount, updated.MyVoted, txErr = tx.GetVoteStats(ctx, noteID, userID)
		return txErr
	})
	if err != nil {
		return NoteView{}, fmt.Errorf("stickynotes.UpdateNote: %w", err)
	}
	return s.noteView(ctx, found, updated)
}

// DeleteNote deletes a note and closes the position gap in its column.
func (s *Service) DeleteNote(ctx context.Context, userID, activityID, noteID uuid.UUID) error {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return fmt.Errorf("stickynotes.DeleteNote: %w", err)
	}
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if found.settings, txErr = tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		note, txErr := tx.GetNote(ctx, activityID, noteID)
		if txErr != nil {
			return txErr
		}
		if txErr = found.checkModifyNote(found.settings, note); txErr != nil {
			return txErr
		}
		return tx.DeleteNote(ctx, activityID, noteID)
	})
	if err != nil {
		return fmt.Errorf("stickynotes.DeleteNote: %w", err)
	}
	return nil
}

// ToggleVote adds or removes the caller's vote on noteID.
func (s *Service) ToggleVote(ctx context.Context, userID, activityID, noteID uuid.UUID) (VoteResult, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return VoteResult{}, fmt.Errorf("stickynotes.ToggleVote: %w", err)
	}
	var result VoteResult
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if found.settings, txErr = tx.ShareSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		if txErr = found.checkVote(found.settings); txErr != nil {
			return txErr
		}
		if _, txErr = tx.LockNote(ctx, activityID, noteID); txErr != nil {
			return txErr
		}
		voted, count, txErr := tx.ToggleVote(ctx, noteID, userID)
		if txErr != nil {
			return txErr
		}
		result = VoteResult{NoteID: noteID, Voted: voted, VoteCount: count}
		return nil
	})
	if err != nil {
		return VoteResult{}, fmt.Errorf("stickynotes.ToggleVote: %w", err)
	}
	return result, nil
}

func (s *Service) boardView(ctx context.Context, found access) (Board, error) {
	cols, err := s.store.ListColumns(ctx, found.activity.ID)
	if err != nil {
		return Board{}, fmt.Errorf("stickynotes.boardView: %w", err)
	}
	notes, err := s.store.ListNotes(ctx, found.activity.ID, found.userID)
	if err != nil {
		return Board{}, fmt.Errorf("stickynotes.boardView: %w", err)
	}
	noteViews, err := s.noteViews(ctx, found, notes)
	if err != nil {
		return Board{}, fmt.Errorf("stickynotes.boardView: %w", err)
	}
	myCount := 0
	byCol := make(map[uuid.UUID][]NoteView, len(cols))
	for _, note := range noteViews {
		if note.IsMine {
			myCount++
		}
		byCol[note.ColumnID] = append(byCol[note.ColumnID], note)
	}
	columnViews := make([]ColumnView, len(cols))
	for i, col := range cols {
		colNotes := byCol[col.ID]
		if colNotes == nil {
			colNotes = []NoteView{}
		}
		columnViews[i] = ColumnView{Column: col, Notes: colNotes}
	}
	return Board{
		Activity:    found.activity,
		Settings:    found.settings,
		MyNoteCount: myCount,
		CanAddNote:  found.canAddNote(found.settings, myCount),
		CanVote:     found.canVote(found.settings),
		CanManage:   found.manage,
		Columns:     columnViews,
	}, nil
}

func (s *Service) columnView(ctx context.Context, found access, col Column) (ColumnView, error) {
	notes, err := s.store.ListNotes(ctx, found.activity.ID, found.userID)
	if err != nil {
		return ColumnView{}, fmt.Errorf("stickynotes.columnView: %w", err)
	}
	colNotes := make([]Note, 0)
	for _, note := range notes {
		if note.ColumnID == col.ID {
			colNotes = append(colNotes, note)
		}
	}
	views, err := s.noteViews(ctx, found, colNotes)
	if err != nil {
		return ColumnView{}, fmt.Errorf("stickynotes.columnView: %w", err)
	}
	return ColumnView{Column: col, Notes: views}, nil
}

func (s *Service) noteView(ctx context.Context, found access, note Note) (NoteView, error) {
	views, err := s.noteViews(ctx, found, []Note{note})
	if err != nil {
		return NoteView{}, err
	}
	return views[0], nil
}

func (s *Service) noteViews(ctx context.Context, found access, notes []Note) ([]NoteView, error) {
	views := make([]NoteView, len(notes))
	if len(notes) == 0 {
		return views, nil
	}
	var people map[uuid.UUID]Person
	if found.seesAuthor(found.settings) {
		seen := make(map[uuid.UUID]bool, len(notes))
		ids := make([]uuid.UUID, 0, len(notes))
		for _, note := range notes {
			if !seen[note.AuthorID] {
				seen[note.AuthorID] = true
				ids = append(ids, note.AuthorID)
			}
		}
		var err error
		people, err = s.directory.People(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("stickynotes.noteViews: %w", err)
		}
	}
	for i, note := range notes {
		canModify := found.canModifyNote(found.settings, note)
		view := NoteView{
			Note:      note,
			IsMine:    note.AuthorID == found.userID,
			CanEdit:   canModify,
			CanDelete: canModify,
			CanMove:   canModify,
		}
		if people != nil {
			if person, known := people[note.AuthorID]; known {
				view.Author = &person
			}
		}
		views[i] = view
	}
	return views, nil
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "stickynotes: publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
