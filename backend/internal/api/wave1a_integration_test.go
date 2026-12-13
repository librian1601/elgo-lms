package api

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

func makeTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 31, G: 78, B: 70, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

type uploadPart struct {
	filename string
	content  []byte
}

func (it *integration) uploadParts(t *testing.T, token, path string, parts []uploadPart) reply {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, p := range parts {
		fw, err := writer.CreateFormFile("file", p.filename)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err = fw.Write(p.content); err != nil {
			t.Fatalf("write form file: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, it.server.URL+path, &body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := it.server.Client().Do(req)
	if err != nil {
		t.Fatalf("upload parts: %v", err)
	}
	raw, err := io.ReadAll(res.Body)
	if err = errors.Join(err, res.Body.Close()); err != nil {
		t.Fatalf("read response: %v", err)
	}
	return reply{status: res.StatusCode, header: res.Header, body: raw}
}

func TestIntegrationWave1ATextMediaAndInlineMedia(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	mediaPath := coursePath(c.course.Id, "media")
	pngData := makeTestPNG(t)

	// Student cannot upload inline course media.
	if got := it.uploadParts(t, c.student.token, mediaPath, []uploadPart{{filename: "a.png", content: pngData}}); got.status != http.StatusForbidden {
		t.Fatalf("student upload media = %d, want 403", got.status)
	}

	// SVG is rejected with 400.
	if got := it.uploadParts(t, c.teacher.token, mediaPath, []uploadPart{{filename: "x.svg", content: []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)}}); got.status != http.StatusBadRequest {
		t.Fatalf("svg upload media = %d, want 400", got.status)
	}

	// Teacher uploads a valid PNG.
	res := it.uploadParts(t, c.teacher.token, mediaPath, []uploadPart{{filename: "diagram.png", content: pngData}})
	if res.status != http.StatusCreated {
		t.Fatalf("upload media = %d: %s", res.status, res.body)
	}
	uploaded := decode[generated.CourseMediaUpload](t, res)
	if !strings.HasPrefix(uploaded.Url, "/api/v1/course-media/") || uploaded.ContentType != "image/png" {
		t.Fatalf("unexpected upload response: %+v", uploaded)
	}

	// Draft course: anon -> 404, outsider -> 403, student -> 200 with nosniff + sandbox CSP.
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: uploaded.Url})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: uploaded.Url, token: c.outsider.token})
	mediaRes := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: uploaded.Url, token: c.student.token})
	if mediaRes.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", mediaRes.header.Get("X-Content-Type-Options"))
	}
	if !strings.Contains(mediaRes.header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("CSP = %q, want sandbox", mediaRes.header.Get("Content-Security-Policy"))
	}
	if !bytes.Equal(mediaRes.body, pngData) {
		t.Errorf("served media bytes differ from uploaded PNG")
	}

	// Teacher creates text_media with safe inline image + XSS + external img.
	dirty := `<p>Welcome</p><script>alert(1)</script><img src="` + uploaded.Url + `" alt="Diagram" onerror="evil()"><img src="https://evil.test/tracker.png" alt="tracker">`
	created := decode[generated.ActivityDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   sectionActivities(c.course.Id, c.week.Id),
		token:  c.teacher.token,
		body: generated.CreateActivityRequest{
			Kind:  generated.CreateActivityKindTextMedia,
			Title: "Banner",
			Body:  &dirty,
		},
	}))
	if created.Kind != generated.ActivityKindTextMedia || created.TextMedia == nil {
		t.Fatalf("unexpected text_media activity: %+v", created)
	}
	if !strings.Contains(created.TextMedia.ContentHtml, uploaded.Url) ||
		strings.Contains(created.TextMedia.ContentHtml, "<script") ||
		strings.Contains(created.TextMedia.ContentHtml, "evil.test") {
		t.Fatalf("text_media html = %q", created.TextMedia.ContentHtml)
	}

	// ListActivities includes text_media inline for enrolled student.
	listed := decode[generated.ActivityList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(c.course.Id, "activities"), token: c.student.token,
	}))
	if len(listed.Items) != 1 || listed.Items[0].TextMedia == nil || listed.Items[0].TextMedia.ContentHtml != created.TextMedia.ContentHtml {
		t.Fatalf("inline text_media missing from ListActivities: %+v", listed.Items)
	}

	// PATCH updates and sanitizes text_media.
	updatedHTML := `<p>Updated</p><img src="` + uploaded.Url + `" alt="Updated"><img src="/api/v1/course-media/11111111-2222-4333-8444-555555555555.svg">`
	updated := decode[generated.ActivityDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: activityPath(created.Id), token: c.teacher.token,
		body: generated.UpdateActivityRequest{Body: &updatedHTML},
	}))
	if updated.TextMedia == nil || strings.Contains(updated.TextMedia.ContentHtml, ".svg") || !strings.Contains(updated.TextMedia.ContentHtml, uploaded.Url) {
		t.Fatalf("updated text_media html = %+v", updated.TextMedia)
	}
}

