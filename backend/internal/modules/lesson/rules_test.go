package lesson

import (
	"encoding/csv"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func ref[T any](v T) *T { return &v }

func wantField(t *testing.T, err error, field string) {
	t.Helper()
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) || invalid.Fields[field] == "" {
		t.Errorf("error = %v, want one about %q", err, field)
	}
}

// contentPage returns a page with a button for each jump.
func contentPage(jumps ...string) Page {
	page := Page{ID: uuid.New(), Kind: PageContent, Title: "Materi"}
	for _, jump := range jumps {
		page.Branches = append(page.Branches, Branch{ID: uuid.New(), Label: jump, JumpType: jump})
	}
	return page
}

// questionPage returns an mcq page with a right choice worth points, which goes
// on, and a wrong one that asks again.
func questionPage(points float64) Page {
	return Page{ID: uuid.New(), Kind: PageQuestion, QuestionType: QuestionMCQ, Title: "Soal", Branches: []Branch{
		{ID: uuid.New(), Label: "benar", IsCorrect: true, Score: points, JumpType: JumpNextPage},
		{ID: uuid.New(), Label: "salah", JumpType: JumpThisPage},
	}}
}

func TestCheckSettings(t *testing.T) {
	t.Parallel()
	valid := Settings{MaxScore: 100, GradingMethod: GradingHighest}
	now := time.Now()
	tests := map[string]struct {
		change func(*Settings)
		field  string
	}{
		"valid":              {change: func(*Settings) {}},
		"limited attempts":   {change: func(s *Settings) { s.MaxAttempts = ref(int32(3)) }},
		"zero maximum":       {change: func(s *Settings) { s.MaxScore = 0 }, field: "max_score"},
		"too large maximum":  {change: func(s *Settings) { s.MaxScore = 10000 }, field: "max_score"},
		"three decimals":     {change: func(s *Settings) { s.MaxScore = 9.995 }, field: "max_score"},
		"not a number":       {change: func(s *Settings) { s.MaxScore = math.NaN() }, field: "max_score"},
		"no attempts":        {change: func(s *Settings) { s.MaxAttempts = ref(int32(0)) }, field: "max_attempts"},
		"unknown method":     {change: func(s *Settings) { s.GradingMethod = "median" }, field: "grading_method"},
		"closes before open": {change: func(s *Settings) { s.OpenAt, s.CloseAt = &now, ref(now.Add(-time.Hour)) }, field: "close_at"},
		"closes at open":     {change: func(s *Settings) { s.OpenAt, s.CloseAt = &now, &now }, field: "close_at"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			settings := valid
			tt.change(&settings)
			err := checkSettings(settings)
			if tt.field == "" {
				if err != nil {
					t.Errorf("checkSettings = %v", err)
				}
				return
			}
			wantField(t, err, tt.field)
		})
	}
}

func TestCheckOpen(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	window := Settings{OpenAt: ref(now), CloseAt: ref(now.Add(time.Hour))}
	for name, tt := range map[string]struct {
		settings Settings
		at       time.Time
		code     string
	}{
		"no window":    {Settings{}, now, ""},
		"before open":  {window, now.Add(-time.Second), CodeNotOpen},
		"at open":      {window, now, ""},
		"before close": {window, now.Add(time.Hour - time.Second), ""},
		"at close":     {window, now.Add(time.Hour), CodeClosed},
	} {
		err := checkOpen(tt.settings, tt.at)
		var conflict *apperr.ConflictError
		switch {
		case tt.code == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case tt.code != "" && (!errors.As(err, &conflict) || conflict.Code != tt.code):
			t.Errorf("%s: error = %v, want %s", name, err, tt.code)
		}
	}
}

