package course

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func makePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: 31, G: 78, B: 70, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestCreateCourseDefaultsAndSanitization(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	catID := f.store.addCategory(nil)
	actorID := uuid.New()

	created, err := f.service.CreateCourse(t.Context(), actorID, NewCourse{
		CategoryID: catID,
		Code:       "CS101",
		Title:      "Intro to CS",
		Summary:    `<p>Welcome <strong>students</strong>!</p><script>alert(1)</script><a href="https://example.edu">Syllabus</a><a href="javascript:alert(2)">Bad</a>`,
	})
	if err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	if !created.Visible || created.CourseFormat != FormatTopics || created.HiddenSections != HiddenSectionsCollapsed ||
		created.CourseLayout != LayoutAllSections || created.ForceLanguage != ForceLanguageNone ||
		created.AnnouncementsCount != DefaultAnnouncementsCount || !created.ShowGrades || !created.ShowActivityDates ||
		created.MaxUploadBytes != SiteMaxUploadBytes || created.CompletionEnabled || !created.ShowCompletionConditions ||
		created.GroupMode != GroupModeNone || created.ForceGroupMode {
		t.Errorf("unexpected defaults: %+v", created)
	}
	if strings.Contains(created.Summary, "<script") || strings.Contains(created.Summary, "javascript:") {
		t.Errorf("XSS survived sanitization: %q", created.Summary)
	}
	if !strings.Contains(created.Summary, "<strong>students</strong>") || !strings.Contains(created.Summary, `href="https://example.edu"`) {
		t.Errorf("safe HTML stripped: %q", created.Summary)
	}

	// Plain text & Markdown summaries remain intact; empty editor HTML collapses to "".
	mdCourse, err := f.service.CreateCourse(t.Context(), actorID, NewCourse{
		CategoryID: catID,
		Code:       "CS102",
		Title:      "Legacy Markdown",
		Summary:    "# Heading\n\n- Item 1\n- Item 2",
	})
	if err != nil {
		t.Fatalf("CreateCourse markdown: %v", err)
	}
	if mdCourse.Summary != "# Heading\n\n- Item 1\n- Item 2" {
		t.Errorf("markdown summary altered: %q", mdCourse.Summary)
	}

	emptyCourse, err := f.service.CreateCourse(t.Context(), actorID, NewCourse{
		CategoryID: catID,
		Code:       "CS103",
		Title:      "Empty Editor",
		Summary:    "<p><br></p>",
	})
	if err != nil {
		t.Fatalf("CreateCourse empty html: %v", err)
	}
	if emptyCourse.Summary != "" {
		t.Errorf("empty editor HTML = %q, want empty", emptyCourse.Summary)
	}
}

func TestCourseValidationRules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	catID := f.store.addCategory(nil)
	actorID := uuid.New()

	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	before := start.Add(-time.Hour)
	badCount := 11
	negCount := -1
	overUpload := SiteMaxUploadBytes + 1
	zeroUpload := int64(0)

	cases := []struct {
		name  string
		input NewCourse
		field string
	}{
		{
			name:  "end_date equals start_date",
			input: NewCourse{CategoryID: catID, Code: "C1", Title: "T", StartDate: &start, EndDate: &start},
			field: "end_date",
		},
		{
			name:  "end_date before start_date",
			input: NewCourse{CategoryID: catID, Code: "C2", Title: "T", StartDate: &start, EndDate: &before},
			field: "end_date",
		},
		{
			name:  "invalid course_format",
			input: NewCourse{CategoryID: catID, Code: "C3", Title: "T", CourseFormat: "kanban"},
			field: "course_format",
		},
		{
			name:  "invalid hidden_sections",
			input: NewCourse{CategoryID: catID, Code: "C4", Title: "T", HiddenSections: "blurred"},
			field: "hidden_sections",
		},
		{
			name:  "invalid course_layout",
			input: NewCourse{CategoryID: catID, Code: "C5", Title: "T", CourseLayout: "tabs"},
			field: "course_layout",
		},
		{
			name:  "invalid force_language",
			input: NewCourse{CategoryID: catID, Code: "C6", Title: "T", ForceLanguage: "fr"},
			field: "force_language",
		},
		{
			name:  "announcements_count above max",
			input: NewCourse{CategoryID: catID, Code: "C7", Title: "T", AnnouncementsCount: &badCount},
			field: "announcements_count",
		},
		{
			name:  "announcements_count negative",
			input: NewCourse{CategoryID: catID, Code: "C8", Title: "T", AnnouncementsCount: &negCount},
			field: "announcements_count",
		},
		{
			name:  "max_upload_bytes above site limit",
			input: NewCourse{CategoryID: catID, Code: "C9", Title: "T", MaxUploadBytes: &overUpload},
			field: "max_upload_bytes",
		},
		{
			name:  "max_upload_bytes zero",
			input: NewCourse{CategoryID: catID, Code: "C10", Title: "T", MaxUploadBytes: &zeroUpload},
			field: "max_upload_bytes",
		},
		{
			name:  "invalid group_mode",
			input: NewCourse{CategoryID: catID, Code: "C11", Title: "T", GroupMode: "secret"},
			field: "group_mode",
		},
		{
			name:  "too many tags",
			input: NewCourse{CategoryID: catID, Code: "C12", Title: "T", Tags: makeUniqueTags(maxCourseTags + 1)},
			field: "tags",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := f.service.CreateCourse(t.Context(), actorID, tc.input)
			var valErr *apperr.ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("err = %v, want ValidationError on %s", err, tc.field)
			}
			if _, ok := valErr.Fields[tc.field]; !ok {
				t.Errorf("validation fields = %v, want key %q", valErr.Fields, tc.field)
			}
		})
	}
}