func TestIntegrationWave1AFolder(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	// Tighten course max_upload_bytes to 512 bytes to verify folder upload enforcement.
	limit := int64(512)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(c.course.Id), token: c.admin.token,
		body: generated.UpdateCourseRequest{MaxUploadBytes: &limit},
	})

	folder := decode[generated.ActivityDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   sectionActivities(c.course.Id, c.week.Id),
		token:  c.teacher.token,
		body:   generated.CreateActivityRequest{Kind: generated.CreateActivityKindFolder, Title: "Handouts"},
	}))
	if folder.Kind != generated.ActivityKindFolder {
		t.Fatalf("kind = %q, want folder", folder.Kind)
	}

	filesPath := activityPath(folder.Id) + "/folder/files"
	zipPath := activityPath(folder.Id) + "/folder/download-zip"

	// Exceeding course max_upload_bytes is rejected with 400.
	if got := it.uploadParts(t, c.teacher.token, filesPath, []uploadPart{
		{filename: "too-big.bin", content: bytes.Repeat([]byte("a"), 600)},
	}); got.status != http.StatusBadRequest {
		t.Fatalf("oversize upload = %d, want 400", got.status)
	}

	// Student cannot upload files.
	if got := it.uploadParts(t, c.student.token, filesPath, []uploadPart{
		{filename: "a.txt", content: []byte("hi")},
	}); got.status != http.StatusForbidden {
		t.Fatalf("student upload = %d, want 403", got.status)
	}

	// Teacher uploads 3 files (including traversal & duplicate names) in one batch.
	res := it.uploadParts(t, c.teacher.token, filesPath, []uploadPart{
		{filename: "../../evil/notes.txt", content: []byte("first-file")},
		{filename: "notes.txt", content: []byte("second-file")},
		{filename: "slides.txt", content: []byte("third-file")},
	})
	if res.status != http.StatusCreated {
		t.Fatalf("multi-file upload = %d: %s", res.status, res.body)
	}
	uploaded := decode[generated.FolderFileList](t, res)
	if len(uploaded.Items) != 3 {
		t.Fatalf("uploaded count = %d, want 3", len(uploaded.Items))
	}

	// Single-file signed download works.
	dl := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: uploaded.Items[0].DownloadUrl})
	if string(dl.body) != "first-file" {
		t.Fatalf("signed download body = %q, want first-file", dl.body)
	}

	// Reorder atomically.
	reordered := decode[generated.FolderFileList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: filesPath + "/reorder", token: c.teacher.token,
		body: generated.ReorderFolderFilesRequest{
			FileIds: []uuid.UUID{uploaded.Items[2].Id, uploaded.Items[0].Id, uploaded.Items[1].Id},
		},
	}))
	if reordered.Items[0].Id != uploaded.Items[2].Id || reordered.Items[0].Position != 0 {
		t.Fatalf("unexpected reorder result: %+v", reordered.Items)
	}

	// Outsider cannot download ZIP; enrolled student streams valid anti-zip-slip ZIP.
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: zipPath, token: c.outsider.token})
	zipRes := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: zipPath, token: c.student.token})
	if zipRes.header.Get("Content-Type") != "application/zip" {
		t.Errorf("zip Content-Type = %q", zipRes.header.Get("Content-Type"))
	}
	if zipRes.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("zip nosniff missing: %q", zipRes.header.Get("X-Content-Type-Options"))
	}
	zr, err := zip.NewReader(bytes.NewReader(zipRes.body), int64(len(zipRes.body)))
	if err != nil {
		t.Fatalf("open streamed zip: %v", err)
	}
	gotNames := make([]string, len(zr.File))
	for i, zf := range zr.File {
		gotNames[i] = zf.Name
	}
	if !slices.Equal(gotNames, []string{"slides.txt", "notes.txt", "notes (2).txt"}) {
		t.Fatalf("zip entry names = %v", gotNames)
	}

	// Deleting a file removes its DB row, closes gap, and cleans up disk object.
	beforeFiles := it.storedFiles(t)
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: filesPath + "/" + uploaded.Items[0].Id.String(), token: c.teacher.token,
	})
	if afterFiles := it.storedFiles(t); afterFiles != beforeFiles-1 {
		t.Errorf("stored files after delete = %d, want %d", afterFiles, beforeFiles-1)
	}
	remaining := decode[generated.FolderFileList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: filesPath, token: c.student.token,
	}))
	if len(remaining.Items) != 2 || remaining.Items[0].Position != 0 || remaining.Items[1].Position != 1 {
		t.Fatalf("remaining files = %+v", remaining.Items)
	}
}

