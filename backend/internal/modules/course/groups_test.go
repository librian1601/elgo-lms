package course

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// groupClass is a course with a teacher, students and helpers to enrol more.
type groupClass struct {
	fixture

	course   uuid.UUID
	teacher  uuid.UUID
	students []uuid.UUID
	users    map[uuid.UUID]Participant
}

func newGroupClass(t *testing.T, mode string, students int) groupClass {
	t.Helper()
	c := groupClass{fixture: newFixture(t), teacher: uuid.New(), users: map[uuid.UUID]Participant{}}
	category := c.store.addCategory(nil)
	c.course = c.store.addCourse(Course{CategoryID: category, Code: "G-1", Title: "Groups", GroupMode: mode})
	c.service.directory = fakeDirectory{users: c.users}
	c.enrol(t, c.teacher, RoleTeacher, "Teacher")
	for i := range students {
		id := uuid.New()
		c.students = append(c.students, id)
		// Names in reverse of their index, so that ordering by name is visible.
		c.enrol(t, id, RoleStudent, fmt.Sprintf("Student %02d", students-i))
	}
	return c
}

func (c groupClass) enrol(t *testing.T, userID uuid.UUID, role, name string) {
	t.Helper()
	c.users[userID] = Participant{ID: userID, Username: strings.ToLower(strings.ReplaceAll(name, " ", "")), FullName: name, IsActive: true}
	if _, err := c.service.CreateEnrollment(t.Context(), c.teacher, c.course, userID, role); err != nil {
		t.Fatalf("enrol %s: %v", name, err)
	}
}

// learner makes userID a participant without course:enroll_manage.
func (c groupClass) learner(userID uuid.UUID) {
	c.authorizer.deny(userID, CapCourseEnrollManage)
}

func (c groupClass) group(t *testing.T, name string, members ...uuid.UUID) Group {
	t.Helper()
	g, err := c.service.CreateGroup(t.Context(), c.teacher, c.course, NewGroup{Name: name})
	if err != nil {
		t.Fatalf("CreateGroup %s: %v", name, err)
	}
	if len(members) > 0 {
		if g, err = c.service.AddGroupMembers(t.Context(), c.teacher, c.course, g.ID, members); err != nil {
			t.Fatalf("AddGroupMembers %s: %v", name, err)
		}
	}
	return g
}

func isConflict(err error, code string) bool {
	var conflict *apperr.ConflictError
	return errors.As(err, &conflict) && conflict.Code == code
}

func invalidField(err error, field string) bool {
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) {
		return false
	}
	_, ok := invalid.Fields[field]
	return ok
}

func groupNames(groups []Group) []string {
	names := make([]string, len(groups))
	for i, g := range groups {
		names[i] = g.Name
	}
	return names
}

func TestValidAutoAssign(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		input      AutoAssign
		wantPrefix string
		wantField  string
	}{
		{"keeps one trailing space", AutoAssign{NamePrefix: "Kelompok  ", GroupCount: 2}, "Kelompok ", ""},
		{"no space added", AutoAssign{NamePrefix: "Tim-", GroupCount: 50}, "Tim-", ""},
		{"blank prefix", AutoAssign{NamePrefix: "   ", GroupCount: 3}, "", "name_prefix"},
		{"too few", AutoAssign{NamePrefix: "G", GroupCount: 1}, "", "group_count"},
		{"too many", AutoAssign{NamePrefix: "G", GroupCount: 51}, "", "group_count"},
		{"prefix too long", AutoAssign{NamePrefix: strings.Repeat("x", maxAutoPrefixLen+1), GroupCount: 2}, "", "name_prefix"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := validAutoAssign(tc.input)
			if tc.wantField != "" {
				if !invalidField(err, tc.wantField) {
					t.Fatalf("err = %v, want invalid %s", err, tc.wantField)
				}
				return
			}
			if err != nil || got.NamePrefix != tc.wantPrefix {
				t.Fatalf("got %q, %v; want %q", got.NamePrefix, err, tc.wantPrefix)
			}
		})
	}
}

