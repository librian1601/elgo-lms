package api

// Integration tests for M6A-05: system and category cohorts, bulk member
// management, Cohort Sync Enrolment lifecycle (preserving manual/self-enrol),
// CSV bulk import cohort column, and course enrolment candidate search for
// teachers without global user:read.

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/cohort"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ratelimit"
)

func cohortPath(id uuid.UUID) string { return "/api/v1/cohorts/" + id.String() }

func courseCohortSyncsPath(courseID uuid.UUID) string {
	return "/api/v1/courses/" + courseID.String() + "/cohort-syncs"
}

func courseCandidatesPath(courseID uuid.UUID, q string) string {
	return "/api/v1/courses/" + courseID.String() + "/enrolments/candidates?q=" + url.QueryEscape(q)
}

func (it *integration) createCohortViaAPI(t *testing.T, token string, req generated.CreateCohortRequest) generated.Cohort {
	t.Helper()
	created := decode[generated.Cohort](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/cohorts", token: token, body: req,
	}))
	it.cleanupExec(t, created.Id, "DELETE FROM cohorts WHERE id = $1")
	return created
}

func (it *integration) listCourseEnrollments(t *testing.T, token string, courseID uuid.UUID) map[uuid.UUID]generated.Enrollment {
	t.Helper()
	list := decode[generated.EnrollmentList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/courses/" + courseID.String() + "/enrollments?limit=100",
		token:  token,
	}))
	byUser := make(map[uuid.UUID]generated.Enrollment, len(list.Items))
	for _, e := range list.Items {
		byUser[e.UserId] = e
	}
	return byUser
}

