package course

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	htmlpolicy "github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// Conflict codes of group management.
const (
	CodeGroupNameTaken     = "group_name_taken"
	CodeGroupIDNumberTaken = "group_id_number_taken"
)

// Group limits.
const (
	maxGroupNameLen          = 100
	maxGroupDescriptionBytes = 16 << 10
	// MaxGroupMembersPerRequest bounds one AddGroupMembers call.
	MaxGroupMembersPerRequest = 500
	// MinAutoGroups and MaxAutoGroups bound AutoAssignGroups.
	MinAutoGroups = 2
	MaxAutoGroups = 50
	// maxAutoPrefixLen leaves room for the number appended to the prefix.
	maxAutoPrefixLen = maxGroupNameLen - 3
)

// Group is a set of participants of one course.
type Group struct {
	ID       uuid.UUID
	CourseID uuid.UUID
	Name     string
	// IDNumber is an optional code, unique in its course regardless of case.
	IDNumber *string
	// Description is sanitized HTML (platform/sanitize).
	Description string
	CreatedBy   *uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
	MemberCount int64
	// IsMember tells whether the user the group was read for belongs to it.
	IsMember bool
}

// GroupListing is what one user sees of the groups of a course.
type GroupListing struct {
	GroupMode string
	// CanManage is course:enroll_manage on the course.
	CanManage bool
	Groups    []Group
}

// GroupMember is one membership; RoleSlug is the member's course role.
type GroupMember struct {
	UserID   uuid.UUID
	AddedAt  time.Time
	RoleSlug string
	// User is nil when the account no longer exists.
	User *Participant
}

// NewGroup is the input of CreateGroup.
type NewGroup struct {
	Name        string
	IDNumber    *string
	Description string
}

// GroupChanges is the input of UpdateGroup; nil fields are unchanged. A
// SetIDNumber with a nil IDNumber clears the code.
type GroupChanges struct {
	Name        *string
	SetIDNumber bool
	IDNumber    *string
	Description *string
}

// AutoAssign is the input of AutoAssignGroups.
type AutoAssign struct {
	NamePrefix string
	GroupCount int
	// OnlyUngrouped leaves out students who already belong to a group.
	OnlyUngrouped bool
	// DryRun returns the plan without storing anything.
	DryRun bool
}

// AutoAssignedGroup is one group of an auto-assign plan or result. ID is
// uuid.Nil in a dry run.
type AutoAssignedGroup struct {
	ID      uuid.UUID
	Name    string
	Members []Participant
}

// AutoAssignResult is the outcome of AutoAssignGroups.
type AutoAssignResult struct {
	DryRun        bool
	AssignedCount int
	Groups        []AutoAssignedGroup
}

// ---- validation ----

func normalizeGroupName(raw string) (string, error) {
	return line("name", raw, 1, maxGroupNameLen)
}

// normalizeGroupIDNumber turns an empty code into none.
func normalizeGroupIDNumber(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	value, err := line("id_number", *raw, 0, maxIDNumberLen)
	if err != nil || value == "" {
		return nil, err
	}
	return &value, nil
}

// normalizeGroupDescription stores sanitized HTML only, and nothing for the
// markup of a cleared editor.
func normalizeGroupDescription(raw string) (string, error) {
	if !validText(raw) {
		return "", apperr.Invalid("description", "contains invalid characters")
	}
	if len(raw) > maxGroupDescriptionBytes*2 {
		return "", apperr.Invalid("description", "is too long")
	}
	clean := strings.TrimSpace(htmlpolicy.HTML(raw))
	if emptyHTML.MatchString(clean) {
		return "", nil
	}
	if len(clean) > maxGroupDescriptionBytes {
		return "", apperr.Invalid("description", "is too long")
	}
	return clean, nil
}

func validAutoAssign(input AutoAssign) (AutoAssign, error) {
	prefix, err := line("name_prefix", input.NamePrefix, 1, maxAutoPrefixLen)
	if err != nil {
		return AutoAssign{}, err
	}
	// Keep a separating space the editor may have trimmed: "Kelompok " → "Kelompok 1".
	if strings.HasSuffix(input.NamePrefix, " ") {
		prefix += " "
	}
	if input.GroupCount < MinAutoGroups || input.GroupCount > MaxAutoGroups {
		return AutoAssign{}, apperr.Invalid("group_count",
			fmt.Sprintf("must be between %d and %d", MinAutoGroups, MaxAutoGroups))
	}
	input.NamePrefix = prefix
	return input, nil
}

