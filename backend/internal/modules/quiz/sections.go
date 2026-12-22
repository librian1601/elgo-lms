package quiz

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// CreateSection adds a sub-test after the others of a quiz. Like every change
// of the question list, it is refused once the quiz has real attempts, and
// removes the previews.
func (s *Service) CreateSection(ctx context.Context, actorID, quizID uuid.UUID, input NewSection) (SectionDetail, error) {
	section, err := normalizeSection(Section{
		QuizID: quizID, Title: input.Title, MaxScore: input.MaxScore,
		PassingScore: input.PassingScore, ShuffleQuestions: input.ShuffleQuestions,
	})
	if err != nil {
		return SectionDetail{}, err
	}
	if _, err = s.privileged(ctx, actorID, quizID, CapManage); err != nil {
		return SectionDetail{}, fmt.Errorf("quiz.CreateSection: %w", err)
	}
	if section.ID, err = uuid.NewV7(); err != nil {
		return SectionDetail{}, fmt.Errorf("quiz.CreateSection: %w", err)
	}

	var created Section
	err = s.store.InTx(ctx, func(q Querier) error {
		settings, txErr := lockForEdit(ctx, q, quizID)
		if txErr != nil {
			return txErr
		}
		sections, txErr := q.ListSections(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		if len(sections) >= MaxSections {
			return apperr.Invalid("sections", "at most 50 sub-tests")
		}
		section.Position = int32(len(sections)) // #nosec G115 -- at most MaxSections
		if created, txErr = q.CreateSection(ctx, section); txErr != nil {
			return txErr
		}
		if _, _, txErr = syncMaxScore(ctx, q, settings); txErr != nil {
			return txErr
		}
		return q.DeleteQuizPreviewAttempts(ctx, quizID)
	})
	if err != nil {
		return SectionDetail{}, fmt.Errorf("quiz.CreateSection: %w", err)
	}
	return SectionDetail{Section: created}, nil
}

// UpdateSection changes a sub-test, also once the quiz has attempts: those keep
// the sub-tests they started with.
func (s *Service) UpdateSection(ctx context.Context, actorID, quizID, sectionID uuid.UUID, changes SectionChanges) (SectionDetail, error) {
	if _, err := s.privileged(ctx, actorID, quizID, CapManage); err != nil {
		return SectionDetail{}, fmt.Errorf("quiz.UpdateSection: %w", err)
	}
	var details []SectionDetail
	err := s.store.InTx(ctx, func(q Querier) error {
		settings, txErr := q.LockQuizForUpdate(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		sections, txErr := q.ListSections(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		i := indexOfSection(sections, sectionID)
		if i < 0 {
			return fmt.Errorf("quiz: not a sub-test of the quiz: %w", apperr.ErrNotFound)
		}
		section := sections[i]
		apply(&section.Title, changes.Title)
		apply(&section.ShuffleQuestions, changes.ShuffleQuestions)
		if changes.MaxScore.Set {
			section.MaxScore = changes.MaxScore.Value
		}
		if changes.PassingScore.Set {
			section.PassingScore = changes.PassingScore.Value
		}
		if section, txErr = normalizeSection(section); txErr != nil {
			return txErr
		}
		if _, txErr = q.UpdateSection(ctx, section); txErr != nil {
			return txErr
		}
		_, details, txErr = syncMaxScore(ctx, q, settings)
		return txErr
	})
	if err != nil {
		return SectionDetail{}, fmt.Errorf("quiz.UpdateSection: %w", err)
	}
	for _, detail := range details {
		if detail.ID == sectionID {
			return detail, nil
		}
	}
	return SectionDetail{}, fmt.Errorf("quiz.UpdateSection: sub-test is gone: %w", apperr.ErrNotFound)
}

// DeleteSection removes a sub-test. Its slots stay in the quiz, outside of any
// sub-test and after the others; the positions of the other sub-tests close up.
// It is refused once the quiz has real attempts, and removes the previews.
func (s *Service) DeleteSection(ctx context.Context, actorID, quizID, sectionID uuid.UUID) error {
	if _, err := s.privileged(ctx, actorID, quizID, CapManage); err != nil {
		return fmt.Errorf("quiz.DeleteSection: %w", err)
	}
	err := s.store.InTx(ctx, func(q Querier) error {
		settings, txErr := lockForEdit(ctx, q, quizID)
		if txErr != nil {
			return txErr
		}
		if txErr = q.DeleteSection(ctx, quizID, sectionID); txErr != nil {
			return txErr
		}
		left, txErr := q.ListSections(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		_, txErr = arrangeSections(ctx, q, settings, left)
		return txErr
	})
	if err != nil {
		return fmt.Errorf("quiz.DeleteSection: %w", err)
	}
	return nil
}

// ReorderSections puts the sub-tests of a quiz in the order of sectionIDs,
// which must list each of them once. Their slots move along. It is refused once
// the quiz has real attempts, and removes the previews.
func (s *Service) ReorderSections(ctx context.Context, actorID, quizID uuid.UUID, sectionIDs []uuid.UUID) ([]SectionDetail, error) {
	if _, err := s.privileged(ctx, actorID, quizID, CapManage); err != nil {
		return nil, fmt.Errorf("quiz.ReorderSections: %w", err)
	}
	var details []SectionDetail
	err := s.store.InTx(ctx, func(q Querier) error {
		settings, txErr := lockForEdit(ctx, q, quizID)
		if txErr != nil {
			return txErr
		}
		sections, txErr := q.ListSections(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		ordered := make([]Section, 0, len(sections))
		for _, id := range sectionIDs {
			i := indexOfSection(sections, id)
			if i < 0 || indexOfSection(ordered, id) >= 0 {
				return errSectionOrder()
			}
			ordered = append(ordered, sections[i])
		}
		if len(ordered) != len(sections) {
			return errSectionOrder()
		}
		details, txErr = arrangeSections(ctx, q, settings, ordered)
		return txErr
	})
	if err != nil {
		return nil, fmt.Errorf("quiz.ReorderSections: %w", err)
	}
	return details, nil
}

func errSectionOrder() error {
	return apperr.Invalid("section_ids", "must list every sub-test of the quiz exactly once")
}

func indexOfSection(sections []Section, id uuid.UUID) int {
	return slices.IndexFunc(sections, func(section Section) bool { return section.ID == id })
}

// arrangeSections stores the order of the sub-tests of a quiz locked for
// editing, moves the slots along, and removes the previews, which showed the
// old order.
func arrangeSections(ctx context.Context, q Querier, settings Settings, ordered []Section) ([]SectionDetail, error) {
	quizID := settings.ActivityID
	ids := make([]uuid.UUID, len(ordered))
	for i, section := range ordered {
		ids[i] = section.ID
	}
	if err := q.ReorderSections(ctx, quizID, ids); err != nil {
		return nil, err
	}
	listed, err := q.ListQuizQuestions(ctx, quizID)
	if err != nil {
		return nil, err
	}
	if len(ordered) > 0 && len(listed) > 0 {
		if err = q.ReplaceQuizQuestions(ctx, quizID, groupBySection(listed, ordered)); err != nil {
			return nil, err
		}
	}
	_, details, err := syncMaxScore(ctx, q, settings)
	if err != nil {
		return nil, err
	}
	return details, q.DeleteQuizPreviewAttempts(ctx, quizID)
}

// syncMaxScore keeps the maximum score of a locked quiz at what its sub-tests
// and the slots outside of them add up to. A quiz without sub-tests, or with
// nothing to score yet, keeps its own. It returns the settings and the
// sub-tests as they are now.
func syncMaxScore(ctx context.Context, q Querier, settings Settings) (Settings, []SectionDetail, error) {
	sections, err := q.ListSections(ctx, settings.ActivityID)
	if err != nil || len(sections) == 0 {
		return settings, []SectionDetail{}, err
	}
	listed, err := q.ListQuizQuestions(ctx, settings.ActivityID)
	if err != nil {
		return Settings{}, nil, err
	}
	total := quizMaxScore(sections, listed)
	if total > maxPoints {
		return Settings{}, nil, apperr.Invalid("max_score", "the sub-tests must not add up to more than 9999.99")
	}
	if total > 0 && total != settings.MaxScore {
		if settings, err = q.SetQuizMaxScore(ctx, settings.ActivityID, total); err != nil {
			return Settings{}, nil, err
		}
	}
	return settings, sectionDetails(sections, listed), nil
}
