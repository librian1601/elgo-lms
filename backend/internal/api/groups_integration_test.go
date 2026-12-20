package api

// Integration tests of course groups (P3-04) and of group_mode across the
// participants list, forums, the gradebook, attendance and assignments, on the
// harness of iam_integration_test.go. Groups go with their course, which the
// cleanups of newClassroom remove.

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
)

func groupsPath(courseID uuid.UUID, rest ...string) string {
	return coursePath(courseID, append([]string{"groups"}, rest...)...)
}

func (it *integration) setGroupMode(t *testing.T, token string, courseID uuid.UUID, mode generated.CourseGroupMode) {
	t.Helper()
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(courseID), token: token,
		body: generated.UpdateCourseRequest{GroupMode: &mode},
	})
}

func (it *integration) newGroup(t *testing.T, token string, courseID uuid.UUID, name string, members ...uuid.UUID) generated.CourseGroup {
	t.Helper()
	group := decode[generated.CourseGroup](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: groupsPath(courseID), token: token,
		body: generated.CreateCourseGroupRequest{Name: name},
	}))
	if len(members) > 0 {
		group = decode[generated.CourseGroup](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPost, path: groupsPath(courseID, group.Id.String(), "members"), token: token,
			body: generated.AddCourseGroupMembersRequest{UserIds: members},
		}))
	}
	return group
}

func (it *integration) listGroups(t *testing.T, token string, courseID uuid.UUID) generated.CourseGroupList {
	t.Helper()
	return decode[generated.CourseGroupList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: groupsPath(courseID), token: token}))
}

func (it *integration) groupMembers(t *testing.T, token string, courseID, groupID uuid.UUID) []generated.CourseGroupMember {
	t.Helper()
	return decode[generated.CourseGroupMemberList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: groupsPath(courseID, groupID.String(), "members"), token: token,
	})).Items
}

