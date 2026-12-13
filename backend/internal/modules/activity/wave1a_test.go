package activity

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 31, G: 78, B: 70, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestTextMediaCRUDAndSanitization(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	safeImg := "/api/v1/course-media/11111111-2222-4333-8444-555555555555.png"
	raw := `<p>Intro</p><script>alert(1)</script><img src="` + safeImg + `" alt="Chart" onerror="x()"><img src="https://evil.test/p.png" alt="bad">`
	created, err := f.service.CreateActivity(t.Context(), f.teacher, f.course, f.visible, NewActivity{
		Kind: KindTextMedia, Title: "Week 1 Note", IsVisible: true, Body: &raw,
	})
	if err != nil {
		t.Fatalf("CreateActivity(text_media): %v", err)
	}
	if created.TextMedia == nil {
		t.Fatalf("created.TextMedia is nil")
	}
	wantHTML := `<p>Intro</p><img src="` + safeImg + `" alt="Chart"> `
	if created.TextMedia.ContentHTML != wantHTML {
		t.Fatalf("content_html = %q, want %q", created.TextMedia.ContentHTML, wantHTML)
	}

	// ListActivities returns text_media inline for the section.
	listed, err := f.service.ListActivities(t.Context(), f.student, f.course)
	if err != nil {
		t.Fatalf("ListActivities: %v", err)
	}
	if len(listed) != 1 || listed[0].TextMedia == nil || listed[0].TextMedia.ContentHTML != wantHTML {
		t.Fatalf("listed text_media = %+v", listed)
	}

	// Update sanitizes again.
	nextBody := `<p>Updated</p><img src="data:image/png;base64,abc">`
	updated, err := f.service.UpdateActivity(t.Context(), f.teacher, created.ID, Changes{Body: &nextBody})
	if err != nil {
		t.Fatalf("UpdateActivity(text_media): %v", err)
	}
	if updated.TextMedia == nil || strings.Contains(updated.TextMedia.ContentHTML, "data:") {
		t.Fatalf("updated text_media not sanitized: %+v", updated.TextMedia)
	}

	// Invalid fields rejected.
	link := "https://example.com"
	format := FormatHTML
	if _, err = f.service.CreateActivity(t.Context(), f.teacher, f.course, f.visible, NewActivity{
		Kind: KindTextMedia, Title: "Bad", ExternalURL: &link,
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("text_media with external_url = %v, want ErrValidation", err)
	}
	if _, err = f.service.CreateActivity(t.Context(), f.teacher, f.course, f.visible, NewActivity{
		Kind: KindTextMedia, Title: "Bad", Format: &format,
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("text_media with content_format = %v, want ErrValidation", err)
	}
}

func TestSafeZipEntryName(t *testing.T) {
	t.Parallel()
	used := map[string]int{}
	inputs := []struct {
		raw  string
		want string
	}{
		{"../../etc/passwd", "passwd"},
		{`folder\sub\Report.PDF`, "Report.PDF"},
		{"report.pdf", "report (2).pdf"},
		{"REPORT.PDF", "REPORT (3).PDF"},
		{"...", "file"},
		{"..", "file (2)"},
		{"\x00bad\r\nname.txt", "badname.txt"},
	}
	for _, tt := range inputs {
		got := safeZipEntryName(tt.raw, used)
		if got != tt.want {
			t.Errorf("safeZipEntryName(%q) = %q, want %q", tt.raw, got, tt.want)
		}
		if strings.ContainsAny(got, `/\`) || strings.Contains(got, "..") {
			t.Errorf("unsafe zip entry name %q", got)
		}
	}
}

func TestFolderMultiFileReorderDeleteAndZip(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.courses.maxUploadBytes[f.course] = 100

	folder, err := f.service.CreateActivity(t.Context(), f.teacher, f.course, f.visible, NewActivity{
		Kind: KindFolder, Title: "Lecture Notes", IsVisible: true,
	})
	if err != nil {
		t.Fatalf("CreateActivity(folder): %v", err)
	}

	// Empty folder ZIP is rejected with ErrValidation.
	if _, err = f.service.StreamFolderZip(t.Context(), f.student, folder.ID); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("empty folder zip = %v, want ErrValidation", err)
	}

	// Course max_upload_bytes is enforced per file.
	if _, err = f.service.AddFolderFiles(t.Context(), f.teacher, folder.ID, []NewFolderFile{
		{FileName: "big.bin", ContentType: "application/octet-stream", Size: 101, Content: bytes.NewReader(make([]byte, 101))},
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("oversize folder file = %v, want ErrValidation", err)
	}

	// Multi-file upload succeeds.
	added, err := f.service.AddFolderFiles(t.Context(), f.teacher, folder.ID, []NewFolderFile{
		{FileName: "../../notes.txt", ContentType: "text/plain", Size: 5, Content: bytes.NewReader([]byte("alpha"))},
		{FileName: "notes.txt", ContentType: "text/plain", Size: 4, Content: bytes.NewReader([]byte("beta"))},
		{FileName: "slides.txt", ContentType: "text/plain", Size: 5, Content: bytes.NewReader([]byte("gamma"))},
	})
	if err != nil {
		t.Fatalf("AddFolderFiles: %v", err)
	}
	if len(added) != 3 || added[0].OriginalFilename != "notes.txt" || added[0].DownloadURL == "" {
		t.Fatalf("unexpected added files: %+v", added)
	}

	// Reorder reverses the list.
	reordered, err := f.service.ReorderFolderFiles(t.Context(), f.teacher, folder.ID, []uuid.UUID{
		added[2].ID, added[0].ID, added[1].ID,
	})
	if err != nil {
		t.Fatalf("ReorderFolderFiles: %v", err)
	}
	if reordered[0].ID != added[2].ID || reordered[0].Position != 0 || reordered[2].Position != 2 {
		t.Fatalf("unexpected reordered files: %+v", reordered)
	}

	// StreamFolderZip creates a valid archive with sanitized, deduplicated names.
	stream, err := f.service.StreamFolderZip(t.Context(), f.student, folder.ID)
	if err != nil {
		t.Fatalf("StreamFolderZip: %v", err)
	}
	zipBytes, err := io.ReadAll(stream.Body)
	if closeErr := stream.Body.Close(); closeErr != nil {
		t.Fatalf("close zip stream: %v", closeErr)
	}
	if err != nil {
		t.Fatalf("read zip stream: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("parse zip: %v", err)
	}
	gotNames := make([]string, len(zr.File))
	for i, zf := range zr.File {
		gotNames[i] = zf.Name
	}
	wantNames := []string{"slides.txt", "notes.txt", "notes (2).txt"}
	if !slices.Equal(gotNames, wantNames) {
		t.Fatalf("zip entries = %v, want %v", gotNames, wantNames)
	}

	// Delete removes the storage object after commit and closes position gap.
	removedKey := added[0].StorageKey
	if err = f.service.DeleteFolderFile(t.Context(), f.teacher, folder.ID, added[0].ID); err != nil {
		t.Fatalf("DeleteFolderFile: %v", err)
	}
	if _, stillExists := f.files.objects[removedKey]; stillExists {
		t.Errorf("deleted folder file storage object %q was not removed", removedKey)
	}
	remaining, err := f.service.ListFolderFiles(t.Context(), f.student, folder.ID)
	if err != nil {
		t.Fatalf("ListFolderFiles: %v", err)
	}
	if len(remaining) != 2 || remaining[0].Position != 0 || remaining[1].Position != 1 {
		t.Fatalf("remaining folder files after delete = %+v", remaining)
	}
}

func TestBookChapterCRUDReorderAndVisibility(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	book, err := f.service.CreateActivity(t.Context(), f.teacher, f.course, f.visible, NewActivity{
		Kind: KindBook, Title: "Course Handbook", IsVisible: true,
	})
	if err != nil {
		t.Fatalf("CreateActivity(book): %v", err)
	}

	ch1, err := f.service.CreateBookChapter(t.Context(), f.teacher, book.ID, NewBookChapter{
		Title: "Chapter 1", ContentHTML: "<p>Hello</p><script>bad()</script>",
	})
	if err != nil {
		t.Fatalf("CreateBookChapter 1: %v", err)
	}
	if ch1.ContentHTML != "<p>Hello</p>" {
		t.Fatalf("ch1 content_html = %q, want %q", ch1.ContentHTML, "<p>Hello</p>")
	}
	ch2, err := f.service.CreateBookChapter(t.Context(), f.teacher, book.ID, NewBookChapter{
		Title: "Section 1.1", ContentHTML: "<p>Sub</p>", IsSubchapter: true,
	})
	if err != nil {
		t.Fatalf("CreateBookChapter 2: %v", err)
	}
	ch3, err := f.service.CreateBookChapter(t.Context(), f.teacher, book.ID, NewBookChapter{
		Title: "Instructor Draft", ContentHTML: "<p>Secret</p>", Hidden: true,
	})
	if err != nil {
		t.Fatalf("CreateBookChapter 3: %v", err)
	}

	// Student sees only visible chapters; teacher sees all 3.
	studentChapters, err := f.service.ListBookChapters(t.Context(), f.student, book.ID)
	if err != nil {
		t.Fatalf("ListBookChapters(student): %v", err)
	}
	if len(studentChapters) != 2 {
		t.Fatalf("student chapters = %d, want 2", len(studentChapters))
	}
	teacherChapters, err := f.service.ListBookChapters(t.Context(), f.teacher, book.ID)
	if err != nil {
		t.Fatalf("ListBookChapters(teacher): %v", err)
	}
	if len(teacherChapters) != 3 {
		t.Fatalf("teacher chapters = %d, want 3", len(teacherChapters))
	}

	// GetActivity hydrates BookChapters with the same visibility filter.
	studentDetail, err := f.service.GetActivity(t.Context(), f.student, book.ID)
	if err != nil || len(studentDetail.BookChapters) != 2 {
		t.Fatalf("student GetActivity book chapters = %v, %v", studentDetail.BookChapters, err)
	}

	// Reorder chapters atomically.
	reordered, err := f.service.ReorderBookChapters(t.Context(), f.teacher, book.ID, []uuid.UUID{ch3.ID, ch1.ID, ch2.ID})
	if err != nil {
		t.Fatalf("ReorderBookChapters: %v", err)
	}
	if reordered[0].ID != ch3.ID || reordered[1].ID != ch1.ID || reordered[2].ID != ch2.ID {
		t.Fatalf("unexpected chapter order: %+v", reordered)
	}

	// Update chapter reveals it & sanitizes HTML.
	show := false
	newHTML := `<p>Now public</p><img src="https://evil.test/x.png">`
	updated, err := f.service.UpdateBookChapter(t.Context(), f.teacher, book.ID, ch3.ID, BookChapterChanges{
		Hidden: &show, ContentHTML: &newHTML,
	})
	if err != nil || updated.Hidden || strings.Contains(updated.ContentHTML, "evil.test") {
		t.Fatalf("UpdateBookChapter = %+v, %v", updated, err)
	}

	// Delete closes position gap.
	if err = f.service.DeleteBookChapter(t.Context(), f.teacher, book.ID, ch1.ID); err != nil {
		t.Fatalf("DeleteBookChapter: %v", err)
	}
	afterDelete, err := f.service.ListBookChapters(t.Context(), f.teacher, book.ID)
	if err != nil || len(afterDelete) != 2 || afterDelete[0].Position != 0 || afterDelete[1].Position != 1 {
		t.Fatalf("chapters after delete = %+v, %v", afterDelete, err)
	}
}

func TestCourseMediaUploadAndVisibility(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pngData := tinyPNG(t)

	// Student cannot upload course media.
	if _, err := f.service.UploadCourseMedia(t.Context(), f.student, f.course, bytes.NewReader(pngData)); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student UploadCourseMedia = %v, want ErrForbidden", err)
	}

	// SVG rejected.
	if _, err := f.service.UploadCourseMedia(t.Context(), f.teacher, f.course, strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg"/>`)); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("svg UploadCourseMedia = %v, want ErrValidation", err)
	}

	// Valid PNG accepted.
	uploaded, err := f.service.UploadCourseMedia(t.Context(), f.teacher, f.course, bytes.NewReader(pngData))
	if err != nil {
		t.Fatalf("UploadCourseMedia(png): %v", err)
	}
	filename, ok := strings.CutPrefix(uploaded.URL, CourseMediaURLPrefix)
	if !ok || uploaded.ContentType != "image/png" || uploaded.Width != 2 || uploaded.Height != 2 {
		t.Fatalf("unexpected media upload: %+v", uploaded)
	}

	// Non-open course: anonymous -> ErrNotFound, outsider -> ErrForbidden, enrolled student -> OK.
	if _, err = f.service.OpenCourseMedia(t.Context(), nil, filename); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("anon OpenCourseMedia(non-open) = %v, want ErrNotFound", err)
	}
	outsider := uuid.New()
	if _, err = f.service.OpenCourseMedia(t.Context(), &outsider, filename); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("outsider OpenCourseMedia(non-open) = %v, want ErrForbidden", err)
	}
	stream, err := f.service.OpenCourseMedia(t.Context(), &f.student, filename)
	if err != nil {
		t.Fatalf("student OpenCourseMedia: %v", err)
	}
	if err = stream.Body.Close(); err != nil {
		t.Fatalf("close stream: %v", err)
	}

	// Open course: anonymous allowed.
	f.courses.open[f.course] = true
	stream, err = f.service.OpenCourseMedia(t.Context(), nil, filename)
	if err != nil {
		t.Fatalf("anon OpenCourseMedia(open): %v", err)
	}
	if !stream.Open || stream.ContentType != "image/png" {
		t.Errorf("open stream = %+v", stream)
	}
	if err = stream.Body.Close(); err != nil {
		t.Fatalf("close open stream: %v", err)
	}

	// Traversal / invalid filename rejected.
	if _, err = f.service.OpenCourseMedia(t.Context(), &f.teacher, "../evil.png"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("traversal OpenCourseMedia = %v, want ErrNotFound", err)
	}
}
