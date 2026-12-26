package api

// Integration tests for CSV bulk user import: dry-run preview, batched execute,
// generated passwords, formula-injection escaping, privilege-escalation guards,
// upload/row caps, CSV template download, and a 1,000-row fixture.

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	userImportPreviewPath  = "/api/v1/users/import/preview"
	userImportExecutePath  = "/api/v1/users/import"
	userImportTemplatePath = "/api/v1/users/import/template"
	csvBOM                 = "\xef\xbb\xbf"
)

func (it *integration) uploadCSV(t *testing.T, wantStatus int, path, token, filename string, content []byte) reply {
	t.Helper()
	res := it.upload(t, token, path, filename, content, nil)
	if res.status != wantStatus {
		t.Fatalf("POST %s (%s) = %d %s, want %d", path, filename, res.status, res.body, wantStatus)
	}
	return res
}

func (it *integration) countUsersByPrefix(t *testing.T, prefix string) int64 {
	t.Helper()
	var count int64
	if err := it.pool.QueryRow(t.Context(),
		"SELECT COUNT(*) FROM users WHERE username LIKE $1", prefix+"%",
	).Scan(&count); err != nil {
		t.Fatalf("count users with prefix %q: %v", prefix, err)
	}
	return count
}

func (it *integration) countRoleAssignmentsByUserPrefix(t *testing.T, prefix string) int64 {
	t.Helper()
	var count int64
	if err := it.pool.QueryRow(t.Context(),
		`SELECT COUNT(*)
		 FROM role_assignments ra
		 JOIN users u ON u.id = ra.user_id
		 WHERE u.username LIKE $1`, prefix+"%",
	).Scan(&count); err != nil {
		t.Fatalf("count role_assignments with prefix %q: %v", prefix, err)
	}
	return count
}

func (it *integration) removeUsersBulkAfterTest(t *testing.T, ids []uuid.UUID) {
	t.Helper()
	if len(ids) == 0 {
		return
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), bulkCleanupTimeout)
		defer cancel()
		if _, err := it.pool.Exec(ctx, "DELETE FROM users WHERE id = ANY($1)", ids); err != nil {
			t.Errorf("delete bulk imported users: %v", err)
		}
		var keys []string
		for _, id := range ids {
			keys = append(keys, "rbac:v:"+id.String())
		}
		if err := it.redis.Del(ctx, keys...).Err(); err != nil {
			t.Errorf("delete bulk imported rbac cache keys: %v", err)
		}
	})
}

// createCustomRoleWithCaps inserts a temporary custom role with the named
// capabilities and removes it after the test.
func (it *integration) createCustomRoleWithCaps(t *testing.T, capabilities ...string) string {
	t.Helper()
	roleID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	slug := "it_role_" + uniqueName()[:12]
	if _, err = it.pool.Exec(t.Context(),
		"INSERT INTO roles (id, slug, name, description, is_system) VALUES ($1, $2, $3, 'test role', FALSE)",
		roleID, slug, slug,
	); err != nil {
		t.Fatalf("insert custom role: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, delErr := it.pool.Exec(ctx, "DELETE FROM roles WHERE id = $1", roleID); delErr != nil {
			t.Errorf("delete custom role %s: %v", slug, delErr)
		}
	})
	for _, capKey := range capabilities {
		if _, err = it.pool.Exec(t.Context(),
			`INSERT INTO role_capabilities (role_id, capability_id)
			 SELECT $1, id FROM capabilities WHERE key = $2`,
			roleID, capKey,
		); err != nil {
			t.Fatalf("grant capability %s to %s: %v", capKey, slug, err)
		}
	}
	return slug
}

