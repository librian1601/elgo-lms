package quiz

import (
	"bytes"
	"encoding/csv"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func ref[T any](v T) *T { return &v }

func sectionOf(title string, position int32, maxScore, passing *float64, shuffle bool) Section {
	return Section{
		ID: uuid.New(), Title: title, Position: position,
		MaxScore: maxScore, PassingScore: passing, ShuffleQuestions: shuffle,
	}
}

func TestNormalizeSection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		section Section
		field   string
	}{
		{name: "title only", section: Section{Title: "  TWK  "}},
		{name: "scaled with a threshold", section: Section{Title: "TIU", MaxScore: ref(175.0), PassingScore: ref(80.0)}},
		{name: "threshold of the maximum", section: Section{Title: "TIU", MaxScore: ref(80.0), PassingScore: ref(80.0)}},
		{name: "threshold without a maximum", section: Section{Title: "TKP", PassingScore: ref(166.0)}},
		{name: "threshold of zero", section: Section{Title: "TKP", PassingScore: ref(0.0)}},
		{name: "blank title", section: Section{Title: " \t "}, field: "title"},
		{name: "long title", section: Section{Title: strings.Repeat("a", 201)}, field: "title"},
		{name: "line break", section: Section{Title: "TWK\nTIU"}, field: "title"},
		{name: "maximum of zero", section: Section{Title: "TWK", MaxScore: ref(0.0)}, field: "max_score"},
		{name: "maximum too large", section: Section{Title: "TWK", MaxScore: ref(10000.0)}, field: "max_score"},
		{name: "negative threshold", section: Section{Title: "TWK", PassingScore: ref(-1.0)}, field: "passing_score"},
		{name: "three decimals", section: Section{Title: "TWK", PassingScore: ref(1.234)}, field: "passing_score"},
		{name: "threshold out of reach", section: Section{Title: "TWK", MaxScore: ref(10.0), PassingScore: ref(10.5)}, field: "passing_score"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalizeSection(tt.section)
			if invalidField(err) != tt.field {
				t.Fatalf("normalizeSection(%+v) = %v, want a complaint about %q", tt.section, err, tt.field)
			}
			if err == nil && got.Title != strings.TrimSpace(tt.section.Title) {
				t.Errorf("title = %q", got.Title)
			}
		})
	}
}

func TestGroupBySection(t *testing.T) {
	t.Parallel()
	a, b := sectionOf("A", 0, nil, nil, false), sectionOf("B", 1, nil, nil, false)
	id := func() uuid.UUID { return uuid.New() }
	a1, a2, b1, b2, free := id(), id(), id(), id(), id()
	listed := []QuizQuestion{
		{QuestionID: free, Position: 0, PageNumber: 1},
		{QuestionID: b1, Position: 1, PageNumber: 1, SectionID: &b.ID},
		{QuestionID: a1, Position: 2, PageNumber: 1, SectionID: &a.ID},
		{QuestionID: b2, Position: 3, PageNumber: 2, SectionID: &b.ID},
		{QuestionID: a2, Position: 4, PageNumber: 3, SectionID: &a.ID},
	}

	if got := groupBySection(listed, nil); &got[0] != &listed[0] {
		t.Error("a quiz without sub-tests must keep its list as it is")
	}

	grouped := groupBySection(listed, []Section{a, b})
	order, pages := make([]uuid.UUID, len(grouped)), make([]int32, len(grouped))
	for i, entry := range grouped {
		order[i], pages[i] = entry.QuestionID, entry.PageNumber
		if entry.Position != int32(i) { // #nosec G115 -- five entries
			t.Errorf("position of entry %d = %d", i, entry.Position)
		}
	}
	if !slices.Equal(order, []uuid.UUID{a1, a2, b1, b2, free}) {
		t.Errorf("order = %v", order)
	}
	// Pages never go back, and split wherever neighbours were on two pages.
	if !slices.Equal(pages, []int32{1, 2, 3, 4, 5}) {
		t.Errorf("pages = %v", pages)
	}
	if listed[0].QuestionID != free || listed[0].Position != 0 {
		t.Error("the list given was changed")
	}

	again := groupBySection(grouped, []Section{a, b})
	if !slices.EqualFunc(again, grouped, func(x, y QuizQuestion) bool {
		return x.QuestionID == y.QuestionID && x.PageNumber == y.PageNumber && x.Position == y.Position
	}) {
		t.Errorf("grouping twice changed the list: %+v", again)
	}
}