func TestBuildPage(t *testing.T) {
	t.Parallel()
	here := contentPage(JumpNextPage)
	pages := []Page{here}
	choice := func(change func(*BranchInput)) []BranchInput {
		branch := BranchInput{Label: "A", IsCorrect: true, JumpType: JumpNextPage}
		change(&branch)
		return []BranchInput{branch, {Label: "B", JumpType: JumpThisPage}}
	}
	same := func(*BranchInput) {}
	mcq := func(branches []BranchInput) PageInput {
		return PageInput{Kind: PageQuestion, QuestionType: QuestionMCQ, Title: "Soal", Branches: branches}
	}
	typed := func(answers ...*string) PageInput {
		input := PageInput{Kind: PageQuestion, QuestionType: QuestionShortText, Title: "Isian"}
		for _, answer := range answers {
			input.Branches = append(input.Branches, BranchInput{AnswerText: answer, JumpType: JumpNextPage})
		}
		return input
	}
	tests := map[string]struct {
		input PageInput
		field string
	}{
		"content without buttons":    {input: PageInput{Kind: PageContent, Title: "Materi"}},
		"choices":                    {input: mcq(choice(same))},
		"jump to a page":             {input: mcq(choice(func(b *BranchInput) { b.JumpType, b.JumpTarget = JumpSpecificPage, &here.ID }))},
		"typed answers":              {input: typed(ref("Jakarta"), nil)},
		"no title":                   {input: PageInput{Kind: PageContent, Title: " \t"}, field: "title"},
		"long title":                 {input: PageInput{Kind: PageContent, Title: strings.Repeat("x", maxPageTitle+1)}, field: "title"},
		"unknown kind":               {input: PageInput{Kind: "video", Title: "x"}, field: "kind"},
		"content asks":               {input: PageInput{Kind: PageContent, QuestionType: QuestionMCQ, Title: "x"}, field: "question_type"},
		"question without type":      {input: PageInput{Kind: PageQuestion, Title: "x"}, field: "question_type"},
		"content with points":        {input: PageInput{Kind: PageContent, Title: "x", Branches: []BranchInput{{Label: "Lanjut", Score: ref(1.0), JumpType: JumpNextPage}}}, field: "branches"},
		"one choice":                 {input: mcq(choice(same)[:1]), field: "branches"},
		"no correct choice":          {input: mcq(choice(func(b *BranchInput) { b.IsCorrect = false })), field: "branches"},
		"choice without label":       {input: mcq(choice(func(b *BranchInput) { b.Label = " " })), field: "label"},
		"choice with typed answer":   {input: mcq(choice(func(b *BranchInput) { b.AnswerText = ref("x") })), field: "answer_text"},
		"negative points":            {input: mcq(choice(func(b *BranchInput) { b.Score = ref(-1.0) })), field: "score"},
		"unknown jump":               {input: mcq(choice(func(b *BranchInput) { b.JumpType = "random" })), field: "jump_type"},
		"jump without target":        {input: mcq(choice(func(b *BranchInput) { b.JumpType = JumpSpecificPage })), field: "jump_target_page_id"},
		"jump into another lesson":   {input: mcq(choice(func(b *BranchInput) { b.JumpType, b.JumpTarget = JumpSpecificPage, ref(uuid.New()) })), field: "jump_target_page_id"},
		"target of another jump":     {input: mcq(choice(func(b *BranchInput) { b.JumpTarget = &here.ID })), field: "jump_target_page_id"},
		"id of an unknown branch":    {input: mcq(choice(func(b *BranchInput) { b.ID = ref(uuid.New()) })), field: "branches"},
		"typed question, no answers": {input: typed(), field: "branches"},
		"typed answer is blank":      {input: typed(ref("  ")), field: "answer_text"},
		"typed answer repeats":       {input: typed(ref("Jakarta"), ref(" jakarta")), field: "branches"},
		"two other answers":          {input: typed(ref("Jakarta"), nil, nil), field: "branches"},
		"three of true and false": {input: PageInput{Kind: PageQuestion, QuestionType: QuestionTrueFalse, Title: "x",
			Branches: append(choice(same), BranchInput{Label: "C", JumpType: JumpNextPage})}, field: "branches"},
		"true and false both correct": {input: PageInput{Kind: PageQuestion, QuestionType: QuestionTrueFalse, Title: "x",
			Branches: []BranchInput{{Label: "Benar", IsCorrect: true, JumpType: JumpNextPage}, {Label: "Salah", IsCorrect: true, JumpType: JumpNextPage}}}, field: "branches"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page, err := buildPage(tt.input, nil, pages)
			if tt.field != "" {
				wantField(t, err, tt.field)
				return
			}
			if err != nil {
				t.Fatalf("buildPage: %v", err)
			}
			for i, branch := range page.Branches {
				if branch.ID == uuid.Nil || int(branch.Position) != i {
					t.Errorf("branch %d = %+v", i, branch)
				}
			}
		})
	}
}