func TestIntegrationCohortCRUDAndMembers(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	student := it.member(t, "student")
	catCreator := it.member(t, "")
	courseTeacher := it.member(t, "")

	parentCat := it.category(t, admin.token, nil, 1)
	childCat := it.category(t, admin.token, &parentCat.Id, 1)
	siblingCat := it.category(t, admin.token, nil, 2)

	// Give catCreator course_creator (which has cohort:view) on parentCat only.
	it.assign(t, admin.token, catCreator.ID, "course_creator", generated.ContextTypeCategory, parentCat.Id)

	// Create a course in childCat and enrol courseTeacher ONLY in that course (no global/category role).
	crs := it.course(t, admin.token, newCourseRequest(childCat.Id))
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   "/api/v1/courses/" + crs.Id.String() + "/enrollments",
		token:  admin.token,
		body:   generated.CreateEnrollmentRequest{UserId: courseTeacher.ID, RoleSlug: refOf(generated.CourseRoleTeacher)},
	})

	prefix := uniqueName()[:10]
	sysCohort := it.createCohortViaAPI(t, admin.token, generated.CreateCohortRequest{
		Name:        "System " + prefix,
		IdNumber:    refOf(prefix + "-SYS"),
		Description: refOf(`<p>System <strong>cohort</strong><script>alert("xss")</script></p>`),
		Scope:       generated.CohortScopeSystem,
		Visible:     refOf(true),
	})
	if strings.Contains(sysCohort.Description, "<script") || !strings.Contains(sysCohort.Description, "<strong>cohort</strong>") {
		t.Fatalf("description not sanitized: %q", sysCohort.Description)
	}
	if sysCohort.Scope != generated.CohortScopeSystem || sysCohort.CategoryId != nil || sysCohort.MemberCount != 0 {
		t.Fatalf("sysCohort = %+v", sysCohort)
	}

	// Case-insensitive duplicate id_number conflicts with 409 id_number_taken.
	dupProb := problemOf(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: "/api/v1/cohorts", token: admin.token,
		body: generated.CreateCohortRequest{
			Name: "Dup", IdNumber: refOf(strings.ToLower(prefix + "-sys")), Scope: generated.CohortScopeSystem,
		},
	}))
	if dupProb.Code != cohort.CodeIDNumberTaken {
		t.Errorf("dup id_number code = %q, want %q", dupProb.Code, cohort.CodeIDNumberTaken)
	}

	parentCohort := it.createCohortViaAPI(t, admin.token, generated.CreateCohortRequest{
		Name:       "Parent " + prefix,
		IdNumber:   refOf(prefix + "-PAR"),
		Scope:      generated.CohortScopeCategory,
		CategoryId: &parentCat.Id,
		Visible:    refOf(true),
	})
	hiddenCohort := it.createCohortViaAPI(t, admin.token, generated.CreateCohortRequest{
		Name:       "Hidden " + prefix,
		Scope:      generated.CohortScopeCategory,
		CategoryId: &childCat.Id,
		Visible:    refOf(false),
	})
	siblingCohort := it.createCohortViaAPI(t, admin.token, generated.CreateCohortRequest{
		Name:       "Sibling " + prefix,
		Scope:      generated.CohortScopeCategory,
		CategoryId: &siblingCat.Id,
		Visible:    refOf(true),
	})

	// Student cannot list or create cohorts.
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: "/api/v1/cohorts", token: student.token})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: "/api/v1/cohorts", token: student.token,
		body: generated.CreateCohortRequest{Name: "No", Scope: generated.CohortScopeSystem},
	})

	// Admin listing with include_hidden=false hides hiddenCohort; include_hidden=true shows it.
	visList := decode[generated.CohortList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/cohorts?q=" + prefix + "&limit=20", token: admin.token,
	}))
	if visList.Total != 3 {
		t.Errorf("visible cohorts total = %d, want 3", visList.Total)
	}
	allList := decode[generated.CohortList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/cohorts?q=" + prefix + "&include_hidden=true&limit=20", token: admin.token,
	}))
	if allList.Total != 4 {
		t.Errorf("all cohorts total = %d, want 4", allList.Total)
	}

	// Category course_creator sees visible cohorts in parentCat subtree (not hidden, not sibling).
	catList := decode[generated.CohortList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/cohorts?q=" + prefix + "&include_hidden=true&limit=20", token: catCreator.token,
	}))
	if catList.Total != 1 || catList.Items[0].Id != parentCohort.Id {
		t.Errorf("catCreator cohorts = %+v, want only parentCohort", catList.Items)
	}

	// Course-only teacher without system/category cohort:view cannot list global /cohorts,
	// but CAN list eligible visible cohorts via ?course_id={courseId} (system + ancestor chain, no sibling/hidden).
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: "/api/v1/cohorts", token: courseTeacher.token})
	courseEligible := decode[generated.CohortList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/cohorts?course_id=" + crs.Id.String() + "&q=" + prefix + "&include_hidden=true",
		token:  courseTeacher.token,
	}))
	eligibleIDs := make([]uuid.UUID, len(courseEligible.Items))
	for i, c := range courseEligible.Items {
		eligibleIDs[i] = c.Id
	}
	if len(eligibleIDs) != 2 || !slices.Contains(eligibleIDs, sysCohort.Id) || !slices.Contains(eligibleIDs, parentCohort.Id) ||
		slices.Contains(eligibleIDs, hiddenCohort.Id) || slices.Contains(eligibleIDs, siblingCohort.Id) {
		t.Errorf("courseEligible IDs = %v, want [%s, %s]", eligibleIDs, sysCohort.Id, parentCohort.Id)
	}

	// Update cohort name and clear id_number via explicit null.
	updated := decode[generated.Cohort](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: cohortPath(parentCohort.Id), token: admin.token,
		body: map[string]any{"name": "Parent Updated " + prefix, "id_number": nil},
	}))
	if updated.Name != "Parent Updated "+prefix || updated.IdNumber != nil {
		t.Errorf("updated cohort = %+v", updated)
	}

	// Bulk member management + email_visibility in member listing.
	uEveryone := it.createAccount(t, "student")
	uHidden := it.createAccount(t, "student")
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: userPath(uEveryone.ID), token: admin.token,
		body: generated.UpdateUserRequest{EmailVisibility: refOf(generated.EmailVisibility(iam.EmailVisibleToEveryone))},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: userPath(uHidden.ID), token: admin.token,
		body: generated.UpdateUserRequest{EmailVisibility: refOf(generated.EmailVisibility(iam.EmailHidden))},
	})

	// Bulk add (with duplicate ID) is idempotent.
	addRes := decode[generated.AddCohortMembersResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: cohortPath(parentCohort.Id) + "/members", token: admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{uEveryone.ID, uHidden.ID, uEveryone.ID}},
	}))
	if addRes.AddedCount != 2 || addRes.AlreadyMemberCount != 0 {
		t.Fatalf("addRes = %+v", addRes)
	}
	addAgain := decode[generated.AddCohortMembersResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: cohortPath(parentCohort.Id) + "/members", token: admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{uEveryone.ID}},
	}))
	if addAgain.AddedCount != 0 || addAgain.AlreadyMemberCount != 1 {
		t.Fatalf("addAgain = %+v", addAgain)
	}

	// Unknown user ID is rejected with 400.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: cohortPath(parentCohort.Id) + "/members", token: admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{uuid.New()}},
	})

	// catCreator (without global user:read) listing members sees uEveryone's email but NOT uHidden's email.
	catMembers := decode[generated.CohortMemberList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: cohortPath(parentCohort.Id) + "/members?limit=20", token: catCreator.token,
	}))
	if catMembers.Total != 2 {
		t.Fatalf("catMembers.Total = %d, want 2", catMembers.Total)
	}
	for _, m := range catMembers.Items {
		if m.UserId == uEveryone.ID && (m.Email == nil || *m.Email != uEveryone.Email) {
			t.Errorf("uEveryone email = %v, want %q", m.Email, uEveryone.Email)
		}
		if m.UserId == uHidden.ID && m.Email != nil {
			t.Errorf("uHidden email leaked to catCreator: %q", *m.Email)
		}
	}

	// Admin (with global user:read) sees both emails.
	adminMembers := decode[generated.CohortMemberList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: cohortPath(parentCohort.Id) + "/members?q=" + url.QueryEscape(uHidden.Username), token: admin.token,
	}))
	if adminMembers.Total != 1 || adminMembers.Items[0].Email == nil || *adminMembers.Items[0].Email != uHidden.Email {
		t.Errorf("adminMembers = %+v", adminMembers)
	}

	// Cohort candidate search excludes current members.
	cohortCands := decode[generated.UserCandidateList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: cohortPath(parentCohort.Id) + "/candidates?q=" + url.QueryEscape(uEveryone.Username), token: admin.token,
	}))
	if cohortCands.Total != 0 {
		t.Errorf("existing member returned as cohort candidate: %+v", cohortCands.Items)
	}

	// Single member delete removes uHidden, second delete returns 404.
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: cohortPath(parentCohort.Id) + "/members/" + uHidden.ID.String(), token: admin.token,
	})
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodDelete, path: cohortPath(parentCohort.Id) + "/members/" + uHidden.ID.String(), token: admin.token,
	})

	// Bulk remove removes uEveryone.
	remRes := decode[generated.RemoveCohortMembersResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: cohortPath(parentCohort.Id) + "/members/remove", token: admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{uEveryone.ID}},
	}))
	if remRes.RemovedCount != 1 {
		t.Errorf("remRes = %+v", remRes)
	}
}