func makeUniqueTags(n int) []string {
	out := make([]string, n)
	for i := range n {
		out[i] = "tag-" + uuid.NewString()[:8]
	}
	return out
}

func TestCourseImageLifecycleAndSecurity(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	catID := f.store.addCategory(nil)
	actorID := uuid.New()

	created, err := f.service.CreateCourse(t.Context(), actorID, NewCourse{
		CategoryID: catID, Code: "IMG101", Title: "Images",
	})
	if err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}

	// SVG and invalid payloads must be rejected.
	for name, payload := range map[string][]byte{
		"svg":      []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"gif":      []byte("GIF89a\x01\x00\x01\x00\x00\xff\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x00;"),
		"fake png": []byte("\x89PNG\r\n\x1a\nnot-a-real-png"),
		"empty":    {},
	} {
		if _, err = f.service.SetCourseImage(t.Context(), actorID, created.ID, bytes.NewReader(payload)); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%s upload err = %v, want ErrValidation", name, err)
		}
	}

	// Valid PNG succeeds and stores under a random UUID key.
	pngBytes := makePNG(t, 32, 32)
	uploaded, err := f.service.SetCourseImage(t.Context(), actorID, created.ID, bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("SetCourseImage PNG: %v", err)
	}
	if !strings.HasPrefix(uploaded.URL, ImageURLPrefix) || uploaded.ContentType != "image/png" {
		t.Fatalf("unexpected upload: %+v", uploaded)
	}
	firstFile := strings.TrimPrefix(uploaded.URL, ImageURLPrefix)

	// Draft course image is hidden from anonymous callers (404), allowed for editor.
	if _, err = f.service.OpenCourseImage(t.Context(), nil, firstFile); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("anonymous draft image err = %v, want ErrNotFound", err)
	}
	opened, err := f.service.OpenCourseImage(t.Context(), &actorID, firstFile)
	if err != nil {
		t.Fatalf("editor draft image: %v", err)
	}
	body, readErr := io.ReadAll(opened.Body)
	if closeErr := opened.Body.Close(); readErr != nil || closeErr != nil {
		t.Fatalf("read/close draft image: read=%v close=%v", readErr, closeErr)
	}
	if opened.Open || !bytes.Equal(body, pngBytes) {
		t.Errorf("opened draft image mismatch: open=%v len=%d", opened.Open, len(body))
	}

	// Publishing makes the image publicly accessible to anonymous callers.
	if _, err = f.service.PublishCourse(t.Context(), actorID, created.ID); err != nil {
		t.Fatalf("PublishCourse: %v", err)
	}
	pubOpened, err := f.service.OpenCourseImage(t.Context(), nil, firstFile)
	if err != nil {
		t.Fatalf("anonymous published image: %v", err)
	}
	if closeErr := pubOpened.Body.Close(); closeErr != nil {
		t.Fatalf("close published image: %v", closeErr)
	}
	if !pubOpened.Open {
		t.Error("published open image should report Open=true")
	}

	// Replacing with JPEG removes the old PNG object and invalidates its URL.
	jpgBytes := makeJPEG(t, 24, 24)
	replaced, err := f.service.SetCourseImage(t.Context(), actorID, created.ID, bytes.NewReader(jpgBytes))
	if err != nil {
		t.Fatalf("SetCourseImage JPEG: %v", err)
	}
	if replaced.ContentType != "image/jpeg" || replaced.URL == uploaded.URL {
		t.Fatalf("unexpected replacement: %+v", replaced)
	}
	if _, err = f.service.OpenCourseImage(t.Context(), nil, firstFile); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("replaced image still served: %v", err)
	}
	if _, exists := f.files.objects[imageStoragePrefix+firstFile]; exists {
		t.Error("replaced image file was not deleted from storage")
	}

	// Deleting removes the active cover image from DB and storage.
	secondFile := strings.TrimPrefix(replaced.URL, ImageURLPrefix)
	if err = f.service.DeleteCourseImage(t.Context(), actorID, created.ID); err != nil {
		t.Fatalf("DeleteCourseImage: %v", err)
	}
	if _, err = f.service.OpenCourseImage(t.Context(), nil, secondFile); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("deleted image still served: %v", err)
	}
	if _, exists := f.files.objects[imageStoragePrefix+secondFile]; exists {
		t.Error("deleted image file was not deleted from storage")
	}
}

func TestCourseTagsNormalizationAndAutocomplete(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	catID := f.store.addCategory(nil)
	actorID := uuid.New()

	created, err := f.service.CreateCourse(t.Context(), actorID, NewCourse{
		CategoryID: catID,
		Code:       "TAG101",
		Title:      "Tagged Course",
		Tags:       []string{"  Computer   Science ", "computer science", "Algorithms", "   ", "AI"},
	})
	if err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	want := []string{"Computer Science", "Algorithms", "AI"}
	if !slices.Equal(created.Tags, want) {
		t.Errorf("created.Tags = %v, want %v", created.Tags, want)
	}

	suggestions, err := f.service.SearchCourseTags(t.Context(), "  al")
	if err != nil {
		t.Fatalf("SearchCourseTags: %v", err)
	}
	if !slices.Equal(suggestions, []string{"Algorithms"}) {
		t.Errorf("suggestions = %v, want [Algorithms]", suggestions)
	}

	// Updating tags replaces the list cleanly.
	updated, err := f.service.UpdateCourse(t.Context(), actorID, created.ID, CourseChanges{
		SetTags: true,
		Tags:    []string{"Mathematics"},
	})
	if err != nil {
		t.Fatalf("UpdateCourse tags: %v", err)
	}
	if !slices.Equal(updated.Tags, []string{"Mathematics"}) {
		t.Errorf("updated.Tags = %v, want [Mathematics]", updated.Tags)
	}
}
