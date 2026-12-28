package quiz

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

const (
	defaultPageSize     = 20
	maxPageSize         = 100
	maxQuestionPageSize = 500
)

// Handler implements the quiz operations of the strict server interface.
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

// pageFrom applies the defaults and limits of the paging parameters.
func pageFrom(limit, offset *int) (Page, error) {
	return pageWithCap(limit, offset, maxPageSize)
}

// questionPageFrom applies paging bounds for the question bank listing,
// permitting up to maxQuestionPageSize (500) items for Show-all picker mode.
func questionPageFrom(limit, offset *int) (Page, error) {
	return pageWithCap(limit, offset, maxQuestionPageSize)
}

func pageWithCap(limit, offset *int, maxSize int) (Page, error) {
	size, skip := valueOr(limit, defaultPageSize), valueOr(offset, 0)
	if size < 1 || size > maxSize {
		return Page{}, apperr.Invalid("limit", fmt.Sprintf("must be between 1 and %d", maxSize))
	}
	if skip < 0 || skip > math.MaxInt32 {
		return Page{}, apperr.Invalid("offset", "is out of range")
	}
	return Page{Limit: int32(size), Offset: int32(skip)}, nil // #nosec G115 -- range checked above
}

// int32Of narrows an optional integer of the request.
func int32Of(field string, value *int) (*int32, error) {
	if value == nil {
		return nil, nil
	}
	if *value < math.MinInt32 || *value > math.MaxInt32 {
		return nil, apperr.Invalid(field, "is out of range")
	}
	narrowed := int32(*value) // #nosec G115 -- range checked above
	return &narrowed, nil
}

// optional reads a field that can be omitted, null or a value.
func optional[T, U any](field nullable.Nullable[T], convert func(T) (U, error)) (Optional[U], error) {
	if !field.IsSpecified() {
		return Optional[U]{}, nil
	}
	if field.IsNull() {
		return Optional[U]{Set: true}, nil
	}
	value, err := field.Get()
	if err != nil {
		return Optional[U]{}, fmt.Errorf("quiz: %w: %w", apperr.ErrValidation, err)
	}
	converted, err := convert(value)
	if err != nil {
		return Optional[U]{}, err
	}
	return Optional[U]{Set: true, Value: &converted}, nil
}

func sameTime(t time.Time) (time.Time, error) { return t, nil }

func sameUUID(id uuid.UUID) (uuid.UUID, error) { return id, nil }

func sameFloat(v float64) (float64, error) { return v, nil }

// ---- question categories ----

// ListQuestionCategories implements generated.StrictServerInterface.
func (h *Handler) ListQuestionCategories(ctx context.Context, request generated.ListQuestionCategoriesRequestObject) (generated.ListQuestionCategoriesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.ListQuestionCategories(ctx, userID, request.CourseId)
	if err != nil {
		return nil, err
	}
	items := make([]generated.QuestionCategory, len(found))
	for i, cat := range found {
		items[i] = questionCategoryResponse(cat)
	}
	return generated.ListQuestionCategories200JSONResponse{Items: items}, nil
}