// autoGroupNames numbers the groups after the prefix.
func autoGroupNames(prefix string, count int) []string {
	names := make([]string, count)
	for i := range names {
		names[i] = prefix + strconv.Itoa(i+1)
	}
	return names
}

// roundRobin deals the people out to count groups in their order: the first to
// group 1, the second to group 2, and so on, so that sizes differ by one at most.
func roundRobin[T any](people []T, count int) [][]T {
	buckets := make([][]T, count)
	for i, person := range people {
		buckets[i%count] = append(buckets[i%count], person)
	}
	return buckets
}

// byName orders participants by full name, then username, then id, so that a
// plan is the same every time it is computed for the same roster.
func byName(a, b Participant) int {
	return cmp.Or(
		cmp.Compare(strings.ToLower(a.FullName), strings.ToLower(b.FullName)),
		cmp.Compare(strings.ToLower(a.Username), strings.ToLower(b.Username)),
		slices.Compare(a.ID[:], b.ID[:]),
	)
}

// ---- access ----

// groupAccess is what a caller may do with the groups of a course.
type groupAccess struct {
	course Course
	manage bool
}

// groupsOf opens the groups of a course: course:enroll_manage manages them,
// actively enrolled readers see them as the group mode allows.
func (s *Service) groupsOf(ctx context.Context, userID, courseID uuid.UUID) (groupAccess, error) {
	course, err := s.store.GetCourse(ctx, courseID)
	if err != nil {
		return groupAccess{}, err
	}
	manage, err := s.authorizer.Can(ctx, userID, CapCourseEnrollManage, rbac.ContextCourse, &courseID)
	if err != nil {
		return groupAccess{}, err
	}
	if manage {
		return groupAccess{course: course, manage: true}, nil
	}
	if err = s.require(ctx, userID, rbac.ContextCourse, &courseID, CapCourseRead); err != nil {
		return groupAccess{}, err
	}
	// course:read is held system wide by every student, so it takes an
	// enrolment in this course as well.
	enrollment, err := s.store.GetEnrollmentByUser(ctx, courseID, userID)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && enrollment.Status != EnrollmentActive) {
		return groupAccess{}, fmt.Errorf("course: not an active participant: %w", apperr.ErrForbidden)
	}
	if err != nil {
		return groupAccess{}, err
	}
	return groupAccess{course: course}, nil
}

// managedGroupsOf opens the groups of a course for course:enroll_manage.
func (s *Service) managedGroupsOf(ctx context.Context, userID, courseID uuid.UUID) (Course, error) {
	return s.courseFor(ctx, userID, courseID, CapCourseEnrollManage)
}

// seesAllGroups reports whether a learner may see the groups they are not in.
func seesAllGroups(mode string) bool {
	return mode == GroupModeVisible
}

// ---- groups ----

// ListGroups returns the groups of a course with their member counts.
// Managers see all; participants see every group in visible mode and their
// own groups otherwise.
func (s *Service) ListGroups(ctx context.Context, actorID, courseID uuid.UUID) (GroupListing, error) {
	access, err := s.groupsOf(ctx, actorID, courseID)
	if err != nil {
		return GroupListing{}, fmt.Errorf("course.ListGroups: %w", err)
	}
	onlyMine := !access.manage && !seesAllGroups(access.course.GroupMode)
	groups, err := s.store.ListGroups(ctx, courseID, actorID, onlyMine)
	if err != nil {
		return GroupListing{}, fmt.Errorf("course.ListGroups: %w", err)
	}
	return GroupListing{GroupMode: access.course.GroupMode, CanManage: access.manage, Groups: groups}, nil
}

