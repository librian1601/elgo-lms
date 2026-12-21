package qformat

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func weightsOf(t *testing.T, q *Question) []float64 {
	t.Helper()
	if q == nil {
		t.Fatal("no question")
	}
	weights := make([]float64, len(q.Options))
	for i, option := range q.Options {
		if option.Weight == nil {
			t.Fatalf("option %s has no weight", option.ID)
		}
		weights[i] = *option.Weight
	}
	return weights
}

func singleItem(t *testing.T, format, raw string) ParsedItem {
	t.Helper()
	res, err := Parse(format, []byte(raw))
	if err != nil {
		t.Fatalf("Parse(%s): %v", format, err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("items = %d, want 1: %+v", len(res.Items), res.Items)
	}
	return res.Items[0]
}

func TestAikenWeighted(t *testing.T) {
	t.Parallel()
	const options = "Sikap Anda saat rekan kerja terlambat?\nA. Menegur\nB. Membantu\nC. Diam\nD. Melapor\nE. Mengabaikan\n"
	tests := []struct {
		name   string
		answer string
		want   []float64
	}{
		{name: "ANSWER with commas", answer: "ANSWER: A=3, B=5, C=1, D=4, E=2", want: []float64{3, 5, 1, 4, 2}},
		{name: "ANS lower case with semicolons", answer: "ans: a=3; b=5; c=1; d=4; e=2", want: []float64{3, 5, 1, 4, 2}},
		{name: "spaces only and out of order", answer: "Answer :E = 2 D=4 C = 1  B=5 A=3", want: []float64{3, 5, 1, 4, 2}},
		{name: "trailing separator and decimals", answer: "ANS: A=1.5, B=2.5, C=0, D=0, E=0.5,", want: []float64{1.5, 2.5, 0, 0, 0.5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			item := singleItem(t, FormatAiken, options+tt.answer+"\n")
			if item.Status != StatusValid || item.Kind != KindWeightedMCQ {
				t.Fatalf("item = %+v", item)
			}
			if got := weightsOf(t, item.Question); !slices.Equal(got, tt.want) {
				t.Errorf("weights = %v, want %v", got, tt.want)
			}
			if want := slices.Max(tt.want); item.Question.DefaultPoints != want {
				t.Errorf("default points = %v, want %v", item.Question.DefaultPoints, want)
			}
			if item.Question.CorrectOptionID != nil {
				t.Errorf("weighted question has a correct option: %v", *item.Question.CorrectOptionID)
			}
		})
	}

	t.Run("plain ANS stays mcq", func(t *testing.T) {
		t.Parallel()
		item := singleItem(t, FormatAiken, options+"ANS: B\n")
		if item.Status != StatusValid || item.Kind != KindMCQ || item.Question.CorrectOptionID == nil ||
			*item.Question.CorrectOptionID != "o2" || item.Question.DefaultPoints != 1 {
			t.Fatalf("item = %+v, question = %+v", item, item.Question)
		}
		for _, option := range item.Question.Options {
			if option.Weight != nil {
				t.Errorf("mcq option %s weighs %v", option.ID, *option.Weight)
			}
		}
	})

	for _, bad := range []struct{ name, answer string }{
		{"missing an option", "ANSWER: A=3, B=5, C=1, D=4"},
		{"unknown letter", "ANSWER: A=3, B=5, C=1, D=4, E=2, F=1"},
		{"repeated letter", "ANSWER: A=3, A=5, C=1, D=4, E=2"},
		{"garbage between pairs", "ANSWER: A=3, B=five, C=1, D=4, E=2"},
		{"all zero", "ANSWER: A=0, B=0, C=0, D=0, E=0"},
	} {
		t.Run(bad.name, func(t *testing.T) {
			t.Parallel()
			item := singleItem(t, FormatAiken, options+bad.answer+"\n")
			if item.Status != StatusError || item.Question != nil {
				t.Errorf("item = %+v, want an error", item)
			}
		})
	}

	t.Run("several questions in one file", func(t *testing.T) {
		t.Parallel()
		raw := options + "ANSWER: A=3, B=5, C=1, D=4, E=2\n" + "Ibu kota?\nA. Jakarta\nB. Bandung\nANSWER: A\n"
		res, err := Parse(FormatAiken, []byte(raw))
		if err != nil || len(res.Items) != 2 || res.Items[0].Kind != KindWeightedMCQ || res.Items[1].Kind != KindMCQ {
			t.Fatalf("items = %+v, %v", res.Items, err)
		}
	})
}

func TestGIFTWeighted(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		raw     string
		kind    string
		weights []float64
	}{
		{name: "percent ladder", raw: "Pilih sikap terbaik {~%100%A ~%80%B ~%60%C ~%40%D ~%20%E}", kind: KindWeightedMCQ, weights: []float64{1, 0.8, 0.6, 0.4, 0.2}},
		{name: "= beside a partial ~", raw: "Pilih {=Benar ~%50%Setengah ~Salah}", kind: KindWeightedMCQ, weights: []float64{1, 0.5, 0}},
		{name: "negative credit weighs 0", raw: "Pilih {~%100%A ~%50%B ~%-25%C}", kind: KindWeightedMCQ, weights: []float64{1, 0.5, 0}},
		{name: "multiple answer adding to 100", raw: "Pilih dua {~%50%A ~%50%B ~%-100%C}", kind: KindMultiSelect},
		{name: "thirds adding to 100", raw: "Pilih tiga {~%33.33333%A ~%33.33333%B ~%33.33333%C ~%-100%D}", kind: KindMultiSelect},
		{name: "two plain = stay multi_select", raw: "Pilih {=A =B ~C}", kind: KindMultiSelect},
		{name: "one right answer stays mcq", raw: "Pilih {=A ~B ~C}", kind: KindMCQ},
		{name: "one 100% stays mcq", raw: "Pilih {~%100%A ~B}", kind: KindMCQ},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			item := singleItem(t, FormatGIFT, tt.raw)
			if item.Status != StatusValid || item.Kind != tt.kind {
				t.Fatalf("item = %+v, want a valid %s", item, tt.kind)
			}
			if tt.weights == nil {
				for _, option := range item.Question.Options {
					if option.Weight != nil {
						t.Errorf("%s option %s weighs %v", tt.kind, option.ID, *option.Weight)
					}
				}
				return
			}
			if got := weightsOf(t, item.Question); !slices.Equal(got, tt.weights) {
				t.Errorf("weights = %v, want %v", got, tt.weights)
			}
		})
	}
}