func TestBuildSlotsShufflesWithinSections(t *testing.T) {
	t.Parallel()
	calm, mixed := sectionOf("Calm", 0, nil, nil, false), sectionOf("Mixed", 1, nil, nil, true)
	byID := map[uuid.UUID]Question{}
	add := func(section *uuid.UUID, page int32) QuizQuestion {
		id := uuid.New()
		byID[id] = Question{ID: id, Kind: KindEssay}
		return QuizQuestion{QuestionID: id, Points: 1, PageNumber: page, SectionID: section}
	}
	listed := []QuizQuestion{
		add(&calm.ID, 1), add(&calm.ID, 1), add(&mixed.ID, 1), add(&mixed.ID, 2), add(&mixed.ID, 2), add(nil, 3), add(nil, 3),
	}
	sections := []Section{calm, mixed}
	at := func(slots []Slot) []int {
		places := make([]int, len(slots))
		for i, slot := range slots {
			places[i] = slices.IndexFunc(listed, func(q QuizQuestion) bool { return q.QuestionID == slot.QuestionID })
		}
		return places
	}
	pagesOf := func(slots []Slot) []int32 {
		pages := make([]int32, len(slots))
		for i, slot := range slots {
			pages[i] = slot.PageNumber
		}
		return pages
	}

	for _, tt := range []struct {
		name string
		all  bool
		want []int
	}{
		{name: "only the sub-test that asks for it", want: []int{0, 1, 4, 3, 2, 5, 6}},
		{name: "every sub-test when the quiz shuffles", all: true, want: []int{1, 0, 4, 3, 2, 6, 5}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			slots, err := buildSlots(listed, byID, Settings{ShuffleQuestions: tt.all}, sections, reverse)
			if err != nil || !slices.Equal(at(slots), tt.want) {
				t.Fatalf("order = %v, %v; want %v", at(slots), err, tt.want)
			}
			// The pages keep their sizes, whoever lands on them.
			if got := pagesOf(slots); !slices.Equal(got, []int32{1, 1, 1, 2, 2, 3, 3}) {
				t.Errorf("pages = %v", got)
			}
		})
	}
}

// mixedList is a quiz with three sub-tests, the second of which shuffles, and
// two slots outside of any, on three pages.
func mixedList() (listed []QuizQuestion, byID map[uuid.UUID]Question, sections []Section) {
	sections = []Section{sectionOf("A", 0, nil, nil, false), sectionOf("B", 1, ref(50.0), ref(30.0), true), sectionOf("C", 2, nil, nil, false)}
	byID = map[uuid.UUID]Question{}
	add := func(section *uuid.UUID, page int32, points float64) {
		id := uuid.New()
		byID[id] = Question{ID: id, Kind: KindEssay}
		listed = append(listed, QuizQuestion{QuestionID: id, Points: points, PageNumber: page, SectionID: section})
	}
	for i := range sections {
		for range 20 {
			add(&sections[i].ID, int32(1+i/2), float64(i+1)) // #nosec G115 -- three sub-tests
		}
	}
	add(nil, 3, 2)
	add(nil, 3, 2)
	return listed, byID, sections
}

