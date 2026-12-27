package api

// Integration tests for M7-03 Wave 4A: IMS Content Packages, from the upload
// over the isolated /pkg route to replacement, completion, the recycle bin and
// the orphan cleanup.

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/imscp"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip/pkgziptest"
)

type zipEntry = pkgziptest.Entry

// photosynthesis is a package of three pages, two of them below a heading.
func photosynthesis(t *testing.T) []byte {
	t.Helper()
	return pkgziptest.Zip(t,
		zipEntry{Name: "imsmanifest.xml", Body: pkgziptest.Manifest("Fotosintesis",
			`<item identifier="intro" identifierref="R1"><title>Pengantar</title></item>
			 <item identifier="unit"><title>Unit 1</title>
			   <item identifier="light" identifierref="R2"><title>Reaksi terang</title></item>
			   <item identifier="dark" identifierref="R3"><title>Reaksi gelap</title></item>
			 </item>`,
			`<resource identifier="R1" type="webcontent" href="index.html"><file href="index.html"/><file href="assets/style.css"/></resource>
			 <resource identifier="R2" type="webcontent" href="unit%201/light.html"/>
			 <resource identifier="R3" type="webcontent" href="unit%201/dark.html?mode=a#top"/>`)},
		zipEntry{Name: "index.html", Body: `<link rel="stylesheet" href="./assets/style.css"><p>Pengantar</p>`},
		zipEntry{Name: "assets/style.css", Body: "p{margin:0}"},
		zipEntry{Name: "unit 1/light.html", Body: "<p>Terang</p>"},
		zipEntry{Name: "unit 1/dark.html", Body: "<p>Gelap</p>"},
	)
}

func imscpPath(activityID uuid.UUID, rest ...string) string {
	return "/api/v1/imscp/" + activityID.String() + strings.Join(append([]string{""}, rest...), "/")
}

func (it *integration) patchImscp(t *testing.T, token string, activityID uuid.UUID, fields map[string]string, archive []byte) reply {
	t.Helper()
	return it.patchPackage(t, token, imscpPath(activityID), fields, archive)
}

// patchPackage sends a multipart update; a nil archive leaves the package alone.
func (it *integration) patchPackage(t *testing.T, token, path string, fields map[string]string, archive []byte) reply {
	t.Helper()
	return it.patchPackageAs(t, token, path, "baru.zip", fields, archive)
}

func (it *integration) patchPackageAs(t *testing.T, token, path, filename string, fields map[string]string, archive []byte) reply {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	var errs []error
	for name, value := range fields {
		errs = append(errs, writer.WriteField(name, value))
	}
	if archive != nil {
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatalf("form: %v", err)
		}
		_, err = part.Write(archive)
		errs = append(errs, err)
	}
	if err := errors.Join(append(errs, writer.Close())...); err != nil {
		t.Fatalf("form: %v", err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPatch, it.server.URL+path, &body)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := it.server.Client().Do(req)
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	raw, err := io.ReadAll(res.Body)
	if err = errors.Join(err, res.Body.Close()); err != nil {
		t.Fatalf("patch: %v", err)
	}
	return reply{status: res.StatusCode, header: res.Header, body: raw}
}

func (it *integration) launch(t *testing.T, token string, activityID uuid.UUID) generated.PackageLaunch {
	t.Helper()
	return decode[generated.PackageLaunch](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: imscpPath(activityID, "launch"), token: token,
	}))
}

func (it *integration) visit(t *testing.T, token string, activityID uuid.UUID, itemID string) generated.ImscpProgress {
	t.Helper()
	return decode[generated.ImscpProgress](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: imscpPath(activityID, "progress"), token: token,
		body: generated.RecordImscpProgressRequest{ItemId: itemID},
	}))
}

// packageKeys returns the reported storage keys that belong to the activity.
func (it *integration) packageKeys(t *testing.T, activityID uuid.UUID) []string {
	t.Helper()
	var found []string
	for _, reporter := range it.reporters {
		keys, err := reporter.ReferencedStorageKeys(t.Context())
		if err != nil {
			t.Fatalf("ReferencedStorageKeys: %v", err)
		}
		for _, key := range keys {
			if strings.Contains(key, "/packages/"+activityID.String()+"/") {
				found = append(found, key)
			}
		}
	}
	return found
}

func newImscp(t *testing.T, it *integration, c classroom) generated.ImscpDetail {
	t.Helper()
	created := it.upload(t, c.teacher.token, coursePath(c.course.Id, "sections", c.week.Id.String(), "imscp"),
		"fotosintesis.zip", photosynthesis(t), map[string]string{"title": "Paket Fotosintesis", "summary": "Bacaan"})
	if created.status != http.StatusCreated {
		t.Fatalf("create = %d %s", created.status, created.body)
	}
	return decode[generated.ImscpDetail](t, created)
}