func TestIntegrationCohortSyncEnrolmentLifecycle(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	cat := it.category(t, admin.token, nil, 1)
	otherCat := it.category(t, admin.token, nil, 2)

	crsReq := newCourseRequest(cat.Id)
	crsReq.SelfEnrolEnabled = refOf(true)
	crs := it.course(t, admin.token, crsReq)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: "/api/v1/courses/" + crs.Id.String() + "/publish", token: admin.token,
	})

	// Users: manual student, self-enrol student, suspended user, and 3 active cohort students.
	uManual := it.member(t, "")
	uSelf := it.member(t, "")
	uSuspended := it.createAccount(t, "")
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: userPath(uSuspended.ID), token: admin.token,
		body: generated.UpdateUserRequest{Suspended: refOf(true)},
	})
	uA := it.member(t, "")
	uB := it.member(t, "")
	uC := it.member(t, "")

	// Enrol uManual manually, and uSelf via self-enrol.
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses/" + crs.Id.String() + "/enrollments", token: admin.token,
		body: generated.CreateEnrollmentRequest{UserId: uManual.ID, RoleSlug: refOf(generated.CourseRoleStudent)},
	})
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses/" + crs.Id.String() + "/enrol", token: uSelf.token,
	})

	// Cohorts: c1 (category), c2 (system, overlapping), cOther (wrong category).
	c1 := it.createCohortViaAPI(t, admin.token, generated.CreateCohortRequest{
		Name: "Sync C1 " + uniqueName()[:8], Scope: generated.CohortScopeCategory, CategoryId: &cat.Id,
	})
	c2 := it.createCohortViaAPI(t, admin.token, generated.CreateCohortRequest{
		Name: "Sync C2 " + uniqueName()[:8], Scope: generated.CohortScopeSystem,
	})
	cOther := it.createCohortViaAPI(t, admin.token, generated.CreateCohortRequest{
		Name: "Sync Other " + uniqueName()[:8], Scope: generated.CohortScopeCategory, CategoryId: &otherCat.Id,
	})

	// Wrong-category cohort cannot sync to crs.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: courseCohortSyncsPath(crs.Id), token: admin.token,
		body: generated.CreateCourseCohortSyncRequest{CohortId: cOther.Id},
	})

	// Populate c1 with uManual, uSelf, uSuspended, uA, uB.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: cohortPath(c1.Id) + "/members", token: admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{uManual.ID, uSelf.ID, uSuspended.ID, uA.ID, uB.ID}},
	})

	// Link c1 to crs (default student role).
	sync1 := decode[generated.CourseCohortSync](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseCohortSyncsPath(crs.Id), token: admin.token,
		body: generated.CreateCourseCohortSyncRequest{CohortId: c1.Id},
	}))
	if sync1.RoleSlug != generated.CourseRoleStudent || sync1.CohortId != c1.Id {
		t.Fatalf("sync1 = %+v", sync1)
	}

	// Duplicate link conflicts with 409 cohort_sync_exists.
	dupSync := problemOf(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: courseCohortSyncsPath(crs.Id), token: admin.token,
		body: generated.CreateCourseCohortSyncRequest{CohortId: c1.Id},
	}))
	if dupSync.Code != cohort.CodeCohortSyncExists {
		t.Errorf("dup sync code = %q, want %q", dupSync.Code, cohort.CodeCohortSyncExists)
	}

	// Verify enrolments after linking c1:
	// - uManual stays manual, uSelf stays self_enrol_key
	// - uSuspended is skipped
	// - uA and uB are enrolled via cohort_sync with sync1.Id
	enrols := it.listCourseEnrollments(t, admin.token, crs.Id)
	if enrols[uManual.ID].EnrolMethod != generated.EnrolMethodManual || enrols[uManual.ID].CohortSyncId != nil {
		t.Errorf("uManual altered: %+v", enrols[uManual.ID])
	}
	if enrols[uSelf.ID].EnrolMethod != generated.EnrolMethodSelfEnrolKey || enrols[uSelf.ID].CohortSyncId != nil {
		t.Errorf("uSelf altered: %+v", enrols[uSelf.ID])
	}
	if _, ok := enrols[uSuspended.ID]; ok {
		t.Errorf("suspended user should not be enrolled by cohort sync")
	}
	for _, uid := range []uuid.UUID{uA.ID, uB.ID} {
		e, ok := enrols[uid]
		if !ok || e.EnrolMethod != generated.EnrolMethodCohortSync || e.CohortSyncId == nil || *e.CohortSyncId != sync1.Id {
			t.Fatalf("user %s enrolment = %+v (ok=%v)", uid, e, ok)
		}
	}

	// Adding uC to c1 automatically enrols uC into crs.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: cohortPath(c1.Id) + "/members", token: admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{uC.ID}},
	})
	enrols = it.listCourseEnrollments(t, admin.token, crs.Id)
	if e, ok := enrols[uC.ID]; !ok || e.EnrolMethod != generated.EnrolMethodCohortSync || *e.CohortSyncId != sync1.Id {
		t.Fatalf("uC not auto-enrolled on add: %+v (ok=%v)", e, ok)
	}

	// Removing uA and uManual from c1: uA is unenrolled, uManual is UNTOUCHED!
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: cohortPath(c1.Id) + "/members/remove", token: admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{uA.ID, uManual.ID}},
	})
	enrols = it.listCourseEnrollments(t, admin.token, crs.Id)
	if _, ok := enrols[uA.ID]; ok {
		t.Errorf("uA still enrolled after removal from c1")
	}
	if e, ok := enrols[uManual.ID]; !ok || e.EnrolMethod != generated.EnrolMethodManual {
		t.Errorf("uManual lost manual enrolment: %+v (ok=%v)", e, ok)
	}

	// Overlapping cohort c2 (teacher role) contains uB.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: cohortPath(c2.Id) + "/members", token: admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{uB.ID}},
	})
	sync2 := decode[generated.CourseCohortSync](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseCohortSyncsPath(crs.Id), token: admin.token,
		body: generated.CreateCourseCohortSyncRequest{CohortId: c2.Id, RoleSlug: refOf(generated.CourseRoleTeacher)},
	}))

	// Unlinking sync1:
	// - uC (only in c1) is unenrolled
	// - uB (in both c1 & c2) stays enrolled, reassigned to sync2 with teacher role!
	// - uManual & uSelf stay untouched!
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: courseCohortSyncsPath(crs.Id) + "/" + sync1.Id.String(), token: admin.token,
	})
	enrols = it.listCourseEnrollments(t, admin.token, crs.Id)
	if _, ok := enrols[uC.ID]; ok {
		t.Errorf("uC still enrolled after sync1 unlinked")
	}
	if e, ok := enrols[uB.ID]; !ok || e.CohortSyncId == nil || *e.CohortSyncId != sync2.Id || e.RoleSlug != generated.CourseRoleTeacher {
		t.Errorf("uB after sync1 unlink = %+v (ok=%v), want sync2 teacher", e, ok)
	}
	if _, ok := enrols[uManual.ID]; !ok {
		t.Errorf("uManual removed on sync1 unlink")
	}
	if _, ok := enrols[uSelf.ID]; !ok {
		t.Errorf("uSelf removed on sync1 unlink")
	}

	// Verify uB now holds course teacher role via API (can list enrolments).
	it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/courses/" + crs.Id.String() + "/enrollments", token: uB.token,
	})

	// Soft-deleting cohort c2 removes sync2 and unenrols uB, leaving uManual & uSelf untouched.
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: cohortPath(c2.Id), token: admin.token,
	})
	enrols = it.listCourseEnrollments(t, admin.token, crs.Id)
	if _, ok := enrols[uB.ID]; ok {
		t.Errorf("uB still enrolled after c2 deleted")
	}
	if _, ok := enrols[uManual.ID]; !ok || enrols[uManual.ID].EnrolMethod != generated.EnrolMethodManual {
		t.Errorf("uManual affected by cohort delete")
	}
	if _, ok := enrols[uSelf.ID]; !ok || enrols[uSelf.ID].EnrolMethod != generated.EnrolMethodSelfEnrolKey {
		t.Errorf("uSelf affected by cohort delete")
	}
	syncList := decode[generated.CourseCohortSyncList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: courseCohortSyncsPath(crs.Id), token: admin.token,
	}))
	if len(syncList.Items) != 0 {
		t.Errorf("syncs remaining after delete = %+v", syncList.Items)
	}
}