func TestMoodleXMLWeighted(t *testing.T) {
	t.Parallel()
	doc := func(single string) string {
		return `<?xml version="1.0" encoding="UTF-8"?>
<quiz>
  <question type="multichoice">
    <name><text>TKP</text></name>
    <questiontext format="html"><text><![CDATA[<p>Sikap terbaik?</p>]]></text></questiontext>
    <defaultgrade>5</defaultgrade>
    <single>` + single + `</single>
    <answer fraction="100"><text>Membantu</text></answer>
    <answer fraction="80"><text>Menegur</text></answer>
    <answer fraction="20"><text>Diam</text></answer>
    <answer fraction="0"><text>Mengabaikan</text></answer>
  </question>
</quiz>`
	}
	item := singleItem(t, FormatElgoXML, doc("true"))
	if item.Status != StatusValid || item.Kind != KindWeightedMCQ {
		t.Fatalf("single=true item = %+v", item)
	}
	if got, want := weightsOf(t, item.Question), []float64{5, 4, 1, 0}; !slices.Equal(got, want) {
		t.Errorf("weights = %v, want %v", got, want)
	}
	if item.Question.DefaultPoints != 5 {
		t.Errorf("default points = %v", item.Question.DefaultPoints)
	}

	multi := singleItem(t, FormatElgoXML, doc("false"))
	if multi.Kind != KindMultiSelect {
		t.Errorf("single=false kind = %q, want multi_select", multi.Kind)
	}
}

func weightedExportQuestion() Question {
	return Question{
		Kind:   KindWeightedMCQ,
		Prompt: "<p>Sikap Anda &amp; tim?</p>",
		Options: []Option{
			{ID: "o1", Text: "Membantu", Weight: floatPtr(5)},
			{ID: "o2", Text: "Menegur <strong>sopan</strong>", Weight: floatPtr(4)},
			{ID: "o3", Text: "Diam", Weight: floatPtr(3)},
			{ID: "o4", Text: "Melapor", Weight: floatPtr(2)},
			{ID: "o5", Text: "Mengabaikan", Weight: floatPtr(1)},
		},
		LockOptionOrder: boolPtr(true),
		Explanation:     strPtr("<p>Kerja sama tim.</p>"),
		DefaultPoints:   5,
		Tags:            []string{"tkp"},
	}
}

