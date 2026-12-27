package api

// Integration tests of the wiki module (M7-01 Wave 2B).

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/wiki"
)

func wikiPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/wikis", id.String()}, rest...), "/")
}

func (it *integration) newWiki(t *testing.T, c classroom, body generated.CreateWikiRequest) generated.Wiki {
	t.Helper()
	if body.Title == "" {
		body.Title = "Wiki Mata Kuliah"
	}
	return decode[generated.Wiki](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "wikis"),
		token:  c.teacher.token,
		body:   body,
	}))
}

func TestIntegrationWikiPagesSanitizeConcurrencyAndRevert(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)

	// Student cannot create wiki.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "wikis"),
		token:  c.student.token,
		body:   generated.CreateWikiRequest{Title: "Unauthorized"},
	})

	created := it.newWiki(t, c, generated.CreateWikiRequest{FirstPageTitle: refOf("Beranda Wiki")})
	id := created.Activity.Id
	if created.Activity.Kind != generated.ActivityKindWiki || created.FirstPageTitle != "Beranda Wiki" || created.PageCount != 1 || len(created.Pages) != 1 || !created.Pages[0].IsHome {
		t.Fatalf("created = %+v", created)
	}
	homeID := created.HomePageId
	it.requireSubmit(t, c, id)
	events := it.events(wiki.EventPageSaved)

	// Initial home page is immediately readable at version 1.
	home := decode[generated.WikiPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: wikiPath(id, "pages", homeID.String()), token: c.student.token,
	}))
	if home.CurrentVersionNumber != 1 || !home.IsHome || !home.CanEdit || home.CanDelete {
		t.Fatalf("home = %+v", home)
	}

	// Student edits home page -> HTML sanitized, version becomes 2, triggers completion event.
	v2 := decode[generated.WikiPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: wikiPath(id, "pages", homeID.String()), token: c.student.token,
		body: generated.UpdateWikiPageRequest{
			Title:           "Beranda Wiki",
			ContentHtml:     `<h2>Pengantar</h2><p onclick="x()">Materi awal</p><script>alert(1)</script>`,
			EditSummary:     refOf("Isi beranda pertama"),
			ExpectedVersion: 1,
		},
	}))
	if v2.CurrentVersionNumber != 2 || strings.Contains(v2.ContentHtml, "script") || strings.Contains(v2.ContentHtml, "onclick") || !strings.Contains(v2.ContentHtml, "Materi awal") {
		t.Fatalf("v2 = %+v", v2)
	}
	if ev, ok := nextEvent(t, events).(wiki.PageSaved); !ok || ev.AuthorID != c.student.ID || ev.VersionNumber != 2 {
		t.Fatalf("event = %+v", ev)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)

	// Stale expected_version returns 409 wiki_version_conflict.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPut, path: wikiPath(id, "pages", homeID.String()), token: classmate.token,
		body: generated.UpdateWikiPageRequest{
			Title: "Beranda Wiki", ContentHtml: "<p>Timpaan basi</p>", ExpectedVersion: 1,
		},
	}), wiki.CodeVersionConflict)

	// Concurrent edits at expected_version=2: exact 1 succeeds (v3), all others get 409 conflict.
	const racers = 5
	start := make(chan struct{})
	var wins, conflicts atomic.Int32
	var wg sync.WaitGroup
	for range racers {
		wg.Go(func() {
			<-start
			res, err := it.send(t.Context(), call{
				method: http.MethodPut, path: wikiPath(id, "pages", homeID.String()), token: classmate.token,
				body: generated.UpdateWikiPageRequest{
					Title: "Beranda Wiki", ContentHtml: "<p>Revisi serentak</p>", EditSummary: refOf("Revisi v3"), ExpectedVersion: 2,
				},
			})
			switch {
			case err != nil:
				t.Errorf("send: %v", err)
			case res.status == http.StatusOK:
				wins.Add(1)
			case res.status == http.StatusConflict:
				wantCode(t, res, wiki.CodeVersionConflict)
				conflicts.Add(1)
			default:
				t.Errorf("unexpected status %d: %s", res.status, res.body)
			}
		})
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 || conflicts.Load() != racers-1 {
		t.Fatalf("wins=%d conflicts=%d, want 1 and %d", wins.Load(), conflicts.Load(), racers-1)
	}

	// List versions and fetch version 2 detail.
	versions := decode[generated.WikiPageVersionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: wikiPath(id, "pages", homeID.String(), "versions"), token: c.student.token,
	}))
	if len(versions.Items) != 3 || versions.Items[0].VersionNumber != 3 || versions.Items[2].VersionNumber != 1 {
		t.Fatalf("versions = %+v", versions.Items)
	}
	v2Detail := decode[generated.WikiPageVersionDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: wikiPath(id, "pages", homeID.String(), "versions", "2"), token: c.student.token,
	}))
	if v2Detail.VersionNumber != 2 || !strings.Contains(v2Detail.ContentHtml, "Materi awal") {
		t.Fatalf("v2Detail = %+v", v2Detail)
	}

	// Revert to version 2 creates version 4 without deleting history.
	reverted := decode[generated.WikiPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: wikiPath(id, "pages", homeID.String(), "versions", "2", "revert"), token: c.teacher.token,
		body: generated.RevertWikiPageRequest{ExpectedVersion: refOf(3)},
	}))
	if reverted.CurrentVersionNumber != 4 || reverted.ContentHtml != v2Detail.ContentHtml || !strings.Contains(reverted.EditSummary, "2") {
		t.Fatalf("reverted = %+v", reverted)
	}
	afterRevert := decode[generated.WikiPageVersionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: wikiPath(id, "pages", homeID.String(), "versions"), token: c.teacher.token,
	}))
	if len(afterRevert.Items) != 4 {
		t.Fatalf("history len after revert = %d, want 4", len(afterRevert.Items))
	}
	// Reverting to current version is refused.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: wikiPath(id, "pages", homeID.String(), "versions", "4", "revert"), token: c.teacher.token,
	}), wiki.CodeAlreadyCurrent)
}