func TestIntegrationImscpLifecycle(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	c := newClassroom(t, it)
	createPath := coursePath(c.course.Id, "sections", c.week.Id.String(), "imscp")

	// Only staff add packages, and strangers learn nothing.
	if denied := it.upload(t, c.student.token, createPath, "a.zip", photosynthesis(t), map[string]string{"title": "X"}); denied.status != http.StatusForbidden {
		t.Errorf("student create = %d %s", denied.status, denied.body)
	}
	created := newImscp(t, it, c)
	id := created.Activity.Id
	if created.Activity.Kind != generated.ActivityKindImscp || !created.CanManage || !created.Activity.IsVisible {
		t.Errorf("created = %+v", created.Activity)
	}
	pack := created.Package
	if pack.ManifestTitle != "Fotosintesis" || pack.Filename != "fotosintesis.zip" || pack.PageCount != 3 ||
		pack.FileCount != 5 || pack.DefaultEntryPath != "index.html" || pack.Size != int64(len(photosynthesis(t))) {
		t.Errorf("package = %+v", pack)
	}
	if len(created.Toc) != 2 || created.Toc[1].Title != "Unit 1" || !created.Toc[1].Href.IsNull() || len(created.Toc[1].Items) != 2 ||
		created.Toc[1].Items[1].Href.MustGet() != "unit%201/dark.html?mode=a#top" {
		t.Errorf("toc = %+v", created.Toc)
	}
	if keys := it.packageKeys(t, id); len(keys) != 5 {
		t.Errorf("reported keys = %v, want 5", keys)
	}

	// The student reads through the isolated route, with no other credential
	// than the launch token.
	outsider := it.member(t, "student")
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: imscpPath(id), token: outsider.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: imscpPath(id, "launch"), token: outsider.token})
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodPost, path: imscpPath(id, "launch")})
	if detail := decode[generated.ImscpDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: imscpPath(id), token: c.student.token,
	})); detail.CanManage || detail.Progress.Completed || !detail.Progress.LastItemId.IsNull() || len(detail.Progress.VisitedItemIds) != 0 {
		t.Errorf("student detail = %+v", detail)
	}
	launch := it.launch(t, c.student.token, id)
	if launch.RevisionId != pack.RevisionId || launch.BasePath != "/pkg/"+launch.Token+"/" ||
		time.Until(launch.ExpiresAt) > pkgserve.TokenTTL || time.Until(launch.ExpiresAt) < pkgserve.TokenTTL-time.Minute {
		t.Errorf("launch = %+v", launch)
	}
	page := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + "index.html", origin: "null"})
	if !strings.Contains(string(page.body), "Pengantar") || page.header.Get("Content-Type") != "text/html; charset=utf-8" ||
		page.header.Get("X-Content-Type-Options") != "nosniff" || page.header.Get("Referrer-Policy") != "no-referrer" ||
		!strings.Contains(page.header.Get("Content-Security-Policy"), "connect-src 'none'") ||
		!strings.Contains(page.header.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Errorf("page = %q %v", page.body, page.header)
	}
	style := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + "assets/style.css", origin: "null"})
	if string(style.body) != "p{margin:0}" || style.header.Get("Cross-Origin-Resource-Policy") != "cross-origin" {
		t.Errorf("style sheet = %q %v", style.body, style.header)
	}
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + "unit%201/dark.html?mode=a"})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: launch.BasePath + "%2e%2e/index.html"})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: "/pkg/" + launch.Token[1:] + "/index.html"})

	// A replacement is a new revision: old tokens stop working, old files are
	// deleted, and progress is kept for the pages that are still there.
	it.visit(t, c.student.token, id, "intro")
	it.visit(t, c.student.token, id, "light")
	before := it.storedFiles(t)
	if denied := it.patchImscp(t, c.student.token, id, map[string]string{"title": "X"}, nil); denied.status != http.StatusForbidden {
		t.Errorf("student update = %d %s", denied.status, denied.body)
	}
	replacement := pkgziptest.Zip(t,
		zipEntry{Name: "imsmanifest.xml", Body: pkgziptest.Manifest("Edisi 2",
			`<item identifier="intro" identifierref="R1"><title>Pengantar</title></item><item identifier="new" identifierref="R2"><title>Baru</title></item>`,
			`<resource identifier="R1" href="index.html"/><resource identifier="R2" href="new.html"/>`)},
		zipEntry{Name: "index.html", Body: "<p>Edisi 2</p>"}, zipEntry{Name: "new.html", Body: "<p>Baru</p>"},
	)
	updated := it.patchImscp(t, c.teacher.token, id, map[string]string{"title": "Paket edisi 2"}, replacement)
	if updated.status != http.StatusOK {
		t.Fatalf("replace = %d %s", updated.status, updated.body)
	}
	second := decode[generated.ImscpDetail](t, updated)
	if second.Activity.Title != "Paket edisi 2" || second.Activity.Summary != "Bacaan" || second.Package.RevisionId == pack.RevisionId || second.Package.PageCount != 2 {
		t.Errorf("replaced = %+v %+v", second.Activity, second.Package)
	}
	if after := it.storedFiles(t); after != before-5+3 {
		t.Errorf("stored files = %d, want %d", after, before-5+3)
	}
	if keys := it.packageKeys(t, id); len(keys) != 3 || !strings.Contains(keys[0], second.Package.RevisionId.String()) {
		t.Errorf("reported keys = %v, want the 3 of the new revision", keys)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: launch.BasePath + "index.html"})
	launch = it.launch(t, c.student.token, id)
	if page = it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + "index.html"}); string(page.body) != "<p>Edisi 2</p>" {
		t.Errorf("page after replacement = %q", page.body)
	}
	progress := decode[generated.ImscpDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: imscpPath(id), token: c.student.token,
	})).Progress
	if !slices.Equal(progress.VisitedItemIds, []string{"intro"}) || !progress.LastItemId.IsNull() {
		t.Errorf("progress after replacement = %+v", progress)
	}

	// A rejected replacement changes nothing and leaves no files.
	before = it.storedFiles(t)
	bad := it.patchImscp(t, c.teacher.token, id, map[string]string{"title": "Rusak"}, pkgziptest.Zip(t, zipEntry{Name: "index.html", Body: "x"}))
	if bad.status != http.StatusBadRequest || dbErrCode(t, bad) != pkgzip.CodeManifestMissing || it.storedFiles(t) != before {
		t.Errorf("bad replacement = %d %s, files %d, want %d", bad.status, bad.body, it.storedFiles(t), before)
	}

	// Hidden from students, and not with an unpublished title change.
	if hidden := it.patchImscp(t, c.teacher.token, id, map[string]string{"is_visible": "false"}, nil); hidden.status != http.StatusOK {
		t.Fatalf("hide = %d %s", hidden.status, hidden.body)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodPost, path: imscpPath(id, "launch"), token: c.student.token})

	// The section cannot be deleted while it holds the package.
	blocked := it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token,
	})
	if code := dbErrCode(t, blocked); code != "section_not_empty" {
		t.Errorf("section delete code = %q", code)
	}

	// In the recycle bin the package is not served, but its files are kept.
	launch = it.launch(t, c.teacher.token, id)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: "/api/v1/activities/" + id.String(), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: launch.BasePath + "index.html"})
	if keys := it.packageKeys(t, id); len(keys) != 3 {
		t.Errorf("reported keys in the recycle bin = %v, want 3", keys)
	}
	trashed := decode[generated.TrashList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/admin/trash?entity_type=activity&q=edisi", token: admin.token,
	}))
	index := slices.IndexFunc(trashed.Items, func(item generated.TrashItem) bool { return item.Id == id })
	if index < 0 || trashed.Items[index].EstimatedBytes != second.Package.TotalExtractedBytes {
		t.Errorf("recycle bin = %+v, want %d bytes", trashed.Items, second.Package.TotalExtractedBytes)
	}
	it.expect(t, http.StatusNoContent, call{method: http.MethodPost, path: "/api/v1/admin/trash/activity/" + id.String() + "/restore", token: admin.token})
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + "index.html"})

	// Purging deletes the rows and the files.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: "/api/v1/activities/" + id.String(), token: c.teacher.token})
	before = it.storedFiles(t)
	it.expect(t, http.StatusOK, call{method: http.MethodDelete, path: "/api/v1/admin/trash/activity/" + id.String(), token: admin.token})
	if after := it.storedFiles(t); after != before-3 {
		t.Errorf("stored files after the purge = %d, want %d", after, before-3)
	}
	if rows := it.countRows(t, "SELECT count(*) FROM imscp_packages WHERE activity_id = $1", id); rows != 0 {
		t.Errorf("package rows after the purge = %d", rows)
	}
}

