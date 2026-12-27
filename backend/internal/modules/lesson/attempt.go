package lesson

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// StartAttempt resumes the attempt the participant has under way, or starts a
// new one, which started reports.
//
// Starts in one lesson wait for each other on its settings, so that a
// participant who sends several at once gets one attempt.
func (s *Service) StartAttempt(ctx context.Context, userID, activityID uuid.UUID) (state PlayState, started bool, err error) {
	if _, err = s.participantOnly(ctx, userID, activityID); err != nil {
		return PlayState{}, false, fmt.Errorf("lesson.StartAttempt: %w", err)
	}
	attemptID, err := uuid.NewV7()
	if err != nil {
		return PlayState{}, false, fmt.Errorf("lesson.StartAttempt: %w", err)
	}
	err = s.store.InTx(ctx, func(tx Tx) error {
		settings, txErr := tx.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		now := s.now().UTC()
		if txErr = checkOpen(settings, now); txErr != nil {
			return txErr
		}
		pages, txErr := tx.ListPages(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if len(pages) == 0 {
			return errNoPages()
		}
		attempts, txErr := tx.ListUserAttempts(ctx, activityID, userID)
		if txErr != nil {
			return txErr
		}
		if open := openAttempt(attempts); open != nil {
			steps, listErr := tx.ListSteps(ctx, open.ID)
			if listErr != nil {
				return listErr
			}
			state, txErr = play(*open, pages, steps)
			return txErr
		}
		if left := attemptsLeft(settings, len(attempts)); left != nil && *left == 0 {
			return apperr.Conflict(CodeAttemptsExhausted, "you have used all attempts of this lesson")
		}
		number := int32(1)
		if len(attempts) > 0 {
			number = attempts[len(attempts)-1].Number + 1
		}
		attempt, txErr := tx.CreateAttempt(ctx, Attempt{
			ID: attemptID, ActivityID: activityID, UserID: userID, Number: number,
			CurrentPageID: &pages[0].ID, StartedAt: now,
		})
		if txErr != nil {
			return txErr
		}
		started = true
		state, txErr = play(attempt, pages, nil)
		return txErr
	})
	if err != nil {
		return PlayState{}, false, fmt.Errorf("lesson.StartAttempt: %w", err)
	}
	return state, started, nil
}

func errNoPages() error {
	return apperr.Conflict(CodeNoPages, "this lesson has no pages yet")
}

// play tells where the participant of an attempt stands.
func play(attempt Attempt, pages []Page, steps []Step) (PlayState, error) {
	state := PlayState{Attempt: attempt, PageCount: len(pages), PagesDone: pagesDone(steps)}
	if attempt.Status == StatusCompleted {
		return state, nil
	}
	current := currentPage(pages, attempt, steps)
	if current < 0 {
		return PlayState{}, errNoPages()
	}
	page := playPage(pages[current])
	state.Page = &page
	return state, nil
}

// PlayAttempt returns the current page of the participant's own attempt.
func (s *Service) PlayAttempt(ctx context.Context, userID, activityID, attemptID uuid.UUID) (PlayState, error) {
	found, err := s.participantOnly(ctx, userID, activityID)
	if err != nil {
		return PlayState{}, fmt.Errorf("lesson.PlayAttempt: %w", err)
	}
	attempt, err := s.store.GetAttempt(ctx, activityID, attemptID)
	if err != nil {
		return PlayState{}, fmt.Errorf("lesson.PlayAttempt: %w", err)
	}
	if attempt.UserID != userID {
		return PlayState{}, fmt.Errorf("lesson.PlayAttempt: %w", apperr.ErrNotFound)
	}
	if attempt.Status == StatusInProgress {
		if err = checkOpen(found.settings, s.now()); err != nil {
			return PlayState{}, err
		}
	}
	pages, err := s.store.ListPages(ctx, activityID)
	if err != nil {
		return PlayState{}, fmt.Errorf("lesson.PlayAttempt: %w", err)
	}
	steps, err := s.store.ListSteps(ctx, attemptID)
	if err != nil {
		return PlayState{}, fmt.Errorf("lesson.PlayAttempt: %w", err)
	}
	return play(attempt, pages, steps)
}

// SubmitStep records what the participant did on the current page, and follows
// the branch it takes. The attempt is completed and graded at the end of the
// lesson, or when it has reached the limit of steps.
func (s *Service) SubmitStep(ctx context.Context, userID, activityID, attemptID uuid.UUID, answer Answer) (StepResult, error) {
	found, err := s.participantOnly(ctx, userID, activityID)
	if err != nil {
		return StepResult{}, fmt.Errorf("lesson.SubmitStep: %w", err)
	}
	stepID, err := uuid.NewV7()
	if err != nil {
		return StepResult{}, fmt.Errorf("lesson.SubmitStep: %w", err)
	}
	var result StepResult
	var grade *LessonGraded
	err = s.store.InTx(ctx, func(tx Tx) error {
		settings, txErr := tx.ShareSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		attempt, txErr := tx.LockAttempt(ctx, activityID, attemptID)
		if txErr != nil {
			return txErr
		}
		if attempt.UserID != userID {
			return apperr.ErrNotFound
		}
		if attempt.Status != StatusInProgress {
			return apperr.Conflict(CodeAttemptCompleted, "this attempt is already completed")
		}
		// Taken under the locks: a change of the lesson that comes after this
		// step has a later time, see UpdateLesson.
		now := s.now().UTC()
		if txErr = checkOpen(settings, now); txErr != nil {
			return txErr
		}
		pages, txErr := tx.ListPages(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		steps, txErr := tx.ListSteps(ctx, attemptID)
		if txErr != nil {
			return txErr
		}
		current := currentPage(pages, attempt, steps)
		if current < 0 {
			return errNoPages()
		}
		if pages[current].ID != answer.PageID || answer.Step != int(attempt.StepCount)+1 {
			return apperr.Conflict(CodePageChanged, "you are on another page of this lesson by now; load it again")
		}

		step, branch, txErr := evaluate(pages[current], answer)
		if txErr != nil {
			return txErr
		}
		step.ID, step.AttemptID, step.Order, step.AnsweredAt = stepID, attemptID, attempt.StepCount+1, now
		if step, txErr = tx.CreateStep(ctx, step); txErr != nil {
			return txErr
		}
		steps = append(steps, step)

		next := nextPage(pages, current, branch)
		result = StepResult{
			IsCorrect: step.IsCorrect, PointsAwarded: step.PointsAwarded, PointsPossible: step.PointsPossible,
			StepLimitReached: next != nil && len(steps) >= stepLimit(len(pages)),
		}
		if branch != nil {
			result.ResponseHTML = branch.ResponseHTML
		}
		attempt.StepCount = step.Order
		attempt.EarnedPoints, attempt.MaxPoints = tally(steps)
		if next == nil || result.StepLimitReached {
			attempt.Status, attempt.CurrentPageID, attempt.CompletedAt = StatusCompleted, nil, &now
			attempt.Score = scoreAttempt(attempt.EarnedPoints, attempt.MaxPoints, settings.MaxScore, pages)
		} else {
			attempt.CurrentPageID = &next.ID
		}
		if attempt, txErr = tx.SaveAttempt(ctx, attempt); txErr != nil {
			return txErr
		}
		if attempt.Status == StatusCompleted {
			attempts, listErr := tx.ListUserAttempts(ctx, activityID, userID)
			if listErr != nil {
				return listErr
			}
			found.settings = settings
			grade = gradeOf(found, attempts, &now)
		}
		result.State, txErr = play(attempt, pages, steps)
		return txErr
	})
	if err != nil {
		return StepResult{}, fmt.Errorf("lesson.SubmitStep: %w", err)
	}
	if grade != nil {
		s.publish(ctx, *grade)
	}
	return result, nil
}

// gradeOf turns the attempts of one participant into their grade, or nil
// without a completed one. It dates from at, or else from the latest attempt.
func gradeOf(found access, attempts []Attempt, at *time.Time) *LessonGraded {
	score := finalScore(found.settings.GradingMethod, attempts)
	if score == nil {
		return nil
	}
	grade := LessonGraded{
		CourseID: found.activity.CourseID, ActivityID: found.activity.ID, Title: found.activity.Title,
		Score: *score, MaxScore: found.settings.MaxScore,
	}
	for _, attempt := range attempts {
		if attempt.Status == StatusCompleted && attempt.CompletedAt != nil {
			grade.AttemptID, grade.UserID, grade.GradedAt = attempt.ID, attempt.UserID, *attempt.CompletedAt
		}
	}
	if at != nil {
		grade.GradedAt = *at
	}
	return &grade
}

// byParticipant cuts attempts that are grouped by participant into those of each.
func byParticipant(attempts []Attempt) [][]Attempt {
	var groups [][]Attempt
	for start := 0; start < len(attempts); {
		end := start + 1
		for end < len(attempts) && attempts[end].UserID == attempts[start].UserID {
			end++
		}
		groups = append(groups, attempts[start:end])
		start = end
	}
	return groups
}

// gradeEverybody is gradeOf for every participant of a lesson. The attempts must
// be grouped by participant.
func gradeEverybody(found access, attempts []Attempt, at *time.Time) []LessonGraded {
	var grades []LessonGraded
	for _, own := range byParticipant(attempts) {
		if grade := gradeOf(found, own, at); grade != nil {
			grades = append(grades, *grade)
		}
	}
	return grades
}

// ---- looking back ----

// GetAttempt returns everything done in an attempt: to managers, and to its
// participant once it is completed if the lesson allows it.
func (s *Service) GetAttempt(ctx context.Context, userID, activityID, attemptID uuid.UUID) (AttemptDetail, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return AttemptDetail{}, fmt.Errorf("lesson.GetAttempt: %w", err)
	}
	attempt, err := s.store.GetAttempt(ctx, activityID, attemptID)
	if err != nil {
		return AttemptDetail{}, fmt.Errorf("lesson.GetAttempt: %w", err)
	}
	if !found.manage {
		switch {
		case attempt.UserID != userID:
			return AttemptDetail{}, fmt.Errorf("lesson.GetAttempt: %w", apperr.ErrNotFound)
		case !found.settings.AllowReview:
			return AttemptDetail{}, apperr.Forbidden(CodeReviewDisabled, "the attempts of this lesson cannot be reviewed")
		case attempt.Status != StatusCompleted:
			return AttemptDetail{}, apperr.Conflict(CodeAttemptInProgress, "this attempt is not completed yet")
		}
	}
	pages, err := s.store.ListPages(ctx, activityID)
	if err != nil {
		return AttemptDetail{}, fmt.Errorf("lesson.GetAttempt: %w", err)
	}
	steps, err := s.store.ListSteps(ctx, attemptID)
	if err != nil {
		return AttemptDetail{}, fmt.Errorf("lesson.GetAttempt: %w", err)
	}
	detail := AttemptDetail{Attempt: attempt}
	detail.Pages, detail.Steps = review(pages, steps)
	if found.manage {
		people, peopleErr := s.participants(ctx, []Attempt{attempt})
		if peopleErr != nil {
			return AttemptDetail{}, fmt.Errorf("lesson.GetAttempt: %w", peopleErr)
		}
		person := personOf(people, attempt.UserID)
		detail.Participant = &person
	}
	return detail, nil
}

// review joins steps with the feedback of their branches, and picks the pages
// they were taken on.
func review(pages []Page, steps []Step) ([]Page, []StepView) {
	taken := make(map[uuid.UUID]bool, len(steps))
	responses := make(map[uuid.UUID]string)
	for _, page := range pages {
		for _, branch := range page.Branches {
			responses[branch.ID] = branch.ResponseHTML
		}
	}
	views := make([]StepView, len(steps))
	for i, step := range steps {
		taken[step.PageID] = true
		views[i] = StepView{Step: step}
		if step.BranchID != nil {
			views[i].ResponseHTML = responses[*step.BranchID]
		}
	}
	return slices.DeleteFunc(slices.Clone(pages), func(page Page) bool { return !taken[page.ID] }), views
}

// ListAttempts returns one page of everybody's attempts. Requires
// activity:manage.
func (s *Service) ListAttempts(ctx context.Context, actorID, activityID uuid.UUID, paging Paging) (AttemptPage, error) {
	paging, err := paging.normalize()
	if err != nil {
		return AttemptPage{}, err
	}
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("lesson.ListAttempts: %w", err)
	}
	stats, err := s.store.AttemptStats(ctx, activityID)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("lesson.ListAttempts: %w", err)
	}
	attempts, err := s.store.ListAttempts(ctx, activityID, paging)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("lesson.ListAttempts: %w", err)
	}
	// The grade of a participant takes all of their attempts, not only those on
	// this page.
	all, err := s.store.ListAttemptsOf(ctx, activityID, userIDs(attempts))
	if err != nil {
		return AttemptPage{}, fmt.Errorf("lesson.ListAttempts: %w", err)
	}
	rows, err := s.rows(ctx, found, attempts, all)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("lesson.ListAttempts: %w", err)
	}
	return AttemptPage{Items: rows, Stats: stats, Paging: paging}, nil
}