func TestIntegrationUserImportPreviewAndExecute(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access
	existing := it.createAccount(t, "student")
	prefix := uniqueName()[:12]

	uExplicit := prefix + "_exp"
	uGenerated := prefix + "_gen"
	uFormula := prefix + "_frm"

	// Create matching active cohorts so the CSV cohort column resolves cleanly.
	cohortIPA := prefix + "-ipa"
	cohortIPS := prefix + "-ips"
	cohortFormula := "@" + prefix
	for _, idNum := range []string{cohortIPA, cohortIPS, cohortFormula} {
		it.createCohortViaAPI(t, admin, generated.CreateCohortRequest{
			Name:     "Import Cohort " + idNum,
			IdNumber: refOf(idNum),
			Scope:    generated.CohortScopeSystem,
		})
	}

	// UTF-8 BOM, reordered/case-insensitive/spaced headers, optional cohort & extra ignored column.
	csvContent := csvBOM + strings.Join([]string{
		" Role , EMAIL , Username , FirstName , LastName , Password , Cohort , Department ",
		fmt.Sprintf("student,%s@example.test,%s,Budi,Santoso,ExplicitPass99!,%s,Science", uExplicit, strings.ToUpper(uExplicit), cohortIPA),
		fmt.Sprintf("teacher,%s@example.test,%s,Citra,Dewi,,%s,Arts", uGenerated, uGenerated, cohortIPS),
		fmt.Sprintf(",%s@example.test,%s,\"=HYPERLINK(\"\"http://evil\"\")\",+Formula,-PassWord99!,%s,Ignore", uFormula, uFormula, cohortFormula),
		fmt.Sprintf("student,%s@example.test,%s_dup1,Dup,Email,ExplicitPass99!,%s,Science", uExplicit, prefix, cohortIPA),
		fmt.Sprintf("student,%s_dup2@example.test,%s,Dup,User,ExplicitPass99!,%s,Science", prefix, uExplicit, cohortIPA),
		fmt.Sprintf("student,%s,%s_dbemail,Existing,Email,ExplicitPass99!,,", strings.ToUpper(existing.Email), prefix),
		fmt.Sprintf("student,%s_dbuser@example.test,%s,Existing,User,ExplicitPass99!,,", prefix, existing.Username),
		fmt.Sprintf("wizard,%s_badrole@example.test,%s_badrole,Bad,Role,ExplicitPass99!,,", prefix, prefix),
		fmt.Sprintf("student,not-an-email,%s_bademail,Bad,Email,short,,", prefix),
		fmt.Sprintf("student,%s_missing@example.test,,No,Username,ExplicitPass99!,,", prefix),
		"student,onlythree,columns",
	}, "\n")

	// Stage 1: Dry-run preview must make ZERO writes to DB.
	preview := decode[generated.UserImportPreviewResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportPreviewPath, admin, "users.csv", []byte(csvContent)))

	if got := it.countUsersByPrefix(t, prefix); got != 0 {
		t.Fatalf("dry-run preview inserted %d users with prefix %q", got, prefix)
	}
	if got := it.countRoleAssignmentsByUserPrefix(t, prefix); got != 0 {
		t.Fatalf("dry-run preview inserted %d role_assignments with prefix %q", got, prefix)
	}
	if preview.TotalRows != 11 || preview.ValidRows != 3 || preview.ErrorRows != 8 {
		t.Fatalf("preview summary = total=%d valid=%d error=%d", preview.TotalRows, preview.ValidRows, preview.ErrorRows)
	}
	if preview.Rows[0].Status != generated.Valid || preview.Rows[0].WillGeneratePassword ||
		preview.Rows[0].Username != uExplicit || preview.Rows[0].Cohort == nil || *preview.Rows[0].Cohort != cohortIPA {
		t.Errorf("preview row 0 = %+v", preview.Rows[0])
	}
	if preview.Rows[1].Status != generated.Valid || !preview.Rows[1].WillGeneratePassword {
		t.Errorf("preview row 1 = %+v", preview.Rows[1])
	}
	if preview.Rows[3].ErrorCode == nil || *preview.Rows[3].ErrorCode != iam.ImportErrDuplicateInFile ||
		preview.Rows[4].ErrorCode == nil || *preview.Rows[4].ErrorCode != iam.ImportErrDuplicateInFile ||
		preview.Rows[5].ErrorCode == nil || *preview.Rows[5].ErrorCode != iam.ImportErrAlreadyExists ||
		preview.Rows[6].ErrorCode == nil || *preview.Rows[6].ErrorCode != iam.ImportErrAlreadyExists ||
		preview.Rows[7].ErrorCode == nil || *preview.Rows[7].ErrorCode != iam.ImportErrInvalidRole ||
		preview.Rows[8].ErrorCode == nil || *preview.Rows[8].ErrorCode != iam.ImportErrInvalidEmail ||
		preview.Rows[9].ErrorCode == nil || *preview.Rows[9].ErrorCode != iam.ImportErrMissingRequired ||
		preview.Rows[10].ErrorCode == nil || *preview.Rows[10].ErrorCode != iam.ImportErrInvalidColumnCount {
		t.Errorf("unexpected preview error codes: %+v", preview.Rows[3:])
	}

	// Stage 2: Execute import.
	execRes := decode[generated.UserImportExecuteResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportExecutePath, admin, "users.csv", []byte(csvContent)))

	var createdIDs []uuid.UUID
	for _, row := range execRes.Rows {
		if row.UserId != nil {
			createdIDs = append(createdIDs, *row.UserId)
		}
	}
	it.removeUsersBulkAfterTest(t, createdIDs)

	if execRes.TotalRows != 11 || execRes.CreatedRows != 3 || execRes.SkippedRows != 4 || execRes.FailedRows != 4 {
		t.Fatalf("execute summary = total=%d created=%d skipped=%d failed=%d",
			execRes.TotalRows, execRes.CreatedRows, execRes.SkippedRows, execRes.FailedRows)
	}

	// Explicit password user can log in immediately without forced password change,
	// and uses full production OWASP Argon2id parameters (m=19456, t=2, p=1).
	expRow := execRes.Rows[0]
	if expRow.Status != generated.Created || expRow.PasswordGenerated || expRow.GeneratedPassword != nil || expRow.UserId == nil {
		t.Fatalf("expRow = %+v", expRow)
	}
	var storedHash string
	if err := it.pool.QueryRow(t.Context(), "SELECT password_hash FROM users WHERE id = $1", *expRow.UserId).Scan(&storedHash); err != nil {
		t.Fatalf("read stored password_hash: %v", err)
	}
	if !strings.HasPrefix(storedHash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("production CSV import hash = %q, want OWASP Argon2id m=19456,t=2,p=1", storedHash)
	}
	expSession := sessionFrom(t, it.expect(t, http.StatusOK, loginCall(uExplicit, "ExplicitPass99!")))
	if decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(expSession.access))).ForcePasswordChange {
		t.Error("explicit password user must not have force_password_change=true")
	}
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/account/profile", token: expSession.access})

	// Empty password user receives generated password once and is forced to change it on login.
	genRow := execRes.Rows[1]
	if genRow.Status != generated.Created || !genRow.PasswordGenerated || genRow.GeneratedPassword == nil ||
		len(*genRow.GeneratedPassword) < 16 || genRow.UserId == nil {
		t.Fatalf("genRow = %+v", genRow)
	}
	generatedPw := *genRow.GeneratedPassword
	// Reading the user later must never expose the generated password.
	readBack := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: userPath(*genRow.UserId), token: admin})
	if bytes.Contains(readBack.body, []byte(generatedPw)) {
		t.Error("generated password leaked on subsequent GET /api/v1/users/{id}")
	}
	genSession := sessionFrom(t, it.expect(t, http.StatusOK, loginCall(uGenerated, generatedPw)))
	if !decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(genSession.access))).ForcePasswordChange {
		t.Error("generated password user must have force_password_change=true")
	}
	if code := problemOf(t, it.expect(t, http.StatusForbidden,
		call{method: http.MethodGet, path: "/api/v1/account/profile", token: genSession.access})).Code; code != "password_change_required" {
		t.Errorf("forced change gate code = %q, want password_change_required", code)
	}

	// Verify report CSV formula-injection escaping and generated password presence.
	if !strings.HasPrefix(execRes.ReportCsv, csvBOM) {
		t.Fatal("report_csv missing UTF-8 BOM")
	}
	csvRows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(execRes.ReportCsv, csvBOM))).ReadAll()
	if err != nil {
		t.Fatalf("parse report_csv: %v", err)
	}
	if len(csvRows) != 12 {
		t.Fatalf("report_csv rows = %d, want 12", len(csvRows))
	}
	if csvRows[2][8] != generatedPw {
		t.Errorf("report_csv row 2 generated_password = %q, want %q", csvRows[2][8], generatedPw)
	}
	if csvRows[3][2] != `'=HYPERLINK("http://evil")` || csvRows[3][3] != `'+Formula` || csvRows[3][6] != "'"+cohortFormula {
		t.Errorf("formula injection cells were not escaped: %q", csvRows[3])
	}

	// Re-executing the same CSV skips the 3 newly created accounts and emits zero generated passwords.
	replay := decode[generated.UserImportExecuteResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportExecutePath, admin, "users.csv", []byte(csvContent)))
	if replay.CreatedRows != 0 || replay.SkippedRows != 7 || replay.FailedRows != 4 {
		t.Errorf("replay summary = %+v", replay)
	}
	for _, row := range replay.Rows {
		if row.GeneratedPassword != nil || row.PasswordGenerated {
			t.Errorf("replayed row leaked generated password: %+v", row)
		}
	}
}

