package qformat

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return raw
}

func TestParseGoldenFixtures(t *testing.T) {
	t.Parallel()

	t.Run("aiken with BOM and CRLF", func(t *testing.T) {
		t.Parallel()
		raw := readFixture(t, "aiken.txt")
		withBOMAndCRLF := append([]byte{0xEF, 0xBB, 0xBF}, []byte(strings.ReplaceAll(string(raw), "\n", "\r\n"))...)

		res, err := Parse(FormatAiken, withBOMAndCRLF)
		if err != nil {
			t.Fatalf("Parse aiken: %v", err)
		}
		if len(res.Items) != 2 {
			t.Fatalf("items = %d, want 2", len(res.Items))
		}
		if res.Items[0].Status != StatusValid || res.Items[0].Question.Kind != KindMCQ || *res.Items[0].Question.CorrectOptionID != "o2" {
			t.Errorf("item 0 = %+v", res.Items[0])
		}
		if res.Items[1].Status != StatusValid || *res.Items[1].Question.CorrectOptionID != "o3" {
			t.Errorf("item 1 = %+v", res.Items[1])
		}
	})

	t.Run("blackboard tab-delimited", func(t *testing.T) {
		t.Parallel()
		res, err := Parse(FormatBlackboard, readFixture(t, "blackboard.txt"))
		if err != nil {
			t.Fatalf("Parse blackboard TSV: %v", err)
		}
		if len(res.Items) != 7 {
			t.Fatalf("items = %d, want 7", len(res.Items))
		}
		wantKinds := []string{KindMCQ, KindMultiSelect, KindTrueFalse, KindShortAnswer, KindEssay, KindEssay, "mat"}
		for i, wantKind := range wantKinds {
			if res.Items[i].Kind != wantKind {
				t.Errorf("item %d kind = %q, want %q", i, res.Items[i].Kind, wantKind)
			}
		}
		if res.Items[6].Status != StatusError || res.Items[6].ErrorCode != ErrCodeUnsupportedType {
			t.Errorf("MAT item = %+v, want unsupported_type error", res.Items[6])
		}
	})

	t.Run("blackboard pool XML", func(t *testing.T) {
		t.Parallel()
		res, err := Parse(FormatBlackboard, readFixture(t, "blackboard_pool.xml"))
		if err != nil {
			t.Fatalf("Parse blackboard XML: %v", err)
		}
		if len(res.Items) != 2 {
			t.Fatalf("items = %d, want 2", len(res.Items))
		}
		q0 := res.Items[0].Question
		if q0 == nil || q0.Kind != KindMCQ || q0.DefaultPoints != 2.5 || q0.CategoryPath != "Physics Pool" {
			t.Errorf("q0 = %+v", q0)
		}
		q1 := res.Items[1].Question
		if q1 == nil || q1.Kind != KindTrueFalse || q1.CorrectAnswer == nil || !*q1.CorrectAnswer {
			t.Errorf("q1 = %+v", q1)
		}
	})

	t.Run("blackboard safe ZIP package", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("res00001.dat")
		if err != nil {
			t.Fatalf("create zip entry: %v", err)
		}
		if _, err = w.Write(readFixture(t, "blackboard_pool.xml")); err != nil {
			t.Fatalf("write zip entry: %v", err)
		}
		if err = zw.Close(); err != nil {
			t.Fatalf("close zip: %v", err)
		}

		res, err := Parse(FormatBlackboard, buf.Bytes())
		if err != nil {
			t.Fatalf("Parse blackboard ZIP: %v", err)
		}
		if len(res.Items) != 2 {
			t.Fatalf("items = %d, want 2", len(res.Items))
		}
	})

	t.Run("gift all 5 types and unsupported reporting", func(t *testing.T) {
		t.Parallel()
		res, err := Parse(FormatGIFT, readFixture(t, "gift.gift"))
		if err != nil {
			t.Fatalf("Parse gift: %v", err)
		}
		if len(res.Items) != 7 {
			t.Fatalf("items = %d, want 7", len(res.Items))
		}
		if res.Items[0].CategoryPath != "Science/Physics" {
			t.Errorf("category = %q, want Science/Physics", res.Items[0].CategoryPath)
		}
		if !strings.Contains(res.Items[0].Question.Prompt, "2 = x") {
			t.Errorf("escaped GIFT characters not unescaped: %q", res.Items[0].Question.Prompt)
		}
		if res.Items[0].Question.Explanation == nil || !strings.Contains(*res.Items[0].Question.Explanation, "General explanation") {
			t.Errorf("missing general explanation: %v", res.Items[0].Question.Explanation)
		}
		if res.Items[1].Question.Kind != KindMultiSelect || *res.Items[1].Question.Scoring != ScoringPartial {
			t.Errorf("item 1 multi_select = %+v", res.Items[1].Question)
		}
		if res.Items[2].Question.Kind != KindTrueFalse || !*res.Items[2].Question.CorrectAnswer {
			t.Errorf("item 2 true_false = %+v", res.Items[2].Question)
		}
		if res.Items[3].Question.Kind != KindShortAnswer || len(res.Items[3].Question.AcceptedAnswers) != 2 {
			t.Errorf("item 3 short_answer = %+v", res.Items[3].Question)
		}
		if res.Items[4].Question.Kind != KindEssay {
			t.Errorf("item 4 essay = %+v", res.Items[4].Question)
		}
		if res.Items[5].Status != StatusError || res.Items[5].ErrorCode != ErrCodeUnsupportedType {
			t.Errorf("item 5 numerical = %+v", res.Items[5])
		}
		if res.Items[6].Status != StatusError || res.Items[6].ErrorCode != ErrCodeUnsupportedType {
			t.Errorf("item 6 matching = %+v", res.Items[6])
		}
	})

	t.Run("moodle xml compatibility", func(t *testing.T) {
		t.Parallel()
		res, err := Parse(FormatElgoXML, readFixture(t, "moodle.xml"))
		if err != nil {
			t.Fatalf("Parse moodle xml: %v", err)
		}
		if len(res.Items) != 6 {
			t.Fatalf("items = %d, want 6", len(res.Items))
		}
		if res.Items[0].CategoryPath != "Mathematics/Algebra" {
			t.Errorf("category = %q, want Mathematics/Algebra", res.Items[0].CategoryPath)
		}
		if res.Items[0].Question.Kind != KindMCQ || res.Items[0].Question.DefaultPoints != 2 || len(res.Items[0].Question.Tags) != 2 {
			t.Errorf("moodle mcq = %+v", res.Items[0].Question)
		}
		if res.Items[1].Question.Kind != KindMultiSelect || *res.Items[1].Question.Scoring != ScoringPartial {
			t.Errorf("moodle multi_select = %+v", res.Items[1].Question)
		}
		if res.Items[2].Question.Kind != KindTrueFalse || !*res.Items[2].Question.CorrectAnswer {
			t.Errorf("moodle true_false = %+v", res.Items[2].Question)
		}
		if res.Items[3].Question.Kind != KindShortAnswer || len(res.Items[3].Question.AcceptedAnswers) != 2 {
			t.Errorf("moodle short_answer = %+v", res.Items[3].Question)
		}
		if res.Items[4].Question.Kind != KindEssay || res.Items[4].Question.Rubric == nil {
			t.Errorf("moodle essay = %+v", res.Items[4].Question)
		}
		if res.Items[5].Status != StatusError || res.Items[5].ErrorCode != ErrCodeUnsupportedType {
			t.Errorf("moodle matching = %+v, want unsupported_type error", res.Items[5])
		}
	})

	t.Run("missing word", func(t *testing.T) {
		t.Parallel()
		res, err := Parse(FormatMissingWord, readFixture(t, "missing_word.txt"))
		if err != nil {
			t.Fatalf("Parse missing_word: %v", err)
		}
		if len(res.Items) != 2 {
			t.Fatalf("items = %d, want 2", len(res.Items))
		}
		if res.Items[0].Question.Kind != KindMCQ || !strings.Contains(res.Items[0].Question.Prompt, "___.") {
			t.Errorf("missing_word mcq = %+v", res.Items[0].Question)
		}
		if res.Items[1].Question.Kind != KindShortAnswer || len(res.Items[1].Question.AcceptedAnswers) != 2 {
			t.Errorf("missing_word short_answer = %+v", res.Items[1].Question)
		}
	})
}