func TestBuildSlotsMixesSections(t *testing.T) {
	t.Parallel()
	listed, byID, sections := mixedList()
	inOrder := func(from, to int) []int {
		places := make([]int, 0, to-from)
		for i := from; i < to; i++ {
			places = append(places, i)
		}
		return places
	}
	backwards := func(places []int) []int {
		slices.Reverse(places)
		return places
	}
	for _, tt := range []struct {
		name     string
		settings Settings
		sections []Section
		want     []int
	}{
		{
			name: "shuffled across the sub-tests", settings: Settings{MixSections: true, ShuffleQuestions: true}, sections: sections,
			want: backwards(inOrder(0, 62)),
		},
		{
			name: "not shuffled: in the order of the sub-tests, but for the one that shuffles itself", settings: Settings{MixSections: true}, sections: sections,
			want: slices.Concat(inOrder(0, 20), backwards(inOrder(20, 40)), inOrder(40, 62)),
		},
		{
			name: "apart: shuffled within each sub-test", settings: Settings{ShuffleQuestions: true}, sections: sections,
			want: slices.Concat(backwards(inOrder(0, 20)), backwards(inOrder(20, 40)), backwards(inOrder(40, 60)), backwards(inOrder(60, 62))),
		},
		{
			name: "without sub-tests: shuffled within each page", settings: Settings{MixSections: true, ShuffleQuestions: true},
			want: slices.Concat(backwards(inOrder(0, 40)), backwards(inOrder(40, 60)), backwards(inOrder(60, 62))),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			slots, err := buildSlots(listed, byID, tt.settings, tt.sections, reverse)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]int, len(slots))
			for i, slot := range slots {
				got[i] = slices.IndexFunc(listed, func(q QuizQuestion) bool { return q.QuestionID == slot.QuestionID })
				// The sub-test and points go with the question, the page with the place.
				if from := listed[got[i]]; slot.SectionID != from.SectionID || slot.Points != from.Points || slot.PageNumber != listed[i].PageNumber {
					t.Errorf("slot %d = %+v, want the sub-test and points of %+v on page %d", i, slot, from, listed[i].PageNumber)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("order = %v, want %v", got, tt.want)
			}
		})
	}
}

// The real shuffle mixes the sub-tests every time and loses no question, and an
// attempt scores the same whether they are mixed or apart.
func TestMixedSectionsKeepTheirScores(t *testing.T) {
	t.Parallel()
	listed, byID, sections := mixedList()
	awarded := map[uuid.UUID]float64{}
	for i, entry := range listed {
		if i%3 != 0 {
			awarded[entry.QuestionID] = entry.Points
		}
	}
	score := func(slots []Slot) (float64, float64, []SectionScore) {
		snapshot := snapshotSections(sections, slots)
		maxScore := attemptMaxScore(snapshot, slots, 100)
		total, scores := scoreAttempt(Attempt{Sections: snapshot, Slots: slots, MaxScore: maxScore}, awarded)
		return total, maxScore, scores
	}
	apart, err := buildSlots(listed, byID, Settings{ShuffleQuestions: true}, sections, cryptoShuffle)
	if err != nil {
		t.Fatal(err)
	}
	wantTotal, wantMax, wantScores := score(apart)

	for range 50 {
		slots, buildErr := buildSlots(listed, byID, Settings{MixSections: true, ShuffleQuestions: true}, sections, cryptoShuffle)
		if buildErr != nil {
			t.Fatal(buildErr)
		}
		seen, switches := map[uuid.UUID]bool{}, 0
		for i, slot := range slots {
			seen[slot.QuestionID] = true
			if i > 0 && slot.SectionID != slots[i-1].SectionID {
				switches++
			}
		}
		if len(slots) != len(listed) || len(seen) != len(listed) {
			t.Fatalf("%d slots with %d questions, want %d", len(slots), len(seen), len(listed))
		}
		if switches <= len(sections) {
			t.Errorf("%d switches between sub-tests: they are still apart", switches)
		}
		if total, maxScore, scores := score(slots); total != wantTotal || maxScore != wantMax || !reflect.DeepEqual(scores, wantScores) {
			t.Fatalf("mixed = %v of %v, %+v; want %v of %v, %+v", total, maxScore, scores, wantTotal, wantMax, wantScores)
		}
	}
}

