package quiz

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// BankTransfer holds a course's live question categories and questions.
type BankTransfer struct {
	Categories []QuestionCategory
	Questions  []Question
}

// QuizTransfer holds one quiz's settings, sub-test sections, and question slots.
type QuizTransfer struct {
	Settings Settings
	Sections []Section
	Slots    []QuizQuestion
}

// ExportBankInTx reads every live question category and question of courseID inside tx.
func (r *Repository) ExportBankInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) (BankTransfer, error) {
	q := sqlcdb.New(tx)
	catRows, err := q.ListCourseQuestionCategoriesForTransfer(ctx, courseID)
	if err != nil {
		return BankTransfer{}, translate("ExportBankInTx", err)
	}
	cats := make([]QuestionCategory, len(catRows))
	for i, row := range catRows {
		cats[i] = questionCategoryFrom(row)
	}
	qRows, err := q.ListCourseQuestionsForTransfer(ctx, courseID)
	if err != nil {
		return BankTransfer{}, translate("ExportBankInTx", err)
	}
	questions, err := questionsFrom(qRows)
	if err != nil {
		return BankTransfer{}, fmt.Errorf("quiz.ExportBankInTx: %w", err)
	}
	return BankTransfer{Categories: cats, Questions: questions}, nil
}

// ImportBankInTx validates, sanitizes, and inserts question categories (preserving
// parent hierarchy) and questions into targetCourseID inside tx, returning maps
// from source category/question IDs to newly generated UUIDv7 IDs.
func (r *Repository) ImportBankInTx(
	ctx context.Context,
	tx pgx.Tx,
	targetCourseID, actorID uuid.UUID,
	bank BankTransfer,
) (catMap map[uuid.UUID]uuid.UUID, qMap map[uuid.UUID]uuid.UUID, err error) {
	q := queries{q: sqlcdb.New(tx), tx: tx, activities: r.activities}
	catMap = make(map[uuid.UUID]uuid.UUID, len(bank.Categories))
	qMap = make(map[uuid.UUID]uuid.UUID, len(bank.Questions))

	orderedCats, err := orderCategoriesForImport(bank.Categories)
	if err != nil {
		return nil, nil, err
	}

	var defaultCatID uuid.UUID
	for _, cat := range orderedCats {
		name, nameErr := normalizeCategoryName(cat.Name)
		if nameErr != nil {
			return nil, nil, nameErr
		}
		desc, descErr := normalizeCategoryDescription(cat.Description)
		if descErr != nil {
			return nil, nil, descErr
		}
		pos := max(cat.Position, 0)
		var newParent *uuid.UUID
		if cat.ParentID != nil {
			mapped, ok := catMap[*cat.ParentID]
			if !ok {
				return nil, nil, apperr.Invalid("question_categories", "references unknown parent category")
			}
			newParent = &mapped
		}
		isDefault := cat.IsDefault && newParent == nil && defaultCatID == uuid.Nil
		newID, idErr := uuid.NewV7()
		if idErr != nil {
			return nil, nil, fmt.Errorf("quiz.ImportBankInTx: %w", idErr)
		}
		if _, insErr := q.q.CreateQuestionCategoryForTransfer(ctx, sqlcdb.CreateQuestionCategoryForTransferParams{
			ID:          newID,
			CourseID:    targetCourseID,
			ParentID:    newParent,
			Name:        name,
			Description: desc,
			Position:    pos,
			IsDefault:   isDefault,
			CreatedBy:   &actorID,
		}); insErr != nil {
			return nil, nil, translate("ImportBankInTx", insErr)
		}
		catMap[cat.ID] = newID
		if isDefault {
			defaultCatID = newID
		}
	}

	// Ensure a default category exists if any question has no category assigned.
	ensureDefault := func() (uuid.UUID, error) {
		if defaultCatID != uuid.Nil {
			return defaultCatID, nil
		}
		id, idErr := uuid.NewV7()
		if idErr != nil {
			return uuid.Nil, fmt.Errorf("quiz.ImportBankInTx: %w", idErr)
		}
		if ensErr := q.EnsureDefaultQuestionCategory(ctx, id, targetCourseID, defaultQuestionCategoryName, &actorID); ensErr != nil {
			return uuid.Nil, ensErr
		}
		def, getErr := q.GetDefaultQuestionCategory(ctx, targetCourseID)
		if getErr != nil {
			return uuid.Nil, getErr
		}
		defaultCatID = def.ID
		return defaultCatID, nil
	}

	for _, item := range bank.Questions {
		var targetCat *uuid.UUID
		if item.CategoryID != nil {
			if mapped, ok := catMap[*item.CategoryID]; ok {
				targetCat = &mapped
			}
		}
		if targetCat == nil {
			defID, defErr := ensureDefault()
			if defErr != nil {
				return nil, nil, defErr
			}
			targetCat = &defID
		}
		normalized, normErr := normalizeQuestion(Question{
			Kind:          item.Kind,
			Prompt:        item.Prompt,
			Payload:       item.Payload,
			DefaultPoints: item.DefaultPoints,
			Tags:          item.Tags,
		})
		if normErr != nil {
			return nil, nil, normErr
		}
		newID, idErr := uuid.NewV7()
		if idErr != nil {
			return nil, nil, fmt.Errorf("quiz.ImportBankInTx: %w", idErr)
		}
		normalized.ID = newID
		normalized.CourseID = targetCourseID
		normalized.CategoryID = targetCat
		normalized.CreatedBy = actorID
		if _, createErr := q.CreateQuestion(ctx, normalized); createErr != nil {
			return nil, nil, fmt.Errorf("quiz.ImportBankInTx: %w", createErr)
		}
		qMap[item.ID] = newID
	}

	return catMap, qMap, nil
}

