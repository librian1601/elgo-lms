package api

// Integration tests for M6B-01: expanded course settings (6 collapsible
// sections), id_number uniqueness, schedule date validation, visibility hiding,
// sanitized HTML summary, safe raster cover images, course tags + autocomplete,
// and course max_upload_bytes enforcement across file resources and assignments.

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
)

func (it *integration) removeCourseTagsAfterTest(t *testing.T, names ...string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		lower := make([]string, len(names))
		for i, name := range names {
			lower[i] = strings.ToLower(name)
		}
		if _, err := it.pool.Exec(ctx, "DELETE FROM course_tags WHERE name_key = ANY($1)", lower); err != nil {
			t.Errorf("delete test course_tags: %v", err)
		}
	})
}

func testJPEGBytes(t *testing.T, r, g, b uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	c := color.RGBA{R: r, G: g, B: b, A: 255}
	for y := range 24 {
		for x := range 24 {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestIntegrationCourseAuthoringSettingsAndTags(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	teacher := it.member(t, "course_creator")
	student := it.member(t, "student")
	cat := it.category(t, admin.token, nil, 0)

	start := time.Date(2026, 8, 1, 1, 30, 0, 0, time.UTC)
	end := time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC)
	idNum := "ID-" + uniqueName()[:10]
	tagPrefix := "m6b" + uniqueName()[:6]
	tagOne := tagPrefix + "-Alpha"
	tagTwo := tagPrefix + "-Beta"
	tagThree := tagPrefix + "-Gamma"
	it.removeCourseTagsAfterTest(t, tagOne, tagTwo, tagThree)
	visibleFalse := false
	announcements := 3
	showGradesFalse := false
	showDatesFalse := false
	maxUpload := int64(5 << 20)
	completionTrue := true
	showCompFalse := false
	forceGroupTrue := true
	formatWeekly := generated.CourseFormatWeekly
	hiddenInvis := generated.CourseHiddenSectionsInvisible
	layoutOne := generated.CourseLayoutOneSectionPerPage
	langID := generated.CourseForceLanguageID
	groupSep := generated.CourseGroupModeSeparate
	xssSummary := `<p>Silabus <strong>Algoritma</strong></p><script>alert(1)</script><img src=x onerror=alert(2)><a href="https://elgo.example.edu">Docs</a><a href="javascript:alert(3)">Bad</a>`
	tagsInput := []string{tagOne, strings.ToLower(tagOne), tagTwo}

	req := newCourseRequest(cat.Id)
	req.IdNumber = &idNum
	req.Summary = &xssSummary
	req.Visible = &visibleFalse
	req.StartDate = &start
	req.EndDate = &end
	req.CourseFormat = &formatWeekly
	req.HiddenSections = &hiddenInvis
	req.CourseLayout = &layoutOne
	req.ForceLanguage = &langID
	req.AnnouncementsCount = &announcements
	req.ShowGrades = &showGradesFalse
	req.ShowActivityDates = &showDatesFalse
	req.MaxUploadBytes = &maxUpload
	req.CompletionEnabled = &completionTrue
	req.ShowCompletionConditions = &showCompFalse
	req.GroupMode = &groupSep
	req.ForceGroupMode = &forceGroupTrue
	req.Tags = &tagsInput
	req.SelfEnrolEnabled = refOf(true)

	created := it.course(t, teacher.token, req)
	if created.IdNumber == nil || *created.IdNumber != idNum {
		t.Fatalf("id_number = %v, want %q", created.IdNumber, idNum)
	}
	if created.Visible || created.CourseFormat != formatWeekly || created.HiddenSections != hiddenInvis ||
		created.CourseLayout != layoutOne || created.ForceLanguage != langID ||
		created.AnnouncementsCount != announcements || created.ShowGrades || created.ShowActivityDates ||
		created.MaxUploadBytes != maxUpload || !created.CompletionEnabled || created.ShowCompletionConditions ||
		created.GroupMode != groupSep || !created.ForceGroupMode {
		t.Fatalf("created course settings mismatch: %+v", created)
	}
	if created.StartDate == nil || !created.StartDate.Equal(start) || created.EndDate == nil || !created.EndDate.Equal(end) {
		t.Fatalf("dates = %v .. %v, want %v .. %v", created.StartDate, created.EndDate, start, end)
	}
	if strings.Contains(created.Summary, "<script") || strings.Contains(created.Summary, "onerror") ||
		strings.Contains(created.Summary, "javascript:") {
		t.Fatalf("XSS leaked into summary: %q", created.Summary)
	}
	if !strings.Contains(created.Summary, "<strong>Algoritma</strong>") ||
		!strings.Contains(created.Summary, `href="https://elgo.example.edu"`) {
		t.Fatalf("safe summary HTML lost: %q", created.Summary)
	}
	if !slices.Equal(created.Tags, []string{tagOne, tagTwo}) {
		t.Fatalf("created.Tags = %v, want [%s %s]", created.Tags, tagOne, tagTwo)
	}

	// Duplicate id_number (case-insensitive) is rejected with 409 id_number_taken.
	dupIDReq := newCourseRequest(cat.Id)
	lowerID := strings.ToLower(idNum)
	dupIDReq.IdNumber = &lowerID
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: "/api/v1/courses", token: teacher.token, body: dupIDReq,
	}), course.CodeIDNumberTaken)

	// Invalid date range (end_date <= start_date) and out-of-range settings -> 400.
	badDateReq := newCourseRequest(cat.Id)
	badEnd := start.Add(-time.Minute)
	badDateReq.StartDate = &start
	badDateReq.EndDate = &badEnd
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: "/api/v1/courses", token: teacher.token, body: badDateReq,
	})

	overUploadReq := newCourseRequest(cat.Id)
	tooBig := course.SiteMaxUploadBytes + 1
	overUploadReq.MaxUploadBytes = &tooBig
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: "/api/v1/courses", token: teacher.token, body: overUploadReq,
	})

	// Hidden course (visible=false) stays invisible even after publish:
	// anonymous -> 404, enrolled student -> 403 & absent from catalog/mine, self-enrol -> 403.
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: coursePath(created.Id, "publish"), token: teacher.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: coursePath(created.Id)})
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: coursePath(created.Id, "enrol"), token: student.token})

	// Manually enrol student while course is hidden; student still cannot view until visible=true.
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(created.Id, "enrollments"), token: teacher.token,
		body: generated.CreateEnrollmentRequest{UserId: student.ID},
	})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: coursePath(created.Id), token: student.token})
	if got := it.listCourses(t, student.token, "/api/v1/courses/mine", nil); slices.Contains(got, created.Id) {
		t.Errorf("hidden course appeared in student /courses/mine")
	}
	if got := it.listCourses(t, "", "/api/v1/courses", url.Values{"search": {idNum}}); slices.Contains(got, created.Id) {
		t.Errorf("hidden course appeared in public catalog")
	}

	// Teacher & admin CAN still read and list their hidden course.
	detail := decode[generated.CourseDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(created.Id), token: teacher.token,
	}))
	if !slices.Equal(detail.Tags, []string{tagOne, tagTwo}) {
		t.Errorf("GET detail tags = %v", detail.Tags)
	}

	// Course tags autocomplete works for signed-in users and refuses anonymous callers.
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: "/api/v1/course-tags?q=" + tagPrefix})
	tagList := decode[generated.CourseTagList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/course-tags?q=" + strings.ToUpper(tagPrefix), token: teacher.token,
	}))
	if !slices.Equal(tagList.Items, []string{tagOne, tagTwo}) {
		t.Errorf("course-tags autocomplete = %v, want [%s %s]", tagList.Items, tagOne, tagTwo)
	}

	// PATCH updates 6 setting groups, clears nullable fields, turns visible=true, and replaces tags.
	visibleTrue := true
	formatSingle := generated.CourseFormatSingleActivity
	langEN := generated.CourseForceLanguageEN
	groupVis := generated.CourseGroupModeVisible
	newTags := []string{tagThree}
	updated := decode[generated.Course](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(created.Id), token: teacher.token,
		body: generated.UpdateCourseRequest{
			IdNumber:      nullable.NewNullNullable[string](),
			StartDate:     nullable.NewNullNullable[time.Time](),
			EndDate:       nullable.NewNullNullable[time.Time](),
			Visible:       &visibleTrue,
			CourseFormat:  &formatSingle,
			ForceLanguage: &langEN,
			GroupMode:     &groupVis,
			Tags:          &newTags,
		},
	}))
	if !updated.Visible || updated.IdNumber != nil || updated.StartDate != nil || updated.EndDate != nil ||
		updated.CourseFormat != formatSingle || updated.ForceLanguage != langEN || updated.GroupMode != groupVis ||
		!slices.Equal(updated.Tags, newTags) {
		t.Fatalf("updated course mismatch: %+v", updated)
	}

	// Now visible=true & published & public -> anonymous and student can view it,
	// and public catalog includes its updated tags.
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: coursePath(created.Id)})
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: coursePath(created.Id), token: student.token})
	listRes := decode[generated.CourseList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/courses?search=" + url.QueryEscape(req.Code),
	}))
	if len(listRes.Items) != 1 || !slices.Equal(listRes.Items[0].Tags, newTags) {
		t.Errorf("catalog item tags = %+v", listRes.Items)
	}

	// Soft-deleting the course removes its orphaned tags from autocomplete.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: coursePath(created.Id), token: admin.token})
	afterDelete := decode[generated.CourseTagList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/course-tags?q=" + tagPrefix, token: teacher.token,
	}))
	if len(afterDelete.Items) != 0 {
		t.Errorf("course-tags after course delete = %v, want empty", afterDelete.Items)
	}
}

