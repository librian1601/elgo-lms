package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

// weightedQuestion builds a weighted_mcq request whose options o1… weigh as given.
func weightedQuestion(prompt string, points float64, lock bool, weights ...float64) generated.CreateQuestionRequest {
	options := make([]generated.QuestionOption, len(weights))
	for i, w := range weights {
		options[i] = generated.QuestionOption{Id: fmt.Sprintf("o%d", i+1), Text: fmt.Sprintf("Pilihan %d", i+1), Weight: refOf(w)}
	}
	return generated.CreateQuestionRequest{
		Kind: generated.QuestionKindWeightedMcq, Prompt: prompt, DefaultPoints: refOf(points),
		Payload: generated.QuestionPayload{
			Options: &options, LockOptionOrder: refOf(lock), Explanation: refOf("<p>Pembahasan rahasia</p>"),
		},
	}
}

func optionIDs(options *[]generated.AttemptOption) []string {
	if options == nil {
		return nil
	}
	ids := make([]string, len(*options))
	for i, option := range *options {
		ids[i] = option.Id
	}
	return ids
}

// TestIntegrationWeightedMCQ covers the weighted multiple choice kind end to
// end: validation, proportional grading, weights and explanations hidden
// during the attempt, revealed with the results and to staff, and the option
// order lock against shuffle_options.
func TestIntegrationWeightedMCQ(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	questionsPath := coursePath(c.course.Id, "questions")

	// Validation: weights belong to weighted_mcq only, and the kind takes no
	// field of another kind.
	for name, body := range map[string]map[string]any{
		"weight on mcq": {"kind": "mcq", "prompt": "P", "payload": map[string]any{
			"options":           []map[string]any{{"id": "a", "text": "A", "weight": 1}, {"id": "b", "text": "B"}},
			"correct_option_id": "a",
		}},
		"missing weight": {"kind": "weighted_mcq", "prompt": "P", "payload": map[string]any{
			"options": []map[string]any{{"id": "a", "text": "A", "weight": 1}, {"id": "b", "text": "B"}},
		}},
		"negative weight": {"kind": "weighted_mcq", "prompt": "P", "payload": map[string]any{
			"options": []map[string]any{{"id": "a", "text": "A", "weight": -1}, {"id": "b", "text": "B", "weight": 2}},
		}},
		"all zero": {"kind": "weighted_mcq", "prompt": "P", "payload": map[string]any{
			"options": []map[string]any{{"id": "a", "text": "A", "weight": 0}, {"id": "b", "text": "B", "weight": 0}},
		}},
		"correct_option_id": {"kind": "weighted_mcq", "prompt": "P", "payload": map[string]any{
			"options":           []map[string]any{{"id": "a", "text": "A", "weight": 1}, {"id": "b", "text": "B", "weight": 2}},
			"correct_option_id": "a",
		}},
		"lock on mcq": {"kind": "mcq", "prompt": "P", "payload": map[string]any{
			"options":           []map[string]any{{"id": "a", "text": "A"}, {"id": "b", "text": "B"}},
			"correct_option_id": "a", "lock_option_order": true,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			it.expect(t, http.StatusBadRequest, call{method: http.MethodPost, path: questionsPath, token: c.teacher.token, body: body})
		})
	}

	// Five copies of a TKP question, weights 5…1, worth 5 points each; and one
	// locked question with eight options to check the order lock.
	tkp := make([]generated.Question, 5)
	for i := range tkp {
		tkp[i] = it.newQuestion(t, c.teacher.token, c.course.Id, weightedQuestion(fmt.Sprintf("Sikap %d?", i+1), 5, false, 5, 4, 3, 2, 1))
	}
	stored := tkp[0]
	if stored.Kind != generated.QuestionKindWeightedMcq || stored.Payload.LockOptionOrder == nil || *stored.Payload.LockOptionOrder ||
		stored.Payload.Options == nil || (*stored.Payload.Options)[0].Weight == nil || *(*stored.Payload.Options)[0].Weight != 5 {
		t.Fatalf("stored question = %+v", stored)
	}
	locked := it.newQuestion(t, c.teacher.token, c.course.Id, weightedQuestion("Urutan tetap?", 8, true, 1, 2, 3, 4, 5, 6, 7, 8))
	authored := []string{"o1", "o2", "o3", "o4", "o5", "o6", "o7", "o8"}

	// The bank filter finds the kind.
	listed := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: questionsPath + "?kind=weighted_mcq", token: c.teacher.token,
	}))
	if listed.Total != 6 {
		t.Errorf("kind=weighted_mcq total = %d, want 6", listed.Total)
	}

	quiz := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title: "TKP", ShuffleOptions: refOf(true), ShowResultsMode: refOf(generated.ShowResultsImmediately),
	})
	entries := []entry{{id: locked.Id}}
	for _, q := range tkp {
		entries = append(entries, entry{id: q.Id})
	}
	it.setQuestions(t, c.teacher.token, quiz.Id, http.StatusOK, entries...)

	started := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, quiz.Id, http.StatusCreated))
	_, raw := it.getAttempt(t, c.student.token, started.Id)
	assertHidden(t, raw)
	for _, leak := range []string{`"weight"`, "Pembahasan rahasia", "explanation", "lock_option_order"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("%q reaches the student during the attempt: %s", leak, raw)
		}
	}
	for _, question := range started.Questions {
		if question.QuestionId == locked.Id && !slices.Equal(optionIDs(question.Options), authored) {
			t.Errorf("locked options = %v, want the authored order", optionIDs(question.Options))
		}
		if question.AnswerKey != nil {
			t.Errorf("answer key during the attempt: %+v", question.AnswerKey)
		}
	}

	// Staff see the weights while the attempt runs.
	staffView, _ := it.getAttempt(t, c.teacher.token, started.Id)
	for _, question := range staffView.Questions {
		if question.AnswerKey == nil || question.AnswerKey.Options == nil || (*question.AnswerKey.Options)[0].Weight == nil {
			t.Errorf("staff key of %s = %+v", question.QuestionId, question.AnswerKey)
		}
	}

	// Choose o1…o5 on the five TKP questions: 5, 4, 3, 2 and 1 points. The
	// locked question is left unanswered.
	answers := make([]generated.AnswerInput, len(tkp))
	for i, q := range tkp {
		answers[i] = answerTo(q.Id, 1, generated.AnswerPayload{OptionId: refOf(fmt.Sprintf("o%d", i+1))})
	}
	it.save(t, c.student.token, started.Id, http.StatusOK, answers...)
	// An option that is not one of the question's is refused.
	it.save(t, c.student.token, started.Id, http.StatusBadRequest,
		answerTo(tkp[0].Id, 2, generated.AnswerPayload{OptionId: refOf("zz")}))

	submitted := it.submitAttempt(t, c.student.token, started.Id)
	// 15 of 33 points, on the quiz's 100-point scale.
	if submitted.Score == nil || *submitted.Score != 45.45 || submitted.MaxScore != 100 {
		t.Fatalf("score = %v / %v, want 45.45 / 100", submitted.Score, submitted.MaxScore)
	}
	result, _ := it.getAttempt(t, c.student.token, started.Id)
	awarded := map[uuid.UUID]generated.AttemptResponse{}
	for _, response := range result.Responses {
		awarded[response.QuestionId] = response
	}
	for i, q := range tkp {
		got := awarded[q.Id]
		want := float64(5 - i)
		if got.PointsAwarded == nil || *got.PointsAwarded != want || got.IsCorrect == nil || *got.IsCorrect != (i == 0) {
			t.Errorf("question %d: points %v correct %v, want %v %v", i+1, got.PointsAwarded, got.IsCorrect, want, i == 0)
		}
	}
	// With the results the student sees each option's weight and the explanation.
	for _, question := range result.Questions {
		key := question.AnswerKey
		if key == nil || key.Options == nil || key.Explanation == nil {
			t.Fatalf("result key of %s = %+v", question.QuestionId, key)
		}
		for _, option := range *key.Options {
			if option.Weight == nil {
				t.Errorf("result option %s of %s has no weight", option.Id, question.QuestionId)
			}
		}
		if key.Rubric != nil {
			t.Errorf("rubric reaches the student")
		}
	}
}