func TestIntegrationWikiLockingDeletionAndSectionGuard(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	created := it.newWiki(t, c, generated.CreateWikiRequest{})
	id := created.Activity.Id
	homeID := created.HomePageId

	// Create a second page; duplicate slug refused.
	page2 := decode[generated.WikiPage](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: wikiPath(id, "pages"), token: c.student.token,
		body: generated.CreateWikiPageRequest{Title: "Panduan Praktikum", ContentHtml: "<p>Langkah 1</p>"},
	}))
	if page2.Slug != "panduan-praktikum" || page2.IsHome {
		t.Fatalf("page2 = %+v", page2)
	}
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: wikiPath(id, "pages"), token: c.student.token,
		body: generated.CreateWikiPageRequest{Title: "Panduan Praktikum", ContentHtml: "<p>Duplikat</p>"},
	}), wiki.CodeSlugExists)

	// Student cannot lock page or delete page.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPatch, path: wikiPath(id, "pages", page2.Id.String(), "lock"), token: c.student.token,
		body: generated.SetWikiPageLockRequest{Locked: true},
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodDelete, path: wikiPath(id, "pages", page2.Id.String()), token: c.student.token,
	})

	// Teacher locks page2 -> student blocked from editing page2, still can edit unlocked home page.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: wikiPath(id, "pages", page2.Id.String(), "lock"), token: c.teacher.token,
		body: generated.SetWikiPageLockRequest{Locked: true},
	})
	wantCode(t, it.expect(t, http.StatusForbidden, call{
		method: http.MethodPut, path: wikiPath(id, "pages", page2.Id.String()), token: c.student.token,
		body: generated.UpdateWikiPageRequest{Title: "Panduan", ContentHtml: "<p>Blocked</p>", ExpectedVersion: 1},
	}), wiki.CodePageLocked)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: wikiPath(id, "pages", homeID.String()), token: c.student.token,
		body: generated.UpdateWikiPageRequest{Title: "Home", ContentHtml: "<p>Allowed</p>", ExpectedVersion: 1},
	})

	// Teacher locks whole wiki -> student cannot create or edit any page, teacher still can.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: wikiPath(id), token: c.teacher.token,
		body: generated.UpdateWikiRequest{Locked: refOf(true)},
	})
	wantCode(t, it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: wikiPath(id, "pages"), token: c.student.token,
		body: generated.CreateWikiPageRequest{Title: "Baru", ContentHtml: "<p>Blocked</p>"},
	}), wiki.CodeWikiLocked)
	wantCode(t, it.expect(t, http.StatusForbidden, call{
		method: http.MethodPut, path: wikiPath(id, "pages", homeID.String()), token: c.student.token,
		body: generated.UpdateWikiPageRequest{Title: "Home", ContentHtml: "<p>Blocked</p>", ExpectedVersion: 2},
	}), wiki.CodeWikiLocked)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: wikiPath(id, "pages", page2.Id.String()), token: c.teacher.token,
		body: generated.UpdateWikiPageRequest{Title: "Panduan Praktikum", ContentHtml: "<p>Revisi pengajar</p>", ExpectedVersion: 1},
	})

	// Home page cannot be deleted; non-home page can be deleted by teacher.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: wikiPath(id, "pages", homeID.String()), token: c.teacher.token,
	}), wiki.CodeHomePageProtected)
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: wikiPath(id, "pages", page2.Id.String()), token: c.teacher.token,
	})
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodGet, path: wikiPath(id, "pages", page2.Id.String()), token: c.teacher.token,
	})

	// Outsider is forbidden.
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: wikiPath(id), token: c.outsider.token})

	// Section deletion guardrail protects live wiki, and soft-deleting wiki keeps pages/versions until purge.
	sectionDel := call{method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token}
	wantCode(t, it.expect(t, http.StatusConflict, sectionDel), course.CodeSectionNotEmpty)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	it.expect(t, http.StatusNoContent, sectionDel)
	if n := it.countRows(t, "SELECT COUNT(*) FROM wiki_pages WHERE activity_id = $1", id); n != 1 {
		t.Errorf("wiki pages kept after soft delete = %d, want 1", n)
	}
}

func TestIntegrationWikiViewCompletion(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newWiki(t, c, generated.CreateWikiRequest{}).Activity.Id
	it.requireSubmit(t, c, id)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionRulePath(id), token: c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{Mode: generated.CompletionRuleModeAuto, RequireView: refOf(true)},
	})
	if res, err := it.send(t.Context(), call{method: http.MethodPost, path: activityViewPath(id), token: c.student.token}); err != nil || res.status >= http.StatusBadRequest {
		t.Fatalf("record view = %d %s (%v)", res.status, res.body, err)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)
}
