package iam

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

func validationCode(err error) string {
	var invalid *apperr.ValidationError
	if errors.As(err, &invalid) {
		return invalid.Code
	}
	return ""
}

func TestSafeCSVCell(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"Budi Santoso", "Budi Santoso"},
		{"ani@example.com", "ani@example.com"},
		{"a=1", "a=1"},
		{"=HYPERLINK(\"http://evil\")", "'=HYPERLINK(\"http://evil\")"},
		{"+1+1", "'+1+1"},
		{"-2+3", "'-2+3"},
		{"@SUM(A1:A2)", "'@SUM(A1:A2)"},
		{"\t=1+1", "'\t=1+1"},
		{"\r=1+1", "'\r=1+1"},
		{"  =CMD|' /C calc'!A0", "'  =CMD|' /C calc'!A0"},
	}

	for _, tt := range tests {
		if got := SafeCSVCell(tt.in); got != tt.want {
			t.Errorf("SafeCSVCell(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRenderImportReportCSVAndTemplate(t *testing.T) {
	t.Parallel()

	reportBytes, err := RenderImportReportCSV([]ImportResultRow{
		{
			RowNumber:         2,
			Username:          "budi",
			FirstName:         "=CMD|' /C calc'!A0",
			LastName:          "+Santoso",
			Email:             "budi@example.com",
			Role:              "student",
			Cohort:            "-2026",
			Status:            ImportStatusCreated,
			PasswordGenerated: true,
			GeneratedPassword: "A2b3C4d5E6f7G8h9",
		},
		{
			RowNumber: 3,
			Username:  "bad",
			FirstName: "@Admin",
			LastName:  "User",
			Email:     "not-an-email",
			Status:    ImportStatusFailed,
			ErrorCode: ImportErrInvalidEmail,
			Message:   "=bad message",
		},
	})
	if err != nil {
		t.Fatalf("RenderImportReportCSV: %v", err)
	}
	text := string(reportBytes)
	if !strings.HasPrefix(text, csvUTF8BOM) {
		t.Fatalf("report CSV missing UTF-8 BOM")
	}
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, csvUTF8BOM))).ReadAll()
	if err != nil {
		t.Fatalf("parse report CSV: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("records = %d, want 3", len(records))
	}
	if records[1][2] != "'=CMD|' /C calc'!A0" || records[1][3] != "'+Santoso" ||
		records[1][6] != "'-2026" || records[1][8] != "A2b3C4d5E6f7G8h9" {
		t.Errorf("row 1 = %q", records[1])
	}
	if records[2][2] != "'@Admin" || records[2][10] != "'=bad message" {
		t.Errorf("row 2 = %q", records[2])
	}

	templateBytes, err := ImportTemplateCSV()
	if err != nil {
		t.Fatalf("ImportTemplateCSV: %v", err)
	}
	if !bytes.HasPrefix(templateBytes, []byte(csvUTF8BOM)) {
		t.Fatalf("template CSV missing UTF-8 BOM")
	}
	parsedTemplate, err := parseImportCSV(templateBytes)
	if err != nil {
		t.Fatalf("template CSV failed parseImportCSV: %v", err)
	}
	if len(parsedTemplate) != 2 {
		t.Errorf("template rows = %d, want 2", len(parsedTemplate))
	}
}