func TestRoundRobinIsEven(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ people, groups int }{{0, 2}, {1, 3}, {7, 3}, {10, 5}, {101, 50}} {
		people := make([]int, tc.people)
		for i := range people {
			people[i] = i
		}
		buckets := roundRobin(people, tc.groups)
		if len(buckets) != tc.groups {
			t.Fatalf("%d groups, want %d", len(buckets), tc.groups)
		}
		smallest, largest, total := tc.people, 0, 0
		for _, b := range buckets {
			smallest, largest, total = min(smallest, len(b)), max(largest, len(b)), total+len(b)
		}
		if total != tc.people || largest-smallest > 1 {
			t.Errorf("%d people in %d groups: sizes from %d to %d, total %d", tc.people, tc.groups, smallest, largest, total)
		}
	}
	if got := autoGroupNames("Kelompok ", 3); !slices.Equal(got, []string{"Kelompok 1", "Kelompok 2", "Kelompok 3"}) {
		t.Errorf("names = %q", got)
	}
}

func TestGroupCRUDAndValidation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := newGroupClass(t, GroupModeSeparate, 1)

	code := "  A-1 "
	g, err := c.service.CreateGroup(ctx, c.teacher, c.course, NewGroup{
		Name: "  Kelompok A ", IDNumber: &code, Description: `<p onclick="x()">Hi</p><script>alert(1)</script>`,
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if g.Name != "Kelompok A" || g.IDNumber == nil || *g.IDNumber != "A-1" ||
		strings.Contains(g.Description, "script") || strings.Contains(g.Description, "onclick") {
		t.Errorf("created = %+v", g)
	}
	if _, err = c.service.CreateGroup(ctx, c.teacher, c.course, NewGroup{Name: "kelompok a"}); !isConflict(err, CodeGroupNameTaken) {
		t.Errorf("duplicate name err = %v, want %s", err, CodeGroupNameTaken)
	}
	if _, err = c.service.CreateGroup(ctx, c.teacher, c.course, NewGroup{Name: " "}); err == nil {
		t.Error("blank name accepted")
	}

	// A cleared editor stores no description; an empty code clears it.
	empty, cleared := "", "<p><br></p>"
	updated, err := c.service.UpdateGroup(ctx, c.teacher, c.course, g.ID, GroupChanges{
		SetIDNumber: true, IDNumber: &empty, Description: &cleared,
	})
	if err != nil || updated.IDNumber != nil || updated.Description != "" || updated.Name != "Kelompok A" {
		t.Fatalf("update = %+v, %v", updated, err)
	}

	learner := c.students[0]
	c.learner(learner)
	if _, err = c.service.CreateGroup(ctx, learner, c.course, NewGroup{Name: "Mine"}); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("learner create err = %v, want forbidden", err)
	}
	if _, err = c.service.UpdateGroup(ctx, c.teacher, c.course, uuid.New(), GroupChanges{}); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown group err = %v, want not found", err)
	}
}

