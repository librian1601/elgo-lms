package iam

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	// MaxImportSize is the largest CSV upload accepted for synchronous bulk user
	// import, in bytes (2 MiB).
	MaxImportSize = 2 << 20
	// MaxImportRows is the maximum number of data rows accepted in a single
	// synchronous CSV import (excluding the header and blank lines).
	MaxImportRows = 1000
	// importBatchSize is how many users are written per database transaction.
	importBatchSize = 100

	// importFileField is the multipart form field name for CSV uploads.
	importFileField = "file"

	// csvUTF8BOM is stripped on input and written on CSV downloads so
	// spreadsheet programs decode UTF-8 reliably.
	csvUTF8BOM = "\xef\xbb\xbf"
	// csvFormulaPrefixes start cells that spreadsheet applications evaluate as
	// formulas (OWASP CSV injection).
	csvFormulaPrefixes = "=+-@\t\r"
)

// Preview row statuses returned by PreviewUserImport.
const (
	ImportPreviewValid = "valid"
	ImportPreviewError = "error"
)

// Execution row statuses returned by ExecuteUserImport.
const (
	ImportStatusCreated = "created"
	ImportStatusSkipped = "skipped"
	ImportStatusFailed  = "failed"
)

// Machine-readable error codes for file-level CSV import rejections (HTTP 400).
const (
	ErrCodeImportFileMissing      = "missing_file"
	ErrCodeImportFileTooLarge     = "file_too_large"
	ErrCodeImportTooManyRows      = "too_many_rows"
	ErrCodeImportInvalidCSV       = "invalid_csv"
	ErrCodeImportEmptyCSV         = "empty_csv"
	ErrCodeImportMissingHeaders   = "missing_headers"
	ErrCodeImportDuplicateHeaders = "duplicate_headers"
)

// Machine-readable error codes for per-row CSV import validation and execution.
const (
	ImportErrInvalidColumnCount = "invalid_column_count"
	ImportErrMissingRequired    = "missing_required_field"
	ImportErrInvalidUsername    = "invalid_username"
	ImportErrInvalidName        = "invalid_name"
	ImportErrInvalidEmail       = "invalid_email"
	ImportErrInvalidPassword    = "invalid_password"
	ImportErrInvalidRole        = "invalid_role"
	ImportErrForbiddenRole      = "forbidden_role"
	ImportErrUnknownCohort      = "unknown_cohort"
	ImportErrForbiddenCohort    = "forbidden_cohort"
	ImportErrDuplicateInFile    = "duplicate_in_file"
	ImportErrAlreadyExists      = "already_exists"
)

var requiredImportHeaders = []string{"username", "firstname", "lastname", "email", "password", "role"}

// ImportPreviewRow describes one CSV data row in a dry-run preview.
type ImportPreviewRow struct {
	RowNumber            int
	Username             string
	FirstName            string
	LastName             string
	Email                string
	Role                 string
	Cohort               string
	WillGeneratePassword bool
	Status               string
	ErrorCode            string
	Message              string
}

// ImportPreview is the dry-run summary and per-row report of PreviewUserImport.
type ImportPreview struct {
	TotalRows int
	ValidRows int
	ErrorRows int
	Rows      []ImportPreviewRow
}

// ImportResultRow describes the outcome of one CSV data row in ExecuteUserImport.
type ImportResultRow struct {
	RowNumber         int
	Username          string
	FirstName         string
	LastName          string
	Email             string
	Role              string
	Cohort            string
	Status            string
	UserID            *uuid.UUID
	PasswordGenerated bool
	// GeneratedPassword is populated once for rows created with an empty
	// password column. It is never stored in plain text or logged.
	GeneratedPassword string
	ErrorCode         string
	Message           string
}

// ImportResult is the execution summary, per-row report, and formula-safe CSV
// report of ExecuteUserImport.
type ImportResult struct {
	TotalRows   int
	CreatedRows int
	SkippedRows int
	FailedRows  int
	Rows        []ImportResultRow
	ReportCSV   string
}

// AuthorizeUserImport checks that actorID holds user:manage in the system
// context. Handlers call this before reading a multipart CSV upload.
func (s *Service) AuthorizeUserImport(ctx context.Context, actorID uuid.UUID) error {
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return fmt.Errorf("iam.AuthorizeUserImport: %w", err)
	}
	return nil
}

