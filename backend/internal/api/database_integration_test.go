package api

// Integration tests for M7-02 Wave 3C: Database activity with dynamic
// instructor-defined fields, field-type locking once values exist, per-type
// validation (HTML sanitization, URL scheme enforcement, safe-raster image
// validation, course max_upload_bytes enforcement), allow_student_entries,
// open_at/close_at window, max_entries_per_user, require_approval workflow +
// completion events, search/filter/sort/pagination, single-entry prev/next
// navigation, formula-safe dynamic CSV export, section deletion guardrail,
// recycle bin file accounting/restore, and orphan cleanup key reporting.

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/database"
)

func dbErrCode(t *testing.T, r reply) string {
	t.Helper()
	return decode[struct {
		Code string `json:"code"`
	}](t, r).Code
}

func databasePath(activityID uuid.UUID, parts ...string) string {
	base := "/api/v1/databases/" + activityID.String()
	if len(parts) == 0 {
		return base
	}
	return base + "/" + strings.Join(parts, "/")
}

type dbMultipartFile struct {
	fieldID uuid.UUID
	name    string
	data    []byte
}

func makeIntegrationPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(2, 2, color.RGBA{R: 31, G: 78, B: 70, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func (it *integration) sendDatabaseEntry(
	t *testing.T,
	method string,
	path string,
	token string,
	values []map[string]any,
	files ...dbMultipartFile,
) reply {
	t.Helper()
	payloadBytes, err := json.Marshal(map[string]any{"values": values})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err = mw.WriteField("payload", string(payloadBytes)); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	for _, f := range files {
		part, partErr := mw.CreateFormFile("file_"+f.fieldID.String(), f.name)
		if partErr != nil {
			t.Fatalf("create file part: %v", partErr)
		}
		if _, partErr = part.Write(f.data); partErr != nil {
			t.Fatalf("write file part: %v", partErr)
		}
	}
	if err = mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}

	req, err := http.NewRequestWithContext(t.Context(), method, it.server.URL+path, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)

	res, err := it.server.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Errorf("close body: %v", closeErr)
		}
	}()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return reply{status: res.StatusCode, body: body, header: res.Header}
}

func waitDatabaseCompletionStatus(
	t *testing.T,
	it *integration,
	token string,
	courseID, activityID uuid.UUID,
	want generated.CompletionStatus,
) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		summary := decode[generated.CourseCompletionSummary](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet,
			path:   "/api/v1/courses/" + courseID.String() + "/completion",
			token:  token,
		}))
		for _, item := range summary.Activities {
			if item.ActivityId == activityID && item.Status == want {
				return
			}
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("database completion status for activity %s never reached %q", activityID, want)
}

