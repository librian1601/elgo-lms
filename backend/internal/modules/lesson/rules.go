package lesson

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// ---- settings ----

func normalizeTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// hundredths reports whether v has at most two decimals, as the database keeps
// them.
func hundredths(v float64) bool {
	scaled := v * 100
	return math.Abs(scaled-math.Round(scaled)) < 1e-6
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func checkSettings(settings Settings) error {
	switch {
	case math.IsNaN(settings.MaxScore) || settings.MaxScore <= 0 || settings.MaxScore > maxMaxScore ||
		!hundredths(settings.MaxScore):
		return apperr.Invalid("max_score", "must be above 0, at most 9999.99, with two decimals")
	case settings.MaxAttempts != nil && (*settings.MaxAttempts < 1 || *settings.MaxAttempts > maxMaxAttempts):
		return apperr.Invalid("max_attempts", fmt.Sprintf("must be between 1 and %d", maxMaxAttempts))
	case !slices.Contains([]string{GradingHighest, GradingLatest, GradingAverage}, settings.GradingMethod):
		return apperr.Invalid("grading_method", "is not a grading method")
	case settings.OpenAt != nil && settings.CloseAt != nil && !settings.CloseAt.After(*settings.OpenAt):
		return apperr.Invalid("close_at", "must be after open_at")
	}
	return nil
}

// checkOpen refuses to work on a lesson outside the window [open_at, close_at).
func checkOpen(settings Settings, now time.Time) error {
	if settings.OpenAt != nil && now.Before(*settings.OpenAt) {
		return apperr.Conflict(CodeNotOpen, "this lesson is not open yet")
	}
	if settings.CloseAt != nil && !now.Before(*settings.CloseAt) {
		return apperr.Conflict(CodeClosed, "this lesson is closed")
	}
	return nil
}

// attemptsLeft is nil when attempts are not limited.
func attemptsLeft(settings Settings, used int) *int {
	if settings.MaxAttempts == nil {
		return nil
	}
	left := max(int(*settings.MaxAttempts)-used, 0)
	return &left
}

// ---- pages ----

// cleanLine trims raw, joins its white space and refuses control characters.
func cleanLine(field, raw string, maxLen int) (string, error) {
	value := strings.Join(strings.Fields(raw), " ")
	switch {
	case !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl):
		return "", apperr.Invalid(field, "contains invalid characters")
	case utf8.RuneCountInString(value) > maxLen:
		return "", apperr.Invalid(field, "is too long")
	}
	return value, nil
}

func cleanHTML(field, raw string, maxLen int) (string, error) {
	switch {
	case !utf8.ValidString(raw):
		return "", apperr.Invalid(field, "contains invalid characters")
	case utf8.RuneCountInString(raw) > maxLen:
		return "", apperr.Invalid(field, "is too long")
	}
	return strings.TrimSpace(sanitize.HTML(raw)), nil
}

// buildPage checks the content of a page and sanitizes it. current is the page
// it replaces, whose branches the input may name by id, or nil. lessonPages are
// the pages a branch may lead to.
func buildPage(input PageInput, current *Page, lessonPages []Page) (Page, error) {
	title, err := cleanLine("title", input.Title, maxPageTitle)
	if err != nil {
		return Page{}, err
	}
	if title == "" {
		return Page{}, apperr.Invalid("title", "is required")
	}
	body, err := cleanHTML("body_html", input.BodyHTML, maxBodyHTML)
	if err != nil {
		return Page{}, err
	}
	switch {
	case input.Kind != PageContent && input.Kind != PageQuestion:
		return Page{}, apperr.Invalid("kind", "is not a page kind")
	case input.Kind == PageContent && input.QuestionType != "":
		return Page{}, apperr.Invalid("question_type", "is only for question pages")
	case input.Kind == PageQuestion &&
		!slices.Contains([]string{QuestionMCQ, QuestionTrueFalse, QuestionShortText}, input.QuestionType):
		return Page{}, apperr.Invalid("question_type", "is not a question type")
	case len(input.Branches) > maxBranches:
		return Page{}, apperr.Invalid("branches", fmt.Sprintf("must be at most %d", maxBranches))
	}
	page := Page{Kind: input.Kind, QuestionType: input.QuestionType, Title: title, BodyHTML: body}
	known := make(map[uuid.UUID]bool)
	if current != nil {
		page.ID, page.ActivityID = current.ID, current.ActivityID
		for _, branch := range current.Branches {
			known[branch.ID] = true
		}
	}
	for i, branchInput := range input.Branches {
		branch, branchErr := buildBranch(page, branchInput, lessonPages)
		if branchErr != nil {
			return Page{}, branchErr
		}
		if branchInput.ID == nil {
			if branch.ID, err = uuid.NewV7(); err != nil {
				return Page{}, fmt.Errorf("lesson.buildPage: %w", err)
			}
		} else {
			// Each branch of the page can be kept once.
			if !known[*branchInput.ID] {
				return Page{}, apperr.Invalid("branches", "has an id that is not a branch of the page")
			}
			delete(known, *branchInput.ID)
			branch.ID = *branchInput.ID
		}
		branch.Position = int32(i) // #nosec G115 -- at most maxBranches
		page.Branches = append(page.Branches, branch)
	}
	if err = checkBranches(page); err != nil {
		return Page{}, err
	}
	return page, nil
}

