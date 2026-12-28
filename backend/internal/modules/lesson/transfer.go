package lesson

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// TransferData holds a lesson's settings, ordered pages, and branching jumps
// without any learner attempts.
type TransferData struct {
	Settings Settings
	Pages    []Page
}

// ExportInTx loads one lesson's settings and ordered pages with branches inside tx.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (TransferData, error) {
	rd := reader{queries: r.queries.WithTx(tx)}
	settings, err := rd.GetSettings(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	pages, err := rd.ListPages(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	return TransferData{Settings: settings, Pages: pages}, nil
}

// ImportInTx validates, sanitizes, and creates lesson settings, pages, and
// remapped branching jumps inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data TransferData) (Settings, error) {
	settings := data.Settings
	settings.ActivityID = targetActivityID
	if settings.MaxScore <= 0 {
		settings.MaxScore = defaultMaxScore
	}
	if settings.GradingMethod == "" {
		settings.GradingMethod = GradingHighest
	}
	settings.OpenAt = normalizeTime(settings.OpenAt)
	settings.CloseAt = normalizeTime(settings.CloseAt)
	if err := checkSettings(settings); err != nil {
		return Settings{}, err
	}
	if len(data.Pages) > maxPages {
		return Settings{}, apperr.Invalid("pages", fmt.Sprintf("must be at most %d pages", maxPages))
	}

	t := &transaction{reader: reader{queries: r.queries.WithTx(tx)}, tx: tx, activities: r.activities}
	savedSettings, err := t.CreateSettings(ctx, settings)
	if err != nil {
		return Settings{}, fmt.Errorf("lesson.ImportInTx: %w", err)
	}

	// Pre-assign new page UUIDs so specific_page jumps can reference forward pages.
	pageMap := make(map[uuid.UUID]uuid.UUID, len(data.Pages))
	newPages := make([]Page, len(data.Pages))
	for i, src := range data.Pages {
		newID, idErr := uuid.NewV7()
		if idErr != nil {
			return Settings{}, fmt.Errorf("lesson.ImportInTx: %w", idErr)
		}
		if src.ID != uuid.Nil {
			if _, dup := pageMap[src.ID]; dup {
				return Settings{}, apperr.Invalid("pages", "duplicate page id")
			}
			pageMap[src.ID] = newID
		}
		newPages[i] = Page{ID: newID, ActivityID: targetActivityID}
	}

	// Validate and build every page with remapped jump targets before inserting.
	builtPages := make([]Page, len(data.Pages))
	for i, src := range data.Pages {
		branchInputs := make([]BranchInput, len(src.Branches))
		for j, b := range src.Branches {
			score := b.Score
			var jumpTarget *uuid.UUID
			if b.JumpType == JumpSpecificPage {
				if b.JumpTarget == nil {
					return Settings{}, apperr.Invalid("jump_target_page_id", "is required for specific_page")
				}
				mapped, ok := pageMap[*b.JumpTarget]
				if !ok {
					return Settings{}, apperr.Invalid("jump_target_page_id", "is not a page of this lesson")
				}
				jumpTarget = &mapped
			}
			branchInputs[j] = BranchInput{
				Label:        b.Label,
				AnswerText:   b.AnswerText,
				ResponseHTML: b.ResponseHTML,
				IsCorrect:    b.IsCorrect,
				Score:        &score,
				JumpType:     b.JumpType,
				JumpTarget:   jumpTarget,
			}
		}
		built, buildErr := buildPage(PageInput{
			Kind:         src.Kind,
			QuestionType: src.QuestionType,
			Title:        src.Title,
			BodyHTML:     src.BodyHTML,
			Branches:     branchInputs,
		}, nil, newPages)
		if buildErr != nil {
			return Settings{}, buildErr
		}
		built.ID = newPages[i].ID
		built.ActivityID = targetActivityID
		builtPages[i] = built
	}

	// Insert all page rows first so forward FK jump_target_page_id references succeed.
	createdRows := make([]sqlcdb.LessonPage, len(builtPages))
	for i, p := range builtPages {
		row, rowErr := t.queries.CreateLessonPage(ctx, sqlcdb.CreateLessonPageParams{
			ID:           p.ID,
			ActivityID:   targetActivityID,
			Kind:         p.Kind,
			QuestionType: nonEmpty(p.QuestionType),
			Title:        p.Title,
			BodyHtml:     p.BodyHTML,
		})
		if rowErr != nil {
			return Settings{}, translate("ImportInTx", rowErr)
		}
		createdRows[i] = row
	}
	for i, p := range builtPages {
		if _, brErr := t.saveBranches(ctx, createdRows[i], p.Branches); brErr != nil {
			return Settings{}, brErr
		}
	}

	return savedSettings, nil
}

// AnnounceTransferred publishes LessonCreated after commit so the gradebook
// creates its grade item.
func (s *Service) AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings Settings) {
	s.publish(ctx, LessonCreated{
		CourseID:   courseID,
		ActivityID: activityID,
		Title:      title,
		MaxScore:   settings.MaxScore,
		OccurredAt: s.now().UTC(),
	})
}
