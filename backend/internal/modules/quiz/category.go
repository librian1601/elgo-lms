package quiz

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

const (
	defaultQuestionCategoryName = "Default"
	maxQuestionCategoryNameLen  = 150
	maxQuestionCategoryDescLen  = 20000
	maxQuestionCategoryDepth    = 8
	maxBulkMoveQuestions        = 500
)

func normalizeCategoryName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > maxQuestionCategoryNameLen {
		return "", apperr.Invalid("name", fmt.Sprintf("must have 1 to %d characters", maxQuestionCategoryNameLen))
	}
	if !validText(trimmed) || strings.ContainsFunc(trimmed, unicode.IsControl) {
		return "", apperr.Invalid("name", "contains invalid characters")
	}
	return trimmed, nil
}

func normalizeCategoryDescription(desc string) (string, error) {
	if err := prose("description", desc, maxQuestionCategoryDescLen); err != nil {
		return "", err
	}
	cleaned := sanitize.HTML(desc)
	if sanitize.IsBlank(cleaned) {
		return "", nil
	}
	if utf8.RuneCountInString(cleaned) > maxQuestionCategoryDescLen {
		return "", apperr.Invalid("description", fmt.Sprintf("must be at most %d characters", maxQuestionCategoryDescLen))
	}
	return cleaned, nil
}

func checkCategoryPosition(pos int32) error {
	if pos < 0 {
		return apperr.Invalid("position", "must not be negative")
	}
	return nil
}

// ensureDefaultCategory guarantees that the course has a live Default root
// question category, creating one idempotently under the unique partial index.
func (s *Service) ensureDefaultCategory(ctx context.Context, q Querier, courseID, actorID uuid.UUID) (QuestionCategory, error) {
	existing, err := q.GetDefaultQuestionCategory(ctx, courseID)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, apperr.ErrNotFound) {
		return QuestionCategory{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return QuestionCategory{}, err
	}
	if err = q.EnsureDefaultQuestionCategory(ctx, id, courseID, defaultQuestionCategoryName, &actorID); err != nil {
		return QuestionCategory{}, err
	}
	return q.GetDefaultQuestionCategory(ctx, courseID)
}

// ListQuestionCategories returns every live question category in the course
// along with its direct question count. It ensures a Default root category
// exists so newly authored courses always have a deterministic home.
func (s *Service) ListQuestionCategories(ctx context.Context, actorID, courseID uuid.UUID) ([]QuestionCategory, error) {
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return nil, fmt.Errorf("quiz.ListQuestionCategories: %w", err)
	}
	if _, err := s.ensureDefaultCategory(ctx, s.store, courseID, actorID); err != nil {
		return nil, fmt.Errorf("quiz.ListQuestionCategories: %w", err)
	}
	items, err := s.store.ListQuestionCategoriesWithCounts(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("quiz.ListQuestionCategories: %w", err)
	}
	return items, nil
}