func TestParseImportCSVErrorsAndLimits(t *testing.T) {
	t.Parallel()

	var tooManyRows bytes.Buffer
	tooManyRows.WriteString("username,firstname,lastname,email,password,role\n")
	for i := range MaxImportRows + 1 {
		fmt.Fprintf(&tooManyRows, "user%04d,First,Last,user%04d@example.com,password123,student\n", i, i)
	}

	tests := []struct {
		name     string
		raw      []byte
		wantCode string
	}{
		{"empty", []byte(""), ErrCodeImportEmptyCSV},
		{"bom only", []byte(csvUTF8BOM + "  \r\n "), ErrCodeImportEmptyCSV},
		{"header only", []byte("username,firstname,lastname,email,password,role\n"), ErrCodeImportEmptyCSV},
		{"header with blank lines only", []byte("username,firstname,lastname,email,password,role\n,,,,,\n  , , , , , \n"), ErrCodeImportEmptyCSV},
		{"missing headers", []byte("username,email,password\nalice,alice@example.com,pass1234\n"), ErrCodeImportMissingHeaders},
		{"duplicate headers", []byte("username,USERNAME,firstname,lastname,email,password,role\na,b,c,d,e@f.com,pass1234,student\n"), ErrCodeImportDuplicateHeaders},
		{"invalid utf8", []byte("username,firstname,lastname,email,password,role\n\xff\xfe,A,B,a@b.com,pass1234,student\n"), ErrCodeImportInvalidCSV},
		{"nul byte", []byte("username,firstname,lastname,email,password,role\nalice\x00,A,B,a@b.com,pass1234,student\n"), ErrCodeImportInvalidCSV},
		{"unclosed quote", []byte("username,firstname,lastname,email,password,role\n\"alice,A,B,a@b.com,pass1234,student\n"), ErrCodeImportInvalidCSV},
		{"exceeds file size cap", bytes.Repeat([]byte("a"), MaxImportSize+1), ErrCodeImportFileTooLarge},
		{"exceeds row cap", tooManyRows.Bytes(), ErrCodeImportTooManyRows},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseImportCSV(tt.raw)
			if !errors.Is(err, apperr.ErrValidation) || validationCode(err) != tt.wantCode {
				t.Errorf("parseImportCSV(%s): err = %v (code %q), want code %q", tt.name, err, validationCode(err), tt.wantCode)
			}
		})
	}
}

func TestPreviewUserImportDryRunAndValidation(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	// Add a soft-deleted user to confirm DB uniqueness checks include soft-deleted rows.
	deletedID := uuid.New()
	f.store.users[deletedID] = User{
		ID: deletedID, Email: "deleted@example.com", Username: "deleted_user",
		FirstName: "Deleted", LastName: "User",
	}
	f.store.deleted[deletedID] = true

	// UTF-8 BOM, reordered/case-insensitive/spaced headers, plus cohort and extra ignored column.
	csvBody := csvUTF8BOM + strings.Join([]string{
		" Role , EMAIL , Username , FirstName , LastName , Password , Cohort , ExtraIgnored ",
		"student,budi@example.com,Budi,Budi,Santoso,StrongPass1!,2026-ipa,ignored1",    // row 2: valid explicit password
		"teacher,citra@example.com,citra,Citra,Dewi,,2026-ips,ignored2",                // row 3: valid generated password
		"student,budi@example.com,budi2,Dup,Email,StrongPass1!,2026-ipa,ignored3",      // row 4: duplicate email in file
		"student,budi3@example.com,budi,Dup,User,StrongPass1!,2026-ipa,ignored4",       // row 5: duplicate username in file
		"student,ANI@example.com,newuser1,Ani,DupDB,StrongPass1!,2026-ipa,ignored5",    // row 6: existing email in DB (case-insensitive)
		"student,fresh@example.com,deleted_user,Del,Dup,StrongPass1!,2026-ipa,ign6",    // row 7: existing soft-deleted username in DB
		"wizard,rolebad@example.com,rolebad,Role,Bad,StrongPass1!,2026-ipa,ign7",       // row 8: unknown role
		"student,bad-email,badmail,Bad,Mail,short,2026-ipa,ign8",                       // row 9: bad email + short password
		"student,missing@example.com,,No,User,StrongPass1!,2026-ipa,ign9",              // row 10: missing username
		"student,cols@example.com,colerr",                                              // row 11: wrong column count
		"student,baduser@example.com,a@b.com,Bad,Username,StrongPass1!,2026-ipa,ign11", // row 12: invalid username
	}, "\n")

	usersBefore := len(f.store.users)
	assignmentsBefore := len(f.store.assignments)

	preview, err := f.service.PreviewUserImport(t.Context(), f.adminID, strings.NewReader(csvBody))
	if err != nil {
		t.Fatalf("PreviewUserImport: %v", err)
	}

	// Dry-run MUST perform zero database writes and publish zero events.
	if len(f.store.users) != usersBefore || len(f.store.assignments) != assignmentsBefore || len(f.publisher.events) != 0 {
		t.Fatalf("dry-run mutated state: users %d->%d, assignments %d->%d, events %v",
			usersBefore, len(f.store.users), assignmentsBefore, len(f.store.assignments), f.publisher.events)
	}

	if preview.TotalRows != 11 || preview.ValidRows != 2 || preview.ErrorRows != 9 {
		t.Fatalf("summary = %+v, want total=11 valid=2 error=9", preview)
	}

	wantRows := []struct {
		rowNum  int
		status  string
		code    string
		genPass bool
	}{
		{2, ImportPreviewValid, "", false},
		{3, ImportPreviewValid, "", true},
		{4, ImportPreviewError, ImportErrDuplicateInFile, false},
		{5, ImportPreviewError, ImportErrDuplicateInFile, false},
		{6, ImportPreviewError, ImportErrAlreadyExists, false},
		{7, ImportPreviewError, ImportErrAlreadyExists, false},
		{8, ImportPreviewError, ImportErrInvalidRole, false},
		{9, ImportPreviewError, ImportErrInvalidEmail, false},
		{10, ImportPreviewError, ImportErrMissingRequired, false},
		{11, ImportPreviewError, ImportErrInvalidColumnCount, false},
		{12, ImportPreviewError, ImportErrInvalidUsername, false},
	}
	for i, want := range wantRows {
		got := preview.Rows[i]
		if got.RowNumber != want.rowNum || got.Status != want.status ||
			got.ErrorCode != want.code || got.WillGeneratePassword != want.genPass {
			t.Errorf("row[%d] = %+v, want %+v", i, got, want)
		}
		if got.Status == ImportPreviewError && got.Message == "" {
			t.Errorf("row[%d] error missing message", i)
		}
	}
	if preview.Rows[0].Username != "budi" || preview.Rows[0].Cohort != "2026-ipa" {
		t.Errorf("row 0 normalization = %+v", preview.Rows[0])
	}
}