func (it *integration) membershipRows(t *testing.T, userID uuid.UUID) int {
	t.Helper()
	var count int
	if err := it.pool.QueryRow(t.Context(),
		"SELECT COUNT(*) FROM course_group_members WHERE user_id = $1", userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func memberIDs(members []generated.CourseGroupMember) []uuid.UUID {
	ids := make([]uuid.UUID, len(members))
	for i, m := range members {
		ids[i] = m.UserId
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return ids
}

func sortedIDs(ids ...uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out
}

func TestIntegrationCourseGroupsLifecycle(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	mate, other := it.enrolStudent(t, c), it.enrolStudent(t, c)
	it.setGroupMode(t, c.admin.token, c.course.Id, generated.CourseGroupModeSeparate)

	// Create: sanitized description, codes unique regardless of case.
	code := "kel-A"
	a := decode[generated.CourseGroup](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: groupsPath(c.course.Id), token: c.teacher.token,
		body: generated.CreateCourseGroupRequest{
			Name: " Kelompok A ", IdNumber: &code, Description: refOf(`<p onclick="x()">Tugas</p><script>alert(1)</script>`),
		},
	}))
	if a.Name != "Kelompok A" || a.IdNumber == nil || *a.IdNumber != "kel-A" || a.MemberCount != 0 ||
		strings.Contains(a.Description, "script") || strings.Contains(a.Description, "onclick") {
		t.Fatalf("created group = %+v", a)
	}
	dupName := problemOf(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: groupsPath(c.course.Id), token: c.teacher.token,
		body: generated.CreateCourseGroupRequest{Name: "KELOMPOK a"},
	}))
	if dupName.Code != course.CodeGroupNameTaken {
		t.Errorf("duplicate name code = %q", dupName.Code)
	}
	dupCode := problemOf(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: groupsPath(c.course.Id), token: c.teacher.token,
		body: generated.CreateCourseGroupRequest{Name: "Lain", IdNumber: refOf("KEL-a")},
	}))
	if dupCode.Code != course.CodeGroupIDNumberTaken {
		t.Errorf("duplicate code = %q", dupCode.Code)
	}
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: groupsPath(c.course.Id), token: c.student.token,
		body: generated.CreateCourseGroupRequest{Name: "Mine"},
	})

	// Members must be active participants of this course; adding is idempotent.
	addA := call{method: http.MethodPost, path: groupsPath(c.course.Id, a.Id.String(), "members"), token: c.teacher.token}
	addA.body = generated.AddCourseGroupMembersRequest{UserIds: []uuid.UUID{c.student.ID, c.outsider.ID}}
	it.expect(t, http.StatusBadRequest, addA)
	if it.membershipRows(t, c.student.ID) != 0 {
		t.Fatal("a refused request added members")
	}
	addA.body = generated.AddCourseGroupMembersRequest{UserIds: []uuid.UUID{c.student.ID, mate.ID}}
	for range 2 {
		if a = decode[generated.CourseGroup](t, it.expect(t, http.StatusOK, addA)); a.MemberCount != 2 {
			t.Fatalf("member count = %d, want 2", a.MemberCount)
		}
	}
	b := it.newGroup(t, c.teacher.token, c.course.Id, "Kelompok B", other.ID)

	// Managers see every group with its count.
	all := it.listGroups(t, c.teacher.token, c.course.Id)
	if !all.CanManage || all.GroupMode != generated.CourseGroupModeSeparate || len(all.Items) != 2 ||
		all.Items[0].Id != a.Id || all.Items[0].MemberCount != 2 || all.Items[1].MemberCount != 1 {
		t.Fatalf("manager listing = %+v", all)
	}

	// Separate mode: participants see their own groups only.
	mine := it.listGroups(t, c.student.token, c.course.Id)
	if mine.CanManage || len(mine.Items) != 1 || mine.Items[0].Id != a.Id || !mine.Items[0].IsMember {
		t.Fatalf("student listing = %+v", mine)
	}
	if got := memberIDs(it.groupMembers(t, c.student.token, c.course.Id, a.Id)); !slices.Equal(got, sortedIDs(c.student.ID, mate.ID)) {
		t.Errorf("own members = %v", got)
	}
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: groupsPath(c.course.Id, b.Id.String(), "members"), token: c.student.token,
	})
	// Outsiders hold course:read system wide but no enrolment.
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: groupsPath(c.course.Id), token: c.outsider.token})

	// Visible mode: every group can be read.
	it.setGroupMode(t, c.admin.token, c.course.Id, generated.CourseGroupModeVisible)
	if visible := it.listGroups(t, c.student.token, c.course.Id); len(visible.Items) != 2 || visible.Items[1].IsMember {
		t.Errorf("visible listing = %+v", visible)
	}
	it.groupMembers(t, c.student.token, c.course.Id, b.Id)

	// email_visibility applies to group members as to every user list.
	if _, err := it.pool.Exec(t.Context(), "UPDATE users SET email_visibility = 'hidden' WHERE id = $1", mate.ID); err != nil {
		t.Fatal(err)
	}
	for _, m := range it.groupMembers(t, c.student.token, c.course.Id, a.Id) {
		if m.UserId == mate.ID && (m.User == nil || m.User.Email != nil) {
			t.Errorf("classmate sees a hidden email: %+v", m.User)
		}
		if m.RoleSlug == nil || *m.RoleSlug != generated.CourseRoleStudent {
			t.Errorf("member role = %v", m.RoleSlug)
		}
	}
	for _, m := range it.groupMembers(t, c.admin.token, c.course.Id, a.Id) {
		if m.UserId == mate.ID && (m.User == nil || m.User.Email == nil) {
			t.Errorf("an administrator misses an email: %+v", m.User)
		}
	}

	// The participant list filters by group, refusing groups of other courses.
	filtered := decode[generated.EnrollmentList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(c.course.Id, "enrollments") + "?group_id=" + a.Id.String(), token: c.teacher.token,
	}))
	if filtered.Total != 2 {
		t.Errorf("participants of A = %d, want 2", filtered.Total)
	}
	foreign := newClassroom(t, it)
	foreignGroup := it.newGroup(t, foreign.teacher.token, foreign.course.Id, "Asing")
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodGet, path: coursePath(c.course.Id, "enrollments") + "?group_id=" + foreignGroup.Id.String(), token: c.teacher.token,
	})
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodPatch, path: groupsPath(c.course.Id, foreignGroup.Id.String()), token: c.teacher.token,
		body: generated.UpdateCourseGroupRequest{Name: refOf("Curian")},
	})

	// Update: rename and clear the code.
	var cleared generated.UpdateCourseGroupRequest
	cleared.Name = refOf("Kelompok Alpha")
	cleared.IdNumber.SetNull()
	renamed := decode[generated.CourseGroup](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: groupsPath(c.course.Id, a.Id.String()), token: c.teacher.token, body: cleared,
	}))
	if renamed.Name != "Kelompok Alpha" || renamed.IdNumber != nil || renamed.MemberCount != 2 {
		t.Errorf("renamed = %+v", renamed)
	}

	// Unenrolling a participant takes them out of every group.
	enrolments := it.listCourseEnrollments(t, c.admin.token, c.course.Id)
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: coursePath(c.course.Id, "enrollments", enrolments[mate.ID].Id.String()), token: c.teacher.token,
	})
	if it.membershipRows(t, mate.ID) != 0 {
		t.Error("an unenrolled participant is still a group member")
	}

	// Members leave one by one; deleting a group empties it.
	removeOther := call{method: http.MethodDelete, path: groupsPath(c.course.Id, b.Id.String(), "members", other.ID.String()), token: c.teacher.token}
	it.expect(t, http.StatusNoContent, removeOther)
	it.expect(t, http.StatusNotFound, removeOther)
	it.newGroup(t, c.teacher.token, c.course.Id, "Kelompok C", other.ID)
	deleteB := call{method: http.MethodDelete, path: groupsPath(c.course.Id, b.Id.String()), token: c.teacher.token}
	it.expect(t, http.StatusForbidden, call{method: deleteB.method, path: deleteB.path, token: c.student.token})
	it.expect(t, http.StatusNoContent, deleteB)
	it.expect(t, http.StatusNotFound, deleteB)
	// The name of a deleted group is free again.
	it.newGroup(t, c.teacher.token, c.course.Id, "Kelompok B")
	if left := it.listGroups(t, c.teacher.token, c.course.Id); len(left.Items) != 3 {
		t.Errorf("groups after delete = %d, want 3", len(left.Items))
	}
}

