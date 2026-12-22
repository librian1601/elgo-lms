package iam

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

func TestListUserSummariesHonoursEmailVisibility(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	teacher := uuid.New()
	people := map[string]uuid.UUID{}
	for _, visibility := range []string{EmailVisibleToCourseParticipants, EmailVisibleToEveryone, EmailHidden} {
		id := uuid.New()
		people[visibility] = id
		f.store.users[id] = User{
			ID: id, Email: visibility + "@example.com", Username: "u" + id.String()[:8],
			AuthMethod: AuthManual, EmailVisibility: visibility,
		}
	}
	ids := []uuid.UUID{people[EmailVisibleToCourseParticipants], people[EmailVisibleToEveryone], people[EmailHidden], uuid.New()}

	emails := func(ctx context.Context) map[uuid.UUID]string {
		t.Helper()
		summaries, err := f.service.ListUserSummaries(ctx, ids)
		if err != nil {
			t.Fatalf("ListUserSummaries: %v", err)
		}
		got := map[uuid.UUID]string{}
		for _, summary := range summaries {
			got[summary.ID] = summary.Email
		}
		return got
	}

	for _, tt := range []struct {
		name       string
		ctx        context.Context
		seesHidden bool
	}{
		{"course staff", authctx.WithUserID(t.Context(), teacher), false},
		{"no caller", t.Context(), false},
		{"user directory reader", authctx.WithUserID(t.Context(), f.adminID), true},
		{"the user", authctx.WithUserID(t.Context(), people[EmailHidden]), true},
	} {
		got := emails(tt.ctx)
		if len(got) != 3 {
			t.Fatalf("%s: %d summaries, want the 3 that exist", tt.name, len(got))
		}
		if got[people[EmailVisibleToCourseParticipants]] == "" || got[people[EmailVisibleToEveryone]] == "" {
			t.Errorf("%s: a shared email was left out: %v", tt.name, got)
		}
		if hidden := got[people[EmailHidden]]; (hidden != "") != tt.seesHidden {
			t.Errorf("%s: hidden email = %q, want shown %v", tt.name, hidden, tt.seesHidden)
		}
	}
}

func TestSearchActiveUserSummariesEmailVisibility(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	teacher := uuid.New()

	everyoneID, coursePartID, hiddenID, suspendedID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	// Registrations that are not complete are never found.
	verifiedAt := time.Now()
	for _, incomplete := range []User{
		{Username: "cand_unverified", ApprovalStatus: ApprovalApproved},
		{Username: "cand_pending", ApprovalStatus: ApprovalPending, EmailVerifiedAt: &verifiedAt},
	} {
		incomplete.ID, incomplete.AuthMethod, incomplete.FullName = uuid.New(), AuthEmail, "Cand Incomplete"
		incomplete.EmailVisibility = EmailVisibleToEveryone
		f.store.users[incomplete.ID] = incomplete
	}
	f.store.users[everyoneID] = User{
		ID: everyoneID, Email: "pub-match@example.com", Username: "cand_pub", FullName: "Cand Public",
		AuthMethod: AuthManual, EmailVisibility: EmailVisibleToEveryone,
		EmailVerifiedAt: &verifiedAt, ApprovalStatus: ApprovalApproved,
	}
	f.store.users[coursePartID] = User{
		ID: coursePartID, Email: "priv-match@example.com", Username: "cand_cp", FullName: "Cand CoursePart",
		AuthMethod: AuthManual, EmailVisibility: EmailVisibleToCourseParticipants,
		EmailVerifiedAt: &verifiedAt, ApprovalStatus: ApprovalApproved,
	}
	f.store.users[hiddenID] = User{
		ID: hiddenID, Email: "hid-match@example.com", Username: "cand_hid", FullName: "Cand Hidden",
		AuthMethod: AuthManual, EmailVisibility: EmailHidden,
		EmailVerifiedAt: &verifiedAt, ApprovalStatus: ApprovalApproved,
	}
	f.store.users[suspendedID] = User{
		ID: suspendedID, Email: "cand_susp@example.com", Username: "cand_susp", FullName: "Cand Suspended",
		AuthMethod: AuthManual, Suspended: true, EmailVisibility: EmailVisibleToEveryone,
		EmailVerifiedAt: &verifiedAt, ApprovalStatus: ApprovalApproved,
	}

	// Non-admin teacher searching by name sees active candidates, but ONLY 'everyone' email.
	teacherCtx := authctx.WithUserID(t.Context(), teacher)
	got, total, err := f.service.SearchActiveUserSummaries(teacherCtx, "cand", nil, 20, 0)
	if err != nil || total != 3 || len(got) != 3 {
		t.Fatalf("teacher search by name = %+v (total=%d), err=%v", got, total, err)
	}
	byID := map[uuid.UUID]UserSummary{}
	for _, u := range got {
		byID[u.ID] = u
	}
	if byID[everyoneID].Email != "pub-match@example.com" || byID[coursePartID].Email != "" || byID[hiddenID].Email != "" {
		t.Errorf("teacher emails = %+v", byID)
	}

	// Teacher cannot probe hidden/course_participants emails via q.
	probed, _, err := f.service.SearchActiveUserSummaries(teacherCtx, "priv-match", nil, 20, 0)
	if err != nil || len(probed) != 0 {
		t.Errorf("teacher probed course_participants email = %+v, err=%v", probed, err)
	}
	probedHid, _, err := f.service.SearchActiveUserSummaries(teacherCtx, "hid-match", nil, 20, 0)
	if err != nil || len(probedHid) != 0 {
		t.Errorf("teacher probed hidden email = %+v, err=%v", probedHid, err)
	}

	// Admin with user:read sees all emails and can search by them.
	adminCtx := authctx.WithUserID(t.Context(), f.adminID)
	adminGot, _, err := f.service.SearchActiveUserSummaries(adminCtx, "hid-match", nil, 20, 0)
	if err != nil || len(adminGot) != 1 || adminGot[0].Email != "hid-match@example.com" {
		t.Errorf("admin search hidden email = %+v, err=%v", adminGot, err)
	}
}