func TestExecuteUserImportValidAndGeneratedPasswords(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	csvBody := csvUTF8BOM + strings.Join([]string{
		"username,firstname,lastname,email,password,role,cohort",
		`budi,"=HYPERLINK(""http://evil"")",Santoso,budi@example.com,ExplicitPass99!,student,cohort-a`,
		"citra,Citra,+Dewi,citra@example.com,,teacher,cohort-b",
		"dedi,Dedi,-Kurniawan,dedi@example.com,,,cohort-c",
		"ani,Ani,Existing,ani@example.com,ExplicitPass99!,student,",
		"budi,Budi,DupInFile,budi2@example.com,ExplicitPass99!,student,",
	}, "\n")

	res, err := f.service.ExecuteUserImport(t.Context(), f.adminID, strings.NewReader(csvBody))
	if err != nil {
		t.Fatalf("ExecuteUserImport: %v", err)
	}
	if res.TotalRows != 5 || res.CreatedRows != 3 || res.SkippedRows != 2 || res.FailedRows != 0 {
		t.Fatalf("summary = total=%d created=%d skipped=%d failed=%d",
			res.TotalRows, res.CreatedRows, res.SkippedRows, res.FailedRows)
	}

	// Row 2: explicit password, student role, force_password_change=false.
	rowBudi := res.Rows[0]
	if rowBudi.Status != ImportStatusCreated || rowBudi.UserID == nil ||
		rowBudi.PasswordGenerated || rowBudi.GeneratedPassword != "" {
		t.Fatalf("rowBudi = %+v", rowBudi)
	}
	budiSession, err := f.service.Login(t.Context(), "budi", "ExplicitPass99!", ClientInfo{})
	if err != nil {
		t.Fatalf("budi login: %v", err)
	}
	if budiSession.User.ForcePasswordChange {
		t.Error("explicit password user must not have force_password_change=true")
	}

	// Row 3: empty password -> generated strong password + force_password_change=true + teacher role.
	rowCitra := res.Rows[1]
	if rowCitra.Status != ImportStatusCreated || rowCitra.UserID == nil ||
		!rowCitra.PasswordGenerated || len(rowCitra.GeneratedPassword) != generatedPasswordLen {
		t.Fatalf("rowCitra = %+v", rowCitra)
	}
	if isFormulaCell(rowCitra.GeneratedPassword) {
		t.Errorf("generated CSV password starts with formula trigger: %q", rowCitra.GeneratedPassword)
	}
	citraSession, err := f.service.Login(t.Context(), "citra", rowCitra.GeneratedPassword, ClientInfo{})
	if err != nil {
		t.Fatalf("citra login with generated password: %v", err)
	}
	if !citraSession.User.ForcePasswordChange {
		t.Error("generated password user must have force_password_change=true")
	}
	citraRoles, err := f.store.ListRoleAssignments(t.Context(), *rowCitra.UserID)
	if err != nil || len(citraRoles) != 1 || citraRoles[0].RoleSlug != "teacher" {
		t.Errorf("citra roles = %+v, %v", citraRoles, err)
	}

	// Row 4: empty password & empty role -> created with generated password and zero roles.
	rowDedi := res.Rows[2]
	if rowDedi.Status != ImportStatusCreated || !rowDedi.PasswordGenerated || rowDedi.GeneratedPassword == "" {
		t.Fatalf("rowDedi = %+v", rowDedi)
	}
	dediRoles, err := f.store.ListRoleAssignments(t.Context(), *rowDedi.UserID)
	if err != nil || len(dediRoles) != 0 {
		t.Errorf("dedi roles = %+v, %v", dediRoles, err)
	}

	// Rows 5 & 6: skipped duplicates.
	if res.Rows[3].Status != ImportStatusSkipped || res.Rows[3].ErrorCode != ImportErrAlreadyExists {
		t.Errorf("row 5 = %+v", res.Rows[3])
	}
	if res.Rows[4].Status != ImportStatusSkipped || res.Rows[4].ErrorCode != ImportErrDuplicateInFile {
		t.Errorf("row 6 = %+v", res.Rows[4])
	}

	// Plaintext passwords MUST NEVER appear in logs.
	logged := f.logs.String()
	for _, secret := range []string{"ExplicitPass99!", rowCitra.GeneratedPassword, rowDedi.GeneratedPassword} {
		if strings.Contains(logged, secret) {
			t.Errorf("password leaked to logs")
		}
	}

	// Events published after commit: 3 UserCreated + 2 RoleAssigned (budi, citra).
	createdEvents := 0
	roleEvents := 0
	for _, ev := range f.publisher.events {
		switch ev {
		case EventUserCreated:
			createdEvents++
		case EventRoleAssigned:
			roleEvents++
		}
	}
	if createdEvents != 3 || roleEvents != 2 {
		t.Errorf("events = %v, want 3 UserCreated and 2 RoleAssigned", f.publisher.events)
	}
	if !slices.Contains(f.authorizer.invalidated, *rowBudi.UserID) ||
		!slices.Contains(f.authorizer.invalidated, *rowCitra.UserID) {
		t.Errorf("invalidated = %v", f.authorizer.invalidated)
	}

	// Verify report CSV formula-injection escaping and generated passwords.
	if !strings.HasPrefix(res.ReportCSV, csvUTF8BOM) {
		t.Fatal("ReportCSV missing UTF-8 BOM")
	}
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(res.ReportCSV, csvUTF8BOM))).ReadAll()
	if err != nil {
		t.Fatalf("parse ReportCSV: %v", err)
	}
	if len(records) != 6 {
		t.Fatalf("ReportCSV rows = %d, want 6", len(records))
	}
	if records[1][2] != "'=HYPERLINK(\"http://evil\")" {
		t.Errorf("formula firstname not escaped: %q", records[1][2])
	}
	if records[2][3] != "'+Dewi" || records[2][8] != rowCitra.GeneratedPassword {
		t.Errorf("citra CSV row = %q", records[2])
	}
	if records[3][3] != "'-Kurniawan" || records[3][8] != rowDedi.GeneratedPassword {
		t.Errorf("dedi CSV row = %q", records[3])
	}

	// Re-importing the same CSV skips all existing rows cleanly with no passwords generated.
	second, err := f.service.ExecuteUserImport(t.Context(), f.adminID, strings.NewReader(csvBody))
	if err != nil {
		t.Fatalf("second ExecuteUserImport: %v", err)
	}
	if second.CreatedRows != 0 || second.SkippedRows != 5 || second.FailedRows != 0 {
		t.Errorf("second import = %+v", second)
	}
	for _, row := range second.Rows {
		if row.GeneratedPassword != "" || row.PasswordGenerated {
			t.Errorf("skipped row must not return generated password: %+v", row)
		}
	}
}

