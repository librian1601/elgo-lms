package qformat

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const examViewImageDir = "ppg/examview/Contoh_Paket/"

// examViewPool renders a legacy <POOL> file the way ExamView writes it: points
// on the question list, feedback as text directly inside its element.
func examViewPool(list, questions string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<POOL><TITLE value='Contoh Paket'/><QUESTIONLIST>` + list + `</QUESTIONLIST>` + questions + `</POOL>`)
}

func examViewMC(id, gradable string) string {
	return fmt.Sprintf(`<QUESTION_MULTIPLECHOICE id='%[1]s'>
  <BODY><TEXT><![CDATA[<span style="font-size:12pt">Soal %[1]s: manakah yang lebih besar?</span>]]></TEXT><FLAGS><ISHTML value='true'/></FLAGS></BODY>
  <ANSWER id='%[1]s_a1' position='1'><TEXT><![CDATA[Besaran P]]></TEXT></ANSWER>
  <ANSWER id='%[1]s_a2' position='2'><TEXT><![CDATA[Besaran Q]]></TEXT></ANSWER>
  <GRADABLE>%[2]s<CORRECTANSWER answer_id='%[1]s_a2'/></GRADABLE>
</QUESTION_MULTIPLECHOICE>`, id, gradable)
}

func examViewFeedback(correct, incorrect string) string {
	return "<FEEDBACK_WHEN_CORRECT><![CDATA[" + correct + "]]></FEEDBACK_WHEN_CORRECT>" +
		"<FEEDBACK_WHEN_INCORRECT><![CDATA[" + incorrect + "]]></FEEDBACK_WHEN_INCORRECT>"
}

func examViewImg(name string) string {
	return fmt.Sprintf(`<img width="527" height="245" align="bottom" alt="%[1]s" src="%[2]s%[1]s" border="0">`, name, examViewImageDir)
}

// examViewZip packs pool with a small JPEG for each named image.
func examViewZip(t *testing.T, pool []byte, images ...string) []byte {
	t.Helper()
	entries := []zipTestEntry{
		{name: "imsmanifest.xml", data: []byte(`<?xml version="1.0"?><manifest identifier="m1"/>`)},
		{name: "res00000.dat", data: pool},
	}
	for _, name := range images {
		entries = append(entries, zipTestEntry{
			name: "res00000/" + examViewImageDir + name,
			data: makeSampleJPEGWithEXIF(t, 12, 8, "EXIF_"+name),
		})
	}
	return buildTestZip(t, entries)
}

func parseValidItems(t *testing.T, raw []byte, want int) ParseResult {
	t.Helper()
	res, err := Parse(FormatBlackboard, raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(res.Items) != want {
		t.Fatalf("got %d items, want %d", len(res.Items), want)
	}
	for _, item := range res.Items {
		if item.Status != StatusValid || item.Question == nil {
			t.Fatalf("item %d: status %s, messages %v, want valid", item.ItemNumber, item.Status, item.Messages)
		}
	}
	return res
}

func explanationOf(q *Question) string {
	if q.Explanation == nil {
		return ""
	}
	return *q.Explanation
}

func TestExamViewPoolPointsAndFeedback(t *testing.T) {
	t.Parallel()
	text := "<b>Pembahasan:</b> nilai Q dua kali P. "
	pool := examViewPool(`
<QUESTION id='q1' class='QUESTION_MULTIPLECHOICE' points='5'/>
<QUESTION id='q2' class='QUESTION_MULTIPLECHOICE' points='2.255'/>
<QUESTION id='q3' class='QUESTION_MULTIPLECHOICE' points='0'/>
<QUESTION id='q4' class='QUESTION_MULTIPLECHOICE'/>`,
		// The same rationale twice, differing only in whitespace.
		examViewMC("q1", examViewFeedback(text+examViewImg("mc001-3.jpg"), "\n "+strings.ReplaceAll(text, " nilai", "\n  nilai")+examViewImg("mc001-3.jpg")+"\n"))+
			// Only an image, twice.
			examViewMC("q2", examViewFeedback(examViewImg("mc002-3.jpg"), examViewImg("mc002-3.jpg")))+
			// Two different texts.
			examViewMC("q3", examViewFeedback("Tepat sekali.", "<p>Hitung ulang Q.</p>"))+
			examViewMC("q4", ""))
	res := parseValidItems(t, examViewZip(t, pool, "mc001-3.jpg", "mc002-3.jpg"), 4)

	wantPoints := []float64{5, 2.26, 1, 1}
	for i, want := range wantPoints {
		if got := res.Items[i].Question.DefaultPoints; got != want {
			t.Errorf("item %d points = %v, want %v", i+1, got, want)
		}
	}

	first := explanationOf(res.Items[0].Question)
	if strings.Count(first, "<img") != 1 || strings.Count(first, "Pembahasan:") != 1 {
		t.Errorf("identical feedback was not kept once: %q", first)
	}
	if !strings.Contains(first, `src="/api/v1/course-media/`) || strings.Contains(first, "ppg/examview") {
		t.Errorf("feedback image was not rewritten: %q", first)
	}
	if keys := res.Items[0].MediaKeys; !slices.Equal(keys, []string{"res00000/ppg/examview/contoh_paket/mc001-3.jpg"}) {
		t.Errorf("media keys = %v, want the feedback image once", keys)
	}

	imageOnly := explanationOf(res.Items[1].Question)
	if strings.Count(imageOnly, "<img") != 1 || plainTextFromHTML(imageOnly) != "" {
		t.Errorf("image-only feedback = %q, want exactly one image", imageOnly)
	}

	if got, want := explanationOf(res.Items[2].Question), "<p>Tepat sekali.</p>\n<p>Hitung ulang Q.</p>"; got != want {
		t.Errorf("different feedback = %q, want %q", got, want)
	}
	if res.Items[3].Question.Explanation != nil {
		t.Errorf("explanation = %q, want none", *res.Items[3].Question.Explanation)
	}
}

