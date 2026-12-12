package cohort

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

type fakeStore struct {
	mu      sync.Mutex
	cohorts map[uuid.UUID]Cohort
	deleted map[uuid.UUID]bool
	members map[uuid.UUID]map[uuid.UUID]MemberRecord
	syncs   map[uuid.UUID]SyncLink
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		cohorts: map[uuid.UUID]Cohort{},
		deleted: map[uuid.UUID]bool{},
		members: map[uuid.UUID]map[uuid.UUID]MemberRecord{},
		syncs:   map[uuid.UUID]SyncLink{},
	}
}

func (f *fakeStore) InTx(_ context.Context, fn func(Querier) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fn(f)
}

func (f *fakeStore) GetCohort(_ context.Context, id uuid.UUID) (Cohort, error) {
	c, ok := f.cohorts[id]
	if !ok || f.deleted[id] {
		return Cohort{}, apperr.ErrNotFound
	}
	c.MemberCount = int64(len(f.members[id]))
	return c, nil
}

func (f *fakeStore) LockCohort(ctx context.Context, id uuid.UUID) (Cohort, error) {
	return f.GetCohort(ctx, id)
}

func (f *fakeStore) ListCohortsByIDNumbers(_ context.Context, idNumbersLower []string) ([]ResolvedCohort, error) {
	want := map[string]bool{}
	for _, s := range idNumbersLower {
		want[strings.ToLower(s)] = true
	}
	var out []ResolvedCohort
	for id, c := range f.cohorts {
		if f.deleted[id] || c.IDNumber == nil {
			continue
		}
		if want[strings.ToLower(*c.IDNumber)] {
			out = append(out, ResolvedCohort{
				ID: c.ID, Name: c.Name, IDNumber: *c.IDNumber,
				Scope: c.Scope, CategoryID: c.CategoryID, Visible: c.Visible,
			})
		}
	}
	return out, nil
}

func (f *fakeStore) ListCohorts(_ context.Context, query ListQuery) ([]Cohort, int64, error) {
	needle := strings.ToLower(strings.Trim(query.SearchPattern, "%"))
	var matched []Cohort
	for id, c := range f.cohorts {
		if f.deleted[id] {
			continue
		}
		allowed := (query.SeeAllVisible && c.Visible) || query.SeeAllHidden ||
			(c.Scope == ScopeSystem && ((c.Visible && query.SeeSystemVisible) || query.SeeSystemHidden)) ||
			(c.Scope == ScopeCategory && c.CategoryID != nil &&
				((c.Visible && slices.Contains(query.VisibleCategoryIDs, *c.CategoryID)) ||
					slices.Contains(query.HiddenCategoryIDs, *c.CategoryID)))
		if !allowed {
			continue
		}
		if query.Scope != "" && c.Scope != query.Scope {
			continue
		}
		if query.CategoryID != nil && (c.CategoryID == nil || *c.CategoryID != *query.CategoryID) {
			continue
		}
		if needle != "" {
			idNum := ""
			if c.IDNumber != nil {
				idNum = *c.IDNumber
			}
			if !strings.Contains(strings.ToLower(c.Name), needle) && !strings.Contains(strings.ToLower(idNum), needle) {
				continue
			}
		}
		c.MemberCount = int64(len(f.members[id]))
		matched = append(matched, c)
	}
	slices.SortFunc(matched, func(a, b Cohort) int { return strings.Compare(a.Name, b.Name) })
	total := int64(len(matched))
	start := min(int(query.Page.Offset), len(matched))
	end := min(start+int(query.Page.Limit), len(matched))
	return matched[start:end], total, nil
}

func (f *fakeStore) CreateCohort(_ context.Context, c Cohort) (Cohort, error) {
	if c.IDNumber != nil {
		for id, existing := range f.cohorts {
			if !f.deleted[id] && existing.IDNumber != nil && strings.EqualFold(*existing.IDNumber, *c.IDNumber) {
				return Cohort{}, apperr.Conflict(CodeIDNumberTaken, "duplicate id_number")
			}
		}
	}
	now := time.Now().UTC()
	c.CreatedAt, c.UpdatedAt = now, now
	f.cohorts[c.ID] = c
	return c, nil
}