func TestUserImportPrivilegeEscalationGuard(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	// 1. User without user:manage is forbidden before parsing.
	if _, err := f.service.PreviewUserImport(ctx, f.userID, strings.NewReader("bad")); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("preview without user:manage = %v, want forbidden", err)
	}
	if _, err := f.service.ExecuteUserImport(ctx, f.userID, strings.NewReader("bad")); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("execute without user:manage = %v, want forbidden", err)
	}
	if _, err := f.service.UserImportTemplate(ctx, f.userID); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("template without user:manage = %v, want forbidden", err)
	}

	// 2. Actor with user:manage ONLY (no role:assign).
	managerOnlyID := uuid.New()
	f.authorizer.granted[managerOnlyID] = []string{CapUserManage}
	csvNoAssign := strings.Join([]string{
		"username,firstname,lastname,email,password,role",
		"norole1,No,Role,norole1@example.com,Password123!,",
		"withrole1,With,Role,withrole1@example.com,Password123!,student",
		"esc1,Esc,Admin,esc1@example.com,Password123!,system_admin",
	}, "\n")

	resNoAssign, err := f.service.ExecuteUserImport(ctx, managerOnlyID, strings.NewReader(csvNoAssign))
	if err != nil {
		t.Fatalf("managerOnly ExecuteUserImport: %v", err)
	}
	if resNoAssign.CreatedRows != 1 || resNoAssign.FailedRows != 2 || resNoAssign.SkippedRows != 0 {
		t.Fatalf("managerOnly summary = %+v", resNoAssign)
	}
	if resNoAssign.Rows[0].Status != ImportStatusCreated ||
		resNoAssign.Rows[1].Status != ImportStatusFailed || resNoAssign.Rows[1].ErrorCode != ImportErrForbiddenRole ||
		resNoAssign.Rows[2].Status != ImportStatusFailed || resNoAssign.Rows[2].ErrorCode != ImportErrForbiddenRole {
		t.Errorf("managerOnly rows = %+v", resNoAssign.Rows)
	}

	// 3. Actor with user:manage + role:assign, WITHOUT system_admin role.
	delegatedID := uuid.New()
	f.authorizer.granted[delegatedID] = []string{CapUserManage, CapRoleAssign}
	csvDelegated := strings.Join([]string{
		"username,firstname,lastname,email,password,role",
		"student1,Stu,Dent,student1@example.com,Password123!,student",
		"escadmin1,Esc,One,escadmin1@example.com,Password123!,system_admin",
		"escadmin2,Esc,Two,escadmin2@example.com,Password123!, System_Admin ",
		"ani,Ani,DupAndEsc,ani@example.com,Password123!,system_admin",
	}, "\n")

	previewDelegated, err := f.service.PreviewUserImport(ctx, delegatedID, strings.NewReader(csvDelegated))
	if err != nil {
		t.Fatalf("delegated PreviewUserImport: %v", err)
	}
	if previewDelegated.ValidRows != 1 || previewDelegated.ErrorRows != 3 {
		t.Fatalf("delegated preview = %+v", previewDelegated)
	}
	for _, idx := range []int{1, 2, 3} {
		if previewDelegated.Rows[idx].ErrorCode != ImportErrForbiddenRole {
			t.Errorf("preview row %d code = %q, want %q", idx, previewDelegated.Rows[idx].ErrorCode, ImportErrForbiddenRole)
		}
	}

	resDelegated, err := f.service.ExecuteUserImport(ctx, delegatedID, strings.NewReader(csvDelegated))
	if err != nil {
		t.Fatalf("delegated ExecuteUserImport: %v", err)
	}
	if resDelegated.CreatedRows != 1 || resDelegated.FailedRows != 3 || resDelegated.SkippedRows != 0 {
		t.Fatalf("delegated execute = %+v", resDelegated)
	}
	for _, idx := range []int{1, 2, 3} {
		if resDelegated.Rows[idx].Status != ImportStatusFailed || resDelegated.Rows[idx].ErrorCode != ImportErrForbiddenRole {
			t.Errorf("execute row %d = %+v, want failed/forbidden_role", idx, resDelegated.Rows[idx])
		}
	}
	// Offending rows must NEVER be created or silently downgraded.
	if _, lookupErr := f.store.GetUserByLogin(ctx, "escadmin1"); !errors.Is(lookupErr, apperr.ErrNotFound) {
		t.Errorf("escadmin1 was created despite escalation guard: %v", lookupErr)
	}

	// Single-user CreateUser and AssignRole enforce the exact same guard.
	if _, err = f.service.CreateUser(ctx, delegatedID, NewUser{
		Email: "singleesc@example.com", Username: "singleesc", FirstName: "Single", LastName: "Esc",
		Password: "Password123!", RoleSlug: RoleSystemAdmin,
	}); !errors.Is(err, apperr.ErrForbidden) || deniedCode(err) != ImportErrForbiddenRole {
		t.Errorf("CreateUser system_admin by non-admin = %v (code %q)", err, deniedCode(err))
	}
	if _, err = f.service.AssignRole(ctx, delegatedID, f.userID, RoleSystemAdmin, rbac.ContextSystem, nil); !errors.Is(err, apperr.ErrForbidden) || deniedCode(err) != ImportErrForbiddenRole {
		t.Errorf("AssignRole system_admin by non-admin = %v (code %q)", err, deniedCode(err))
	}

	// 4. Real system_admin CAN import users with system_admin role.
	csvAdmin := strings.Join([]string{
		"username,firstname,lastname,email,password,role",
		"newadmin,New,Admin,newadmin@example.com,Password123!,system_admin",
	}, "\n")
	resAdmin, err := f.service.ExecuteUserImport(ctx, f.adminID, strings.NewReader(csvAdmin))
	if err != nil {
		t.Fatalf("admin ExecuteUserImport: %v", err)
	}
	if resAdmin.CreatedRows != 1 || resAdmin.Rows[0].Status != ImportStatusCreated || resAdmin.Rows[0].UserID == nil {
		t.Fatalf("admin execute = %+v", resAdmin)
	}
	roles, err := f.store.ListRoleAssignments(ctx, *resAdmin.Rows[0].UserID)
	if err != nil || len(roles) != 1 || roles[0].RoleSlug != RoleSystemAdmin {
		t.Errorf("newadmin roles = %+v, %v", roles, err)
	}
}

