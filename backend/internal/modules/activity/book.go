package activity

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

func normalizeBookChapter(ch BookChapter) (BookChapter, error) {
	title := strings.TrimSpace(ch.Title)
	switch {
	case !validText(title) || strings.ContainsFunc(title, unicode.IsControl):
		return BookChapter{}, apperr.Invalid("title", "contains invalid characters")
	case title == "":
		return BookChapter{}, apperr.Invalid("title", "is required")
	case utf8.RuneCountInString(title) > maxTitleLen:
		return BookChapter{}, apperr.Invalid("title", "is too long")
	}
	if err := prose("content_html", ch.ContentHTML, maxBodyLen); err != nil {
		return BookChapter{}, err
	}
	ch.Title = title
	ch.ContentHTML = sanitize.HTML(ch.ContentHTML)
	return ch, nil
}

// ListBookChapters returns the chapters of a book activity in display order.
// Callers without activity:manage never receive chapters with Hidden == true.
func (s *Service) ListBookChapters(ctx context.Context, userID, activityID uuid.UUID) ([]BookChapter, error) {
	act, manage, err := s.View(ctx, userID, activityID)
	if err != nil {
		return nil, fmt.Errorf("activity.ListBookChapters: %w", err)
	}
	if act.Kind != KindBook {
		return nil, fmt.Errorf("activity.ListBookChapters: not a book: %w", apperr.ErrNotFound)
	}
	chapters, err := s.store.ListBookChapters(ctx, act.ID)
	if err != nil {
		return nil, fmt.Errorf("activity.ListBookChapters: %w", err)
	}
	return visibleChapters(chapters, manage), nil
}

// CreateBookChapter appends a chapter or sub-chapter to a book activity after
// sanitizing content_html via platform/sanitize.HTML.
func (s *Service) CreateBookChapter(ctx context.Context, actorID, activityID uuid.UUID, input NewBookChapter) (BookChapter, error) {
	act, err := s.manageable(ctx, actorID, activityID)
	if err != nil {
		return BookChapter{}, fmt.Errorf("activity.CreateBookChapter: %w", err)
	}
	if act.Kind != KindBook {
		return BookChapter{}, fmt.Errorf("activity.CreateBookChapter: not a book: %w", apperr.ErrNotFound)
	}

	chapter, err := normalizeBookChapter(BookChapter{
		ActivityID:   act.ID,
		Title:        input.Title,
		ContentHTML:  input.ContentHTML,
		IsSubchapter: input.IsSubchapter,
		Hidden:       input.Hidden,
	})
	if err != nil {
		return BookChapter{}, err
	}
	if chapter.ID, err = uuid.NewV7(); err != nil {
		return BookChapter{}, fmt.Errorf("activity.CreateBookChapter: %w", err)
	}

	var created BookChapter
	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockBook(ctx, act.ID); txErr != nil {
			return txErr
		}
		if _, txErr := q.LockActivity(ctx, act.ID); txErr != nil {
			return txErr
		}
		var txErr error
		created, txErr = q.CreateBookChapter(ctx, chapter)
		return txErr
	})
	if err != nil {
		return BookChapter{}, fmt.Errorf("activity.CreateBookChapter: %w", err)
	}

	s.publish(ctx, ActivityUpdated{s.change(act, actorID)})
	return created, nil
}