func buildBranch(page Page, input BranchInput, lessonPages []Page) (Branch, error) {
	branch := Branch{IsCorrect: input.IsCorrect, JumpType: input.JumpType, JumpTarget: input.JumpTarget}
	var err error
	if branch.Label, err = cleanLine("label", input.Label, maxLabel); err != nil {
		return Branch{}, err
	}
	if branch.ResponseHTML, err = cleanHTML("response_html", input.ResponseHTML, maxResponseHTML); err != nil {
		return Branch{}, err
	}
	if input.AnswerText != nil {
		if page.QuestionType != QuestionShortText {
			return Branch{}, apperr.Invalid("answer_text", "is only for short_text questions")
		}
		answer, answerErr := cleanLine("answer_text", *input.AnswerText, maxAnswer)
		if answerErr != nil {
			return Branch{}, answerErr
		}
		if answer == "" {
			return Branch{}, apperr.Invalid("answer_text", "must not be empty; null matches any other answer")
		}
		branch.AnswerText = &answer
	}
	if branch.Label == "" && page.QuestionType != QuestionShortText {
		return Branch{}, apperr.Invalid("label", "is required")
	}

	if input.Score != nil {
		branch.Score = *input.Score
	} else if input.IsCorrect {
		branch.Score = defaultScoreRight
	}
	switch {
	case math.IsNaN(branch.Score) || branch.Score < 0 || branch.Score > maxBranchScore || !hundredths(branch.Score):
		return Branch{}, apperr.Invalid("score", fmt.Sprintf("must be between 0 and %d, with two decimals", maxBranchScore))
	case page.Kind == PageContent && (branch.IsCorrect || branch.Score > 0):
		return Branch{}, apperr.Invalid("branches", "of a content page are neither correct nor worth points")
	}

	switch input.JumpType {
	case JumpNextPage, JumpPreviousPage, JumpThisPage, JumpEndOfLesson:
		if input.JumpTarget != nil {
			return Branch{}, apperr.Invalid("jump_target_page_id", "is only for specific_page")
		}
	case JumpSpecificPage:
		if input.JumpTarget == nil {
			return Branch{}, apperr.Invalid("jump_target_page_id", "is required for specific_page")
		}
		if indexOf(lessonPages, *input.JumpTarget) < 0 {
			return Branch{}, apperr.Invalid("jump_target_page_id", "is not a page of this lesson")
		}
	default:
		return Branch{}, apperr.Invalid("jump_type", "is not a jump type")
	}
	return branch, nil
}

// checkBranches checks the branches of a page as a whole.
func checkBranches(page Page) error {
	correct := 0
	for _, branch := range page.Branches {
		if branch.IsCorrect {
			correct++
		}
	}
	switch page.QuestionType {
	case QuestionMCQ:
		if len(page.Branches) < minChoices || len(page.Branches) > maxChoices {
			return apperr.Invalid("branches", fmt.Sprintf("must be between %d and %d choices", minChoices, maxChoices))
		}
		if correct == 0 {
			return apperr.Invalid("branches", "must have a correct choice")
		}
	case QuestionTrueFalse:
		if len(page.Branches) != 2 || correct != 1 {
			return apperr.Invalid("branches", "must be two choices, exactly one of them correct")
		}
	case QuestionShortText:
		if len(page.Branches) == 0 {
			return apperr.Invalid("branches", "must have an answer")
		}
		seen := make(map[string]bool, len(page.Branches))
		for _, branch := range page.Branches {
			key := ""
			if branch.AnswerText != nil {
				key = foldAnswer(*branch.AnswerText)
			}
			if seen[key] {
				return apperr.Invalid("branches", "must not repeat an answer")
			}
			seen[key] = true
		}
	}
	return nil
}

