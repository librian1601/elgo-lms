package lesson

import (
	"bytes"
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Handler implements the lesson operations of generated.StrictServerInterface.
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

// CreateLesson implements generated.StrictServerInterface.
func (h *Handler) CreateLesson(ctx context.Context, request generated.CreateLessonRequestObject) (generated.CreateLessonResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	maxAttempts, err := attemptLimit(body.MaxAttempts)
	if err != nil {
		return nil, err
	}
	openAt, err := optional(body.OpenAt)
	if err != nil {
		return nil, err
	}
	closeAt, err := optional(body.CloseAt)
	if err != nil {
		return nil, err
	}
	created, err := h.service.CreateLesson(ctx, actorID, request.CourseId, request.SectionId, NewLesson{
		Title:         body.Title,
		Summary:       valueOr(body.Summary, ""),
		IsVisible:     valueOr(body.IsVisible, true),
		MaxScore:      body.MaxScore,
		MaxAttempts:   maxAttempts.Value,
		AllowReview:   valueOr(body.AllowReview, true),
		GradingMethod: (*string)(body.GradingMethod),
		OpenAt:        openAt.Value,
		CloseAt:       closeAt.Value,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateLesson201JSONResponse(lessonResponse(created)), nil
}

// GetLesson implements generated.StrictServerInterface.
func (h *Handler) GetLesson(ctx context.Context, request generated.GetLessonRequestObject) (generated.GetLessonResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.GetLesson(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetLesson200JSONResponse(lessonResponse(found)), nil
}

// UpdateLesson implements generated.StrictServerInterface.
func (h *Handler) UpdateLesson(ctx context.Context, request generated.UpdateLessonRequestObject) (generated.UpdateLessonResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	changes := Changes{
		ActivityChanges: ActivityChanges{Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible},
		MaxScore:        body.MaxScore,
		AllowReview:     body.AllowReview,
		GradingMethod:   (*string)(body.GradingMethod),
	}
	if changes.MaxAttempts, err = attemptLimit(body.MaxAttempts); err != nil {
		return nil, err
	}
	if changes.OpenAt, err = optional(body.OpenAt); err != nil {
		return nil, err
	}
	if changes.CloseAt, err = optional(body.CloseAt); err != nil {
		return nil, err
	}
	updated, err := h.service.UpdateLesson(ctx, actorID, request.ActivityId, changes)
	if err != nil {
		return nil, err
	}
	return generated.UpdateLesson200JSONResponse(lessonResponse(updated)), nil
}

// ListLessonPages implements generated.StrictServerInterface.
func (h *Handler) ListLessonPages(ctx context.Context, request generated.ListLessonPagesRequestObject) (generated.ListLessonPagesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	pages, err := h.service.ListPages(ctx, actorID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.ListLessonPages200JSONResponse{Items: pageResponses(pages)}, nil
}

// CreateLessonPage implements generated.StrictServerInterface.
func (h *Handler) CreateLessonPage(ctx context.Context, request generated.CreateLessonPageRequestObject) (generated.CreateLessonPageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	input, err := pageInput(*request.Body)
	if err != nil {
		return nil, err
	}
	created, err := h.service.CreatePage(ctx, actorID, request.ActivityId, input)
	if err != nil {
		return nil, err
	}
	return generated.CreateLessonPage201JSONResponse(pageResponse(created)), nil
}

// UpdateLessonPage implements generated.StrictServerInterface.
func (h *Handler) UpdateLessonPage(ctx context.Context, request generated.UpdateLessonPageRequestObject) (generated.UpdateLessonPageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	input, err := pageInput(*request.Body)
	if err != nil {
		return nil, err
	}
	updated, err := h.service.UpdatePage(ctx, actorID, request.ActivityId, request.PageId, input)
	if err != nil {
		return nil, err
	}
	return generated.UpdateLessonPage200JSONResponse(pageResponse(updated)), nil
}

// DeleteLessonPage implements generated.StrictServerInterface.
func (h *Handler) DeleteLessonPage(ctx context.Context, request generated.DeleteLessonPageRequestObject) (generated.DeleteLessonPageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeletePage(ctx, actorID, request.ActivityId, request.PageId); err != nil {
		return nil, err
	}
	return generated.DeleteLessonPage204Response{}, nil
}

// ReorderLessonPages implements generated.StrictServerInterface.
func (h *Handler) ReorderLessonPages(ctx context.Context, request generated.ReorderLessonPagesRequestObject) (generated.ReorderLessonPagesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	pages, err := h.service.ReorderPages(ctx, actorID, request.ActivityId, request.Body.PageIds)
	if err != nil {
		return nil, err
	}
	return generated.ReorderLessonPages200JSONResponse{Items: pageResponses(pages)}, nil
}

// StartLessonAttempt implements generated.StrictServerInterface.
func (h *Handler) StartLessonAttempt(ctx context.Context, request generated.StartLessonAttemptRequestObject) (generated.StartLessonAttemptResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	state, started, err := h.service.StartAttempt(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	if started {
		return generated.StartLessonAttempt201JSONResponse(stateResponse(state)), nil
	}
	return generated.StartLessonAttempt200JSONResponse(stateResponse(state)), nil
}

// PlayLessonAttempt implements generated.StrictServerInterface.
func (h *Handler) PlayLessonAttempt(ctx context.Context, request generated.PlayLessonAttemptRequestObject) (generated.PlayLessonAttemptResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	state, err := h.service.PlayAttempt(ctx, userID, request.ActivityId, request.AttemptId)
	if err != nil {
		return nil, err
	}
	return generated.PlayLessonAttempt200JSONResponse(stateResponse(state)), nil
}

// SubmitLessonStep implements generated.StrictServerInterface.
func (h *Handler) SubmitLessonStep(ctx context.Context, request generated.SubmitLessonStepRequestObject) (generated.SubmitLessonStepResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	result, err := h.service.SubmitStep(ctx, userID, request.ActivityId, request.AttemptId, Answer{
		PageID:     request.Body.PageId,
		Step:       request.Body.Step,
		BranchID:   request.Body.BranchId,
		AnswerText: request.Body.AnswerText,
	})
	if err != nil {
		return nil, err
	}
	return generated.SubmitLessonStep200JSONResponse{
		IsCorrect:        nullableOf(result.IsCorrect),
		PointsAwarded:    result.PointsAwarded,
		PointsPossible:   result.PointsPossible,
		ResponseHtml:     result.ResponseHTML,
		StepLimitReached: result.StepLimitReached,
		State:            stateResponse(result.State),
	}, nil
}

// GetLessonAttempt implements generated.StrictServerInterface.
func (h *Handler) GetLessonAttempt(ctx context.Context, request generated.GetLessonAttemptRequestObject) (generated.GetLessonAttemptResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.GetAttempt(ctx, userID, request.ActivityId, request.AttemptId)
	if err != nil {
		return nil, err
	}
	response := generated.GetLessonAttempt200JSONResponse{
		Attempt: attemptResponse(detail.Attempt),
		Pages:   make([]generated.LessonReviewPage, len(detail.Pages)),
		Steps:   make([]generated.LessonAttemptStep, len(detail.Steps)),
	}
	if detail.Participant != nil {
		participant := participantResponse(*detail.Participant)
		response.Participant = &participant
	}
	for i, page := range detail.Pages {
		response.Pages[i] = generated.LessonReviewPage{
			Id: page.ID, Position: int(page.Position), Kind: generated.LessonPageKind(page.Kind),
			QuestionType: questionType(page.QuestionType), Title: page.Title, BodyHtml: page.BodyHTML,
		}
	}
	for i, step := range detail.Steps {
		response.Steps[i] = generated.LessonAttemptStep{
			Id: step.ID, StepOrder: int(step.Order), PageId: step.PageID, AnswerText: nullableOf(step.AnswerText),
			IsCorrect: nullableOf(step.IsCorrect), PointsAwarded: step.PointsAwarded, PointsPossible: step.PointsPossible,
			ResponseHtml: step.ResponseHTML, AnsweredAt: step.AnsweredAt,
		}
	}
	return response, nil
}

// ListLessonAttempts implements generated.StrictServerInterface.
func (h *Handler) ListLessonAttempts(ctx context.Context, request generated.ListLessonAttemptsRequestObject) (generated.ListLessonAttemptsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.service.ListAttempts(ctx, actorID, request.ActivityId, Paging{
		Limit:  valueOr(request.Params.Limit, DefaultPageSize),
		Offset: valueOr(request.Params.Offset, 0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]generated.LessonAttemptRow, len(page.Items))
	for i, row := range page.Items {
		items[i] = generated.LessonAttemptRow{
			Attempt: attemptResponse(row.Attempt), Participant: participantResponse(row.Participant),
			FinalScore: nullableOf(row.FinalScore),
		}
	}
	return generated.ListLessonAttempts200JSONResponse{
		Items: items, Total: page.Stats.Attempts, Limit: page.Paging.Limit, Offset: page.Paging.Offset,
		Stats: generated.LessonAttemptStats{
			ParticipantCount: page.Stats.Participants, AttemptCount: page.Stats.Attempts,
			CompletedCount: page.Stats.Completed,
			AverageScore:   nullableOf(page.Stats.AverageScore), HighestScore: nullableOf(page.Stats.HighestScore),
		},
	}, nil
}

// ExportLessonAttemptsCsv implements generated.StrictServerInterface.
func (h *Handler) ExportLessonAttemptsCsv(ctx context.Context, request generated.ExportLessonAttemptsCsvRequestObject) (generated.ExportLessonAttemptsCsvResponseObject, error) {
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
	return generated.ExportLessonAttemptsCsv200TextcsvCharsetUtf8Response{
		Body:          bytes.NewReader(export.Content),
		ContentLength: int64(len(export.Content)),
		Headers: generated.ExportLessonAttemptsCsv200ResponseHeaders{
			ContentDisposition: &disposition,
			CacheControl:       &cache,
		},
	}, nil
}

// ---- requests ----

func pageInput(body generated.LessonPageInput) (PageInput, error) {
	input := PageInput{
		Kind:         string(body.Kind),
		QuestionType: string(valueOr(body.QuestionType, "")),
		Title:        body.Title,
		BodyHTML:     valueOr(body.BodyHtml, ""),
		Branches:     make([]BranchInput, len(body.Branches)),
	}
	for i, branch := range body.Branches {
		answer, err := optional(branch.AnswerText)
		if err != nil {
			return PageInput{}, err
		}
		target, err := optional(branch.JumpTargetPageId)
		if err != nil {
			return PageInput{}, err
		}
		input.Branches[i] = BranchInput{
			ID: branch.Id, Label: valueOr(branch.Label, ""), AnswerText: answer.Value,
			ResponseHTML: valueOr(branch.ResponseHtml, ""), IsCorrect: valueOr(branch.IsCorrect, false),
			Score: branch.Score, JumpType: string(branch.JumpType), JumpTarget: target.Value,
		}
	}
	return input, nil
}

// attemptLimit checks the range before the value is made an int32.
func attemptLimit(n nullable.Nullable[int]) (Optional[int32], error) {
	given, err := optional(n)
	if err != nil || given.Value == nil {
		return Optional[int32]{Set: given.Set}, err
	}
	if *given.Value < 1 || *given.Value > maxMaxAttempts {
		return Optional[int32]{}, apperr.Invalid("max_attempts", fmt.Sprintf("must be between 1 and %d", maxMaxAttempts))
	}
	limit := int32(*given.Value) // #nosec G115 -- in range, see above
	return Optional[int32]{Set: true, Value: &limit}, nil
}

func optional[T any](n nullable.Nullable[T]) (Optional[T], error) {
	if !n.IsSpecified() {
		return Optional[T]{}, nil
	}
	if n.IsNull() {
		return Optional[T]{Set: true}, nil
	}
	value, err := n.Get()
	if err != nil {
		return Optional[T]{}, fmt.Errorf("lesson: %w: %w", apperr.ErrValidation, err)
	}
	return Optional[T]{Set: true, Value: &value}, nil
}

func valueOr[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}

// ---- responses ----

func nullableOf[T any](value *T) nullable.Nullable[T] {
	if value == nil {
		return nullable.NewNullNullable[T]()
	}
	return nullable.NewNullableWithValue(*value)
}

func questionType(value string) *generated.LessonQuestionType {
	return (*generated.LessonQuestionType)(nonEmpty(value))
}

func lessonResponse(l Lesson) generated.Lesson {
	response := generated.Lesson{
		Activity:      activityResponse(l.Activity),
		MaxScore:      l.Settings.MaxScore,
		MaxAttempts:   nullable.NewNullNullable[int](),
		AllowReview:   l.Settings.AllowReview,
		GradingMethod: generated.LessonGradingMethod(l.Settings.GradingMethod),
		OpenAt:        nullableOf(l.Settings.OpenAt),
		CloseAt:       nullableOf(l.Settings.CloseAt),
		PageCount:     l.PageCount,
		IsOpen:        l.IsOpen,
		CanManage:     l.CanManage,
		CanStart:      l.CanStart,
		AttemptsLeft:  nullableOf(l.AttemptsLeft),
		FinalScore:    nullableOf(l.FinalScore),
		Attempts:      make([]generated.LessonAttempt, len(l.Attempts)),
		AttemptCount:  l.AttemptCount,
	}
	if l.Settings.MaxAttempts != nil {
		response.MaxAttempts.Set(int(*l.Settings.MaxAttempts))
	}
	if open := openAttempt(l.Attempts); open != nil {
		response.OpenAttemptId = &open.ID
	}
	for i, attempt := range l.Attempts {
		response.Attempts[i] = attemptResponse(attempt)
	}
	return response
}

func attemptResponse(a Attempt) generated.LessonAttempt {
	response := generated.LessonAttempt{
		Id: a.ID, AttemptNumber: int(a.Number), Status: generated.LessonAttemptStatus(a.Status),
		StepCount: int(a.StepCount), EarnedPoints: a.EarnedPoints, MaxPoints: a.MaxPoints,
		Score:     nullable.NewNullNullable[float64](),
		StartedAt: a.StartedAt, CompletedAt: nullableOf(a.CompletedAt),
	}
	if a.Status == StatusCompleted {
		response.Score.Set(a.Score)
	}
	return response
}

func stateResponse(s PlayState) generated.LessonPlayState {
	response := generated.LessonPlayState{
		Attempt: attemptResponse(s.Attempt), PageCount: s.PageCount, PagesDone: s.PagesDone,
	}
	if s.Page != nil {
		choices := make([]generated.LessonPlayChoice, len(s.Page.Choices))
		for i, choice := range s.Page.Choices {
			choices[i] = generated.LessonPlayChoice{Id: choice.ID, Label: choice.Label}
		}
		response.Page = &generated.LessonPlayPage{
			Id: s.Page.ID, Kind: generated.LessonPageKind(s.Page.Kind), QuestionType: questionType(s.Page.QuestionType),
			Title: s.Page.Title, BodyHtml: s.Page.BodyHTML, Choices: choices,
		}
	}
	return response
}

func pageResponses(pages []PageView) []generated.LessonPage {
	items := make([]generated.LessonPage, len(pages))
	for i, page := range pages {
		items[i] = pageResponse(page)
	}
	return items
}

func pageResponse(p PageView) generated.LessonPage {
	branches := make([]generated.LessonBranch, len(p.Branches))
	for i, branch := range p.Branches {
		branches[i] = generated.LessonBranch{
			Id: branch.ID, Position: int(branch.Position), Label: branch.Label,
			AnswerText: nullableOf(branch.AnswerText), ResponseHtml: branch.ResponseHTML,
			IsCorrect: branch.IsCorrect, Score: branch.Score,
			JumpType: generated.LessonJumpType(branch.JumpType), JumpTargetPageId: nullableOf(branch.JumpTarget),
		}
	}
	return generated.LessonPage{
		Id: p.ID, Position: int(p.Position), Kind: generated.LessonPageKind(p.Kind),
		QuestionType: questionType(p.QuestionType), Title: p.Title, BodyHtml: p.BodyHTML,
		Branches: branches, AnswerCount: p.Steps, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func participantResponse(p Person) generated.LessonParticipant {
	return generated.LessonParticipant{
		UserId: p.ID, FullName: p.FullName, Email: nonEmpty(p.Email), AvatarUrl: nonEmpty(p.AvatarURL),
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