func TestIntegrationUserImportEscalationGuard(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access
	student := it.login(t, it.createAccount(t, "student").Username).access
	teacher := it.login(t, it.createAccount(t, "teacher").Username).access
	target := it.createAccount(t, "student")
	prefix := uniqueName()[:12]

	validCSV := []byte(fmt.Sprintf(
		"username,firstname,lastname,email,password,role\n%s_ok,Ok,User,%s_ok@example.test,Password123!,student\n",
		prefix, prefix,
	))

	// 1. Actors without user:manage are rejected with 403 on all import endpoints.
	for _, token := range []string{student, teacher} {
		it.uploadCSV(t, http.StatusForbidden, userImportPreviewPath, token, "users.csv", validCSV)
		it.uploadCSV(t, http.StatusForbidden, userImportExecutePath, token, "users.csv", validCSV)
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: userImportTemplatePath, token: token})
	}

	// 2. Actor with user:manage ONLY (no role:assign).
	manageOnlyRole := it.createCustomRoleWithCaps(t, iam.CapUserManage)
	manageOnlyToken := it.login(t, it.createAccount(t, manageOnlyRole).Username).access
	csvManageOnly := []byte(strings.Join([]string{
		"username,firstname,lastname,email,password,role",
		fmt.Sprintf("%s_m1,No,Role,%s_m1@example.test,Password123!,", prefix, prefix),
		fmt.Sprintf("%s_m2,With,Student,%s_m2@example.test,Password123!,student", prefix, prefix),
		fmt.Sprintf("%s_m3,With,Admin,%s_m3@example.test,Password123!,system_admin", prefix, prefix),
	}, "\n"))
	resManageOnly := decode[generated.UserImportExecuteResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportExecutePath, manageOnlyToken, "users.csv", csvManageOnly))
	if resManageOnly.Rows[0].UserId != nil {
		it.removeUsersBulkAfterTest(t, []uuid.UUID{*resManageOnly.Rows[0].UserId})
	}
	if resManageOnly.CreatedRows != 1 || resManageOnly.FailedRows != 2 || resManageOnly.SkippedRows != 0 {
		t.Fatalf("manageOnly summary = %+v", resManageOnly)
	}
	if resManageOnly.Rows[1].ErrorCode == nil || *resManageOnly.Rows[1].ErrorCode != iam.ImportErrForbiddenRole ||
		resManageOnly.Rows[2].ErrorCode == nil || *resManageOnly.Rows[2].ErrorCode != iam.ImportErrForbiddenRole {
		t.Errorf("manageOnly rows = %+v", resManageOnly.Rows)
	}

	// 3. Actor with user:manage + role:assign (NOT system_admin).
	delegatedRole := it.createCustomRoleWithCaps(t, iam.CapUserManage, iam.CapRoleAssign)
	delegatedToken := it.login(t, it.createAccount(t, delegatedRole).Username).access
	uDelegatedStudent := prefix + "_d1"
	uDelegatedEsc := prefix + "_desc"
	csvDelegated := []byte(strings.Join([]string{
		"username,firstname,lastname,email,password,role",
		fmt.Sprintf("%s,Stu,Dent,%s@example.test,Password123!,student", uDelegatedStudent, uDelegatedStudent),
		fmt.Sprintf("%s,Esc,Admin,%s@example.test,Password123!,system_admin", uDelegatedEsc, uDelegatedEsc),
	}, "\n"))

	previewDelegated := decode[generated.UserImportPreviewResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportPreviewPath, delegatedToken, "users.csv", csvDelegated))
	if previewDelegated.ValidRows != 1 || previewDelegated.ErrorRows != 1 ||
		previewDelegated.Rows[1].ErrorCode == nil || *previewDelegated.Rows[1].ErrorCode != iam.ImportErrForbiddenRole {
		t.Fatalf("delegated preview = %+v", previewDelegated)
	}

	execDelegated := decode[generated.UserImportExecuteResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportExecutePath, delegatedToken, "users.csv", csvDelegated))
	if execDelegated.Rows[0].UserId != nil {
		it.removeUsersBulkAfterTest(t, []uuid.UUID{*execDelegated.Rows[0].UserId})
	}
	if execDelegated.CreatedRows != 1 || execDelegated.FailedRows != 1 || execDelegated.SkippedRows != 0 ||
		execDelegated.Rows[1].Status != generated.Failed || execDelegated.Rows[1].UserId != nil ||
		execDelegated.Rows[1].ErrorCode == nil || *execDelegated.Rows[1].ErrorCode != iam.ImportErrForbiddenRole {
		t.Fatalf("delegated execute = %+v", execDelegated)
	}
	// Confirm offending row was never persisted or downgraded.
	var escCount int
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM users WHERE username = $1", uDelegatedEsc).Scan(&escCount); err != nil || escCount != 0 {
		t.Errorf("escalated user exists in DB: count=%d, err=%v", escCount, err)
	}

	// Single-user endpoints also reject system_admin assignment by non-system_admin.
	req := newUserRequest("Escalation Single")
	req.RoleSlug = refOf(iam.RoleSystemAdmin)
	if code := problemOf(t, it.createViaAPI(t, http.StatusForbidden, delegatedToken, req)).Code; code != iam.ImportErrForbiddenRole {
		t.Errorf("POST /api/v1/users system_admin code = %q, want %q", code, iam.ImportErrForbiddenRole)
	}
	assignProb := problemOf(t, it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: userPath(target.ID) + "/roles", token: delegatedToken,
		body: generated.AssignRoleRequest{RoleSlug: iam.RoleSystemAdmin},
	}))
	if assignProb.Code != iam.ImportErrForbiddenRole {
		t.Errorf("POST /roles system_admin code = %q, want %q", assignProb.Code, iam.ImportErrForbiddenRole)
	}

	// 4. Real system_admin CAN import a user with system_admin role.
	uRealAdmin := prefix + "_sa"
	csvAdmin := []byte(fmt.Sprintf(
		"username,firstname,lastname,email,password,role\n%s,New,Admin,%s@example.test,Password123!,system_admin\n",
		uRealAdmin, uRealAdmin,
	))
	execAdmin := decode[generated.UserImportExecuteResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportExecutePath, admin, "users.csv", csvAdmin))
	if execAdmin.CreatedRows != 1 || execAdmin.Rows[0].UserId == nil {
		t.Fatalf("admin import = %+v", execAdmin)
	}
	it.removeUsersBulkAfterTest(t, []uuid.UUID{*execAdmin.Rows[0].UserId})
	newAdminToken := sessionFrom(t, it.expect(t, http.StatusOK, loginCall(uRealAdmin, "Password123!"))).access
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/users?limit=1", token: newAdminToken})
}

