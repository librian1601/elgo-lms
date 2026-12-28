package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/coursetransfer"
)

func courseSectionPath(courseID, sectionID uuid.UUID, rest ...string) string {
	return "/api/v1/courses/" + courseID.String() + "/sections/" + sectionID.String() + "/" + strings.Join(rest, "/")
}

func (it *integration) postMultipart(t *testing.T, token, path, filename string, fileBytes []byte, fields map[string]string) reply {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	var errs []error
	for k, v := range fields {
		errs = append(errs, w.WriteField(k, v))
	}
	if fileBytes != nil {
		part, err := w.CreateFormFile("file", filename)
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		_, err = part.Write(fileBytes)
		errs = append(errs, err)
	}
	if err := errors.Join(append(errs, w.Close())...); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, it.server.URL+path, &body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := it.server.Client().Do(req)
	if err != nil {
		t.Fatalf("postMultipart %s: %v", path, err)
	}
	raw, err := io.ReadAll(res.Body)
	if err = errors.Join(err, res.Body.Close()); err != nil {
		t.Fatalf("read response %s: %v", path, err)
	}
	return reply{status: res.StatusCode, header: res.Header, body: raw}
}

func (it *integration) listLocalStorageFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(it.uploads, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			rel, relErr := filepath.Rel(it.uploads, p)
			if relErr != nil {
				return relErr
			}
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk uploads dir: %v", err)
	}
	slices.Sort(files)
	return files
}

func (it *integration) countCourses(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM courses").Scan(&n); err != nil {
		t.Fatalf("count courses: %v", err)
	}
	return n
}