func TestIntegrationCourseGroupsAutoAssign(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	students := []uuid.UUID{c.student.ID}
	for range 5 {
		students = append(students, it.enrolStudent(t, c).ID)
	}

	request := generated.AutoAssignCourseGroupsRequest{NamePrefix: "Kelompok ", GroupCount: 3, DryRun: refOf(true)}
	auto := call{method: http.MethodPost, path: groupsPath(c.course.Id, "auto-assign"), token: c.teacher.token, body: request}
	plan := decode[generated.AutoAssignCourseGroupsResult](t, it.expect(t, http.StatusOK, auto))
	if !plan.DryRun || plan.AssignedCount != 6 || len(plan.Groups) != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	for _, g := range plan.Groups {
		if g.Id != nil || len(g.Members) != 2 {
			t.Errorf("planned group = %+v", g)
		}
	}
	if groups := it.listGroups(t, c.teacher.token, c.course.Id); len(groups.Items) != 0 {
		t.Fatal("a dry run created groups")
	}

	request.DryRun = nil
	auto.body = request
	result := decode[generated.AutoAssignCourseGroupsResult](t, it.expect(t, http.StatusOK, auto))
	if result.DryRun || result.AssignedCount != 6 {
		t.Fatalf("result = %+v", result)
	}
	var placed []uuid.UUID
	for i, g := range result.Groups {
		if g.Id == nil || g.Name != "Kelompok "+string(rune('1'+i)) {
			t.Fatalf("group %d = %+v", i, g)
		}
		got := memberIDs(it.groupMembers(t, c.teacher.token, c.course.Id, *g.Id))
		want := make([]uuid.UUID, len(plan.Groups[i].Members))
		for j, m := range plan.Groups[i].Members {
			want[j] = m.Id
		}
		if !slices.Equal(got, sortedIDs(want...)) {
			t.Errorf("group %d members %v differ from the dry run %v", i, got, want)
		}
		placed = append(placed, got...)
	}
	if !slices.Equal(sortedIDs(placed...), sortedIDs(students...)) {
		t.Error("not every student was placed exactly once")
	}

	// The names are taken now.
	taken := problemOf(t, it.expect(t, http.StatusConflict, auto))
	if taken.Code != course.CodeGroupNameTaken {
		t.Errorf("rerun code = %q", taken.Code)
	}
	// only_ungrouped (the default) places the newcomer alone.
	newcomer := it.enrolStudent(t, c)
	request.NamePrefix = "Tim "
	request.GroupCount = 2
	auto.body = request
	again := decode[generated.AutoAssignCourseGroupsResult](t, it.expect(t, http.StatusOK, auto))
	if again.AssignedCount != 1 || len(again.Groups[0].Members) != 1 || again.Groups[0].Members[0].Id != newcomer.ID ||
		len(again.Groups[1].Members) != 0 {
		t.Errorf("only_ungrouped result = %+v", again)
	}

	for _, bad := range []generated.AutoAssignCourseGroupsRequest{
		{NamePrefix: "X", GroupCount: 1}, {NamePrefix: "X", GroupCount: 51}, {NamePrefix: "  ", GroupCount: 2},
	} {
		it.expect(t, http.StatusBadRequest, call{method: http.MethodPost, path: auto.path, token: c.teacher.token, body: bad})
	}
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: auto.path, token: c.student.token,
		body: generated.AutoAssignCourseGroupsRequest{NamePrefix: "S ", GroupCount: 2}})
}

