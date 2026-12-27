package stickynotes

import (
	"context"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// Handler implements the Sticky Notes operations of generated.StrictServerInterface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return userID, nil
}

// CreateStickyNotes implements generated.StrictServerInterface.
func (h *Handler) CreateStickyNotes(ctx context.Context, request generated.CreateStickyNotesRequestObject) (generated.CreateStickyNotesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	maxNotes, err := optionalInt(body.MaxNotesPerUser)
	if err != nil {
		return nil, err
	}
	created, err := h.service.CreateBoard(ctx, actorID, request.CourseId, request.SectionId, NewBoard{
		Title:            body.Title,
		Summary:          valueOr(body.Summary, ""),
		IsVisible:        valueOr(body.IsVisible, true),
		AllowVotes:       valueOr(body.AllowVotes, true),
		AnonymousAuthors: valueOr(body.AnonymousAuthors, false),
		MaxNotesPerUser:  maxNotes.Value,
		Locked:           valueOr(body.Locked, false),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateStickyNotes201JSONResponse(boardResponse(created)), nil
}

// GetStickyNotes implements generated.StrictServerInterface.
func (h *Handler) GetStickyNotes(ctx context.Context, request generated.GetStickyNotesRequestObject) (generated.GetStickyNotesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	board, err := h.service.GetBoard(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetStickyNotes200JSONResponse(boardResponse(board)), nil
}

// UpdateStickyNotes implements generated.StrictServerInterface.
func (h *Handler) UpdateStickyNotes(ctx context.Context, request generated.UpdateStickyNotesRequestObject) (generated.UpdateStickyNotesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	maxNotes, err := optionalInt(body.MaxNotesPerUser)
	if err != nil {
		return nil, err
	}
	updated, err := h.service.UpdateBoard(ctx, actorID, request.ActivityId, Changes{
		ActivityChanges:  ActivityChanges{Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible},
		AllowVotes:       body.AllowVotes,
		AnonymousAuthors: body.AnonymousAuthors,
		MaxNotesPerUser:  maxNotes,
		Locked:           body.Locked,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateStickyNotes200JSONResponse(boardResponse(updated)), nil
}

// CreateStickyNoteColumn implements generated.StrictServerInterface.
func (h *Handler) CreateStickyNoteColumn(ctx context.Context, request generated.CreateStickyNoteColumnRequestObject) (generated.CreateStickyNoteColumnResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	tone := ""
	if body.Tone != nil {
		tone = string(*body.Tone)
	}
	col, err := h.service.CreateColumn(ctx, actorID, request.ActivityId, ColumnInput{
		Title: body.Title, Tone: tone,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateStickyNoteColumn201JSONResponse(columnResponse(col)), nil
}

// UpdateStickyNoteColumn implements generated.StrictServerInterface.
func (h *Handler) UpdateStickyNoteColumn(ctx context.Context, request generated.UpdateStickyNoteColumnRequestObject) (generated.UpdateStickyNoteColumnResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	var tone *string
	if body.Tone != nil {
		t := string(*body.Tone)
		tone = &t
	}
	col, err := h.service.UpdateColumn(ctx, actorID, request.ActivityId, request.ColumnId, ColumnChanges{
		Title: body.Title, Tone: tone,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateStickyNoteColumn200JSONResponse(columnResponse(col)), nil
}

// DeleteStickyNoteColumn implements generated.StrictServerInterface.
func (h *Handler) DeleteStickyNoteColumn(ctx context.Context, request generated.DeleteStickyNoteColumnRequestObject) (generated.DeleteStickyNoteColumnResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteColumn(ctx, actorID, request.ActivityId, request.ColumnId); err != nil {
		return nil, err
	}
	return generated.DeleteStickyNoteColumn204Response{}, nil
}

// ReorderStickyNoteColumns implements generated.StrictServerInterface.
func (h *Handler) ReorderStickyNoteColumns(ctx context.Context, request generated.ReorderStickyNoteColumnsRequestObject) (generated.ReorderStickyNoteColumnsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	cols, err := h.service.ReorderColumns(ctx, actorID, request.ActivityId, request.Body.ColumnIds)
	if err != nil {
		return nil, err
	}
	items := make([]generated.StickyNoteColumn, len(cols))
	for i, col := range cols {
		items[i] = columnResponse(col)
	}
	return generated.ReorderStickyNoteColumns200JSONResponse{Items: items}, nil
}

// CreateStickyNote implements generated.StrictServerInterface.
func (h *Handler) CreateStickyNote(ctx context.Context, request generated.CreateStickyNoteRequestObject) (generated.CreateStickyNoteResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	note, err := h.service.CreateNote(ctx, userID, request.ActivityId, NoteInput{
		ColumnID: request.Body.ColumnId, Body: request.Body.Body,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateStickyNote201JSONResponse(noteResponse(note)), nil
}

// UpdateStickyNote implements generated.StrictServerInterface.
func (h *Handler) UpdateStickyNote(ctx context.Context, request generated.UpdateStickyNoteRequestObject) (generated.UpdateStickyNoteResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	note, err := h.service.UpdateNote(ctx, userID, request.ActivityId, request.NoteId, NoteChanges{
		Body: request.Body.Body, ColumnID: request.Body.ColumnId,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateStickyNote200JSONResponse(noteResponse(note)), nil
}

// DeleteStickyNote implements generated.StrictServerInterface.
func (h *Handler) DeleteStickyNote(ctx context.Context, request generated.DeleteStickyNoteRequestObject) (generated.DeleteStickyNoteResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteNote(ctx, userID, request.ActivityId, request.NoteId); err != nil {
		return nil, err
	}
	return generated.DeleteStickyNote204Response{}, nil
}

// ToggleStickyNoteVote implements generated.StrictServerInterface.
func (h *Handler) ToggleStickyNoteVote(ctx context.Context, request generated.ToggleStickyNoteVoteRequestObject) (generated.ToggleStickyNoteVoteResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.service.ToggleVote(ctx, userID, request.ActivityId, request.NoteId)
	if err != nil {
		return nil, err
	}
	return generated.ToggleStickyNoteVote200JSONResponse{
		NoteId:    res.NoteID,
		Voted:     res.Voted,
		VoteCount: res.VoteCount,
	}, nil
}

func optionalInt(n nullable.Nullable[int]) (OptionalInt, error) {
	if !n.IsSpecified() {
		return OptionalInt{}, nil
	}
	if n.IsNull() {
		return OptionalInt{Set: true, Value: nil}, nil
	}
	v, err := n.Get()
	if err != nil {
		return OptionalInt{}, apperr.ErrValidation
	}
	return OptionalInt{Set: true, Value: &v}, nil
}

func boardResponse(b Board) generated.StickyNotesBoard {
	cols := make([]generated.StickyNoteColumn, len(b.Columns))
	for i, col := range b.Columns {
		cols[i] = columnResponse(col)
	}
	maxNotes := nullable.NewNullNullable[int]()
	if b.Settings.MaxNotesPerUser != nil {
		maxNotes = nullable.NewNullableWithValue(*b.Settings.MaxNotesPerUser)
	}
	return generated.StickyNotesBoard{
		Activity:         activityResponse(b.Activity),
		AllowVotes:       b.Settings.AllowVotes,
		AnonymousAuthors: b.Settings.AnonymousAuthors,
		MaxNotesPerUser:  maxNotes,
		Locked:           b.Settings.Locked,
		MyNoteCount:      b.MyNoteCount,
		CanAddNote:       b.CanAddNote,
		CanVote:          b.CanVote,
		CanManage:        b.CanManage,
		Columns:          cols,
	}
}

func columnResponse(c ColumnView) generated.StickyNoteColumn {
	notes := make([]generated.StickyNote, len(c.Notes))
	for i, note := range c.Notes {
		notes[i] = noteResponse(note)
	}
	return generated.StickyNoteColumn{
		Id:         c.ID,
		ActivityId: c.ActivityID,
		Title:      c.Title,
		Position:   int(c.Position),
		Tone:       generated.StickyNoteColumnTone(c.Tone),
		Notes:      notes,
		CreatedAt:  c.CreatedAt,
		UpdatedAt:  c.UpdatedAt,
	}
}

func noteResponse(n NoteView) generated.StickyNote {
	resp := generated.StickyNote{
		Id:         n.ID,
		ActivityId: n.ActivityID,
		ColumnId:   n.ColumnID,
		Body:       n.Body,
		Position:   int(n.Position),
		VoteCount:  n.VoteCount,
		MyVoted:    n.MyVoted,
		IsMine:     n.IsMine,
		CanEdit:    n.CanEdit,
		CanDelete:  n.CanDelete,
		CanMove:    n.CanMove,
		CreatedAt:  n.CreatedAt,
		UpdatedAt:  n.UpdatedAt,
	}
	if n.Author != nil {
		author := generated.StickyNoteAuthor{Id: n.Author.ID, FullName: n.Author.FullName}
		if n.Author.AvatarURL != "" {
			author.AvatarUrl = &n.Author.AvatarURL
		}
		resp.Author = &author
	}
	return resp
}

func activityResponse(a Activity) generated.Activity {
	return generated.Activity{
		Id:        a.ID,
		CourseId:  a.CourseID,
		SectionId: a.SectionID,
		Kind:      generated.ActivityKind(a.Kind),
		Title:     a.Title,
		Summary:   a.Summary,
		Position:  int(a.Position),
		IsVisible: a.IsVisible,
		CreatedAt: a.CreatedAt,
		UpdatedAt: a.UpdatedAt,
	}
}

func valueOr[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}