func TestIntegrationDatabaseFullLifecycleSecurityApprovalAndTrash(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)

	admin := it.member(t, "system_admin")
	c := newClassroom(t, it)
	studentA := c.student
	studentB := it.enrolStudent(t, c)

	// Enable completion tracking and set a small course max_upload_bytes (4 KiB) so upload cap is verifiable.
	smallUploadCap := int64(4096)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   coursePath(c.course.Id),
		token:  c.teacher.token,
		body: generated.UpdateCourseRequest{
			MaxUploadBytes:    &smallUploadCap,
			CompletionEnabled: refOf(true),
		},
	})

	createPath := coursePath(c.course.Id, "sections", c.week.Id.String(), "databases")

	// RBAC: student cannot create a database activity.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost,
		path:   createPath,
		token:  studentA.token,
		body:   generated.CreateDatabaseRequest{Title: "Unauthorized DB"},
	})

	// Teacher creates database with require_approval=true and max_entries_per_user=1.
	dbDetail := decode[generated.DatabaseDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   createPath,
		token:  c.teacher.token,
		body: generated.CreateDatabaseRequest{
			Title:               "Fieldwork Specimens",
			Summary:             refOf("Structured flora catalog"),
			RequireApproval:     refOf(true),
			AllowStudentEntries: refOf(true),
			MaxEntriesPerUser:   nullable.NewNullableWithValue(1),
		},
	}))
	actID := dbDetail.Activity.Id
	if dbDetail.Activity.Kind != generated.ActivityKindDatabase {
		t.Fatalf("kind = %q, want database", dbDetail.Activity.Kind)
	}
	if dbDetail.MaxUploadBytes != smallUploadCap {
		t.Fatalf("max_upload_bytes = %d, want %d", dbDetail.MaxUploadBytes, smallUploadCap)
	}

	// Configure automatic completion requiring submission (triggered on approval when require_approval=true).
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   "/api/v1/activities/" + actID.String() + "/completion-rule",
		token:  c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{
			Mode:          generated.CompletionRuleModeAuto,
			RequireSubmit: refOf(true),
		},
	})

	// RBAC: student cannot create fields.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost,
		path:   databasePath(actID, "fields"),
		token:  studentA.token,
		body:   generated.DatabaseFieldInput{Name: "Hack", FieldType: generated.DatabaseFieldTypeText},
	})

	// Create fields across all 10 field types.
	reqTrue := true
	showTrue := true
	showFalse := false
	addField := func(in generated.DatabaseFieldInput) generated.DatabaseField {
		t.Helper()
		return decode[generated.DatabaseField](t, it.expect(t, http.StatusCreated, call{
			method: http.MethodPost,
			path:   databasePath(actID, "fields"),
			token:  c.teacher.token,
			body:   in,
		}))
	}

	fName := addField(generated.DatabaseFieldInput{Name: "Specimen", FieldType: generated.DatabaseFieldTypeText, Required: &reqTrue, ShowInList: &showTrue})
	fNotes := addField(generated.DatabaseFieldInput{Name: "Notes", FieldType: generated.DatabaseFieldTypeTextarea, Required: &reqTrue, ShowInList: &showFalse})
	fElev := addField(generated.DatabaseFieldInput{Name: "Elevation", FieldType: generated.DatabaseFieldTypeNumber, Required: &reqTrue, ShowInList: &showTrue})
	fDate := addField(generated.DatabaseFieldInput{Name: "Observed", FieldType: generated.DatabaseFieldTypeDate, Required: &reqTrue, ShowInList: &showTrue})
	fLink := addField(generated.DatabaseFieldInput{Name: "Reference", FieldType: generated.DatabaseFieldTypeURL, ShowInList: &showFalse})
	selOpts := []string{"Forest", "Alpine", "Coastal"}
	fBiome := addField(generated.DatabaseFieldInput{Name: "Biome", FieldType: generated.DatabaseFieldTypeSelect, Required: &reqTrue, ShowInList: &showTrue, Options: &selOpts})
	multiOpts := []string{"Rare", "Endemic", "Protected"}
	fTags := addField(generated.DatabaseFieldInput{Name: "Tags", FieldType: generated.DatabaseFieldTypeMultiselect, ShowInList: &showTrue, Options: &multiOpts})
	fVerified := addField(generated.DatabaseFieldInput{Name: "Verified", FieldType: generated.DatabaseFieldTypeCheckbox, ShowInList: &showTrue})
	fDoc := addField(generated.DatabaseFieldInput{Name: "Attachment", FieldType: generated.DatabaseFieldTypeFile, ShowInList: &showFalse})
	fPhoto := addField(generated.DatabaseFieldInput{Name: "Photo", FieldType: generated.DatabaseFieldTypeImage, ShowInList: &showFalse})

	// Duplicate field name (case-insensitive) -> 409 database_field_name_taken.
	dupRep := it.expect(t, http.StatusConflict, call{
		method: http.MethodPost,
		path:   databasePath(actID, "fields"),
		token:  c.teacher.token,
		body:   generated.DatabaseFieldInput{Name: "  specimen  ", FieldType: generated.DatabaseFieldTypeText},
	})
	if dbErrCode(t, dupRep) != database.CodeFieldNameTaken {
		t.Fatalf("duplicate field code = %q, want %q", dbErrCode(t, dupRep), database.CodeFieldNameTaken)
	}

	// Reorder fields (swap fElev before fNotes).
	reordered := decode[generated.DatabaseFieldList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   databasePath(actID, "fields", "order"),
		token:  c.teacher.token,
		body: generated.ReorderDatabaseFieldsRequest{
			FieldIds: []uuid.UUID{fName.Id, fElev.Id, fNotes.Id, fDate.Id, fLink.Id, fBiome.Id, fTags.Id, fVerified.Id, fDoc.Id, fPhoto.Id},
		},
	}))
	if len(reordered.Items) != 10 || reordered.Items[1].Id != fElev.Id {
		t.Fatalf("reorder failed: second field = %v, want %v", reordered.Items[1].Id, fElev.Id)
	}

	// Validation & security checks on entry creation:
	// 1. javascript: URL rejected with 400.
	badURLRep := it.sendDatabaseEntry(t, http.MethodPost, databasePath(actID, "entries"), studentA.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "Orchid"},
		{"field_id": fNotes.Id, "value_text": "<p>Valid</p>"},
		{"field_id": fElev.Id, "value_number": 1200},
		{"field_id": fDate.Id, "value_date": "2026-07-01"},
		{"field_id": fLink.Id, "value_text": "javascript:alert(1)"},
		{"field_id": fBiome.Id, "value_text": "Forest"},
	})
	if badURLRep.status != http.StatusBadRequest {
		t.Fatalf("javascript URL status = %d, want 400 (%s)", badURLRep.status, string(badURLRep.body))
	}

	// 2. SVG upload to image field rejected with 400.
	badImgRep := it.sendDatabaseEntry(t, http.MethodPost, databasePath(actID, "entries"), studentA.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "Orchid"},
		{"field_id": fNotes.Id, "value_text": "<p>Valid</p>"},
		{"field_id": fElev.Id, "value_number": 1200},
		{"field_id": fDate.Id, "value_date": "2026-07-01"},
		{"field_id": fBiome.Id, "value_text": "Forest"},
	}, dbMultipartFile{
		fieldID: fPhoto.Id,
		name:    "xss.svg",
		data:    []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
	})
	if badImgRep.status != http.StatusBadRequest {
		t.Fatalf("SVG image status = %d, want 400 (%s)", badImgRep.status, string(badImgRep.body))
	}

	// 3. Oversize file exceeding course max_upload_bytes (4096) rejected with 400.
	oversizeRep := it.sendDatabaseEntry(t, http.MethodPost, databasePath(actID, "entries"), studentA.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "Orchid"},
		{"field_id": fNotes.Id, "value_text": "<p>Valid</p>"},
		{"field_id": fElev.Id, "value_number": 1200},
		{"field_id": fDate.Id, "value_date": "2026-07-01"},
		{"field_id": fBiome.Id, "value_text": "Forest"},
	}, dbMultipartFile{
		fieldID: fDoc.Id,
		name:    "huge.txt",
		data:    bytes.Repeat([]byte("A"), 5000),
	})
	if oversizeRep.status != http.StatusBadRequest {
		t.Fatalf("oversize file status = %d, want 400 (%s)", oversizeRep.status, string(oversizeRep.body))
	}

	// 4. Student A submits a valid entry with formula-injection payload, XSS in textarea, PDF file, and valid PNG image.
	validPNG := makeIntegrationPNG(t)
	entryARep := it.sendDatabaseEntry(t, http.MethodPost, databasePath(actID, "entries"), studentA.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "=SUM(A1:A2) Edelweiss"},
		{"field_id": fNotes.Id, "value_text": `<p>Found at <strong>summit</strong></p><script>evil()</script>`},
		{"field_id": fElev.Id, "value_number": 2850.5},
		{"field_id": fDate.Id, "value_date": "2026-08-17"},
		{"field_id": fLink.Id, "value_text": "https://example.edu/edelweiss"},
		{"field_id": fBiome.Id, "value_text": "Alpine"},
		{"field_id": fTags.Id, "value_options": []string{"Rare", "Endemic"}},
		{"field_id": fVerified.Id, "value_bool": true},
	},
		dbMultipartFile{fieldID: fDoc.Id, name: "field-notes.pdf", data: []byte("%PDF-1.7 fieldwork")},
		dbMultipartFile{fieldID: fPhoto.Id, name: "edelweiss.png", data: validPNG},
	)
	if entryARep.status != http.StatusCreated {
		t.Fatalf("create entryA status = %d, want 201 (%s)", entryARep.status, string(entryARep.body))
	}
	entryA := decode[generated.DatabaseEntry](t, entryARep)
	if entryA.Status != generated.DatabaseEntryStatusPending {
		t.Fatalf("entryA status = %q, want pending", entryA.Status)
	}

	// Verify HTML sanitization and signed download URLs (with nosniff!).
	var photoURL, docURL string
	for _, v := range entryA.Values {
		if v.FieldId == fNotes.Id {
			if v.ValueText == nil || strings.Contains(*v.ValueText, "<script>") || !strings.Contains(*v.ValueText, "<strong>summit</strong>") {
				t.Fatalf("textarea sanitization failed: %v", v.ValueText)
			}
		}
		if v.FieldId == fPhoto.Id && v.File != nil {
			photoURL = v.File.DownloadUrl
		}
		if v.FieldId == fDoc.Id && v.File != nil {
			docURL = v.File.DownloadUrl
		}
	}
	if photoURL == "" || docURL == "" {
		t.Fatalf("expected signed URLs for both file and image, got doc=%q photo=%q", docURL, photoURL)
	}
	imgDl := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: photoURL})
	if imgDl.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header on image download: %q", imgDl.header.Get("X-Content-Type-Options"))
	}
	if !strings.HasPrefix(imgDl.header.Get("Content-Type"), "image/png") {
		t.Fatalf("image content-type = %q, want image/png", imgDl.header.Get("Content-Type"))
	}

	// Field type is now locked (409 database_field_type_locked) once entry values exist,
	// while updating description/name on the same type still succeeds!
	lockRep := it.expect(t, http.StatusConflict, call{
		method: http.MethodPut,
		path:   databasePath(actID, "fields", fName.Id.String()),
		token:  c.teacher.token,
		body:   generated.DatabaseFieldInput{Name: "Specimen", FieldType: generated.DatabaseFieldTypeNumber},
	})
	if dbErrCode(t, lockRep) != database.CodeFieldTypeLocked {
		t.Fatalf("field type lock code = %q, want %q", dbErrCode(t, lockRep), database.CodeFieldTypeLocked)
	}
	sameType := decode[generated.DatabaseField](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   databasePath(actID, "fields", fName.Id.String()),
		token:  c.teacher.token,
		body:   generated.DatabaseFieldInput{Name: "Specimen Name", FieldType: generated.DatabaseFieldTypeText, Required: &reqTrue, ShowInList: &showTrue},
	}))
	if !sameType.Locked || sameType.Name != "Specimen Name" {
		t.Fatalf("same-type update failed: %+v", sameType)
	}

	// Max entries per user (=1) blocks student A from adding a 2nd entry (409 database_max_entries_reached).
	maxRep := it.sendDatabaseEntry(t, http.MethodPost, databasePath(actID, "entries"), studentA.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "Second Entry"},
		{"field_id": fNotes.Id, "value_text": "<p>Notes</p>"},
		{"field_id": fElev.Id, "value_number": 900},
		{"field_id": fDate.Id, "value_date": "2026-08-18"},
		{"field_id": fBiome.Id, "value_text": "Forest"},
	})
	if maxRep.status != http.StatusConflict || dbErrCode(t, maxRep) != database.CodeMaxEntriesReached {
		t.Fatalf("max entries check = %d / %q, want 409 / %q", maxRep.status, dbErrCode(t, maxRep), database.CodeMaxEntriesReached)
	}

	// Pending entry A is hidden from Student B (list & single-entry 404), visible to Student A and Teacher.
	listB := decode[generated.DatabaseEntryPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: databasePath(actID, "entries"), token: studentB.token,
	}))
	if listB.Total != 0 {
		t.Fatalf("studentB saw pending entry of studentA: total=%d", listB.Total)
	}
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodGet, path: databasePath(actID, "entries", entryA.Id.String()), token: studentB.token,
	})
	// Completion for Student A is still incomplete while pending.
	compPending := decode[generated.CourseCompletionSummary](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(c.course.Id, "completion"), token: studentA.token,
	}))
	for _, item := range compPending.Activities {
		if item.ActivityId == actID && item.Status == generated.CompletionStatusCompleted {
			t.Fatalf("completion should stay incomplete while entry is pending")
		}
	}

	// Student B cannot approve entries (403); Teacher approves entry A -> visible to B + triggers completion!
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: databasePath(actID, "entries", entryA.Id.String(), "approve"), token: studentB.token,
	})
	approvedA := decode[generated.DatabaseEntry](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: databasePath(actID, "entries", entryA.Id.String(), "approve"), token: c.teacher.token,
	}))
	if approvedA.Status != generated.DatabaseEntryStatusApproved || approvedA.ApprovedBy == nil {
		t.Fatalf("expected approved entry with approver, got %+v", approvedA)
	}
	waitDatabaseCompletionStatus(t, it, studentA.token, c.course.Id, actID, generated.CompletionStatusCompleted)

	// Student B cannot edit or delete Student A's entry (403).
	forbidEdit := it.sendDatabaseEntry(t, http.MethodPut, databasePath(actID, "entries", entryA.Id.String()), studentB.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "Hijack"},
		{"field_id": fNotes.Id, "value_text": "<p>Hijack</p>"},
		{"field_id": fElev.Id, "value_number": 1},
		{"field_id": fDate.Id, "value_date": "2026-08-18"},
		{"field_id": fBiome.Id, "value_text": "Forest"},
	})
	if forbidEdit.status != http.StatusForbidden {
		t.Fatalf("studentB edit of studentA entry = %d, want 403", forbidEdit.status)
	}
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodDelete, path: databasePath(actID, "entries", entryA.Id.String()), token: studentB.token,
	})

	// Student A edits approved entry -> reverts back to pending AND preserves existing file/photo without re-uploading!
	reEditRep := it.sendDatabaseEntry(t, http.MethodPut, databasePath(actID, "entries", entryA.Id.String()), studentA.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "=SUM(A1:A2) Edelweiss Revised"},
		{"field_id": fNotes.Id, "value_text": "<p>Updated notes</p>"},
		{"field_id": fElev.Id, "value_number": 2900},
		{"field_id": fDate.Id, "value_date": "2026-08-17"},
		{"field_id": fLink.Id, "value_text": "https://example.edu/edelweiss"},
		{"field_id": fBiome.Id, "value_text": "Alpine"},
		{"field_id": fTags.Id, "value_options": []string{"Rare", "Endemic"}},
		{"field_id": fVerified.Id, "value_bool": true},
	})
	if reEditRep.status != http.StatusOK {
		t.Fatalf("studentA re-edit status = %d, want 200 (%s)", reEditRep.status, string(reEditRep.body))
	}
	reEdited := decode[generated.DatabaseEntry](t, reEditRep)
	if reEdited.Status != generated.DatabaseEntryStatusPending {
		t.Fatalf("student re-edit under require_approval should revert to pending, got %q", reEdited.Status)
	}
	hasPreservedPhoto := false
	for _, v := range reEdited.Values {
		if v.FieldId == fPhoto.Id && v.File != nil && v.File.FileName == "edelweiss.png" {
			hasPreservedPhoto = true
		}
	}
	if !hasPreservedPhoto {
		t.Fatalf("existing image attachment was lost on re-edit")
	}
	// Teacher re-approves A and adds a second entry (teacher entry is immediately approved).
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: databasePath(actID, "entries", entryA.Id.String(), "approve"), token: c.teacher.token,
	})
	entryTRep := it.sendDatabaseEntry(t, http.MethodPost, databasePath(actID, "entries"), c.teacher.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "Mangrove"},
		{"field_id": fNotes.Id, "value_text": "<p>Coastal tree</p>"},
		{"field_id": fElev.Id, "value_number": 15},
		{"field_id": fDate.Id, "value_date": "2026-09-01"},
		{"field_id": fBiome.Id, "value_text": "Coastal"},
		{"field_id": fTags.Id, "value_options": []string{"Protected"}},
		{"field_id": fVerified.Id, "value_bool": false},
	})
	if entryTRep.status != http.StatusCreated {
		t.Fatalf("teacher entry status = %d, want 201 (%s)", entryTRep.status, string(entryTRep.body))
	}
	entryT := decode[generated.DatabaseEntry](t, entryTRep)
	if entryT.Status != generated.DatabaseEntryStatusApproved {
		t.Fatalf("teacher entry should be auto-approved, got %q", entryT.Status)
	}

	// Test search (q), filter (select & checkbox), sort (number asc/desc), pagination, and single-entry prev/next!
	searchPage := decode[generated.DatabaseEntryPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   databasePath(actID, "entries") + "?q=" + url.QueryEscape("mangrove"),
		token:  studentB.token,
	}))
	if searchPage.Total != 1 || searchPage.Items[0].Id != entryT.Id {
		t.Fatalf("search mangrove got %d items", searchPage.Total)
	}

	filterBiome := decode[generated.DatabaseEntryPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   databasePath(actID, "entries") + "?filter_field_id=" + fBiome.Id.String() + "&filter_value=Alpine",
		token:  studentB.token,
	}))
	if filterBiome.Total != 1 || filterBiome.Items[0].Id != entryA.Id {
		t.Fatalf("filter Alpine got %d items", filterBiome.Total)
	}

	filterBool := decode[generated.DatabaseEntryPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   databasePath(actID, "entries") + "?filter_field_id=" + fVerified.Id.String() + "&filter_value=false",
		token:  studentB.token,
	}))
	if filterBool.Total != 1 || filterBool.Items[0].Id != entryT.Id {
		t.Fatalf("filter checkbox=false got %d items", filterBool.Total)
	}

	sortedAsc := decode[generated.DatabaseEntryPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   databasePath(actID, "entries") + "?sort=field&sort_field_id=" + fElev.Id.String() + "&sort_dir=asc&limit=1&offset=0",
		token:  studentB.token,
	}))
	if sortedAsc.Total != 2 || len(sortedAsc.Items) != 1 || sortedAsc.Items[0].Id != entryT.Id {
		t.Fatalf("sort elevation asc + pagination failed: total=%d first=%v", sortedAsc.Total, sortedAsc.Items)
	}

	// Single-entry detail has prev/next navigation pointers.
	singleT := decode[generated.DatabaseEntryDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: databasePath(actID, "entries", entryT.Id.String()), token: studentB.token,
	}))
	if singleT.NextEntryId == nil || *singleT.NextEntryId != entryA.Id {
		t.Fatalf("expected next_entry_id=%s from newest entryT, got %v", entryA.Id, singleT.NextEntryId)
	}

	// Test allow_student_entries=false and open_at/close_at window enforcement!
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   databasePath(actID),
		token:  c.teacher.token,
		body:   generated.UpdateDatabaseRequest{AllowStudentEntries: refOf(false)},
	})
	disabledRep := it.sendDatabaseEntry(t, http.MethodPost, databasePath(actID, "entries"), studentB.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "Blocked"},
		{"field_id": fNotes.Id, "value_text": "<p>Blocked</p>"},
		{"field_id": fElev.Id, "value_number": 100},
		{"field_id": fDate.Id, "value_date": "2026-08-19"},
		{"field_id": fBiome.Id, "value_text": "Forest"},
	})
	if disabledRep.status != http.StatusConflict || dbErrCode(t, disabledRep) != database.CodeStudentEntriesDisabled {
		t.Fatalf("allow_student_entries=false gave %d / %q", disabledRep.status, dbErrCode(t, disabledRep))
	}

	// Re-enable student entries but set future open_at -> 409 database_not_open, then past close_at -> 409 database_closed.
	futureOpen := time.Now().UTC().Add(2 * time.Hour)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   databasePath(actID),
		token:  c.teacher.token,
		body: generated.UpdateDatabaseRequest{
			AllowStudentEntries: refOf(true),
			OpenAt:              nullable.NewNullableWithValue(futureOpen),
		},
	})
	notOpenRep := it.sendDatabaseEntry(t, http.MethodPost, databasePath(actID, "entries"), studentB.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "Early"},
		{"field_id": fNotes.Id, "value_text": "<p>Early</p>"},
		{"field_id": fElev.Id, "value_number": 100},
		{"field_id": fDate.Id, "value_date": "2026-08-19"},
		{"field_id": fBiome.Id, "value_text": "Forest"},
	})
	if notOpenRep.status != http.StatusConflict || dbErrCode(t, notOpenRep) != database.CodeNotOpen {
		t.Fatalf("future open_at gave %d / %q", notOpenRep.status, dbErrCode(t, notOpenRep))
	}

	pastOpen := time.Now().UTC().Add(-2 * time.Hour)
	pastClose := time.Now().UTC().Add(-1 * time.Hour)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   databasePath(actID),
		token:  c.teacher.token,
		body: generated.UpdateDatabaseRequest{
			OpenAt:  nullable.NewNullableWithValue(pastOpen),
			CloseAt: nullable.NewNullableWithValue(pastClose),
		},
	})
	closedRep := it.sendDatabaseEntry(t, http.MethodPost, databasePath(actID, "entries"), studentB.token, []map[string]any{
		{"field_id": fName.Id, "value_text": "Late"},
		{"field_id": fNotes.Id, "value_text": "<p>Late</p>"},
		{"field_id": fElev.Id, "value_number": 100},
		{"field_id": fDate.Id, "value_date": "2026-08-19"},
		{"field_id": fBiome.Id, "value_text": "Forest"},
	})
	if closedRep.status != http.StatusConflict || dbErrCode(t, closedRep) != database.CodeClosed {
		t.Fatalf("past close_at gave %d / %q", closedRep.status, dbErrCode(t, closedRep))
	}

	// CSV export: forbidden for students, formula-safe with dynamic columns for teacher!
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: databasePath(actID, "entries", "export"), token: studentA.token,
	})
	csvRep := it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: databasePath(actID, "entries", "export"), token: c.teacher.token,
	})
	if !bytes.HasPrefix(csvRep.body, []byte("\xef\xbb\xbf")) {
		t.Fatalf("CSV export missing UTF-8 BOM")
	}
	records, err := csv.NewReader(bytes.NewReader(csvRep.body[3:])).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(records) != 3 { // header + 2 entries
		t.Fatalf("CSV rows = %d, want 3", len(records))
	}
	if records[0][6] != "Specimen Name" || records[0][7] != "Elevation" {
		t.Fatalf("CSV dynamic columns do not follow reordered field positions: %v", records[0])
	}
	foundEscapedFormula := false
	for _, row := range records[1:] {
		if strings.HasPrefix(row[6], "'=SUM(A1:A2)") {
			foundEscapedFormula = true
		}
	}
	if !foundEscapedFormula {
		t.Fatalf("expected OWASP formula escaping in CSV rows: %v", records)
	}

	// Section deletion guardrail blocks deleting section while Database activity exists.
	secDel := it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String()),
		token:  c.teacher.token,
	})
	if dbErrCode(t, secDel) != "section_not_empty" {
		t.Fatalf("section delete code = %q, want section_not_empty", dbErrCode(t, secDel))
	}

	// Soft-delete Database -> orphan cleanup reporters STILL protect its stored files,
	// Recycle Bin lists it with estimated_bytes > 0, and Restore brings it back intact!
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: "/api/v1/activities/" + actID.String(), token: c.teacher.token,
	})

	reportedKeys := map[string]bool{}
	for _, rep := range it.reporters {
		keys, repErr := rep.ReferencedStorageKeys(t.Context())
		if repErr != nil {
			t.Fatalf("ReferencedStorageKeys: %v", repErr)
		}
		for _, k := range keys {
			reportedKeys[k] = true
		}
	}
	dbFileKeyCount := 0
	for k := range reportedKeys {
		if strings.Contains(k, "/databases/"+actID.String()+"/entries/") {
			dbFileKeyCount++
		}
	}
	if dbFileKeyCount < 2 {
		t.Fatalf("expected >= 2 database storage keys reported to orphan cleanup while in recycle bin, got %d", dbFileKeyCount)
	}

	trashList := decode[generated.TrashList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/admin/trash?entity_type=activity&q=" + url.QueryEscape("Fieldwork"),
		token:  admin.token,
	}))
	var foundTrash *generated.TrashItem
	for i := range trashList.Items {
		if trashList.Items[i].Id == actID {
			foundTrash = &trashList.Items[i]
			break
		}
	}
	if foundTrash == nil {
		t.Fatalf("deleted database activity not found in recycle bin")
	}
	if foundTrash.EstimatedBytes <= 0 {
		t.Fatalf("expected recycle bin estimated_bytes > 0 for database attachments, got %d", foundTrash.EstimatedBytes)
	}

	// Restore from Recycle Bin and confirm entry + signed file download still work cleanly.
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodPost,
		path:   "/api/v1/admin/trash/activity/" + actID.String() + "/restore",
		token:  admin.token,
	})
	restoredDetail := decode[generated.DatabaseEntryDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   databasePath(actID, "entries", entryA.Id.String()),
		token:  c.teacher.token,
	}))
	for _, v := range restoredDetail.Entry.Values {
		if v.FieldId == fDoc.Id && v.File != nil {
			dl := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: v.File.DownloadUrl})
			if !strings.Contains(string(dl.body), "fieldwork") {
				t.Fatalf("restored attachment content mismatch: %q", string(dl.body))
			}
		}
	}
}