// CreateGroup adds a group to a course. Requires course:enroll_manage.
func (s *Service) CreateGroup(ctx context.Context, actorID, courseID uuid.UUID, input NewGroup) (Group, error) {
	name, err := normalizeGroupName(input.Name)
	if err != nil {
		return Group{}, err
	}
	idNumber, err := normalizeGroupIDNumber(input.IDNumber)
	if err != nil {
		return Group{}, err
	}
	description, err := normalizeGroupDescription(input.Description)
	if err != nil {
		return Group{}, err
	}
	if _, err = s.managedGroupsOf(ctx, actorID, courseID); err != nil {
		return Group{}, fmt.Errorf("course.CreateGroup: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Group{}, fmt.Errorf("course.CreateGroup: %w", err)
	}
	creator := actorID
	created, err := s.store.CreateGroup(ctx, Group{
		ID: id, CourseID: courseID, Name: name, IDNumber: idNumber, Description: description, CreatedBy: &creator,
	})
	if err != nil {
		return Group{}, fmt.Errorf("course.CreateGroup: %w", err)
	}
	return created, nil
}

// UpdateGroup changes the name, code or description of a group. Requires
// course:enroll_manage.
func (s *Service) UpdateGroup(ctx context.Context, actorID, courseID, groupID uuid.UUID, changes GroupChanges) (Group, error) {
	if _, err := s.managedGroupsOf(ctx, actorID, courseID); err != nil {
		return Group{}, fmt.Errorf("course.UpdateGroup: %w", err)
	}
	group, err := s.store.GetGroup(ctx, courseID, groupID, actorID)
	if err != nil {
		return Group{}, fmt.Errorf("course.UpdateGroup: %w", err)
	}
	if changes.Name != nil {
		if group.Name, err = normalizeGroupName(*changes.Name); err != nil {
			return Group{}, err
		}
	}
	if changes.SetIDNumber {
		if group.IDNumber, err = normalizeGroupIDNumber(changes.IDNumber); err != nil {
			return Group{}, err
		}
	}
	if changes.Description != nil {
		if group.Description, err = normalizeGroupDescription(*changes.Description); err != nil {
			return Group{}, err
		}
	}
	updated, err := s.store.UpdateGroup(ctx, group)
	if err != nil {
		return Group{}, fmt.Errorf("course.UpdateGroup: %w", err)
	}
	updated.MemberCount, updated.IsMember = group.MemberCount, group.IsMember
	return updated, nil
}

// DeleteGroup soft deletes a group and empties it in one transaction. Forum
// discussions of the group stay with it, readable by staff only. Requires
// course:enroll_manage.
func (s *Service) DeleteGroup(ctx context.Context, actorID, courseID, groupID uuid.UUID) error {
	if _, err := s.managedGroupsOf(ctx, actorID, courseID); err != nil {
		return fmt.Errorf("course.DeleteGroup: %w", err)
	}
	err := s.store.InTx(ctx, func(q Querier) error {
		if err := q.LockGroup(ctx, courseID, groupID); err != nil {
			return err
		}
		if err := q.ClearGroupMembers(ctx, groupID); err != nil {
			return err
		}
		return q.SoftDeleteGroup(ctx, courseID, groupID)
	})
	if err != nil {
		return fmt.Errorf("course.DeleteGroup: %w", err)
	}
	return nil
}

// ---- members ----

// ListGroupMembers returns the members of a group. Participants may read the
// groups they belong to, and every group in visible mode.
func (s *Service) ListGroupMembers(ctx context.Context, actorID, courseID, groupID uuid.UUID) ([]GroupMember, error) {
	access, err := s.groupsOf(ctx, actorID, courseID)
	if err != nil {
		return nil, fmt.Errorf("course.ListGroupMembers: %w", err)
	}
	group, err := s.store.GetGroup(ctx, courseID, groupID, actorID)
	if err != nil {
		return nil, fmt.Errorf("course.ListGroupMembers: %w", err)
	}
	if !access.manage && !group.IsMember && !seesAllGroups(access.course.GroupMode) {
		return nil, fmt.Errorf("course.ListGroupMembers: not a member: %w", apperr.ErrForbidden)
	}
	members, err := s.store.ListGroupMembers(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("course.ListGroupMembers: %w", err)
	}
	if len(members) == 0 {
		return members, nil
	}
	ids := make([]uuid.UUID, len(members))
	for i, member := range members {
		ids[i] = member.UserID
	}
	// iam leaves out the emails the caller may not see.
	users, err := s.directory.Participants(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("course.ListGroupMembers: %w", err)
	}
	for i := range members {
		if user, ok := users[members[i].UserID]; ok {
			members[i].User = &user
		}
	}
	slices.SortStableFunc(members, func(a, b GroupMember) int {
		switch {
		case a.User == nil && b.User == nil:
			return 0
		case a.User == nil:
			return 1
		case b.User == nil:
			return -1
		}
		return byName(*a.User, *b.User)
	})
	return members, nil
}

// AddGroupMembers adds active participants of the course to a group. Users
// already in it are left as they are. Requires course:enroll_manage.
func (s *Service) AddGroupMembers(ctx context.Context, actorID, courseID, groupID uuid.UUID, userIDs []uuid.UUID) (Group, error) {
	ids := uniqueIDs(userIDs)
	if len(ids) == 0 {
		return Group{}, apperr.Invalid("user_ids", "is required")
	}
	if len(ids) > MaxGroupMembersPerRequest {
		return Group{}, apperr.Invalid("user_ids", fmt.Sprintf("must hold at most %d users", MaxGroupMembersPerRequest))
	}
	if _, err := s.managedGroupsOf(ctx, actorID, courseID); err != nil {
		return Group{}, fmt.Errorf("course.AddGroupMembers: %w", err)
	}
	err := s.store.InTx(ctx, func(q Querier) error {
		// The course lock orders this after any unenrolment in flight, which
		// would otherwise leave the membership of a user who left.
		if _, err := q.LockCourse(ctx, courseID); err != nil {
			return err
		}
		if err := q.LockGroup(ctx, courseID, groupID); err != nil {
			return err
		}
		enrolled, err := q.ListActivelyEnrolledAmong(ctx, courseID, ids)
		if err != nil {
			return err
		}
		if len(enrolled) != len(ids) {
			return apperr.Invalid("user_ids", "every user must be an active participant of the course")
		}
		return q.AddGroupMembers(ctx, groupID, ids)
	})
	if err != nil {
		return Group{}, fmt.Errorf("course.AddGroupMembers: %w", err)
	}
	group, err := s.store.GetGroup(ctx, courseID, groupID, actorID)
	if err != nil {
		return Group{}, fmt.Errorf("course.AddGroupMembers: %w", err)
	}
	return group, nil
}

// RemoveGroupMember takes a user out of a group. Requires course:enroll_manage.
func (s *Service) RemoveGroupMember(ctx context.Context, actorID, courseID, groupID, userID uuid.UUID) error {
	if _, err := s.managedGroupsOf(ctx, actorID, courseID); err != nil {
		return fmt.Errorf("course.RemoveGroupMember: %w", err)
	}
	err := s.store.InTx(ctx, func(q Querier) error {
		if err := q.LockGroup(ctx, courseID, groupID); err != nil {
			return err
		}
		return q.RemoveGroupMember(ctx, groupID, userID)
	})
	if err != nil {
		return fmt.Errorf("course.RemoveGroupMember: %w", err)
	}
	return nil
}

// ---- auto-assign ----

// AutoAssignGroups creates GroupCount groups named after a prefix and deals the
// active students out to them evenly, in the order of their names. A dry run
// returns the same plan without storing it. Requires course:enroll_manage.
func (s *Service) AutoAssignGroups(ctx context.Context, actorID, courseID uuid.UUID, input AutoAssign) (AutoAssignResult, error) {
	input, err := validAutoAssign(input)
	if err != nil {
		return AutoAssignResult{}, err
	}
	if _, err = s.managedGroupsOf(ctx, actorID, courseID); err != nil {
		return AutoAssignResult{}, fmt.Errorf("course.AutoAssignGroups: %w", err)
	}
	names := autoGroupNames(input.NamePrefix, input.GroupCount)
	// People are looked up before the transaction, which must not open a
	// second connection.
	students, err := s.autoAssignStudents(ctx, s.store, courseID, input.OnlyUngrouped)
	if err != nil {
		return AutoAssignResult{}, fmt.Errorf("course.AutoAssignGroups: %w", err)
	}
	if input.DryRun {
		if err = checkFreeNames(ctx, s.store, courseID, names); err != nil {
			return AutoAssignResult{}, err
		}
		return autoAssignPlan(names, students, true), nil
	}

	var result AutoAssignResult
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, txErr := q.LockCourse(ctx, courseID); txErr != nil {
			return txErr
		}
		if txErr := checkFreeNames(ctx, q, courseID, names); txErr != nil {
			return txErr
		}
		// The roster may have changed since it was read: keep the students
		// who still qualify, in the planned order.
		current, txErr := eligibleStudentIDs(ctx, q, courseID, input.OnlyUngrouped)
		if txErr != nil {
			return txErr
		}
		still := make(map[uuid.UUID]bool, len(current))
		for _, id := range current {
			still[id] = true
		}
		students = slices.DeleteFunc(students, func(p Participant) bool { return !still[p.ID] })
		result = autoAssignPlan(names, students, false)
		for i := range result.Groups {
			planned := &result.Groups[i]
			id, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			creator := actorID
			if _, txErr = q.CreateGroup(ctx, Group{ID: id, CourseID: courseID, Name: planned.Name, CreatedBy: &creator}); txErr != nil {
				return txErr
			}
			planned.ID = id
			if len(planned.Members) == 0 {
				continue
			}
			memberIDs := make([]uuid.UUID, len(planned.Members))
			for j, member := range planned.Members {
				memberIDs[j] = member.ID
			}
			if txErr = q.AddGroupMembers(ctx, id, memberIDs); txErr != nil {
				return txErr
			}
		}
		return nil
	})
	if err != nil {
		return AutoAssignResult{}, fmt.Errorf("course.AutoAssignGroups: %w", err)
	}
	return result, nil
}