func (f *fakeStore) UpdateCohort(_ context.Context, c Cohort) (Cohort, error) {
	if f.deleted[c.ID] {
		return Cohort{}, apperr.ErrNotFound
	}
	if c.IDNumber != nil {
		for id, existing := range f.cohorts {
			if id != c.ID && !f.deleted[id] && existing.IDNumber != nil && strings.EqualFold(*existing.IDNumber, *c.IDNumber) {
				return Cohort{}, apperr.Conflict(CodeIDNumberTaken, "duplicate id_number")
			}
		}
	}
	c.UpdatedAt = time.Now().UTC()
	f.cohorts[c.ID] = c
	return c, nil
}

func (f *fakeStore) SoftDeleteCohort(_ context.Context, id uuid.UUID) error {
	if _, ok := f.cohorts[id]; !ok || f.deleted[id] {
		return apperr.ErrNotFound
	}
	f.deleted[id] = true
	return nil
}

func (f *fakeStore) ListCohortMembers(_ context.Context, cohortID uuid.UUID) ([]MemberRecord, error) {
	var out []MemberRecord
	for _, rec := range f.members[cohortID] {
		out = append(out, rec)
	}
	return out, nil
}

func (f *fakeStore) AddCohortMembers(_ context.Context, cohortID uuid.UUID, userIDs []uuid.UUID, addedBy *uuid.UUID) ([]uuid.UUID, error) {
	if f.members[cohortID] == nil {
		f.members[cohortID] = map[uuid.UUID]MemberRecord{}
	}
	var added []uuid.UUID
	for _, uid := range userIDs {
		if _, exists := f.members[cohortID][uid]; exists {
			continue
		}
		f.members[cohortID][uid] = MemberRecord{CohortID: cohortID, UserID: uid, AddedBy: addedBy, AddedAt: time.Now().UTC()}
		added = append(added, uid)
	}
	return added, nil
}

func (f *fakeStore) RemoveCohortMembers(_ context.Context, cohortID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	var removed []uuid.UUID
	for _, uid := range userIDs {
		if _, exists := f.members[cohortID][uid]; exists {
			delete(f.members[cohortID], uid)
			removed = append(removed, uid)
		}
	}
	return removed, nil
}

func (f *fakeStore) ListCourseCohortSyncs(_ context.Context, courseID uuid.UUID) ([]CourseCohortSync, error) {
	var out []CourseCohortSync
	for _, link := range f.syncs {
		if link.CourseID != courseID || f.deleted[link.CohortID] {
			continue
		}
		c := f.cohorts[link.CohortID]
		out = append(out, CourseCohortSync{
			SyncLink: link, CohortName: c.Name, CohortIDNumber: c.IDNumber,
			CohortScope: c.Scope, CohortCategoryID: c.CategoryID, CohortVisible: c.Visible,
			MemberCount: int64(len(f.members[c.ID])),
		})
	}
	return out, nil
}

func (f *fakeStore) GetCourseCohortSync(_ context.Context, courseID, syncID uuid.UUID) (CourseCohortSync, error) {
	link, ok := f.syncs[syncID]
	if !ok || link.CourseID != courseID || f.deleted[link.CohortID] {
		return CourseCohortSync{}, apperr.ErrNotFound
	}
	c := f.cohorts[link.CohortID]
	return CourseCohortSync{
		SyncLink: link, CohortName: c.Name, CohortIDNumber: c.IDNumber,
		CohortScope: c.Scope, CohortCategoryID: c.CategoryID, CohortVisible: c.Visible,
		MemberCount: int64(len(f.members[c.ID])),
	}, nil
}

func (f *fakeStore) ListSyncsByCohort(_ context.Context, cohortID uuid.UUID) ([]SyncLink, error) {
	var out []SyncLink
	for _, link := range f.syncs {
		if link.CohortID == cohortID {
			out = append(out, link)
		}
	}
	return out, nil
}