func TestIntegrationCourseCoverImage(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	teacher := it.member(t, "course_creator")
	student := it.member(t, "student")
	cat := it.category(t, admin.token, nil, 0)

	created := it.course(t, teacher.token, newCourseRequest(cat.Id))
	imgEndpoint := coursePath(created.Id, "image")

	// Unauthorized student cannot upload or delete course image.
	pngData := testPNGBytes(t, 31, 78, 70)
	if res := it.upload(t, student.token, imgEndpoint, "cover.png", pngData, nil); res.status != http.StatusForbidden {
		t.Fatalf("student upload = %d, want 403", res.status)
	}
	it.expect(t, http.StatusForbidden, call{method: http.MethodDelete, path: imgEndpoint, token: student.token})

	// Reject SVG (even disguised as .png) and corrupted PNG bytes.
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if res := it.upload(t, teacher.token, imgEndpoint, "cover.png", svg, nil); res.status != http.StatusBadRequest {
		t.Fatalf("svg upload = %d %s, want 400", res.status, res.body)
	}
	if res := it.upload(t, teacher.token, imgEndpoint, "broken.png", []byte("\x89PNG\r\n\x1a\nbroken"), nil); res.status != http.StatusBadRequest {
		t.Fatalf("broken png upload = %d %s, want 400", res.status, res.body)
	}

	// Valid PNG upload succeeds (201) and appears on GET /api/v1/courses/{id}.
	uploadRes := it.upload(t, teacher.token, imgEndpoint, "cover.png", pngData, nil)
	if uploadRes.status != http.StatusCreated {
		t.Fatalf("valid png upload = %d %s, want 201", uploadRes.status, uploadRes.body)
	}
	uploaded := decode[generated.CourseImageUploadResponse](t, uploadRes)
	if !strings.HasPrefix(uploaded.ImageUrl, course.ImageURLPrefix) ||
		!strings.HasSuffix(uploaded.ImageUrl, ".png") || uploaded.ContentType != "image/png" {
		t.Fatalf("unexpected upload response: %+v", uploaded)
	}
	detail := decode[generated.CourseDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(created.Id), token: teacher.token,
	}))
	if detail.ImageUrl == nil || *detail.ImageUrl != uploaded.ImageUrl {
		t.Fatalf("detail.ImageUrl = %v, want %q", detail.ImageUrl, uploaded.ImageUrl)
	}

	// Draft course cover image: anonymous -> 404, un-enrolled student -> 403, teacher -> 200 with nosniff + sandbox CSP.
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: uploaded.ImageUrl})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: uploaded.ImageUrl, token: student.token})
	draftImg := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: uploaded.ImageUrl, token: teacher.token})
	if draftImg.header.Get("X-Content-Type-Options") != "nosniff" ||
		draftImg.header.Get("Content-Security-Policy") != "default-src 'none'; sandbox" ||
		draftImg.header.Get("Cache-Control") != "private, no-store" ||
		draftImg.header.Get("Content-Type") != "image/png" ||
		!bytes.Equal(draftImg.body, pngData) {
		t.Fatalf("draft image headers/body mismatch: headers=%v len=%d", draftImg.header, len(draftImg.body))
	}

	// Publish course (public + visible=true): anonymous caller can now load the image with immutable cache.
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: coursePath(created.Id, "publish"), token: teacher.token})
	pubImg := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: uploaded.ImageUrl})
	if pubImg.header.Get("X-Content-Type-Options") != "nosniff" ||
		pubImg.header.Get("Content-Security-Policy") != "default-src 'none'; sandbox" ||
		!strings.Contains(pubImg.header.Get("Cache-Control"), "immutable") ||
		!bytes.Equal(pubImg.body, pngData) {
		t.Fatalf("published image headers/body mismatch: headers=%v", pubImg.header)
	}

	// Hiding the course immediately blocks anonymous access to the image again.
	visibleFalse := false
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(created.Id), token: teacher.token,
		body: generated.UpdateCourseRequest{Visible: &visibleFalse},
	})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: uploaded.ImageUrl})

	// Restore visible=true and replace PNG with JPEG: old URL becomes 404 and old file is deleted from disk.
	visibleTrue := true
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(created.Id), token: teacher.token,
		body: generated.UpdateCourseRequest{Visible: &visibleTrue},
	})
	oldFilename := strings.TrimPrefix(uploaded.ImageUrl, course.ImageURLPrefix)
	jpgData := testJPEGBytes(t, 200, 120, 40)
	replaceRes := it.upload(t, teacher.token, imgEndpoint, "cover.jpg", jpgData, nil)
	if replaceRes.status != http.StatusCreated {
		t.Fatalf("replace jpeg = %d %s, want 201", replaceRes.status, replaceRes.body)
	}
	replaced := decode[generated.CourseImageUploadResponse](t, replaceRes)
	if replaced.ImageUrl == uploaded.ImageUrl || replaced.ContentType != "image/jpeg" {
		t.Fatalf("unexpected replaced image: %+v", replaced)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: uploaded.ImageUrl})
	if _, statErr := os.Stat(filepath.Join(it.uploads, "courses", "images", oldFilename)); !os.IsNotExist(statErr) {
		t.Errorf("replaced image still exists on disk: %v", statErr)
	}
	newImg := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: replaced.ImageUrl})
	wantCfg, _, err := image.DecodeConfig(bytes.NewReader(jpgData))
	if err != nil {
		t.Fatalf("decode input jpeg: %v", err)
	}
	gotCfg, gotFmt, err := image.DecodeConfig(bytes.NewReader(newImg.body))
	if newImg.header.Get("Content-Type") != "image/jpeg" || err != nil || gotFmt != "jpeg" ||
		gotCfg.Width != wantCfg.Width || gotCfg.Height != wantCfg.Height || int64(len(newImg.body)) != replaced.FileSize {
		t.Errorf("replaced image fetch mismatch: content-type=%s fmt=%s cfg=%+v len=%d fileSize=%d err=%v",
			newImg.header.Get("Content-Type"), gotFmt, gotCfg, len(newImg.body), replaced.FileSize, err)
	}

	// Delete image clears image_url and removes file from disk.
	newFilename := strings.TrimPrefix(replaced.ImageUrl, course.ImageURLPrefix)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: imgEndpoint, token: teacher.token})
	afterDel := decode[generated.CourseDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(created.Id), token: teacher.token,
	}))
	if afterDel.ImageUrl != nil {
		t.Errorf("image_url after delete = %v, want nil", *afterDel.ImageUrl)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: replaced.ImageUrl})
	if _, statErr := os.Stat(filepath.Join(it.uploads, "courses", "images", newFilename)); !os.IsNotExist(statErr) {
		t.Errorf("deleted image still exists on disk: %v", statErr)
	}
}

