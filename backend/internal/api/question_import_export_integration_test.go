package api

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz/qformat"
)

func readQFormatFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "modules", "quiz", "qformat", "testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return raw
}

func (it *integration) uploadQuestionImport(
	t *testing.T,
	wantStatus int,
	token, path, filename string,
	content []byte,
	fields map[string]string,
) reply {
	t.Helper()
	res := it.upload(t, token, path, filename, content, fields)
	if res.status != wantStatus {
		t.Fatalf("POST %s (%s) = %d %s, want %d", path, filename, res.status, res.body, wantStatus)
	}
	return res
}

func TestQuestionImportDryRunExecuteAndCategories(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	previewPath := coursePath(c.course.Id, "questions", "import", "preview")
	executePath := coursePath(c.course.Id, "questions", "import")

	moodleXML := readQFormatFixture(t, "moodle.xml")

	// 1. Dry-run preview with use_file_categories=true must write ZERO questions or categories.
	preview := decode[generated.QuestionImportPreviewResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, previewPath, "moodle.xml", moodleXML,
		map[string]string{"format": "elgo_xml", "use_file_categories": "true"},
	))
	if preview.TotalItems != 6 || preview.ValidItems != 5 || preview.ErrorItems != 1 {
		t.Fatalf("preview counts = total:%d valid:%d warn:%d err:%d, want 6/5/0/1",
			preview.TotalItems, preview.ValidItems, preview.WarningItems, preview.ErrorItems)
	}
	if len(preview.CategoriesToCreate) != 2 {
		t.Fatalf("categories_to_create = %v, want [Mathematics, Mathematics / Algebra]", preview.CategoriesToCreate)
	}

	var dbQuestions, dbCategories int64
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM questions WHERE course_id = $1", c.course.Id).Scan(&dbQuestions); err != nil {
		t.Fatalf("count questions: %v", err)
	}
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM question_categories WHERE course_id = $1", c.course.Id).Scan(&dbCategories); err != nil {
		t.Fatalf("count categories: %v", err)
	}
	if dbQuestions != 0 || dbCategories != 0 {
		t.Fatalf("dry-run preview mutated database: questions=%d categories=%d", dbQuestions, dbCategories)
	}

	// 2. Execute import with use_file_categories=true creates categories idempotently and 5 questions (1 skipped).
	executed := decode[generated.QuestionImportExecuteResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, executePath, "moodle.xml", moodleXML,
		map[string]string{"format": "elgo_xml", "use_file_categories": "true"},
	))
	if executed.CreatedCount != 5 || executed.SkippedCount != 1 || executed.FailedCount != 0 {
		t.Fatalf("execute counts = created:%d skipped:%d failed:%d, want 5/1/0",
			executed.CreatedCount, executed.SkippedCount, executed.FailedCount)
	}
	if len(executed.CreatedCategories) != 2 {
		t.Fatalf("created_categories = %d, want 2", len(executed.CreatedCategories))
	}

	// Re-importing with use_file_categories=true reuses existing categories without duplicates.
	executedAgain := decode[generated.QuestionImportExecuteResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, executePath, "moodle.xml", moodleXML,
		map[string]string{"format": "elgo_xml", "use_file_categories": "true"},
	))
	if len(executedAgain.CreatedCategories) != 0 {
		t.Fatalf("re-import created duplicate categories: %+v", executedAgain.CreatedCategories)
	}

	// 3. Import into an explicitly chosen category (Aiken, Blackboard, GIFT, Missing Word).
	customCat := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   questionCategoryPath(c.course.Id),
		token:  c.teacher.token,
		body:   map[string]any{"name": "Imported Pack"},
	}))

	aikenRes := decode[generated.QuestionImportExecuteResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, executePath, "aiken.txt", readQFormatFixture(t, "aiken.txt"),
		map[string]string{"format": "aiken", "category_id": customCat.Id.String()},
	))
	if aikenRes.CreatedCount != 2 {
		t.Fatalf("aiken created = %d, want 2", aikenRes.CreatedCount)
	}

	mwRes := decode[generated.QuestionImportExecuteResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, executePath, "missing_word.txt", readQFormatFixture(t, "missing_word.txt"),
		map[string]string{"format": "missing_word", "category_id": customCat.Id.String()},
	))
	if mwRes.CreatedCount != 2 {
		t.Fatalf("missing_word created = %d, want 2", mwRes.CreatedCount)
	}

	inCustom := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   coursePath(c.course.Id, "questions") + "?category_id=" + customCat.Id.String(),
		token:  c.teacher.token,
	}))
	if inCustom.Total != 4 {
		t.Fatalf("custom category total = %d, want 4", inCustom.Total)
	}
}