func TestIntegrationImscpRejectsUnsafePackages(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	path := coursePath(c.course.Id, "sections", c.week.Id.String(), "imscp")
	limit := int64(4096)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(c.course.Id), token: c.teacher.token,
		body: generated.UpdateCourseRequest{MaxUploadBytes: &limit},
	})
	manifest := zipEntry{Name: "imsmanifest.xml", Body: pkgziptest.Manifest("T",
		`<item identifier="i" identifierref="R"><title>Page</title></item>`, `<resource identifier="R" href="index.html"/>`)}
	page := zipEntry{Name: "index.html", Body: "<p>x</p>"}
	noise := make([]string, 200)
	for i := range noise {
		noise[i] = uuid.NewString()
	}
	xxe := manifest
	xxe.Body = strings.Replace(xxe.Body, "<manifest", `<!DOCTYPE manifest [<!ENTITY x SYSTEM "file:///etc/passwd">]><manifest`, 1)

	before := it.storedFiles(t)
	for name, tt := range map[string]struct {
		filename string
		archive  []byte
		code     string
	}{
		"traversal":         {"a.zip", pkgziptest.Zip(t, manifest, page, zipEntry{Name: "../evil.html"}), pkgzip.CodeUnsafePath},
		"XXE":               {"a.zip", pkgziptest.Zip(t, xxe, page), pkgzip.CodeUnsafeXML},
		"larger than limit": {"a.zip", pkgziptest.Zip(t, manifest, page, zipEntry{Name: "a.txt", Body: strings.Join(noise, "")}), pkgzip.CodeTooLarge},
		"missing page":      {"a.zip", pkgziptest.Zip(t, manifest), pkgzip.CodeBrokenReference},
		"not a ZIP file":    {"a.zip", []byte("hello"), pkgzip.CodeInvalidZip},
		"other extension":   {"a.pdf", pkgziptest.Zip(t, manifest, page), pkgzip.CodeInvalidZip},
	} {
		rejected := it.upload(t, c.teacher.token, path, tt.filename, tt.archive, map[string]string{"title": "T"})
		if rejected.status != http.StatusBadRequest || dbErrCode(t, rejected) != tt.code {
			t.Errorf("%s = %d %s, want code %s", name, rejected.status, rejected.body, tt.code)
		}
	}
	if untitled := it.upload(t, c.teacher.token, path, "a.zip", pkgziptest.Zip(t, manifest, page), nil); untitled.status != http.StatusBadRequest {
		t.Errorf("without a title = %d", untitled.status)
	}
	if after := it.storedFiles(t); after != before {
		t.Errorf("rejected uploads left %d files", after-before)
	}
	if ids := it.listActivities(t, c.teacher.token, c.course.Id); len(ids) != 0 {
		t.Errorf("rejected uploads left activities %v", ids)
	}
}