func TestIntegrationCSVImportWithCohorts(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	cat := it.category(t, admin.token, nil, 1)
	crs := it.course(t, admin.token, newCourseRequest(cat.Id))

	prefix := uniqueName()[:10]
	idNum := prefix + "-IPA"
	coh := it.createCohortViaAPI(t, admin.token, generated.CreateCohortRequest{
		Name:     "CSV Cohort " + prefix,
		IdNumber: refOf(idNum),
		Scope:    generated.CohortScopeSystem,
	})
	syncLink := decode[generated.CourseCohortSync](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseCohortSyncsPath(crs.Id), token: admin.token,
		body: generated.CreateCourseCohortSyncRequest{CohortId: coh.Id, RoleSlug: refOf(generated.CourseRoleStudent)},
	}))

	uOK := prefix + "_ok"
	uBad := prefix + "_bad"
	csvContent := []byte(strings.Join([]string{
		"username,firstname,lastname,email,password,role,cohort",
		fmt.Sprintf("%s,Ani,CSV,%s@example.test,Password123!,student,%s", uOK, uOK, strings.ToLower(idNum)),
		fmt.Sprintf("%s,Bad,Cohort,%s@example.test,Password123!,student,no-such-cohort-%s", uBad, uBad, prefix),
	}, "\n"))

	// Dry-run preview flags unknown cohort and makes zero DB writes.
	preview := decode[generated.UserImportPreviewResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportPreviewPath, admin.token, "cohorts.csv", csvContent))
	if preview.ValidRows != 1 || preview.ErrorRows != 1 ||
		preview.Rows[1].ErrorCode == nil || *preview.Rows[1].ErrorCode != iam.ImportErrUnknownCohort {
		t.Fatalf("preview = %+v", preview)
	}
	if got := it.countUsersByPrefix(t, prefix); got != 0 {
		t.Fatalf("preview wrote %d users", got)
	}

	// Actor with user:manage + role:assign ONLY (no cohort:manage) gets forbidden_cohort.
	noCohortRole := it.createCustomRoleWithCaps(t, iam.CapUserManage, iam.CapRoleAssign)
	noCohortToken := it.login(t, it.createAccount(t, noCohortRole).Username).access
	forbPreview := decode[generated.UserImportPreviewResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportPreviewPath, noCohortToken, "cohorts.csv", csvContent))
	if forbPreview.ValidRows != 0 || forbPreview.ErrorRows != 2 ||
		forbPreview.Rows[0].ErrorCode == nil || *forbPreview.Rows[0].ErrorCode != iam.ImportErrForbiddenCohort {
		t.Fatalf("forbPreview = %+v", forbPreview)
	}

	// Execute as system_admin: uOK is created, added to coh, AND auto-enrolled in crs!
	execRes := decode[generated.UserImportExecuteResponse](t,
		it.uploadCSV(t, http.StatusOK, userImportExecutePath, admin.token, "cohorts.csv", csvContent))
	if execRes.CreatedRows != 1 || execRes.FailedRows != 1 || execRes.Rows[0].UserId == nil {
		t.Fatalf("execRes = %+v", execRes)
	}
	createdID := *execRes.Rows[0].UserId
	it.removeUsersBulkAfterTest(t, []uuid.UUID{createdID})

	members := decode[generated.CohortMemberList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: cohortPath(coh.Id) + "/members", token: admin.token,
	}))
	if members.Total != 1 || members.Items[0].UserId != createdID {
		t.Errorf("cohort members after CSV import = %+v", members)
	}
	enrols := it.listCourseEnrollments(t, admin.token, crs.Id)
	if e, ok := enrols[createdID]; !ok || e.EnrolMethod != generated.EnrolMethodCohortSync ||
		e.CohortSyncId == nil || *e.CohortSyncId != syncLink.Id {
		t.Errorf("course enrolment after CSV import = %+v (ok=%v)", e, ok)
	}
}