func TestQuestionExportFourFormatsAndRoundTrip(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	src := newQuizClassroom(t, it)
	dst := newQuizClassroom(t, it)

	// Import Moodle XML into src (creates 5 diverse questions under Mathematics / Algebra).
	it.uploadQuestionImport(
		t, http.StatusOK, src.teacher.token, coursePath(src.course.Id, "questions", "import"),
		"moodle.xml", readQFormatFixture(t, "moodle.xml"),
		map[string]string{"format": "elgo_xml", "use_file_categories": "true"},
	)

	exportPath := coursePath(src.course.Id, "questions", "export")

	// 1. Export ELGO XML and verify safe download headers + lossless round-trip into dst.
	xmlRes := it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   exportPath + "?format=elgo_xml",
		token:  src.teacher.token,
	})
	assertSafeExportHeaders(t, xmlRes, "application/xml", "5", "0")

	roundTrip := decode[generated.QuestionImportExecuteResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, dst.teacher.token, coursePath(dst.course.Id, "questions", "import"),
		"exported.xml", xmlRes.body,
		map[string]string{"format": "elgo_xml", "use_file_categories": "true"},
	))
	if roundTrip.CreatedCount != 5 || roundTrip.FailedCount != 0 || roundTrip.SkippedCount != 0 {
		t.Fatalf("elgo_xml round-trip = %+v, want 5 created", roundTrip)
	}

	// 2. Export GIFT.
	giftRes := it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   exportPath + "?format=gift",
		token:  src.teacher.token,
	})
	assertSafeExportHeaders(t, giftRes, "text/plain", "5", "0")
	if !strings.Contains(string(giftRes.body), "$CATEGORY: Mathematics/Algebra") {
		t.Errorf("GIFT export missing $CATEGORY directive: %s", string(giftRes.body))
	}

	// 3. Export Aiken (exports 1 single-choice MCQ, skips 4 non-MCQ cleanly).
	aikenRes := it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   exportPath + "?format=aiken",
		token:  src.teacher.token,
	})
	assertSafeExportHeaders(t, aikenRes, "text/plain", "1", "4")
	if !strings.Contains(string(aikenRes.body), "ANSWER: A") {
		t.Errorf("Aiken export missing ANSWER line: %s", string(aikenRes.body))
	}

	// 4. Export XHTML without answers vs with answers.
	xhtmlStudent := it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   exportPath + "?format=xhtml&include_answers=false",
		token:  src.teacher.token,
	})
	assertSafeExportHeaders(t, xhtmlStudent, "application/xhtml+xml", "5", "0")
	if strings.Contains(string(xhtmlStudent.body), "[Correct]") || strings.Contains(string(xhtmlStudent.body), "Rubric:") {
		t.Errorf("student XHTML leaked answer keys or rubrics")
	}

	xhtmlKey := it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   exportPath + "?format=xhtml&include_answers=true",
		token:  src.teacher.token,
	})
	assertSafeExportHeaders(t, xhtmlKey, "application/xhtml+xml", "5", "0")
	if !strings.Contains(string(xhtmlKey.body), "[Correct]") || !strings.Contains(string(xhtmlKey.body), "Rubric:") {
		t.Errorf("answer-key XHTML missing answers or rubric")
	}

	// 5. Category scope with include_subcategories=false vs true.
	cats := decode[generated.QuestionCategoryList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   questionCategoryPath(src.course.Id),
		token:  src.teacher.token,
	}))
	var mathID uuid.UUID
	for _, cat := range cats.Items {
		if cat.Name == "Mathematics" {
			mathID = cat.Id
			break
		}
	}
	directOnly := it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   exportPath + "?format=elgo_xml&category_id=" + mathID.String() + "&include_subcategories=false",
		token:  src.teacher.token,
	})
	if directOnly.header.Get("X-Export-Exported-Count") != "0" {
		t.Errorf("direct-only Mathematics export count = %q, want 0", directOnly.header.Get("X-Export-Exported-Count"))
	}
	withSub := it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   exportPath + "?format=elgo_xml&category_id=" + mathID.String() + "&include_subcategories=true",
		token:  src.teacher.token,
	})
	if withSub.header.Get("X-Export-Exported-Count") != "5" {
		t.Errorf("recursive Mathematics export count = %q, want 5", withSub.header.Get("X-Export-Exported-Count"))
	}
}