func TestBuildPageSanitizesAndKeepsBranches(t *testing.T) {
	t.Parallel()
	current := questionPage(1)
	page, err := buildPage(PageInput{
		Kind: PageQuestion, QuestionType: QuestionMCQ, Title: "  Ibu \n kota ",
		BodyHTML: `<p onclick="steal()">Pilih</p><script>alert(1)</script>`,
		Branches: []BranchInput{
			{ID: &current.Branches[1].ID, Label: "Bandung", ResponseHTML: `<img src=x onerror=alert(1)><b>Bukan</b>`, JumpType: JumpThisPage},
			{Label: "Jakarta", IsCorrect: true, JumpType: JumpNextPage},
		},
	}, &current, []Page{current})
	if err != nil {
		t.Fatalf("buildPage: %v", err)
	}
	if page.ID != current.ID || page.Title != "Ibu kota" || page.BodyHTML != "<p>Pilih</p>" {
		t.Errorf("page = %+v", page)
	}
	if page.Branches[0].ID != current.Branches[1].ID || page.Branches[1].ID == current.Branches[0].ID {
		t.Errorf("branch ids = %s, %s", page.Branches[0].ID, page.Branches[1].ID)
	}
	if got := page.Branches[0].ResponseHTML; strings.Contains(got, "onerror") || !strings.Contains(got, "<b>Bukan</b>") {
		t.Errorf("response = %q", got)
	}
	// A correct answer is worth a point unless told otherwise.
	if page.Branches[0].Score != 0 || page.Branches[1].Score != 1 {
		t.Errorf("scores = %v, %v", page.Branches[0].Score, page.Branches[1].Score)
	}
}

func TestCheckAnswered(t *testing.T) {
	t.Parallel()
	current := questionPage(1)
	next := current
	next.Title, next.Branches = "Baru", nil
	if err := checkAnswered(current, next); err != nil {
		t.Errorf("a new text is refused: %v", err)
	}
	next.QuestionType = QuestionShortText
	if err := checkAnswered(current, next); !errors.Is(err, apperr.ErrConflict) {
		t.Errorf("another question type = %v, want a conflict", err)
	}
}