func TestIntegrationUserImportLimitsAndTemplate(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access

	// 1. Row cap exceeded (MaxImportRows + 1).
	capPrefix := uniqueName()[:10]
	var overRows bytes.Buffer
	overRows.WriteString("username,firstname,lastname,email,password,role\n")
	for i := range iam.MaxImportRows + 1 {
		fmt.Fprintf(&overRows, "%s_%04d,First,Last,%s_%04d@example.test,Password123!,student\n", capPrefix, i, capPrefix, i)
	}
	for _, path := range []string{userImportPreviewPath, userImportExecutePath} {
		prob := problemOf(t, it.uploadCSV(t, http.StatusBadRequest, path, admin, "too-many.csv", overRows.Bytes()))
		if prob.Code != iam.ErrCodeImportTooManyRows {
			t.Errorf("%s over row cap code = %q, want %q", path, prob.Code, iam.ErrCodeImportTooManyRows)
		}
	}
	if got := it.countUsersByPrefix(t, capPrefix); got != 0 {
		t.Errorf("over-row-cap upload inserted %d users", got)
	}

	// 2. File size cap exceeded (> MaxImportSize) on both service and HTTP limiters.
	tooLarge := bytes.Repeat([]byte("a"), iam.MaxImportSize+1024)
	probLarge := problemOf(t, it.uploadCSV(t, http.StatusBadRequest, userImportPreviewPath, admin, "huge.csv", tooLarge))
	if probLarge.Code != iam.ErrCodeImportFileTooLarge {
		t.Errorf("oversize file code = %q, want %q", probLarge.Code, iam.ErrCodeImportFileTooLarge)
	}
	probHuge := problemOf(t, it.uploadCSV(t, http.StatusBadRequest, userImportExecutePath, admin, "very-huge.csv",
		bytes.Repeat([]byte("a"), iam.MaxImportSize+(1<<20)+1024)))
	if probHuge.Code != iam.ErrCodeImportFileTooLarge {
		t.Errorf("over-http-limit file code = %q, want %q", probHuge.Code, iam.ErrCodeImportFileTooLarge)
	}

	// 3. Missing required headers.
	probHeader := problemOf(t, it.uploadCSV(t, http.StatusBadRequest, userImportPreviewPath, admin, "bad-header.csv",
		[]byte("username,email\nalice,alice@example.test\n")))
	if probHeader.Code != iam.ErrCodeImportMissingHeaders {
		t.Errorf("missing header code = %q, want %q", probHeader.Code, iam.ErrCodeImportMissingHeaders)
	}

	// 4. Multipart request without "file" field.
	var emptyMultipart bytes.Buffer
	mw := multipart.NewWriter(&emptyMultipart)
	if err := mw.WriteField("other", "value"); err != nil {
		t.Fatalf("write field: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, it.server.URL+userImportPreviewPath, &emptyMultipart)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+admin)
	res, err := it.server.Client().Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Errorf("close body: %v", closeErr)
		}
	}()
	if res.StatusCode != http.StatusBadRequest {
		t.Errorf("missing file status = %d, want 400", res.StatusCode)
	}

	// 5. Template CSV download.
	tmpl := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: userImportTemplatePath, token: admin})
	if !strings.HasPrefix(tmpl.header.Get("Content-Type"), "text/csv") ||
		!strings.Contains(tmpl.header.Get("Content-Disposition"), "user-import-template.csv") ||
		tmpl.header.Get("Cache-Control") != "private, no-store" {
		t.Errorf("template headers = %v", tmpl.header)
	}
	if !bytes.HasPrefix(tmpl.body, []byte(csvBOM)) {
		t.Error("template CSV missing UTF-8 BOM")
	}
	// The downloaded template itself is valid input to /preview.
	tmplPreview := decode[generated.UserImportPreviewResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportPreviewPath, admin, "user-import-template.csv", tmpl.body))
	if tmplPreview.TotalRows != 2 {
		t.Errorf("template preview total_rows = %d, want 2", tmplPreview.TotalRows)
	}
}