// orderCategoriesForImport sorts categories topologically (parents before
// children) and rejects cycles, duplicate IDs, missing parents, and trees
// exceeding maxQuestionCategoryDepth.
func orderCategoriesForImport(categories []QuestionCategory) ([]QuestionCategory, error) {
	byID := make(map[uuid.UUID]QuestionCategory, len(categories))
	for _, c := range categories {
		if c.ID == uuid.Nil {
			return nil, apperr.Invalid("question_categories", "category id is required")
		}
		if _, dup := byID[c.ID]; dup {
			return nil, apperr.Invalid("question_categories", "duplicate category id")
		}
		byID[c.ID] = c
	}
	depths := make(map[uuid.UUID]int, len(categories))
	var resolveDepth func(id uuid.UUID, visiting map[uuid.UUID]bool) (int, error)
	resolveDepth = func(id uuid.UUID, visiting map[uuid.UUID]bool) (int, error) {
		if d, ok := depths[id]; ok {
			return d, nil
		}
		if visiting[id] {
			return 0, apperr.Invalid("question_categories", "category hierarchy contains a cycle")
		}
		c := byID[id]
		if c.ParentID == nil {
			depths[id] = 1
			return 1, nil
		}
		if _, ok := byID[*c.ParentID]; !ok {
			return 0, apperr.Invalid("question_categories", "category parent does not exist")
		}
		visiting[id] = true
		parentDepth, err := resolveDepth(*c.ParentID, visiting)
		delete(visiting, id)
		if err != nil {
			return 0, err
		}
		d := parentDepth + 1
		if d > maxQuestionCategoryDepth {
			return 0, apperr.Invalid("question_categories", "category hierarchy exceeds maximum depth")
		}
		depths[id] = d
		return d, nil
	}
	for _, c := range categories {
		if _, err := resolveDepth(c.ID, map[uuid.UUID]bool{}); err != nil {
			return nil, err
		}
	}
	// Preserve original order within each depth level.
	ordered := make([]QuestionCategory, 0, len(categories))
	for depth := 1; depth <= maxQuestionCategoryDepth; depth++ {
		for _, c := range categories {
			if depths[c.ID] == depth {
				ordered = append(ordered, c)
			}
		}
	}
	return ordered, nil
}

// ExportQuizInTx loads settings, sub-test sections, and question slots for one quiz.
func (r *Repository) ExportQuizInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (QuizTransfer, error) {
	q := queries{q: sqlcdb.New(tx), tx: tx, activities: r.activities}
	settings, err := q.GetQuiz(ctx, activityID)
	if err != nil {
		return QuizTransfer{}, err
	}
	sections, err := q.ListSections(ctx, activityID)
	if err != nil {
		return QuizTransfer{}, err
	}
	slots, err := q.ListQuizQuestions(ctx, activityID)
	if err != nil {
		return QuizTransfer{}, err
	}
	return QuizTransfer{Settings: settings, Sections: sections, Slots: slots}, nil
}