func TestExecuteUserImportPostCommitAndConcurrentRace(t *testing.T) {
	t.Parallel()

	t.Run("commit failure publishes no events", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.store.commitErr = errors.New("db commit failed")

		csvBody := "username,firstname,lastname,email,password,role\nbudi,Budi,Santoso,budi@example.com,,student\n"
		if _, err := f.service.ExecuteUserImport(t.Context(), f.adminID, strings.NewReader(csvBody)); err == nil {
			t.Fatal("expected commit failure")
		}
		if len(f.publisher.events) != 0 || len(f.authorizer.invalidated) != 0 {
			t.Errorf("side effects occurred before commit: events=%v invalidated=%v",
				f.publisher.events, f.authorizer.invalidated)
		}
	})

	t.Run("concurrent unique conflict skips row and clears generated password", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		racedStore := &racingBulkStore{fakeStore: f.store, skipUsername: "raced"}
		svc, err := NewService(t.Context(), racedStore, f.authorizer, f.publisher, f.files,
			f.service.tokens, f.service.refreshTTL, f.service.logger)
		if err != nil {
			t.Fatalf("NewService: %v", err)
		}

		csvBody := strings.Join([]string{
			"username,firstname,lastname,email,password,role",
			"winner,Win,Ner,winner@example.com,,student",
			"raced,Race,Conflict,raced@example.com,,student",
		}, "\n")
		res, err := svc.ExecuteUserImport(t.Context(), f.adminID, strings.NewReader(csvBody))
		if err != nil {
			t.Fatalf("ExecuteUserImport: %v", err)
		}
		if res.CreatedRows != 1 || res.SkippedRows != 1 || res.FailedRows != 0 {
			t.Fatalf("summary = %+v", res)
		}
		if res.Rows[0].Status != ImportStatusCreated || res.Rows[0].GeneratedPassword == "" {
			t.Errorf("winner row = %+v", res.Rows[0])
		}
		if res.Rows[1].Status != ImportStatusSkipped || res.Rows[1].ErrorCode != ImportErrAlreadyExists ||
			res.Rows[1].GeneratedPassword != "" || res.Rows[1].PasswordGenerated {
			t.Errorf("raced row = %+v", res.Rows[1])
		}
	})
}

