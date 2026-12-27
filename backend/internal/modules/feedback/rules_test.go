package feedback

import (
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func ref[T any](v T) *T { return &v }

func mustQuestion(t *testing.T, input QuestionInput) Question {
	t.Helper()
	question, err := buildQuestion(input, nil)
	if err != nil {
		t.Fatalf("buildQuestion(%+v): %v", input, err)
	}
	question.ID = uuid.New()
	return question
}

func choiceInput(kind string, labels ...string) QuestionInput {
	input := QuestionInput{Kind: kind, Prompt: "Pilih"}
	for _, label := range labels {
		input.Options = append(input.Options, OptionInput{Label: label})
	}
	return input
}

func wantField(t *testing.T, err error, field string) {
	t.Helper()
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) || invalid.Fields[field] == "" {
		t.Errorf("error = %v, want one about %q", err, field)
	}
}

func wantConflict(t *testing.T, err error, code string) {
	t.Helper()
	var conflict *apperr.ConflictError
	if !errors.As(err, &conflict) || conflict.Code != code {
		t.Errorf("error = %v, want conflict %q", err, code)
	}
}

func TestBuildQuestion(t *testing.T) {
	t.Parallel()
	single := mustQuestion(t, choiceInput(QuestionSingleChoice, " Ya ", "Tidak"))
	if len(single.Options) != 2 || single.Options[0].Label != "Ya" || single.Options[0].ID == single.Options[1].ID {
		t.Errorf("options = %+v", single.Options)
	}
	if got := mustQuestion(t, QuestionInput{Kind: QuestionRating, Prompt: "Nilai"}); got.RatingMax != defaultRatingMax {
		t.Errorf("default rating_max = %d", got.RatingMax)
	}
	if got := mustQuestion(t, QuestionInput{Kind: QuestionLabel, Prompt: "Bagian 1", Required: true}); got.Required {
		t.Error("a label can be required")
	}

	repeated := single.Options[0].ID
	tests := []struct {
		name  string
		input QuestionInput
		field string
	}{
		{"unknown kind", QuestionInput{Kind: "matrix", Prompt: "x"}, "kind"},
		{"blank prompt", QuestionInput{Kind: QuestionShortText, Prompt: " \n "}, "prompt"},
		{"long prompt", QuestionInput{Kind: QuestionShortText, Prompt: strings.Repeat("é", maxPrompt+1)}, "prompt"},
		{"control character", QuestionInput{Kind: QuestionShortText, Prompt: "a\x00b"}, "prompt"},
		{"one option", choiceInput(QuestionSingleChoice, "Ya"), "options"},
		{"too many options", choiceInput(QuestionMultiChoice, make([]string, maxOptions+1)...), "options"},
		{"blank option", choiceInput(QuestionMultiChoice, "Ya", " "), "options[1].label"},
		{"options of a text", QuestionInput{Kind: QuestionLongText, Prompt: "x", Options: []OptionInput{{Label: "a"}}}, "options"},
		{"foreign option", QuestionInput{Kind: QuestionSingleChoice, Prompt: "x", Options: []OptionInput{{ID: ref(uuid.New()), Label: "a"}, {Label: "b"}}}, "options[0].id"},
		{"repeated option", QuestionInput{Kind: QuestionSingleChoice, Prompt: "x", Options: []OptionInput{{ID: &repeated, Label: "a"}, {ID: &repeated, Label: "b"}}}, "options[1].id"},
		{"scale of a text", QuestionInput{Kind: QuestionShortText, Prompt: "x", RatingMax: ref(5)}, "rating_max"},
		{"scale of one", QuestionInput{Kind: QuestionRating, Prompt: "x", RatingMax: ref(1)}, "rating_max"},
		{"scale of eleven", QuestionInput{Kind: QuestionRating, Prompt: "x", RatingMax: ref(11)}, "rating_max"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := buildQuestion(tt.input, single.Options)
			wantField(t, err, tt.field)
		})
	}
}