func TestIntegrationCohortSyncUnenrolLeavesGroups(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	synced := it.member(t, "")
	cohortRow := it.createCohortViaAPI(t, c.admin.token, generated.CreateCohortRequest{
		Name: "Group Sync " + uniqueName()[:8], Scope: generated.CohortScopeSystem,
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: cohortPath(cohortRow.Id) + "/members", token: c.admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{synced.ID}},
	})
	sync := decode[generated.CourseCohortSync](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: courseCohortSyncsPath(c.course.Id), token: c.admin.token,
		body: generated.CreateCourseCohortSyncRequest{CohortId: cohortRow.Id},
	}))
	it.newGroup(t, c.teacher.token, c.course.Id, "Sinkron", synced.ID, c.student.ID)
	if it.membershipRows(t, synced.ID) != 1 {
		t.Fatal("synced participant not in the group")
	}

	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: courseCohortSyncsPath(c.course.Id) + "/" + sync.Id.String(), token: c.admin.token,
	})
	if _, still := it.listCourseEnrollments(t, c.admin.token, c.course.Id)[synced.ID]; still {
		t.Fatal("synced participant still enrolled")
	}
	if it.membershipRows(t, synced.ID) != 0 {
		t.Error("cohort sync unenrolment left a group membership behind")
	}
	if it.membershipRows(t, c.student.ID) != 1 {
		t.Error("a manual participant lost their group")
	}
}