func TestRoundTripAndExporters(t *testing.T) {
	t.Parallel()

	sample := []ExportQuestion{
		{
			CategoryName: "Algebra/Linear",
			Question: Question{
				Kind:            KindMCQ,
				Prompt:          "<p>What is <strong>3 + 4</strong>?</p>",
				Options:         []Option{{ID: "o1", Text: "6"}, {ID: "o2", Text: "7"}, {ID: "o3", Text: "8"}},
				CorrectOptionID: strPtr("o2"),
				Explanation:     strPtr("<p>3 + 4 equals 7.</p>"),
				DefaultPoints:   2.5,
				Tags:            []string{"math", "basic"},
			},
		},
		{
			CategoryName: "Algebra/Linear",
			Question: Question{
				Kind:             KindMultiSelect,
				Prompt:           "<p>Select primes</p>",
				Options:          []Option{{ID: "o1", Text: "2"}, {ID: "o2", Text: "3"}, {ID: "o3", Text: "4"}},
				CorrectOptionIDs: []string{"o1", "o2"},
				Scoring:          strPtr(ScoringPartial),
				DefaultPoints:    3,
				Tags:             []string{"primes"},
			},
		},
		{
			CategoryName: "Logic",
			Question: Question{
				Kind:          KindTrueFalse,
				Prompt:        "<p>Go supports goroutines.</p>",
				CorrectAnswer: boolPtr(true),
				Explanation:   strPtr("<p>Goroutines are lightweight threads.</p>"),
				DefaultPoints: 1,
				Tags:          []string{},
			},
		},
		{
			CategoryName: "Logic",
			Question: Question{
				Kind:            KindShortAnswer,
				Prompt:          "<p>Capital of Indonesia?<br>One word.</p>",
				AcceptedAnswers: []string{"Jakarta", "DKI Jakarta"},
				CaseSensitive:   boolPtr(true),
				DefaultPoints:   2,
				Tags:            []string{},
			},
		},
		{
			CategoryName: "Writing",
			Question: Question{
				Kind:          KindEssay,
				Prompt:        "<p>Compare TCP and UDP.</p>",
				Guidance:      strPtr("<p>Write at least 200 words.</p>"),
				Rubric:        strPtr("<p>5 pts reliability, 5 pts ordering.</p>"),
				Explanation:   strPtr("<p>TCP is connection-oriented; UDP is connectionless.</p>"),
				DefaultPoints: 10,
				Tags:          []string{"networking"},
			},
		},
	}

	t.Run("elgo_xml lossless round-trip", func(t *testing.T) {
		t.Parallel()
		exported, err := Export(FormatElgoXML, sample, ExportOptions{CourseTitle: "CS101"})
		if err != nil {
			t.Fatalf("Export elgo_xml: %v", err)
		}
		if exported.ExportedCount != len(sample) || exported.SkippedCount != 0 {
			t.Fatalf("exported=%d skipped=%d", exported.ExportedCount, exported.SkippedCount)
		}

		parsed, err := Parse(FormatElgoXML, exported.Content)
		if err != nil {
			t.Fatalf("Parse round-trip elgo_xml: %v", err)
		}
		if len(parsed.Items) != len(sample) {
			t.Fatalf("round-trip items = %d, want %d", len(parsed.Items), len(sample))
		}
		for i, want := range sample {
			got := parsed.Items[i].Question
			if got == nil {
				t.Fatalf("item %d failed round-trip: %+v", i, parsed.Items[i])
			}
			expected := want.Question
			expected.CategoryPath = want.CategoryName
			if !reflect.DeepEqual(*got, expected) {
				t.Errorf("item %d mismatch:\ngot:  %+v\nwant: %+v", i, *got, expected)
			}
		}
	})

	t.Run("gift round-trip all 5 types", func(t *testing.T) {
		t.Parallel()
		exported, err := Export(FormatGIFT, sample, ExportOptions{})
		if err != nil {
			t.Fatalf("Export gift: %v", err)
		}
		parsed, err := Parse(FormatGIFT, exported.Content)
		if err != nil {
			t.Fatalf("Parse round-trip gift: %v\ncontent:\n%s", err, string(exported.Content))
		}
		if len(parsed.Items) != len(sample) {
			t.Fatalf("gift round-trip items = %d, want %d", len(parsed.Items), len(sample))
		}
		for i, want := range sample {
			got := parsed.Items[i].Question
			if got == nil || got.Kind != want.Question.Kind || got.CategoryPath != want.CategoryName {
				t.Errorf("gift item %d = %+v (want kind %s cat %s)", i, parsed.Items[i], want.Question.Kind, want.CategoryName)
			}
		}
	})

	t.Run("aiken skips non-mcq cleanly", func(t *testing.T) {
		t.Parallel()
		exported, err := Export(FormatAiken, sample, ExportOptions{})
		if err != nil {
			t.Fatalf("Export aiken: %v", err)
		}
		if exported.ExportedCount != 1 || exported.SkippedCount != 4 {
			t.Fatalf("aiken exported=%d skipped=%d, want 1 and 4", exported.ExportedCount, exported.SkippedCount)
		}
		reparsed, err := Parse(FormatAiken, exported.Content)
		if err != nil || len(reparsed.Items) != 1 || *reparsed.Items[0].Question.CorrectOptionID != "o2" {
			t.Fatalf("reparse exported aiken = %+v, %v", reparsed, err)
		}
	})

	t.Run("xhtml valid xml with and without answers", func(t *testing.T) {
		t.Parallel()
		studentSheet, err := Export(FormatXHTML, sample, ExportOptions{CourseTitle: "CS 101 <Fall>", IncludeAnswers: false})
		if err != nil {
			t.Fatalf("Export xhtml student: %v", err)
		}
		if strings.Contains(string(studentSheet.Content), "[Correct]") || strings.Contains(string(studentSheet.Content), "Rubric:") {
			t.Errorf("student XHTML leaked answers/rubrics")
		}
		assertWellFormedXML(t, studentSheet.Content)

		answerKey, err := Export(FormatXHTML, sample, ExportOptions{CourseTitle: "CS 101", IncludeAnswers: true})
		if err != nil {
			t.Fatalf("Export xhtml key: %v", err)
		}
		if !strings.Contains(string(answerKey.Content), "[Correct]") || !strings.Contains(string(answerKey.Content), "Explanation:") {
			t.Errorf("answer key XHTML missing answers or explanation")
		}
		assertWellFormedXML(t, answerKey.Content)
	})
}

