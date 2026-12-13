package api

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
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