func TestBlackboardPoolPointsAndFeedbackForEveryKind(t *testing.T) {
	t.Parallel()
	// Older pools wrap the feedback in <TEXT>.
	grading := func(correct string) string {
		return `<GRADABLE>` + correct + `<FEEDBACK_WHEN_CORRECT><TEXT>Catatan pembahasan.</TEXT></FEEDBACK_WHEN_CORRECT></GRADABLE>`
	}
	pool := examViewPool(`
<QUESTION id='ma' points='4'/><QUESTION id='tf' points='3'/><QUESTION id='fib' points='2'/><QUESTION id='ess' points='10'/>`,
		`<QUESTION_MULTIPLEANSWER id='ma'><BODY><TEXT>Pilih dua</TEXT></BODY>
  <ANSWER id='a1'><TEXT>Satu</TEXT></ANSWER><ANSWER id='a2'><TEXT>Dua</TEXT></ANSWER><ANSWER id='a3'><TEXT>Tiga</TEXT></ANSWER>`+
			grading(`<CORRECTANSWER answer_id='a1'/><CORRECTANSWER answer_id='a3'/>`)+`</QUESTION_MULTIPLEANSWER>
<QUESTION_TRUEFALSE id='tf'><BODY><TEXT>Air mendidih pada 100 derajat</TEXT></BODY>
  <ANSWER id='t1'><TEXT>true</TEXT></ANSWER><ANSWER id='t2'><TEXT>false</TEXT></ANSWER>`+
			grading(`<CORRECTANSWER answer_id='t1'/>`)+`</QUESTION_TRUEFALSE>
<QUESTION_FILLINBLANK id='fib'><BODY><TEXT>Ibu kota Jepang</TEXT></BODY><ANSWER id='f1'><TEXT>Tokyo</TEXT></ANSWER>`+
			grading("")+`</QUESTION_FILLINBLANK>
<QUESTION_ESSAY id='ess'><BODY><TEXT>Jelaskan fotosintesis</TEXT></BODY><ANSWER id='e1'><TEXT>Contoh jawaban</TEXT></ANSWER>`+
			grading("")+`</QUESTION_ESSAY>`)
	res := parseValidItems(t, pool, 4)

	want := []struct {
		kind   string
		points float64
	}{{KindMultiSelect, 4}, {KindTrueFalse, 3}, {KindShortAnswer, 2}, {KindEssay, 10}}
	for i, w := range want {
		q := res.Items[i].Question
		if q.Kind != w.kind || q.DefaultPoints != w.points {
			t.Errorf("item %d = %s with %v points, want %s with %v", i+1, q.Kind, q.DefaultPoints, w.kind, w.points)
		}
		if got := explanationOf(q); got != "Catatan pembahasan." {
			t.Errorf("%s explanation = %q", q.Kind, got)
		}
	}
	if rubric := res.Items[3].Question.Rubric; rubric == nil || *rubric != "Contoh jawaban" {
		t.Errorf("essay rubric = %v, want the sample answer", rubric)
	}
}