func TestQuestionImportExportSecurityAndRBAC(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	other := newQuizClassroom(t, it)

	previewPath := coursePath(c.course.Id, "questions", "import", "preview")
	executePath := coursePath(c.course.Id, "questions", "import")
	exportPath := coursePath(c.course.Id, "questions", "export")

	// 1. Student gets 403 Forbidden on preview, import, and export.
	aiken := readQFormatFixture(t, "aiken.txt")
	it.uploadQuestionImport(t, http.StatusForbidden, c.student.token, previewPath, "aiken.txt", aiken, map[string]string{"format": "aiken"})
	it.uploadQuestionImport(t, http.StatusForbidden, c.student.token, executePath, "aiken.txt", aiken, map[string]string{"format": "aiken"})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet,
		path:   exportPath + "?format=elgo_xml",
		token:  c.student.token,
	})

	// 2. Cross-course category_id rejected on preview, execute, and export.
	otherCats := decode[generated.QuestionCategoryList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   questionCategoryPath(other.course.Id),
		token:  other.teacher.token,
	}))
	foreignCatID := otherCats.Items[0].Id.String()

	it.uploadQuestionImport(t, http.StatusBadRequest, c.teacher.token, previewPath, "aiken.txt", aiken,
		map[string]string{"format": "aiken", "category_id": foreignCatID})
	it.uploadQuestionImport(t, http.StatusBadRequest, c.teacher.token, executePath, "aiken.txt", aiken,
		map[string]string{"format": "aiken", "category_id": foreignCatID})
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodGet,
		path:   exportPath + "?format=elgo_xml&category_id=" + foreignCatID,
		token:  c.teacher.token,
	})

	// 3. XXE upload rejected with 400 unsafe_xml.
	xxe := []byte(`<?xml version="1.0"?><!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><quiz/>`)
	wantCode(t, it.uploadQuestionImport(t, http.StatusBadRequest, c.teacher.token, previewPath, "xxe.xml", xxe,
		map[string]string{"format": "elgo_xml"}), qformat.ErrCodeUnsupportedXML)

	// 4. Oversize upload (> 5 MiB) rejected with 400 file_too_large.
	oversize := bytes.Repeat([]byte("A"), quiz.MaxImportSize+1024)
	wantCode(t, it.uploadQuestionImport(t, http.StatusBadRequest, c.teacher.token, previewPath, "huge.txt", oversize,
		map[string]string{"format": "aiken"}), qformat.ErrCodeFileTooLarge)
}

func assertSafeExportHeaders(t *testing.T, res reply, wantCTPrefix, wantExported, wantSkipped string) {
	t.Helper()
	if ct := res.header.Get("Content-Type"); !strings.HasPrefix(ct, wantCTPrefix) {
		t.Errorf("Content-Type = %q, want prefix %q", ct, wantCTPrefix)
	}
	if cd := res.header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment; filename=") {
		t.Errorf("Content-Disposition = %q, want attachment", cd)
	}
	if nosniff := res.header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", nosniff)
	}
	if cc := res.header.Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", cc)
	}
	if got := res.header.Get("X-Export-Exported-Count"); got != wantExported {
		t.Errorf("X-Export-Exported-Count = %q, want %q", got, wantExported)
	}
	if got := res.header.Get("X-Export-Skipped-Count"); got != wantSkipped {
		t.Errorf("X-Export-Skipped-Count = %q, want %q", got, wantSkipped)
	}
}