// PreviewUserImport parses and validates a CSV upload without writing anything
// to the database.
func (s *Service) PreviewUserImport(ctx context.Context, actorID uuid.UUID, r io.Reader) (ImportPreview, error) {
	if err := s.AuthorizeUserImport(ctx, actorID); err != nil {
		return ImportPreview{}, fmt.Errorf("iam.PreviewUserImport: %w", err)
	}
	raw, err := readImportBytes(r)
	if err != nil {
		return ImportPreview{}, fmt.Errorf("iam.PreviewUserImport: %w", err)
	}
	parsed, err := parseImportCSV(raw)
	if err != nil {
		return ImportPreview{}, fmt.Errorf("iam.PreviewUserImport: %w", err)
	}
	validated, err := s.validateImportRows(ctx, actorID, parsed)
	if err != nil {
		return ImportPreview{}, fmt.Errorf("iam.PreviewUserImport: %w", err)
	}

	preview := ImportPreview{
		TotalRows: len(validated),
		Rows:      make([]ImportPreviewRow, len(validated)),
	}
	for i, row := range validated {
		item := ImportPreviewRow{
			RowNumber:            row.rowNumber,
			Username:             row.username,
			FirstName:            row.firstName,
			LastName:             row.lastName,
			Email:                row.email,
			Role:                 row.roleSlug,
			Cohort:               row.cohort,
			WillGeneratePassword: row.valid() && row.generatePassword,
		}
		if row.valid() {
			item.Status = ImportPreviewValid
			preview.ValidRows++
		} else {
			item.Status = ImportPreviewError
			item.ErrorCode = row.errorCode
			item.Message = row.message
			preview.ErrorRows++
		}
		preview.Rows[i] = item
	}
	return preview, nil
}

// ExecuteUserImport re-validates a CSV upload on the server and inserts all
// valid users (and optional system roles) in batches. Rows with an empty
// password receive a strong random password with force_password_change enabled,
// returned once in the response and inside ReportCSV without ever being logged.
func (s *Service) ExecuteUserImport(ctx context.Context, actorID uuid.UUID, r io.Reader) (ImportResult, error) {
	if err := s.AuthorizeUserImport(ctx, actorID); err != nil {
		return ImportResult{}, fmt.Errorf("iam.ExecuteUserImport: %w", err)
	}
	raw, err := readImportBytes(r)
	if err != nil {
		return ImportResult{}, fmt.Errorf("iam.ExecuteUserImport: %w", err)
	}
	parsed, err := parseImportCSV(raw)
	if err != nil {
		return ImportResult{}, fmt.Errorf("iam.ExecuteUserImport: %w", err)
	}
	validated, err := s.validateImportRows(ctx, actorID, parsed)
	if err != nil {
		return ImportResult{}, fmt.Errorf("iam.ExecuteUserImport: %w", err)
	}

	result := ImportResult{
		TotalRows: len(validated),
		Rows:      make([]ImportResultRow, len(validated)),
	}
	prepared := make([]preparedImportUser, 0, len(validated))

	for i, row := range validated {
		base := ImportResultRow{
			RowNumber: row.rowNumber,
			Username:  row.username,
			FirstName: row.firstName,
			LastName:  row.lastName,
			Email:     row.email,
			Role:      row.roleSlug,
			Cohort:    row.cohort,
		}
		if !row.valid() {
			base.ErrorCode = row.errorCode
			base.Message = row.message
			if row.isDuplicateOnly {
				base.Status = ImportStatusSkipped
				result.SkippedRows++
			} else {
				base.Status = ImportStatusFailed
				result.FailedRows++
			}
			result.Rows[i] = base
			continue
		}

		userID, idErr := uuid.NewV7()
		if idErr != nil {
			return ImportResult{}, fmt.Errorf("iam.ExecuteUserImport: %w", idErr)
		}
		password := row.password
		var generatedPassword string
		if row.generatePassword {
			if generatedPassword, idErr = generateImportPassword(); idErr != nil {
				return ImportResult{}, fmt.Errorf("iam.ExecuteUserImport: %w", idErr)
			}
			password = generatedPassword
		}
		prepared = append(prepared, preparedImportUser{
			resultIdx:         i,
			userID:            userID,
			row:               row,
			plaintextPassword: password,
			generatedPassword: generatedPassword,
		})
		result.Rows[i] = base
	}

	if len(prepared) > 0 {
		// Hash passwords outside any DB transaction so locks are never held
		// while Argon2id runs.
		if err = s.hashPreparedImportUsers(ctx, prepared); err != nil {
			return ImportResult{}, fmt.Errorf("iam.ExecuteUserImport: %w", err)
		}
		if err = s.commitImportBatches(ctx, actorID, prepared, &result); err != nil {
			return ImportResult{}, fmt.Errorf("iam.ExecuteUserImport: %w", err)
		}
	}

	reportCSV, err := RenderImportReportCSV(result.Rows)
	if err != nil {
		return ImportResult{}, fmt.Errorf("iam.ExecuteUserImport: %w", err)
	}
	result.ReportCSV = string(reportCSV)
	return result, nil
}

