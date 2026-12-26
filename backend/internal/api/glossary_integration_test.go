package api

// Integration tests of the glossary module (M7-01 Wave 2A) on the harness of
// iam_integration_test.go.

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/glossary"
)

func glossaryPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/glossaries", id.String()}, rest...), "/")
}

func (it *integration) newGlossary(t *testing.T, c classroom, body generated.CreateGlossaryRequest) generated.Glossary {
	t.Helper()
	if body.Title == "" {
		body.Title = "Glosarium Biologi"
	}
	return decode[generated.Glossary](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "glossaries"),
		token: c.teacher.token, body: body,
	}))
}

func entryCall(token string, glossaryID uuid.UUID, concept, definition string, aliases ...string) call {
	return call{
		method: http.MethodPost, path: glossaryPath(glossaryID, "entries"), token: token,
		body: generated.GlossaryEntryInput{Concept: concept, DefinitionHtml: definition, Aliases: &aliases},
	}
}

func (it *integration) newEntry(t *testing.T, c call) generated.GlossaryEntry {
	t.Helper()
	return decode[generated.GlossaryEntry](t, it.expect(t, http.StatusCreated, c))
}

// concepts lists the concepts a search finds, in order.
func (it *integration) concepts(t *testing.T, token string, glossaryID uuid.UUID, search url.Values) []string {
	t.Helper()
	page := decode[generated.GlossaryEntryPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: glossaryPath(glossaryID, "entries") + "?" + search.Encode(), token: token,
	}))
	found := make([]string, len(page.Items))
	for i, item := range page.Items {
		found[i] = item.Concept
	}
	if !search.Has("limit") && page.Total != len(found) {
		t.Errorf("total = %d with %d entries", page.Total, len(found))
	}
	return found
}

