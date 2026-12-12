package cohort

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

func strPtr(s string) *string { return &s }

func TestCohortSQLIsolation(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sql", "queries", "cohort.sql"))
	if err != nil {
		t.Fatalf("read cohort.sql: %v", err)
	}
	// Strip SQL line comments so prose comments cannot trigger false positives.
	var sqlBody strings.Builder
	for line := range strings.SplitSeq(string(raw), "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "--") {
			continue
		}
		sqlBody.WriteString(line)
		sqlBody.WriteByte('\n')
	}
	body := sqlBody.String()
	for _, forbidden := range []string{"users", "enrollments"} {
		re := regexp.MustCompile(`(?i)\b(FROM|JOIN|INTO|UPDATE|DELETE\s+FROM)\s+` + forbidden + `\b`)
		if re.MatchString(body) {
			t.Errorf("cohort.sql must never touch table %q", forbidden)
		}
	}
}

func TestCohortCRUDValidationAndSanitization(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	catID := uuid.New()
	f.categories.existing[catID] = true

	// System cohort with category_id is invalid.
	if _, err := f.service.CreateCohort(ctx, f.adminID, NewCohort{
		Name: "Invalid", Scope: ScopeSystem, CategoryID: &catID, Visible: true,
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("system with category_id = %v, want ErrValidation", err)
	}

	// Category cohort without category_id is invalid.
	if _, err := f.service.CreateCohort(ctx, f.adminID, NewCohort{
		Name: "Invalid", Scope: ScopeCategory, Visible: true,
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("category without category_id = %v, want ErrValidation", err)
	}

	// Valid system cohort sanitizes HTML description.
	created, err := f.service.CreateCohort(ctx, f.adminID, NewCohort{
		Name:        "  IPA 2026  ",
		IDNumber:    strPtr("  2026-IPA-1 "),
		Description: `<p>Welcome <strong>students</strong><script>alert(1)</script></p>`,
		Scope:       ScopeSystem,
		Visible:     true,
	})
	if err != nil {
		t.Fatalf("CreateCohort: %v", err)
	}
	if created.Name != "IPA 2026" || created.IDNumber == nil || *created.IDNumber != "2026-IPA-1" {
		t.Errorf("created = %+v", created)
	}
	if strings.Contains(created.Description, "<script") || !strings.Contains(created.Description, "<strong>students</strong>") {
		t.Errorf("unsanitized description = %q", created.Description)
	}

	// Duplicate id_number (case-insensitive) conflicts.
	if _, err = f.service.CreateCohort(ctx, f.adminID, NewCohort{
		Name: "Dup", IDNumber: strPtr("2026-ipa-1"), Scope: ScopeSystem, Visible: true,
	}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("duplicate id_number = %v, want ErrConflict", err)
	}

	// Update clears id_number and changes visibility.
	hidden := false
	updated, err := f.service.UpdateCohort(ctx, f.adminID, created.ID, CohortChanges{
		SetIDNumber: true, IDNumber: nil, Visible: &hidden,
	})
	if err != nil {
		t.Fatalf("UpdateCohort: %v", err)
	}
	if updated.IDNumber != nil || updated.Visible {
		t.Errorf("updated = %+v", updated)
	}

	// Non-manager with only cohort:view cannot see a hidden cohort.
	viewer := uuid.New()
	f.auth.grant(viewer, CapCohortView, rbac.ContextRef{Type: rbac.ContextSystem})
	if _, err = f.service.GetCohort(ctx, viewer, created.ID); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("viewer GetCohort(hidden) = %v, want ErrForbidden", err)
	}
}

func TestCohortSyncAndOverlappingCohorts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	parentCat := uuid.New()
	childCat := uuid.New()
	otherCat := uuid.New()
	f.categories.existing[parentCat] = true
	f.categories.existing[childCat] = true
	f.categories.existing[otherCat] = true

	courseID := uuid.New()
	f.courses.chains[courseID] = []uuid.UUID{childCat, parentCat}

	userA, userB := uuid.New(), uuid.New()
	f.directory.users[userA] = UserInfo{ID: userA, Username: "alice", FullName: "Alice", IsActive: true}
	f.directory.users[userB] = UserInfo{ID: userB, Username: "bob", FullName: "Bob", IsActive: true}

	c1, err := f.service.CreateCohort(ctx, f.adminID, NewCohort{
		Name: "Parent Cat Cohort", Scope: ScopeCategory, CategoryID: &parentCat, Visible: true,
	})
	if err != nil {
		t.Fatalf("create c1: %v", err)
	}
	c2, err := f.service.CreateCohort(ctx, f.adminID, NewCohort{
		Name: "System Cohort", Scope: ScopeSystem, Visible: true,
	})
	if err != nil {
		t.Fatalf("create c2: %v", err)
	}
	cOther, err := f.service.CreateCohort(ctx, f.adminID, NewCohort{
		Name: "Other Cat Cohort", Scope: ScopeCategory, CategoryID: &otherCat, Visible: true,
	})
	if err != nil {
		t.Fatalf("create cOther: %v", err)
	}

	// Category cohort outside course's category chain is rejected.
	if _, err = f.service.CreateCourseCohortSync(ctx, f.adminID, courseID, cOther.ID, RoleStudent); !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("out-of-scope cohort sync = %v, want ErrValidation", err)
	}

	// Add userA to c1 before syncing.
	addRes, err := f.service.AddMembers(ctx, f.adminID, c1.ID, []uuid.UUID{userA, userA})
	if err != nil || addRes.AddedCount != 1 || addRes.AlreadyMemberCount != 0 {
		t.Fatalf("AddMembers c1 = %+v, err=%v", addRes, err)
	}
	// Adding userA again is idempotent.
	addAgain, err := f.service.AddMembers(ctx, f.adminID, c1.ID, []uuid.UUID{userA})
	if err != nil || addAgain.AddedCount != 0 || addAgain.AlreadyMemberCount != 1 {
		t.Fatalf("AddMembers idempotent = %+v, err=%v", addAgain, err)
	}

	// Link c1 (student) -> triggers SyncEnrolUsers for userA.
	sync1, err := f.service.CreateCourseCohortSync(ctx, f.adminID, courseID, c1.ID, RoleStudent)
	if err != nil {
		t.Fatalf("CreateCourseCohortSync c1: %v", err)
	}
	if len(f.courses.enrols) != 1 || len(f.courses.enrols[0].userIDs) != 1 || f.courses.enrols[0].userIDs[0] != userA {
		t.Fatalf("enrols after sync1 = %+v", f.courses.enrols)
	}

	// Moving c1 to otherCat while synced to courseID is rejected with ErrConflict.
	if _, err = f.service.UpdateCohort(ctx, f.adminID, c1.ID, CohortChanges{
		SetCategoryID: true, CategoryID: &otherCat,
	}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("moving synced cohort out of category = %v, want ErrConflict", err)
	}

	// Add userB to c1 -> triggers SyncEnrolUsers for userB.
	if _, err = f.service.AddMembers(ctx, f.adminID, c1.ID, []uuid.UUID{userB}); err != nil {
		t.Fatalf("add userB: %v", err)
	}
	if len(f.courses.enrols) != 2 || f.courses.enrols[1].userIDs[0] != userB {
		t.Fatalf("enrols after add userB = %+v", f.courses.enrols)
	}

	// Link overlapping c2 (teacher) containing userA.
	if _, err = f.service.AddMembers(ctx, f.adminID, c2.ID, []uuid.UUID{userA}); err != nil {
		t.Fatalf("add userA to c2: %v", err)
	}
	sync2, err := f.service.CreateCourseCohortSync(ctx, f.adminID, courseID, c2.ID, RoleTeacher)
	if err != nil {
		t.Fatalf("CreateCourseCohortSync c2: %v", err)
	}

	// Removing userA and userB from c1: userA must be reassigned to sync2 (teacher), userB has no reassignment.
	remRes, err := f.service.RemoveMembers(ctx, f.adminID, c1.ID, []uuid.UUID{userA, userB})
	if err != nil || remRes.RemovedCount != 2 {
		t.Fatalf("RemoveMembers = %+v, err=%v", remRes, err)
	}
	if len(f.courses.unenrols) != 1 {
		t.Fatalf("unenrols = %+v", f.courses.unenrols)
	}
	uCall := f.courses.unenrols[0]
	if uCall.syncID != sync1.ID {
		t.Errorf("unenrol syncID = %s, want %s", uCall.syncID, sync1.ID)
	}
	if alt, ok := uCall.reassignments[userA]; !ok || alt.NewSyncID != sync2.ID || alt.RoleSlug != RoleTeacher {
		t.Errorf("reassignment for userA = %+v (ok=%v), want sync2 teacher", alt, ok)
	}
	if _, ok := uCall.reassignments[userB]; ok {
		t.Errorf("userB unexpectedly reassigned: %+v", uCall.reassignments[userB])
	}

	// Deleting c2 removes sync2 and calls SyncUnenrolUsers with userIDs=nil.
	if err = f.service.DeleteCohort(ctx, f.adminID, c2.ID); err != nil {
		t.Fatalf("DeleteCohort c2: %v", err)
	}
	if len(f.courses.unenrols) != 2 || f.courses.unenrols[1].syncID != sync2.ID || f.courses.unenrols[1].userIDs != nil {
		t.Errorf("unenrols after DeleteCohort = %+v", f.courses.unenrols)
	}
}