// UserImportTemplate returns the UTF-8 CSV template for bulk user import.
func (s *Service) UserImportTemplate(ctx context.Context, actorID uuid.UUID) ([]byte, error) {
	if err := s.AuthorizeUserImport(ctx, actorID); err != nil {
		return nil, fmt.Errorf("iam.UserImportTemplate: %w", err)
	}
	content, err := ImportTemplateCSV()
	if err != nil {
		return nil, fmt.Errorf("iam.UserImportTemplate: %w", err)
	}
	return content, nil
}

// SafeCSVCell neutralizes spreadsheet formula injection (OWASP CSV injection)
// by prefixing cells that begin with =, +, -, @, tab, or carriage return
// (including after leading spaces) with a single apostrophe.
func SafeCSVCell(value string) string {
	if isFormulaCell(value) {
		return "'" + value
	}
	return value
}

func isFormulaCell(value string) bool {
	if value == "" {
		return false
	}
	if strings.ContainsRune(csvFormulaPrefixes, rune(value[0])) {
		return true
	}
	trimmed := strings.TrimLeft(value, " ")
	return trimmed != "" && strings.ContainsRune(csvFormulaPrefixes, rune(trimmed[0]))
}

// RenderImportReportCSV serializes import execution results as a UTF-8 CSV
// (with BOM) where every cell passes through SafeCSVCell.
func RenderImportReportCSV(rows []ImportResultRow) ([]byte, error) {
	var buf bytes.Buffer
	if _, err := buf.WriteString(csvUTF8BOM); err != nil {
		return nil, fmt.Errorf("iam.RenderImportReportCSV: %w", err)
	}
	writer := csv.NewWriter(&buf)
	header := []string{
		"row_number", "username", "firstname", "lastname", "email",
		"role", "cohort", "status", "generated_password", "error_code", "message",
	}
	if err := writer.Write(safeCSVRow(header)); err != nil {
		return nil, fmt.Errorf("iam.RenderImportReportCSV: %w", err)
	}
	for _, row := range rows {
		record := []string{
			strconv.Itoa(row.RowNumber),
			row.Username,
			row.FirstName,
			row.LastName,
			row.Email,
			row.Role,
			row.Cohort,
			row.Status,
			row.GeneratedPassword,
			row.ErrorCode,
			row.Message,
		}
		if err := writer.Write(safeCSVRow(record)); err != nil {
			return nil, fmt.Errorf("iam.RenderImportReportCSV: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("iam.RenderImportReportCSV: %w", err)
	}
	return buf.Bytes(), nil
}

// ImportTemplateCSV renders a formula-safe UTF-8 CSV template (with BOM)
// showing the canonical columns and two sample rows.
func ImportTemplateCSV() ([]byte, error) {
	var buf bytes.Buffer
	if _, err := buf.WriteString(csvUTF8BOM); err != nil {
		return nil, fmt.Errorf("iam.ImportTemplateCSV: %w", err)
	}
	writer := csv.NewWriter(&buf)
	records := [][]string{
		{"username", "firstname", "lastname", "email", "password", "role", "cohort"},
		{"ani.wijaya", "Ani", "Wijaya", "ani.wijaya@example.edu", "", "student", "2026-ipa-1"},
		{"budi.santoso", "Budi", "Santoso", "budi.santoso@example.edu", "ChangeMe123!", "teacher", ""},
	}
	for _, record := range records {
		if err := writer.Write(safeCSVRow(record)); err != nil {
			return nil, fmt.Errorf("iam.ImportTemplateCSV: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("iam.ImportTemplateCSV: %w", err)
	}
	return buf.Bytes(), nil
}

func safeCSVRow(cells []string) []string {
	out := make([]string, len(cells))
	for i, cell := range cells {
		out[i] = SafeCSVCell(cell)
	}
	return out
}

// generateImportPassword returns a crypto/rand password that never starts with
// a CSV formula trigger character, so spreadsheets and plain-text editors show
// the exact same credential without leading-apostrophe escaping.
func generateImportPassword() (string, error) {
	for {
		pw, err := generatePassword()
		if err != nil {
			return "", err
		}
		if !isFormulaCell(pw) {
			return pw, nil
		}
	}
}

func readImportBytes(r io.Reader) ([]byte, error) {
	if r == nil {
		return nil, apperr.InvalidCode(ErrCodeImportFileMissing, "a CSV file is required",
			map[string]string{importFileField: "is required"})
	}
	raw, err := io.ReadAll(io.LimitReader(r, MaxImportSize+1))
	if err != nil {
		return nil, fmt.Errorf("read csv: %w", err)
	}
	if len(raw) > MaxImportSize {
		return nil, apperr.InvalidCode(ErrCodeImportFileTooLarge,
			fmt.Sprintf("CSV file must not exceed %d bytes (2 MiB)", MaxImportSize),
			map[string]string{importFileField: "must not be larger than 2 MiB"})
	}
	return raw, nil
}

type parsedImportRow struct {
	rowNumber      int
	username       string
	firstName      string
	lastName       string
	email          string
	password       string
	role           string
	cohort         string
	columnCountErr string
}

type headerIndex struct {
	username  int
	firstName int
	lastName  int
	email     int
	password  int
	role      int
	cohort    int
	totalCols int
}

func parseImportHeaders(header []string) (headerIndex, error) {
	idx := headerIndex{
		username: -1, firstName: -1, lastName: -1, email: -1,
		password: -1, role: -1, cohort: -1, totalCols: len(header),
	}
	seen := make(map[string]bool, len(header))
	var duplicates []string
	for i, rawCol := range header {
		col := strings.ToLower(strings.TrimSpace(rawCol))
		switch col {
		case "username", "firstname", "lastname", "email", "password", "role", "cohort":
			if seen[col] {
				duplicates = append(duplicates, col)
				continue
			}
			seen[col] = true
			switch col {
			case "username":
				idx.username = i
			case "firstname":
				idx.firstName = i
			case "lastname":
				idx.lastName = i
			case "email":
				idx.email = i
			case "password":
				idx.password = i
			case "role":
				idx.role = i
			case "cohort":
				idx.cohort = i
			}
		}
	}
	if len(duplicates) > 0 {
		msg := "CSV file contains duplicate header columns: " + strings.Join(duplicates, ", ")
		return headerIndex{}, apperr.InvalidCode(ErrCodeImportDuplicateHeaders, msg,
			map[string]string{importFileField: msg})
	}
	var missing []string
	for _, req := range requiredImportHeaders {
		if !seen[req] {
			missing = append(missing, req)
		}
	}
	if len(missing) > 0 {
		msg := "CSV file is missing required header columns: " + strings.Join(missing, ", ")
		return headerIndex{}, apperr.InvalidCode(ErrCodeImportMissingHeaders, msg,
			map[string]string{importFileField: msg})
	}
	return idx, nil
}

func parseImportCSV(raw []byte) ([]parsedImportRow, error) {
	if len(raw) > MaxImportSize {
		return nil, apperr.InvalidCode(ErrCodeImportFileTooLarge,
			fmt.Sprintf("CSV file must not exceed %d bytes (2 MiB)", MaxImportSize),
			map[string]string{importFileField: "must not be larger than 2 MiB"})
	}
	raw = bytes.TrimPrefix(raw, []byte(csvUTF8BOM))
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, apperr.InvalidCode(ErrCodeImportEmptyCSV, "CSV file is empty",
			map[string]string{importFileField: "CSV file is empty"})
	}
	if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return nil, apperr.InvalidCode(ErrCodeImportInvalidCSV, "CSV file must be valid UTF-8 without NUL bytes",
			map[string]string{importFileField: "must be valid UTF-8 text"})
	}

	reader := csv.NewReader(bytes.NewReader(raw))
	// Allow variable column counts so a malformed row is reported per-row
	// rather than aborting the entire file.
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return nil, apperr.InvalidCode(ErrCodeImportEmptyCSV, "CSV file is empty",
			map[string]string{importFileField: "CSV file is empty"})
	}
	if err != nil {
		return nil, apperr.InvalidCode(ErrCodeImportInvalidCSV, "CSV header could not be parsed",
			map[string]string{importFileField: "invalid CSV syntax"})
	}
	cols, err := parseImportHeaders(header)
	if err != nil {
		return nil, err
	}

	var rows []parsedImportRow
	for {
		record, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return nil, apperr.InvalidCode(ErrCodeImportInvalidCSV, "CSV file contains malformed syntax",
				map[string]string{importFileField: "invalid CSV syntax"})
		}
		if isBlankCSVRecord(record) {
			continue
		}
		if len(rows) >= MaxImportRows {
			msg := fmt.Sprintf("CSV file exceeds the maximum of %d data rows", MaxImportRows)
			return nil, apperr.InvalidCode(ErrCodeImportTooManyRows, msg,
				map[string]string{importFileField: msg})
		}

		line, _ := reader.FieldPos(0)
		if line < 2 {
			line = len(rows) + 2
		}
		row := parsedImportRow{
			rowNumber: line,
			username:  cellAt(record, cols.username),
			firstName: cellAt(record, cols.firstName),
			lastName:  cellAt(record, cols.lastName),
			email:     cellAt(record, cols.email),
			password:  cellAt(record, cols.password),
			role:      cellAt(record, cols.role),
			cohort:    cellAt(record, cols.cohort),
		}
		if len(record) != cols.totalCols {
			row.columnCountErr = fmt.Sprintf("expected %d columns, got %d", cols.totalCols, len(record))
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, apperr.InvalidCode(ErrCodeImportEmptyCSV, "CSV file contains no data rows",
			map[string]string{importFileField: "CSV file contains no data rows"})
	}
	return rows, nil
}

func isBlankCSVRecord(record []string) bool {
	for _, cell := range record {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func cellAt(record []string, index int) string {
	if index < 0 || index >= len(record) {
		return ""
	}
	return record[index]
}

type validatedImportRow struct {
	rowNumber        int
	username         string
	firstName        string
	lastName         string
	email            string
	password         string
	generatePassword bool
	roleSlug         string
	role             *Role
	cohort           string
	cohortID         *uuid.UUID
	errorCode        string
	message          string
	isDuplicateOnly  bool
}

func (r validatedImportRow) valid() bool { return r.errorCode == "" }

type rowIssue struct {
	code    string
	message string
}

func (s *Service) validateImportRows(ctx context.Context, actorID uuid.UUID, parsed []parsedImportRow) ([]validatedImportRow, error) {
	canAssignRoles := true
	if err := s.require(ctx, actorID, CapRoleAssign); err != nil {
		if !errors.Is(err, apperr.ErrForbidden) {
			return nil, err
		}
		canAssignRoles = false
	}
	actorIsSystemAdmin := false
	if canAssignRoles {
		var err error
		actorIsSystemAdmin, err = s.isSystemAdmin(ctx, actorID)
		if err != nil {
			return nil, err
		}
	}

	roles, err := s.store.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	rolesBySlug := make(map[string]Role, len(roles))
	for _, role := range roles {
		rolesBySlug[strings.ToLower(role.Slug)] = role
	}

	candidateUsernames, candidateEmails, candidateCohorts := collectImportLookupKeys(parsed)
	dbUsernames, err := s.existingUsernameSet(ctx, candidateUsernames)
	if err != nil {
		return nil, err
	}
	dbEmailsLower, err := s.existingEmailLowerSet(ctx, candidateEmails)
	if err != nil {
		return nil, err
	}
	resolvedCohorts, cohortManageAllowed, err := s.resolveImportCohorts(ctx, actorID, candidateCohorts)
	if err != nil {
		return nil, err
	}

	seenUsernames := make(map[string]int, len(parsed))
	seenEmailsLower := make(map[string]int, len(parsed))
	out := make([]validatedImportRow, len(parsed))

	for i, raw := range parsed {
		v := validatedImportRow{
			rowNumber: raw.rowNumber,
			username:  strings.ToLower(strings.TrimSpace(raw.username)),
			firstName: strings.TrimSpace(raw.firstName),
			lastName:  strings.TrimSpace(raw.lastName),
			email:     strings.TrimSpace(raw.email),
			roleSlug:  strings.ToLower(strings.TrimSpace(raw.role)),
			cohort:    strings.TrimSpace(raw.cohort),
		}
		if strings.TrimSpace(raw.password) == "" {
			v.generatePassword = true
		} else {
			v.password = raw.password
		}

		if raw.columnCountErr != "" {
			v.errorCode = ImportErrInvalidColumnCount
			v.message = raw.columnCountErr
			out[i] = v
			continue
		}

		var hardIssues []rowIssue
		var dupIssues []rowIssue

		if v.username == "" {
			hardIssues = append(hardIssues, rowIssue{ImportErrMissingRequired, "username is required"})
		} else if !usernamePattern.MatchString(v.username) {
			hardIssues = append(hardIssues, rowIssue{ImportErrInvalidUsername, "username must be 3-64 letters, digits, dots, underscores or hyphens"})
		}

		if v.firstName == "" {
			hardIssues = append(hardIssues, rowIssue{ImportErrMissingRequired, "firstname is required"})
		} else if !validImportName(v.firstName) {
			hardIssues = append(hardIssues, rowIssue{ImportErrInvalidName, fmt.Sprintf("firstname must be one line of at most %d characters", maxNameLen)})
		}

		if v.lastName == "" {
			hardIssues = append(hardIssues, rowIssue{ImportErrMissingRequired, "lastname is required"})
		} else if !validImportName(v.lastName) {
			hardIssues = append(hardIssues, rowIssue{ImportErrInvalidName, fmt.Sprintf("lastname must be one line of at most %d characters", maxNameLen)})
		}

		emailLower := strings.ToLower(v.email)
		if v.email == "" {
			hardIssues = append(hardIssues, rowIssue{ImportErrMissingRequired, "email is required"})
		} else if _, emailErr := normalizeEmail(v.email); emailErr != nil {
			hardIssues = append(hardIssues, rowIssue{ImportErrInvalidEmail, "email must be a valid email address"})
		}

		if !v.generatePassword {
			if !validText(v.password) || validatePassword(v.password) != nil {
				hardIssues = append(hardIssues, rowIssue{ImportErrInvalidPassword, "password must be 8-128 characters"})
			}
		}

		if v.roleSlug != "" {
			switch {
			case !canAssignRoles:
				hardIssues = append(hardIssues, rowIssue{ImportErrForbiddenRole, "assigning roles requires the role:assign capability"})
			case v.roleSlug == RoleSystemAdmin && !actorIsSystemAdmin:
				hardIssues = append(hardIssues, rowIssue{ImportErrForbiddenRole, "only a system administrator may assign the system_admin role"})
			default:
				if role, ok := rolesBySlug[v.roleSlug]; ok {
					resolved := role
					v.role = &resolved
				} else {
					hardIssues = append(hardIssues, rowIssue{ImportErrInvalidRole, fmt.Sprintf("unknown role %q", v.roleSlug)})
				}
			}
		}

		if v.cohort != "" && s.cohorts != nil {
			key := strings.ToLower(v.cohort)
			if rc, ok := resolvedCohorts[key]; !ok {
				hardIssues = append(hardIssues, rowIssue{ImportErrUnknownCohort, fmt.Sprintf("unknown cohort %q", v.cohort)})
			} else if !cohortManageAllowed[rc.ID] {
				hardIssues = append(hardIssues, rowIssue{ImportErrForbiddenCohort, fmt.Sprintf("assigning users to cohort %q requires cohort:manage", v.cohort)})
			} else {
				cid := rc.ID
				v.cohortID = &cid
			}
		}

		if v.username != "" {
			if firstRow, dup := seenUsernames[v.username]; dup {
				dupIssues = append(dupIssues, rowIssue{
					ImportErrDuplicateInFile,
					fmt.Sprintf("duplicate username in file (first seen on row %d)", firstRow),
				})
			} else {
				seenUsernames[v.username] = raw.rowNumber
			}
			if dbUsernames[v.username] {
				dupIssues = append(dupIssues, rowIssue{ImportErrAlreadyExists, "username already exists"})
			}
		}

		if emailLower != "" {
			if firstRow, dup := seenEmailsLower[emailLower]; dup {
				dupIssues = append(dupIssues, rowIssue{
					ImportErrDuplicateInFile,
					fmt.Sprintf("duplicate email in file (first seen on row %d)", firstRow),
				})
			} else {
				seenEmailsLower[emailLower] = raw.rowNumber
			}
			if dbEmailsLower[emailLower] {
				dupIssues = append(dupIssues, rowIssue{ImportErrAlreadyExists, "email already exists"})
			}
		}

		switch {
		case len(hardIssues) > 0:
			// Validation and privilege errors always take precedence over duplicates
			// so forbidden role escalations never get downgraded to "skipped".
			all := append(hardIssues, dupIssues...)
			v.errorCode = primaryErrorCode(hardIssues)
			v.message = joinIssueMessages(all)
		case len(dupIssues) > 0:
			v.errorCode = dupIssues[0].code
			v.message = joinIssueMessages(dupIssues)
			v.isDuplicateOnly = true
		}

		out[i] = v
	}
	return out, nil
}

func validImportName(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl) && utf8.RuneCountInString(s) <= maxNameLen
}

func primaryErrorCode(issues []rowIssue) string {
	for _, issue := range issues {
		if issue.code == ImportErrForbiddenRole || issue.code == ImportErrForbiddenCohort {
			return issue.code
		}
	}
	return issues[0].code
}

func joinIssueMessages(issues []rowIssue) string {
	messages := make([]string, len(issues))
	for i, issue := range issues {
		messages[i] = issue.message
	}
	return strings.Join(messages, "; ")
}

func collectImportLookupKeys(rows []parsedImportRow) (usernames, emailsLower, cohortIDNumbers []string) {
	seenUsers := make(map[string]struct{}, len(rows))
	seenEmails := make(map[string]struct{}, len(rows))
	seenCohorts := make(map[string]struct{})
	for _, row := range rows {
		if row.columnCountErr != "" {
			continue
		}
		if u := strings.ToLower(strings.TrimSpace(row.username)); u != "" {
			if _, ok := seenUsers[u]; !ok {
				seenUsers[u] = struct{}{}
				usernames = append(usernames, u)
			}
		}
		if e := strings.ToLower(strings.TrimSpace(row.email)); e != "" {
			if _, ok := seenEmails[e]; !ok {
				seenEmails[e] = struct{}{}
				emailsLower = append(emailsLower, e)
			}
		}
		if c := strings.ToLower(strings.TrimSpace(row.cohort)); c != "" {
			if _, ok := seenCohorts[c]; !ok {
				seenCohorts[c] = struct{}{}
				cohortIDNumbers = append(cohortIDNumbers, c)
			}
		}
	}
	return usernames, emailsLower, cohortIDNumbers
}

func (s *Service) resolveImportCohorts(ctx context.Context, actorID uuid.UUID, idNumbers []string) (map[string]ResolvedCohort, map[uuid.UUID]bool, error) {
	if s.cohorts == nil || len(idNumbers) == 0 {
		return nil, nil, nil
	}
	resolved, err := s.cohorts.ResolveByIDNumbers(ctx, idNumbers)
	if err != nil {
		return nil, nil, err
	}
	allowed := make(map[uuid.UUID]bool, len(resolved))
	for _, rc := range resolved {
		if _, checked := allowed[rc.ID]; checked {
			continue
		}
		ok, permErr := s.cohorts.CanManage(ctx, actorID, rc)
		if permErr != nil {
			return nil, nil, permErr
		}
		allowed[rc.ID] = ok
	}
	return resolved, allowed, nil
}

func (s *Service) existingUsernameSet(ctx context.Context, usernames []string) (map[string]bool, error) {
	if len(usernames) == 0 {
		return map[string]bool{}, nil
	}
	existing, err := s.store.ListExistingUsernames(ctx, usernames)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(existing))
	for _, u := range existing {
		set[u] = true
	}
	return set, nil
}

func (s *Service) existingEmailLowerSet(ctx context.Context, emailsLower []string) (map[string]bool, error) {
	if len(emailsLower) == 0 {
		return map[string]bool{}, nil
	}
	existing, err := s.store.ListExistingEmailsLower(ctx, emailsLower)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(existing))
	for _, e := range existing {
		set[strings.ToLower(e)] = true
	}
	return set, nil
}

