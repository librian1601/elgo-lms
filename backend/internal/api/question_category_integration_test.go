package api

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

func questionCategoryPath(courseID uuid.UUID, rest ...string) string {
	return coursePath(courseID, append([]string{"question-categories"}, rest...)...)
}

func TestQuestionCategoriesHierarchyCycleAndSafeDelete(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	other := newQuizClassroom(t, it)

	// Listing categories auto-creates the deterministic Default root category.
	initial := decode[generated.QuestionCategoryList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   questionCategoryPath(c.course.Id),
		token:  c.teacher.token,
	}))
	if len(initial.Items) != 1 || !initial.Items[0].IsDefault || initial.Items[0].Name != "Default" {
		t.Fatalf("expected 1 Default category, got %+v", initial.Items)
	}
	defaultCat := initial.Items[0]

	// Creating a question without category_id automatically assigns it to Default.
	qDefault := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Auto-default question", true))
	if qDefault.CategoryId == nil || *qDefault.CategoryId != defaultCat.Id {
		t.Fatalf("question category_id = %v, want default %s", qDefault.CategoryId, defaultCat.Id)
	}

	// Build a 3-level hierarchy: Algebra -> Linear Algebra -> Matrices, plus Geometry.
	algebra := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   questionCategoryPath(c.course.Id),
		token:  c.teacher.token,
		body: map[string]any{
			"name":        "Algebra",
			"description": `<p>Core algebra</p><script>alert(1)</script>`,
			"position":    1,
		},
	}))
	if strings.Contains(algebra.Description, "<script") || !strings.Contains(algebra.Description, "Core algebra") {
		t.Fatalf("category description not sanitized properly: %q", algebra.Description)
	}

	// Duplicate sibling name (case-insensitive) is rejected with 409 Conflict.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost,
		path:   questionCategoryPath(c.course.Id),
		token:  c.teacher.token,
		body:   map[string]any{"name": "  algebra  "},
	}), quiz.CodeQuestionCategoryNameTaken)

	linear := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   questionCategoryPath(c.course.Id),
		token:  c.teacher.token,
		body:   map[string]any{"name": "Linear Algebra", "parent_id": algebra.Id, "position": 1},
	}))
	matrices := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   questionCategoryPath(c.course.Id),
		token:  c.teacher.token,
		body:   map[string]any{"name": "Matrices", "parent_id": linear.Id, "position": 1},
	}))
	geometry := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   questionCategoryPath(c.course.Id),
		token:  c.teacher.token,
		body:   map[string]any{"name": "Geometry", "position": 2},
	}))

	// Anti-cycle & cross-course protections on PATCH.
	otherCats := decode[generated.QuestionCategoryList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   questionCategoryPath(other.course.Id),
		token:  other.teacher.token,
	}))
	otherDefaultID := otherCats.Items[0].Id

	// Self-parent rejected.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch,
		path:   questionCategoryPath(c.course.Id, algebra.Id.String()),
		token:  c.teacher.token,
		body:   map[string]any{"parent_id": algebra.Id},
	})
	// Direct child cycle rejected.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch,
		path:   questionCategoryPath(c.course.Id, algebra.Id.String()),
		token:  c.teacher.token,
		body:   map[string]any{"parent_id": linear.Id},
	})
	// Grandchild cycle rejected.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch,
		path:   questionCategoryPath(c.course.Id, algebra.Id.String()),
		token:  c.teacher.token,
		body:   map[string]any{"parent_id": matrices.Id},
	})
	// Cross-course parent rejected.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch,
		path:   questionCategoryPath(c.course.Id, geometry.Id.String()),
		token:  c.teacher.token,
		body:   map[string]any{"parent_id": otherDefaultID},
	})
	// Default category cannot be moved under another category.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch,
		path:   questionCategoryPath(c.course.Id, defaultCat.Id.String()),
		token:  c.teacher.token,
		body:   map[string]any{"parent_id": algebra.Id},
	})

	// Place questions at each level to verify filtering and counts.
	qAlg := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		CategoryId: &algebra.Id,
		Kind:       generated.QuestionKindTrueFalse,
		Prompt:     "Algebra root question",
		Payload:    generated.QuestionPayload{CorrectAnswer: refOf(true)},
	})
	qLin := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		CategoryId: &linear.Id,
		Kind:       generated.QuestionKindTrueFalse,
		Prompt:     "Linear algebra question",
		Payload:    generated.QuestionPayload{CorrectAnswer: refOf(true)},
	})
	qMat := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		CategoryId: &matrices.Id,
		Kind:       generated.QuestionKindTrueFalse,
		Prompt:     "Matrices question",
		Payload:    generated.QuestionPayload{CorrectAnswer: refOf(false)},
	})
	qGeo := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		CategoryId: &geometry.Id,
		Kind:       generated.QuestionKindTrueFalse,
		Prompt:     "Geometry question",
		Payload:    generated.QuestionPayload{CorrectAnswer: refOf(true)},
	})

	// Direct filter returns only Algebra's own question.
	directList := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   coursePath(c.course.Id, "questions") + "?category_id=" + algebra.Id.String(),
		token:  c.teacher.token,
	}))
	if directList.Total != 1 || len(directList.Items) != 1 || directList.Items[0].Id != qAlg.Id {
		t.Fatalf("direct category filter returned %d items (total %d), want only qAlg", len(directList.Items), directList.Total)
	}

	// Recursive filter with include_subcategories=true returns Algebra + Linear + Matrices (3 questions).
	treeList := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   coursePath(c.course.Id, "questions") + "?category_id=" + algebra.Id.String() + "&include_subcategories=true",
		token:  c.teacher.token,
	}))
	if treeList.Total != 3 || len(treeList.Items) != 3 {
		t.Fatalf("recursive category filter total = %d, want 3", treeList.Total)
	}
	gotIDs := map[uuid.UUID]bool{}
	for _, item := range treeList.Items {
		gotIDs[item.Id] = true
	}
	for _, want := range []uuid.UUID{qAlg.Id, qLin.Id, qMat.Id} {
		if !gotIDs[want] {
			t.Errorf("missing expected question %s in subtree result", want)
		}
	}
	if gotIDs[qGeo.Id] || gotIDs[qDefault.Id] {
		t.Errorf("subtree filter leaked questions from outside Algebra subtree")
	}

	// Unknown category_id with include_subcategories=true must return 0 (never all questions).
	unknownList := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   coursePath(c.course.Id, "questions") + "?category_id=" + uuid.NewString() + "&include_subcategories=true",
		token:  c.teacher.token,
	}))
	if unknownList.Total != 0 || len(unknownList.Items) != 0 {
		t.Fatalf("unknown category_id returned %d questions, want 0", unknownList.Total)
	}

	// Deleting Default category is refused with 409.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete,
		path:   questionCategoryPath(c.course.Id, defaultCat.Id.String()),
		token:  c.teacher.token,
	}), quiz.CodeQuestionCategoryDefault)

	// Deleting non-empty Algebra without move_to_category_id is refused with 409.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete,
		path:   questionCategoryPath(c.course.Id, algebra.Id.String()),
		token:  c.teacher.token,
	}), quiz.CodeQuestionCategoryNotEmpty)

	// Deleting Algebra with a descendant target (linear) is refused (would cycle subcategories).
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodDelete,
		path:   questionCategoryPath(c.course.Id, algebra.Id.String()) + "?move_to_category_id=" + linear.Id.String(),
		token:  c.teacher.token,
	})

	// Deleting Algebra with move_to_category_id=geometry atomically migrates qAlg and reparents Linear Algebra.
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete,
		path:   questionCategoryPath(c.course.Id, algebra.Id.String()) + "?move_to_category_id=" + url.QueryEscape(geometry.Id.String()),
		token:  c.teacher.token,
	})

	// Verify qAlg is NOT deleted and now lives in geometry!
	reloadedAlg := decode[generated.Question](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   questionPath(qAlg.Id),
		token:  c.teacher.token,
	}))
	if reloadedAlg.CategoryId == nil || *reloadedAlg.CategoryId != geometry.Id {
		t.Fatalf("qAlg category after delete = %v, want geometry %s", reloadedAlg.CategoryId, geometry.Id)
	}

	// Verify Linear Algebra was reparented under Geometry and counts are accurate.
	catsAfter := decode[generated.QuestionCategoryList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   questionCategoryPath(c.course.Id),
		token:  c.teacher.token,
	}))
	byID := map[uuid.UUID]generated.QuestionCategory{}
	for _, cat := range catsAfter.Items {
		byID[cat.Id] = cat
	}
	if _, exists := byID[algebra.Id]; exists {
		t.Fatalf("deleted category Algebra still listed")
	}
	if got := byID[geometry.Id].QuestionCount; got != 2 {
		t.Errorf("Geometry question_count = %d, want 2 (qGeo + migrated qAlg)", got)
	}
	if byID[linear.Id].ParentId == nil || *byID[linear.Id].ParentId != geometry.Id {
		t.Errorf("Linear Algebra parent_id = %v, want geometry %s", byID[linear.Id].ParentId, geometry.Id)
	}
}