func TestGroupMembershipRules(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := newGroupClass(t, GroupModeSeparate, 2)
	g := c.group(t, "A")

	outsider := uuid.New()
	c.users[outsider] = Participant{ID: outsider, FullName: "Outsider", IsActive: true}
	if _, err := c.service.AddGroupMembers(ctx, c.teacher, c.course, g.ID, []uuid.UUID{c.students[0], outsider}); err == nil {
		t.Fatal("a user without an enrolment was added")
	}
	if n := len(c.store.members[g.ID]); n != 0 {
		t.Fatalf("a refused request still added %d members", n)
	}

	// Suspended participants are not active participants either.
	suspended := "suspended"
	enrollment, err := c.store.GetEnrollmentByUser(ctx, c.course, c.students[1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.service.UpdateEnrollment(ctx, c.teacher, c.course, enrollment.ID, EnrollmentChanges{Status: &suspended}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.service.AddGroupMembers(ctx, c.teacher, c.course, g.ID, []uuid.UUID{c.students[1]}); err == nil {
		t.Error("a suspended participant was added")
	}

	// Adding twice is idempotent; teachers may be members too.
	for range 2 {
		if g, err = c.service.AddGroupMembers(ctx, c.teacher, c.course, g.ID, []uuid.UUID{c.students[0], c.teacher, c.students[0]}); err != nil {
			t.Fatalf("AddGroupMembers: %v", err)
		}
	}
	if g.MemberCount != 2 {
		t.Errorf("member count = %d, want 2", g.MemberCount)
	}
	if err = c.service.RemoveGroupMember(ctx, c.teacher, c.course, g.ID, c.teacher); err != nil {
		t.Errorf("RemoveGroupMember: %v", err)
	}
	if err = c.service.RemoveGroupMember(ctx, c.teacher, c.course, g.ID, c.teacher); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("second removal err = %v, want not found", err)
	}
	if _, err = c.service.AddGroupMembers(ctx, c.teacher, c.course, g.ID, nil); err == nil {
		t.Error("an empty user list was accepted")
	}

	// Deleting the group empties it in the same transaction.
	if err = c.service.DeleteGroup(ctx, c.teacher, c.course, g.ID); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	if len(c.store.members[g.ID]) != 0 {
		t.Error("memberships outlived their group")
	}
}

func TestUnenrolLeavesEveryGroup(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := newGroupClass(t, GroupModeVisible, 3)
	manual, synced, stays := c.students[0], c.students[1], c.students[2]

	// synced comes through a cohort sync: it replaces its manual enrolment.
	enrollment, err := c.store.GetEnrollmentByUser(ctx, c.course, synced)
	if err != nil {
		t.Fatal(err)
	}
	if err = c.service.DeleteEnrollment(ctx, c.teacher, c.course, enrollment.ID); err != nil {
		t.Fatal(err)
	}
	syncID := uuid.New()
	if err = c.service.SyncEnrolUsers(ctx, c.course, syncID, RoleStudent, c.teacher, []uuid.UUID{synced}); err != nil {
		t.Fatal(err)
	}

	a := c.group(t, "A", manual, synced, stays)
	b := c.group(t, "B", manual, synced)

	enrollment, err = c.store.GetEnrollmentByUser(ctx, c.course, manual)
	if err != nil {
		t.Fatal(err)
	}
	if err = c.service.DeleteEnrollment(ctx, c.teacher, c.course, enrollment.ID); err != nil {
		t.Fatalf("DeleteEnrollment: %v", err)
	}
	if err = c.service.SyncUnenrolUsers(ctx, c.course, syncID, c.teacher, nil, nil); err != nil {
		t.Fatalf("SyncUnenrolUsers: %v", err)
	}
	for _, g := range []Group{a, b} {
		for _, gone := range []uuid.UUID{manual, synced} {
			if !c.store.members[g.ID][gone].IsZero() {
				t.Errorf("unenrolled user is still a member of %s", g.Name)
			}
		}
	}
	if c.store.members[a.ID][stays].IsZero() {
		t.Error("a participant who stayed lost their group")
	}
}

func TestGroupVisibilityByMode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		mode        string
		wantNames   []string
		readOthers  bool
		wantMembers int
	}{
		{GroupModeNone, []string{"A"}, false, 2},
		{GroupModeSeparate, []string{"A"}, false, 2},
		{GroupModeVisible, []string{"A", "B"}, true, 2},
	}
	for _, tc := range tests {
		t.Run(tc.mode, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			c := newGroupClass(t, tc.mode, 3)
			me, mate, other := c.students[0], c.students[1], c.students[2]
			a := c.group(t, "A", me, mate)
			b := c.group(t, "B", other)
			c.learner(me)

			listing, err := c.service.ListGroups(ctx, me, c.course)
			if err != nil {
				t.Fatalf("ListGroups: %v", err)
			}
			if listing.CanManage || listing.GroupMode != tc.mode || !slices.Equal(groupNames(listing.Groups), tc.wantNames) {
				t.Fatalf("listing = %+v", listing)
			}
			if !listing.Groups[0].IsMember || listing.Groups[0].MemberCount != 2 {
				t.Errorf("own group = %+v", listing.Groups[0])
			}
			members, err := c.service.ListGroupMembers(ctx, me, c.course, a.ID)
			if err != nil || len(members) != tc.wantMembers || members[0].User == nil {
				t.Errorf("own members = %+v, %v", members, err)
			}
			_, err = c.service.ListGroupMembers(ctx, me, c.course, b.ID)
			if tc.readOthers != (err == nil) {
				t.Errorf("reading another group err = %v, want allowed %v", err, tc.readOthers)
			}

			manager, err := c.service.ListGroups(ctx, c.teacher, c.course)
			if err != nil || !manager.CanManage || len(manager.Groups) != 2 {
				t.Errorf("manager listing = %+v, %v", manager, err)
			}
		})
	}
}

