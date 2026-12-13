package completion

import (
	"context"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// Handler implements the completion endpoints of generated.StrictServerInterface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func caller(ctx context.Context) (uuid.UUID, error) {
	id, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return id, nil
}

// SetActivityCompletionRule implements generated.StrictServerInterface.
func (h *Handler) SetActivityCompletionRule(
	ctx context.Context,
	request generated.SetActivityCompletionRuleRequestObject,
) (generated.SetActivityCompletionRuleResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid("body", "request body is required")
	}
	input := RuleInput{
		Mode:          string(request.Body.Mode),
		RequireView:   boolVal(request.Body.RequireView),
		RequireSubmit: boolVal(request.Body.RequireSubmit),
		RequireGrade:  boolVal(request.Body.RequireGrade),
	}
	if request.Body.MinGradePercent.IsSpecified() && !request.Body.MinGradePercent.IsNull() {
		v, getErr := request.Body.MinGradePercent.Get()
		if getErr == nil {
			input.MinGradePercent = &v
		}
	}
	saved, err := h.service.SetRule(ctx, actorID, request.ActivityId, input)
	if err != nil {
		return nil, err
	}
	return generated.SetActivityCompletionRule200JSONResponse(toAPIRule(saved)), nil
}

// SetActivityPrerequisites implements generated.StrictServerInterface.
func (h *Handler) SetActivityPrerequisites(
	ctx context.Context,
	request generated.SetActivityPrerequisitesRequestObject,
) (generated.SetActivityPrerequisitesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid("body", "request body is required")
	}
	prereqs := make([]uuid.UUID, len(request.Body.PrerequisiteActivityIds))
	copy(prereqs, request.Body.PrerequisiteActivityIds)

	saved, err := h.service.SetPrerequisites(ctx, actorID, request.ActivityId, prereqs)
	if err != nil {
		return nil, err
	}
	out := make([]openapi_types.UUID, len(saved))
	copy(out, saved)
	return generated.SetActivityPrerequisites200JSONResponse{
		ActivityId:              request.ActivityId,
		PrerequisiteActivityIds: out,
	}, nil
}

// SetManualActivityCompletion implements generated.StrictServerInterface.
func (h *Handler) SetManualActivityCompletion(
	ctx context.Context,
	request generated.SetManualActivityCompletionRequestObject,
) (generated.SetManualActivityCompletionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid("body", "request body is required")
	}
	saved, err := h.service.SetManualCompletion(ctx, userID, request.ActivityId, string(request.Body.Status))
	if err != nil {
		return nil, err
	}
	return generated.SetManualActivityCompletion200JSONResponse(toAPIState(saved)), nil
}

// RecordActivityView implements generated.StrictServerInterface.
func (h *Handler) RecordActivityView(
	ctx context.Context,
	request generated.RecordActivityViewRequestObject,
) (generated.RecordActivityViewResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	state, err := h.service.RecordView(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.RecordActivityView200JSONResponse(toAPIState(state)), nil
}

// GetCourseCompletion implements generated.StrictServerInterface.
func (h *Handler) GetCourseCompletion(
	ctx context.Context,
	request generated.GetCourseCompletionRequestObject,
) (generated.GetCourseCompletionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	summary, err := h.service.GetCourseCompletion(ctx, userID, request.CourseId)
	if err != nil {
		return nil, err
	}
	items := make([]generated.CourseActivityCompletion, len(summary.Activities))
	for i, item := range summary.Activities {
		prereqs := make([]openapi_types.UUID, len(item.PrerequisiteIDs))
		copy(prereqs, item.PrerequisiteIDs)
		unmet := make([]generated.PrerequisiteSummary, len(item.UnmetPrerequisites))
		for j, u := range item.UnmetPrerequisites {
			unmet[j] = generated.PrerequisiteSummary{
				Id:    u.ID,
				Kind:  u.Kind,
				Title: u.Title,
			}
		}
		items[i] = generated.CourseActivityCompletion{
			ActivityId:         item.ActivityID,
			Rule:               toAPIRule(item.Rule),
			Status:             generated.CompletionStatus(item.Status),
			Source:             generated.CompletionSource(item.Source),
			CompletedAt:        item.CompletedAt,
			PrerequisiteIds:    prereqs,
			Locked:             item.Locked,
			UnmetPrerequisites: unmet,
		}
	}
	return generated.GetCourseCompletion200JSONResponse{
		CourseId:                 summary.CourseID,
		CompletionEnabled:        summary.CompletionEnabled,
		ShowCompletionConditions: summary.ShowCompletionConditions,
		TrackedCount:             summary.TrackedCount,
		CompletedCount:           summary.CompletedCount,
		ProgressPercent:          summary.ProgressPercent,
		Activities:               items,
	}, nil
}

// GetCourseCompletionReport implements generated.StrictServerInterface.
func (h *Handler) GetCourseCompletionReport(
	ctx context.Context,
	request generated.GetCourseCompletionReportRequestObject,
) (generated.GetCourseCompletionReportResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	report, err := h.service.GetCourseCompletionReport(ctx, actorID, request.CourseId)
	if err != nil {
		return nil, err
	}
	activities := make([]generated.CompletionReportActivity, len(report.Activities))
	for i, a := range report.Activities {
		activities[i] = generated.CompletionReportActivity{
			Id:    a.ID,
			Kind:  a.Kind,
			Title: a.Title,
			Mode:  generated.CompletionRuleMode(a.Mode),
		}
	}
	students := make([]generated.CompletionReportStudentRow, len(report.Students))
	for i, row := range report.Students {
		comps := make([]generated.ActivityCompletionState, len(row.Completions))
		for j, st := range row.Completions {
			comps[j] = toAPIState(st)
		}
		students[i] = generated.CompletionReportStudentRow{
			User: generated.Participant{
				Id:       row.User.ID,
				Username: row.User.Username,
				FullName: row.User.FullName,
				Email:    row.User.Email,
			},
			TrackedCount:    row.TrackedCount,
			CompletedCount:  row.CompletedCount,
			ProgressPercent: row.ProgressPercent,
			Completions:     comps,
		}
	}
	return generated.GetCourseCompletionReport200JSONResponse{
		CourseId:          report.CourseID,
		CompletionEnabled: report.CompletionEnabled,
		Activities:        activities,
		Students:          students,
	}, nil
}

func toAPIRule(rule Rule) generated.ActivityCompletionRule {
	var minGrade nullable.Nullable[float64]
	if rule.MinGradePercent != nil {
		minGrade = nullable.NewNullableWithValue(*rule.MinGradePercent)
	} else {
		minGrade = nullable.NewNullNullable[float64]()
	}
	return generated.ActivityCompletionRule{
		ActivityId:      rule.ActivityID,
		Mode:            generated.CompletionRuleMode(rule.Mode),
		RequireView:     rule.RequireView,
		RequireSubmit:   rule.RequireSubmit,
		RequireGrade:    rule.RequireGrade,
		MinGradePercent: minGrade,
	}
}

func toAPIState(st State) generated.ActivityCompletionState {
	return generated.ActivityCompletionState{
		ActivityId:  st.ActivityID,
		Status:      generated.CompletionStatus(st.Status),
		Source:      generated.CompletionSource(st.Source),
		CompletedAt: st.CompletedAt,
	}
}

func boolVal(v *bool) bool {
	if v == nil {
		return false
	}
	return *v
}
