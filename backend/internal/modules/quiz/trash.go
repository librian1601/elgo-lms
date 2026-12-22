package quiz

// What the recycle bin (modules/trash) needs of the quiz module: removing the
// question bank of a course it purges, the authors it must not purge, and the
// grades announced again when a quiz comes back.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// PurgeCourseBankInTx removes the question bank of a course, questions before
// their categories, in the transaction that purges the course and before its
// row goes. The cascade from the course would remove both, but in an order of
// PostgreSQL's choosing, and questions.category_id refuses (RESTRICT, checked
// at once) to lose a category before its questions. The slots and responses
// that still name the questions are removed by the course's cascade before the
// deferred foreign keys are checked at commit.
func (r *Repository) PurgeCourseBankInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) error {
	q := sqlcdb.New(tx)
	if err := q.PurgeCourseQuestions(ctx, courseID); err != nil {
		return translate("PurgeCourseBankInTx", err)
	}
	return translate("PurgeCourseBankInTx", q.PurgeCourseQuestionCategories(ctx, courseID))
}

// Authors returns which of userIDs wrote a bank question, deleted ones
// included: those accounts cannot be purged.
func (r *Repository) Authors(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	ids, err := sqlcdb.New(tx).ListQuestionAuthors(ctx, userIDs)
	return ids, translate("Authors", err)
}

// Bus is the part of *eventbus.Bus that Subscribe needs.
type Bus interface {
	Subscribe(name string, handler eventbus.Handler) (unsubscribe func())
}

// Subscribe registers the module on the bus: when a quiz comes back from the
// recycle bin, the grades of its participants are announced again, since the
// gradebook dropped its column when it was deleted. The returned function
// removes the subscription.
func (s *Service) Subscribe(bus Bus) (unsubscribe func()) {
	return bus.Subscribe(activity.EventActivityRestored, s.onActivityRestored)
}

func (s *Service) onActivityRestored(ctx context.Context, event eventbus.Event) error {
	restored, ok := event.(activity.ActivityRestored)
	if !ok {
		return fmt.Errorf("quiz: unexpected payload %T for %s", event, event.EventName())
	}
	if restored.Kind != kindQuiz {
		return nil
	}
	found, err := s.activities.Find(ctx, restored.ActivityID)
	if err != nil {
		return fmt.Errorf("quiz.onActivityRestored: %w", err)
	}
	quiz, err := s.load(ctx, found)
	if err != nil {
		return fmt.Errorf("quiz.onActivityRestored: %w", err)
	}
	// Nobody graded anything anew: the grades are the ones already given.
	s.reaggregateQuizGrades(ctx, quiz, nil)
	return nil
}