// ExportCSV renders every attempt as a CSV file. Requires activity:manage.
func (s *Service) ExportCSV(ctx context.Context, actorID, activityID uuid.UUID) (CSVExport, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("lesson.ExportCSV: %w", err)
	}
	attempts, err := s.store.ListAllAttempts(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("lesson.ExportCSV: %w", err)
	}
	rows, err := s.rows(ctx, found, attempts, attempts)
	if err != nil {
		return CSVExport{}, fmt.Errorf("lesson.ExportCSV: %w", err)
	}
	content, err := renderCSV(found.settings, rows)
	if err != nil {
		return CSVExport{}, fmt.Errorf("lesson.ExportCSV: %w", err)
	}
	slug := storage.SanitizeFilename(found.activity.Title)
	if slug == "" {
		slug = "attempts"
	}
	return CSVExport{Filename: fmt.Sprintf("lesson-%s.csv", slug), Content: content}, nil
}

// rows names the participants of attempts and grades them by all, which must be
// grouped by participant.
func (s *Service) rows(ctx context.Context, found access, attempts, all []Attempt) ([]AttemptRow, error) {
	people, err := s.participants(ctx, attempts)
	if err != nil {
		return nil, err
	}
	finals := make(map[uuid.UUID]*float64)
	for _, own := range byParticipant(all) {
		finals[own[0].UserID] = finalScore(found.settings.GradingMethod, own)
	}
	rows := make([]AttemptRow, len(attempts))
	for i, attempt := range attempts {
		rows[i] = AttemptRow{
			Attempt: attempt, Participant: personOf(people, attempt.UserID), FinalScore: finals[attempt.UserID],
		}
	}
	return rows, nil
}

func userIDs(attempts []Attempt) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(attempts))
	seen := make(map[uuid.UUID]bool, len(attempts))
	for _, attempt := range attempts {
		if !seen[attempt.UserID] {
			seen[attempt.UserID] = true
			ids = append(ids, attempt.UserID)
		}
	}
	return ids
}

func (s *Service) participants(ctx context.Context, attempts []Attempt) (map[uuid.UUID]Person, error) {
	ids := userIDs(attempts)
	if len(ids) == 0 {
		return map[uuid.UUID]Person{}, nil
	}
	return s.directory.People(ctx, ids)
}

// personOf falls back to the id of an account iam no longer lists.
func personOf(people map[uuid.UUID]Person, userID uuid.UUID) Person {
	person := people[userID]
	person.ID = userID
	if person.FullName == "" {
		person.FullName = userID.String()
	}
	return person
}