func TestIntegrationForumGroupIsolation(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	fc := newForumClassroom(t, it)
	c := fc.classroom
	mateA, studentB, loner := fc.classmate, it.enrolStudent(t, c), it.enrolStudent(t, c)
	a := it.newGroup(t, c.teacher.token, c.course.Id, "A", c.student.ID, mateA.ID)
	b := it.newGroup(t, c.teacher.token, c.course.Id, "B", studentB.ID)
	it.setGroupMode(t, c.admin.token, c.course.Id, generated.CourseGroupModeSeparate)
	f := it.newForum(t, fc, generated.CreateForumRequest{Title: "Diskusi"})
	threads := forumPath(f.Activity.Id, "threads")

	post := func(status int, token string, title string, group *uuid.UUID) generated.ForumThread {
		t.Helper()
		result := it.expect(t, status, call{method: http.MethodPost, path: threads, token: token,
			body: generated.CreateForumThreadRequest{Title: title, BodyHtml: "<p>" + title + "</p>", GroupId: group}})
		if status != http.StatusCreated {
			return generated.ForumThread{}
		}
		return decode[generated.ForumThread](t, result)
	}
	general := post(http.StatusCreated, c.teacher.token, "Pengumuman", nil)
	ofB := post(http.StatusCreated, c.teacher.token, "Khusus B", &b.Id)
	// A participant's only group is chosen for them.
	ofA := post(http.StatusCreated, c.student.token, "Diskusi A", nil)
	if general.GroupId != nil || ofB.GroupId == nil || *ofB.GroupId != b.Id || ofA.GroupId == nil || *ofA.GroupId != a.Id {
		t.Fatalf("groups of threads: general %v, B %v, A %v", general.GroupId, ofB.GroupId, ofA.GroupId)
	}
	post(http.StatusForbidden, studentB.token, "Menyusup", &a.Id)
	noGroup := problemOf(t, it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: threads, token: loner.token,
		body: generated.CreateForumThreadRequest{Title: "Sendiri", BodyHtml: "<p>x</p>"}}))
	if noGroup.Code != forum.CodeGroupMembershipRequired {
		t.Errorf("groupless participant code = %q", noGroup.Code)
	}
	foreign := newClassroom(t, it)
	foreignGroup := it.newGroup(t, foreign.teacher.token, foreign.course.Id, "Asing")
	post(http.StatusBadRequest, c.teacher.token, "Salah", &foreignGroup.Id)

	titles := func(token, query string, status int) []string {
		t.Helper()
		result := it.expect(t, status, call{method: http.MethodGet, path: threads + query, token: token})
		if status != http.StatusOK {
			return nil
		}
		list := decode[generated.ForumThreadList](t, result)
		names := make([]string, len(list.Items))
		for i, item := range list.Items {
			names[i] = item.Title
		}
		slices.Sort(names)
		if int(list.Total) != len(names) {
			t.Errorf("total %d for %d items", list.Total, len(names))
		}
		return names
	}
	if got := titles(c.student.token, "", http.StatusOK); !slices.Equal(got, []string{"Diskusi A", "Pengumuman"}) {
		t.Errorf("student A sees %q", got)
	}
	if got := titles(studentB.token, "", http.StatusOK); !slices.Equal(got, []string{"Khusus B", "Pengumuman"}) {
		t.Errorf("student B sees %q", got)
	}
	if got := titles(c.teacher.token, "", http.StatusOK); len(got) != 3 {
		t.Errorf("teacher sees %q", got)
	}
	if got := titles(c.teacher.token, "?group_id="+b.Id.String(), http.StatusOK); !slices.Equal(got, []string{"Khusus B"}) {
		t.Errorf("teacher filter B = %q", got)
	}
	if got := titles(c.student.token, "?group_id="+a.Id.String(), http.StatusOK); !slices.Equal(got, []string{"Diskusi A"}) {
		t.Errorf("student filter A = %q", got)
	}
	titles(c.student.token, "?group_id="+b.Id.String(), http.StatusForbidden)
	titles(c.teacher.token, "?group_id="+foreignGroup.Id.String(), http.StatusBadRequest)

	// Another group's discussion cannot be read nor answered.
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: threadPath(ofB.Id), token: c.student.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: threadPath(ofB.Id, "posts"), token: c.student.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: threadPath(ofB.Id, "posts"), token: c.student.token,
		body: generated.CreateForumPostRequest{BodyHtml: "<p>halo</p>"}})
	it.newPost(t, mateA.token, ofA.Id, nil)
	it.newPost(t, c.teacher.token, ofB.Id, nil)
	it.newPost(t, studentB.token, general.Id, nil)

	// Visible mode: other groups are read, not answered.
	it.setGroupMode(t, c.admin.token, c.course.Id, generated.CourseGroupModeVisible)
	if got := titles(c.student.token, "", http.StatusOK); len(got) != 3 {
		t.Errorf("visible mode: student A sees %q", got)
	}
	seen := decode[generated.ForumThread](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: threadPath(ofB.Id), token: c.student.token}))
	if seen.CanReply {
		t.Error("visible mode offers a reply to another group")
	}
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: threadPath(ofB.Id, "posts"), token: c.student.token,
		body: generated.CreateForumPostRequest{BodyHtml: "<p>halo</p>"}})
	it.newPost(t, c.student.token, general.Id, nil)

	// A participant of two groups chooses one.
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: groupsPath(c.course.Id, b.Id.String(), "members"),
		token: c.teacher.token, body: generated.AddCourseGroupMembersRequest{UserIds: []uuid.UUID{c.student.ID}}})
	post(http.StatusBadRequest, c.student.token, "Pilih", nil)
	post(http.StatusCreated, c.student.token, "Pilih B", &b.Id)

	// Groups off: group discussions are open to all again.
	it.setGroupMode(t, c.admin.token, c.course.Id, generated.CourseGroupModeNone)
	it.newPost(t, loner.token, ofB.Id, nil)
}