// CreateQuestionCategory adds a new category node inside a course's question
// bank tree.
func (s *Service) CreateQuestionCategory(ctx context.Context, actorID, courseID uuid.UUID, input NewQuestionCategory) (QuestionCategory, error) {
	name, err := normalizeCategoryName(input.Name)
	if err != nil {
		return QuestionCategory{}, err
	}
	description, err := normalizeCategoryDescription(input.Description)
	if err != nil {
		return QuestionCategory{}, err
	}
	if err = checkCategoryPosition(input.Position); err != nil {
		return QuestionCategory{}, err
	}
	if err = s.manageBank(ctx, actorID, courseID); err != nil {
		return QuestionCategory{}, fmt.Errorf("quiz.CreateQuestionCategory: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return QuestionCategory{}, fmt.Errorf("quiz.CreateQuestionCategory: %w", err)
	}

	var created QuestionCategory
	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockQuestionCategoryTree(ctx, courseID); txErr != nil {
			return txErr
		}
		if _, txErr := s.ensureDefaultCategory(ctx, q, courseID, actorID); txErr != nil {
			return txErr
		}
		if input.ParentID != nil {
			ancestors, txErr := q.ListQuestionCategoryAncestorIDs(ctx, courseID, *input.ParentID)
			if txErr != nil {
				return txErr
			}
			if len(ancestors) == 0 {
				return apperr.Invalid("parent_id", "parent category does not exist in this course")
			}
			if len(ancestors)+1 > maxQuestionCategoryDepth {
				return apperr.Invalid("parent_id", fmt.Sprintf("category nesting cannot exceed %d levels", maxQuestionCategoryDepth))
			}
		}
		var txErr error
		created, txErr = q.CreateQuestionCategory(ctx, QuestionCategory{
			ID:          id,
			CourseID:    courseID,
			ParentID:    input.ParentID,
			Name:        name,
			Description: description,
			Position:    input.Position,
			CreatedBy:   &actorID,
		})
		return txErr
	})
	if err != nil {
		return QuestionCategory{}, fmt.Errorf("quiz.CreateQuestionCategory: %w", err)
	}

	s.publish(ctx, QuestionCategoryCreated{
		CourseID:   courseID,
		CategoryID: created.ID,
		ParentID:   created.ParentID,
		ActorID:    actorID,
	})
	return created, nil
}

// UpdateQuestionCategory updates a category's name, description, position or
// parent while strictly preventing cycles, cross-course reparenting, and depth
// overflow. A category cannot leave a parent that needs its questions for the
// random slots of a live quiz.
func (s *Service) UpdateQuestionCategory(ctx context.Context, actorID, courseID, categoryID uuid.UUID, changes QuestionCategoryChanges) (QuestionCategory, error) {
	if changes.Name != nil {
		name, err := normalizeCategoryName(*changes.Name)
		if err != nil {
			return QuestionCategory{}, err
		}
		changes.Name = &name
	}
	if changes.Description != nil {
		desc, err := normalizeCategoryDescription(*changes.Description)
		if err != nil {
			return QuestionCategory{}, err
		}
		changes.Description = &desc
	}
	if changes.Position != nil {
		if err := checkCategoryPosition(*changes.Position); err != nil {
			return QuestionCategory{}, err
		}
	}
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return QuestionCategory{}, fmt.Errorf("quiz.UpdateQuestionCategory: %w", err)
	}
	var deletedQuizzes map[uuid.UUID]bool
	if changes.ParentID.Set {
		var err error
		if deletedQuizzes, err = s.deletedQuizzes(ctx, courseID, nil); err != nil {
			return QuestionCategory{}, fmt.Errorf("quiz.UpdateQuestionCategory: %w", err)
		}
	}

	var updated QuestionCategory
	err := s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockQuestionCategoryTree(ctx, courseID); txErr != nil {
			return txErr
		}
		existing, txErr := q.LockQuestionCategoryForUpdate(ctx, courseID, categoryID)
		if txErr != nil {
			return txErr
		}
		apply(&existing.Name, changes.Name)
		apply(&existing.Description, changes.Description)
		apply(&existing.Position, changes.Position)

		if changes.ParentID.Set {
			if existing.IsDefault && changes.ParentID.Value != nil {
				return apperr.Invalid("parent_id", "default category must remain at the top level")
			}
			if changes.ParentID.Value != nil {
				parentID := *changes.ParentID.Value
				if parentID == categoryID {
					return apperr.Invalid("parent_id", "a category cannot be its own parent")
				}
				ancestors, ancErr := q.ListQuestionCategoryAncestorIDs(ctx, courseID, parentID)
				if ancErr != nil {
					return ancErr
				}
				if len(ancestors) == 0 {
					return apperr.Invalid("parent_id", "parent category does not exist in this course")
				}
				if slices.Contains(ancestors, categoryID) {
					return apperr.Invalid("parent_id", "cannot move a category under one of its descendants")
				}
				height, hErr := q.GetQuestionCategorySubtreeHeight(ctx, courseID, categoryID)
				if hErr != nil {
					return hErr
				}
				if len(ancestors)+1+int(height) > maxQuestionCategoryDepth {
					return apperr.Invalid("parent_id", fmt.Sprintf("category nesting cannot exceed %d levels", maxQuestionCategoryDepth))
				}
			}
			if valueOr(existing.ParentID, uuid.Nil) != valueOr(changes.ParentID.Value, uuid.Nil) {
				guardErr := guardPools(ctx, q, courseID, deletedQuizzes, func(bank bankLayout) {
					bank.moveCategory(categoryID, changes.ParentID.Value)
				})
				if guardErr != nil {
					return guardErr
				}
			}
			existing.ParentID = changes.ParentID.Value
		}

		updated, txErr = q.UpdateQuestionCategory(ctx, existing)
		if txErr != nil {
			return txErr
		}
		count, cErr := q.CountQuestionCategoryQuestions(ctx, courseID, updated.ID)
		if cErr != nil {
			return cErr
		}
		updated.QuestionCount = count
		return nil
	})
	if err != nil {
		return QuestionCategory{}, fmt.Errorf("quiz.UpdateQuestionCategory: %w", err)
	}

	s.publish(ctx, QuestionCategoryUpdated{
		CourseID:   courseID,
		CategoryID: updated.ID,
		ParentID:   updated.ParentID,
		ActorID:    actorID,
	})
	return updated, nil
}