func TestIntegrationGlossaryApproval(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)

	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "glossaries"),
		token: c.student.token, body: generated.CreateGlossaryRequest{Title: "x"},
	})
	created := it.newGlossary(t, c, generated.CreateGlossaryRequest{})
	id := created.Activity.Id
	if created.Activity.Kind != generated.ActivityKindGlossary || !created.RequireApproval || !created.AllowStudentEntries ||
		created.AllowDuplicateConcepts || !created.CanAddEntry || !created.CanManage {
		t.Fatalf("created = %+v", created)
	}
	it.requireSubmit(t, c, id)
	events := it.events(glossary.EventEntrySubmitted, glossary.EventEntryApproved)

	// What a teacher writes is approved at once.
	byTeacher := it.newEntry(t, entryCall(c.teacher.token, id, "Mitosis", "<p>Pembelahan sel</p>"))
	if byTeacher.Status != generated.GlossaryEntryStatusApproved || byTeacher.ApprovedAt == nil {
		t.Errorf("entry of a teacher = %+v", byTeacher)
	}
	if event, ok := nextEvent(t, events).(glossary.EntrySubmitted); !ok || event.Status != glossary.StatusApproved {
		t.Errorf("event = %+v", event)
	}

	// What a participant writes waits, and only they and the teacher see it.
	pending := it.newEntry(t, entryCall(c.student.token, id, "Meiosis", `<p onclick="x()">Reduksi</p><script>alert(1)</script>`, "Pembelahan reduksi"))
	if pending.Status != generated.GlossaryEntryStatusPending || pending.ApprovedAt != nil || !pending.CanEdit || pending.CanApprove {
		t.Errorf("entry of a participant = %+v", pending)
	}
	if pending.DefinitionHtml != "<p>Reduksi</p>" {
		t.Errorf("definition_html = %q, want it sanitized", pending.DefinitionHtml)
	}
	if event, ok := nextEvent(t, events).(glossary.EntrySubmitted); !ok || event.Status != glossary.StatusPending || event.AuthorID != c.student.ID {
		t.Errorf("event = %+v", event)
	}
	entryPath := glossaryPath(id, "entries", pending.Id.String())
	get := func(token string) call { return call{method: http.MethodGet, path: entryPath, token: token} }
	for name, reader := range map[string]struct {
		token   string
		sees    []string
		pending int
		status  int
	}{
		"teacher":   {c.teacher.token, []string{"Meiosis", "Mitosis"}, 1, http.StatusOK},
		"author":    {c.student.token, []string{"Meiosis", "Mitosis"}, 1, http.StatusOK},
		"classmate": {classmate.token, []string{"Mitosis"}, 0, http.StatusNotFound},
	} {
		if got := it.concepts(t, reader.token, id, nil); !slices.Equal(got, reader.sees) {
			t.Errorf("%s sees %v, want %v", name, got, reader.sees)
		}
		detail := decode[generated.Glossary](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: glossaryPath(id), token: reader.token}))
		if detail.PendingCount != reader.pending || detail.EntryCount != 1 {
			t.Errorf("%s: %d entries and %d pending", name, detail.EntryCount, detail.PendingCount)
		}
		it.expect(t, reader.status, get(reader.token))
	}
	if got := it.concepts(t, c.teacher.token, id, url.Values{"status": {"pending"}}); !slices.Equal(got, []string{"Meiosis"}) {
		t.Errorf("approval queue = %v", got)
	}

	// An entry that waits does not complete the activity, and only a teacher
	// decides on it. To a classmate it does not exist.
	decide := func(token, decision string) call {
		return call{method: http.MethodPost, path: entryPath + "/" + decision, token: token}
	}
	for _, decision := range []string{"approve", "reject"} {
		it.expect(t, http.StatusForbidden, decide(c.student.token, decision))
		it.expect(t, http.StatusNotFound, decide(classmate.token, decision))
	}
	if n := it.countRows(t, "SELECT COUNT(*) FROM activity_completions WHERE activity_id = $1 AND user_id = $2 AND status = 'completed'", id, c.student.ID); n != 0 {
		t.Error("an entry that waits for approval completes the activity")
	}
	approved := decode[generated.GlossaryEntry](t, it.expect(t, http.StatusOK, decide(c.teacher.token, "approve")))
	if approved.Status != generated.GlossaryEntryStatusApproved || approved.ApprovedAt == nil || approved.CanApprove {
		t.Errorf("approved = %+v", approved)
	}
	if event, ok := nextEvent(t, events).(glossary.EntryApproved); !ok || event.AuthorID != c.student.ID || event.EntryID != pending.Id {
		t.Errorf("event = %+v", event)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)
	wantCode(t, it.expect(t, http.StatusConflict, decide(c.teacher.token, "approve")), glossary.CodeNotPending)
	wantCode(t, it.expect(t, http.StatusConflict, decide(c.teacher.token, "reject")), glossary.CodeNotPending)
	it.expect(t, http.StatusOK, get(classmate.token))

	// A change by its author needs approval again; one by a teacher does not.
	put := func(token, concept string) call {
		return call{
			method: http.MethodPut, path: entryPath, token: token,
			body: generated.GlossaryEntryInput{Concept: concept, DefinitionHtml: "<p>Baru</p>"},
		}
	}
	it.expect(t, http.StatusForbidden, put(classmate.token, "Meiosis"))
	if got := decode[generated.GlossaryEntry](t, it.expect(t, http.StatusOK, put(c.teacher.token, "Meiosis I"))); got.Status != generated.GlossaryEntryStatusApproved {
		t.Errorf("after a change by a teacher = %+v", got)
	}
	if got := decode[generated.GlossaryEntry](t, it.expect(t, http.StatusOK, put(c.student.token, "Meiosis II"))); got.Status != generated.GlossaryEntryStatusPending || got.ApprovedAt != nil {
		t.Errorf("after a change by its author = %+v", got)
	}

	// Rejecting deletes the entry.
	it.expect(t, http.StatusNoContent, decide(c.teacher.token, "reject"))
	it.expect(t, http.StatusNotFound, get(c.student.token))
	assertNoEvent(t, events)
}