func TestEvaluate(t *testing.T) {
	t.Parallel()
	content, bare := contentPage(JumpNextPage), contentPage()
	question := questionPage(2)
	typed := Page{ID: uuid.New(), Kind: PageQuestion, QuestionType: QuestionShortText, Branches: []Branch{
		{ID: uuid.New(), IsCorrect: true, Score: 3},
		{ID: uuid.New(), AnswerText: ref("DKI Jakarta"), IsCorrect: true, Score: 5},
	}}
	strict := typed
	strict.Branches = typed.Branches[1:]

	tests := map[string]struct {
		page    Page
		answer  Answer
		branch  *uuid.UUID
		correct *bool
		points  float64
		text    string
		field   string
	}{
		"button":                {page: content, answer: Answer{BranchID: &content.Branches[0].ID}, branch: &content.Branches[0].ID, text: JumpNextPage},
		"no button to press":    {page: bare},
		"button not named":      {page: content, field: "branch_id"},
		"right choice":          {page: question, answer: Answer{BranchID: &question.Branches[0].ID}, branch: &question.Branches[0].ID, correct: ref(true), points: 2, text: "benar"},
		"wrong choice":          {page: question, answer: Answer{BranchID: &question.Branches[1].ID}, branch: &question.Branches[1].ID, correct: ref(false), text: "salah"},
		"choice of another":     {page: question, answer: Answer{BranchID: &content.Branches[0].ID}, field: "branch_id"},
		"typed for a choice":    {page: question, answer: Answer{AnswerText: ref("benar")}, field: "answer_text"},
		"typed, other case":     {page: typed, answer: Answer{AnswerText: ref("  dki  JAKARTA ")}, branch: &typed.Branches[1].ID, correct: ref(true), points: 5, text: "dki JAKARTA"},
		"typed, any other":      {page: typed, answer: Answer{AnswerText: ref("Bandung")}, branch: &typed.Branches[0].ID, correct: ref(true), points: 3, text: "Bandung"},
		"typed, none matches":   {page: strict, answer: Answer{AnswerText: ref("Bandung")}, correct: ref(false), text: "Bandung"},
		"typed nothing":         {page: typed, answer: Answer{AnswerText: ref("   ")}, field: "answer_text"},
		"choice, typed wanted":  {page: typed, answer: Answer{BranchID: &typed.Branches[0].ID}, field: "branch_id"},
		"neither, typed wanted": {page: typed, field: "answer_text"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			step, branch, err := evaluate(tt.page, tt.answer)
			if tt.field != "" {
				wantField(t, err, tt.field)
				return
			}
			if err != nil {
				t.Fatalf("evaluate: %v", err)
			}
			if (branch == nil) != (tt.branch == nil) || branch != nil && (branch.ID != *tt.branch || *step.BranchID != *tt.branch) {
				t.Errorf("branch = %+v, want %v", branch, tt.branch)
			}
			if (step.IsCorrect == nil) != (tt.correct == nil) || step.IsCorrect != nil && *step.IsCorrect != *tt.correct {
				t.Errorf("correct = %v", step.IsCorrect)
			}
			if step.PointsAwarded != tt.points || step.PointsPossible != pointsOf(tt.page) || step.PageID != tt.page.ID {
				t.Errorf("step = %+v", step)
			}
			if got := step.AnswerText; tt.text == "" && got != nil || tt.text != "" && (got == nil || *got != tt.text) {
				t.Errorf("text = %v, want %q", got, tt.text)
			}
		})
	}
}

func TestNextPage(t *testing.T) {
	t.Parallel()
	pages := []Page{contentPage(), contentPage(), contentPage()}
	jump := func(jumpType string) *Branch { return &Branch{JumpType: jumpType} }
	tests := map[string]struct {
		current int
		branch  *Branch
		want    int // -1 at the end
	}{
		"no branch":           {0, nil, 1},
		"no branch, last":     {2, nil, -1},
		"next":                {1, jump(JumpNextPage), 2},
		"past the last":       {2, jump(JumpNextPage), -1},
		"again":               {1, jump(JumpThisPage), 1},
		"back":                {2, jump(JumpPreviousPage), 1},
		"before the first":    {0, jump(JumpPreviousPage), 0},
		"end":                 {0, jump(JumpEndOfLesson), -1},
		"specific":            {2, &Branch{JumpType: JumpSpecificPage, JumpTarget: &pages[0].ID}, 0},
		"target deleted":      {0, jump(JumpSpecificPage), 1},
		"target deleted, end": {2, jump(JumpSpecificPage), -1},
		"target unknown":      {0, &Branch{JumpType: JumpSpecificPage, JumpTarget: ref(uuid.New())}, 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := nextPage(pages, tt.current, tt.branch)
			switch {
			case tt.want < 0 && got != nil:
				t.Errorf("next = %s, want the end", got.ID)
			case tt.want >= 0 && (got == nil || got.ID != pages[tt.want].ID):
				t.Errorf("next = %+v, want page %d", got, tt.want)
			}
		})
	}
}

func TestCurrentPage(t *testing.T) {
	t.Parallel()
	pages := []Page{contentPage(), contentPage(), contentPage()}
	all := []Step{{PageID: pages[0].ID}, {PageID: pages[1].ID}, {PageID: pages[2].ID}}
	gone := Attempt{CurrentPageID: ref(uuid.New())}
	for name, tt := range map[string]struct {
		pages   []Page
		attempt Attempt
		steps   []Step
		want    int
	}{
		"on a page":                  {pages, Attempt{CurrentPageID: &pages[1].ID}, nil, 1},
		"page gone, others left":     {pages, gone, all[:1], 1},
		"no page, others left":       {pages, Attempt{}, all[:2], 2},
		"page gone, nothing left":    {pages, gone, all, 2},
		"a lesson without any pages": {nil, gone, nil, -1},
	} {
		if got := currentPage(tt.pages, tt.attempt, tt.steps); got != tt.want {
			t.Errorf("%s: current = %d, want %d", name, got, tt.want)
		}
	}
}