func TestIntegrationUserImport1000Rows(t *testing.T) {
	t.Parallel()

	// Use the lightweight test-only Argon2id cost (m=64 KiB, t=1, p=1) on this
	// 1,000-row fixture so -race CI runs finish in seconds while still testing
	// real PHC Argon2id encoding, VerifyPassword login, batched DB writes, role
	// assignments, and cohort sync. Full production OWASP Argon2id parameters
	// (m=19456, t=2, p=1) are verified in TestIntegrationUserImportPreviewAndExecute.
	it := newIntegration(t, nil)
	it.service.SetPasswordHasherForTest(iam.HashPasswordFastForTest)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access
	prefix := uniqueName()[:10]
	for i := range 5 {
		idNum := fmt.Sprintf("%s-c%02d", prefix, i)
		it.createCohortViaAPI(t, admin, generated.CreateCohortRequest{
			Name:     "Fixture Cohort " + idNum,
			IdNumber: refOf(idNum),
			Scope:    generated.CohortScopeSystem,
		})
	}

	var fixture bytes.Buffer
	fixture.WriteString(csvBOM)
	fixture.WriteString("username,firstname,lastname,email,password,role,cohort\n")
	for i := range iam.MaxImportRows {
		role := "student"
		password := "FixturePass123!"
		if i%10 == 0 {
			role = "teacher"
		}
		if i%2 == 1 {
			password = "" // exercise generated passwords on half of the 1,000 rows
		}
		fmt.Fprintf(&fixture, "%s_%04d,User%04d,Fixture,%s_%04d@example.test,%s,%s,%s-c%02d\n",
			prefix, i, i, prefix, i, password, role, prefix, i%5)
	}

	preview := decode[generated.UserImportPreviewResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportPreviewPath, admin, "fixture-1000.csv", fixture.Bytes()))
	if preview.TotalRows != iam.MaxImportRows || preview.ValidRows != iam.MaxImportRows || preview.ErrorRows != 0 {
		t.Fatalf("1000-row preview = total=%d valid=%d error=%d", preview.TotalRows, preview.ValidRows, preview.ErrorRows)
	}

	execRes := decode[generated.UserImportExecuteResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportExecutePath, admin, "fixture-1000.csv", fixture.Bytes()))

	createdIDs := make([]uuid.UUID, 0, len(execRes.Rows))
	for _, row := range execRes.Rows {
		if row.UserId != nil {
			createdIDs = append(createdIDs, *row.UserId)
		}
	}
	it.removeUsersBulkAfterTest(t, createdIDs)

	if execRes.TotalRows != iam.MaxImportRows || execRes.CreatedRows != iam.MaxImportRows ||
		execRes.SkippedRows != 0 || execRes.FailedRows != 0 || len(createdIDs) != iam.MaxImportRows {
		t.Fatalf("1000-row execute = total=%d created=%d skipped=%d failed=%d ids=%d",
			execRes.TotalRows, execRes.CreatedRows, execRes.SkippedRows, execRes.FailedRows, len(createdIDs))
	}

	// Verify DB persisted all 1,000 rows and their role assignments.
	var dbUsers, dbRoles int
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM users WHERE id = ANY($1)", createdIDs).Scan(&dbUsers); err != nil || dbUsers != iam.MaxImportRows {
		t.Fatalf("db users = %d, err = %v", dbUsers, err)
	}
	if err := it.pool.QueryRow(t.Context(),
		"SELECT COUNT(*) FROM role_assignments WHERE user_id = ANY($1) AND context_type = $2",
		createdIDs, string(rbac.ContextSystem),
	).Scan(&dbRoles); err != nil || dbRoles != iam.MaxImportRows {
		t.Fatalf("db role_assignments = %d, err = %v", dbRoles, err)
	}

	// Spot-check login for row 0 (explicit password) and row 999 (generated password).
	firstRow := execRes.Rows[0]
	it.expect(t, http.StatusOK, loginCall(firstRow.Username, "FixturePass123!"))

	lastRow := execRes.Rows[iam.MaxImportRows-1]
	if !lastRow.PasswordGenerated || lastRow.GeneratedPassword == nil || *lastRow.GeneratedPassword == "" {
		t.Fatalf("last row missing generated password: %+v", lastRow)
	}
	lastSession := sessionFrom(t, it.expect(t, http.StatusOK, loginCall(lastRow.Username, *lastRow.GeneratedPassword)))
	if !decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(lastSession.access))).ForcePasswordChange {
		t.Error("last imported user with generated password must have force_password_change=true")
	}

	// Verify report CSV has header + 1,000 rows.
	reportRows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(execRes.ReportCsv, csvBOM))).ReadAll()
	if err != nil {
		t.Fatalf("parse 1000-row report_csv: %v", err)
	}
	if len(reportRows) != iam.MaxImportRows+1 {
		t.Errorf("report_csv rows = %d, want %d", len(reportRows), iam.MaxImportRows+1)
	}
}