func (f *fakeStore) CreateCourseCohortSync(_ context.Context, link SyncLink) (SyncLink, error) {
	for _, existing := range f.syncs {
		if existing.CourseID == link.CourseID && existing.CohortID == link.CohortID {
			return SyncLink{}, apperr.Conflict(CodeCohortSyncExists, "already synced")
		}
	}
	link.CreatedAt = time.Now().UTC()
	f.syncs[link.ID] = link
	return link, nil
}

func (f *fakeStore) DeleteCourseCohortSync(_ context.Context, courseID, syncID uuid.UUID) error {
	link, ok := f.syncs[syncID]
	if !ok || link.CourseID != courseID {
		return apperr.ErrNotFound
	}
	delete(f.syncs, syncID)
	return nil
}

func (f *fakeStore) DeleteSyncsByCohort(_ context.Context, cohortID uuid.UUID) ([]SyncLink, error) {
	var removed []SyncLink
	for id, link := range f.syncs {
		if link.CohortID == cohortID {
			removed = append(removed, link)
			delete(f.syncs, id)
		}
	}
	return removed, nil
}

func (f *fakeStore) ListAlternativeCourseSyncs(_ context.Context, courseID, excludeSyncID uuid.UUID, userIDs []uuid.UUID) ([]AlternativeSync, error) {
	var out []AlternativeSync
	for _, uid := range userIDs {
		var best *SyncLink
		for _, link := range f.syncs {
			if link.CourseID != courseID || link.ID == excludeSyncID || f.deleted[link.CohortID] {
				continue
			}
			if _, ok := f.members[link.CohortID][uid]; !ok {
				continue
			}
			l := link
			if best == nil || (l.RoleSlug == RoleTeacher && best.RoleSlug != RoleTeacher) {
				best = &l
			}
		}
		if best != nil {
			out = append(out, AlternativeSync{UserID: uid, SyncID: best.ID, RoleSlug: best.RoleSlug})
		}
	}
	return out, nil
}

type fakeAuthorizer struct {
	scopes map[uuid.UUID]map[string][]rbac.ContextRef
}

func newFakeAuthorizer() *fakeAuthorizer {
	return &fakeAuthorizer{scopes: map[uuid.UUID]map[string][]rbac.ContextRef{}}
}

func (a *fakeAuthorizer) grant(userID uuid.UUID, capKey string, ref rbac.ContextRef) {
	if a.scopes[userID] == nil {
		a.scopes[userID] = map[string][]rbac.ContextRef{}
	}
	a.scopes[userID][capKey] = append(a.scopes[userID][capKey], ref)
}

func (a *fakeAuthorizer) Can(_ context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error) {
	for _, ref := range a.scopes[userID][capability] {
		if ref.Type == rbac.ContextSystem {
			return true, nil
		}
		if ref.Type == contextType && contextID != nil && ref.ID == *contextID {
			return true, nil
		}
	}
	return false, nil
}

func (a *fakeAuthorizer) Scopes(_ context.Context, userID uuid.UUID, capability string) ([]rbac.ContextRef, error) {
	return slices.Clone(a.scopes[userID][capability]), nil
}

type fakeDirectory struct {
	users map[uuid.UUID]UserInfo
}