func TestStepLimit(t *testing.T) {
	t.Parallel()
	for pages, want := range map[int]int{0: 50, 1: 50, 5: 50, 6: 60, 200: 2000} {
		if got := stepLimit(pages); got != want {
			t.Errorf("stepLimit(%d) = %d, want %d", pages, got, want)
		}
	}
}

func TestPlayPageHidesTheAnswers(t *testing.T) {
	t.Parallel()
	question := questionPage(1)
	view := playPage(question)
	if len(view.Choices) != 2 || view.Choices[0] != (PlayChoice{ID: question.Branches[0].ID, Label: "benar"}) {
		t.Errorf("choices = %+v", view.Choices)
	}
	typed := Page{Kind: PageQuestion, QuestionType: QuestionShortText, Branches: []Branch{{Label: "kunci", AnswerText: ref("Jakarta")}}}
	if view = playPage(typed); view.Choices == nil || len(view.Choices) != 0 {
		t.Errorf("a typed question lists %+v, which gives its answers away", view.Choices)
	}
}

func TestTallyAndScore(t *testing.T) {
	t.Parallel()
	first, second, content := questionPage(1), questionPage(3), contentPage(JumpNextPage)
	step := func(page Page, earned float64) Step {
		return Step{PageID: page.ID, PointsAwarded: earned, PointsPossible: pointsOf(page)}
	}
	pages := []Page{content, first, second}
	for name, tt := range map[string]struct {
		steps            []Step
		pages            []Page
		earned, possible float64
		score            float64
	}{
		"all right":                      {[]Step{step(content, 0), step(first, 1), step(second, 3)}, pages, 4, 4, 80},
		"one wrong":                      {[]Step{step(first, 0), step(second, 3)}, pages, 3, 4, 60},
		"the last answer counts":         {[]Step{step(first, 0), step(first, 1)}, pages, 1, 1, 80},
		"later answers can lose points":  {[]Step{step(first, 1), step(first, 0)}, pages, 0, 1, 0},
		"pages jumped over do not count": {[]Step{step(first, 1)}, pages, 1, 1, 80},
		"came by no question":            {[]Step{step(content, 0)}, pages, 0, 0, 0},
		"the lesson has no questions":    {[]Step{step(content, 0)}, pages[:1], 0, 0, 80},
		"thirds are rounded":             {[]Step{{PageID: uuid.New(), PointsAwarded: 1, PointsPossible: 3}}, pages, 1, 3, 26.67},
	} {
		earned, possible := tally(tt.steps)
		if earned != tt.earned || possible != tt.possible {
			t.Errorf("%s: tally = %v of %v, want %v of %v", name, earned, possible, tt.earned, tt.possible)
		}
		if got := scoreAttempt(earned, possible, 80, tt.pages); got != tt.score {
			t.Errorf("%s: score = %v, want %v", name, got, tt.score)
		}
	}
}

func TestFinalScore(t *testing.T) {
	t.Parallel()
	done := func(score float64) Attempt { return Attempt{Status: StatusCompleted, Score: score} }
	attempts := []Attempt{done(50), done(90), done(70.01), {Status: StatusInProgress}}
	for method, want := range map[string]float64{GradingHighest: 90, GradingLatest: 70.01, GradingAverage: 70} {
		if got := finalScore(method, attempts); got == nil || *got != want {
			t.Errorf("%s = %v, want %v", method, got, want)
		}
	}
	if got := finalScore(GradingHighest, attempts[3:]); got != nil {
		t.Errorf("without a completed attempt = %v, want none", *got)
	}
	if got := finalScore(GradingHighest, []Attempt{done(0)}); got == nil || *got != 0 {
		t.Errorf("a zero = %v, want 0", got)
	}
}