// CreateQuestionCategory implements generated.StrictServerInterface.
func (h *Handler) CreateQuestionCategory(ctx context.Context, request generated.CreateQuestionCategoryRequestObject) (generated.CreateQuestionCategoryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	pos, err := int32Of("position", body.Position)
	if err != nil {
		return nil, err
	}
	created, err := h.service.CreateQuestionCategory(ctx, userID, request.CourseId, NewQuestionCategory{
		ParentID:    body.ParentId,
		Name:        body.Name,
		Description: valueOr(body.Description, ""),
		Position:    valueOr(pos, 0),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateQuestionCategory201JSONResponse(questionCategoryResponse(created)), nil
}

// UpdateQuestionCategory implements generated.StrictServerInterface.
func (h *Handler) UpdateQuestionCategory(ctx context.Context, request generated.UpdateQuestionCategoryRequestObject) (generated.UpdateQuestionCategoryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	parentID, err := optional(body.ParentId, sameUUID)
	if err != nil {
		return nil, err
	}
	pos, err := int32Of("position", body.Position)
	if err != nil {
		return nil, err
	}
	updated, err := h.service.UpdateQuestionCategory(ctx, userID, request.CourseId, request.CategoryId, QuestionCategoryChanges{
		ParentID:    parentID,
		Name:        body.Name,
		Description: body.Description,
		Position:    pos,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateQuestionCategory200JSONResponse(questionCategoryResponse(updated)), nil
}

// DeleteQuestionCategory implements generated.StrictServerInterface.
func (h *Handler) DeleteQuestionCategory(ctx context.Context, request generated.DeleteQuestionCategoryRequestObject) (generated.DeleteQuestionCategoryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteQuestionCategory(ctx, userID, request.CourseId, request.CategoryId, request.Params.MoveToCategoryId); err != nil {
		return nil, err
	}
	return generated.DeleteQuestionCategory204Response{}, nil
}

// MoveQuestions implements generated.StrictServerInterface.
func (h *Handler) MoveQuestions(ctx context.Context, request generated.MoveQuestionsRequestObject) (generated.MoveQuestionsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	result, err := h.service.MoveQuestions(ctx, userID, request.CourseId, body.QuestionIds, body.TargetCategoryId)
	if err != nil {
		return nil, err
	}
	return generated.MoveQuestions200JSONResponse{
		MovedCount:       result.MovedCount,
		TargetCategoryId: result.TargetCategoryID,
	}, nil
}

// BulkDeleteQuestions implements generated.StrictServerInterface.
func (h *Handler) BulkDeleteQuestions(ctx context.Context, request generated.BulkDeleteQuestionsRequestObject) (generated.BulkDeleteQuestionsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	result, err := h.service.BulkDeleteQuestions(ctx, userID, request.CourseId, request.Body.QuestionIds)
	if err != nil {
		return nil, err
	}
	skipped := make([]generated.SkippedQuestion, len(result.Skipped))
	for i, question := range result.Skipped {
		skipped[i] = generated.SkippedQuestion{
			QuestionId: question.QuestionID, Reason: generated.QuestionSkipReason(question.Reason),
		}
	}
	return generated.BulkDeleteQuestions200JSONResponse{
		DeletedCount: int64(len(result.DeletedIDs)), DeletedIds: result.DeletedIDs,
		SkippedCount: int64(len(skipped)), Skipped: skipped,
	}, nil
}

// ---- question bank ----

// ListQuestions implements generated.StrictServerInterface.
func (h *Handler) ListQuestions(ctx context.Context, request generated.ListQuestionsRequestObject) (generated.ListQuestionsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	params := request.Params
	page, err := questionPageFrom(params.Limit, params.Offset)
	if err != nil {
		return nil, err
	}
	filter := QuestionFilter{
		Tag:                  valueOr(params.Tag, ""),
		Search:               valueOr(params.Search, ""),
		CategoryID:           params.CategoryId,
		IncludeSubcategories: valueOr(params.IncludeSubcategories, false),
	}
	if params.Kind != nil {
		filter.Kind = string(*params.Kind)
	}
	found, err := h.service.ListQuestions(ctx, userID, request.CourseId, filter, page)
	if err != nil {
		return nil, err
	}
	items := make([]generated.Question, len(found.Items))
	for i, question := range found.Items {
		items[i] = questionResponse(question)
	}
	return generated.ListQuestions200JSONResponse{
		Items: items, Total: found.Total, Limit: int(found.Page.Limit), Offset: int(found.Page.Offset),
	}, nil
}

// CreateQuestion implements generated.StrictServerInterface.
func (h *Handler) CreateQuestion(ctx context.Context, request generated.CreateQuestionRequestObject) (generated.CreateQuestionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateQuestion(ctx, userID, request.CourseId, NewQuestion{
		CategoryID: body.CategoryId,
		Kind:       string(body.Kind), Prompt: body.Prompt, Payload: payloadFrom(body.Payload),
		DefaultPoints: body.DefaultPoints, Tags: valueOr(body.Tags, []string{}),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateQuestion201JSONResponse(questionResponse(created)), nil
}

// GetQuestion implements generated.StrictServerInterface.
func (h *Handler) GetQuestion(ctx context.Context, request generated.GetQuestionRequestObject) (generated.GetQuestionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	question, err := h.service.GetQuestion(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetQuestion200JSONResponse(questionResponse(question)), nil
}

// UpdateQuestion implements generated.StrictServerInterface.
func (h *Handler) UpdateQuestion(ctx context.Context, request generated.UpdateQuestionRequestObject) (generated.UpdateQuestionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	changes := QuestionChanges{
		CategoryID: body.CategoryId, Prompt: body.Prompt, DefaultPoints: body.DefaultPoints, Tags: body.Tags,
	}
	if body.Payload != nil {
		payload := payloadFrom(*body.Payload)
		changes.Payload = &payload
	}
	updated, err := h.service.UpdateQuestion(ctx, userID, request.Id, changes)
	if err != nil {
		return nil, err
	}
	return generated.UpdateQuestion200JSONResponse(questionResponse(updated)), nil
}

// DeleteQuestion implements generated.StrictServerInterface.
func (h *Handler) DeleteQuestion(ctx context.Context, request generated.DeleteQuestionRequestObject) (generated.DeleteQuestionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteQuestion(ctx, userID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteQuestion204Response{}, nil
}

// ---- quizzes ----

// CreateQuiz implements generated.StrictServerInterface.
func (h *Handler) CreateQuiz(ctx context.Context, request generated.CreateQuizRequestObject) (generated.CreateQuizResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	timeLimit, err := int32Of("time_limit_seconds", body.TimeLimitSeconds)
	if err != nil {
		return nil, err
	}
	maxAttempts, err := int32Of("max_attempts", body.MaxAttempts)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.CreateQuiz(ctx, userID, request.CourseId, request.SectionId, NewQuiz{
		Title: body.Title, Summary: valueOr(body.Summary, ""), IsVisible: valueOr(body.IsVisible, true),
		Instructions: valueOr(body.Instructions, ""), TimeLimitSeconds: timeLimit,
		OpenAt: body.OpenAt, CloseAt: body.CloseAt, MaxAttempts: maxAttempts,
		GradingMethod:    (*string)(body.GradingMethod),
		ExamMode:         (*string)(body.ExamMode),
		ShuffleQuestions: valueOr(body.ShuffleQuestions, false),
		ShuffleOptions:   valueOr(body.ShuffleOptions, false),
		MixSections:      valueOr(body.MixSections, false),
		ShowResultsMode:  (*string)(body.ShowResultsMode), MaxScore: body.MaxScore,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateQuiz201JSONResponse(quizResponse(detail)), nil
}

// GetQuiz implements generated.StrictServerInterface.
func (h *Handler) GetQuiz(ctx context.Context, request generated.GetQuizRequestObject) (generated.GetQuizResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.GetQuiz(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetQuiz200JSONResponse(quizResponse(detail)), nil
}

// UpdateQuiz implements generated.StrictServerInterface.
func (h *Handler) UpdateQuiz(ctx context.Context, request generated.UpdateQuizRequestObject) (generated.UpdateQuizResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	timeLimit, err := optional(body.TimeLimitSeconds, func(v int) (int32, error) {
		narrowed, narrowErr := int32Of("time_limit_seconds", &v)
		if narrowErr != nil {
			return 0, narrowErr
		}
		return *narrowed, nil
	})
	if err != nil {
		return nil, err
	}
	openAt, err := optional(body.OpenAt, sameTime)
	if err != nil {
		return nil, err
	}
	closeAt, err := optional(body.CloseAt, sameTime)
	if err != nil {
		return nil, err
	}
	maxAttempts, err := int32Of("max_attempts", body.MaxAttempts)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.UpdateQuiz(ctx, userID, request.Id, QuizChanges{
		Activity:     ActivityChanges{Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible},
		Instructions: body.Instructions, TimeLimitSeconds: timeLimit, OpenAt: openAt, CloseAt: closeAt,
		MaxAttempts: maxAttempts, GradingMethod: (*string)(body.GradingMethod),
		ExamMode:         (*string)(body.ExamMode),
		ShuffleQuestions: body.ShuffleQuestions, ShuffleOptions: body.ShuffleOptions,
		MixSections: body.MixSections, ShowResultsMode: (*string)(body.ShowResultsMode), MaxScore: body.MaxScore,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateQuiz200JSONResponse(quizResponse(detail)), nil
}

// SetQuizQuestions implements generated.StrictServerInterface.
func (h *Handler) SetQuizQuestions(ctx context.Context, request generated.SetQuizQuestionsRequestObject) (generated.SetQuizQuestionsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil || body.Questions == nil {
		return nil, apperr.Invalid("questions", "is required")
	}
	choices := make([]QuestionChoice, len(body.Questions))
	for i, entry := range body.Questions {
		page, narrowErr := int32Of("page_number", entry.PageNumber)
		if narrowErr != nil {
			return nil, narrowErr
		}
		choices[i] = QuestionChoice{
			QuestionID: valueOr(entry.QuestionId, uuid.Nil), CategoryID: entry.RandomCategoryId,
			IncludeSubcategories: valueOr(entry.RandomIncludeSubcategories, false),
			Points:               entry.Points, PageNumber: page,
		}
		section, sectionErr := optional(entry.SectionId, sameUUID)
		if sectionErr != nil {
			return nil, sectionErr
		}
		choices[i].SectionID = section.Value
		if entry.SlotType != nil {
			choices[i].SlotType = string(*entry.SlotType)
		}
	}
	detail, err := h.service.SetQuizQuestions(ctx, userID, request.Id, choices)
	if err != nil {
		return nil, err
	}
	return generated.SetQuizQuestions200JSONResponse(quizResponse(detail)), nil
}

// CreateQuizSection implements generated.StrictServerInterface.
func (h *Handler) CreateQuizSection(ctx context.Context, request generated.CreateQuizSectionRequestObject) (generated.CreateQuizSectionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	maxScore, err := optional(body.MaxScore, sameFloat)
	if err != nil {
		return nil, err
	}
	passingScore, err := optional(body.PassingScore, sameFloat)
	if err != nil {
		return nil, err
	}
	created, err := h.service.CreateSection(ctx, userID, request.Id, NewSection{
		Title: body.Title, MaxScore: maxScore.Value, PassingScore: passingScore.Value,
		ShuffleQuestions: valueOr(body.ShuffleQuestions, false),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateQuizSection201JSONResponse(sectionResponse(created)), nil
}

// UpdateQuizSection implements generated.StrictServerInterface.
func (h *Handler) UpdateQuizSection(ctx context.Context, request generated.UpdateQuizSectionRequestObject) (generated.UpdateQuizSectionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	maxScore, err := optional(body.MaxScore, sameFloat)
	if err != nil {
		return nil, err
	}
	passingScore, err := optional(body.PassingScore, sameFloat)
	if err != nil {
		return nil, err
	}
	updated, err := h.service.UpdateSection(ctx, userID, request.Id, request.SectionId, SectionChanges{
		Title: body.Title, MaxScore: maxScore, PassingScore: passingScore, ShuffleQuestions: body.ShuffleQuestions,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateQuizSection200JSONResponse(sectionResponse(updated)), nil
}

// DeleteQuizSection implements generated.StrictServerInterface.
func (h *Handler) DeleteQuizSection(ctx context.Context, request generated.DeleteQuizSectionRequestObject) (generated.DeleteQuizSectionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteSection(ctx, userID, request.Id, request.SectionId); err != nil {
		return nil, err
	}
	return generated.DeleteQuizSection204Response{}, nil
}

// ReorderQuizSections implements generated.StrictServerInterface.
func (h *Handler) ReorderQuizSections(ctx context.Context, request generated.ReorderQuizSectionsRequestObject) (generated.ReorderQuizSectionsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid("section_ids", "is required")
	}
	ordered, err := h.service.ReorderSections(ctx, userID, request.Id, request.Body.SectionIds)
	if err != nil {
		return nil, err
	}
	return generated.ReorderQuizSections200JSONResponse{Items: sectionsResponse(ordered)}, nil
}

// RepaginateQuiz implements generated.StrictServerInterface.
func (h *Handler) RepaginateQuiz(ctx context.Context, request generated.RepaginateQuizRequestObject) (generated.RepaginateQuizResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid("questions_per_page", "is required")
	}
	detail, err := h.service.RepaginateQuiz(ctx, userID, request.Id, request.Body.QuestionsPerPage)
	if err != nil {
		return nil, err
	}
	return generated.RepaginateQuiz200JSONResponse(quizResponse(detail)), nil
}

// StartQuizPreview implements generated.StrictServerInterface.
func (h *Handler) StartQuizPreview(ctx context.Context, request generated.StartQuizPreviewRequestObject) (generated.StartQuizPreviewResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	view, started, err := h.service.StartPreview(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	if started {
		return generated.StartQuizPreview201JSONResponse(attemptResponse(view)), nil
	}
	return generated.StartQuizPreview200JSONResponse(attemptResponse(view)), nil
}

// DiscardQuizPreview implements generated.StrictServerInterface.
func (h *Handler) DiscardQuizPreview(ctx context.Context, request generated.DiscardQuizPreviewRequestObject) (generated.DiscardQuizPreviewResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DiscardPreview(ctx, userID, request.Id); err != nil {
		return nil, err
	}
	return generated.DiscardQuizPreview204Response{}, nil
}

// GetQuizAttemptStats implements generated.StrictServerInterface.
func (h *Handler) GetQuizAttemptStats(ctx context.Context, request generated.GetQuizAttemptStatsRequestObject) (generated.GetQuizAttemptStatsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	stats, err := h.service.AttemptStats(ctx, userID, request.Id, request.Params.GroupId)
	if err != nil {
		return nil, err
	}
	return generated.GetQuizAttemptStats200JSONResponse{
		FinishedParticipants: stats.FinishedParticipants, FinishedAttempts: stats.FinishedAttempts,
		InProgressAttempts: stats.InProgressAttempts, GradingAttempts: stats.GradingAttempts,
		GradedAttempts: stats.GradedAttempts, AverageScore: stats.AverageScore,
		HighestScore: stats.HighestScore, LowestScore: stats.LowestScore, MaxScore: stats.MaxScore,
	}, nil
}

// ---- attempts ----

// ListQuizAttempts implements generated.StrictServerInterface.
func (h *Handler) ListQuizAttempts(ctx context.Context, request generated.ListQuizAttemptsRequestObject) (generated.ListQuizAttemptsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	page, err := pageFrom(request.Params.Limit, request.Params.Offset)
	if err != nil {
		return nil, err
	}
	status := ""
	if request.Params.Status != nil {
		status = string(*request.Params.Status)
	}
	found, err := h.service.ListAttempts(ctx, userID, request.Id, status, request.Params.GroupId, page)
	if err != nil {
		return nil, err
	}
	items := make([]generated.AttemptSummary, len(found.Items))
	for i, item := range found.Items {
		items[i] = summaryResponse(item.Attempt, item.User)
	}
	return generated.ListQuizAttempts200JSONResponse{
		Items: items, Total: found.Total, Limit: int(found.Page.Limit), Offset: int(found.Page.Offset),
	}, nil
}

// ExportQuizAttempts implements generated.StrictServerInterface.
func (h *Handler) ExportQuizAttempts(ctx context.Context, request generated.ExportQuizAttemptsRequestObject) (generated.ExportQuizAttemptsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	status := ""
	if request.Params.Status != nil {
		status = string(*request.Params.Status)
	}
	export, err := h.service.ExportAttempts(ctx, userID, request.Id, status, request.Params.GroupId)
	if err != nil {
		return nil, err
	}
	// Grades are personal data: no shared or stored copies.
	disposition, nosniff, cache := storage.ContentDisposition(export.Filename), "nosniff", "private, no-store"
	return generated.ExportQuizAttempts200TextcsvCharsetUtf8Response{
		Body: bytes.NewReader(export.Content), ContentLength: int64(len(export.Content)),
		Headers: generated.ExportQuizAttempts200ResponseHeaders{
			ContentDisposition: &disposition, XContentTypeOptions: &nosniff, CacheControl: &cache,
		},
	}, nil
}

// StartQuizAttempt implements generated.StrictServerInterface.
func (h *Handler) StartQuizAttempt(ctx context.Context, request generated.StartQuizAttemptRequestObject) (generated.StartQuizAttemptResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	view, started, err := h.service.StartAttempt(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	if started {
		return generated.StartQuizAttempt201JSONResponse(attemptResponse(view)), nil
	}
	return generated.StartQuizAttempt200JSONResponse(attemptResponse(view)), nil
}

// ForceSubmitQuiz implements generated.StrictServerInterface.
func (h *Handler) ForceSubmitQuiz(ctx context.Context, request generated.ForceSubmitQuizRequestObject) (generated.ForceSubmitQuizResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	if request.Body != nil && request.Body.AttemptIds != nil {
		ids = *request.Body.AttemptIds
		if len(ids) == 0 {
			// An empty list names no attempt; omit it to close them all.
			return generated.ForceSubmitQuiz200JSONResponse{AttemptIds: []uuid.UUID{}}, nil
		}
	}
	closedIDs, err := h.service.ForceSubmit(ctx, userID, request.Id, ids)
	if err != nil {
		return nil, err
	}
	return generated.ForceSubmitQuiz200JSONResponse{AttemptIds: closedIDs}, nil
}

// DeleteQuizAttempt implements generated.StrictServerInterface.
func (h *Handler) DeleteQuizAttempt(ctx context.Context, request generated.DeleteQuizAttemptRequestObject) (generated.DeleteQuizAttemptResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	forceActive := request.Params.ForceActive != nil && *request.Params.ForceActive
	result, err := h.service.DeleteAttempt(ctx, actorID, request.Id, request.AttemptId, forceActive)
	if err != nil {
		return nil, err
	}
	return generated.DeleteQuizAttempt200JSONResponse(deleteAttemptsResponse(result)), nil
}

// BulkDeleteQuizAttempts implements generated.StrictServerInterface.
func (h *Handler) BulkDeleteQuizAttempts(ctx context.Context, request generated.BulkDeleteQuizAttemptsRequestObject) (generated.BulkDeleteQuizAttemptsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	forceActive := request.Body.ForceActive != nil && *request.Body.ForceActive
	result, err := h.service.BulkDeleteAttempts(ctx, actorID, request.Id, request.Body.AttemptIds, forceActive)
	if err != nil {
		return nil, err
	}
	return generated.BulkDeleteQuizAttempts200JSONResponse(deleteAttemptsResponse(result)), nil
}

func deleteAttemptsResponse(res DeleteAttemptsResult) generated.DeleteQuizAttemptsResponse {
	deleted := res.DeletedIDs
	if deleted == nil {
		deleted = []uuid.UUID{}
	}
	users := res.AffectedUserIDs
	if users == nil {
		users = []uuid.UUID{}
	}
	return generated.DeleteQuizAttemptsResponse{
		DeletedCount:          res.DeletedCount,
		DeletedIds:            deleted,
		AffectedUserIds:       users,
		TerminatedActiveCount: res.TerminatedActiveCount,
	}
}

// GetQuizAttempt implements generated.StrictServerInterface.
func (h *Handler) GetQuizAttempt(ctx context.Context, request generated.GetQuizAttemptRequestObject) (generated.GetQuizAttemptResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.service.GetAttempt(ctx, userID, request.AttemptId)
	if err != nil {
		return nil, err
	}
	return generated.GetQuizAttempt200JSONResponse(attemptResponse(view)), nil
}

// SaveQuizResponses implements generated.StrictServerInterface.
func (h *Handler) SaveQuizResponses(ctx context.Context, request generated.SaveQuizResponsesRequestObject) (generated.SaveQuizResponsesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	inputs := make([]AnswerInput, len(request.Body.Responses))
	for i, input := range request.Body.Responses {
		inputs[i] = AnswerInput{QuestionID: input.QuestionId, Seq: input.Seq, Answer: answerFrom(input.AnswerPayload)}
	}
	saved, err := h.service.SaveResponses(ctx, userID, request.AttemptId, inputs)
	if err != nil {
		return nil, err
	}
	result := generated.SaveQuizResponses200JSONResponse{
		Saved: make([]generated.SavedResponse, len(saved)), ServerTime: h.service.clock(),
	}
	for i, entry := range saved {
		result.Saved[i] = generated.SavedResponse{
			QuestionId: entry.QuestionID, Seq: entry.Seq, SavedAt: entry.SavedAt.UTC(), Applied: entry.Applied,
		}
	}
	return result, nil
}

// SubmitQuizAttempt implements generated.StrictServerInterface.
func (h *Handler) SubmitQuizAttempt(ctx context.Context, request generated.SubmitQuizAttemptRequestObject) (generated.SubmitQuizAttemptResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.service.SubmitAttempt(ctx, userID, request.AttemptId)
	if err != nil {
		return nil, err
	}
	return generated.SubmitQuizAttempt200JSONResponse(attemptResponse(view)), nil
}

// GradeQuizResponse implements generated.StrictServerInterface.
func (h *Handler) GradeQuizResponse(ctx context.Context, request generated.GradeQuizResponseRequestObject) (generated.GradeQuizResponseResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	if body.PointsAwarded == nil {
		return nil, apperr.Invalid("points_awarded", "is required")
	}
	view, err := h.service.GradeResponse(ctx, userID, request.AttemptId, request.QuestionId,
		*body.PointsAwarded, valueOr(body.Feedback, ""))
	if err != nil {
		return nil, err
	}
	return generated.GradeQuizResponse200JSONResponse(attemptResponse(view)), nil
}

// IssueQuizAttemptTicket implements generated.StrictServerInterface.
func (h *Handler) IssueQuizAttemptTicket(ctx context.Context, request generated.IssueQuizAttemptTicketRequestObject) (generated.IssueQuizAttemptTicketResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	ticket, err := h.service.Ticket(ctx, userID, request.AttemptId)
	if err != nil {
		return nil, err
	}
	return generated.IssueQuizAttemptTicket200JSONResponse{
		Ticket: ticket.Ticket, ExpiresAt: ticket.ExpiresAt, Path: ticket.Path, Subprotocols: ticket.Subprotocols,
	}, nil
}

// ---- conversions ----

// present keeps an empty list apart from a missing one: fields of the wrong
// kind are refused even when empty.
func present[T any](list *[]T) []T {
	if list == nil {
		return nil
	}
	if *list == nil {
		return []T{}
	}
	return *list
}

func listOf[T any](list []T) *[]T {
	if list == nil {
		return nil
	}
	return &list
}

func payloadFrom(p generated.QuestionPayload) Payload {
	payload := Payload{
		CorrectOptionID: p.CorrectOptionId, CorrectOptionIDs: present(p.CorrectOptionIds),
		CorrectAnswer: p.CorrectAnswer, AcceptedAnswers: present(p.AcceptedAnswers),
		CaseSensitive: p.CaseSensitive, Guidance: p.Guidance, Rubric: p.Rubric,
		Explanation: p.Explanation,
		Scoring:     (*string)(p.Scoring), LockOptionOrder: p.LockOptionOrder,
	}
	if p.Options != nil {
		payload.Options = make([]Option, len(*p.Options))
		for i, option := range *p.Options {
			payload.Options[i] = Option{ID: option.Id, Text: option.Text, Weight: option.Weight}
		}
	}
	return payload
}

func payloadResponse(p Payload) generated.QuestionPayload {
	return generated.QuestionPayload{
		Options: optionsResponse(p.Options), CorrectOptionId: p.CorrectOptionID,
		CorrectOptionIds: listOf(p.CorrectOptionIDs), Scoring: (*generated.MultiSelectScoring)(p.Scoring),
		CorrectAnswer: p.CorrectAnswer, AcceptedAnswers: listOf(p.AcceptedAnswers),
		CaseSensitive: p.CaseSensitive, Guidance: p.Guidance, Rubric: p.Rubric,
		Explanation: p.Explanation, LockOptionOrder: p.LockOptionOrder,
	}
}

func questionCategoryResponse(cat QuestionCategory) generated.QuestionCategory {
	return generated.QuestionCategory{
		Id:            cat.ID,
		CourseId:      cat.CourseID,
		ParentId:      cat.ParentID,
		Name:          cat.Name,
		Description:   cat.Description,
		Position:      int(cat.Position),
		IsDefault:     cat.IsDefault,
		QuestionCount: cat.QuestionCount,
		CreatedAt:     cat.CreatedAt,
		UpdatedAt:     cat.UpdatedAt,
	}
}

func optionsResponse(options []Option) *[]generated.QuestionOption {
	if options == nil {
		return nil
	}
	converted := make([]generated.QuestionOption, len(options))
	for i, option := range options {
		converted[i] = generated.QuestionOption{Id: option.ID, Text: option.Text, Weight: option.Weight}
	}
	return &converted
}

// attemptOptionsResponse renders the options a quiz taker sees. The schema has
// no weight, so an option cannot give its weight away here.
func attemptOptionsResponse(options []Option) *[]generated.AttemptOption {
	if options == nil {
		return nil
	}
	converted := make([]generated.AttemptOption, len(options))
	for i, option := range options {
		converted[i] = generated.AttemptOption{Id: option.ID, Text: option.Text}
	}
	return &converted
}

func questionResponse(q Question) generated.Question {
	return generated.Question{
		Id: q.ID, CourseId: q.CourseID, CategoryId: q.CategoryID, Kind: generated.QuestionKind(q.Kind), Prompt: q.Prompt,
		Payload: payloadResponse(q.Payload), DefaultPoints: q.DefaultPoints, Tags: q.Tags,
		CreatedBy: q.CreatedBy, CreatedAt: q.CreatedAt, UpdatedAt: q.UpdatedAt,
	}
}

func intOf(value *int32) *int {
	if value == nil {
		return nil
	}
	widened := int(*value)
	return &widened
}

func quizResponse(detail QuizDetail) generated.QuizDetail {
	activity, settings := detail.Activity, detail.Settings
	response := generated.QuizDetail{
		Id: activity.ID, CourseId: activity.CourseID, SectionId: activity.SectionID,
		Title: activity.Title, Summary: activity.Summary, Position: int(activity.Position),
		IsVisible: activity.IsVisible, Instructions: settings.Instructions,
		TimeLimitSeconds: intOf(settings.TimeLimitSeconds), OpenAt: settings.OpenAt, CloseAt: settings.CloseAt,
		MaxAttempts: int(settings.MaxAttempts), GradingMethod: generated.QuizGradingMethod(settings.GradingMethod),
		ExamMode:         generated.ExamMode(settings.ExamMode),
		ShuffleQuestions: settings.ShuffleQuestions, ShuffleOptions: settings.ShuffleOptions,
		MixSections:     settings.MixSections,
		ShowResultsMode: generated.ShowResultsMode(settings.ShowResultsMode),
		MaxScore:        settings.MaxScore, QuestionCount: detail.QuestionCount, TotalPoints: detail.TotalPoints,
		CreatedAt: activity.CreatedAt, UpdatedAt: latest(activity.UpdatedAt, settings.UpdatedAt),
		MyAttempts: make([]generated.AttemptSummary, len(detail.MyAttempts)),
		Sections:   sectionsResponse(detail.Sections),
	}
	for i, attempt := range detail.MyAttempts {
		response.MyAttempts[i] = summaryResponse(attempt, nil)
	}
	if detail.Questions != nil {
		questions := make([]generated.QuizQuestion, len(detail.Questions))
		for i, entry := range detail.Questions {
			questions[i] = quizQuestionResponse(entry)
		}
		response.Questions = &questions
	}
	response.QuestionsLocked = detail.QuestionsLocked
	if detail.PreviewAttempt != nil {
		preview := summaryResponse(*detail.PreviewAttempt, nil)
		response.PreviewAttempt = &preview
	}
	return response
}

// nullableOf renders a value that is null when it is missing. The zero
// Nullable would render the zero value instead.
func nullableOf[T any](value *T) nullable.Nullable[T] {
	if value == nil {
		return nullable.NewNullNullable[T]()
	}
	return nullable.NewNullableWithValue(*value)
}

func sectionResponse(section SectionDetail) generated.QuizSection {
	return generated.QuizSection{
		Id: section.ID, QuizId: section.QuizID, Title: section.Title, Position: int(section.Position),
		MaxScore: nullableOf(section.MaxScore), EffectiveMaxScore: section.EffectiveMaxScore(),
		PassingScore: nullableOf(section.PassingScore), ShuffleQuestions: section.ShuffleQuestions,
		QuestionCount: section.QuestionCount, TotalPoints: section.TotalPoints,
	}
}

func sectionsResponse(sections []SectionDetail) []generated.QuizSection {
	converted := make([]generated.QuizSection, len(sections))
	for i, section := range sections {
		converted[i] = sectionResponse(section)
	}
	return converted
}

// attemptSectionsResponse renders the sub-tests an attempt started with, and
// what each can score in it.
func attemptSectionsResponse(attempt Attempt) []generated.AttemptSection {
	converted := make([]generated.AttemptSection, len(attempt.Sections))
	for i, limit := range scoreSections(attempt.Sections, attempt.Slots, nil) {
		if i == len(converted) {
			break // the questions outside every sub-test
		}
		section := attempt.Sections[i]
		converted[i] = generated.AttemptSection{
			Id: section.ID, Title: section.Title, Position: int(section.Position),
			MaxScore: limit.MaxScore, PassingScore: nullableOf(section.PassingScore),
		}
	}
	return converted
}

func sectionScoresResponse(scores []SectionScore) []generated.AttemptSectionScore {
	converted := make([]generated.AttemptSectionScore, len(scores))
	for i, score := range scores {
		converted[i] = generated.AttemptSectionScore{
			SectionId: nullableOf(score.SectionID), Title: score.Title,
			RawPoints: score.RawPoints, RawMaxPoints: score.RawMaxPoints,
			Score: score.Score, MaxScore: score.MaxScore,
			PassingScore: nullableOf(score.PassingScore), Passed: nullableOf(score.Passed),
		}
	}
	return converted
}

func quizQuestionResponse(entry QuizQuestionDetail) generated.QuizQuestion {
	converted := generated.QuizQuestion{
		SlotType: generated.QuizSlotType(entry.SlotType), Position: int(entry.Position), SectionId: nullableOf(entry.SectionID),
		PageNumber: int(max(entry.PageNumber, 1)), Points: entry.Points,
		RandomIncludeSubcategories: entry.IncludeSubcategories,
	}
	if entry.SlotType != SlotRandom {
		converted.SlotType = generated.QuizSlotFixed
		id := entry.QuestionID
		converted.QuestionId = &id
		if entry.Question != nil {
			question := questionResponse(*entry.Question)
			converted.Question = &question
		}
		return converted
	}
	converted.RandomCategoryId = entry.CategoryID
	available := entry.AvailableCount
	converted.AvailableCount = &available
	if entry.Category != nil {
		converted.RandomCategory = &generated.QuizRandomCategory{
			Id: entry.Category.ID, Name: entry.Category.Name, ParentId: entry.Category.ParentID,
		}
	}
	return converted
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func participantResponse(user *Participant) *generated.Participant {
	if user == nil {
		return nil
	}
	return &generated.Participant{Id: user.ID, Username: user.Username, FullName: user.FullName, Email: participantEmail(user.Email)}
}

func reasonResponse(reason string) *generated.SubmitReason {
	if reason == "" {
		return nil
	}
	converted := generated.SubmitReason(reason)
	return &converted
}

func summaryResponse(attempt Attempt, user *Participant) generated.AttemptSummary {
	return generated.AttemptSummary{
		Id: attempt.ID, QuizId: attempt.QuizID, UserId: attempt.UserID, AttemptNumber: int(attempt.Number),
		Status: generated.AttemptStatus(attempt.Status), StartedAt: attempt.StartedAt,
		DeadlineAt: attempt.DeadlineAt, SubmittedAt: attempt.SubmittedAt, Score: attempt.Score,
		MaxScore: attempt.MaxScore, GradedAt: attempt.GradedAt,
		SubmitReason: reasonResponse(attempt.SubmitReason), User: participantResponse(user),
		IsPreview: &attempt.IsPreview,
		Sections:  attemptSectionsResponse(attempt), SectionScores: sectionScoresResponse(attempt.SectionScores),
		Passed: nullableOf(passedAll(attempt.SectionScores)),
	}
}

func answerFrom(a generated.AnswerPayload) Answer {
	return Answer{OptionID: a.OptionId, OptionIDs: present(a.OptionIds), Value: a.Value, Text: a.Text}
}

func answerResponse(a Answer) generated.AnswerPayload {
	return generated.AnswerPayload{OptionId: a.OptionID, OptionIds: listOf(a.OptionIDs), Value: a.Value, Text: a.Text}
}

func attemptResponse(view AttemptView) generated.Attempt {
	attempt := view.Attempt
	response := generated.Attempt{
		Id: attempt.ID, QuizId: attempt.QuizID, UserId: attempt.UserID, AttemptNumber: int(attempt.Number),
		Status: generated.AttemptStatus(attempt.Status), StartedAt: attempt.StartedAt,
		DeadlineAt: attempt.DeadlineAt, SubmittedAt: attempt.SubmittedAt, Score: attempt.Score,
		MaxScore: attempt.MaxScore, GradedAt: attempt.GradedAt,
		SubmitReason: reasonResponse(attempt.SubmitReason), User: participantResponse(view.User),
		ServerTime: view.ServerTime, RemainingMs: view.RemainingMS, ResultsVisible: view.ResultsVisible,
		ExamMode:    generated.ExamMode(view.ExamMode),
		MixSections: attempt.MixSections,
		IsPreview:   &attempt.IsPreview,
		Sections:    attemptSectionsResponse(attempt), SectionScores: sectionScoresResponse(attempt.SectionScores),
		Passed:    nullableOf(passedAll(attempt.SectionScores)),
		Questions: make([]generated.AttemptQuestion, len(view.Questions)),
		Responses: make([]generated.AttemptResponse, len(view.Responses)),
	}
	for i, question := range view.Questions {
		converted := generated.AttemptQuestion{
			QuestionId: question.QuestionID, Kind: generated.QuestionKind(question.Kind),
			Prompt: question.Prompt, Points: question.Points, Options: attemptOptionsResponse(question.Options),
			Guidance: question.Guidance, PageNumber: intOf(&question.PageNumber),
		}
		// Left out altogether when hidden: null says that there is none.
		if !view.hidesSections() {
			converted.SectionId, converted.SectionTitle = nullableOf(question.SectionID), optionalString(question.SectionTitle)
		}
		if question.AnswerKey != nil {
			key := payloadResponse(*question.AnswerKey)
			converted.AnswerKey = &key
		}
		response.Questions[i] = converted
	}
	for i, entry := range view.Responses {
		converted := generated.AttemptResponse{
			QuestionId: entry.QuestionID, Seq: entry.Seq, AnswerPayload: answerResponse(entry.Answer),
			AnsweredAt: entry.AnsweredAt, IsCorrect: entry.IsCorrect, PointsAwarded: entry.PointsAwarded,
			GradedBy: entry.GradedBy, GradedAt: entry.GradedAt,
		}
		if entry.Feedback != "" {
			feedback := entry.Feedback
			converted.Feedback = &feedback
		}
		response.Responses[i] = converted
	}
	return response
}

// participantEmail is the email of a participant, left out when its user
// hides it from the caller (iam gives it empty then).
func participantEmail(email string) *string {
	if email == "" {
		return nil
	}
	return &email
}