// qtiItem renders one QTI 1.2 multiple choice item.
func qtiItem(metadata, resprocessing, feedback string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<questestinterop><assessment title="Contoh"><section><item title="Butir">
  <itemmetadata><bbmd_questiontype>Multiple Choice</bbmd_questiontype>` + metadata + `</itemmetadata>
  <presentation>
    <flow><material><mattext>Manakah bilangan prima?</mattext></material></flow>
    <flow><response_lid ident="resp"><render_choice><flow_label>
      <response_label ident="A"><flow_mat><material><mattext>Empat</mattext></material></flow_mat></response_label>
      <response_label ident="B"><flow_mat><material><mattext>Lima</mattext></material></flow_mat></response_label>
    </flow_label></render_choice></response_lid></flow>
  </presentation>
  <resprocessing>` + resprocessing + `</resprocessing>` + feedback + `
</item></section></assessment></questestinterop>`)
}

func qtiCorrect(setvar string) string {
	return `<respcondition title="correct"><conditionvar><varequal>B</varequal></conditionvar>` + setvar + `</respcondition>`
}

func TestBlackboardQTIPoints(t *testing.T) {
	t.Parallel()
	field := func(label, entry string) string {
		return "<qtimetadata><qtimetadatafield><fieldlabel>" + label + "</fieldlabel><fieldentry>" + entry + "</fieldentry></qtimetadatafield></qtimetadata>"
	}
	decvar := func(attrs string) string { return "<outcomes><decvar " + attrs + "/></outcomes>" }
	scoreMax := qtiCorrect(`<setvar variablename="SCORE" action="Set">SCORE.max</setvar>`)
	percent := qtiCorrect(`<setvar varname="SCORE" action="Set">100</setvar>`)

	tests := []struct {
		name, metadata, resprocessing string
		want                          float64
	}{
		{"absolute score element", "<qmd_absolutescore_max>5</qmd_absolutescore_max>", percent, 5},
		{"absolute score field", field("QMD_AbsoluteScore_Max", "5.0"), scoreMax, 5},
		{"points possible field", field("points_possible", "5"), decvar(`varname="SCORE" maxvalue="100"`) + percent, 5},
		{"weighting element", "<qmd_weighting>5</qmd_weighting>", percent, 5},
		{"weighting field", field("cc_weighting", "5"), decvar(`varname="SCORE" maxvalue="100"`) + percent, 5},
		{"decvar on SCORE", "<qmd_weighting>0</qmd_weighting>", decvar(`varname="SCORE" vartype="Decimal" maxvalue="5.00000"`) + scoreMax, 5},
		{"decvar on SCORE.max", "", decvar(`varname="SCORE.max" maxvalue="5"`) + scoreMax, 5},
		{"decvar prefers SCORE", "", `<outcomes><decvar varname="BONUS" maxvalue="9"/><decvar varname="SCORE" maxvalue="5"/></outcomes>` + scoreMax, 5},
		{"decvar 5 with a percentage award", "", decvar(`varname="SCORE" maxvalue="5"`) + percent, 5},
		{"decvar of a real 100 points", "", decvar(`varname="SCORE" maxvalue="100"`) + scoreMax, 100},
		{"zero metadata falls through to decvar", "<qmd_absolutescore_max>0</qmd_absolutescore_max>", decvar(`varname="SCORE" maxvalue="5"`) + scoreMax, 5},
		{"setvar with real points", "", qtiCorrect(`<setvar varname="SCORE" action="Set">5</setvar>`), 5},
		{"rounded to two decimals", "<qmd_absolutescore_max>3.33333</qmd_absolutescore_max>", scoreMax, 3.33},
		{"capped at the most a question can have", "<qmd_absolutescore_max>123456</qmd_absolutescore_max>", scoreMax, 9999.99},
		{"percentages alone", "", decvar(`varname="SCORE" maxvalue="100"`) + percent, 1},
		{"a percentage award alone", "", percent, 1},
		{"several shares added up", "", qtiCorrect(`<setvar varname="SCORE" action="Add">33.33</setvar>`) + qtiCorrect(`<setvar varname="SCORE" action="Add">33.33</setvar>`), 1},
		{"another variable", "", qtiCorrect(`<setvar varname="BONUS">7</setvar>`), 1},
		{"unusable values", "<qmd_absolutescore_max>-1</qmd_absolutescore_max><qmd_weighting>n/a</qmd_weighting>", decvar(`varname="SCORE" maxvalue=""`) + qtiCorrect(`<setvar varname="SCORE">NaN</setvar>`), 1},
		{"nothing stated", "", scoreMax, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res := parseValidItems(t, qtiItem(tt.metadata, tt.resprocessing, ""), 1)
			q := res.Items[0].Question
			if q.DefaultPoints != tt.want {
				t.Errorf("points = %v, want %v", q.DefaultPoints, tt.want)
			}
			if q.CorrectOptionID == nil || *q.CorrectOptionID != "o2" {
				t.Errorf("correct option = %v, want o2", q.CorrectOptionID)
			}
			if q.Explanation != nil {
				t.Errorf("explanation = %q, want none", *q.Explanation)
			}
		})
	}
}

func TestBlackboardQTIFeedback(t *testing.T) {
	t.Parallel()
	plain := func(text string) string {
		return `<flow_mat class="Block"><flow_mat><material><mattext>` + text + `</mattext></material></flow_mat></flow_mat>`
	}
	fb := func(ident, inner string) string {
		return `<itemfeedback ident="` + ident + `" view="All">` + inner + `</itemfeedback>`
	}
	solution := func(inner string) string {
		return `<solution view="All" feedbackstyle="Complete"><solutionmaterial>` + inner + `</solutionmaterial></solution>`
	}

	tests := []struct{ name, feedback, want string }{
		{"correct", fb("correct", plain("Lima hanya habis dibagi 1 dan 5.")), "Lima hanya habis dibagi 1 dan 5."},
		{"incorrect alone", fb("correct", plain(" ")) + fb("incorrect", plain("Ingat definisi prima.")), "Ingat definisi prima."},
		{"identical but for whitespace", fb("correct", plain("Lima   prima.")) + fb("incorrect", plain("\n Lima prima.\u00a0")), "Lima   prima."},
		{"general_fb", fb("general_fb", plain("Umum.")), "Umum."},
		{"solution material", fb("solution", solution(plain("Langkah lengkap."))), "Langkah lengkap."},
		{"solution material without flow", fb("solution", solution(`<material><mattext>Langkah.</mattext></material>`)), "Langkah."},
		{"formatted text", fb("correct", `<material><mat_extension><mat_formattedtext type="HTML">&lt;p&gt;Rumus &lt;b&gt;x&lt;/b&gt;&lt;/p&gt;</mat_formattedtext></mat_extension></material>`), "<p>Rumus <b>x</b></p>"},
		{"different ones in reading order", fb("B_fb", plain("Untuk opsi B.")) + fb("solution", solution(plain("Solusi."))) + fb("incorrect", plain("Salah.")) + fb("correct", plain("Benar.")) + fb("general", plain("Umum.")),
			"<p>Umum.</p>\n<p>Benar.</p>\n<p>Salah.</p>\n<p>Solusi.</p>\n<p>Untuk opsi B.</p>"},
		{"empty", fb("correct", plain("")) + fb("incorrect", ""), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			correct := qtiCorrect(`<setvar variablename="SCORE">SCORE.max</setvar><displayfeedback linkrefid="B_fb" feedbacktype="Response"/>`)
			res := parseValidItems(t, qtiItem("", correct, tt.feedback), 1)
			if got := explanationOf(res.Items[0].Question); got != tt.want {
				t.Errorf("explanation = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("image only, written for correct and incorrect", func(t *testing.T) {
		t.Parallel()
		image := `<material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@` +
			examViewImageDir + `mc003-3.jpg" alt="mc003-3.jpg"&gt;</mat_formattedtext></mat_extension></material>`
		pool := qtiItem("", qtiCorrect(`<setvar>SCORE.max</setvar>`), fb("correct", image)+fb("incorrect", image))
		res := parseValidItems(t, examViewZip(t, pool, "mc003-3.jpg"), 1)
		got := explanationOf(res.Items[0].Question)
		if strings.Count(got, "<img") != 1 || !strings.Contains(got, `src="/api/v1/course-media/`) {
			t.Errorf("explanation = %q, want one rewritten image", got)
		}
	})
}

func TestBlackboardFeedbackDropsUnsafeImages(t *testing.T) {
	t.Parallel()
	bad := `Teks <img src="https://example.com/x.png"><img src="data:image/png;base64,AAAA"><img src="` + examViewImageDir + `x.svg">`
	pool := examViewPool(`<QUESTION id='q1' points='5'/>`, examViewMC("q1", examViewFeedback(bad, bad)))
	res, err := Parse(FormatBlackboard, buildTestZip(t, []zipTestEntry{
		{name: "res00000.dat", data: pool},
		{name: "res00000/" + examViewImageDir + "x.svg", data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)},
	}))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	item := res.Items[0]
	if item.Status != StatusWarning {
		t.Fatalf("status = %s, want warning", item.Status)
	}
	if got := strings.TrimSpace(explanationOf(item.Question)); got != "Teks" {
		t.Errorf("explanation = %q, want only its text", got)
	}
	if len(item.Messages) != 2 || len(item.MediaKeys) != 0 {
		t.Errorf("messages = %q, media = %v, want each warning once and no media", item.Messages, item.MediaKeys)
	}
}
