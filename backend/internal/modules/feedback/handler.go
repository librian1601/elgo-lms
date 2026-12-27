package feedback

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Handler implements the feedback operations of generated.StrictServerInterface.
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

// CreateFeedback implements generated.StrictServerInterface.
func (h *Handler) CreateFeedback(ctx context.Context, request generated.CreateFeedbackRequestObject) (generated.CreateFeedbackResponseObject, error) {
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
	created, err := h.service.CreateFeedback(ctx, actorID, request.CourseId, request.SectionId, NewFeedback{
		Title:         body.Title,
		Summary:       valueOr(body.Summary, ""),
		IsVisible:     valueOr(body.IsVisible, true),
		Anonymous:     valueOr(body.Anonymous, true),
		AllowMultiple: valueOr(body.AllowMultiple, false),
		ShowSummary:   valueOr(body.ShowSummaryToStudents, false),
		OpenAt:        openAt.Value,
		CloseAt:       closeAt.Value,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateFeedback201JSONResponse(feedbackResponse(created)), nil
}

// GetFeedback implements generated.StrictServerInterface.
func (h *Handler) GetFeedback(ctx context.Context, request generated.GetFeedbackRequestObject) (generated.GetFeedbackResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.GetFeedback(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetFeedback200JSONResponse(feedbackResponse(found)), nil
}

// UpdateFeedback implements generated.StrictServerInterface.
func (h *Handler) UpdateFeedback(ctx context.Context, request generated.UpdateFeedbackRequestObject) (generated.UpdateFeedbackResponseObject, error) {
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
	updated, err := h.service.UpdateFeedback(ctx, actorID, request.ActivityId, Changes{
		ActivityChanges: ActivityChanges{Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible},
		Anonymous:       body.Anonymous,
		AllowMultiple:   body.AllowMultiple,
		ShowSummary:     body.ShowSummaryToStudents,
		OpenAt:          openAt,
		CloseAt:         closeAt,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateFeedback200JSONResponse(feedbackResponse(updated)), nil
}

// CreateFeedbackQuestion implements generated.StrictServerInterface.
func (h *Handler) CreateFeedbackQuestion(ctx context.Context, request generated.CreateFeedbackQuestionRequestObject) (generated.CreateFeedbackQuestionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateQuestion(ctx, actorID, request.ActivityId, questionInput(*request.Body))
	if err != nil {
		return nil, err
	}
	return generated.CreateFeedbackQuestion201JSONResponse(questionResponse(created)), nil
}

// UpdateFeedbackQuestion implements generated.StrictServerInterface.
func (h *Handler) UpdateFeedbackQuestion(ctx context.Context, request generated.UpdateFeedbackQuestionRequestObject) (generated.UpdateFeedbackQuestionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdateQuestion(ctx, actorID, request.ActivityId, request.QuestionId, questionInput(*request.Body))
	if err != nil {
		return nil, err
	}
	return generated.UpdateFeedbackQuestion200JSONResponse(questionResponse(updated)), nil
}

// DeleteFeedbackQuestion implements generated.StrictServerInterface.
func (h *Handler) DeleteFeedbackQuestion(ctx context.Context, request generated.DeleteFeedbackQuestionRequestObject) (generated.DeleteFeedbackQuestionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteQuestion(ctx, actorID, request.ActivityId, request.QuestionId); err != nil {
		return nil, err
	}
	return generated.DeleteFeedbackQuestion204Response{}, nil
}

// ReorderFeedbackQuestions implements generated.StrictServerInterface.
func (h *Handler) ReorderFeedbackQuestions(ctx context.Context, request generated.ReorderFeedbackQuestionsRequestObject) (generated.ReorderFeedbackQuestionsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	questions, err := h.service.ReorderQuestions(ctx, actorID, request.ActivityId, request.Body.QuestionIds)
	if err != nil {
		return nil, err
	}
	return generated.ReorderFeedbackQuestions200JSONResponse{Items: questionResponses(questions)}, nil
}

// SubmitFeedback implements generated.StrictServerInterface.
func (h *Handler) SubmitFeedback(ctx context.Context, request generated.SubmitFeedbackRequestObject) (generated.SubmitFeedbackResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	answers := make([]Answer, len(request.Body.Answers))
	for i, answer := range request.Body.Answers {
		answers[i] = Answer{
			QuestionID: answer.QuestionId,
			OptionIDs:  valueOr(answer.OptionIds, nil),
			Rating:     answer.Rating,
			Text:       answer.Text,
		}
	}
	updated, err := h.service.Submit(ctx, userID, request.ActivityId, Response{
		Anonymous: request.Body.Anonymous, Answers: answers,
	})
	if err != nil {
		return nil, err
	}
	return generated.SubmitFeedback201JSONResponse(feedbackResponse(updated)), nil
}

// ListFeedbackSubmissions implements generated.StrictServerInterface.
func (h *Handler) ListFeedbackSubmissions(ctx context.Context, request generated.ListFeedbackSubmissionsRequestObject) (generated.ListFeedbackSubmissionsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.service.ListSubmissions(ctx, actorID, request.ActivityId, Page{
		Limit:  valueOr(request.Params.Limit, DefaultPageSize),
		Offset: valueOr(request.Params.Offset, 0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]generated.FeedbackSubmission, len(page.Items))
	for i, submission := range page.Items {
		items[i] = submissionResponse(submission)
	}
	return generated.ListFeedbackSubmissions200JSONResponse{
		Items: items, Total: page.Total, Limit: page.Page.Limit, Offset: page.Page.Offset, Anonymous: page.Anonymous,
	}, nil
}

// GetFeedbackSummary implements generated.StrictServerInterface.
func (h *Handler) GetFeedbackSummary(ctx context.Context, request generated.GetFeedbackSummaryRequestObject) (generated.GetFeedbackSummaryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	summary, err := h.service.GetSummary(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetFeedbackSummary200JSONResponse(summaryResponse(summary)), nil
}

// ExportFeedbackCsv implements generated.StrictServerInterface.
func (h *Handler) ExportFeedbackCsv(ctx context.Context, request generated.ExportFeedbackCsvRequestObject) (generated.ExportFeedbackCsvResponseObject, error) {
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
	return generated.ExportFeedbackCsv200TextcsvCharsetUtf8Response{
		Body:          bytes.NewReader(export.Content),
		ContentLength: int64(len(export.Content)),
		Headers: generated.ExportFeedbackCsv200ResponseHeaders{
			ContentDisposition: &disposition,
			CacheControl:       &cache,
		},
	}, nil
}

func questionInput(body generated.FeedbackQuestionInput) QuestionInput {
	input := QuestionInput{
		Kind:      string(body.Kind),
		Prompt:    body.Prompt,
		Required:  valueOr(body.Required, false),
		RatingMax: body.RatingMax,
	}
	for _, option := range valueOr(body.Options, nil) {
		input.Options = append(input.Options, OptionInput{ID: option.Id, Label: option.Label})
	}
	return input
}

func feedbackResponse(f Feedback) generated.Feedback {
	return generated.Feedback{
		Activity:              activityResponse(f.Activity),
		Anonymous:             f.Settings.Anonymous,
		AllowMultiple:         f.Settings.AllowMultiple,
		ShowSummaryToStudents: f.Settings.ShowSummary,
		OpenAt:                nullableOf(f.Settings.OpenAt),
		CloseAt:               nullableOf(f.Settings.CloseAt),
		Questions:             questionResponses(f.Questions),
		IsOpen:                f.IsOpen,
		HasResponded:          f.HasResponded,
		CanRespond:            f.CanRespond,
		CanViewSummary:        f.CanViewSummary,
		CanManage:             f.CanManage,
		ResponseCount:         f.ResponseCount,
	}
}

func questionResponses(questions []Question) []generated.FeedbackQuestion {
	items := make([]generated.FeedbackQuestion, len(questions))
	for i, question := range questions {
		items[i] = questionResponse(question)
	}
	return items
}

func questionResponse(q Question) generated.FeedbackQuestion {
	options := make([]generated.FeedbackOption, len(q.Options))
	for i, option := range q.Options {
		options[i] = generated.FeedbackOption{Id: option.ID, Label: option.Label}
	}
	response := generated.FeedbackQuestion{
		Id:        q.ID,
		Position:  int(q.Position),
		Kind:      generated.FeedbackQuestionKind(q.Kind),
		Prompt:    q.Prompt,
		Required:  q.Required,
		Options:   options,
		CreatedAt: q.CreatedAt,
		UpdatedAt: q.UpdatedAt,
	}
	if q.Kind == QuestionRating {
		response.RatingMax = &q.RatingMax
	}
	return response
}

func submissionResponse(s SubmissionView) generated.FeedbackSubmission {
	answers := make([]generated.FeedbackAnswer, len(s.Answers))
	for i, answer := range s.Answers {
		answers[i] = generated.FeedbackAnswer{QuestionId: answer.QuestionID, Rating: answer.Rating, Text: answer.Text}
		if len(answer.OptionIDs) > 0 {
			answers[i].OptionIds = &answer.OptionIDs
		}
	}
	response := generated.FeedbackSubmission{
		Id:          s.ID,
		Respondent:  nullable.NewNullNullable[generated.FeedbackRespondent](),
		SubmittedAt: nullableOf(s.SubmittedAt),
		Answers:     answers,
	}
	if s.Respondent != nil {
		response.Respondent.Set(generated.FeedbackRespondent{
			UserId:    s.Respondent.ID,
			FullName:  s.Respondent.FullName,
			Email:     nonEmpty(s.Respondent.Email),
			AvatarUrl: nonEmpty(s.Respondent.AvatarURL),
		})
	}
	return response
}

func summaryResponse(s Summary) generated.FeedbackSummary {
	questions := make([]generated.FeedbackQuestionSummary, len(s.Questions))
	for i, entry := range s.Questions {
		question := generated.FeedbackQuestionSummary{
			QuestionId:    entry.Question.ID,
			Kind:          generated.FeedbackQuestionKind(entry.Question.Kind),
			Prompt:        entry.Question.Prompt,
			AnswerCount:   entry.AnswerCount,
			AverageRating: entry.AverageRating,
		}
		if entry.Options != nil {
			options := make([]generated.FeedbackOptionCount, len(entry.Options))
			for j, option := range entry.Options {
				options[j] = generated.FeedbackOptionCount{OptionId: option.ID, Label: option.Label, Count: option.Count}
			}
			question.Options = &options
		}
		if entry.Ratings != nil {
			ratings := make([]generated.FeedbackRatingCount, len(entry.Ratings))
			for j, count := range entry.Ratings {
				ratings[j] = generated.FeedbackRatingCount{Rating: j + 1, Count: count}
			}
			question.Ratings = &ratings
		}
		if entry.Texts != nil {
			question.Texts = &entry.Texts
		}
		questions[i] = question
	}
	return generated.FeedbackSummary{Anonymous: s.Anonymous, ResponseCount: s.ResponseCount, Questions: questions}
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

func nonEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func optionalTime(n nullable.Nullable[time.Time]) (OptionalTime, error) {
	if !n.IsSpecified() {
		return OptionalTime{}, nil
	}
	if n.IsNull() {
		return OptionalTime{Set: true}, nil
	}
	value, err := n.Get()
	if err != nil {
		return OptionalTime{}, fmt.Errorf("feedback: %w: %w", apperr.ErrValidation, err)
	}
	return OptionalTime{Set: true, Value: normalizeTime(&value)}, nil
}

func nullableOf(t *time.Time) nullable.Nullable[time.Time] {
	if t == nil {
		return nullable.NewNullNullable[time.Time]()
	}
	return nullable.NewNullableWithValue(t.UTC())
}