func TestIntegrationGroupFilters(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	inA, inB := c.student, it.enrolStudent(t, c)
	a := it.newGroup(t, c.teacher.token, c.course.Id, "A", inA.ID, c.teacher.ID)
	it.newGroup(t, c.teacher.token, c.course.Id, "B", inB.ID)
	foreign := newClassroom(t, it)
	foreignGroup := it.newGroup(t, foreign.teacher.token, foreign.course.Id, "Asing")
	onlyA, wrong := "?group_id="+a.Id.String(), "?group_id="+foreignGroup.Id.String()

	// Gradebook matrix and its export.
	matrix := decode[generated.GradebookMatrix](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(c.course.Id, "gradebook") + onlyA, token: c.teacher.token,
	}))
	if len(matrix.Students) != 1 || matrix.Students[0].User.Id != inA.ID {
		t.Errorf("gradebook of A = %+v", matrix.Students)
	}
	if full := it.matrix(t, c.teacher.token, c.course.Id); len(full.Students) != 2 {
		t.Errorf("full gradebook = %d students", len(full.Students))
	}
	exported := it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(c.course.Id, "gradebook", "export.csv") + onlyA, token: c.teacher.token,
	})
	if rows := csvRows(t, exported.body); len(rows) != 2 || !slices.Contains(rows[1], inA.Username) {
		t.Errorf("gradebook export of A = %q", rows)
	}
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: coursePath(c.course.Id, "gradebook") + wrong, token: c.teacher.token})

	// Attendance roll-call, summary and export.
	register := decode[generated.AttendanceActivity](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "attendance"),
		token: c.teacher.token, body: generated.CreateAttendanceRequest{Title: "Presensi"},
	}))
	now := time.Now().UTC().Truncate(time.Second)
	session := decode[generated.AttendanceSession](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: attendancePath(register.Activity.Id, "sessions"), token: c.teacher.token,
		body: generated.CreateAttendanceSessionRequest{StartsAt: now.Add(-time.Hour), EndsAt: now},
	}))
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: attendanceSessionPath(session.Id, "records"), token: c.teacher.token,
		body: generated.PutAttendanceRecordsRequest{Records: []generated.PutAttendanceRecordItem{
			{UserId: inA.ID, Status: generated.AttendanceStatusPresent},
			{UserId: inB.ID, Status: generated.AttendanceStatusAbsent},
		}},
	})
	roll := decode[generated.AttendanceSessionRecords](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: attendanceSessionPath(session.Id, "records") + onlyA, token: c.teacher.token,
	}))
	if len(roll.Items) != 1 || roll.Items[0].UserId != inA.ID || roll.Session.Counts == nil ||
		roll.Session.Counts.Present != 1 || roll.Session.Counts.Absent != 0 {
		t.Errorf("roll-call of A = %+v", roll)
	}
	summary := decode[generated.AttendanceSummary](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: attendancePath(register.Activity.Id, "summary") + onlyA, token: c.teacher.token,
	}))
	if len(summary.Students) != 1 || summary.Students[0].UserId != inA.ID {
		t.Errorf("summary of A = %+v", summary.Students)
	}
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: attendancePath(register.Activity.Id, "summary") + onlyA, token: inA.token,
	})
	attendanceCSV := it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: attendancePath(register.Activity.Id, "export") + onlyA, token: c.teacher.token,
	})
	if rows := csvRows(t, attendanceCSV.body); len(rows) != 2 || rows[1][0] != inA.Username {
		t.Errorf("attendance export of A = %q", rows)
	}
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: attendanceSessionPath(session.Id, "records") + wrong, token: c.teacher.token})

	// Assignment submissions.
	task := it.newAssignment(t, c, generated.CreateAssignmentRequest{Title: "Laporan"})
	it.handIn(t, http.StatusOK, inA.token, task.Id, handIn{text: "A"})
	it.handIn(t, http.StatusOK, inB.token, task.Id, handIn{text: "B"})
	submissions := decode[generated.SubmissionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: assignmentPath(task.Id, "submissions") + onlyA, token: c.teacher.token,
	}))
	if submissions.Total != 1 || len(submissions.Items) != 1 || submissions.Items[0].UserId != inA.ID {
		t.Errorf("submissions of A = %+v", submissions)
	}
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: assignmentPath(task.Id, "submissions") + wrong, token: c.teacher.token})
}

func csvRows(t *testing.T, body []byte) [][]string {
	t.Helper()
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte("\uFEFF")))).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	return rows
}