// UpdateBookChapter updates fields of one chapter in a book activity,
// sanitizing content_html whenever provided.
func (s *Service) UpdateBookChapter(ctx context.Context, actorID, activityID, chapterID uuid.UUID, changes BookChapterChanges) (BookChapter, error) {
	act, err := s.manageable(ctx, actorID, activityID)
	if err != nil {
		return BookChapter{}, fmt.Errorf("activity.UpdateBookChapter: %w", err)
	}
	if act.Kind != KindBook {
		return BookChapter{}, fmt.Errorf("activity.UpdateBookChapter: not a book: %w", apperr.ErrNotFound)
	}

	var updated BookChapter
	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockBook(ctx, act.ID); txErr != nil {
			return txErr
		}
		if _, txErr := q.LockActivity(ctx, act.ID); txErr != nil {
			return txErr
		}
		ch, txErr := q.LockBookChapter(ctx, act.ID, chapterID)
		if txErr != nil {
			return txErr
		}
		apply(&ch.Title, changes.Title)
		apply(&ch.ContentHTML, changes.ContentHTML)
		apply(&ch.IsSubchapter, changes.IsSubchapter)
		apply(&ch.Hidden, changes.Hidden)
		if ch, txErr = normalizeBookChapter(ch); txErr != nil {
			return txErr
		}
		updated, txErr = q.UpdateBookChapter(ctx, ch)
		return txErr
	})
	if err != nil {
		return BookChapter{}, fmt.Errorf("activity.UpdateBookChapter: %w", err)
	}

	s.publish(ctx, ActivityUpdated{s.change(act, actorID)})
	return updated, nil
}

// DeleteBookChapter deletes one chapter and closes the position gap atomically.
func (s *Service) DeleteBookChapter(ctx context.Context, actorID, activityID, chapterID uuid.UUID) error {
	act, err := s.manageable(ctx, actorID, activityID)
	if err != nil {
		return fmt.Errorf("activity.DeleteBookChapter: %w", err)
	}
	if act.Kind != KindBook {
		return fmt.Errorf("activity.DeleteBookChapter: not a book: %w", apperr.ErrNotFound)
	}

	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockBook(ctx, act.ID); txErr != nil {
			return txErr
		}
		if _, txErr := q.LockActivity(ctx, act.ID); txErr != nil {
			return txErr
		}
		removed, txErr := q.DeleteBookChapter(ctx, act.ID, chapterID)
		if txErr != nil {
			return txErr
		}
		return q.CloseBookChapterGap(ctx, act.ID, removed.Position)
	})
	if err != nil {
		return fmt.Errorf("activity.DeleteBookChapter: %w", err)
	}

	s.publish(ctx, ActivityUpdated{s.change(act, actorID)})
	return nil
}

// ReorderBookChapters puts every chapter of a book activity in the exact order
// given by chapterIDs.
func (s *Service) ReorderBookChapters(ctx context.Context, actorID, activityID uuid.UUID, chapterIDs []uuid.UUID) ([]BookChapter, error) {
	act, err := s.manageable(ctx, actorID, activityID)
	if err != nil {
		return nil, fmt.Errorf("activity.ReorderBookChapters: %w", err)
	}
	if act.Kind != KindBook {
		return nil, fmt.Errorf("activity.ReorderBookChapters: not a book: %w", apperr.ErrNotFound)
	}

	var reordered []BookChapter
	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockBook(ctx, act.ID); txErr != nil {
			return txErr
		}
		if _, txErr := q.LockActivity(ctx, act.ID); txErr != nil {
			return txErr
		}
		current, txErr := q.ListBookChapters(ctx, act.ID)
		if txErr != nil {
			return txErr
		}
		if !isBookChapterPermutation(current, chapterIDs) {
			return apperr.Invalid("chapter_ids", "must list every chapter of the book exactly once")
		}
		if len(chapterIDs) > 0 {
			if txErr = q.ReorderBookChapters(ctx, act.ID, chapterIDs); txErr != nil {
				return txErr
			}
		}
		reordered, txErr = q.ListBookChapters(ctx, act.ID)
		return txErr
	})
	if err != nil {
		return nil, fmt.Errorf("activity.ReorderBookChapters: %w", err)
	}

	s.publish(ctx, ActivityUpdated{s.change(act, actorID)})
	return reordered, nil
}

func isBookChapterPermutation(chapters []BookChapter, ids []uuid.UUID) bool {
	if len(chapters) != len(ids) {
		return false
	}
	remaining := make(map[uuid.UUID]bool, len(chapters))
	for _, ch := range chapters {
		remaining[ch.ID] = true
	}
	for _, id := range ids {
		if !remaining[id] {
			return false
		}
		delete(remaining, id)
	}
	return true
}