func TestWeightedExportRoundTrips(t *testing.T) {
	t.Parallel()
	source := weightedExportQuestion()
	entries := []ExportQuestion{{CategoryName: "TKP", Question: source}}

	t.Run("elgo_xml is lossless", func(t *testing.T) {
		t.Parallel()
		out, err := Export(FormatElgoXML, entries, ExportOptions{})
		if err != nil || out.ExportedCount != 1 {
			t.Fatalf("export = %+v, %v", out, err)
		}
		assertWellFormedXML(t, out.Content)
		item := singleItem(t, FormatElgoXML, string(out.Content))
		got := item.Question
		if item.Status != StatusValid || got.Kind != KindWeightedMCQ || got.DefaultPoints != 5 ||
			got.LockOptionOrder == nil || !*got.LockOptionOrder || got.Explanation == nil ||
			!slices.Equal(got.Tags, source.Tags) || got.CategoryPath != "TKP" {
			t.Fatalf("round trip = %+v", got)
		}
		if w := weightsOf(t, got); !slices.Equal(w, []float64{5, 4, 3, 2, 1}) {
			t.Errorf("weights = %v", w)
		}
		for i, option := range got.Options {
			if option.ID != source.Options[i].ID || option.Text != source.Options[i].Text {
				t.Errorf("option %d = %+v, want %+v", i, option, source.Options[i])
			}
		}

		unlocked := source
		unlocked.LockOptionOrder = boolPtr(false)
		out, err = Export(FormatElgoXML, []ExportQuestion{{Question: unlocked}}, ExportOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if again := singleItem(t, FormatElgoXML, string(out.Content)); again.Question.LockOptionOrder == nil || *again.Question.LockOptionOrder {
			t.Errorf("unlocked round trip lock = %v", again.Question.LockOptionOrder)
		}
	})

	t.Run("gift writes percentages of the highest weight", func(t *testing.T) {
		t.Parallel()
		out, err := Export(FormatGIFT, entries, ExportOptions{})
		if err != nil || out.ExportedCount != 1 || out.SkippedCount != 0 {
			t.Fatalf("export = %+v, %v", out, err)
		}
		text := string(out.Content)
		for _, want := range []string{"~%100%Membantu", "~%80%", "~%60%Diam", "~%40%Melapor", "~%20%Mengabaikan"} {
			if !strings.Contains(text, want) {
				t.Errorf("GIFT lacks %q:\n%s", want, text)
			}
		}
		item := singleItem(t, FormatGIFT, text)
		if item.Status != StatusValid || item.Kind != KindWeightedMCQ {
			t.Fatalf("GIFT re-import = %+v", item)
		}
		if w := weightsOf(t, item.Question); !slices.Equal(w, []float64{1, 0.8, 0.6, 0.4, 0.2}) {
			t.Errorf("re-imported weights = %v", w)
		}
	})

	t.Run("aiken skips weighted questions", func(t *testing.T) {
		t.Parallel()
		mcq := Question{Kind: KindMCQ, Prompt: "Ibu kota?", Options: []Option{{ID: "a", Text: "Jakarta"}, {ID: "b", Text: "Bandung"}}, CorrectOptionID: strPtr("a"), DefaultPoints: 1}
		out, err := Export(FormatAiken, []ExportQuestion{{Question: source}, {Question: mcq}}, ExportOptions{})
		if err != nil || out.ExportedCount != 1 || out.SkippedCount != 1 {
			t.Fatalf("export = %+v, %v", out, err)
		}
		if strings.Contains(string(out.Content), "Membantu") {
			t.Errorf("weighted question exported to Aiken:\n%s", out.Content)
		}
	})

	t.Run("xhtml shows weights only with answers", func(t *testing.T) {
		t.Parallel()
		withAnswers, err := Export(FormatXHTML, entries, ExportOptions{IncludeAnswers: true})
		if err != nil {
			t.Fatal(err)
		}
		assertWellFormedXML(t, withAnswers.Content)
		text := string(withAnswers.Content)
		for _, want := range []string{"[Weight 5]", "[Weight 1]", `<li class="correct">A. Membantu`} {
			if !strings.Contains(text, want) {
				t.Errorf("answer sheet lacks %q", want)
			}
		}
		sheet, err := Export(FormatXHTML, entries, ExportOptions{})
		if err != nil {
			t.Fatal(err)
		}
		assertWellFormedXML(t, sheet.Content)
		if text := string(sheet.Content); strings.Contains(text, "Weight") || strings.Contains(text, `class="correct"`) ||
			strings.Contains(text, "Kerja sama") || !strings.Contains(text, "Mengabaikan") {
			t.Errorf("student sheet gives the weights away or lost options:\n%s", text)
		}
	})
}

func TestApplyMCQMapping(t *testing.T) {
	t.Parallel()
	raw := strings.Join([]string{
		"::Q1:: Lima opsi {=A ~B ~C ~D ~E}",
		"::Q2:: Tiga opsi {~X =Y ~Z}",
		"::Q3:: Sudah berbobot {~%100%P ~%50%Q}",
		"::Q4:: Benar salah {T}",
		"::Q5:: Isian {=jawab}",
		"::Q6:: Pilih dua {~%50%M ~%50%N ~%-100%O}",
	}, "\n\n")
	parsed, err := Parse(FormatGIFT, []byte(raw))
	if err != nil || len(parsed.Items) != 6 {
		t.Fatalf("parse = %+v, %v", parsed.Items, err)
	}
	parsed.Items[1].Question.DefaultPoints = 3

	for _, tt := range []struct {
		mapping string
		q1, q2  []float64
	}{
		{MCQMappingWeightedDesc, []float64{5, 4, 3, 2, 1}, []float64{3, 2, 1}},
		{MCQMappingWeightedAsc, []float64{1, 2, 3, 4, 5}, []float64{1, 2, 3}},
	} {
		t.Run(tt.mapping, func(t *testing.T) {
			t.Parallel()
			mapped := ApplyMCQMapping(parsed, tt.mapping)
			for i, want := range [][]float64{tt.q1, tt.q2} {
				item := mapped.Items[i]
				if item.Kind != KindWeightedMCQ || item.Question.Kind != KindWeightedMCQ || item.Question.CorrectOptionID != nil {
					t.Fatalf("item %d = %+v / %+v", i+1, item, item.Question)
				}
				if got := weightsOf(t, item.Question); !slices.Equal(got, want) {
					t.Errorf("item %d weights = %v, want %v", i+1, got, want)
				}
			}
			// Points of 1 become N; points set in the file stay.
			if mapped.Items[0].Question.DefaultPoints != 5 || mapped.Items[1].Question.DefaultPoints != 3 {
				t.Errorf("points = %v, %v", mapped.Items[0].Question.DefaultPoints, mapped.Items[1].Question.DefaultPoints)
			}
			if got := weightsOf(t, mapped.Items[2].Question); !slices.Equal(got, []float64{1, 0.5}) {
				t.Errorf("explicit weights changed: %v", got)
			}
			for i, kind := range []string{KindTrueFalse, KindShortAnswer, KindMultiSelect} {
				if mapped.Items[3+i].Kind != kind {
					t.Errorf("item %d kind = %q, want %q", 4+i, mapped.Items[3+i].Kind, kind)
				}
			}
		})
	}

	standard := ApplyMCQMapping(parsed, MCQMappingStandard)
	if standard.Items[0].Kind != KindMCQ || standard.Items[0].Question.CorrectOptionID == nil {
		t.Errorf("standard mapping changed the mcq: %+v", standard.Items[0].Question)
	}
	// Mapping copies: the parse result is untouched.
	if parsed.Items[0].Kind != KindMCQ || parsed.Items[0].Question.Options[0].Weight != nil {
		t.Errorf("mapping modified its input: %+v", parsed.Items[0].Question)
	}
	if !ValidMCQMapping("") || !ValidMCQMapping(MCQMappingWeightedAsc) || ValidMCQMapping("weighted") {
		t.Error("ValidMCQMapping")
	}
}

func TestApplyMCQMappingAcrossFormats(t *testing.T) {
	t.Parallel()
	sources := map[string]string{
		FormatAiken:       "Pilih?\nA. Satu\nB. Dua\nC. Tiga\nANSWER: B\n",
		FormatMissingWord: "Ibu kota Indonesia adalah {=Jakarta ~Bandung ~Surabaya}.\n",
		FormatElgoXML:     `<quiz><question type="multichoice"><questiontext><text>Pilih?</text></questiontext><single>true</single><answer fraction="0"><text>Satu</text></answer><answer fraction="100"><text>Dua</text></answer><answer fraction="0"><text>Tiga</text></answer></question></quiz>`,
		FormatBlackboard:  "MC\tPilih?\tSatu\tincorrect\tDua\tcorrect\tTiga\tincorrect\n",
	}
	for format, raw := range sources {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			parsed, err := Parse(format, []byte(raw))
			if err != nil || len(parsed.Items) != 1 || parsed.Items[0].Kind != KindMCQ {
				t.Fatalf("parse = %+v, %v", parsed.Items, err)
			}
			mapped := ApplyMCQMapping(parsed, MCQMappingWeightedDesc)
			if got := weightsOf(t, mapped.Items[0].Question); !slices.Equal(got, []float64{3, 2, 1}) {
				t.Errorf("weights = %v", got)
			}
		})
	}
}