func TestIntegrationGlossarySearch(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newGlossary(t, c, generated.CreateGlossaryRequest{}).Activity.Id
	for _, entry := range []call{
		entryCall(c.teacher.token, id, "Fotosintesis", "<p>Mengubah <strong>cahaya</strong> menjadi energi</p>", "Asimilasi karbon"),
		entryCall(c.teacher.token, id, "algoritma", "<p>Langkah terurut</p>", "Algorithm"),
		entryCall(c.teacher.token, id, "Array", "<p>Kumpulan data 100% berurutan</p>"),
		entryCall(c.teacher.token, id, "3NF", "<p>Bentuk normal ketiga</p>"),
		entryCall(c.teacher.token, id, "Éclair", "<p>R&amp;D kue</p>"),
	} {
		it.newEntry(t, entry)
	}
	it.newEntry(t, entryCall(c.student.token, id, "Bakteri", "<p>Mikroorganisme cahaya</p>"))

	for name, tt := range map[string]struct {
		search url.Values
		want   []string
	}{
		"concept, any case":      {url.Values{"q": {"FOTO"}}, []string{"Fotosintesis"}},
		"alias":                  {url.Values{"q": {"asimilasi"}}, []string{"Fotosintesis"}},
		"alias, part of it":      {url.Values{"q": {"rithm"}}, []string{"algoritma"}},
		"definition":             {url.Values{"q": {"cahaya menjadi"}}, []string{"Fotosintesis"}},
		"not the markup":         {url.Values{"q": {"strong"}}, []string{}},
		"decoded entity":         {url.Values{"q": {"r&d"}}, []string{"Éclair"}},
		"wildcards are plain":    {url.Values{"q": {"100%"}}, []string{"Array"}},
		"underscore is plain":    {url.Values{"q": {"_"}}, []string{}},
		"letter, any case":       {url.Values{"letter": {"A"}}, []string{"algoritma", "Array"}},
		"other letters":          {url.Values{"letter": {"#"}}, []string{"3NF", "Éclair"}},
		"letter and words":       {url.Values{"letter": {"A"}, "q": {"data"}}, []string{"Array"}},
		"pending of someone":     {url.Values{"letter": {"B"}}, []string{}},
		"pending in a search":    {url.Values{"q": {"mikroorganisme"}}, []string{}},
		"pending status, others": {url.Values{"status": {"pending"}}, []string{}},
	} {
		got := it.concepts(t, c.admin.token, id, tt.search)
		if strings.HasPrefix(name, "pending") {
			got = it.concepts(t, it.enrolStudent(t, c).token, id, tt.search)
		}
		slices.Sort(got)
		slices.Sort(tt.want)
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: found %v, want %v", name, got, tt.want)
		}
	}

	// Pages follow the alphabet without regard to case.
	var paged []string
	for _, offset := range []string{"0", "2", "4"} {
		paged = append(paged, it.concepts(t, c.student.token, id, url.Values{"limit": {"2"}, "offset": {offset}})...)
	}
	if want := it.concepts(t, c.student.token, id, nil); len(paged) != 6 || !slices.Equal(paged, want) {
		t.Errorf("pages = %v, want %v", paged, want)
	}
	if a, f := slices.Index(paged, "algoritma"), slices.Index(paged, "Fotosintesis"); a > f {
		t.Errorf("order = %v", paged)
	}
	for _, invalid := range []string{"letter=a", "letter=AB", "status=rejected", "limit=101", "offset=-1", "q=" + strings.Repeat("a", 201)} {
		it.expect(t, http.StatusBadRequest, call{
			method: http.MethodGet, path: glossaryPath(id, "entries") + "?" + invalid, token: c.student.token,
		})
	}
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: glossaryPath(id, "entries"), token: c.outsider.token})
}