// TestIntegrationWeightedMCQImport covers mcq_mapping on preview and import:
// preview writes nothing, both report the weights, the imported questions are
// weighted_mcq, and weighted questions survive an export round trip.
func TestIntegrationWeightedMCQImport(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	previewPath := coursePath(c.course.Id, "questions", "import", "preview")
	executePath := coursePath(c.course.Id, "questions", "import")

	aiken := []byte("Sikap terbaik?\nA. Membantu\nB. Menegur\nC. Diam\nD. Melapor\nANSWER: A\n\n" +
		"Sikap kedua?\nA. Satu\nB. Dua\nC. Tiga\nANS: A=1; B=3; c=2\n\n" +
		"Ibu kota?\nA. Jakarta\nB. Bandung\nANSWER: A\n")

	it.uploadQuestionImport(t, http.StatusBadRequest, c.teacher.token, previewPath, "tkp.txt", aiken,
		map[string]string{"format": "aiken", "mcq_mapping": "weighted"})

	standard := decode[generated.QuestionImportPreviewResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, previewPath, "tkp.txt", aiken, map[string]string{"format": "aiken"}))
	if kinds := []string{standard.Items[0].Kind, standard.Items[1].Kind, standard.Items[2].Kind}; !slices.Equal(kinds, []string{"mcq", "weighted_mcq", "mcq"}) {
		t.Fatalf("standard kinds = %v", kinds)
	}
	if w := standard.Items[1].OptionWeights; w == nil || !slices.Equal(*w, []float64{1, 3, 2}) {
		t.Errorf("explicit Aiken weights = %v", w)
	}

	for _, tt := range []struct {
		mapping string
		first   []float64
	}{
		{"weighted_desc", []float64{4, 3, 2, 1}},
		{"weighted_asc", []float64{1, 2, 3, 4}},
	} {
		preview := decode[generated.QuestionImportPreviewResponse](t, it.uploadQuestionImport(
			t, http.StatusOK, c.teacher.token, previewPath, "tkp.txt", aiken,
			map[string]string{"format": "aiken", "mcq_mapping": tt.mapping}))
		if preview.ValidItems != 3 || preview.Items[0].Kind != "weighted_mcq" || preview.Items[2].Kind != "weighted_mcq" {
			t.Fatalf("%s preview = %+v", tt.mapping, preview)
		}
		if w := preview.Items[0].OptionWeights; w == nil || !slices.Equal(*w, tt.first) {
			t.Errorf("%s preview weights = %v, want %v", tt.mapping, w, tt.first)
		}
		// Explicit weights are kept whatever the mapping.
		if w := preview.Items[1].OptionWeights; w == nil || !slices.Equal(*w, []float64{1, 3, 2}) {
			t.Errorf("%s changed explicit weights: %v", tt.mapping, w)
		}
	}
	var count int64
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM questions WHERE course_id = $1", c.course.Id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("preview wrote %d questions", count)
	}

	executed := decode[generated.QuestionImportExecuteResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, executePath, "tkp.txt", aiken,
		map[string]string{"format": "aiken", "mcq_mapping": "weighted_desc"}))
	if executed.CreatedCount != 3 || executed.FailedCount != 0 {
		t.Fatalf("execute = %+v", executed)
	}
	if w := executed.Items[0].OptionWeights; w == nil || !slices.Equal(*w, []float64{4, 3, 2, 1}) {
		t.Errorf("execute weights = %v", w)
	}
	first := decode[generated.Question](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/questions/" + executed.Items[0].QuestionId.String(), token: c.teacher.token,
	}))
	if first.Kind != generated.QuestionKindWeightedMcq || first.DefaultPoints != 4 || first.Payload.CorrectOptionId != nil {
		t.Errorf("imported question = %+v", first)
	}

	// Export: ELGO XML round-trips into another course, Aiken skips all three.
	exportPath := coursePath(c.course.Id, "questions", "export")
	// The page reads the counts across origins, and gets an empty body: the
	// export holds no standard multiple choice question.
	aikenOut := it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: exportPath + "?format=aiken", token: c.teacher.token, origin: frontendOrigin,
	})
	assertSafeExportHeaders(t, aikenOut, "text/plain", "0", "3")
	if len(aikenOut.body) != 0 {
		t.Errorf("Aiken export of weighted questions = %q, want empty", aikenOut.body)
	}
	exposed := strings.Split(aikenOut.header.Get("Access-Control-Expose-Headers"), ",")
	for i := range exposed {
		exposed[i] = http.CanonicalHeaderKey(strings.TrimSpace(exposed[i]))
	}
	for _, header := range []string{"X-Export-Exported-Count", "X-Export-Skipped-Count"} {
		if !slices.Contains(exposed, header) {
			t.Errorf("Access-Control-Expose-Headers = %v, want %s", exposed, header)
		}
	}
	giftOut := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: exportPath + "?format=gift", token: c.teacher.token})
	assertSafeExportHeaders(t, giftOut, "text/plain", "3", "0")
	if !strings.Contains(string(giftOut.body), "~%100%Membantu") || !strings.Contains(string(giftOut.body), "~%25%Melapor") {
		t.Errorf("GIFT export lacks percentages:\n%s", giftOut.body)
	}
	sheet := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: exportPath + "?format=xhtml", token: c.teacher.token})
	if strings.Contains(string(sheet.body), "[Weight") {
		t.Errorf("student sheet shows weights")
	}
	keyed := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: exportPath + "?format=xhtml&include_answers=true", token: c.teacher.token})
	if !strings.Contains(string(keyed.body), "[Weight 4]") {
		t.Errorf("answer sheet lacks weights")
	}
	xmlOut := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: exportPath + "?format=elgo_xml", token: c.teacher.token})
	assertSafeExportHeaders(t, xmlOut, "application/xml", "3", "0")

	dst := newQuizClassroom(t, it)
	roundTrip := decode[generated.QuestionImportExecuteResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, dst.teacher.token, coursePath(dst.course.Id, "questions", "import"), "bank.xml", xmlOut.body,
		map[string]string{"format": "elgo_xml"}))
	if roundTrip.CreatedCount != 3 {
		t.Fatalf("round trip = %+v", roundTrip)
	}
	for i, want := range [][]float64{{4, 3, 2, 1}, {1, 3, 2}, {2, 1}} {
		if w := roundTrip.Items[i].OptionWeights; roundTrip.Items[i].Kind != "weighted_mcq" || w == nil || !slices.Equal(*w, want) {
			t.Errorf("round trip item %d = %s %v, want %v", i+1, roundTrip.Items[i].Kind, w, want)
		}
	}
}