func TestIntegrationCourseMaxUploadBytesEnforcement(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	teacher := it.member(t, "course_creator")
	student := it.member(t, "student")
	cat := it.category(t, admin.token, nil, 0)

	// Create a published course with a tight 1 KiB upload limit.
	limit1KiB := int64(1024)
	req := newCourseRequest(cat.Id)
	req.MaxUploadBytes = &limit1KiB
	created := it.course(t, teacher.token, req)
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: coursePath(created.Id, "publish"), token: teacher.token})
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(created.Id, "enrollments"), token: teacher.token,
		body: generated.CreateEnrollmentRequest{UserId: student.ID},
	})
	sec := decode[generated.Section](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(created.Id, "sections"), token: teacher.token,
		body: generated.CreateSectionRequest{Title: "Week 1"},
	}))

	// 1. File resource upload enforces course max_upload_bytes (1024).
	filePath := "/api/v1/courses/" + created.Id.String() + "/sections/" + sec.Id.String() + "/activities/file"
	if res := it.upload(t, teacher.token, filePath, "ok.txt", bytes.Repeat([]byte("a"), 512),
		map[string]string{"title": "Small handout"}); res.status != http.StatusCreated {
		t.Fatalf("512B file resource = %d %s, want 201", res.status, res.body)
	}
	if res := it.upload(t, teacher.token, filePath, "big.txt", bytes.Repeat([]byte("a"), 2048),
		map[string]string{"title": "Too big handout"}); res.status != http.StatusBadRequest {
		t.Fatalf("2048B file resource = %d %s, want 400", res.status, res.body)
	}

	// 2. Assignment creation rejects max_file_size_bytes > course max_upload_bytes,
	//    and defaults omitted max_file_size_bytes down to the course limit.
	assignPath := "/api/v1/courses/" + created.Id.String() + "/sections/" + sec.Id.String() + "/assignments"
	tooLargeAssign := int64(2048)
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: assignPath, token: teacher.token,
		body: generated.CreateAssignmentRequest{Title: "Too Big", MaxFileSizeBytes: &tooLargeAssign},
	})
	assign := decode[generated.AssignmentDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: assignPath, token: teacher.token,
		body: generated.CreateAssignmentRequest{Title: "Lab 1"},
	}))
	if assign.MaxFileSizeBytes != limit1KiB {
		t.Fatalf("default assignment MaxFileSizeBytes = %d, want %d", assign.MaxFileSizeBytes, limit1KiB)
	}

	// 3. Student file submission enforces course max_upload_bytes dynamically, even
	//    if the teacher lowers the course limit after creating the assignment.
	it.handIn(t, http.StatusOK, student.token, assign.Id, handIn{filename: "work.txt", content: bytes.Repeat([]byte("b"), 512)})
	limit256 := int64(256)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(created.Id), token: teacher.token,
		body: generated.UpdateCourseRequest{MaxUploadBytes: &limit256},
	})
	it.handIn(t, http.StatusBadRequest, student.token, assign.Id, handIn{filename: "work2.txt", content: bytes.Repeat([]byte("b"), 512)})
}