type preparedImportUser struct {
	resultIdx         int
	userID            uuid.UUID
	row               validatedImportRow
	plaintextPassword string
	generatedPassword string
	passwordHash      string
}

func (s *Service) hashPreparedImportUsers(ctx context.Context, items []preparedImportUser) error {
	// Cap bulk-import hashing to half the available cores so a large upload
	// never starves interactive logins sharing hashSlots.
	workers := min(len(items), max(1, runtime.GOMAXPROCS(0)/2))
	workCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	jobs := make(chan int, len(items))
	for i := range items {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for idx := range jobs {
				if workCtx.Err() != nil {
					return
				}
				hash, err := s.hash(workCtx, items[idx].plaintextPassword)
				if err != nil {
					cancel(err)
					return
				}
				items[idx].passwordHash = hash
				// Clear plaintext password as soon as it is hashed.
				items[idx].plaintextPassword = ""
			}
		})
	}
	wg.Wait()

	if err := context.Cause(workCtx); err != nil {
		return err
	}
	return nil
}

func (s *Service) commitImportBatches(ctx context.Context, actorID uuid.UUID, items []preparedImportUser, result *ImportResult) error {
	for start := 0; start < len(items); start += importBatchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(start+importBatchSize, len(items))
		if err := s.commitImportBatch(ctx, actorID, items[start:end], result); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) commitImportBatch(ctx context.Context, actorID uuid.UUID, batch []preparedImportUser, result *ImportResult) error {
	users := make([]User, len(batch))
	verifiedAt := s.now().UTC()
	for i, item := range batch {
		users[i] = User{
			ID:                  item.userID,
			Email:               item.row.email,
			Username:            item.row.username,
			FirstName:           item.row.firstName,
			LastName:            item.row.lastName,
			PasswordHash:        item.passwordHash,
			AuthMethod:          AuthManual,
			Suspended:           false,
			ForcePasswordChange: item.row.generatePassword,
			EmailVisibility:     EmailVisibleToCourseParticipants,
			EmailVerifiedAt:     &verifiedAt,
			ApprovalStatus:      ApprovalApproved,
		}
	}

	var insertedSet map[uuid.UUID]bool
	var createdRoles []RoleAssignment
	err := s.store.InTx(ctx, func(q Querier) error {
		insertedIDs, insertErr := q.BulkCreateUsers(ctx, users)
		if insertErr != nil {
			return insertErr
		}
		insertedSet = make(map[uuid.UUID]bool, len(insertedIDs))
		for _, id := range insertedIDs {
			insertedSet[id] = true
		}

		createdRoles = nil
		for _, item := range batch {
			if !insertedSet[item.userID] || item.row.role == nil {
				continue
			}
			assignmentID, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			createdRoles = append(createdRoles, RoleAssignment{
				ID:          assignmentID,
				UserID:      item.userID,
				RoleID:      item.row.role.ID,
				RoleSlug:    item.row.role.Slug,
				RoleName:    item.row.role.Name,
				ContextType: rbac.ContextSystem,
				ContextID:   nil,
			})
		}
		if len(createdRoles) > 0 {
			if assignErr := q.BulkCreateSystemRoleAssignments(ctx, createdRoles); assignErr != nil {
				return assignErr
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Publish events and invalidate caches only after the transaction commits.
	now := s.now().UTC()
	for _, item := range batch {
		if insertedSet[item.userID] {
			id := item.userID
			row := &result.Rows[item.resultIdx]
			row.Status = ImportStatusCreated
			row.UserID = &id
			row.PasswordGenerated = item.row.generatePassword
			row.GeneratedPassword = item.generatedPassword
			result.CreatedRows++

			s.publish(ctx, UserCreated{
				UserID:     item.userID,
				Email:      item.row.email,
				Username:   item.row.username,
				ActorID:    &actorID,
				OccurredAt: now,
			})
		} else {
			// Another request created an account with the same username or
			// email between validation and commit. Never expose a generated
			// password for an account we did not create.
			row := &result.Rows[item.resultIdx]
			row.Status = ImportStatusSkipped
			row.PasswordGenerated = false
			row.GeneratedPassword = ""
			row.ErrorCode = ImportErrAlreadyExists
			row.Message = "username or email already exists"
			result.SkippedRows++
		}
	}
	for _, assignment := range createdRoles {
		s.invalidate(ctx, assignment.UserID)
		s.publish(ctx, RoleAssigned{s.roleChange(assignment, &actorID)})
	}

	if s.cohorts != nil {
		var cohortOrder []uuid.UUID
		byCohort := make(map[uuid.UUID][]uuid.UUID)
		for _, item := range batch {
			if !insertedSet[item.userID] || item.row.cohortID == nil {
				continue
			}
			cid := *item.row.cohortID
			if _, exists := byCohort[cid]; !exists {
				cohortOrder = append(cohortOrder, cid)
			}
			byCohort[cid] = append(byCohort[cid], item.userID)
		}
		for _, cid := range cohortOrder {
			if addErr := s.cohorts.AddImportedMembers(ctx, actorID, cid, byCohort[cid]); addErr != nil {
				if errors.Is(addErr, apperr.ErrNotFound) {
					s.logger.WarnContext(ctx, "cohort disappeared during CSV user import",
						slog.String("cohort_id", cid.String()), slog.Any("error", addErr))
					continue
				}
				return addErr
			}
		}
	}
	return nil
}