func (d *fakeDirectory) UsersByID(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]UserInfo, error) {
	out := map[uuid.UUID]UserInfo{}
	for _, id := range ids {
		if u, ok := d.users[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}

func (d *fakeDirectory) SearchInSet(_ context.Context, ids []uuid.UUID, query string, limit, offset int) ([]UserInfo, int64, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []UserInfo
	for _, id := range ids {
		u, ok := d.users[id]
		if !ok {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(u.FullName), q) && !strings.Contains(strings.ToLower(u.Username), q) {
			continue
		}
		out = append(out, u)
	}
	total := int64(len(out))
	start := min(offset, len(out))
	end := min(start+limit, len(out))
	return out[start:end], total, nil
}

func (d *fakeDirectory) SearchActiveCandidates(_ context.Context, query string, excludeIDs []uuid.UUID, limit, offset int) ([]Candidate, int64, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []Candidate
	for id, u := range d.users {
		if !u.IsActive || slices.Contains(excludeIDs, id) {
			continue
		}
		if !strings.Contains(strings.ToLower(u.FullName), q) && !strings.Contains(strings.ToLower(u.Username), q) {
			continue
		}
		out = append(out, Candidate{ID: u.ID, Username: u.Username, FullName: u.FullName, Email: u.Email, AvatarURL: u.AvatarURL})
	}
	total := int64(len(out))
	start := min(offset, len(out))
	end := min(start+limit, len(out))
	return out[start:end], total, nil
}

type fakeCategories struct {
	existing map[uuid.UUID]bool
	subtrees map[uuid.UUID][]uuid.UUID
}

func (c *fakeCategories) CategoryExists(_ context.Context, categoryID uuid.UUID) (bool, error) {
	return c.existing[categoryID], nil
}

func (c *fakeCategories) ListCategorySubtrees(_ context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for _, id := range ids {
		out = append(out, id)
		out = append(out, c.subtrees[id]...)
	}
	return out, nil
}

type syncEnrolCall struct {
	courseID uuid.UUID
	syncID   uuid.UUID
	roleSlug string
	userIDs  []uuid.UUID
}

type syncUnenrolCall struct {
	courseID      uuid.UUID
	syncID        uuid.UUID
	userIDs       []uuid.UUID
	reassignments map[uuid.UUID]Reassignment
}

type fakeCourses struct {
	chains   map[uuid.UUID][]uuid.UUID
	enrols   []syncEnrolCall
	unenrols []syncUnenrolCall
}

func (c *fakeCourses) CourseCategoryChain(_ context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	chain, ok := c.chains[courseID]
	if !ok {
		return nil, apperr.ErrNotFound
	}
	return chain, nil
}

func (c *fakeCourses) SyncEnrolUsers(_ context.Context, courseID, syncID uuid.UUID, roleSlug string, _ uuid.UUID, userIDs []uuid.UUID) error {
	c.enrols = append(c.enrols, syncEnrolCall{courseID: courseID, syncID: syncID, roleSlug: roleSlug, userIDs: slices.Clone(userIDs)})
	return nil
}

func (c *fakeCourses) SyncUnenrolUsers(_ context.Context, courseID, syncID, _ uuid.UUID, userIDs []uuid.UUID, reassignments map[uuid.UUID]Reassignment) error {
	c.unenrols = append(c.unenrols, syncUnenrolCall{courseID: courseID, syncID: syncID, userIDs: slices.Clone(userIDs), reassignments: reassignments})
	return nil
}

type fixture struct {
	store      *fakeStore
	auth       *fakeAuthorizer
	directory  *fakeDirectory
	categories *fakeCategories
	courses    *fakeCourses
	bus        *eventbus.Bus
	service    *Service
	adminID    uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	bus := eventbus.New(logger)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := bus.Close(ctx); err != nil {
			t.Errorf("close bus: %v", err)
		}
	})
	f := &fixture{
		store:      newFakeStore(),
		auth:       newFakeAuthorizer(),
		directory:  &fakeDirectory{users: map[uuid.UUID]UserInfo{}},
		categories: &fakeCategories{existing: map[uuid.UUID]bool{}, subtrees: map[uuid.UUID][]uuid.UUID{}},
		courses:    &fakeCourses{chains: map[uuid.UUID][]uuid.UUID{}},
		bus:        bus,
		adminID:    uuid.New(),
	}
	f.auth.grant(f.adminID, CapCohortView, rbac.ContextRef{Type: rbac.ContextSystem})
	f.auth.grant(f.adminID, CapCohortManage, rbac.ContextRef{Type: rbac.ContextSystem})
	f.auth.grant(f.adminID, CapCourseEnrollManage, rbac.ContextRef{Type: rbac.ContextSystem})
	f.service = NewService(f.store, f.auth, f.directory, f.categories, f.courses, bus, logger)
	t.Cleanup(f.service.Subscribe(bus))
	return f
}