func TestScoreSections(t *testing.T) {
	t.Parallel()
	section := func(maxScore, passing *float64) AttemptSection {
		return AttemptSection{ID: uuid.New(), Title: "S", MaxScore: maxScore, PassingScore: passing}
	}
	tests := []struct {
		name      string
		sections  []AttemptSection
		points    [][]float64 // per section, then outside of any
		awarded   [][]float64
		scores    []float64
		limits    []float64
		passed    []any
		total     float64
		allPassed any
	}{
		{
			name: "SKD, all passed", sections: []AttemptSection{section(nil, ref(65.0)), section(nil, ref(80.0)), section(nil, ref(166.0))},
			points: [][]float64{{75, 75}, {100, 75}, {125, 100}}, awarded: [][]float64{{65, 0}, {80, 0}, {100, 66}},
			scores: []float64{65, 80, 166}, limits: []float64{150, 175, 225}, passed: []any{true, true, true},
			total: 311, allPassed: true,
		},
		{
			name: "SKD, high total but one failed", sections: []AttemptSection{section(nil, ref(65.0)), section(nil, ref(80.0)), section(nil, ref(166.0))},
			points: [][]float64{{75, 75}, {100, 75}, {125, 100}}, awarded: [][]float64{{60, 0}, {100, 75}, {125, 100}},
			scores: []float64{60, 175, 225}, limits: []float64{150, 175, 225}, passed: []any{false, true, true},
			total: 460, allPassed: false,
		},
		{
			name: "rescaled and rounded", sections: []AttemptSection{section(ref(100.0), ref(33.33))},
			points: [][]float64{{1, 1, 1}}, awarded: [][]float64{{1, 0, 0}},
			scores: []float64{33.33}, limits: []float64{100}, passed: []any{true}, total: 33.33, allPassed: true,
		},
		{
			name: "no threshold at all", sections: []AttemptSection{section(nil, nil)},
			points: [][]float64{{2}}, awarded: [][]float64{{2}},
			scores: []float64{2}, limits: []float64{2}, passed: []any{nil}, total: 2, allPassed: nil,
		},
		{
			name: "questions outside of any count", sections: []AttemptSection{section(ref(50.0), ref(25.0))},
			points: [][]float64{{10}, {4, 6}}, awarded: [][]float64{{5}, {4, 1.5}},
			scores: []float64{25, 5.5}, limits: []float64{50, 10}, passed: []any{true, nil}, total: 30.5, allPassed: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var slots []Slot
			awarded := map[uuid.UUID]float64{}
			for i, points := range tt.points {
				for j, worth := range points {
					slot := Slot{QuestionID: uuid.New(), Points: worth}
					if i < len(tt.sections) {
						slot.SectionID = &tt.sections[i].ID
					}
					awarded[slot.QuestionID] = tt.awarded[i][j]
					slots = append(slots, slot)
				}
			}
			maxScore := attemptMaxScore(tt.sections, slots, 100)
			total, scores := scoreAttempt(Attempt{Sections: tt.sections, Slots: slots, MaxScore: maxScore}, awarded)
			if len(scores) != len(tt.scores) {
				t.Fatalf("scores = %+v", scores)
			}
			sum := 0.0
			for i, score := range scores {
				if score.Score != tt.scores[i] || score.MaxScore != tt.limits[i] || deref(score.Passed) != tt.passed[i] {
					t.Errorf("section %d = %+v, want %v of %v, passed %v", i, score, tt.scores[i], tt.limits[i], tt.passed[i])
				}
				sum += tt.limits[i]
			}
			if total != tt.total || maxScore != sum || deref(passedAll(scores)) != tt.allPassed {
				t.Errorf("total = %v of %v, passed %v; want %v of %v, %v", total, maxScore, deref(passedAll(scores)), tt.total, sum, tt.allPassed)
			}
		})
	}
}

// Without sub-tests an attempt is scored as it always was: the share of all
// points earned, on the scale of the quiz.
func TestScoreAttemptWithoutSections(t *testing.T) {
	t.Parallel()
	q1, q2 := uuid.New(), uuid.New()
	slots := []Slot{{QuestionID: q1, Points: 1}, {QuestionID: q2, Points: 2}}
	if got := attemptMaxScore(nil, slots, 100); got != 100 {
		t.Errorf("maximum = %v", got)
	}
	total, scores := scoreAttempt(Attempt{Slots: slots, MaxScore: 100}, map[uuid.UUID]float64{q1: 1})
	if total != 33.33 || scores != nil || passedAll(scores) != nil {
		t.Errorf("score = %v, %+v", total, scores)
	}
}