type racingBulkStore struct {
	*fakeStore
	skipUsername string
}

func (r *racingBulkStore) InTx(ctx context.Context, fn func(Querier) error) error {
	return r.fakeStore.InTx(ctx, func(q Querier) error {
		return fn(&racingQuerier{Querier: q, skipUsername: r.skipUsername})
	})
}

type racingQuerier struct {
	Querier
	skipUsername string
}

func (q *racingQuerier) BulkCreateUsers(ctx context.Context, users []User) ([]uuid.UUID, error) {
	filtered := make([]User, 0, len(users))
	for _, u := range users {
		if u.Username == q.skipUsername {
			continue
		}
		filtered = append(filtered, u)
	}
	return q.Querier.BulkCreateUsers(ctx, filtered)
}

type fakeCohortResolver struct {
	cohorts   map[string]ResolvedCohort
	forbidden map[uuid.UUID]bool
	added     map[uuid.UUID][]uuid.UUID
}

func (f *fakeCohortResolver) ResolveByIDNumbers(_ context.Context, idNumbers []string) (map[string]ResolvedCohort, error) {
	out := map[string]ResolvedCohort{}
	for _, raw := range idNumbers {
		key := strings.ToLower(strings.TrimSpace(raw))
		if rc, ok := f.cohorts[key]; ok {
			out[key] = rc
		}
	}
	return out, nil
}