func TestApplyMCQMappingExamViewZip(t *testing.T) {
	t.Parallel()
	sampleJPG := makeSampleJPEGWithEXIF(t, 8, 8, "EXAMVIEW_MAPPING")
	const questionCount = 2
	var itemsXML strings.Builder
	entries := []zipTestEntry{{
		name: "imsmanifest.xml",
		data: []byte(`<?xml version="1.0" encoding="UTF-8"?><manifest identifier="man00001"><resources><resource identifier="res00000" type="assessment/x-bb-qti-pool" xml:base="res00000" bb:file="res00000.dat"/></resources></manifest>`),
	}}
	for q := 1; q <= questionCount; q++ {
		var optRefs [5]string
		for k := range 5 {
			optRefs[k] = fmt.Sprintf("ppg/tkp/mc%03d-%d.jpg", q, k+2)
		}
		itemsXML.WriteString(examViewQuestionXML(q, fmt.Sprintf("ppg/tkp/mc%03d-1.jpg", q), optRefs, "C"))
		for idx := 1; idx <= 6; idx++ {
			entries = append(entries, zipTestEntry{name: fmt.Sprintf("res00000/ppg/tkp/mc%03d-%d.jpg", q, idx), data: sampleJPG})
		}
	}
	entries = append(entries, zipTestEntry{name: "res00000.dat", data: []byte(`<?xml version="1.0" encoding="UTF-8"?>
<questestinterop><assessment title="TKP"><section>` + itemsXML.String() + `</section></assessment></questestinterop>`)})

	parsed, err := ParseWithMedia(FormatBlackboard, buildTestZip(t, entries), nil)
	if err != nil || len(parsed.Items) != questionCount {
		t.Fatalf("parse = %d items, %v", len(parsed.Items), err)
	}
	for _, tt := range []struct {
		mapping string
		want    []float64
	}{
		{MCQMappingWeightedDesc, []float64{5, 4, 3, 2, 1}},
		{MCQMappingWeightedAsc, []float64{1, 2, 3, 4, 5}},
	} {
		mapped := ApplyMCQMapping(parsed, tt.mapping)
		for i, item := range mapped.Items {
			if item.Kind != KindWeightedMCQ || item.Question.DefaultPoints != 5 {
				t.Errorf("%s item %d = %+v", tt.mapping, i+1, item.Question)
			}
			if got := weightsOf(t, item.Question); !slices.Equal(got, tt.want) {
				t.Errorf("%s item %d weights = %v, want %v", tt.mapping, i+1, got, tt.want)
			}
			if len(item.MediaKeys) != 6 {
				t.Errorf("%s item %d media keys = %d", tt.mapping, i+1, len(item.MediaKeys))
			}
			for _, option := range item.Question.Options {
				if !strings.Contains(option.Text, `<img src="/api/v1/course-media/`) {
					t.Errorf("%s item %d option lost its image: %q", tt.mapping, i+1, option.Text)
				}
			}
		}
	}
}