func TestIntegrationCourseCloneAndBackupRestoreRoundTrip(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)

	admin := it.member(t, "system_admin")
	teacher := it.member(t, "course_creator")
	student := it.member(t, "student")
	catSrc := it.category(t, admin.token, nil, 0)
	catDst := it.category(t, admin.token, nil, 1)

	// 1. Create source course with settings, tags, cover image, inline media,
	//    sections, varied activities (core + Wave 1–3 + Wave 4 IMSCP), question
	//    bank with hierarchy, quiz sub-tests, lesson branching jumps, completion
	//    rules/prerequisites, AND student learner data (which MUST NOT be copied).
	tagA := "tag-" + uniqueName()[:6]
	it.removeCourseTagsAfterTest(t, tagA)

	req := newCourseRequest(catSrc.Id)
	compTrue := true
	req.CompletionEnabled = &compTrue
	req.Tags = &[]string{tagA}
	srcCourse := decode[generated.Course](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses", token: teacher.token, body: req,
	}))
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "publish"), token: teacher.token,
	})

	// Upload cover image.
	coverRes := it.postMultipart(t, teacher.token, coursePath(srcCourse.Id, "image"), "cover.jpg", testJPEGBytes(t, 40, 120, 200), nil)
	if coverRes.status != http.StatusCreated {
		t.Fatalf("upload cover = %d: %s", coverRes.status, coverRes.body)
	}
	srcCoverURL := decode[generated.CourseImageUploadResponse](t, coverRes).ImageUrl

	// Upload inline course_media image.
	mediaRes := it.postMultipart(t, teacher.token, coursePath(srcCourse.Id, "media"), "diagram.jpg", testJPEGBytes(t, 200, 60, 80), nil)
	if mediaRes.status != http.StatusCreated {
		t.Fatalf("upload course_media = %d: %s", mediaRes.status, mediaRes.body)
	}
	srcMediaURL := decode[generated.CourseMediaUpload](t, mediaRes).Url

	// Update course summary referencing inline media.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(srcCourse.Id), token: teacher.token,
		body: map[string]any{"summary": `<p>Ringkasan kelas</p><img src="` + srcMediaURL + `" alt="diagram">`},
	})

	// Create 2 sections.
	sec1 := decode[generated.Section](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "sections"), token: teacher.token,
		body: map[string]any{"title": "Bab 1: Dasar", "summary": "Pengantar bab 1", "is_visible": true},
	}))
	sec2 := decode[generated.Section](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "sections"), token: teacher.token,
		body: map[string]any{"title": "Bab 2: Lanjutan", "summary": "Pengantar bab 2", "is_visible": false},
	}))

	// Enrol student + create course group + add student to group.
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "enrollments"), token: teacher.token,
		body: map[string]any{"user_id": student.ID, "role_slug": "student"},
	})
	grp := decode[generated.CourseGroup](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "groups"), token: teacher.token,
		body: map[string]any{"name": "Kelompok A"},
	}))
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "groups", grp.Id.String(), "members"), token: teacher.token,
		body: map[string]any{"user_ids": []uuid.UUID{student.ID}},
	})

	// Page activity referencing course_media.
	pageAct := decode[generated.ActivityDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec1.Id, "activities"), token: teacher.token,
		body: map[string]any{
			"kind":           "page",
			"title":          "Halaman Materi",
			"content_format": "html",
			"body":           `<p>Lihat gambar:</p><img src="` + srcMediaURL + `" alt="materi">`,
		},
	}))

	// File resource activity.
	fileRes := it.upload(t, teacher.token, courseSectionPath(srcCourse.Id, sec1.Id, "activities", "file"),
		"modul.txt", []byte("isi berkas modul"), map[string]string{"title": "Berkas Modul", "is_visible": "true"})
	if fileRes.status != http.StatusCreated {
		t.Fatalf("create file activity = %d: %s", fileRes.status, fileRes.body)
	}

	// URL resource + TextMedia.
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec1.Id, "activities"), token: teacher.token,
		body: map[string]any{"kind": "resource", "title": "Tautan Referensi", "external_url": "https://example.org/docs"},
	})
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec1.Id, "activities"), token: teacher.token,
		body: map[string]any{"kind": "text_media", "title": "Catatan", "body": `<p>Catatan <img src="` + srcMediaURL + `" alt="tm"></p>`},
	})

	// Assignment + student submission + grade (must NOT be copied).
	assignAct := decode[generated.AssignmentDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec1.Id, "assignments"), token: teacher.token,
		body: map[string]any{
			"title":           "Tugas 1",
			"instructions":    `<p>Kerjakan <img src="` + srcMediaURL + `" alt="tugas"></p>`,
			"submission_type": "text",
			"max_score":       100.0,
		},
	}))
	subReply, subErr := it.submitWork(t.Context(), student.token, assignAct.Id, handIn{text: "Jawaban siswa 1"})
	if subErr != nil || subReply.status != http.StatusOK {
		t.Fatalf("submit assignment = %d, err=%v: %s", subReply.status, subErr, subReply.body)
	}
	sub := decode[generated.Submission](t, subReply)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: "/api/v1/assignments/" + assignAct.Id.String() + "/submissions/" + sub.Id.String() + "/grade",
		token: teacher.token, body: map[string]any{"score": 90.0, "feedback": "Bagus"},
	})

	// Question bank hierarchy (parent -> child) + questions with inline media.
	parentCat := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "question-categories"), token: teacher.token,
		body: map[string]any{"name": "Aljabar", "description": "Kategori induk"},
	}))
	childCat := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "question-categories"), token: teacher.token,
		body: map[string]any{"name": "Linear", "parent_id": parentCat.Id},
	}))
	qMCQ := decode[generated.Question](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "questions"), token: teacher.token,
		body: map[string]any{
			"kind":        "mcq",
			"category_id": childCat.Id,
			"prompt":      `<p>Perhatikan gambar <img src="` + srcMediaURL + `" alt="soal"></p>`,
			"payload": map[string]any{
				"options": []map[string]any{
					{"id": "a", "text": "<p>Opsi A</p>"},
					{"id": "b", "text": "<p>Opsi B</p>"},
				},
				"correct_option_id": "a",
				"explanation":       `<p>Pembahasan <img src="` + srcMediaURL + `" alt="bahas"></p>`,
			},
			"default_points": 5.0,
		},
	}))
	qTF := it.newQuestion(t, teacher.token, srcCourse.Id, trueFalse("Bumi bulat?", true))

	// Quiz with sub-test section + fixed slots + student attempt (must NOT be copied).
	srcQuiz := decode[generated.QuizDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec1.Id, "quizzes"), token: teacher.token,
		body: generated.CreateQuizRequest{
			Title:           "Kuis Bab 1",
			Instructions:    refOf(`<p>Instruksi kuis</p>`),
			MaxAttempts:     refOf(0),
			ShowResultsMode: refOf(generated.ShowResultsImmediately),
			MaxScore:        refOf(100.0),
		},
	}))
	qSec := decode[generated.QuizSection](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: quizPath(srcQuiz.Id, "sections"), token: teacher.token,
		body: map[string]any{"title": "Subtes Verbal"},
	}))
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: quizPath(srcQuiz.Id, "questions"), token: teacher.token,
		body: map[string]any{
			"questions": []map[string]any{
				{"slot_type": "fixed", "question_id": qMCQ.Id, "points": 5.0, "page_number": 1, "section_id": qSec.Id},
				{"slot_type": "fixed", "question_id": qTF.Id, "points": 5.0, "page_number": 1, "section_id": qSec.Id},
			},
		},
	})
	srcAtt := decode[generated.Attempt](t, it.startAttempt(t, student.token, srcQuiz.Id, http.StatusCreated))
	it.save(t, student.token, srcAtt.Id, http.StatusOK,
		answerTo(qMCQ.Id, 1, generated.AnswerPayload{OptionId: refOf("a")}),
		answerTo(qTF.Id, 1, generated.AnswerPayload{Value: refOf(true)}),
	)
	it.submitAttempt(t, student.token, srcAtt.Id)

	// Wave 1–3 representative activities: Forum, Choice (in visible sec1 so student participates), Lesson, Workshop, Database.
	forumAct := decode[generated.Forum](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec1.Id, "forums"), token: teacher.token,
		body: map[string]any{"title": "Forum Diskusi", "forum_type": "general", "allow_student_threads": true},
	}))
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/forums/" + forumAct.Activity.Id.String() + "/threads", token: student.token,
		body: map[string]any{"title": "Pertanyaan siswa", "body_html": "<p>Halo pak</p>"},
	})

	choiceAct := decode[generated.Choice](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec1.Id, "choices"), token: teacher.token,
		body: map[string]any{
			"title":        "Polling Jadwal",
			"show_results": "always",
			"options":      []map[string]any{{"label": "Senin"}, {"label": "Selasa"}},
		},
	}))
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: "/api/v1/choices/" + choiceAct.Activity.Id.String() + "/response", token: student.token,
		body: map[string]any{"option_ids": []uuid.UUID{choiceAct.Options[0].Id}},
	})

	lessonAct := decode[generated.Lesson](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec2.Id, "lessons"), token: teacher.token,
		body: map[string]any{"title": "Pelajaran Bercabang", "max_score": 100.0},
	}))
	lp1 := decode[generated.LessonPage](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/lessons/" + lessonAct.Activity.Id.String() + "/pages", token: teacher.token,
		body: map[string]any{
			"kind":      "content",
			"title":     "Halaman Awal",
			"body_html": `<p>Selamat datang <img src="` + srcMediaURL + `" alt="lp1"></p>`,
			"branches":  []map[string]any{{"label": "Lanjut", "jump_type": "next_page"}},
		},
	}))
	lp2 := decode[generated.LessonPage](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/lessons/" + lessonAct.Activity.Id.String() + "/pages", token: teacher.token,
		body: map[string]any{
			"kind":      "content",
			"title":     "Halaman Akhir",
			"body_html": "<p>Selesai</p>",
			"branches":  []map[string]any{{"label": "Kembali ke awal", "jump_type": "specific_page", "jump_target_page_id": lp1.Id}},
		},
	}))
	// Update lp1 to jump specifically to lp2!
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: "/api/v1/lessons/" + lessonAct.Activity.Id.String() + "/pages/" + lp1.Id.String(), token: teacher.token,
		body: map[string]any{
			"kind":      "content",
			"title":     "Halaman Awal",
			"body_html": `<p>Selamat datang <img src="` + srcMediaURL + `" alt="lp1"></p>`,
			"branches":  []map[string]any{{"label": "Ke Halaman Akhir", "jump_type": "specific_page", "jump_target_page_id": lp2.Id}},
		},
	})

	wsAct := decode[generated.WorkshopDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec2.Id, "workshops"), token: teacher.token,
		body: map[string]any{"title": "Lokakarya", "instructions_html": "<p>Buat karya</p>"},
	}))
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/workshops/" + wsAct.Activity.Id.String() + "/criteria", token: teacher.token,
		body: map[string]any{"title": "Kejelasan", "max_points": 10.0},
	})

	dbAct := decode[generated.DatabaseDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseSectionPath(srcCourse.Id, sec2.Id, "databases"), token: teacher.token,
		body: map[string]any{"title": "Basis Data Proyek"},
	}))
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/databases/" + dbAct.Activity.Id.String() + "/fields", token: teacher.token,
		body: map[string]any{"name": "Judul Proyek", "field_type": "text", "required": true, "show_in_list": true},
	})

	// Wave 4 M7-03 IMSCP package!
	imscpUpload := it.postMultipart(t, teacher.token, courseSectionPath(srcCourse.Id, sec2.Id, "imscp"),
		"fotosintesis.zip", photosynthesis(t), map[string]string{"title": "Paket Fotosintesis"})
	if imscpUpload.status != http.StatusCreated {
		t.Fatalf("create imscp = %d: %s", imscpUpload.status, imscpUpload.body)
	}

	// Completion rules & prerequisite: srcQuiz requires pageAct.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: "/api/v1/activities/" + pageAct.Id.String() + "/completion-rule", token: teacher.token,
		body: map[string]any{"mode": "auto", "require_view": true},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: "/api/v1/activities/" + srcQuiz.Id.String() + "/prerequisites", token: teacher.token,
		body: map[string]any{"prerequisite_activity_ids": []uuid.UUID{pageAct.Id}},
	})
	// Record student view progress on source course (must NOT copy).
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: "/api/v1/activities/" + pageAct.Id.String() + "/view", token: student.token,
	})

	// =========================================================================
	// PART A: COURSE CLONE
	// =========================================================================

	// Student cannot clone (403).
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "clone"), token: student.token,
		body: map[string]any{"title": "Unauthorized Clone", "short_name": "UNAUTH-" + uniqueName()[:6]},
	})

	cloneShort := "CLN-" + uniqueName()[:8]
	cloned := decode[generated.CourseDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "clone"), token: teacher.token,
		body: map[string]any{
			"title":       "Kelas Hasil Kloning",
			"short_name":  cloneShort,
			"category_id": catDst.Id,
		},
	}))

	verifyTransferredCourse := func(label string, target generated.CourseDetail, wantCategory uuid.UUID) {
		t.Helper()
		if target.Id == srcCourse.Id {
			t.Fatalf("%s: target course ID equals source ID", label)
		}
		if target.CategoryId != wantCategory {
			t.Fatalf("%s: category = %s, want %s", label, target.CategoryId, wantCategory)
		}
		if target.Status != generated.CourseStatusDraft {
			t.Fatalf("%s: status = %q, want draft", label, target.Status)
		}
		if len(target.Sections) != 2 || target.Sections[0].Title != "Bab 1: Dasar" || target.Sections[1].Title != "Bab 2: Lanjutan" || target.Sections[1].IsVisible {
			t.Fatalf("%s: sections mismatch = %+v", label, target.Sections)
		}
		// Cover image copied to new URL & accessible.
		if target.ImageUrl == nil || *target.ImageUrl == "" || *target.ImageUrl == srcCoverURL {
			t.Fatalf("%s: cover image URL = %v (src=%s)", label, target.ImageUrl, srcCoverURL)
		}
		coverGet := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: *target.ImageUrl, token: teacher.token})
		if !strings.HasPrefix(coverGet.header.Get("Content-Type"), "image/") {
			t.Fatalf("%s: cover content-type = %q", label, coverGet.header.Get("Content-Type"))
		}
		// Summary media URL rewritten to a NEW URL (not source URL) and accessible.
		if strings.Contains(target.Summary, srcMediaURL) || !strings.Contains(target.Summary, activity.CourseMediaURLPrefix) {
			t.Fatalf("%s: summary media URL not rewritten: %q", label, target.Summary)
		}

		// List activities in target course.
		acts := decode[generated.ActivityList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: coursePath(target.Id, "activities"), token: teacher.token,
		})).Items
		if len(acts) != 12 {
			t.Fatalf("%s: activity count = %d, want 12", label, len(acts))
		}

		var dstPageID, dstQuizID, dstAssignID, dstForumID, dstChoiceID, dstLessonID, dstImscpID uuid.UUID
		for _, a := range acts {
			switch a.Title {
			case "Halaman Materi":
				dstPageID = a.Id
			case "Kuis Bab 1":
				dstQuizID = a.Id
			case "Tugas 1":
				dstAssignID = a.Id
			case "Forum Diskusi":
				dstForumID = a.Id
			case "Polling Jadwal":
				dstChoiceID = a.Id
			case "Pelajaran Bercabang":
				dstLessonID = a.Id
			case "Paket Fotosintesis":
				dstImscpID = a.Id
			}
		}

		// Page media URL rewritten & accessible via HTTP GET.
		dstPage := decode[generated.ActivityDetail](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: "/api/v1/activities/" + dstPageID.String(), token: teacher.token,
		}))
		if dstPage.Page == nil || strings.Contains(dstPage.Page.Body, srcMediaURL) || !strings.Contains(dstPage.Page.Body, activity.CourseMediaURLPrefix) {
			t.Fatalf("%s: page body media URL not rewritten: %+v", label, dstPage.Page)
		}
		// Extract rewritten /api/v1/course-media/... URL and fetch it!
		idx := strings.Index(dstPage.Page.Body, activity.CourseMediaURLPrefix)
		end := strings.IndexAny(dstPage.Page.Body[idx:], `"'> `)
		newMediaURL := dstPage.Page.Body[idx : idx+end]
		if newMediaURL == srcMediaURL {
			t.Fatalf("%s: new media URL still equals source URL", label)
		}
		it.expect(t, http.StatusOK, call{method: http.MethodGet, path: newMediaURL, token: teacher.token})

		// Question bank categories preserved hierarchy + questions copied with rewritten media URL.
		dstCats := decode[generated.QuestionCategoryList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: coursePath(target.Id, "question-categories"), token: teacher.token,
		})).Items
		var aljabarID, linearParentID uuid.UUID
		for _, qc := range dstCats {
			if qc.Name == "Aljabar" {
				aljabarID = qc.Id
			}
			if qc.Name == "Linear" && qc.ParentId != nil {
				linearParentID = *qc.ParentId
			}
		}
		if aljabarID == uuid.Nil || linearParentID != aljabarID {
			t.Fatalf("%s: question bank hierarchy broken: aljabar=%s linear.parent=%s", label, aljabarID, linearParentID)
		}
		dstQs := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: coursePath(target.Id, "questions") + "?limit=100", token: teacher.token,
		})).Items
		if len(dstQs) != 2 {
			t.Fatalf("%s: bank question count = %d, want 2", label, len(dstQs))
		}
		dstQIDs := map[uuid.UUID]bool{}
		for _, q := range dstQs {
			if q.Id == qMCQ.Id || q.Id == qTF.Id {
				t.Fatalf("%s: cloned question reused source UUID %s", label, q.Id)
			}
			dstQIDs[q.Id] = true
			if q.Kind == generated.QuestionKindMcq && (!strings.Contains(q.Prompt, newMediaURL) || strings.Contains(q.Prompt, srcMediaURL)) {
				t.Fatalf("%s: question prompt media not rewritten: %q", label, q.Prompt)
			}
		}

		// Quiz slots point to NEW bank questions and NEW sub-test section, with 0 attempts.
		dstQuiz := decode[generated.QuizDetail](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: quizPath(dstQuizID), token: teacher.token,
		}))
		if len(dstQuiz.Sections) != 1 || dstQuiz.Sections[0].Id == qSec.Id || dstQuiz.Sections[0].Title != "Subtes Verbal" {
			t.Fatalf("%s: quiz sub-tests = %+v", label, dstQuiz.Sections)
		}
		if dstQuiz.Questions == nil || len(*dstQuiz.Questions) != 2 {
			t.Fatalf("%s: quiz slots = %+v, want 2", label, dstQuiz.Questions)
		}
		for _, sl := range *dstQuiz.Questions {
			if sl.QuestionId == nil || !dstQIDs[*sl.QuestionId] {
				t.Fatalf("%s: quiz slot does not point to cloned bank question: %+v", label, sl)
			}
			if !sl.SectionId.IsSpecified() || sl.SectionId.IsNull() || sl.SectionId.MustGet() != dstQuiz.Sections[0].Id {
				t.Fatalf("%s: quiz slot section not remapped: %+v", label, sl)
			}
		}
		dstAttempts := decode[generated.AttemptList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: quizPath(dstQuizID, "attempts"), token: teacher.token,
		}))
		if dstAttempts.Total != 0 {
			t.Fatalf("%s: quiz attempts = %d, want 0", label, dstAttempts.Total)
		}

		// Lesson jump targets remapped to new page IDs!
		dstLessonPages := decode[generated.LessonPageList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: "/api/v1/lessons/" + dstLessonID.String() + "/pages", token: teacher.token,
		})).Items
		if len(dstLessonPages) != 2 {
			t.Fatalf("%s: lesson pages = %d, want 2", label, len(dstLessonPages))
		}
		p0, p1 := dstLessonPages[0], dstLessonPages[1]
		if p0.Id == lp1.Id || p1.Id == lp2.Id {
			t.Fatalf("%s: lesson page reused source UUID", label)
		}
		if len(p0.Branches) != 1 || !p0.Branches[0].JumpTargetPageId.IsSpecified() || p0.Branches[0].JumpTargetPageId.IsNull() || p0.Branches[0].JumpTargetPageId.MustGet() != p1.Id {
			t.Fatalf("%s: lesson page 1 jump target not remapped to page 2: %+v", label, p0.Branches)
		}
		if len(p1.Branches) != 1 || !p1.Branches[0].JumpTargetPageId.IsSpecified() || p1.Branches[0].JumpTargetPageId.IsNull() || p1.Branches[0].JumpTargetPageId.MustGet() != p0.Id {
			t.Fatalf("%s: lesson page 2 jump target not remapped to page 1: %+v", label, p1.Branches)
		}

		// M7-03 IMSCP package launches and serves index.html cleanly!
		launched := it.launch(t, teacher.token, dstImscpID)
		pkgPage := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launched.BasePath + "index.html", origin: "null"})
		if !strings.Contains(string(pkgPage.body), "Pengantar") {
			t.Fatalf("%s: imscp index.html body=%q", label, pkgPage.body)
		}

		// Completion rules & prerequisites remapped.
		dstComp := decode[generated.CourseCompletionSummary](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: coursePath(target.Id, "completion"), token: teacher.token,
		}))
		foundPrereq := false
		for _, item := range dstComp.Activities {
			if item.ActivityId == dstQuizID {
				foundPrereq = slices.Contains(item.PrerequisiteIds, dstPageID)
			}
		}
		if !foundPrereq {
			t.Fatalf("%s: quiz prerequisite not remapped to cloned page %s", label, dstPageID)
		}

		// ZERO learner data invariants!
		enrols := decode[generated.EnrollmentList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: coursePath(target.Id, "enrollments"), token: teacher.token,
		}))
		if enrols.Total != 1 || enrols.Items[0].UserId != teacher.ID || enrols.Items[0].RoleSlug != generated.CourseRoleTeacher {
			t.Fatalf("%s: enrollments = %+v, want only creator teacher", label, enrols)
		}
		dstGroups := decode[generated.CourseGroupList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: coursePath(target.Id, "groups"), token: teacher.token,
		}))
		if len(dstGroups.Items) != 0 {
			t.Fatalf("%s: groups = %d, want 0", label, len(dstGroups.Items))
		}
		dstSubs := decode[generated.SubmissionList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: "/api/v1/assignments/" + dstAssignID.String() + "/submissions", token: teacher.token,
		}))
		if dstSubs.Total != 0 {
			t.Fatalf("%s: assignment submissions = %d, want 0", label, dstSubs.Total)
		}
		dstThreads := decode[generated.ForumThreadList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: "/api/v1/forums/" + dstForumID.String() + "/threads", token: teacher.token,
		}))
		if dstThreads.Total != 0 {
			t.Fatalf("%s: forum threads = %d, want 0", label, dstThreads.Total)
		}
		dstChoice := decode[generated.Choice](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: "/api/v1/choices/" + dstChoiceID.String(), token: teacher.token,
		}))
		if dstChoice.TotalResponses.IsSpecified() && !dstChoice.TotalResponses.IsNull() && dstChoice.TotalResponses.MustGet() != 0 {
			t.Fatalf("%s: choice responses = %d, want 0", label, dstChoice.TotalResponses.MustGet())
		}
		dstMatrix := it.matrix(t, teacher.token, target.Id)
		if len(dstMatrix.Students) != 0 {
			t.Fatalf("%s: gradebook students = %d, want 0", label, len(dstMatrix.Students))
		}
	}

	verifyTransferredCourse("clone", cloned, catDst.Id)

	// Verify source course remains completely intact!
	srcEnrols := decode[generated.EnrollmentList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(srcCourse.Id, "enrollments"), token: teacher.token,
	}))
	if srcEnrols.Total != 2 {
		t.Fatalf("source course enrollments altered: %d, want 2", srcEnrols.Total)
	}

	// =========================================================================
	// PART B: EXPORT BACKUP (.elgo) & RESTORE ROUND-TRIP
	// =========================================================================

	// Student cannot export backup (403).
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "backup"), token: student.token,
	})

	backupReply := it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: coursePath(srcCourse.Id, "backup"), token: teacher.token,
	})
	if backupReply.header.Get("Content-Type") != "application/zip" {
		t.Fatalf("backup Content-Type = %q, want application/zip", backupReply.header.Get("Content-Type"))
	}
	if !strings.Contains(backupReply.header.Get("Content-Disposition"), ".elgo") {
		t.Fatalf("backup Content-Disposition = %q, want .elgo filename", backupReply.header.Get("Content-Disposition"))
	}
	if backupReply.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("backup X-Content-Type-Options = %q, want nosniff", backupReply.header.Get("X-Content-Type-Options"))
	}

	// Inspect raw .elgo ZIP: valid manifest & ZERO personal/student data!
	zr, err := zip.NewReader(bytes.NewReader(backupReply.body), int64(len(backupReply.body)))
	if err != nil {
		t.Fatalf("open exported .elgo zip: %v", err)
	}
	var manifest coursetransfer.Manifest
	hasManifest := false
	for _, f := range zr.File {
		rc, openErr := f.Open()
		if openErr != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, openErr)
		}
		raw, readErr := io.ReadAll(rc)
		if closeErr := errors.Join(readErr, rc.Close()); closeErr != nil {
			t.Fatalf("read zip entry %s: %v", f.Name, closeErr)
		}
		if f.Name == "manifest.json" {
			if err = json.Unmarshal(raw, &manifest); err != nil {
				t.Fatalf("unmarshal manifest: %v", err)
			}
			hasManifest = true
		}
		// Zero learner personal data anywhere inside the archive.
		if strings.HasSuffix(f.Name, ".json") {
			text := string(raw)
			if strings.Contains(text, student.Email) || strings.Contains(text, student.Username) || strings.Contains(text, "Jawaban siswa 1") {
				t.Fatalf("personal/learner data leaked in %s", f.Name)
			}
		}
	}
	if !hasManifest || manifest.Format != coursetransfer.BackupFormat || manifest.SchemaVersion != coursetransfer.BackupSchemaVersion {
		t.Fatalf("invalid exported manifest: %+v", manifest)
	}
	if manifest.Counts.Sections != 2 || manifest.Counts.Activities != 12 || manifest.Counts.Questions != 2 || manifest.Counts.MediaFiles != 1 {
		t.Fatalf("unexpected manifest counts: %+v", manifest.Counts)
	}

	// Restore .elgo into catDst with custom title & short_name!
	restoreShort := "RST-" + uniqueName()[:8]
	restoreReply := it.postMultipart(t, teacher.token, "/api/v1/courses/restore", "course-backup.elgo", backupReply.body, map[string]string{
		"category_id": catDst.Id.String(),
		"title":       "Kelas Hasil Restore",
		"short_name":  restoreShort,
	})
	if restoreReply.status != http.StatusCreated {
		t.Fatalf("restore .elgo = %d: %s", restoreReply.status, restoreReply.body)
	}
	restored := decode[generated.CourseDetail](t, restoreReply)
	verifyTransferredCourse("restore", restored, catDst.Id)

	// Student cannot restore (403).
	studentRestore := it.postMultipart(t, student.token, "/api/v1/courses/restore", "course-backup.elgo", backupReply.body, map[string]string{
		"category_id": catDst.Id.String(),
	})
	if studentRestore.status != http.StatusForbidden {
		t.Fatalf("student restore = %d, want 403", studentRestore.status)
	}
}