func TestQuizMaxScoreAndSnapshot(t *testing.T) {
	t.Parallel()
	scaled, plain, empty := sectionOf("Scaled", 0, ref(100.0), ref(50.0), false), sectionOf("Plain", 1, nil, nil, false),
		sectionOf("Empty", 2, ref(40.0), ref(40.0), false)
	sections := []Section{scaled, plain, empty}
	listed := []QuizQuestion{
		{QuestionID: uuid.New(), Points: 3, SectionID: &scaled.ID},
		{QuestionID: uuid.New(), Points: 2.5, SectionID: &plain.ID},
		{QuestionID: uuid.New(), Points: 2.5, SectionID: &plain.ID},
		{QuestionID: uuid.New(), Points: 7},
	}
	// 100 + 5 + 40, and 7 outside of any.
	if got := quizMaxScore(sections, listed); got != 152 {
		t.Errorf("quizMaxScore = %v, want 152", got)
	}
	slots := make([]Slot, len(listed))
	for i, entry := range listed {
		slots[i] = Slot{QuestionID: entry.QuestionID, Points: entry.Points, SectionID: entry.SectionID}
	}
	// Nobody can pass, or lose points in, a sub-test without questions.
	snapshot := snapshotSections(sections, slots)
	if len(snapshot) != 2 || snapshot[0].ID != scaled.ID || snapshot[1].ID != plain.ID {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if got := attemptMaxScore(snapshot, slots, 152); got != 112 {
		t.Errorf("attemptMaxScore = %v, want 112", got)
	}
}

func TestWriteAttemptsCSV(t *testing.T) {
	t.Parallel()
	twk := SectionDetail{Section: sectionOf("=TWK", 0, nil, ref(65.0), false), QuestionCount: 30, TotalPoints: 150}
	tiu := SectionDetail{Section: sectionOf("TIU", 1, ref(175.0), nil, false), QuestionCount: 35, TotalPoints: 35}
	unused := SectionDetail{Section: sectionOf("Kosong", 2, ref(10.0), nil, false)}
	started := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	submitted := started.Add(time.Hour)
	attempts := []AttemptSummary{
		{
			Attempt: Attempt{
				Number: 1, Status: StatusGraded, StartedAt: started, SubmittedAt: &submitted, Score: ref(215.5), MaxScore: 325,
				SectionScores: []SectionScore{
					{SectionID: &twk.ID, Title: "TWK lama", Score: 115, MaxScore: 150, PassingScore: ref(65.0), Passed: ref(true)},
					{SectionID: &tiu.ID, Title: "TIU", Score: 100.5, MaxScore: 175},
				},
			},
			User: &Participant{Username: "budi", FullName: "=SUM(A1:A9)", Email: "@budi"},
		},
		{Attempt: Attempt{Number: 1, Status: StatusInProgress, StartedAt: started, MaxScore: 325}},
	}
	var buf bytes.Buffer
	if err := WriteAttemptsCSV(&buf, []SectionDetail{twk, tiu, unused}, attempts); err != nil {
		t.Fatal(err)
	}
	body, found := strings.CutPrefix(buf.String(), utf8BOM)
	if !found {
		t.Error("no byte order mark")
	}
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{
			"Username", "Full name", "Email", "Attempt", "Status", "Started at (UTC)", "Submitted at (UTC)",
			"'=TWK (max 150)", "TIU (max 175)", "Total score", "Max score", "'=TWK result", "Result",
		},
		{
			"budi", "'=SUM(A1:A9)", "'@budi", "1", "graded", "2026-12-01T08:00:00Z", "2026-12-01T09:00:00Z",
			"115", "100.5", "215.5", "325", "Passed", "Passed",
		},
		{"", "", "", "1", "in_progress", "2026-12-01T08:00:00Z", "", "", "", "", "325", "", ""},
	}
	if !slices.EqualFunc(rows, want, slices.Equal[[]string]) {
		t.Errorf("rows =\n%q\nwant\n%q", rows, want)
	}
}

// A sub-test whose maximum changed between two attempts gets a column for each
// scale, and scores outside every sub-test come last.
func TestSectionColumns(t *testing.T) {
	t.Parallel()
	twk := SectionDetail{Section: sectionOf("TWK", 0, ref(100.0), nil, false), QuestionCount: 1}
	attempts := []AttemptSummary{
		{Attempt: Attempt{SectionScores: []SectionScore{{Title: "", MaxScore: 5}, {SectionID: &twk.ID, Title: "Lama", MaxScore: 150}}}},
		{Attempt: Attempt{SectionScores: []SectionScore{{SectionID: &twk.ID, Title: "TWK", MaxScore: 100}}}},
	}
	columns := sectionColumns([]SectionDetail{twk}, attempts)
	want := []sectionColumn{
		{SectionID: twk.ID, Title: "TWK", MaxScore: 150},
		{SectionID: twk.ID, Title: "TWK", MaxScore: 100},
		{Title: "Other questions", MaxScore: 5},
	}
	if !slices.Equal(columns, want) {
		t.Errorf("columns = %+v, want %+v", columns, want)
	}
}