func TestGradeEverybody(t *testing.T) {
	t.Parallel()
	first, second, third := uuid.New(), uuid.New(), uuid.New()
	early := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	done := func(user uuid.UUID, score float64, at time.Time) Attempt {
		return Attempt{ID: uuid.New(), UserID: user, Status: StatusCompleted, Score: score, CompletedAt: &at}
	}
	attempts := []Attempt{
		done(first, 40, early), done(first, 60, late),
		{ID: uuid.New(), UserID: second, Status: StatusInProgress},
		done(third, 10, early),
	}
	found := access{settings: Settings{MaxScore: 100, GradingMethod: GradingAverage}}
	grades := gradeEverybody(found, attempts, nil)
	if len(grades) != 2 {
		t.Fatalf("grades = %+v, want one for each participant who completed an attempt", grades)
	}
	if got := grades[0]; got.UserID != first || got.Score != 50 || got.AttemptID != attempts[1].ID || !got.GradedAt.Equal(late) {
		t.Errorf("first grade = %+v", got)
	}
	changedAt := late.Add(time.Hour)
	if got := gradeEverybody(found, attempts, &changedAt)[1]; got.UserID != third || !got.GradedAt.Equal(changedAt) {
		t.Errorf("grade after a change = %+v", got)
	}
}

func TestSamePages(t *testing.T) {
	t.Parallel()
	pages := []Page{contentPage(), contentPage()}
	a, b := pages[0].ID, pages[1].ID
	for name, tt := range map[string]struct {
		ids  []uuid.UUID
		want bool
	}{
		"another order": {[]uuid.UUID{b, a}, true},
		"one missing":   {[]uuid.UUID{a}, false},
		"one twice":     {[]uuid.UUID{a, a}, false},
		"a stranger":    {[]uuid.UUID{a, uuid.New()}, false},
	} {
		if got := samePages(pages, tt.ids); got != tt.want {
			t.Errorf("%s = %v, want %v", name, got, tt.want)
		}
	}
}

func TestSafeCell(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]string{
		"":             "",
		"Budi":         "Budi",
		"=SUM(A1)":     "'=SUM(A1)",
		"+62":          "'+62",
		"-1":           "'-1",
		"@import":      "'@import",
		"\tx":          "'\tx",
		"\rx":          "'\rx",
		"a=b":          "a=b",
		"Émile=Durand": "Émile=Durand",
	} {
		if got := SafeCell(value); got != want {
			t.Errorf("SafeCell(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestRenderCSV(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	completed := started.Add(10 * time.Minute)
	content, err := renderCSV(Settings{MaxScore: 100, GradingMethod: GradingHighest}, []AttemptRow{
		{
			Participant: Person{FullName: "=HYPERLINK(\"x\")", Email: "+budi@example.test"}, FinalScore: ref(87.5),
			Attempt: Attempt{Number: 1, Status: StatusCompleted, StepCount: 7, EarnedPoints: 3.5, MaxPoints: 4, Score: 87.5, StartedAt: started, CompletedAt: &completed},
		},
		{Participant: Person{FullName: "Sari"}, Attempt: Attempt{Number: 2, Status: StatusInProgress, StartedAt: started}},
	})
	if err != nil {
		t.Fatalf("renderCSV: %v", err)
	}
	text, found := strings.CutPrefix(string(content), utf8BOM)
	if !found {
		t.Error("the file has no byte order mark")
	}
	records, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if len(records) != 3 || len(records[0]) != 12 {
		t.Fatalf("records = %v", records)
	}
	if got := strings.Join(records[1], "|"); got != `'=HYPERLINK("x")|'+budi@example.test|1|completed|2026-12-27T09:00:00Z|2026-12-27T09:10:00Z|7|3.5|4|87.5|100|87.5` {
		t.Errorf("completed row = %s", got)
	}
	if got := strings.Join(records[2][5:], "|"); got != "|0|0|0||100|" {
		t.Errorf("open row = %s", got)
	}
}

func TestPagingNormalize(t *testing.T) {
	t.Parallel()
	if _, err := (Paging{Limit: 20}).normalize(); err != nil {
		t.Errorf("a valid page: %v", err)
	}
	for _, bad := range []Paging{{Limit: 0}, {Limit: MaxPageSize + 1}, {Limit: 1, Offset: -1}} {
		if _, err := bad.normalize(); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%+v = %v, want a validation error", bad, err)
		}
	}
}