// ImportQuizInTx creates quiz settings, sub-test sections, and remapped question
// slots for targetActivityID inside tx.
func (r *Repository) ImportQuizInTx(
	ctx context.Context,
	tx pgx.Tx,
	targetCourseID, targetActivityID uuid.UUID,
	data QuizTransfer,
	catMap, qMap map[uuid.UUID]uuid.UUID,
) error {
	q := queries{q: sqlcdb.New(tx), tx: tx, activities: r.activities}

	settings := data.Settings
	settings.ActivityID = targetActivityID
	if settings.ShowResultsMode == "" {
		settings.ShowResultsMode = ResultsImmediately
	}
	if settings.MaxScore <= 0 {
		settings.MaxScore = DefaultMaxScore
	}
	normalizedSettings, err := normalizeSettings(settings)
	if err != nil {
		return err
	}
	if _, err = q.CreateQuiz(ctx, normalizedSettings); err != nil {
		return fmt.Errorf("quiz.ImportQuizInTx: %w", err)
	}

	secMap := make(map[uuid.UUID]uuid.UUID, len(data.Sections))
	for i, sec := range data.Sections {
		normSec, secErr := normalizeSection(sec)
		if secErr != nil {
			return secErr
		}
		newSecID, idErr := uuid.NewV7()
		if idErr != nil {
			return fmt.Errorf("quiz.ImportQuizInTx: %w", idErr)
		}
		normSec.ID = newSecID
		normSec.QuizID = targetActivityID
		normSec.Position = int32(i) // #nosec G115 -- bounded by quiz section count
		if _, createErr := q.CreateSection(ctx, normSec); createErr != nil {
			return fmt.Errorf("quiz.ImportQuizInTx: %w", createErr)
		}
		secMap[sec.ID] = newSecID
	}

	if len(data.Slots) == 0 {
		return nil
	}

	choices := make([]QuestionChoice, len(data.Slots))
	for i, slot := range data.Slots {
		pts := slot.Points
		page := max(slot.PageNumber, 1)
		c := QuestionChoice{
			SlotType:             slot.SlotType,
			IncludeSubcategories: slot.IncludeSubcategories,
			Points:               &pts,
			PageNumber:           &page,
		}
		if slot.SectionID != nil {
			mappedSec, ok := secMap[*slot.SectionID]
			if !ok {
				return apperr.Invalid("quiz.slots", "references unknown quiz section")
			}
			c.SectionID = &mappedSec
		}
		if c.SlotType == "" || c.SlotType == SlotFixed {
			mappedQ, ok := qMap[slot.QuestionID]
			if !ok {
				return apperr.Invalid("quiz.slots", "references unknown question in bank")
			}
			c.SlotType = SlotFixed
			c.QuestionID = mappedQ
		} else {
			if slot.CategoryID == nil {
				return apperr.Invalid("quiz.slots", "random slot requires random_category_id")
			}
			mappedCat, ok := catMap[*slot.CategoryID]
			if !ok {
				return apperr.Invalid("quiz.slots", "random slot references unknown question category")
			}
			c.CategoryID = &mappedCat
		}
		choices[i] = c
	}

	normalizedChoices, err := normalizeChoices(choices)
	if err != nil {
		return err
	}

	mappedSlots := make([]QuizQuestion, len(normalizedChoices))
	total := 0.0
	for i, c := range normalizedChoices {
		pts := *c.Points
		total += pts
		mappedSlots[i] = QuizQuestion{
			SlotType:             c.SlotType,
			QuestionID:           c.QuestionID,
			CategoryID:           c.CategoryID,
			IncludeSubcategories: c.IncludeSubcategories,
			Position:             int32(i), // #nosec G115 -- bounded by maxQuizQuestions (500)
			PageNumber:           *c.PageNumber,
			Points:               pts,
			SectionID:            c.SectionID,
		}
	}
	if err = checkRandomSlots(ctx, q, targetCourseID, mappedSlots); err != nil {
		return err
	}
	if err = q.ReplaceQuizQuestions(ctx, targetActivityID, mappedSlots); err != nil {
		return fmt.Errorf("quiz.ImportQuizInTx: %w", err)
	}
	if total = round2(total); total > 0 && total <= maxPoints && total != normalizedSettings.MaxScore {
		if _, err = q.SetQuizMaxScore(ctx, targetActivityID, total); err != nil {
			return fmt.Errorf("quiz.ImportQuizInTx: %w", err)
		}
	}
	return nil
}