func TestIntegrationCourseEnrollmentCandidateSearch(t *testing.T) {
	t.Parallel()

	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	cat := it.category(t, admin.token, nil, 1)
	crs := it.course(t, admin.token, newCourseRequest(cat.Id))

	// Course-only teacher (NO global user:read!).
	teacher := it.member(t, "")
	student := it.member(t, "")
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses/" + crs.Id.String() + "/enrollments", token: admin.token,
		body: generated.CreateEnrollmentRequest{UserId: teacher.ID, RoleSlug: refOf(generated.CourseRoleTeacher)},
	})
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses/" + crs.Id.String() + "/enrollments", token: admin.token,
		body: generated.CreateEnrollmentRequest{UserId: student.ID, RoleSlug: refOf(generated.CourseRoleStudent)},
	})

	// Confirm this teacher truly lacks global user:read (403 on GET /api/v1/users).
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: "/api/v1/users", token: teacher.token})
	// Confirm student is rejected from candidate search (403).
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: courseCandidatesPath(crs.Id, "ab"), token: student.token})

	// Create 4 candidate accounts with a shared unique search prefix:
	// - everyone (email visible & searchable)
	// - course_participants (default: email withheld & not email-searchable for non-admin teacher)
	// - hidden (email withheld & not email-searchable for non-admin teacher)
	// - suspended (excluded completely)
	// Plus one already-enrolled student matching the prefix (excluded completely).
	prefix := "cand" + uniqueName()[:8]
	makeNamedUser := func(suffix, emailLocal, vis string, suspended bool) generated.UserDetail {
		t.Helper()
		pw := "CandidatePass123!"
		visEnum := generated.EmailVisibility(vis)
		created := decode[generated.CreateUserResponse](t, it.expect(t, http.StatusCreated, call{
			method: http.MethodPost, path: "/api/v1/users", token: admin.token,
			body: generated.CreateUserRequest{
				Username:        prefix + "_" + suffix,
				Email:           emailLocal + "@example.test",
				FirstName:       prefix,
				LastName:        suffix,
				Password:        &pw,
				EmailVisibility: &visEnum,
			},
		}))
		it.removeUsersBulkAfterTest(t, []uuid.UUID{created.Id})
		if suspended {
			it.expect(t, http.StatusOK, call{
				method: http.MethodPatch, path: userPath(created.Id), token: admin.token,
				body: generated.UpdateUserRequest{Suspended: refOf(true)},
			})
		}
		return generated.UserDetail{
			Id: created.Id, Email: created.Email, Username: created.Username, FullName: created.FullName,
		}
	}

	uEveryone := makeNamedUser("pub", "pubonly_"+prefix, iam.EmailVisibleToEveryone, false)
	uCoursePart := makeNamedUser("cp", "cponly_"+prefix, iam.EmailVisibleToCourseParticipants, false)
	uHidden := makeNamedUser("hid", "hidonly_"+prefix, iam.EmailHidden, false)
	_ = makeNamedUser("susp", "susponly_"+prefix, iam.EmailVisibleToEveryone, true)
	uEnrolled := makeNamedUser("enr", "enronly_"+prefix, iam.EmailVisibleToEveryone, false)
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses/" + crs.Id.String() + "/enrollments", token: admin.token,
		body: generated.CreateEnrollmentRequest{UserId: uEnrolled.Id, RoleSlug: refOf(generated.CourseRoleStudent)},
	})

	// Validation: q < 2 chars or limit > 20 -> 400.
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: courseCandidatesPath(crs.Id, "a"), token: teacher.token})
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: courseCandidatesPath(crs.Id, ""), token: teacher.token})
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodGet, path: courseCandidatesPath(crs.Id, prefix) + "&limit=21", token: teacher.token,
	})

	// Teacher searches by prefix -> gets exactly the 3 active, non-enrolled candidates.
	res := decode[generated.UserCandidateList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: courseCandidatesPath(crs.Id, prefix) + "&limit=20", token: teacher.token,
	}))
	if res.Total != 3 || len(res.Items) != 3 {
		t.Fatalf("teacher candidates = %+v (total=%d), want 3", res.Items, res.Total)
	}
	byID := make(map[uuid.UUID]generated.UserCandidate, len(res.Items))
	for _, c := range res.Items {
		byID[c.Id] = c
	}
	if byID[uEveryone.Id].Email == nil || *byID[uEveryone.Id].Email != uEveryone.Email {
		t.Errorf("uEveryone email = %v, want %q", byID[uEveryone.Id].Email, uEveryone.Email)
	}
	if byID[uCoursePart.Id].Email != nil {
		t.Errorf("uCoursePart email leaked to non-admin teacher: %q", *byID[uCoursePart.Id].Email)
	}
	if byID[uHidden.Id].Email != nil {
		t.Errorf("uHidden email leaked to non-admin teacher: %q", *byID[uHidden.Id].Email)
	}

	// Teacher can search by public email, but CANNOT probe course_participants or hidden emails!
	pubSearch := decode[generated.UserCandidateList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: courseCandidatesPath(crs.Id, "pubonly_"+prefix), token: teacher.token,
	}))
	if pubSearch.Total != 1 || pubSearch.Items[0].Id != uEveryone.Id {
		t.Errorf("teacher public email search = %+v", pubSearch)
	}
	for _, secretQuery := range []string{"cponly_" + prefix, "hidonly_" + prefix} {
		probe := decode[generated.UserCandidateList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: courseCandidatesPath(crs.Id, secretQuery), token: teacher.token,
		}))
		if probe.Total != 0 {
			t.Errorf("teacher probed private email %q -> got %+v", secretQuery, probe.Items)
		}
	}

	// Admin (with global user:read) CAN see and search hidden emails.
	adminProbe := decode[generated.UserCandidateList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: courseCandidatesPath(crs.Id, "hidonly_"+prefix), token: admin.token,
	}))
	if adminProbe.Total != 1 || adminProbe.Items[0].Email == nil || *adminProbe.Items[0].Email != uHidden.Email {
		t.Errorf("admin hidden email search = %+v", adminProbe)
	}

	// Pagination works cleanly (limit=2, offset=2 -> remaining 1 item).
	page2 := decode[generated.UserCandidateList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: courseCandidatesPath(crs.Id, prefix) + "&limit=2&offset=2", token: teacher.token,
	}))
	if page2.Total != 3 || len(page2.Items) != 1 || page2.Limit != 2 || page2.Offset != 2 {
		t.Errorf("page2 = %+v", page2)
	}

	// Rate limit enforces 429 after CandidateSearch limit (30/min in integration harness).
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		key := ratelimit.KeyPrefix + "candidates:" + enrolKey(teacher.ID, crs.Id)
		if err := it.redis.Del(ctx, key).Err(); err != nil {
			t.Errorf("cleanup candidate rate limit key: %v", err)
		}
	})
	// We already made 8 teacher calls above (3 bad-request + 5 ok); exhaust up to 31 total.
	hitLimit := false
	for range 30 {
		r, sendErr := it.send(t.Context(), call{method: http.MethodGet, path: courseCandidatesPath(crs.Id, prefix), token: teacher.token})
		if sendErr != nil {
			t.Fatalf("send candidate search: %v", sendErr)
		}
		if r.status == http.StatusTooManyRequests {
			hitLimit = true
			if prob := problemOf(t, r); prob.Code != "rate_limited" {
				t.Errorf("429 code = %q, want rate_limited", prob.Code)
			}
			if r.header.Get("Retry-After") == "" {
				t.Errorf("429 missing Retry-After header")
			}
			break
		}
		if r.status != http.StatusOK {
			t.Fatalf("unexpected candidate search status = %d %s", r.status, r.body)
		}
	}
	if !hitLimit {
		t.Errorf("expected candidate search to hit 429 rate limit")
	}

	// Confirm the teacher can now enrol a candidate found via candidate search.
	enrolRes := decode[generated.Enrollment](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses/" + crs.Id.String() + "/enrollments", token: teacher.token,
		body: generated.CreateEnrollmentRequest{UserId: uEveryone.Id, RoleSlug: refOf(generated.CourseRoleStudent)},
	}))
	if enrolRes.UserId != uEveryone.Id || enrolRes.EnrolMethod != generated.EnrolMethodManual || enrolRes.CourseId != crs.Id {
		t.Errorf("teacher manual enrolment = %+v", enrolRes)
	}
	// Ensure course.MethodCohortSync constant is referenced cleanly.
	if course.MethodCohortSync != string(generated.EnrolMethodCohortSync) {
		t.Errorf("MethodCohortSync mismatch")
	}
}