func TestBulkMoveQuestionsRichTextAndRBAC(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	other := newQuizClassroom(t, it)

	// Student is forbidden on all question category & bulk move routes.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet,
		path:   questionCategoryPath(c.course.Id),
		token:  c.student.token,
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost,
		path:   questionCategoryPath(c.course.Id),
		token:  c.student.token,
		body:   map[string]any{"name": "Hack"},
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "questions", "move"),
		token:  c.student.token,
		body:   map[string]any{"question_ids": []uuid.UUID{uuid.New()}, "target_category_id": uuid.New()},
	})

	target := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   questionCategoryPath(c.course.Id),
		token:  c.teacher.token,
		body:   map[string]any{"name": "Midterm Pool"},
	}))

	// Create rich-text question with XSS payload + safe course media image + rich explanation.
	mediaSrc := "/api/v1/course-media/" + uuid.NewString() + ".webp"
	q1 := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		Kind:   generated.QuestionKindMcq,
		Prompt: `<p>What is shown in <img src="` + mediaSrc + `" alt="chart" onerror="alert(1)"></p><script>alert(1)</script>`,
		Payload: generated.QuestionPayload{
			Options:         choices("a", "b"),
			CorrectOptionId: refOf("a"),
			Explanation:     refOf(`<p>Option A is <em>correct</em>.</p><script>bad()</script>`),
		},
	})
	if strings.Contains(q1.Prompt, "<script") || strings.Contains(q1.Prompt, "onerror") {
		t.Fatalf("stored question prompt retained XSS: %q", q1.Prompt)
	}
	if !strings.Contains(q1.Prompt, mediaSrc) {
		t.Fatalf("stored question prompt dropped safe inline image %q: %q", mediaSrc, q1.Prompt)
	}
	if q1.Payload.Explanation == nil || strings.Contains(*q1.Payload.Explanation, "<script") || !strings.Contains(*q1.Payload.Explanation, "<em>correct</em>") {
		t.Fatalf("stored explanation not sanitized cleanly: %v", q1.Payload.Explanation)
	}

	// Pure XSS prompt rejected with 400.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "questions"),
		token:  c.teacher.token,
		body:   trueFalse(`<script>alert('only xss')</script>`, true),
	})

	q2 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Second question", false))
	qOther := it.newQuestion(t, other.teacher.token, other.course.Id, trueFalse("Foreign course question", true))

	// Cross-course bulk move must fail atomically (neither q1 nor qOther moved).
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "questions", "move"),
		token:  c.teacher.token,
		body: map[string]any{
			"question_ids":       []uuid.UUID{q1.Id, qOther.Id},
			"target_category_id": target.Id,
		},
	})
	q1Check := decode[generated.Question](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   questionPath(q1.Id),
		token:  c.teacher.token,
	}))
	if q1Check.CategoryId != nil && *q1Check.CategoryId == target.Id {
		t.Fatalf("q1 was moved despite cross-course atomic rejection")
	}

	// Valid bulk move succeeds and moves both q1 and q2 to target.
	moved := decode[generated.MoveQuestionsResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "questions", "move"),
		token:  c.teacher.token,
		body: map[string]any{
			"question_ids":       []uuid.UUID{q1.Id, q2.Id},
			"target_category_id": target.Id,
		},
	}))
	if moved.MovedCount != 2 || moved.TargetCategoryId != target.Id {
		t.Fatalf("move response = %+v, want moved_count=2 target=%s", moved, target.Id)
	}

	// Verify target category now holds both questions.
	inTarget := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   coursePath(c.course.Id, "questions") + "?category_id=" + target.Id.String(),
		token:  c.teacher.token,
	}))
	if inTarget.Total != 2 {
		t.Fatalf("target category total = %d, want 2", inTarget.Total)
	}
}