func (f *fakeCohortResolver) CanManage(_ context.Context, _ uuid.UUID, c ResolvedCohort) (bool, error) {
	return !f.forbidden[c.ID], nil
}

func (f *fakeCohortResolver) AddImportedMembers(_ context.Context, _, cohortID uuid.UUID, userIDs []uuid.UUID) error {
	if f.added == nil {
		f.added = map[uuid.UUID][]uuid.UUID{}
	}
	f.added[cohortID] = append(f.added[cohortID], userIDs...)
	return nil
}

func TestUserImportCohortValidationAndAssignment(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	allowedID := uuid.New()
	forbiddenID := uuid.New()
	cohorts := &fakeCohortResolver{
		cohorts: map[string]ResolvedCohort{
			"2026-ipa": {ID: allowedID, IDNumber: "2026-IPA", Scope: "system"},
			"secret":   {ID: forbiddenID, IDNumber: "secret", Scope: "category"},
		},
		forbidden: map[uuid.UUID]bool{forbiddenID: true},
	}
	f.service.SetCohorts(cohorts)

	csvBody := strings.Join([]string{
		"username,firstname,lastname,email,password,role,cohort",
		"valid1,Val,One,valid1@example.com,Password123!,student,2026-ipa",
		"valid2,Val,Two,valid2@example.com,Password123!,student,2026-IPA",
		"unknownc,Unk,Coh,unk@example.com,Password123!,student,does-not-exist",
		"forbidc,Forb,Coh,forb@example.com,Password123!,student,secret",
	}, "\n")

	preview, err := f.service.PreviewUserImport(t.Context(), f.adminID, strings.NewReader(csvBody))
	if err != nil {
		t.Fatalf("PreviewUserImport: %v", err)
	}
	if preview.ValidRows != 2 || preview.ErrorRows != 2 {
		t.Fatalf("preview = %+v", preview)
	}
	if preview.Rows[2].ErrorCode != ImportErrUnknownCohort || preview.Rows[3].ErrorCode != ImportErrForbiddenCohort {
		t.Errorf("preview cohort error codes = %+v", preview.Rows[2:])
	}

	res, err := f.service.ExecuteUserImport(t.Context(), f.adminID, strings.NewReader(csvBody))
	if err != nil {
		t.Fatalf("ExecuteUserImport: %v", err)
	}
	if res.CreatedRows != 2 || res.FailedRows != 2 || res.SkippedRows != 0 {
		t.Fatalf("execute = %+v", res)
	}
	if len(cohorts.added[allowedID]) != 2 {
		t.Errorf("added to allowed cohort = %v, want 2 user IDs", cohorts.added[allowedID])
	}
	if len(cohorts.added[forbiddenID]) != 0 {
		t.Errorf("forbidden cohort unexpectedly received members: %v", cohorts.added[forbiddenID])
	}
}