// checkAnswered keeps what the steps already taken on a page rely on.
func checkAnswered(current, next Page) error {
	if current.Kind != next.Kind || current.QuestionType != next.QuestionType {
		return apperr.Conflict(CodePageHasAnswers,
			"the kind of a page cannot change once participants have been through it")
	}
	return nil
}

func samePages(pages []Page, ids []uuid.UUID) bool {
	if len(pages) != len(ids) {
		return false
	}
	listed := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		listed[id] = true
	}
	return len(listed) == len(ids) &&
		!slices.ContainsFunc(pages, func(page Page) bool { return !listed[page.ID] })
}

// ---- branching ----

func indexOf(pages []Page, id uuid.UUID) int {
	return slices.IndexFunc(pages, func(page Page) bool { return page.ID == id })
}

// foldAnswer makes answers comparable that differ in case or in the white space
// around them only.
func foldAnswer(answer string) string {
	return strings.ToLower(strings.TrimSpace(answer))
}

// choose finds the branch an answer takes. It is nil for a content page without
// branches, and for a typed answer that matches none.
func choose(page Page, answer Answer) (*Branch, *string, error) {
	if page.QuestionType == QuestionShortText {
		if answer.BranchID != nil {
			return nil, nil, apperr.Invalid("branch_id", "is not for short_text questions")
		}
		if answer.AnswerText == nil {
			return nil, nil, apperr.Invalid("answer_text", "is required")
		}
		typed, err := cleanLine("answer_text", *answer.AnswerText, maxAnswer)
		if err != nil {
			return nil, nil, err
		}
		if typed == "" {
			return nil, nil, apperr.Invalid("answer_text", "is required")
		}
		return matchAnswer(page.Branches, typed), &typed, nil
	}
	if answer.AnswerText != nil {
		return nil, nil, apperr.Invalid("answer_text", "is only for short_text questions")
	}
	if answer.BranchID == nil {
		if len(page.Branches) > 0 {
			return nil, nil, apperr.Invalid("branch_id", "is required")
		}
		return nil, nil, nil
	}
	i := slices.IndexFunc(page.Branches, func(branch Branch) bool { return branch.ID == *answer.BranchID })
	if i < 0 {
		return nil, nil, apperr.Invalid("branch_id", "is not a choice of this page")
	}
	return &page.Branches[i], &page.Branches[i].Label, nil
}

// matchAnswer prefers the branch with the answer to the one for any other.
func matchAnswer(branches []Branch, typed string) *Branch {
	var other *Branch
	for i := range branches {
		if branches[i].AnswerText == nil {
			other = &branches[i]
		} else if foldAnswer(*branches[i].AnswerText) == foldAnswer(typed) {
			return &branches[i]
		}
	}
	return other
}

// evaluate turns an answer into a step of the page. An answer that matches no
// branch is wrong and goes on with the next page.
func evaluate(page Page, answer Answer) (Step, *Branch, error) {
	branch, text, err := choose(page, answer)
	if err != nil {
		return Step{}, nil, err
	}
	step := Step{PageID: page.ID, AnswerText: text, PointsPossible: pointsOf(page)}
	if branch != nil {
		id := branch.ID
		step.BranchID, step.PointsAwarded = &id, branch.Score
	}
	if page.Kind == PageQuestion {
		correct := branch != nil && branch.IsCorrect
		step.IsCorrect = &correct
	}
	return step, branch, nil
}

// pointsOf is the most a page can earn.
func pointsOf(page Page) float64 {
	most := 0.0
	for _, branch := range page.Branches {
		most = max(most, branch.Score)
	}
	return most
}