// DeleteQuestionCategory soft-deletes a non-default category without ever
// deleting questions. If the category still holds questions or active
// subcategories, moveToCategoryID is required so they are atomically migrated
// in the same transaction. A category that a live quiz draws random questions
// from stays, and so does one whose contents its parents need for such a quiz.
func (s *Service) DeleteQuestionCategory(ctx context.Context, actorID, courseID, categoryID uuid.UUID, moveToCategoryID *uuid.UUID) error {
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return fmt.Errorf("quiz.DeleteQuestionCategory: %w", err)
	}
	deletedQuizzes, err := s.deletedQuizzes(ctx, courseID, nil)
	if err != nil {
		return fmt.Errorf("quiz.DeleteQuestionCategory: %w", err)
	}

	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockQuestionCategoryTree(ctx, courseID); txErr != nil {
			return txErr
		}
		existing, txErr := q.LockQuestionCategoryForUpdate(ctx, courseID, categoryID)
		if txErr != nil {
			return txErr
		}
		if existing.IsDefault {
			return apperr.Conflict(CodeQuestionCategoryDefault, "the default question category cannot be deleted")
		}
		// The row lock keeps quizzes from adding slots of the category until
		// commit.
		using, txErr := q.QuizzesUsingQuestionCategories(ctx, []uuid.UUID{categoryID})
		if txErr != nil {
			return txErr
		}
		for _, quizID := range using {
			if !deletedQuizzes[quizID] {
				return apperr.Conflict(CodeQuestionCategoryInUse,
					"a quiz draws random questions from this category, remove those slots first")
			}
		}
		qCount, txErr := q.CountQuestionCategoryQuestions(ctx, courseID, categoryID)
		if txErr != nil {
			return txErr
		}
		cCount, txErr := q.CountQuestionCategorySubcategories(ctx, courseID, categoryID)
		if txErr != nil {
			return txErr
		}
		if (qCount > 0 || cCount > 0) && moveToCategoryID == nil {
			return apperr.Conflict(CodeQuestionCategoryNotEmpty,
				"category still contains questions or subcategories; specify move_to_category_id to move them")
		}
		if moveToCategoryID != nil {
			targetID := *moveToCategoryID
			if targetID == categoryID {
				return apperr.Invalid("move_to_category_id", "cannot move contents into the category being deleted")
			}
			targetAncestors, ancErr := q.ListQuestionCategoryAncestorIDs(ctx, courseID, targetID)
			if ancErr != nil {
				return ancErr
			}
			if len(targetAncestors) == 0 {
				return apperr.Invalid("move_to_category_id", "target category does not exist in this course")
			}
			if cCount > 0 {
				if slices.Contains(targetAncestors, categoryID) {
					return apperr.Invalid("move_to_category_id", "cannot move subcategories into a descendant of the deleted category")
				}
				height, hErr := q.GetQuestionCategorySubtreeHeight(ctx, courseID, categoryID)
				if hErr != nil {
					return hErr
				}
				// Moving direct children under target puts their deepest leaf at
				// len(targetAncestors) + height.
				if len(targetAncestors)+int(height) > maxQuestionCategoryDepth {
					return apperr.Invalid("move_to_category_id",
						fmt.Sprintf("moving subcategories here would exceed %d levels", maxQuestionCategoryDepth))
				}
			}
			guardErr := guardPools(ctx, q, courseID, deletedQuizzes, func(bank bankLayout) {
				bank.dissolveCategory(categoryID, targetID)
			})
			if guardErr != nil {
				return guardErr
			}
			if cCount > 0 {
				if repErr := q.ReparentQuestionCategoryChildren(ctx, courseID, categoryID, targetID); repErr != nil {
					return repErr
				}
			}
			if qCount > 0 {
				if reErr := q.ReassignQuestionCategoryQuestions(ctx, courseID, categoryID, targetID); reErr != nil {
					return reErr
				}
			}
		}
		return q.SoftDeleteQuestionCategory(ctx, courseID, categoryID)
	})
	if err != nil {
		return fmt.Errorf("quiz.DeleteQuestionCategory: %w", err)
	}

	s.publish(ctx, QuestionCategoryDeleted{
		CourseID:         courseID,
		CategoryID:       categoryID,
		MoveToCategoryID: moveToCategoryID,
		ActorID:          actorID,
	})
	return nil
}

