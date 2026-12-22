package quiz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// closed is an attempt that a transaction ended, to be announced after commit.
type closed struct {
	Attempt Attempt
	Reason  string
}

// taker loads a quiz for a user who takes it: they may read it, hold
// quiz:attempt and are actively enrolled. The capability alone is not enough,
// because the student role can be held system wide.
func (s *Service) taker(ctx context.Context, userID, quizID uuid.UUID) (Quiz, error) {
	found, err := s.readable(ctx, userID, quizID)
	if err != nil {
		return Quiz{}, err
	}
	if err = s.require(ctx, userID, CapAttempt, rbac.ContextActivity, quizID); err != nil {
		return Quiz{}, err
	}
	enrolled, err := s.enrolments.ActivelyEnrolled(ctx, found.Activity.CourseID, userID)
	if err != nil {
		return Quiz{}, err
	}
	if !enrolled {
		return Quiz{}, fmt.Errorf("quiz: not enrolled: %w", apperr.ErrForbidden)
	}
	return found, nil
}

// StartAttempt resumes the user's open attempt, or starts a new one: within the
// quiz's window, below max_attempts (unless unlimited) and with at least one
// question. The order of the questions and of their options, the questions
// drawn for random slots, their pages, points and sub-tests, whether these are
// mixed, and the deadline are fixed now. started reports whether the attempt is
// new.
func (s *Service) StartAttempt(ctx context.Context, userID, quizID uuid.UUID) (view AttemptView, started bool, err error) {
	found, err := s.taker(ctx, userID, quizID)
	if err != nil {
		return AttemptView{}, false, fmt.Errorf("quiz.StartAttempt: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return AttemptView{}, false, fmt.Errorf("quiz.StartAttempt: %w", err)
	}

	now := s.clock()
	// An attempt that ran out before the sweeper came by is closed first, in a
	// transaction of its own, so that it stays closed if no new one can start.
	open, err := s.store.GetOpenAttempt(ctx, quizID, userID)
	switch {
	case err == nil && !isOpen(open, now):
		if err = s.closeAttempt(ctx, open.ID, ReasonTimeExpired, now); err != nil {
			return AttemptView{}, false, fmt.Errorf("quiz.StartAttempt: %w", err)
		}
	case err != nil && !errors.Is(err, apperr.ErrNotFound):
		return AttemptView{}, false, fmt.Errorf("quiz.StartAttempt: %w", err)
	}

	var attempt Attempt
	err = s.store.InTx(ctx, func(q Querier) error {
		started = false
		if txErr := q.LockAttemptSlot(ctx, quizID, userID); txErr != nil {
			return txErr
		}
		settings, txErr := q.LockQuizForShare(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		open, txErr := q.GetOpenAttempt(ctx, quizID, userID)
		switch {
		case txErr == nil && isOpen(open, now) && open.IsPreview:
			return apperr.Conflict(CodePreviewInProgress, "your preview of this quiz is still running, end it first")
		case txErr == nil && isOpen(open, now):
			attempt = open
			return nil
		case txErr == nil:
			return apperr.Conflict(CodeAttemptClosed, "the previous attempt is being closed, try again")
		case !errors.Is(txErr, apperr.ErrNotFound):
			return txErr
		}

		if txErr = checkWindow(settings, now); txErr != nil {
			return txErr
		}
		if settings.MaxAttempts != UnlimitedAttempts {
			used, countErr := q.CountUserAttempts(ctx, quizID, userID)
			if countErr != nil {
				return countErr
			}
			if used >= settings.MaxAttempts {
				return apperr.Conflict(CodeNoAttemptsLeft, "no attempts left")
			}
		}
		last, txErr := q.LastAttemptNumber(ctx, quizID, userID)
		if txErr != nil {
			return txErr
		}
		slots, sections, txErr := s.drawSlots(ctx, q, found.Activity.CourseID, settings)
		if txErr != nil {
			return txErr
		}
		attempt, txErr = q.CreateAttempt(ctx, Attempt{
			ID: id, QuizID: quizID, UserID: userID, Number: last + 1, StartedAt: now,
			DeadlineAt: deadline(now, settings.TimeLimitSeconds, settings.CloseAt),
			Slots:      slots, Sections: sections, MixSections: settings.MixSections,
			MaxScore: attemptMaxScore(sections, slots, settings.MaxScore),
		})
		started = txErr == nil
		return txErr
	})
	if err != nil {
		return AttemptView{}, false, fmt.Errorf("quiz.StartAttempt: %w", err)
	}
	if started {
		s.publishProctorProgress(ctx, attempt)
	}

	view, err = s.view(ctx, found, attempt, false)
	if err != nil {
		return AttemptView{}, false, fmt.Errorf("quiz.StartAttempt: %w", err)
	}
	return view, started, nil
}

// StartPreview resumes the caller's running preview of a quiz, or starts a new
// one, for a holder of quiz:manage. A preview is an attempt that needs no
// enrolment, ignores the quiz's window and its attempt limit, runs with the
// time limit but without the closing time, and is seen by no gradebook,
// completion tracker, attempt list or proctor. A new preview removes the
// caller's finished ones. started reports whether the preview is new.
func (s *Service) StartPreview(ctx context.Context, userID, quizID uuid.UUID) (view AttemptView, started bool, err error) {
	found, err := s.privileged(ctx, userID, quizID, CapManage)
	if err != nil {
		return AttemptView{}, false, fmt.Errorf("quiz.StartPreview: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return AttemptView{}, false, fmt.Errorf("quiz.StartPreview: %w", err)
	}

	now := s.clock()
	open, err := s.store.GetOpenAttempt(ctx, quizID, userID)
	switch {
	case err == nil && !isOpen(open, now):
		if err = s.closeAttempt(ctx, open.ID, ReasonTimeExpired, now); err != nil {
			return AttemptView{}, false, fmt.Errorf("quiz.StartPreview: %w", err)
		}
	case err != nil && !errors.Is(err, apperr.ErrNotFound):
		return AttemptView{}, false, fmt.Errorf("quiz.StartPreview: %w", err)
	}

	var attempt Attempt
	err = s.store.InTx(ctx, func(q Querier) error {
		started = false
		if txErr := q.LockAttemptSlot(ctx, quizID, userID); txErr != nil {
			return txErr
		}
		settings, txErr := q.LockQuizForShare(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		open, txErr := q.GetOpenAttempt(ctx, quizID, userID)
		switch {
		case txErr == nil && isOpen(open, now) && !open.IsPreview:
			return apperr.Conflict(CodeAttemptInProgress, "your own attempt at this quiz is running, finish it first")
		case txErr == nil && isOpen(open, now):
			attempt = open
			return nil
		case txErr == nil:
			return apperr.Conflict(CodeAttemptClosed, "the previous attempt is being closed, try again")
		case !errors.Is(txErr, apperr.ErrNotFound):
			return txErr
		}

		if _, txErr = q.DeleteUserPreviewAttempts(ctx, quizID, userID, true); txErr != nil {
			return txErr
		}
		last, txErr := q.LastAttemptNumber(ctx, quizID, userID)
		if txErr != nil {
			return txErr
		}
		slots, sections, txErr := s.drawSlots(ctx, q, found.Activity.CourseID, settings)
		if txErr != nil {
			return txErr
		}
		attempt, txErr = q.CreateAttempt(ctx, Attempt{
			ID: id, QuizID: quizID, UserID: userID, Number: last + 1, StartedAt: now,
			// The closing time would end a preview of a closed quiz at once.
			DeadlineAt: deadline(now, settings.TimeLimitSeconds, nil),
			Slots:      slots, Sections: sections, MixSections: settings.MixSections,
			MaxScore:  attemptMaxScore(sections, slots, settings.MaxScore),
			IsPreview: true,
		})
		started = txErr == nil
		return txErr
	})
	if err != nil {
		return AttemptView{}, false, fmt.Errorf("quiz.StartPreview: %w", err)
	}

	view, err = s.view(ctx, found, attempt, false)
	if err != nil {
		return AttemptView{}, false, fmt.Errorf("quiz.StartPreview: %w", err)
	}
	return view, started, nil
}

// DiscardPreview removes the caller's previews of a quiz, a running one
// included, for a holder of quiz:manage.
func (s *Service) DiscardPreview(ctx context.Context, userID, quizID uuid.UUID) error {
	if _, err := s.privileged(ctx, userID, quizID, CapManage); err != nil {
		return fmt.Errorf("quiz.DiscardPreview: %w", err)
	}
	err := s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockAttemptSlot(ctx, quizID, userID); txErr != nil {
			return txErr
		}
		_, txErr := q.DeleteUserPreviewAttempts(ctx, quizID, userID, false)
		return txErr
	})
	if err != nil {
		return fmt.Errorf("quiz.DiscardPreview: %w", err)
	}
	return nil
}

// closeAttempt ends an open attempt in a transaction of its own and announces
// it after the commit. For ReasonTimeExpired the attempt must have run out;
// an attempt that is still open, or already closed, is left as it is.
func (s *Service) closeAttempt(ctx context.Context, attemptID uuid.UUID, reason string, now time.Time) error {
	var ended *closed
	err := s.store.InTx(ctx, func(q Querier) error {
		ended = nil
		attempt, txErr := q.LockAttemptForUpdate(ctx, attemptID)
		if txErr != nil {
			return txErr
		}
		if attempt.Status != StatusInProgress || (reason == ReasonTimeExpired && isOpen(attempt, now)) {
			return nil
		}
		if attempt, txErr = s.finalize(ctx, q, attempt, reason, now); txErr != nil {
			return txErr
		}
		ended = &closed{Attempt: attempt, Reason: reason}
		return nil
	})
	if err != nil || ended == nil {
		return err
	}
	s.announce(ctx, *ended, nil)
	return nil
}

// drawSlots fixes the questions of a new attempt from the slots of the quiz:
// the live fixed questions, and for every random slot a live question of its
// pool that no other slot of the attempt has, whatever their sub-tests. The
// questions are kept from being deleted until commit. It also returns the
// sub-tests of these questions.
func (s *Service) drawSlots(ctx context.Context, q Querier, courseID uuid.UUID, settings Settings) ([]Slot, []AttemptSection, error) {
	listed, err := q.ListQuizQuestions(ctx, settings.ActivityID)
	if err != nil {
		return nil, nil, err
	}
	sections, err := q.ListSections(ctx, settings.ActivityID)
	if err != nil {
		return nil, nil, err
	}
	fixed := fixedIDs(listed)
	var picks map[int]uuid.UUID
	if demand := randomDemand(listed); len(demand) > 0 {
		pools, poolErr := loadPools(ctx, q, courseID, sortedKeys(demand), fixed)
		if poolErr != nil {
			return nil, nil, poolErr
		}
		used := make(map[uuid.UUID]bool, len(listed))
		for _, id := range fixed {
			used[id] = true
		}
		if picks, err = drawRandom(listed, pools, used, s.pick); err != nil {
			return nil, nil, err
		}
		listed = slices.Clone(listed)
		for i, id := range picks {
			listed[i].QuestionID = id
		}
	}

	ids := make([]uuid.UUID, len(listed))
	for i, entry := range listed {
		ids[i] = entry.QuestionID
	}
	live, err := q.LockCourseQuestions(ctx, courseID, ids)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[uuid.UUID]Question, len(live))
	for _, question := range live {
		byID[question.ID] = question
	}
	for _, id := range picks {
		if _, ok := byID[id]; !ok {
			return nil, nil, apperr.Conflict(CodeQuestionRemoved, "a question was deleted meanwhile, try again")
		}
	}
	slots, err := buildSlots(listed, byID, settings, sections, s.shuffle)
	if err != nil {
		return nil, nil, err
	}
	if len(slots) == 0 {
		return nil, nil, apperr.Conflict(CodeQuizEmpty, "this quiz has no questions yet")
	}
	return slots, snapshotSections(sections, slots), nil
}

// attemptFor loads an attempt and its quiz for its owner, or for a grader.
// staff reports the latter, or an owner who also grades.
func (s *Service) attemptFor(ctx context.Context, userID, attemptID uuid.UUID) (attempt Attempt, found Quiz, staff bool, err error) {
	if attempt, err = s.store.GetAttempt(ctx, attemptID); err != nil {
		return Attempt{}, Quiz{}, false, err
	}
	if attempt.UserID != userID {
		found, err = s.privileged(ctx, userID, attempt.QuizID, CapGrade)
		return attempt, found, err == nil, err
	}
	if found, err = s.readable(ctx, userID, attempt.QuizID); err != nil {
		return Attempt{}, Quiz{}, false, err
	}
	staff, err = s.isStaff(ctx, userID, attempt.QuizID)
	return attempt, found, staff, err
}

// GetAttempt returns an attempt to its owner or to a grader. Students see the
// answer keys, grades and score only when the quiz shows results.
func (s *Service) GetAttempt(ctx context.Context, userID, attemptID uuid.UUID) (AttemptView, error) {
	attempt, found, staff, err := s.attemptFor(ctx, userID, attemptID)
	if err != nil {
		return AttemptView{}, fmt.Errorf("quiz.GetAttempt: %w", err)
	}
	view, err := s.view(ctx, found, attempt, staff)
	if err != nil {
		return AttemptView{}, fmt.Errorf("quiz.GetAttempt: %w", err)
	}
	return view, nil
}

// withoutResults leaves out of an attempt what its participant may not see
// until the results are visible: the scores and, when the attempt mixes them,
// the sub-tests.
func withoutResults(attempt Attempt) Attempt {
	attempt.Score, attempt.SectionScores = nil, nil
	if attempt.MixSections {
		attempt.Sections = nil
	}
	return attempt
}

// view prepares an attempt for one reader. Without staff rights, and until the
// quiz shows results, the answer keys, grades, score and sub-test scores are
// left out, and so are the sub-tests of an attempt that mixes them.
func (s *Service) view(ctx context.Context, found Quiz, attempt Attempt, staff bool) (AttemptView, error) {
	now := s.clock()
	reveal := staff || resultsVisible(found.Settings.ShowResultsMode, found.Settings.CloseAt, attempt.Status, now)
	view := AttemptView{
		Attempt: attempt, ServerTime: now, ResultsVisible: reveal, ExamMode: found.Settings.ExamMode,
	}
	if isOpen(attempt, now) && attempt.DeadlineAt != nil {
		remaining := max(attempt.DeadlineAt.Sub(now), 0).Milliseconds()
		view.RemainingMS = &remaining
	}
	if !reveal {
		view.Attempt = withoutResults(attempt)
	}

	ids := make([]uuid.UUID, len(attempt.Slots))
	for i, slot := range attempt.Slots {
		ids[i] = slot.QuestionID
	}
	questions, err := s.store.QuestionsByID(ctx, ids)
	if err != nil {
		return AttemptView{}, err
	}
	view.Questions = make([]AttemptQuestion, 0, len(attempt.Slots))
	for _, slot := range attempt.Slots {
		question, ok := questions[slot.QuestionID]
		if !ok {
			continue
		}
		shown := attemptQuestion(question, slot, reveal, staff)
		for _, section := range view.Attempt.Sections {
			if slot.SectionID != nil && *slot.SectionID == section.ID {
				shown.SectionID, shown.SectionTitle = slot.SectionID, section.Title
			}
		}
		view.Questions = append(view.Questions, shown)
	}

	if view.Responses, err = s.store.ListResponses(ctx, attempt.ID); err != nil {
		return AttemptView{}, err
	}
	if !reveal {
		for i := range view.Responses {
			response := &view.Responses[i]
			response.IsCorrect, response.PointsAwarded, response.Feedback = nil, nil, ""
			response.GradedBy, response.GradedAt = nil, nil
		}
	}

	if staff {
		users, lookupErr := s.directory.Participants(ctx, []uuid.UUID{attempt.UserID})
		if lookupErr != nil {
			return AttemptView{}, lookupErr
		}
		if user, ok := users[attempt.UserID]; ok {
			view.User = &user
		}
	}
	return view, nil
}

// SaveResponses stores answers of the owner's open attempt. Saves are
// idempotent: an answer whose seq is not above the stored one changes nothing,
// and the result says what is stored instead.
func (s *Service) SaveResponses(ctx context.Context, userID, attemptID uuid.UUID, inputs []AnswerInput) ([]Saved, error) {
	if len(inputs) == 0 || len(inputs) > maxAnswersPerSave {
		return nil, apperr.Invalid("responses", "send 1 to 100 answers")
	}
	ids := make([]uuid.UUID, len(inputs))
	for i, input := range inputs {
		if input.Seq < 1 {
			return nil, apperr.Invalid("seq", "must be at least 1")
		}
		for _, earlier := range ids[:i] {
			if earlier == input.QuestionID {
				return nil, apperr.Invalid("responses", "answers a question twice")
			}
		}
		ids[i] = input.QuestionID
	}

	saved := make([]Saved, len(inputs))
	var savedAttempt Attempt
	anyApplied := false
	err := s.store.InTx(ctx, func(q Querier) error {
		attempt, txErr := q.LockAttemptForShare(ctx, attemptID)
		if txErr != nil {
			return txErr
		}
		if attempt.UserID != userID {
			return fmt.Errorf("quiz: not the owner of the attempt: %w", apperr.ErrForbidden)
		}
		if !isOpen(attempt, s.clock()) {
			return apperr.Conflict(CodeAttemptClosed, "the attempt is closed")
		}
		savedAttempt = attempt
		questions, txErr := q.QuestionsByID(ctx, ids)
		if txErr != nil {
			return txErr
		}
		for i, input := range inputs {
			question, ok := questions[input.QuestionID]
			if _, inAttempt := slotOf(attempt.Slots, input.QuestionID); !ok || !inAttempt {
				return apperr.Invalid("question_id", "is not a question of this attempt")
			}
			if input.Answer, txErr = normalizeAnswer(question, input.Answer); txErr != nil {
				return txErr
			}
			if saved[i], txErr = q.SaveResponse(ctx, attemptID, input); txErr != nil {
				return txErr
			}
			if saved[i].Applied {
				anyApplied = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("quiz.SaveResponses: %w", err)
	}
	if anyApplied {
		s.publishProctorProgress(ctx, savedAttempt)
	}
	return saved, nil
}

// SubmitAttempt closes the owner's attempt and grades what can be graded
// automatically. Submitting a closed attempt changes nothing. A submission
// after the deadline and its grace is recorded as time_expired.
func (s *Service) SubmitAttempt(ctx context.Context, userID, attemptID uuid.UUID) (AttemptView, error) {
	attempt, found, staff, err := s.attemptFor(ctx, userID, attemptID)
	if err != nil {
		return AttemptView{}, fmt.Errorf("quiz.SubmitAttempt: %w", err)
	}
	if attempt.UserID != userID {
		return AttemptView{}, fmt.Errorf("quiz.SubmitAttempt: not the owner: %w", apperr.ErrForbidden)
	}

	var ended *closed
	err = s.store.InTx(ctx, func(q Querier) error {
		ended = nil
		current, txErr := q.LockAttemptForUpdate(ctx, attemptID)
		if txErr != nil {
			return txErr
		}
		attempt = current
		if current.Status != StatusInProgress {
			return nil
		}
		now := s.clock()
		reason := ReasonStudent
		if !isOpen(current, now) {
			reason = ReasonTimeExpired
		}
		if attempt, txErr = s.finalize(ctx, q, current, reason, now); txErr != nil {
			return txErr
		}
		ended = &closed{Attempt: attempt, Reason: reason}
		return nil
	})
	if err != nil {
		return AttemptView{}, fmt.Errorf("quiz.SubmitAttempt: %w", err)
	}
	if ended != nil {
		s.announce(ctx, *ended, nil)
	}

	view, err := s.view(ctx, found, attempt, staff)
	if err != nil {
		return AttemptView{}, fmt.Errorf("quiz.SubmitAttempt: %w", err)
	}
	return view, nil
}

// finalize closes an open attempt that the caller has locked for update: every
// question gets a response row, the objective ones are graded, and so are
// unanswered essays, with 0. Without answered essays the attempt is graded;
// otherwise it waits in grading for a grader.
func (s *Service) finalize(ctx context.Context, q Querier, attempt Attempt, reason string, now time.Time) (Attempt, error) {
	ids := make([]uuid.UUID, len(attempt.Slots))
	for i, slot := range attempt.Slots {
		ids[i] = slot.QuestionID
	}
	if err := q.AddBlankResponses(ctx, attempt.ID, ids); err != nil {
		return Attempt{}, err
	}
	responses, err := q.ListResponses(ctx, attempt.ID)
	if err != nil {
		return Attempt{}, err
	}
	questions, err := q.QuestionsByID(ctx, ids)
	if err != nil {
		return Attempt{}, err
	}
	answers := make(map[uuid.UUID]Answer, len(responses))
	for _, response := range responses {
		answers[response.QuestionID] = response.Answer
	}

	grades := make([]AutoGrade, 0, len(attempt.Slots))
	awarded, manual := make(map[uuid.UUID]float64, len(attempt.Slots)), false
	for _, slot := range attempt.Slots {
		question, ok := questions[slot.QuestionID]
		if !ok {
			// Removed from the database altogether; nothing can be earned.
			no := false
			grades = append(grades, AutoGrade{QuestionID: slot.QuestionID, Correct: &no})
			continue
		}
		decided := gradeAnswer(question, slot.Points, answers[slot.QuestionID])
		if decided.Manual {
			manual = true
			continue
		}
		grades = append(grades, AutoGrade{QuestionID: slot.QuestionID, Correct: decided.Correct, Points: decided.Points})
		awarded[slot.QuestionID] = decided.Points
	}
	if err = q.AutoGrade(ctx, attempt.ID, now, grades); err != nil {
		return Attempt{}, err
	}

	// A time_expired attempt ended at its deadline, whenever it is closed.
	submittedAt := now
	if reason == ReasonTimeExpired && attempt.DeadlineAt != nil && attempt.DeadlineAt.Before(now) {
		submittedAt = *attempt.DeadlineAt
	}
	attempt.SubmittedAt, attempt.SubmitReason = &submittedAt, reason
	if manual {
		attempt.Status, attempt.Score, attempt.SectionScores, attempt.GradedAt = StatusGrading, nil, nil, nil
	} else {
		score, sections := scoreAttempt(attempt, awarded)
		attempt.Status, attempt.Score, attempt.SectionScores, attempt.GradedAt = StatusGraded, &score, sections, &now
	}
	return q.CloseAttempt(ctx, attempt)
}

// announce tells the world about an attempt that a committed transaction
// closed: the attempt's clients that it ended and, once it is graded, the event
// bus. gradedBy is the grader of a manual grade.
func (s *Service) announce(ctx context.Context, ended closed, gradedBy *uuid.UUID) {
	if ended.Reason != "" {
		reason := map[string]string{
			ReasonStudent: realtime.ReasonSubmitted, ReasonInstructor: realtime.ReasonInstructor,
		}[ended.Reason]
		if reason == "" {
			reason = realtime.ReasonTimeExpired
		}
		if err := s.signals.ForceSubmit(ctx, realtime.AttemptRoom(ended.Attempt.ID), ended.Attempt.ID, reason); err != nil {
			s.logger.WarnContext(ctx, "announce closed attempt",
				slog.String("attempt_id", ended.Attempt.ID.String()), slog.Any("error", err))
		}
		if !ended.Attempt.IsPreview {
			s.publishProctorSubmitted(ctx, ended.Attempt)
		}
	}
	if ended.Attempt.IsPreview {
		// A preview tells only its own tabs: no gradebook, completion tracker
		// or proctor ever hears of it.
		return
	}
	attempt := ended.Attempt
	needSubmitted := ended.Reason != ""
	needGraded := attempt.Status == StatusGraded && attempt.Score != nil && attempt.GradedAt != nil
	if !needSubmitted && !needGraded {
		return
	}
	activity, err := s.activities.Find(ctx, attempt.QuizID)
	if err != nil {
		// A deleted quiz feeds no gradebook or completion tracker.
		s.logger.WarnContext(ctx, "event of a quiz that is gone is not published",
			slog.String("attempt_id", attempt.ID.String()), slog.Any("error", err))
		return
	}
	if needSubmitted {
		submittedAt := s.clock()
		if attempt.SubmittedAt != nil {
			submittedAt = *attempt.SubmittedAt
		}
		s.publish(ctx, QuizSubmitted{
			CourseID:    activity.CourseID,
			ActivityID:  activity.ID,
			AttemptID:   attempt.ID,
			UserID:      attempt.UserID,
			SubmittedAt: submittedAt,
		})
	}
	if !needGraded {
		return
	}
	score, maxScore, gradedAt := *attempt.Score, attempt.MaxScore, *attempt.GradedAt
	settings, settingsErr := s.store.GetQuiz(ctx, attempt.QuizID)
	if settingsErr != nil {
		s.logger.WarnContext(ctx, "load quiz settings for grade aggregation",
			slog.String("quiz_id", attempt.QuizID.String()), slog.Any("error", settingsErr))
	} else {
		gradedAttempts, listErr := s.store.ListGradedUserAttempts(ctx, attempt.QuizID, attempt.UserID)
		if listErr != nil {
			s.logger.WarnContext(ctx, "list graded attempts for aggregation",
				slog.String("quiz_id", attempt.QuizID.String()),
				slog.String("user_id", attempt.UserID.String()), slog.Any("error", listErr))
		} else if agg, ok := aggregateQuizScore(settings.GradingMethod, settings.MaxScore, gradedAttempts); ok {
			score = agg
			maxScore = settings.MaxScore
			for _, g := range gradedAttempts {
				if g.GradedAt.After(gradedAt) {
					gradedAt = g.GradedAt
				}
			}
		}
	}
	s.publish(ctx, QuizGraded{
		CourseID: activity.CourseID, ActivityID: activity.ID, AttemptID: attempt.ID,
		UserID: attempt.UserID, Title: activity.Title, Score: score,
		MaxScore: maxScore, GradedBy: gradedBy, GradedAt: gradedAt, Aggregated: true,
	})
}

// Ticket issues a single-use credential for the live exam WebSocket of an
// attempt: to its owner while it is open, or to a grader.
func (s *Service) Ticket(ctx context.Context, userID, attemptID uuid.UUID) (Ticket, error) {
	attempt, _, _, err := s.attemptFor(ctx, userID, attemptID)
	if err != nil {
		return Ticket{}, fmt.Errorf("quiz.Ticket: %w", err)
	}
	if attempt.UserID == userID && !isOpen(attempt, s.clock()) {
		return Ticket{}, apperr.Conflict(CodeAttemptClosed, "the attempt is closed")
	}
	ticket, err := s.tickets.Issue(ctx, userID)
	if err != nil {
		return Ticket{}, fmt.Errorf("quiz.Ticket: %w", err)
	}
	return Ticket{
		Ticket: ticket, ExpiresAt: s.clock().Add(realtime.TicketTTL), Path: SocketPath(attemptID),
		Subprotocols: []string{realtime.Subprotocol, realtime.TicketSubprotocolPrefix + ticket},
	}, nil
}