// nextPage follows a branch from the page at index current; nil goes on with the
// next page. It returns nil at the end of the lesson: when the branch leads
// there, or past the last page. A target that is gone counts as the next page,
// and there is nothing before the first one.
func nextPage(pages []Page, current int, branch *Branch) *Page {
	next := current + 1
	if branch != nil {
		switch branch.JumpType {
		case JumpThisPage:
			next = current
		case JumpPreviousPage:
			next = max(current-1, 0)
		case JumpEndOfLesson:
			return nil
		case JumpSpecificPage:
			if branch.JumpTarget != nil {
				if target := indexOf(pages, *branch.JumpTarget); target >= 0 {
					next = target
				}
			}
		}
	}
	if next >= len(pages) {
		return nil
	}
	return &pages[next]
}

// currentPage is the index of the page a participant is on. When that page is
// gone, they go on with the first one they have not been through, or else the
// last one. It is -1 in a lesson without pages.
func currentPage(pages []Page, attempt Attempt, steps []Step) int {
	if attempt.CurrentPageID != nil {
		if i := indexOf(pages, *attempt.CurrentPageID); i >= 0 {
			return i
		}
	}
	i := slices.IndexFunc(pages, func(page Page) bool {
		return !slices.ContainsFunc(steps, func(step Step) bool { return step.PageID == page.ID })
	})
	if i < 0 {
		return len(pages) - 1
	}
	return i
}

// stepLimit is how many steps an attempt can have before it ends.
func stepLimit(pageCount int) int {
	return max(minStepLimit, pageCount*stepsPerPage)
}

// playPage is the only way a page reaches a participant.
func playPage(page Page) PlayPage {
	view := PlayPage{
		ID: page.ID, Kind: page.Kind, QuestionType: page.QuestionType,
		Title: page.Title, BodyHTML: page.BodyHTML, Choices: []PlayChoice{},
	}
	if page.QuestionType != QuestionShortText {
		for _, branch := range page.Branches {
			view.Choices = append(view.Choices, PlayChoice{ID: branch.ID, Label: branch.Label})
		}
	}
	return view
}

// pagesDone counts the different pages of the steps.
func pagesDone(steps []Step) int {
	seen := make(map[uuid.UUID]bool, len(steps))
	for _, step := range steps {
		seen[step.PageID] = true
	}
	return len(seen)
}

// ---- grading ----

// tally adds up the points of an attempt. The last answer to a page counts, and
// only the pages the participant came by do: a branch may skip the others.
func tally(steps []Step) (earned, possible float64) {
	last := make(map[uuid.UUID]Step, len(steps))
	for _, step := range steps {
		last[step.PageID] = step
	}
	for _, step := range last {
		earned += step.PointsAwarded
		possible += step.PointsPossible
	}
	return round2(earned), round2(possible)
}

// scoreAttempt puts the points of a completed attempt on the scale of maxScore.
// A lesson that asks nothing worth points is scored in full for getting to its
// end. One that does gives nothing to who came by none of its questions.
func scoreAttempt(earned, possible, maxScore float64, pages []Page) float64 {
	if possible > 0 {
		return min(max(round2(earned/possible*maxScore), 0), maxScore)
	}
	if slices.ContainsFunc(pages, func(page Page) bool { return pointsOf(page) > 0 }) {
		return 0
	}
	return maxScore
}

// finalScore is the grade of a participant over their completed attempts, in the
// order of their numbers. It is nil without any.
func finalScore(method string, attempts []Attempt) *float64 {
	total, highest, latest, count := 0.0, 0.0, 0.0, 0
	for _, attempt := range attempts {
		if attempt.Status != StatusCompleted {
			continue
		}
		count++
		total += attempt.Score
		highest = max(highest, attempt.Score)
		latest = attempt.Score
	}
	if count == 0 {
		return nil
	}
	score := highest
	switch method {
	case GradingLatest:
		score = latest
	case GradingAverage:
		score = round2(total / float64(count))
	}
	return &score
}

func (p Paging) normalize() (Paging, error) {
	switch {
	case p.Limit < 1 || p.Limit > MaxPageSize:
		return Paging{}, apperr.Invalid("limit", fmt.Sprintf("must be between 1 and %d", MaxPageSize))
	case p.Offset < 0 || p.Offset > 1<<30:
		return Paging{}, apperr.Invalid("offset", "is out of range")
	}
	return p, nil
}