// MoveQuestions moves a batch of questions belonging to courseID into
// targetCategoryID in one atomic transaction. None moves if that would leave
// the random slots of a live quiz short of questions.
func (s *Service) MoveQuestions(ctx context.Context, actorID, courseID uuid.UUID, questionIDs []uuid.UUID, targetCategoryID uuid.UUID) (MoveQuestionsResult, error) {
	if len(questionIDs) == 0 || len(questionIDs) > maxBulkMoveQuestions {
		return MoveQuestionsResult{}, apperr.Invalid("question_ids",
			fmt.Sprintf("must list between 1 and %d questions", maxBulkMoveQuestions))
	}
	unique := uniqueIDs(questionIDs)
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return MoveQuestionsResult{}, fmt.Errorf("quiz.MoveQuestions: %w", err)
	}
	deletedQuizzes, err := s.deletedQuizzes(ctx, courseID, nil)
	if err != nil {
		return MoveQuestionsResult{}, fmt.Errorf("quiz.MoveQuestions: %w", err)
	}

	var moved int64
	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockQuestionCategoryTree(ctx, courseID); txErr != nil {
			return txErr
		}
		if _, txErr := q.GetQuestionCategory(ctx, courseID, targetCategoryID); txErr != nil {
			if errors.Is(txErr, apperr.ErrNotFound) {
				return apperr.Invalid("target_category_id", "target category does not exist in this course")
			}
			return txErr
		}
		live, txErr := q.LockCourseQuestions(ctx, courseID, unique)
		if txErr != nil {
			return txErr
		}
		found := make(map[uuid.UUID]bool, len(live))
		for _, question := range live {
			found[question.ID] = true
		}
		for _, id := range unique {
			if !found[id] {
				return notInBank(id)
			}
		}
		txErr = guardPools(ctx, q, courseID, deletedQuizzes, func(bank bankLayout) {
			bank.moveQuestions(unique, targetCategoryID)
		})
		if txErr != nil {
			return txErr
		}
		moved, txErr = q.BulkMoveQuestions(ctx, courseID, unique, targetCategoryID)
		return txErr
	})
	if err != nil {
		return MoveQuestionsResult{}, fmt.Errorf("quiz.MoveQuestions: %w", err)
	}

	s.publish(ctx, QuestionsMoved{
		CourseID:         courseID,
		TargetCategoryID: targetCategoryID,
		MovedCount:       moved,
		ActorID:          actorID,
	})
	return MoveQuestionsResult{MovedCount: moved, TargetCategoryID: targetCategoryID}, nil
}
