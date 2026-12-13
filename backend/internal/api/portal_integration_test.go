package api

// Integration tests of the portal content of the site module. The portal tables
// are global, so the assertions look for this test's own rows only.

import (
	"bytes"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

const (
	announcementsPath = "/api/v1/portal/announcements"
	agendaPath        = "/api/v1/portal/agenda"
)

func compareIDs(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }

// portalIDs lists every item the caller sees at path, of those in mine.
func (it *integration) portalIDs(t *testing.T, token, path, query string, mine ...uuid.UUID) []uuid.UUID {
	t.Helper()
	found := []uuid.UUID{}
	for offset := 0; ; offset += 100 {
		page := decode[struct {
			Items []struct {
				ID uuid.UUID `json:"id"`
			} `json:"items"`
		}](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, token: token,
			path: path + "?limit=100&offset=" + strconv.Itoa(offset) + query,
		}))
		for _, item := range page.Items {
			if slices.Contains(mine, item.ID) {
				found = append(found, item.ID)
			}
		}
		if len(page.Items) < 100 {
			return found
		}
	}
}

func TestIntegrationPortalAnnouncements(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	student := it.member(t, "student")
	it.cleanupExec(t, admin.ID, "DELETE FROM portal_announcements WHERE created_by = $1")

	create := func(body generated.CreatePortalAnnouncementRequest) generated.PortalAnnouncement {
		t.Helper()
		return decode[generated.PortalAnnouncement](t, it.expect(t, http.StatusCreated,
			call{method: http.MethodPost, path: announcementsPath, token: admin.token, body: body}))
	}
	request := generated.CreatePortalAnnouncementRequest{Title: "Term starts", BodyHtml: "<p>Hi</p><script>x()</script>"}
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodPost, path: announcementsPath, body: request})
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: announcementsPath, token: student.token, body: request})

	live := create(request)
	if !live.Published || live.PublishedAt == nil || strings.Contains(live.BodyHtml, "script") {
		t.Fatalf("published announcement = %+v", live)
	}
	no, yes := false, true
	draft := create(generated.CreatePortalAnnouncementRequest{Title: "Draft", BodyHtml: "<p>later</p>", Published: &no})
	if draft.Published || draft.PublishedAt != nil {
		t.Fatalf("draft = %+v", draft)
	}

	sees := func(who, token, query string, want ...uuid.UUID) {
		t.Helper()
		got := it.portalIDs(t, token, announcementsPath, query, live.Id, draft.Id)
		slices.SortFunc(got, compareIDs)
		slices.SortFunc(want, compareIDs)
		if !slices.Equal(got, want) {
			t.Errorf("%s%s sees %v, want %v", who, query, got, want)
		}
	}
	for _, query := range []string{"", "&include_unpublished=true"} {
		sees("anonymous", "", query, live.Id)
		sees("student", student.token, query, live.Id)
	}
	sees("admin", admin.token, "", live.Id)
	sees("admin", admin.token, "&include_unpublished=true", live.Id, draft.Id)

	item := func(id uuid.UUID) string { return announcementsPath + "/" + id.String() }
	change := generated.UpdatePortalAnnouncementRequest{Published: &yes}
	it.expect(t, http.StatusForbidden, call{method: http.MethodPatch, path: item(draft.Id), token: student.token, body: change})
	published := decode[generated.PortalAnnouncement](t, it.expect(t, http.StatusOK,
		call{method: http.MethodPatch, path: item(draft.Id), token: admin.token, body: change}))
	if published.PublishedAt == nil || published.Title != "Draft" {
		t.Fatalf("published draft = %+v", published)
	}
	sees("anonymous", "", "", live.Id, draft.Id)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: item(draft.Id), token: admin.token,
		body: generated.UpdatePortalAnnouncementRequest{Published: &no},
	})
	sees("anonymous", "", "", live.Id)

	it.expect(t, http.StatusForbidden, call{method: http.MethodDelete, path: item(live.Id), token: student.token})
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: item(live.Id), token: admin.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodDelete, path: item(live.Id), token: admin.token})
	sees("admin", admin.token, "&include_unpublished=true", draft.Id)
}

func TestIntegrationPortalAgenda(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	student := it.member(t, "student")
	it.cleanupExec(t, admin.ID, "DELETE FROM portal_agenda_items WHERE created_by = $1")

	create := func(body generated.CreatePortalAgendaItemRequest) generated.PortalAgendaItem {
		t.Helper()
		return decode[generated.PortalAgendaItem](t, it.expect(t, http.StatusCreated,
			call{method: http.MethodPost, path: agendaPath, token: admin.token, body: body}))
	}
	now := time.Now().UTC().Truncate(time.Second)
	before, after := now.Add(-time.Hour), now.Add(48*time.Hour)
	no := false

	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: agendaPath, token: student.token,
		body: generated.CreatePortalAgendaItemRequest{Title: "x", StartsAt: now},
	})
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: agendaPath, token: admin.token,
		body: generated.CreatePortalAgendaItemRequest{Title: "Backwards", StartsAt: now, EndsAt: &before},
	})

	past := create(generated.CreatePortalAgendaItemRequest{Title: "Past", StartsAt: now.Add(-72 * time.Hour)})
	next := create(generated.CreatePortalAgendaItemRequest{Title: "Next", StartsAt: now.Add(24 * time.Hour), EndsAt: &after})
	draft := create(generated.CreatePortalAgendaItemRequest{Title: "Draft", StartsAt: now.Add(72 * time.Hour), Published: &no})
	mine := []uuid.UUID{past.Id, next.Id, draft.Id}

	sees := func(token, query string, want ...uuid.UUID) {
		t.Helper()
		if got := it.portalIDs(t, token, agendaPath, query, mine...); !slices.Equal(got, want) {
			t.Errorf("%q sees %v, want %v", query, got, want)
		}
	}
	for _, token := range []string{"", student.token} {
		sees(token, "&include_unpublished=true", past.Id, next.Id)
		sees(token, "&upcoming=true", next.Id)
	}
	sees(admin.token, "&include_unpublished=true", past.Id, next.Id, draft.Id)

	item := agendaPath + "/" + next.Id.String()
	// The range holds for a partial update too.
	tooLate := after.Add(time.Hour)
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: item, token: admin.token,
		body: generated.UpdatePortalAgendaItemRequest{StartsAt: &tooLate},
	})
	cleared := decode[generated.PortalAgendaItem](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: item, token: admin.token,
		body: generated.UpdatePortalAgendaItemRequest{EndsAt: nullable.NewNullNullable[time.Time]()},
	}))
	if cleared.EndsAt != nil || cleared.Title != "Next" {
		t.Fatalf("cleared end = %+v", cleared)
	}

	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: item, token: admin.token})
	sees("", "", past.Id)
}