func TestIntegrationWave1ABook(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	book := decode[generated.ActivityDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   sectionActivities(c.course.Id, c.week.Id),
		token:  c.teacher.token,
		body:   generated.CreateActivityRequest{Kind: generated.CreateActivityKindBook, Title: "Algorithms Guide"},
	}))
	if book.Kind != generated.ActivityKindBook {
		t.Fatalf("kind = %q, want book", book.Kind)
	}

	chaptersPath := activityPath(book.Id) + "/chapters"
	boolPtr := func(b bool) *bool { return &b }
	strPtr := func(s string) *string { return &s }

	// Student cannot create chapters.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: chaptersPath, token: c.student.token,
		body: generated.CreateBookChapterRequest{Title: "Unauthorized"},
	})

	ch1 := decode[generated.BookChapter](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: chaptersPath, token: c.teacher.token,
		body: generated.CreateBookChapterRequest{
			Title:       "Introduction",
			ContentHtml: strPtr("<p>Welcome</p><script>alert(1)</script>"),
		},
	}))
	if ch1.ContentHtml != "<p>Welcome</p>" || ch1.Position != 0 || ch1.IsSubchapter || ch1.Hidden {
		t.Fatalf("unexpected ch1: %+v", ch1)
	}

	ch2 := decode[generated.BookChapter](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: chaptersPath, token: c.teacher.token,
		body: generated.CreateBookChapterRequest{
			Title:        "Big-O Notation",
			ContentHtml:  strPtr(`<p>Growth</p><img src="/api/v1/course-media/11111111-2222-4333-8444-555555555555.png" alt="O(n)">`),
			IsSubchapter: boolPtr(true),
		},
	}))
	if !ch2.IsSubchapter || !strings.Contains(ch2.ContentHtml, "/api/v1/course-media/") {
		t.Fatalf("unexpected ch2: %+v", ch2)
	}

	ch3 := decode[generated.BookChapter](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: chaptersPath, token: c.teacher.token,
		body: generated.CreateBookChapterRequest{
			Title:       "Draft Chapter",
			ContentHtml: strPtr("<p>Hidden from students</p>"),
			Hidden:      boolPtr(true),
		},
	}))

	// Student sees only visible chapters; teacher sees all 3.
	studentList := decode[generated.BookChapterList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: chaptersPath, token: c.student.token,
	}))
	if len(studentList.Items) != 2 {
		t.Fatalf("student chapters = %d, want 2", len(studentList.Items))
	}
	teacherList := decode[generated.BookChapterList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: chaptersPath, token: c.teacher.token,
	}))
	if len(teacherList.Items) != 3 {
		t.Fatalf("teacher chapters = %d, want 3", len(teacherList.Items))
	}

	// Update chapter reveals it and sanitizes HTML.
	updated := decode[generated.BookChapter](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: chaptersPath + "/" + ch3.Id.String(), token: c.teacher.token,
		body: generated.UpdateBookChapterRequest{
			Hidden:      boolPtr(false),
			ContentHtml: strPtr(`<p>Ready</p><img src="https://evil.test/x.png">`),
		},
	}))
	if updated.Hidden || strings.Contains(updated.ContentHtml, "evil.test") {
		t.Fatalf("updated ch3 = %+v", updated)
	}
	studentList = decode[generated.BookChapterList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: chaptersPath, token: c.student.token,
	}))
	if len(studentList.Items) != 3 {
		t.Fatalf("student chapters after unhide = %d, want 3", len(studentList.Items))
	}

	// Reorder atomically; invalid permutation rejected with 400.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPut, path: chaptersPath + "/reorder", token: c.teacher.token,
		body: generated.ReorderBookChaptersRequest{ChapterIds: []uuid.UUID{ch1.Id}},
	})
	reordered := decode[generated.BookChapterList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: chaptersPath + "/reorder", token: c.teacher.token,
		body: generated.ReorderBookChaptersRequest{ChapterIds: []uuid.UUID{ch3.Id, ch1.Id, ch2.Id}},
	}))
	if reordered.Items[0].Id != ch3.Id || reordered.Items[1].Id != ch1.Id || reordered.Items[2].Id != ch2.Id {
		t.Fatalf("unexpected reorder: %+v", reordered.Items)
	}

	// Delete closes position gap.
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: chaptersPath + "/" + ch1.Id.String(), token: c.teacher.token,
	})
	afterDelete := decode[generated.BookChapterList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: chaptersPath, token: c.teacher.token,
	}))
	if len(afterDelete.Items) != 2 || afterDelete.Items[0].Position != 0 || afterDelete.Items[1].Position != 1 {
		t.Fatalf("chapters after delete = %+v", afterDelete.Items)
	}
}