// eligibleStudentIDs lists the active students of the course, without those
// in a group when onlyUngrouped is set.
func eligibleStudentIDs(ctx context.Context, q Querier, courseID uuid.UUID, onlyUngrouped bool) ([]uuid.UUID, error) {
	ids, err := q.ListActiveStudentIDs(ctx, courseID)
	if err != nil || !onlyUngrouped {
		return ids, err
	}
	grouped, err := q.ListGroupedUserIDs(ctx, courseID)
	if err != nil {
		return nil, err
	}
	inGroup := make(map[uuid.UUID]bool, len(grouped))
	for _, id := range grouped {
		inGroup[id] = true
	}
	return slices.DeleteFunc(ids, func(id uuid.UUID) bool { return inGroup[id] }), nil
}

// autoAssignStudents returns the eligible students who still have an account,
// ordered by name.
func (s *Service) autoAssignStudents(ctx context.Context, q Querier, courseID uuid.UUID, onlyUngrouped bool) ([]Participant, error) {
	ids, err := eligibleStudentIDs(ctx, q, courseID, onlyUngrouped)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	users, err := s.directory.Participants(ctx, ids)
	if err != nil {
		return nil, err
	}
	students := make([]Participant, 0, len(ids))
	for _, id := range ids {
		if user, ok := users[id]; ok {
			students = append(students, user)
		}
	}
	slices.SortFunc(students, byName)
	return students, nil
}