func TestGroupsNeedAnActiveEnrolment(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := newGroupClass(t, GroupModeVisible, 1)
	stranger := uuid.New()
	c.learner(stranger)
	if _, err := c.service.ListGroups(ctx, stranger, c.course); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("stranger err = %v, want forbidden", err)
	}
	reader := uuid.New()
	c.authorizer.deny(reader, CapCourseEnrollManage, CapCourseRead)
	if _, err := c.service.ListGroups(ctx, reader, c.course); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("reader without course:read err = %v, want forbidden", err)
	}
}

func TestParticipantsInSeparateMode(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := newGroupClass(t, GroupModeSeparate, 3)
	editor := uuid.New()
	c.enrol(t, editor, RoleTeacher, "Editor")
	a := c.group(t, "A", editor, c.students[0])
	c.group(t, "B", c.students[1])

	// course:edit without course:enroll_manage: only those who share a group.
	c.learner(editor)
	got, total, err := c.service.ListEnrollments(ctx, editor, c.course, nil, 20, 0)
	if err != nil {
		t.Fatalf("ListEnrollments: %v", err)
	}
	if total != 2 || len(got) != 2 {
		t.Errorf("editor sees %d participants, want 2", total)
	}

	// Managers see everyone, or one group with the filter.
	if _, total, err = c.service.ListEnrollments(ctx, c.teacher, c.course, nil, 20, 0); err != nil || total != 5 {
		t.Errorf("manager total = %d, %v; want 5", total, err)
	}
	if _, total, err = c.service.ListEnrollments(ctx, c.teacher, c.course, &a.ID, 20, 0); err != nil || total != 2 {
		t.Errorf("group A total = %d, %v; want 2", total, err)
	}
	foreign := uuid.New()
	if _, _, err = c.service.ListEnrollments(ctx, c.teacher, c.course, &foreign, 20, 0); !invalidField(err, "group_id") {
		t.Errorf("foreign group err = %v, want invalid group_id", err)
	}
}

func TestAutoAssignGroups(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	c := newGroupClass(t, GroupModeSeparate, 7)
	existing := c.group(t, "Sudah", c.students[0])

	input := AutoAssign{NamePrefix: "Kelompok ", GroupCount: 3, OnlyUngrouped: true, DryRun: true}
	plan, err := c.service.AutoAssignGroups(ctx, c.teacher, c.course, input)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !plan.DryRun || plan.AssignedCount != 6 || len(plan.Groups) != 3 || plan.Groups[0].ID != uuid.Nil {
		t.Fatalf("plan = %+v", plan)
	}
	if len(c.store.groups) != 1 {
		t.Fatal("a dry run stored groups")
	}
	// Dealt in name order: Student 01 goes to the first group.
	if first := plan.Groups[0].Members[0].FullName; first != "Student 01" {
		t.Errorf("first member = %q, want Student 01", first)
	}

	input.DryRun = false
	result, err := c.service.AutoAssignGroups(ctx, c.teacher, c.course, input)
	if err != nil {
		t.Fatalf("AutoAssignGroups: %v", err)
	}
	if result.DryRun || result.AssignedCount != 6 {
		t.Fatalf("result = %+v", result)
	}
	for i, g := range result.Groups {
		if g.ID == uuid.Nil || g.Name != fmt.Sprintf("Kelompok %d", i+1) || len(g.Members) != 2 {
			t.Errorf("group %d = %+v", i, g)
		}
		planned := plan.Groups[i].Members
		if !slices.EqualFunc(g.Members, planned, func(a, b Participant) bool { return a.ID == b.ID }) {
			t.Errorf("group %d differs from its dry run", i)
		}
		if len(c.store.members[g.ID]) != 2 {
			t.Errorf("group %d stored %d members", i, len(c.store.members[g.ID]))
		}
	}
	if c.store.members[existing.ID][c.students[0]].IsZero() {
		t.Error("the grouped student lost their group")
	}
	for _, g := range result.Groups {
		if !c.store.members[g.ID][c.students[0]].IsZero() {
			t.Error("only_ungrouped placed a grouped student again")
		}
	}

	// The names are taken now.
	if _, err = c.service.AutoAssignGroups(ctx, c.teacher, c.course, input); !isConflict(err, CodeGroupNameTaken) {
		t.Errorf("second run err = %v, want %s", err, CodeGroupNameTaken)
	}
	learner := c.students[1]
	c.learner(learner)
	input.NamePrefix = "Tim "
	if _, err = c.service.AutoAssignGroups(ctx, learner, c.course, input); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("learner err = %v, want forbidden", err)
	}
}