func TestCheckAnswered(t *testing.T) {
	t.Parallel()
	current := mustQuestion(t, choiceInput(QuestionSingleChoice, "Ya", "Tidak"))
	edit := func(change func(*Question)) Question {
		next := current
		next.Options = append([]Option(nil), current.Options...)
		change(&next)
		return next
	}
	for name, next := range map[string]Question{
		"wording and order": edit(func(q *Question) {
			q.Prompt, q.Required = "Setuju?", true
			q.Options[0], q.Options[1] = Option{ID: q.Options[1].ID, Label: "Tidak setuju"}, q.Options[0]
		}),
		"another option": edit(func(q *Question) { q.Options = append(q.Options, Option{ID: uuid.New(), Label: "Ragu"}) }),
	} {
		if err := checkAnswered(current, next); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, next := range map[string]Question{
		"kind":            edit(func(q *Question) { q.Kind = QuestionMultiChoice }),
		"removed option":  edit(func(q *Question) { q.Options = q.Options[:1] }),
		"replaced option": edit(func(q *Question) { q.Options[0].ID = uuid.New() }),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			wantConflict(t, checkAnswered(current, next), CodeQuestionAnswered)
		})
	}
	wantConflict(t, checkAnswered(Question{Kind: QuestionRating, RatingMax: 5}, Question{Kind: QuestionRating, RatingMax: 10}), CodeQuestionAnswered)
}

func TestCheckAnswers(t *testing.T) {
	t.Parallel()
	single := mustQuestion(t, choiceInput(QuestionSingleChoice, "Ya", "Tidak"))
	single.Required = true
	multi := mustQuestion(t, choiceInput(QuestionMultiChoice, "A", "B", "C"))
	rating := mustQuestion(t, QuestionInput{Kind: QuestionRating, Prompt: "Nilai", RatingMax: ref(4)})
	short := mustQuestion(t, QuestionInput{Kind: QuestionShortText, Prompt: "Kata"})
	long := mustQuestion(t, QuestionInput{Kind: QuestionLongText, Prompt: "Cerita"})
	label := mustQuestion(t, QuestionInput{Kind: QuestionLabel, Prompt: "Bagian"})
	questions := []Question{label, single, multi, rating, short, long}
	yes := Answer{QuestionID: single.ID, OptionIDs: []uuid.UUID{single.Options[0].ID}}

	accepted, err := checkAnswers(questions, []Answer{
		{QuestionID: long.ID, Text: ref("  baris satu\r\nbaris dua ")},
		{QuestionID: short.ID, Text: ref("   ")},
		{QuestionID: multi.ID, OptionIDs: []uuid.UUID{multi.Options[2].ID, multi.Options[0].ID}},
		{QuestionID: rating.ID, Rating: ref(4)},
		yes,
	})
	if err != nil {
		t.Fatalf("checkAnswers: %v", err)
	}
	if len(accepted) != 4 || accepted[0].QuestionID != single.ID || accepted[3].QuestionID != long.ID {
		t.Fatalf("accepted = %+v, want the four answers that say something in question order", accepted)
	}
	if got := accepted[1].OptionIDs; got[0] != multi.Options[0].ID || got[1] != multi.Options[2].ID {
		t.Errorf("picked options are not in the order of the question: %v", got)
	}
	if got := *accepted[3].Text; got != "baris satu\nbaris dua" {
		t.Errorf("long text = %q", got)
	}

	tests := []struct {
		name    string
		answers []Answer
		field   string
	}{
		{"required", []Answer{{QuestionID: rating.ID, Rating: ref(1)}}, answerField(single.ID)},
		{"required but empty", []Answer{{QuestionID: single.ID}}, answerField(single.ID)},
		{"repeated", []Answer{yes, yes}, answerField(single.ID)},
		{"unknown question", []Answer{yes, {QuestionID: uuid.Nil, Text: ref("x")}}, answerField(uuid.Nil)},
		{"label", []Answer{yes, {QuestionID: label.ID, Text: ref("x")}}, answerField(label.ID)},
		{"two of a single choice", []Answer{{QuestionID: single.ID, OptionIDs: []uuid.UUID{single.Options[0].ID, single.Options[1].ID}}}, answerField(single.ID)},
		{"option of another question", []Answer{{QuestionID: single.ID, OptionIDs: []uuid.UUID{multi.Options[0].ID}}}, answerField(single.ID)},
		{"repeated option", []Answer{yes, {QuestionID: multi.ID, OptionIDs: []uuid.UUID{multi.Options[0].ID, multi.Options[0].ID}}}, answerField(multi.ID)},
		{"rating too high", []Answer{yes, {QuestionID: rating.ID, Rating: ref(5)}}, answerField(rating.ID)},
		{"rating too low", []Answer{yes, {QuestionID: rating.ID, Rating: ref(0)}}, answerField(rating.ID)},
		{"text for a rating", []Answer{yes, {QuestionID: rating.ID, Text: ref("4")}}, answerField(rating.ID)},
		{"rating for a text", []Answer{yes, {QuestionID: short.ID, Rating: ref(4)}}, answerField(short.ID)},
		{"rating for a choice", []Answer{{QuestionID: single.ID, Rating: ref(4)}}, answerField(single.ID)},
		{"line break in a short text", []Answer{yes, {QuestionID: short.ID, Text: ref("a\nb")}}, answerField(short.ID)},
		{"long short text", []Answer{yes, {QuestionID: short.ID, Text: ref(strings.Repeat("a", maxShortText+1))}}, answerField(short.ID)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, answersErr := checkAnswers(questions, tt.answers)
			wantField(t, answersErr, tt.field)
		})
	}

	// A form where nothing is required still wants one answer.
	_, err = checkAnswers([]Question{short}, []Answer{{QuestionID: short.ID, Text: ref(" ")}})
	wantField(t, err, "answers")
}