func TestIntegrationImscpProgressCompletesTheActivity(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(c.course.Id), token: c.teacher.token,
		body: generated.UpdateCourseRequest{CompletionEnabled: refOf(true)},
	})
	id := newImscp(t, it, c).Activity.Id
	it.requireSubmit(t, c, id)
	events := it.events(imscp.EventProgressRecorded)

	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: imscpPath(id, "progress"), token: c.student.token,
		body: generated.RecordImscpProgressRequest{ItemId: "unit"}, // a heading
	})
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: imscpPath(id, "progress"), token: c.student.token,
		body: generated.RecordImscpProgressRequest{ItemId: "elsewhere"},
	})
	outsider := it.member(t, "student")
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: imscpPath(id, "progress"), token: outsider.token,
		body: generated.RecordImscpProgressRequest{ItemId: "intro"},
	})
	// Staff looking through the package do not complete it.
	it.visit(t, c.teacher.token, id, "intro")
	assertNoEvent(t, events)

	for i, tt := range []struct {
		item      string
		visited   []string
		completed bool
	}{
		{"dark", []string{"dark"}, false},
		{"intro", []string{"dark", "intro"}, false},
		{"dark", []string{"dark", "intro"}, false},
		{"light", []string{"dark", "intro", "light"}, true},
	} {
		progress := it.visit(t, c.student.token, id, tt.item)
		if progress.LastItemId.MustGet() != tt.item || !slices.Equal(progress.VisitedItemIds, tt.visited) || progress.Completed != tt.completed {
			t.Errorf("visit %d = %+v, want %+v", i+1, progress, tt)
		}
		event, ok := nextEvent(t, events).(imscp.ProgressRecorded)
		if !ok || event.UserID != c.student.ID || event.ActivityID != id || event.CourseID != c.course.Id || event.ItemID != tt.item || event.Completed != tt.completed {
			t.Errorf("event %d = %+v", i+1, event)
		}
	}
	waitDatabaseCompletionStatus(t, it, c.student.token, c.course.Id, id, generated.CompletionStatusCompleted)
}
