package gradebook

import (
	"bytes"
	"context"
	"fmt"
	"math"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Handler implements the gradebook operations of the strict server interface.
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

// ---- reading ----

// GetCourseGradebook implements generated.StrictServerInterface.
func (h *Handler) GetCourseGradebook(ctx context.Context, request generated.GetCourseGradebookRequestObject) (generated.GetCourseGradebookResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	matrix, err := h.service.Matrix(ctx, userID, request.CourseId, request.Params.GroupId)
	if err != nil {
		return nil, err
	}
	return generated.GetCourseGradebook200JSONResponse(matrixResponse(matrix)), nil
}

// GetMyGradebook implements generated.StrictServerInterface.
func (h *Handler) GetMyGradebook(ctx context.Context, request generated.GetMyGradebookRequestObject) (generated.GetMyGradebookResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.service.MyGradebook(ctx, userID, request.CourseId)
	if err != nil {
		return nil, err
	}
	return generated.GetMyGradebook200JSONResponse(studentResponse(view)), nil
}

// ExportGradebookCsv implements generated.StrictServerInterface.
func (h *Handler) ExportGradebookCsv(ctx context.Context, request generated.ExportGradebookCsvRequestObject) (generated.ExportGradebookCsvResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	export, err := h.service.Export(ctx, userID, request.CourseId, request.Params.GroupId)
	if err != nil {
		return nil, err
	}
	disposition := storage.ContentDisposition(export.Filename)
	// Grades are personal data: no shared or stored copies.
	cache := "private, no-store"
	return generated.ExportGradebookCsv200TextcsvCharsetUtf8Response{
		Body: bytes.NewReader(export.Content), ContentLength: int64(len(export.Content)),
		Headers: generated.ExportGradebookCsv200ResponseHeaders{
			ContentDisposition: &disposition, CacheControl: &cache,
		},
	}, nil
}

// ---- categories ----

// CreateGradeCategory implements generated.StrictServerInterface.
func (h *Handler) CreateGradeCategory(ctx context.Context, request generated.CreateGradeCategoryRequestObject) (generated.CreateGradeCategoryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	sortOrder, err := int32Of("sort_order", body.SortOrder)
	if err != nil {
		return nil, err
	}
	created, err := h.service.CreateCategory(ctx, userID, request.CourseId, NewCategory{
		Name: body.Name, Weight: body.Weight, SortOrder: sortOrder,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateGradeCategory201JSONResponse(categoryResponse(created)), nil
}

// UpdateGradeCategory implements generated.StrictServerInterface.
func (h *Handler) UpdateGradeCategory(ctx context.Context, request generated.UpdateGradeCategoryRequestObject) (generated.UpdateGradeCategoryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	sortOrder, err := int32Of("sort_order", body.SortOrder)
	if err != nil {
		return nil, err
	}
	updated, err := h.service.UpdateCategory(ctx, userID, request.Id, CategoryChanges{
		Name: body.Name, Weight: body.Weight, SortOrder: sortOrder,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateGradeCategory200JSONResponse(categoryResponse(updated)), nil
}

// DeleteGradeCategory implements generated.StrictServerInterface.
func (h *Handler) DeleteGradeCategory(ctx context.Context, request generated.DeleteGradeCategoryRequestObject) (generated.DeleteGradeCategoryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteCategory(ctx, userID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteGradeCategory204Response{}, nil
}

// ---- items ----

// CreateGradeItem implements generated.StrictServerInterface.
func (h *Handler) CreateGradeItem(ctx context.Context, request generated.CreateGradeItemRequestObject) (generated.CreateGradeItemResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	position, err := int32Of("position", body.Position)
	if err != nil {
		return nil, err
	}
	created, err := h.service.CreateItem(ctx, userID, request.CourseId, NewItem{
		Title: body.Title, CategoryID: body.CategoryId, MaxScore: body.MaxScore,
		Weight: body.Weight, IsHidden: body.IsHidden, Position: position,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateGradeItem201JSONResponse(itemResponse(created)), nil
}

// UpdateGradeItem implements generated.StrictServerInterface.
func (h *Handler) UpdateGradeItem(ctx context.Context, request generated.UpdateGradeItemRequestObject) (generated.UpdateGradeItemResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	position, err := int32Of("position", body.Position)
	if err != nil {
		return nil, err
	}
	changes := ItemChanges{
		Title: body.Title, MaxScore: body.MaxScore, Weight: body.Weight,
		IsHidden: body.IsHidden, Position: position,
	}
	if body.CategoryId.IsSpecified() {
		changes.CategoryID.Set = true
		if !body.CategoryId.IsNull() {
			id, getErr := body.CategoryId.Get()
			if getErr != nil {
				return nil, fmt.Errorf("gradebook: %w: %w", apperr.ErrValidation, getErr)
			}
			changes.CategoryID.Value = &id
		}
	}
	updated, err := h.service.UpdateItem(ctx, userID, request.Id, changes)
	if err != nil {
		return nil, err
	}
	return generated.UpdateGradeItem200JSONResponse(itemResponse(updated)), nil
}

// DeleteGradeItem implements generated.StrictServerInterface.
func (h *Handler) DeleteGradeItem(ctx context.Context, request generated.DeleteGradeItemRequestObject) (generated.DeleteGradeItemResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteItem(ctx, userID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteGradeItem204Response{}, nil
}

// ---- entries ----

// SetGradeEntry implements generated.StrictServerInterface.
func (h *Handler) SetGradeEntry(ctx context.Context, request generated.SetGradeEntryRequestObject) (generated.SetGradeEntryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil || !body.OverrideScore.IsSpecified() {
		return nil, apperr.Invalid("override_score", "is required; send null to remove the override")
	}
	override := Override{Feedback: valueOr(body.Feedback, "")}
	if !body.OverrideScore.IsNull() {
		score, getErr := body.OverrideScore.Get()
		if getErr != nil {
			return nil, fmt.Errorf("gradebook: %w: %w", apperr.ErrValidation, getErr)
		}
		override.Score = &score
	}
	entry, item, err := h.service.SetEntry(ctx, userID, request.ItemId, request.UserId, override)
	if err != nil {
		return nil, err
	}
	return generated.SetGradeEntry200JSONResponse(entryResponse(item, entry)), nil
}

// ---- responses ----

func categoryResponse(c Category) generated.GradeCategory {
	return generated.GradeCategory{
		Id: c.ID, CourseId: c.CourseID, Name: c.Name, Weight: c.Weight, SortOrder: int(c.SortOrder),
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func itemResponse(i Item) generated.GradeItem {
	return generated.GradeItem{
		Id: i.ID, CourseId: i.CourseID, CategoryId: i.CategoryID,
		SourceType: generated.GradeSourceType(i.SourceType), SourceId: i.SourceID, Title: i.Title,
		MaxScore: i.MaxScore, Weight: i.Weight, IsHidden: i.IsHidden, Position: int(i.Position),
		CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
	}
}

func entryResponse(item Item, e Entry) generated.GradeEntry {
	score := e.Score()
	return generated.GradeEntry{
		ItemId: e.GradeItemID, UserId: e.UserID, Score: score, Percent: Percent(item, score),
		RawScore: e.RawScore, OverrideScore: e.OverrideScore, IsOverridden: e.OverrideScore != nil,
		Feedback: e.Feedback, GradedAt: e.SourceGradedAt, OverriddenBy: e.OverriddenBy,
		OverriddenAt: e.OverriddenAt, UpdatedAt: e.UpdatedAt,
	}
}

func letterOf(result Result) *generated.GradeLetter {
	if result.Letter == "" {
		return nil
	}
	letter := generated.GradeLetter(result.Letter)
	return &letter
}

func matrixResponse(m Matrix) generated.GradebookMatrix {
	categories := make([]generated.GradeCategory, len(m.Categories))
	for i, category := range m.Categories {
		categories[i] = categoryResponse(category)
	}
	items := make([]generated.GradebookItem, len(m.Items))
	byID := make(map[uuid.UUID]Item, len(m.Items))
	for i, item := range m.Items {
		byID[item.ID] = item
		base := itemResponse(item)
		nominal := m.Nominal.Items[item.ID]
		items[i] = generated.GradebookItem{
			Id: base.Id, CourseId: base.CourseId, CategoryId: base.CategoryId,
			SourceType: base.SourceType, SourceId: base.SourceId, Title: base.Title,
			MaxScore: base.MaxScore, Weight: base.Weight, IsHidden: base.IsHidden,
			Position: base.Position, CreatedAt: base.CreatedAt, UpdatedAt: base.UpdatedAt,
			Counts: nominal.Counts, NominalWeight: nominal.EffectiveWeight,
		}
	}
	students := make([]generated.GradebookStudent, len(m.Students))
	for i, student := range m.Students {
		scores := make([]generated.CategoryScore, len(m.Categories))
		for j, category := range m.Categories {
			scores[j] = generated.CategoryScore{
				CategoryId: category.ID, Percent: student.Result.Categories[category.ID].Percent,
			}
		}
		cells := make([]generated.GradeEntry, 0, len(student.Entries))
		// In item order, so that responses are stable.
		for _, item := range m.Items {
			if entry, ok := student.Entries[item.ID]; ok {
				cells = append(cells, entryResponse(byID[item.ID], entry))
			}
		}
		students[i] = generated.GradebookStudent{
			User: generated.Participant{
				Id: student.User.ID, Username: student.User.Username,
				FullName: student.User.FullName, Email: participantEmail(student.User.Email),
			},
			FinalPercentage: student.Result.FinalPercentage, Letter: letterOf(student.Result),
			Categories: scores, Cells: cells,
		}
	}
	return generated.GradebookMatrix{
		CourseId: m.Course.ID, Weighted: m.Nominal.Weighted,
		Categories: categories, Items: items, Students: students,
	}
}

func studentResponse(v StudentView) generated.StudentGradebook {
	categories := make([]generated.StudentGradeCategory, len(v.Categories))
	for i, category := range v.Categories {
		outcome := v.Result.Categories[category.ID]
		categories[i] = generated.StudentGradeCategory{
			Id: category.ID, CourseId: category.CourseID, Name: category.Name, Weight: category.Weight,
			SortOrder: int(category.SortOrder), CreatedAt: category.CreatedAt, UpdatedAt: category.UpdatedAt,
			Percent: outcome.Percent, EffectiveWeight: outcome.EffectiveWeight, Contribution: outcome.Contribution,
		}
	}
	items := make([]generated.StudentGradeItem, len(v.Items))
	for i, item := range v.Items {
		entry := v.Entries[item.ID]
		outcome := v.Result.Items[item.ID]
		items[i] = generated.StudentGradeItem{
			Id: item.ID, CategoryId: item.CategoryID, SourceType: generated.GradeSourceType(item.SourceType),
			SourceId: item.SourceID, Title: item.Title, MaxScore: item.MaxScore, Weight: item.Weight,
			Position: int(item.Position), Score: entry.Score(), Percent: outcome.Percent,
			IsOverridden: entry.OverrideScore != nil, Feedback: entry.Feedback, GradedAt: entry.SourceGradedAt,
			Counted: outcome.Counted, EffectiveWeight: outcome.EffectiveWeight, Contribution: outcome.Contribution,
		}
	}
	return generated.StudentGradebook{
		CourseId: v.CourseID, Weighted: v.Result.Weighted, FinalPercentage: v.Result.FinalPercentage,
		Letter: letterOf(v.Result), Categories: categories, Items: items,
	}
}

// participantEmail is the email of a participant, left out when its user
// hides it from the caller (iam gives it empty then).
func participantEmail(email string) *string {
	if email == "" {
		return nil
	}
	return &email
}