func TestWindow(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)
	before, after := now.Add(-time.Minute), now.Add(time.Minute)
	tests := []struct {
		name          string
		open, closing *time.Time
		code          string
	}{
		{"always open", nil, nil, ""},
		{"inside", &before, &after, ""},
		{"opens now", &now, nil, ""},
		{"not yet", &after, nil, CodeNotOpen},
		{"over", nil, &before, CodeClosed},
		{"closes now", nil, &now, CodeClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			settings := Settings{OpenAt: tt.open, CloseAt: tt.closing}
			err := checkOpen(settings, now)
			if isOpen(settings, now) != (tt.code == "") {
				t.Errorf("isOpen = %v", isOpen(settings, now))
			}
			if tt.code == "" {
				if err != nil {
					t.Errorf("checkOpen: %v", err)
				}
				return
			}
			wantConflict(t, err, tt.code)
		})
	}
	if err := validateWindow(&after, &before); err == nil {
		t.Error("a window that closes before it opens was accepted")
	}
}

func TestCanViewSummary(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	past := now.Add(-time.Hour)
	tests := []struct {
		name              string
		settings          Settings
		manage, responded bool
		want              bool
	}{
		{"manager", Settings{}, true, false, true},
		{"not shared", Settings{CloseAt: &past}, false, true, false},
		{"shared, before responding", Settings{ShowSummary: true}, false, false, false},
		{"shared, after responding", Settings{ShowSummary: true}, false, true, true},
		{"shared, closed", Settings{ShowSummary: true, CloseAt: &past}, false, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := canViewSummary(tt.settings, tt.manage, tt.responded, now); got != tt.want {
				t.Errorf("canViewSummary = %v, want %v", got, tt.want)
			}
		})
	}
}

// What is stored for an anonymous response must not lead back to the
// participant: no user, no exact time, and no id that carries the time.
func TestNewSubmissionAnonymity(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	now := time.Date(2026, 12, 26, 15, 4, 5, 678, time.FixedZone("WIB", 7*3600))

	anonymous, err := newSubmission(Settings{Anonymous: true}, userID, now, nil)
	if err != nil {
		t.Fatalf("newSubmission: %v", err)
	}
	if anonymous.UserID != nil {
		t.Errorf("user_id = %v, want none", anonymous.UserID)
	}
	if want := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC); !anonymous.SubmittedAt.Equal(want) {
		t.Errorf("submitted_at = %s, want the day only", anonymous.SubmittedAt)
	}
	if anonymous.ID.Version() != 4 {
		t.Errorf("id has version %d, which is not random", anonymous.ID.Version())
	}
	if id, idErr := newResponseID(true); idErr != nil || id.Version() != 4 {
		t.Errorf("answer id = %v (%v), want a random one", id, idErr)
	}

	named, err := newSubmission(Settings{}, userID, now, nil)
	if err != nil {
		t.Fatalf("newSubmission: %v", err)
	}
	if named.UserID == nil || *named.UserID != userID || !named.SubmittedAt.Equal(now) || named.ID.Version() != 7 {
		t.Errorf("named submission = %+v", named)
	}
}