// checkFreeNames refuses names a live group of the course already has.
func checkFreeNames(ctx context.Context, q Querier, courseID uuid.UUID, names []string) error {
	taken, err := q.ListGroupNames(ctx, courseID)
	if err != nil {
		return err
	}
	for _, name := range names {
		if slices.Contains(taken, strings.ToLower(name)) {
			return apperr.Conflict(CodeGroupNameTaken, fmt.Sprintf("a group named %q already exists", name))
		}
	}
	return nil
}

func autoAssignPlan(names []string, students []Participant, dryRun bool) AutoAssignResult {
	buckets := roundRobin(students, len(names))
	groups := make([]AutoAssignedGroup, len(names))
	for i, name := range names {
		members := buckets[i]
		if members == nil {
			members = []Participant{}
		}
		groups[i] = AutoAssignedGroup{Name: name, Members: members}
	}
	return AutoAssignResult{DryRun: dryRun, AssignedCount: len(students), Groups: groups}
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	unique := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	return unique
}

// ---- participant filter ----

// GroupFilter narrows a participant listing.
type GroupFilter struct {
	// GroupID keeps the members of one group.
	GroupID *uuid.UUID
	// Restrict keeps only the users who share one of VisibleGroupIDs.
	Restrict        bool
	VisibleGroupIDs []uuid.UUID
}