func makeRawZip(t *testing.T, writeFn func(zw *zip.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeFn(zw)
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func writeZipFile(t *testing.T, zw *zip.Writer, name string, data []byte) {
	t.Helper()
	w, err := zw.Create(name)
	if err != nil {
		t.Fatalf("create zip entry %s: %v", name, err)
	}
	if _, err = w.Write(data); err != nil {
		t.Fatalf("write zip entry %s: %v", name, err)
	}
}

func minimalValidBackupEntries(t *testing.T, manifest coursetransfer.Manifest, cf coursetransfer.CourseArchiveFile) map[string][]byte {
	t.Helper()
	mBytes, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	cBytes, err := json.Marshal(cf)
	if err != nil {
		t.Fatalf("marshal course: %v", err)
	}
	bBytes, err := json.Marshal(coursetransfer.QuestionBankFile{Categories: []coursetransfer.QuestionCategoryRecord{}, Questions: []coursetransfer.QuestionRecord{}})
	if err != nil {
		t.Fatalf("marshal bank: %v", err)
	}
	aBytes, err := json.Marshal(coursetransfer.ActivitiesFile{Activities: []coursetransfer.ActivityRecord{}})
	if err != nil {
		t.Fatalf("marshal activities: %v", err)
	}
	return map[string][]byte{
		"manifest.json":      mBytes,
		"course.json":        cBytes,
		"question_bank.json": bBytes,
		"activities.json":    aBytes,
	}
}

func TestIntegrationCourseBackupRestoreSecurityNegatives(t *testing.T) {
	// Not t.Parallel because we assert exact local storage & courses counts before/after.
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	teacher := it.member(t, "course_creator")
	cat := it.category(t, admin.token, nil, 0)

	// Create one existing course so we can also test atomic rollback on duplicate explicit code (409)
	// AFTER valid cover + media were staged into storage!
	existingReq := newCourseRequest(cat.Id)
	existingCourse := decode[generated.Course](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses", token: teacher.token, body: existingReq,
	}))

	coursesBefore := it.countCourses(t)
	filesBefore := it.listLocalStorageFiles(t)

	assertNoOrphans := func(caseName string) {
		t.Helper()
		if got := it.countCourses(t); got != coursesBefore {
			t.Fatalf("%s: course count changed from %d to %d", caseName, coursesBefore, got)
		}
		if got := it.listLocalStorageFiles(t); !slices.Equal(got, filesBefore) {
			t.Fatalf("%s: orphan storage objects left behind!\nbefore=%v\nafter=%v", caseName, filesBefore, got)
		}
	}

	assertRejected := func(caseName string, archive []byte, fields map[string]string, wantStatus int, wantCode string) {
		t.Helper()
		if fields == nil {
			fields = map[string]string{"category_id": cat.Id.String()}
		}
		res := it.postMultipart(t, teacher.token, "/api/v1/courses/restore", "evil.elgo", archive, fields)
		if res.status != wantStatus {
			t.Fatalf("%s: status = %d, want %d; body=%s", caseName, res.status, wantStatus, res.body)
		}
		if wantCode != "" {
			prob := decode[generated.ProblemDetail](t, res)
			if prob.Code != wantCode {
				t.Fatalf("%s: code = %q, want %q; body=%s", caseName, prob.Code, wantCode, res.body)
			}
		}
		assertNoOrphans(caseName)
	}

	// 1. Path traversal (../../evil.txt).
	traversalZip := makeRawZip(t, func(zw *zip.Writer) {
		writeZipFile(t, zw, "../../evil.txt", []byte("pwned"))
	})
	assertRejected("path traversal", traversalZip, nil, http.StatusBadRequest, coursetransfer.CodeBackupUnsafePath)

	// 2. Symbolic link entry (fs.ModeSymlink).
	symlinkZip := makeRawZip(t, func(zw *zip.Writer) {
		hdr := &zip.FileHeader{Name: "assets/link.png", Method: zip.Store}
		hdr.SetMode(fs.ModeSymlink | 0o777)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create symlink entry: %v", err)
		}
		if _, err = w.Write([]byte("/etc/passwd")); err != nil {
			t.Fatalf("write symlink entry: %v", err)
		}
	})
	assertRejected("symlink entry", symlinkZip, nil, http.StatusBadRequest, coursetransfer.CodeBackupUnsafeEntry)

	// 3. ZIP bomb (high compression ratio: 2 MiB of zeros compresses to ~2 KB, ratio > 1000x).
	bombZip := makeRawZip(t, func(zw *zip.Writer) {
		hdr := &zip.FileHeader{Name: "assets/bomb.bin", Method: zip.Deflate}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create bomb entry: %v", err)
		}
		zeros := make([]byte, 2<<20)
		if _, err = w.Write(zeros); err != nil {
			t.Fatalf("write bomb entry: %v", err)
		}
	})
	assertRejected("zip bomb ratio", bombZip, nil, http.StatusBadRequest, coursetransfer.CodeBackupExpandsTooMuch)

	// 4. Invalid manifest format & unsupported schema version.
	badFormatZip := makeRawZip(t, func(zw *zip.Writer) {
		entries := minimalValidBackupEntries(t, coursetransfer.Manifest{
			Format: "not-elgo-backup", SchemaVersion: 1, ExportedAt: time.Now().UTC(),
		}, coursetransfer.CourseArchiveFile{Title: "Bad", Code: "BAD1"})
		for k, v := range entries {
			writeZipFile(t, zw, k, v)
		}
	})
	assertRejected("invalid manifest format", badFormatZip, nil, http.StatusBadRequest, coursetransfer.CodeBackupInvalidManifest)

	badVersionZip := makeRawZip(t, func(zw *zip.Writer) {
		entries := minimalValidBackupEntries(t, coursetransfer.Manifest{
			Format: coursetransfer.BackupFormat, SchemaVersion: 99, ExportedAt: time.Now().UTC(),
		}, coursetransfer.CourseArchiveFile{Title: "BadVer", Code: "BADV"})
		for k, v := range entries {
			writeZipFile(t, zw, k, v)
		}
	})
	assertRejected("unsupported schema version", badVersionZip, nil, http.StatusBadRequest, coursetransfer.CodeBackupUnsupportedSchema)

	// 5. Fake SVG disguised as PNG in assets/cover.png & assets/media/med_0001.png.
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	svgCoverZip := makeRawZip(t, func(zw *zip.Writer) {
		entries := minimalValidBackupEntries(t, coursetransfer.Manifest{
			Format: coursetransfer.BackupFormat, SchemaVersion: 1, ExportedAt: time.Now().UTC(),
		}, coursetransfer.CourseArchiveFile{
			Title: "SVG Cover", Code: "SVGC", CoverImageAsset: "assets/cover.png",
		})
		for k, v := range entries {
			writeZipFile(t, zw, k, v)
		}
		writeZipFile(t, zw, "assets/cover.png", svgBytes)
	})
	assertRejected("fake svg cover", svgCoverZip, nil, http.StatusBadRequest, coursetransfer.CodeBackupInvalidMedia)

	svgMediaZip := makeRawZip(t, func(zw *zip.Writer) {
		entries := minimalValidBackupEntries(t, coursetransfer.Manifest{
			Format: coursetransfer.BackupFormat, SchemaVersion: 1, ExportedAt: time.Now().UTC(),
			Counts: coursetransfer.ManifestCounts{MediaFiles: 1},
		}, coursetransfer.CourseArchiveFile{
			Title: "SVG Media", Code: "SVGM",
			Media: []coursetransfer.MediaRecord{{Key: "med_0001", AssetPath: "assets/media/med_0001.png", ContentType: "image/png"}},
		})
		for k, v := range entries {
			writeZipFile(t, zw, k, v)
		}
		writeZipFile(t, zw, "assets/media/med_0001.png", svgBytes)
	})
	assertRejected("fake svg media", svgMediaZip, nil, http.StatusBadRequest, coursetransfer.CodeBackupInvalidMedia)

	// 6. Rollback & storage cleanup after valid cover + media were staged, when DB write fails (409 course_code_taken)!
	validWithMediaZip := makeRawZip(t, func(zw *zip.Writer) {
		entries := minimalValidBackupEntries(t, coursetransfer.Manifest{
			Format: coursetransfer.BackupFormat, SchemaVersion: 1, ExportedAt: time.Now().UTC(),
			Counts: coursetransfer.ManifestCounts{MediaFiles: 1},
		}, coursetransfer.CourseArchiveFile{
			Title: "Rollback Check", Code: "ROLLBACK", CoverImageAsset: "assets/cover.jpg",
			Media: []coursetransfer.MediaRecord{{Key: "med_0001", AssetPath: "assets/media/med_0001.jpg", ContentType: "image/jpeg"}},
		})
		for k, v := range entries {
			writeZipFile(t, zw, k, v)
		}
		writeZipFile(t, zw, "assets/cover.jpg", testJPEGBytes(t, 10, 20, 30))
		writeZipFile(t, zw, "assets/media/med_0001.jpg", testJPEGBytes(t, 30, 40, 50))
	})
	assertRejected("db rollback cleans staged storage objects", validWithMediaZip, map[string]string{
		"category_id": cat.Id.String(),
		"code":        existingCourse.Code,
	}, http.StatusConflict, "course_code_taken")
}