// Even rows that do name a participant, which the service never writes for an
// anonymous survey, come out of every reading without the identity.
func TestAnonymousReadingsDropIdentity(t *testing.T) {
	t.Parallel()
	person := Person{ID: uuid.New(), FullName: "Siti Rahasia", Email: "siti@rahasia.test", AvatarURL: "/avatar-siti"}
	question := mustQuestion(t, QuestionInput{Kind: QuestionShortText, Prompt: "Saran"})
	sentAt := time.Date(2026, 12, 26, 8, 9, 10, 0, time.UTC)
	rows := []Submission{{
		ID: uuid.New(), UserID: &person.ID, SubmittedAt: sentAt,
		Answers: []Answer{{QuestionID: question.ID, Text: ref("Lebih banyak praktik")}},
	}}
	people := map[uuid.UUID]Person{person.ID: person}
	secrets := []string{person.ID.String(), person.FullName, person.Email, person.AvatarURL, "2026-12-26", "08:09:10"}

	anonymous := Settings{Anonymous: true}
	if ids := respondentIDs(anonymous, rows); len(ids) != 0 {
		t.Errorf("an anonymous survey looks up %v", ids)
	}
	views := present(anonymous, rows, people)
	if views[0].Respondent != nil || views[0].SubmittedAt != nil {
		t.Errorf("view = %+v, want no respondent and no time", views[0])
	}
	content, err := renderCSV(true, []Question{question}, views)
	if err != nil {
		t.Fatalf("renderCSV: %v", err)
	}
	for _, secret := range secrets {
		if strings.Contains(string(content), secret) {
			t.Errorf("the anonymous CSV contains %q:\n%s", secret, content)
		}
	}
	if !strings.Contains(string(content), "Lebih banyak praktik") {
		t.Errorf("the anonymous CSV lost the answer:\n%s", content)
	}

	// The same rows in a named survey do say who sent them.
	views = present(Settings{}, rows, people)
	content, err = renderCSV(false, []Question{question}, views)
	if err != nil {
		t.Fatalf("renderCSV: %v", err)
	}
	for _, shown := range []string{person.FullName, person.Email, "2026-12-26T08:09:10Z"} {
		if !strings.Contains(string(content), shown) {
			t.Errorf("the named CSV lacks %q:\n%s", shown, content)
		}
	}
	if strings.Contains(string(content), person.ID.String()) {
		t.Errorf("the CSV contains the user id:\n%s", content)
	}
}

func TestSafeCell(t *testing.T) {
	t.Parallel()
	for _, prefix := range []string{"=", "+", "-", "@", "\t", "\r"} {
		if got := SafeCell(prefix + "1"); got != "'"+prefix+"1" {
			t.Errorf("SafeCell(%q) = %q", prefix+"1", got)
		}
	}
	for _, plain := range []string{"", "a=1", "5", "é"} {
		if got := SafeCell(plain); got != plain {
			t.Errorf("SafeCell(%q) = %q", plain, got)
		}
	}
}