type fakeImportBlobStore struct {
	blobs   map[string]string
	deleted []string
}

func (f *fakeImportBlobStore) SetBlob(_ context.Context, key, value string, _ time.Duration) error {
	if f.blobs == nil {
		f.blobs = make(map[string]string)
	}
	f.blobs[key] = value
	return nil
}

func (f *fakeImportBlobStore) GetBlob(ctx context.Context, key string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	v, ok := f.blobs[key]
	if !ok {
		return "", apperr.ErrNotFound
	}
	return v, nil
}

func (f *fakeImportBlobStore) DeleteBlob(_ context.Context, key string) error {
	delete(f.blobs, key)
	f.deleted = append(f.deleted, key)
	return nil
}

type noopAsyncEnqueuer struct{}

func (noopAsyncEnqueuer) Enqueue(_ context.Context, _ worker.EnqueueOptions) (worker.Job, error) {
	return worker.Job{}, nil
}

func TestHandleAsyncUserImportPreservesBlobOnLeaseLoss(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	blobs := &fakeImportBlobStore{}
	const secret = "unit-test-import-secret-32-bytes!"
	f.service.SetAsyncImport(noopAsyncEnqueuer{}, blobs, secret)

	csvBody := strings.Join([]string{
		"username,firstname,lastname,email,password,role",
		"leaseuser,Lease,User,leaseuser@example.com,Password123!,student",
	}, "\n")
	encrypted, err := encryptImportBlob(secret, []byte(csvBody))
	if err != nil {
		t.Fatalf("encryptImportBlob: %v", err)
	}
	const blobKey = "elgo:import-blob:lease-test"
	if err = blobs.SetBlob(t.Context(), blobKey, encrypted, time.Minute); err != nil {
		t.Fatalf("SetBlob: %v", err)
	}
	payloadBytes, err := json.Marshal(asyncImportPayload{ActorID: f.adminID, BlobKey: blobKey})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	job := worker.Job{ID: uuid.New(), JobType: worker.JobTypeIAMUserImport, Payload: payloadBytes}

	// 1. When cancelled due to ErrLeaseLost, HandleAsyncUserImportJob must
	// abort and keep the encrypted blob intact for the replacement worker.
	lostCtx, cancelLost := context.WithCancelCause(t.Context())
	cancelLost(worker.ErrLeaseLost)
	if _, runErr := f.service.HandleAsyncUserImportJob(lostCtx, job); runErr == nil {
		t.Fatal("expected error when job context was cancelled by ErrLeaseLost")
	}
	if _, ok := blobs.blobs[blobKey]; !ok {
		t.Fatal("ephemeral import blob was deleted despite ErrLeaseLost")
	}

	// 2. Replacement worker executes with a live context and purges the blob on completion.
	resBytes, err := f.service.HandleAsyncUserImportJob(t.Context(), job)
	if err != nil {
		t.Fatalf("replacement HandleAsyncUserImportJob: %v", err)
	}
	var res AsyncImportResult
	if err = json.Unmarshal(resBytes, &res); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if res.CreatedRows != 1 {
		t.Fatalf("CreatedRows = %d, want 1", res.CreatedRows)
	}
	if _, ok := blobs.blobs[blobKey]; ok {
		t.Fatal("ephemeral import blob was not purged after successful execution")
	}
}