func makeIntegrationJPEGWithEXIF(t *testing.T, marker string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 20, 14))
	for y := range 14 {
		for x := range 20 {
			img.SetRGBA(x, y, color.RGBA{R: 40, G: 110, B: 90, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	src := raw.Bytes()
	payload := append([]byte("Exif\x00\x00"), []byte(marker)...)
	var out bytes.Buffer
	out.Write(src[:2])
	out.Write([]byte{0xFF, 0xE1})
	var lenBytes [2]byte
	binary.BigEndian.PutUint16(lenBytes[:], uint16(len(payload)+2)) // #nosec G115 -- tiny test payload
	out.Write(lenBytes[:])
	out.Write(payload)
	out.Write(src[2:])
	return out.Bytes()
}

func buildIntegrationZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestQuestionImportExamViewBlackboardZipEndToEnd(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	other := newQuizClassroom(t, it)

	previewPath := coursePath(c.course.Id, "questions", "import", "preview")
	executePath := coursePath(c.course.Id, "questions", "import")

	const exifSecret = "GPS_LAT_SECRET_EXAMVIEW_INTEGRATION_999"
	jpgWithEXIF := makeIntegrationJPEGWithEXIF(t, exifSecret)
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><rect width="10" height="10"/></svg>`)

	// Build a 128-entry ExamView ZIP:
	// - imsmanifest.xml
	// - res00000.dat containing 21 MCQ questions:
	//   * Q1..Q20 reference 6 unique images each (1 prompt + 5 formula options = 120 images)
	//   * Q21 reuses mc001-1.jpg (testing deduplication), references 5 extra option images (125 images)
	//     and also references a bundled evil.svg (126th media entry, rejected with warning).
	// Total ZIP entries: 1 + 1 + 125 jpg + 1 svg = 128 entries.
	files := map[string][]byte{
		"imsmanifest.xml":           []byte(`<?xml version="1.0" encoding="UTF-8"?><manifest identifier="m1"/>`),
		"res00000/ppg/bad/evil.svg": svgBytes,
	}
	var itemsXML strings.Builder
	for q := 1; q <= 20; q++ {
		promptPath := fmt.Sprintf("ppg/examview/10_MATH/mc%03d-1.jpg", q)
		files["res00000/"+promptPath] = jpgWithEXIF
		var optPaths [5]string
		for k := range 5 {
			optPaths[k] = fmt.Sprintf("ppg/examview/10_MATH/mc%03d-%d.jpg", q, k+2)
			files["res00000/"+optPaths[k]] = jpgWithEXIF
		}
		fmt.Fprintf(&itemsXML, `
      <item title="MC %03d">
        <itemmetadata><bbmd_questiontype>Multiple Choice</bbmd_questiontype><qmd_absolutescore_max>2.00</qmd_absolutescore_max></itemmetadata>
        <presentation>
          <flow class="Block">
            <flow class="QUESTION_BLOCK">
              <flow class="FORMATTED_TEXT_BLOCK">
                <material><mat_extension><mat_formattedtext type="HTML">&lt;p&gt;Soal %d &lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;&lt;/p&gt;</mat_formattedtext></mat_extension></material>
              </flow>
            </flow>
            <flow class="RESPONSE_BLOCK">
              <response_lid ident="resp">
                <render_choice>
                  <flow_label>
                    <response_label ident="A"><flow_mat><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                    <response_label ident="B"><flow_mat><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                    <response_label ident="C"><flow_mat><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                    <response_label ident="D"><flow_mat><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                    <response_label ident="E"><flow_mat><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                  </flow_label>
                </render_choice>
              </response_lid>
            </flow>
          </flow>
        </presentation>
        <resprocessing>
          <respcondition title="correct"><conditionvar><varequal>C</varequal></conditionvar><setvar>SCORE.max</setvar></respcondition>
        </resprocessing>
      </item>`, q, q, promptPath, optPaths[0], optPaths[1], optPaths[2], optPaths[3], optPaths[4])
	}
	// Q21: reuses mc001-1.jpg + 5 new option images + 1 bundled evil.svg (rejected).
	var q21Opts [5]string
	for k := range 5 {
		q21Opts[k] = fmt.Sprintf("ppg/examview/10_MATH/mc021-%d.jpg", k+2)
		files["res00000/"+q21Opts[k]] = jpgWithEXIF
	}
	fmt.Fprintf(&itemsXML, `
      <item title="MC 021">
        <itemmetadata><bbmd_questiontype>Multiple Choice</bbmd_questiontype></itemmetadata>
        <presentation>
          <flow class="Block">
            <flow class="QUESTION_BLOCK">
              <flow class="FORMATTED_TEXT_BLOCK">
                <material><mat_extension><mat_formattedtext type="HTML">&lt;p&gt;Soal 21 &lt;img src="@X@EmbeddedFile.requestUrlStub@X@ppg/examview/10_MATH/mc001-1.jpg" /&gt; &lt;img src="@X@EmbeddedFile.requestUrlStub@X@ppg/bad/evil.svg" /&gt;&lt;/p&gt;</mat_formattedtext></mat_extension></material>
              </flow>
            </flow>
            <flow class="RESPONSE_BLOCK">
              <response_lid ident="resp">
                <render_choice>
                  <flow_label>
                    <response_label ident="A"><flow_mat><material><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></material></flow_mat></response_label>
                    <response_label ident="B"><flow_mat><material><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></material></flow_mat></response_label>
                    <response_label ident="C"><flow_mat><material><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></material></flow_mat></response_label>
                    <response_label ident="D"><flow_mat><material><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></material></flow_mat></response_label>
                    <response_label ident="E"><flow_mat><material><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></material></flow_mat></response_label>
                  </flow_label>
                </render_choice>
              </response_lid>
            </flow>
          </flow>
        </presentation>
        <resprocessing>
          <respcondition title="correct"><conditionvar><varequal>A</varequal></conditionvar><setvar>SCORE.max</setvar></respcondition>
        </resprocessing>
      </item>`, q21Opts[0], q21Opts[1], q21Opts[2], q21Opts[3], q21Opts[4])

	files["res00000.dat"] = []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<questestinterop><assessment title="10 MATH"><section>%s</section></assessment></questestinterop>`, itemsXML.String()))

	if len(files) != 128 {
		t.Fatalf("zip file count = %d, want 128", len(files))
	}
	examViewZip := buildIntegrationZip(t, files)

	// 1. Dry-run preview: 20 valid + 1 warning (svg), 125 unique valid bundled images, ZERO DB/media writes.
	preview := decode[generated.QuestionImportPreviewResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, previewPath, "10 MATH.zip", examViewZip,
		map[string]string{"format": "blackboard"},
	))
	if preview.TotalItems != 21 || preview.ValidItems != 20 || preview.WarningItems != 1 || preview.ErrorItems != 0 {
		t.Fatalf("preview counts = total:%d valid:%d warn:%d err:%d, want 21/20/1/0",
			preview.TotalItems, preview.ValidItems, preview.WarningItems, preview.ErrorItems)
	}
	if preview.BundledMediaCount == nil || *preview.BundledMediaCount != 125 {
		t.Fatalf("preview bundled_media_count = %v, want 125", preview.BundledMediaCount)
	}
	if preview.Items[0].OptionsPreview == nil || len(*preview.Items[0].OptionsPreview) != 5 {
		t.Fatalf("preview item 1 options_preview = %v, want 5 options", preview.Items[0].OptionsPreview)
	}
	for _, opt := range *preview.Items[0].OptionsPreview {
		if strings.Contains(opt, "<img") {
			t.Errorf("dry-run preview leaked synthetic <img> URL: %q", opt)
		}
	}

	var dbQuestions, dbMedia int64
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM questions WHERE course_id = $1", c.course.Id).Scan(&dbQuestions); err != nil {
		t.Fatalf("count questions: %v", err)
	}
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM course_media WHERE course_id = $1", c.course.Id).Scan(&dbMedia); err != nil {
		t.Fatalf("count course_media: %v", err)
	}
	if dbQuestions != 0 || dbMedia != 0 {
		t.Fatalf("dry-run preview wrote to DB: questions=%d course_media=%d", dbQuestions, dbMedia)
	}

	// 2. Execute import: stores 125 deduplicated EXIF-stripped images + 21 questions.
	executed := decode[generated.QuestionImportExecuteResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, executePath, "10 MATH.zip", examViewZip,
		map[string]string{"format": "blackboard"},
	))
	if executed.CreatedCount != 21 || executed.FailedCount != 0 || executed.SkippedCount != 0 {
		t.Fatalf("execute counts = created:%d skipped:%d failed:%d, want 21/0/0",
			executed.CreatedCount, executed.SkippedCount, executed.FailedCount)
	}
	if executed.ImportedMediaCount == nil || *executed.ImportedMediaCount != 125 {
		t.Fatalf("imported_media_count = %v, want 125", executed.ImportedMediaCount)
	}
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM course_media WHERE course_id = $1", c.course.Id).Scan(&dbMedia); err != nil {
		t.Fatalf("count course_media after execute: %v", err)
	}
	if dbMedia != 125 {
		t.Fatalf("course_media rows = %d, want 125 (deduplicated)", dbMedia)
	}

	// 3. Inspect persisted questions: prompt and all 5 options contain canonical /api/v1/course-media/<uuid>.jpg.
	list := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   coursePath(c.course.Id, "questions") + "?limit=50",
		token:  c.teacher.token,
	}))
	if list.Total != 21 {
		t.Fatalf("persisted question count = %d, want 21", list.Total)
	}

	mediaURLRe := regexp.MustCompile(`/api/v1/course-media/[0-9a-f-]{36}\.jpg`)
	var sampleMediaURLs []string
	for _, q := range list.Items {
		if strings.Contains(q.Prompt, "@X@EmbeddedFile") || strings.Contains(q.Prompt, "evil.svg") {
			t.Fatalf("question prompt retained raw/unsafe ref: %s", q.Prompt)
		}
		promptURL := mediaURLRe.FindString(q.Prompt)
		if promptURL == "" {
			t.Fatalf("question prompt missing canonical course-media URL: %s", q.Prompt)
		}
		if len(sampleMediaURLs) < 2 {
			sampleMediaURLs = append(sampleMediaURLs, promptURL)
		}
		if q.Payload.Options == nil || len(*q.Payload.Options) != 5 {
			t.Fatalf("question options = %v, want 5", q.Payload.Options)
		}
		for _, opt := range *q.Payload.Options {
			optURL := mediaURLRe.FindString(opt.Text)
			if optURL == "" {
				t.Fatalf("option missing canonical course-media URL: %q", opt.Text)
			}
			if len(sampleMediaURLs) < 4 {
				sampleMediaURLs = append(sampleMediaURLs, optURL)
			}
		}
	}

	// 4. Enrolled student can fetch imported prompt & option images, EXIF is 0% remaining,
	//    while outsiders are denied (403) and anonymous callers receive 404.
	for _, urlPath := range sampleMediaURLs {
		studentRes := it.expect(t, http.StatusOK, call{
			method: http.MethodGet,
			path:   urlPath,
			token:  c.student.token,
		})
		if ct := studentRes.header.Get("Content-Type"); ct != "image/jpeg" {
			t.Errorf("GET %s Content-Type = %q, want image/jpeg", urlPath, ct)
		}
		if bytes.Contains(studentRes.body, []byte(exifSecret)) {
			t.Errorf("GET %s still contains EXIF secret marker!", urlPath)
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(studentRes.body))
		if err != nil || format != "jpeg" || cfg.Width != 20 || cfg.Height != 14 {
			t.Errorf("GET %s decoded config = %dx%d %q (err=%v), want 20x14 jpeg", urlPath, cfg.Width, cfg.Height, format, err)
		}
		it.expect(t, http.StatusForbidden, call{
			method: http.MethodGet,
			path:   urlPath,
			token:  other.student.token,
		})
		it.expect(t, http.StatusNotFound, call{
			method: http.MethodGet,
			path:   urlPath,
		})
	}

	// 5. Security rejections through HTTP endpoint: traversal -> unsafe_zip, >2000 entries -> zip_too_many_entries.
	traversalZip := buildIntegrationZip(t, map[string][]byte{
		"../escape.dat": []byte("MC\tQ\tA\tcorrect\tB\tincorrect\n"),
	})
	wantCode(t, it.uploadQuestionImport(t, http.StatusBadRequest, c.teacher.token, previewPath, "bad.zip", traversalZip,
		map[string]string{"format": "blackboard"}), qformat.ErrCodeUnsafeZip)

	tooMany := make(map[string][]byte, 2002)
	tooMany["res00000.dat"] = []byte("MC\tQ\tA\tcorrect\tB\tincorrect\n")
	for i := range 2001 {
		tooMany[fmt.Sprintf("d/%04d.txt", i)] = []byte("x")
	}
	wantCode(t, it.uploadQuestionImport(t, http.StatusBadRequest, c.teacher.token, previewPath, "many.zip", buildIntegrationZip(t, tooMany),
		map[string]string{"format": "blackboard"}), qformat.ErrCodeZipTooManyEntries)
}