func TestRenderCSVEscapesEveryCell(t *testing.T) {
	t.Parallel()
	pick := mustQuestion(t, choiceInput(QuestionMultiChoice, "=SUM(A1)", "+62", "biasa"))
	pick.Prompt = "@judul"
	text := mustQuestion(t, QuestionInput{Kind: QuestionLongText, Prompt: "-saran"})
	label := mustQuestion(t, QuestionInput{Kind: QuestionLabel, Prompt: "Bagian 2"})
	rating := mustQuestion(t, QuestionInput{Kind: QuestionRating, Prompt: "Nilai"})

	content, err := renderCSV(false, []Question{pick, label, text, rating}, []SubmissionView{
		{
			Respondent:  &Person{FullName: "=cmd|' /C calc'!A0", Email: "+a@b.test"},
			SubmittedAt: ref(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)),
			Answers: []Answer{
				{QuestionID: pick.ID, OptionIDs: []uuid.UUID{pick.Options[0].ID, pick.Options[2].ID}},
				{QuestionID: text.ID, Text: ref("@baris\nkedua, \"kutip\"")},
				{QuestionID: rating.ID, Rating: ref(3)},
			},
		},
		{},
	})
	if err != nil {
		t.Fatalf("renderCSV: %v", err)
	}
	raw, found := strings.CutPrefix(string(content), utf8BOM)
	if !found {
		t.Error("the CSV has no byte order mark")
	}
	rows, err := csv.NewReader(strings.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	want := [][]string{
		{"Response", "Full name", "Email", "Submitted at (UTC)", "'@judul", "'-saran", "Nilai"},
		{"1", "'=cmd|' /C calc'!A0", "'+a@b.test", "2026-01-02T03:04:05Z", "'=SUM(A1); biasa", "'@baris\nkedua, \"kutip\"", "3"},
		{"2", "", "", "", "", "", ""},
	}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Errorf("rows = %q\nwant %q", rows, want)
	}
}

func TestSummarize(t *testing.T) {
	t.Parallel()
	pick := mustQuestion(t, choiceInput(QuestionSingleChoice, "Ya", "Tidak"))
	rating := mustQuestion(t, QuestionInput{Kind: QuestionRating, Prompt: "Nilai", RatingMax: ref(5)})
	unrated := mustQuestion(t, QuestionInput{Kind: QuestionRating, Prompt: "Belum", RatingMax: ref(3)})
	text := mustQuestion(t, QuestionInput{Kind: QuestionShortText, Prompt: "Kata"})
	label := mustQuestion(t, QuestionInput{Kind: QuestionLabel, Prompt: "Bagian"})

	summary := summarize(Settings{Anonymous: true}, []Question{label, pick, rating, unrated, text}, Tally{
		Responses: 4,
		Answers:   map[uuid.UUID]int{pick.ID: 4, rating.ID: 3},
		Options:   map[uuid.UUID]int{pick.Options[0].ID: 3, pick.Options[1].ID: 1},
		Ratings:   map[uuid.UUID]map[int]int{rating.ID: {5: 2, 2: 1}},
	})
	if !summary.Anonymous || summary.ResponseCount != 4 || len(summary.Questions) != 4 {
		t.Fatalf("summary = %+v", summary)
	}
	if got := summary.Questions[0].Options; got[0].Count != 3 || got[1].Count != 1 || got[1].Label != "Tidak" {
		t.Errorf("options = %+v", got)
	}
	scores := summary.Questions[1]
	if fmt.Sprint(scores.Ratings) != "[0 1 0 0 2]" || scores.AverageRating == nil || *scores.AverageRating != 4 {
		t.Errorf("ratings = %v, average %v", scores.Ratings, scores.AverageRating)
	}
	if got := summary.Questions[2]; got.AverageRating != nil || fmt.Sprint(got.Ratings) != "[0 0 0]" {
		t.Errorf("question without ratings = %+v", got)
	}
	if got := summary.Questions[3].Texts; got == nil || len(got) != 0 {
		t.Errorf("texts = %#v, want an empty list", got)
	}
}

func TestPageNormalize(t *testing.T) {
	t.Parallel()
	if page, err := (Page{}).normalize(); err != nil || page.Limit != DefaultPageSize {
		t.Errorf("default page = %+v, %v", page, err)
	}
	for _, page := range []Page{{Limit: -1}, {Limit: MaxPageSize + 1}, {Limit: 1, Offset: -1}} {
		if _, err := page.normalize(); err == nil {
			t.Errorf("%+v was accepted", page)
		}
	}
}