func TestIntegrationGlossaryRulesAndSectionGuard(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)
	id := it.newGlossary(t, c, generated.CreateGlossaryRequest{RequireApproval: refOf(false)}).Activity.Id
	it.requireSubmit(t, c, id)

	// Without approval an entry is there at once and completes the activity.
	entry := it.newEntry(t, entryCall(c.student.token, id, "Atom", "<p>Partikel</p>"))
	if entry.Status != generated.GlossaryEntryStatusApproved || entry.Author == nil || entry.Author.Id != c.student.ID {
		t.Errorf("entry = %+v", entry)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)

	// A concept is taken whatever its case, by a change as well.
	wantCode(t, it.expect(t, http.StatusConflict, entryCall(classmate.token, id, " aTOM ", "<p>x</p>")), glossary.CodeConceptExists)
	other := it.newEntry(t, entryCall(classmate.token, id, "Ion", "<p>Bermuatan</p>"))
	put := func(token string, entryID uuid.UUID, concept string) call {
		return call{
			method: http.MethodPut, path: glossaryPath(id, "entries", entryID.String()), token: token,
			body: generated.GlossaryEntryInput{Concept: concept, DefinitionHtml: "<p>y</p>"},
		}
	}
	wantCode(t, it.expect(t, http.StatusConflict, put(classmate.token, other.Id, "ATOM")), glossary.CodeConceptExists)
	it.expect(t, http.StatusOK, put(classmate.token, other.Id, "ION"))
	it.expect(t, http.StatusForbidden, put(classmate.token, entry.Id, "Atom"))

	settings := func(body generated.UpdateGlossaryRequest) call {
		return call{method: http.MethodPatch, path: glossaryPath(id), token: c.teacher.token, body: body}
	}
	denied := settings(generated.UpdateGlossaryRequest{AllowDuplicateConcepts: refOf(true)})
	denied.token = c.student.token
	it.expect(t, http.StatusForbidden, denied)
	it.expect(t, http.StatusOK, settings(generated.UpdateGlossaryRequest{AllowDuplicateConcepts: refOf(true)}))
	it.newEntry(t, entryCall(classmate.token, id, "Atom", "<p>Lagi</p>"))

	// Once entries are for staff, participants change nothing, their own included.
	it.expect(t, http.StatusOK, settings(generated.UpdateGlossaryRequest{AllowStudentEntries: refOf(false), Title: refOf("Istilah")}))
	remove := func(token string, entryID uuid.UUID) call {
		return call{method: http.MethodDelete, path: glossaryPath(id, "entries", entryID.String()), token: token}
	}
	for _, refused := range []call{
		entryCall(c.student.token, id, "Molekul", "<p>x</p>"), put(c.student.token, entry.Id, "Atom"), remove(c.student.token, entry.Id),
	} {
		wantCode(t, it.expect(t, http.StatusForbidden, refused), glossary.CodeEntriesByStaff)
	}
	detail := decode[generated.Glossary](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: glossaryPath(id), token: c.student.token}))
	if detail.CanAddEntry || detail.Activity.Title != "Istilah" || detail.EntryCount != 3 {
		t.Errorf("detail = %+v", detail)
	}
	it.expect(t, http.StatusNoContent, remove(c.teacher.token, other.Id))
	it.expect(t, http.StatusOK, settings(generated.UpdateGlossaryRequest{AllowStudentEntries: refOf(true)}))
	it.expect(t, http.StatusForbidden, remove(classmate.token, entry.Id))
	it.expect(t, http.StatusNoContent, remove(c.student.token, entry.Id))

	// An entry belongs to its own glossary only.
	elsewhere := it.newGlossary(t, c, generated.CreateGlossaryRequest{Title: "Lain"}).Activity.Id
	left := it.newEntry(t, entryCall(c.teacher.token, elsewhere, "Sel", "<p>x</p>"))
	it.expect(t, http.StatusNotFound, remove(c.teacher.token, left.Id))

	// A section with a live glossary stays; deleting the glossary keeps its entries.
	section := call{method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token}
	wantCode(t, it.expect(t, http.StatusConflict, section), course.CodeSectionNotEmpty)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(elsewhere), token: c.teacher.token})
	wantCode(t, it.expect(t, http.StatusConflict, section), course.CodeSectionNotEmpty)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	it.expect(t, http.StatusNoContent, section)
	if n := it.countRows(t, "SELECT COUNT(*) FROM glossary_entries WHERE activity_id = $1", elsewhere); n != 1 {
		t.Errorf("%d entries are left, want 1", n)
	}
}

// Of many entries with one concept at once, exactly one is stored.
func TestIntegrationGlossaryConcurrentConcept(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newGlossary(t, c, generated.CreateGlossaryRequest{}).Activity.Id

	const attempts = 6
	start := make(chan struct{})
	var stored, refused atomic.Int32
	var wg sync.WaitGroup
	for range attempts {
		wg.Go(func() {
			<-start
			result, err := it.send(t.Context(), entryCall(c.student.token, id, "Kloroplas", "<p>x</p>"))
			switch {
			case err != nil:
				t.Errorf("send: %v", err)
			case result.status == http.StatusCreated:
				stored.Add(1)
			case result.status == http.StatusConflict:
				wantCode(t, result, glossary.CodeConceptExists)
				refused.Add(1)
			default:
				t.Errorf("status %d: %s", result.status, result.body)
			}
		})
	}
	close(start)
	wg.Wait()
	if stored.Load() != 1 || refused.Load() != attempts-1 {
		t.Errorf("stored %d and refused %d, want 1 and %d", stored.Load(), refused.Load(), attempts-1)
	}
}

func TestIntegrationGlossaryViewCompletion(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newGlossary(t, c, generated.CreateGlossaryRequest{}).Activity.Id
	it.requireSubmit(t, c, id)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionRulePath(id), token: c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{Mode: generated.CompletionRuleModeAuto, RequireView: refOf(true)},
	})
	if result, err := it.send(t.Context(), call{method: http.MethodPost, path: activityViewPath(id), token: c.student.token}); err != nil || result.status >= http.StatusBadRequest {
		t.Fatalf("record view = %d %s (%v)", result.status, result.body, err)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)
}