// TestQuestionImportExamViewPointsAndExplanation covers the legacy <POOL>
// packages ExamView writes: points on the question list, and the rationale
// repeated as the feedback for a correct and for an incorrect answer.
func TestQuestionImportExamViewPointsAndExplanation(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	other := newQuizClassroom(t, it)
	previewPath := coursePath(c.course.Id, "questions", "import", "preview")
	executePath := coursePath(c.course.Id, "questions", "import")

	const (
		exifSecret = "GPS_LAT_SECRET_RATIONALE_777"
		imageDir   = "ppg/examview/Contoh_Paket/"
	)
	question := func(id, feedback string) string {
		gradable := ""
		if feedback != "" {
			gradable = "<FEEDBACK_WHEN_CORRECT><![CDATA[" + feedback + "]]></FEEDBACK_WHEN_CORRECT>" +
				"<FEEDBACK_WHEN_INCORRECT><![CDATA[" + feedback + "]]></FEEDBACK_WHEN_INCORRECT>"
		}
		return fmt.Sprintf(`<QUESTION_MULTIPLECHOICE id='%[1]s'><BODY><TEXT><![CDATA[<p>Soal %[1]s</p>]]></TEXT></BODY>
  <ANSWER id='%[1]s_a1'><TEXT>Besaran P</TEXT></ANSWER><ANSWER id='%[1]s_a2'><TEXT>Besaran Q</TEXT></ANSWER>
  <GRADABLE>%[2]s<CORRECTANSWER answer_id='%[1]s_a2'/></GRADABLE></QUESTION_MULTIPLECHOICE>`, id, gradable)
	}
	img := func(name string) string {
		return fmt.Sprintf(`<img width="527" height="245" alt="%[1]s" src="%[2]s%[1]s" border="0">`, name, imageDir)
	}
	pool := `<?xml version="1.0" encoding="UTF-8"?><POOL><TITLE value='Contoh Paket'/><QUESTIONLIST>
<QUESTION id='q1' class='QUESTION_MULTIPLECHOICE' points='5'/><QUESTION id='q2' class='QUESTION_MULTIPLECHOICE' points='2.5'/>
<QUESTION id='q3' class='QUESTION_MULTIPLECHOICE'/></QUESTIONLIST>` +
		question("q1", "Nilai Q lebih besar. "+img("mc003-3.jpg")) + question("q2", img("mc004-3.jpg")) + question("q3", "") + `</POOL>`
	jpg := makeIntegrationJPEGWithEXIF(t, exifSecret)
	examViewZip := buildIntegrationZip(t, map[string][]byte{
		"imsmanifest.xml":                      []byte(`<?xml version="1.0"?><manifest identifier="m1"/>`),
		"res00000.dat":                         []byte(pool),
		"res00000/" + imageDir + "mc003-3.jpg": jpg,
		"res00000/" + imageDir + "mc004-3.jpg": jpg,
	})

	wantPoints := []float64{5, 2.5, 1}
	wantPreviews := []string{"Nilai Q lebih besar. [mc003-3.jpg]", "[mc004-3.jpg]", ""}
	checkReport := func(stage string, i int, points *float64, explanation *string) {
		t.Helper()
		if points == nil || *points != wantPoints[i] {
			t.Errorf("%s item %d default_points = %v, want %v", stage, i+1, points, wantPoints[i])
		}
		got := ""
		if explanation != nil {
			got = *explanation
		}
		if got != wantPreviews[i] {
			t.Errorf("%s item %d explanation_preview = %q, want %q", stage, i+1, got, wantPreviews[i])
		}
	}
	countRows := func(table string) int64 {
		t.Helper()
		var n int64
		if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM "+table+" WHERE course_id = $1", c.course.Id).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		return n
	}

	// 1. The preview reports points and explanations, counts their images, and writes nothing.
	fields := map[string]string{"format": "blackboard"}
	preview := decode[generated.QuestionImportPreviewResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, previewPath, "contoh.zip", examViewZip, fields))
	if preview.ValidItems != 3 || preview.BundledMediaCount == nil || *preview.BundledMediaCount != 2 {
		t.Fatalf("preview = %d valid with %v images, want 3 with 2", preview.ValidItems, preview.BundledMediaCount)
	}
	for i, item := range preview.Items {
		checkReport("preview", i, item.DefaultPoints, item.ExplanationPreview)
	}
	if questions, media := countRows("questions"), countRows("course_media"); questions != 0 || media != 0 {
		t.Fatalf("preview wrote %d questions and %d images", questions, media)
	}

	// 2. The import stores the same.
	executed := decode[generated.QuestionImportExecuteResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, executePath, "contoh.zip", examViewZip, fields))
	if executed.CreatedCount != 3 || executed.ImportedMediaCount == nil || *executed.ImportedMediaCount != 2 {
		t.Fatalf("import = %d created with %v images, want 3 with 2", executed.CreatedCount, executed.ImportedMediaCount)
	}
	if media := countRows("course_media"); media != 2 {
		t.Fatalf("course_media rows = %d, want 2", media)
	}

	imageRe := regexp.MustCompile(`<img [^>]*src="(/api/v1/course-media/[0-9a-f-]{36}\.jpg)"[^>]*>`)
	for i, item := range executed.Items {
		checkReport("import", i, item.DefaultPoints, item.ExplanationPreview)
		stored := decode[generated.Question](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: "/api/v1/questions/" + item.QuestionId.String(), token: c.teacher.token,
		}))
		if stored.DefaultPoints != wantPoints[i] {
			t.Errorf("stored item %d default_points = %v, want %v", i+1, stored.DefaultPoints, wantPoints[i])
		}
		if wantPreviews[i] == "" {
			if stored.Payload.Explanation != nil {
				t.Errorf("stored item %d explanation = %q, want none", i+1, *stored.Payload.Explanation)
			}
			continue
		}
		if stored.Payload.Explanation == nil {
			t.Fatalf("stored item %d has no explanation", i+1)
		}
		images := imageRe.FindAllStringSubmatch(*stored.Payload.Explanation, -1)
		if len(images) != 1 || strings.Contains(*stored.Payload.Explanation, "ppg/examview") {
			t.Fatalf("stored item %d explanation = %q, want one course media image", i+1, *stored.Payload.Explanation)
		}

		// 3. Enrolled students can load the image, without its EXIF; others cannot.
		served := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: images[0][1], token: c.student.token})
		if served.header.Get("Content-Type") != "image/jpeg" || bytes.Contains(served.body, []byte(exifSecret)) {
			t.Errorf("explanation image: type %q, EXIF kept: %t",
				served.header.Get("Content-Type"), bytes.Contains(served.body, []byte(exifSecret)))
		}
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: images[0][1], token: other.student.token})
	}

	// 4. A format that states neither still reports 1 point and no explanation.
	aiken := decode[generated.QuestionImportPreviewResponse](t, it.uploadQuestionImport(
		t, http.StatusOK, c.teacher.token, previewPath, "aiken.txt", readQFormatFixture(t, "aiken.txt"),
		map[string]string{"format": "aiken"}))
	for _, item := range aiken.Items {
		if item.Status == generated.QuestionImportPreviewStatus(qformat.StatusError) {
			if item.DefaultPoints != nil {
				t.Errorf("aiken item %d in error reports %v points", item.ItemNumber, *item.DefaultPoints)
			}
			continue
		}
		if item.DefaultPoints == nil || *item.DefaultPoints != 1 || item.ExplanationPreview != nil {
			t.Errorf("aiken item %d = %v points, explanation %v, want 1 and none", item.ItemNumber, item.DefaultPoints, item.ExplanationPreview)
		}
	}
}
