package course

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestSyncEnrolAndUnenrolPreservesManual(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := newFixture(t)

	catID := f.store.addCategory(nil)
	courseID := f.store.addCourse(Course{CategoryID: catID, Code: "CS101", Title: "CS", Status: StatusDraft, Visibility: VisibilityPrivate})
	actorID := uuid.New()
	manualUser, activeUser, suspendedUser, overlapUser := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	f.service.directory = fakeDirectory{users: map[uuid.UUID]Participant{
		manualUser:    {ID: manualUser, Username: "manual", FullName: "Manual", IsActive: true},
		activeUser:    {ID: activeUser, Username: "active", FullName: "Active", IsActive: true},
		suspendedUser: {ID: suspendedUser, Username: "susp", FullName: "Suspended", IsActive: false},
		overlapUser:   {ID: overlapUser, Username: "over", FullName: "Overlap", IsActive: true},
	}}

	// Pre-existing manual enrolment must never be overwritten or removed by sync.
	manualEnrol, err := f.service.CreateEnrollment(ctx, actorID, courseID, manualUser, RoleStudent)
	if err != nil {
		t.Fatalf("CreateEnrollment manual: %v", err)
	}

	sync1 := uuid.New()
	sync2 := uuid.New()
	if err = f.service.SyncEnrolUsers(ctx, courseID, sync1, RoleStudent, actorID,
		[]uuid.UUID{manualUser, activeUser, suspendedUser, overlapUser, activeUser}); err != nil {
		t.Fatalf("SyncEnrolUsers: %v", err)
	}

	// Manual user remains manual.
	gotManual, err := f.store.GetEnrollmentByUser(ctx, courseID, manualUser)
	if err != nil || gotManual.ID != manualEnrol.ID || gotManual.EnrolMethod != MethodManual || gotManual.CohortSyncID != nil {
		t.Fatalf("manual enrolment altered: %+v, err=%v", gotManual, err)
	}
	// Suspended user was skipped.
	if _, err = f.store.GetEnrollmentByUser(ctx, courseID, suspendedUser); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("suspended user enrolled: err=%v", err)
	}
	// Active and overlap users enrolled with cohort_sync + role granted.
	for _, uid := range []uuid.UUID{activeUser, overlapUser} {
		e, getErr := f.store.GetEnrollmentByUser(ctx, courseID, uid)
		if getErr != nil || e.EnrolMethod != MethodCohortSync || e.CohortSyncID == nil || *e.CohortSyncID != sync1 {
			t.Fatalf("user %s enrolment = %+v, err=%v", uid, e, getErr)
		}
		if !f.store.roles[roleKey(uid, courseID, RoleStudent)] {
			t.Errorf("user %s missing student course role", uid)
		}
	}

	// Unenrol sync1 with reassignment for overlapUser -> sync2 (teacher).
	if err = f.service.SyncUnenrolUsers(ctx, courseID, sync1, actorID, nil, map[uuid.UUID]CohortSyncReassignment{
		overlapUser: {NewSyncID: sync2, RoleSlug: RoleTeacher},
	}); err != nil {
		t.Fatalf("SyncUnenrolUsers: %v", err)
	}

	// Manual user untouched.
	if _, err = f.store.GetEnrollmentByUser(ctx, courseID, manualUser); err != nil {
		t.Errorf("manual user removed by sync cleanup: %v", err)
	}
	// activeUser removed and role revoked.
	if _, err = f.store.GetEnrollmentByUser(ctx, courseID, activeUser); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("activeUser still enrolled: %v", err)
	}
	if f.store.roles[roleKey(activeUser, courseID, RoleStudent)] {
		t.Errorf("activeUser still holds course role")
	}
	// overlapUser reassigned to sync2 with teacher role.
	gotOver, err := f.store.GetEnrollmentByUser(ctx, courseID, overlapUser)
	if err != nil || gotOver.CohortSyncID == nil || *gotOver.CohortSyncID != sync2 || gotOver.RoleSlug != RoleTeacher {
		t.Fatalf("overlapUser after reassign = %+v, err=%v", gotOver, err)
	}
	if f.store.roles[roleKey(overlapUser, courseID, RoleStudent)] || !f.store.roles[roleKey(overlapUser, courseID, RoleTeacher)] {
		t.Errorf("overlapUser roles not updated on reassign: %+v", f.store.roles)
	}
}

func TestSearchEnrollmentCandidatesValidation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := newFixture(t)

	catID := f.store.addCategory(nil)
	courseID := f.store.addCourse(Course{CategoryID: catID, Code: "CS201", Title: "Algo", Status: StatusPublished, Visibility: VisibilityPublic})
	actorID := uuid.New()
	enrolledUser, candUser := uuid.New(), uuid.New()
	f.service.directory = fakeDirectory{users: map[uuid.UUID]Participant{
		enrolledUser: {ID: enrolledUser, Username: "enrolled", FullName: "Enrolled", IsActive: true},
		candUser:     {ID: candUser, Username: "cand", FullName: "Candidate", IsActive: true},
	}}
	if _, err := f.service.CreateEnrollment(ctx, actorID, courseID, enrolledUser, RoleStudent); err != nil {
		t.Fatalf("enrol: %v", err)
	}

	if _, _, err := f.service.SearchEnrollmentCandidates(ctx, actorID, courseID, "a", 20, 0); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("1-char query = %v, want ErrValidation", err)
	}
	if _, _, err := f.service.SearchEnrollmentCandidates(ctx, actorID, courseID, "ca", 21, 0); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("limit 21 = %v, want ErrValidation", err)
	}
	cands, total, err := f.service.SearchEnrollmentCandidates(ctx, actorID, courseID, "ca", 20, 0)
	if err != nil || total != 1 || len(cands) != 1 || cands[0].ID != candUser {
		t.Fatalf("SearchEnrollmentCandidates = %+v (total=%d), err=%v", cands, total, err)
	}

	f.authorizer.denied[courseID] = true
	if _, _, err = f.service.SearchEnrollmentCandidates(ctx, actorID, courseID, "ca", 20, 0); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("denied actor = %v, want ErrForbidden", err)
	}
}
