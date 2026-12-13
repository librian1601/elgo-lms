package choice

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Handler implements the choice operations of generated.StrictServerInterface.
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

// CreateChoice implements generated.StrictServerInterface.
func (h *Handler) CreateChoice(ctx context.Context, request generated.CreateChoiceRequestObject) (generated.CreateChoiceResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	openAt, err := nullableTime(body.OpenAt)
	if err != nil {
		return nil, err
	}
	closeAt, err := nullableTime(body.CloseAt)
	if err != nil {
		return nil, err
	}
	options := make([]OptionInput, len(body.Options))
	for i, opt := range body.Options {
		maxAns, maxErr := nullableInt32(fmt.Sprintf("options[%d].max_answers", i), opt.MaxAnswers)
		if maxErr != nil {
			return nil, maxErr
		}
		options[i] = OptionInput{Label: opt.Label, MaxAnswers: maxAns}
	}
	created, err := h.service.CreateChoice(ctx, actorID, request.CourseId, request.SectionId, NewChoice{
		Title:         body.Title,
		Summary:       valueOr(body.Summary, ""),
		IsVisible:     valueOr(body.IsVisible, true),
		AllowUpdate:   valueOr(body.AllowUpdate, true),
		AllowMultiple: valueOr(body.AllowMultiple, false),
		ShowResults:   string(valueOr(body.ShowResults, generated.ChoiceShowResultsAfterAnswer)),
		ShowNames:     valueOr(body.ShowNames, false),
		OpenAt:        openAt,
		CloseAt:       closeAt,
		Options:       options,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateChoice201JSONResponse(choiceResponse(created)), nil
}

// GetChoice implements generated.StrictServerInterface.
func (h *Handler) GetChoice(ctx context.Context, request generated.GetChoiceRequestObject) (generated.GetChoiceResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.GetChoice(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetChoice200JSONResponse(choiceResponse(found)), nil
}

// UpdateChoice implements generated.StrictServerInterface.
func (h *Handler) UpdateChoice(ctx context.Context, request generated.UpdateChoiceRequestObject) (generated.UpdateChoiceResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	openAt, err := optionalTime(body.OpenAt)
	if err != nil {
		return nil, err
	}
	closeAt, err := optionalTime(body.CloseAt)
	if err != nil {
		return nil, err
	}
	var options []OptionUpsert
	if body.Options != nil {
		options = make([]OptionUpsert, len(*body.Options))
		for i, opt := range *body.Options {
			maxAns, maxErr := nullableInt32(fmt.Sprintf("options[%d].max_answers", i), opt.MaxAnswers)
			if maxErr != nil {
				return nil, maxErr
			}
			options[i] = OptionUpsert{ID: opt.Id, Label: opt.Label, MaxAnswers: maxAns}
		}
	}
	updated, err := h.service.UpdateChoice(ctx, actorID, request.ActivityId, ChoiceChanges{
		ActivityChanges: ActivityChanges{Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible},
		AllowUpdate:     body.AllowUpdate,
		AllowMultiple:   body.AllowMultiple,
		ShowResults:     (*string)(body.ShowResults),
		ShowNames:       body.ShowNames,
		OpenAt:          openAt,
		CloseAt:         closeAt,
		Options:         options,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateChoice200JSONResponse(choiceResponse(updated)), nil
}

// SubmitChoiceResponse implements generated.StrictServerInterface.
func (h *Handler) SubmitChoiceResponse(ctx context.Context, request generated.SubmitChoiceResponseRequestObject) (generated.SubmitChoiceResponseResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.SubmitResponse(ctx, userID, request.ActivityId, request.Body.OptionIds)
	if err != nil {
		return nil, err
	}
	return generated.SubmitChoiceResponse200JSONResponse(choiceResponse(updated)), nil
}

// ExportChoiceCsv implements generated.StrictServerInterface.
func (h *Handler) ExportChoiceCsv(ctx context.Context, request generated.ExportChoiceCsvRequestObject) (generated.ExportChoiceCsvResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	export, err := h.service.ExportCSV(ctx, actorID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	disposition := storage.ContentDisposition(export.Filename)
	cache := "private, no-store"
	return generated.ExportChoiceCsv200TextcsvCharsetUtf8Response{
		Body:          bytes.NewReader(export.Content),
		ContentLength: int64(len(export.Content)),
		Headers: generated.ExportChoiceCsv200ResponseHeaders{
			ContentDisposition: &disposition,
			CacheControl:       &cache,
		},
	}, nil
}

func choiceResponse(c Choice) generated.Choice {
	options := make([]generated.ChoiceOption, len(c.Options))
	for i, opt := range c.Options {
		out := generated.ChoiceOption{
			Id:             opt.ID,
			Label:          opt.Label,
			MaxAnswers:     int32ToNullableInt(opt.MaxAnswers),
			Position:       int(opt.Position),
			IsFull:         opt.IsFull,
			RemainingSlots: intPtrToNullableInt(opt.RemainingSlots),
			ResponseCount:  intPtrToNullableInt(opt.ResponseCount),
		}
		if opt.Respondents != nil {
			respondents := make([]generated.ChoiceRespondent, len(opt.Respondents))
			for j, r := range opt.Respondents {
				resp := generated.ChoiceRespondent{
					UserId:      r.UserID,
					FullName:    r.FullName,
					RespondedAt: r.RespondedAt,
				}
				if r.Email != "" {
					email := r.Email
					resp.Email = &email
				}
				if r.AvatarURL != "" {
					avatar := r.AvatarURL
					resp.AvatarUrl = &avatar
				}
				respondents[j] = resp
			}
			out.Respondents = &respondents
		}
		options[i] = out
	}

	myOptionIDs := c.MyOptionIDs
	if myOptionIDs == nil {
		myOptionIDs = []uuid.UUID{}
	}

	return generated.Choice{
		Activity:       activityResponse(c.Activity),
		AllowUpdate:    c.Settings.AllowUpdate,
		AllowMultiple:  c.Settings.AllowMultiple,
		ShowResults:    generated.ChoiceShowResults(c.Settings.ShowResults),
		ShowNames:      c.Settings.ShowNames,
		OpenAt:         timePtrToNullable(c.Settings.OpenAt),
		CloseAt:        timePtrToNullable(c.Settings.CloseAt),
		Options:        options,
		MyOptionIds:    myOptionIDs,
		TotalResponses: intPtrToNullableInt(c.TotalResponses),
		ResultsVisible: c.ResultsVisible,
		IsOpen:         c.IsOpen,
		CanRespond:     c.CanRespond,
		CanManage:      c.CanManage,
	}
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

func nullableTime(n nullable.Nullable[time.Time]) (*time.Time, error) {
	if !n.IsSpecified() || n.IsNull() {
		return nil, nil
	}
	v, err := n.Get()
	if err != nil {
		return nil, fmt.Errorf("choice: %w: %w", apperr.ErrValidation, err)
	}
	u := v.UTC()
	return &u, nil
}

func optionalTime(n nullable.Nullable[time.Time]) (OptionalTime, error) {
	if !n.IsSpecified() {
		return OptionalTime{}, nil
	}
	if n.IsNull() {
		return OptionalTime{Set: true, Value: nil}, nil
	}
	v, err := n.Get()
	if err != nil {
		return OptionalTime{}, fmt.Errorf("choice: %w: %w", apperr.ErrValidation, err)
	}
	u := v.UTC()
	return OptionalTime{Set: true, Value: &u}, nil
}

func nullableInt32(field string, n nullable.Nullable[int]) (*int32, error) {
	if !n.IsSpecified() || n.IsNull() {
		return nil, nil
	}
	v, err := n.Get()
	if err != nil {
		return nil, fmt.Errorf("choice: %w: %w", apperr.ErrValidation, err)
	}
	if v < 0 || v > math.MaxInt32 {
		return nil, apperr.Invalid(field, "is out of range")
	}
	val := int32(v)
	return &val, nil
}

func int32ToNullableInt(v *int32) nullable.Nullable[int] {
	if v == nil {
		return nullable.NewNullNullable[int]()
	}
	return nullable.NewNullableWithValue(int(*v))
}

func intPtrToNullableInt(v *int) nullable.Nullable[int] {
	if v == nil {
		return nullable.NewNullNullable[int]()
	}
	return nullable.NewNullableWithValue(*v)
}

func timePtrToNullable(t *time.Time) nullable.Nullable[time.Time] {
	if t == nil {
		return nullable.NewNullNullable[time.Time]()
	}
	return nullable.NewNullableWithValue(t.UTC())
}
