package iam

import (
	"context"
	"testing"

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