func assertWellFormedXML(t *testing.T, raw []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	for {
		_, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatalf("XHTML is not well-formed XML: %v\n%s", err, string(raw))
		}
	}
}

func TestSecurityRejections(t *testing.T) {
	t.Parallel()

	t.Run("rejects XXE DOCTYPE and ENTITY in elgo_xml and blackboard", func(t *testing.T) {
		t.Parallel()
		xxe := []byte(`<?xml version="1.0"?><!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><quiz><question type="truefalse"><questiontext><text>&xxe;</text></questiontext></question></quiz>`)
		for _, format := range []string{FormatElgoXML, FormatBlackboard} {
			_, err := Parse(format, xxe)
			fe, ok := IsFileError(err)
			if !ok || fe.Code != ErrCodeUnsupportedXML {
				t.Errorf("%s XXE err = %v, want %s", format, err, ErrCodeUnsupportedXML)
			}
		}

		billionLaughs := []byte(`<?xml version="1.0"?><!DOCTYPE lolz [<!ENTITY lol "lol"><!ENTITY lol2 "&lol;&lol;">]><elgoquiz version="1"></elgoquiz>`)
		_, err := Parse(FormatElgoXML, billionLaughs)
		fe, ok := IsFileError(err)
		if !ok || fe.Code != ErrCodeUnsupportedXML {
			t.Errorf("billion laughs err = %v, want %s", err, ErrCodeUnsupportedXML)
		}
	})

	t.Run("rejects oversize file and >500 items", func(t *testing.T) {
		t.Parallel()
		huge := bytes.Repeat([]byte("a"), MaxImportSize+1)
		_, err := Parse(FormatAiken, huge)
		if fe, ok := IsFileError(err); !ok || fe.Code != ErrCodeFileTooLarge {
			t.Errorf("oversize err = %v, want %s", err, ErrCodeFileTooLarge)
		}

		var many bytes.Buffer
		for range MaxImportItems + 1 {
			many.WriteString("Question?\nA. Yes\nB. No\nANSWER: A\n\n")
		}
		_, err = Parse(FormatAiken, many.Bytes())
		if fe, ok := IsFileError(err); !ok || fe.Code != ErrCodeTooManyItems {
			t.Errorf("too many items err = %v, want %s", err, ErrCodeTooManyItems)
		}
	})

	t.Run("rejects ZIP traversal and ZIP bomb in blackboard package", func(t *testing.T) {
		t.Parallel()
		// 1. Zip-slip traversal
		var slipBuf bytes.Buffer
		zw := zip.NewWriter(&slipBuf)
		w, err := zw.Create("../../etc/passwd.xml")
		if err != nil {
			t.Fatalf("create slip entry: %v", err)
		}
		if _, err = w.Write([]byte("<POOL></POOL>")); err != nil {
			t.Fatalf("write slip entry: %v", err)
		}
		if err = zw.Close(); err != nil {
			t.Fatalf("close slip zip: %v", err)
		}

		_, err = Parse(FormatBlackboard, slipBuf.Bytes())
		if fe, ok := IsFileError(err); !ok || fe.Code != ErrCodeUnsafeZip {
			t.Errorf("zip-slip err = %v, want %s", err, ErrCodeUnsafeZip)
		}

		// 2. Zip bomb (highly compressible 2 MiB zeros -> ratio >> 100:1)
		var bombBuf bytes.Buffer
		bw := zip.NewWriter(&bombBuf)
		fw, err := bw.Create("res00001.dat")
		if err != nil {
			t.Fatalf("create bomb entry: %v", err)
		}
		if _, err = fw.Write(bytes.Repeat([]byte("0"), 2<<20)); err != nil {
			t.Fatalf("write bomb entry: %v", err)
		}
		if err = bw.Close(); err != nil {
			t.Fatalf("close bomb zip: %v", err)
		}

		_, err = Parse(FormatBlackboard, bombBuf.Bytes())
		if fe, ok := IsFileError(err); !ok || fe.Code != ErrCodeUnsafeZip {
			t.Errorf("zip-bomb err = %v, want %s", err, ErrCodeUnsafeZip)
		}
	})

	t.Run("strips script tags and drops svg/external images with warning", func(t *testing.T) {
		t.Parallel()
		payload := []byte(`<elgoquiz version="1">
  <question type="true_false">
    <prompt>&lt;p&gt;Look &lt;img src="https://evil.example/x.png" onerror="alert(1)"&gt;&lt;svg onload="alert(2)"&gt;&lt;/svg&gt;&lt;/p&gt;&lt;script&gt;alert(3)&lt;/script&gt;</prompt>
    <correct_answer>true</correct_answer>
  </question>
</elgoquiz>`)
		res, err := Parse(FormatElgoXML, payload)
		if err != nil {
			t.Fatalf("Parse xss xml: %v", err)
		}
		item := res.Items[0]
		if item.Status != StatusWarning || item.ErrorCode != ErrCodeDroppedMedia {
			t.Errorf("item status = %s (%s), want warning/%s", item.Status, item.ErrorCode, ErrCodeDroppedMedia)
		}
		p := item.Question.Prompt
		if strings.Contains(p, "<script") || strings.Contains(p, "onerror") || strings.Contains(p, "<svg") || strings.Contains(p, "evil.example") {
			t.Errorf("prompt retained unsafe content: %q", p)
		}
	})
}
