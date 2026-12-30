package api

// Integration tests for M7-10: the order of sections and activities in the
// syllabus, moving an activity across sections, and what concurrent moves leave
// behind.

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
)

func moveActivityCall(token string, activityID, sectionID uuid.UUID, position int) call {
	return call{
		method: http.MethodPost, path: activityPath(activityID) + "/move", token: token,
		body: generated.MoveActivityRequest{TargetSectionId: sectionID, TargetPosition: position},
	}
}

func (it *integration) moveActivity(t *testing.T, token string, activityID, sectionID uuid.UUID, position int) generated.Activity {
	t.Helper()
	return decode[generated.Activity](t, it.expect(t, http.StatusOK, moveActivityCall(token, activityID, sectionID, position)))
}

// sectionOrder reads the live activities of a section from the database and
// fails unless their positions run from 0 without gaps or repeats.
func (it *integration) sectionOrder(t *testing.T, sectionID uuid.UUID) []uuid.UUID {
	t.Helper()
	rows, err := it.pool.Query(t.Context(),
		"SELECT id, position FROM activities WHERE section_id = $1 AND deleted_at IS NULL ORDER BY position, id", sectionID)
	if err != nil {
		t.Fatalf("section order: %v", err)
	}
	defer rows.Close()
	found := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var position int
		if err = rows.Scan(&id, &position); err != nil {
			t.Fatalf("section order: %v", err)
		}
		if position != len(found) {
			t.Errorf("section %s: position %d at index %d", sectionID, position, len(found))
		}
		found = append(found, id)
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("section order: %v", err)
	}
	return found
}

func (it *integration) assertOrder(t *testing.T, step string, sectionID uuid.UUID, want ...uuid.UUID) {
	t.Helper()
	if got := it.sectionOrder(t, sectionID); !slices.Equal(got, want) {
		t.Errorf("%s: order = %v, want %v", step, got, want)
	}
}

func TestIntegrationReorderSections(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	ids := []uuid.UUID{c.week.Id}
	for _, title := range []string{"Week 2", "Week 3", "Week 4"} {
		ids = append(ids, it.section(t, c.teacher.token, c.course.Id, title).Id)
	}
	reorder := func(token string, order ...uuid.UUID) call {
		return call{
			method: http.MethodPut, path: coursePath(c.course.Id, "sections", "reorder"), token: token,
			body: generated.ReorderSectionsRequest{SectionIds: order},
		}
	}
	assertSections := func(step string, sections []generated.Section, want []uuid.UUID) {
		t.Helper()
		got := make([]uuid.UUID, len(sections))
		for i, section := range sections {
			got[i] = section.Id
			if section.Position != i {
				t.Errorf("%s: position %d at index %d", step, section.Position, i)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: order = %v, want %v", step, got, want)
		}
	}
	stored := func() []generated.Section {
		t.Helper()
		return decode[generated.CourseDetail](t, it.expect(t, http.StatusOK,
			call{method: http.MethodGet, path: coursePath(c.course.Id), token: c.teacher.token})).Sections
	}

	want := []uuid.UUID{ids[3], ids[0], ids[2], ids[1]}
	answered := decode[generated.SectionList](t, it.expect(t, http.StatusOK, reorder(c.teacher.token, want...)))
	assertSections("answer", answered.Items, want)
	assertSections("stored", stored(), want)

	for name, order := range map[string][]uuid.UUID{
		"missing": ids[:3], "repeated": {ids[0], ids[0], ids[1], ids[2]}, "foreign": {ids[0], ids[1], ids[2], uuid.New()}, "empty": {},
	} {
		if status := it.expect(t, http.StatusBadRequest, reorder(c.teacher.token, order...)).status; status != http.StatusBadRequest {
			t.Errorf("%s = %d", name, status)
		}
	}
	it.expect(t, http.StatusForbidden, reorder(c.student.token, ids...))
	assertSections("after refused orders", stored(), want)

	// Concurrent orders queue up: the last one wins as a whole.
	reversed := slices.Clone(want)
	slices.Reverse(reversed)
	var wg sync.WaitGroup
	for i := range 12 {
		order := want
		if i%2 == 1 {
			order = reversed
		}
		wg.Go(func() {
			result, err := it.send(context.WithoutCancel(t.Context()), reorder(c.teacher.token, order...))
			if err != nil || result.status != http.StatusOK {
				t.Errorf("concurrent order = %d, %v", result.status, err)
			}
		})
	}
	wg.Wait()
	final := stored()
	if final[0].Id == want[0] {
		assertSections("concurrent", final, want)
	} else {
		assertSections("concurrent", final, reversed)
	}
}

func TestIntegrationMoveActivity(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	first, second := c.week.Id, it.section(t, c.teacher.token, c.course.Id, "Week 2").Id
	empty := it.section(t, c.teacher.token, c.course.Id, "Week 3").Id
	page := func(section uuid.UUID, title string) uuid.UUID {
		t.Helper()
		return it.newActivity(t, c.teacher.token, c, section, pageRequest(title)).Id
	}
	a, b, d := page(first, "A"), page(first, "B"), page(first, "D")
	x, y := page(second, "X"), page(second, "Y")
	updates := it.events(activity.EventActivityUpdated)

	// Within a section.
	it.moveActivity(t, c.teacher.token, d, first, 0)
	it.assertOrder(t, "to the start", first, d, a, b)
	it.moveActivity(t, c.teacher.token, d, first, 1)
	it.assertOrder(t, "to the middle", first, a, d, b)
	if moved := it.moveActivity(t, c.teacher.token, a, first, 99); moved.Position != 2 || moved.SectionId != first {
		t.Errorf("answer = %d in %s, want the clamped position", moved.Position, moved.SectionId)
	}
	it.assertOrder(t, "past the end", first, d, b, a)
	for range 3 {
		nextEvent(t, updates)
	}

	// Staying in place is not a change.
	it.moveActivity(t, c.teacher.token, b, first, 1)
	it.assertOrder(t, "in place", first, d, b, a)
	assertNoEvent(t, updates)

	// Across sections: the start, the middle, the end, and an empty one.
	if moved := it.moveActivity(t, c.teacher.token, b, second, 0); moved.Position != 0 || moved.SectionId != second {
		t.Errorf("answer = %d in %s", moved.Position, moved.SectionId)
	}
	it.assertOrder(t, "source of the start", first, d, a)
	it.assertOrder(t, "start of another", second, b, x, y)
	event, ok := nextEvent(t, updates).(activity.ActivityUpdated)
	if !ok || event.ActivityID != b || event.SectionID != second || event.CourseID != c.course.Id || event.ActorID != c.teacher.ID {
		t.Errorf("event = %+v", event)
	}
	it.moveActivity(t, c.teacher.token, d, second, 2)
	it.assertOrder(t, "source of the middle", first, a)
	it.assertOrder(t, "middle of another", second, b, x, d, y)
	it.moveActivity(t, c.teacher.token, a, second, 4)
	it.assertOrder(t, "emptied source", first)
	it.assertOrder(t, "end of another", second, b, x, d, y, a)
	it.moveActivity(t, c.teacher.token, x, empty, 0)
	it.assertOrder(t, "source of the empty one", second, b, d, y, a)
	it.assertOrder(t, "empty section", empty, x)

	// The syllabus follows: section by section, and hidden sections stay hidden.
	if got := it.listActivities(t, c.student.token, c.course.Id); !slices.Equal(got, []uuid.UUID{b, d, y, a, x}) {
		t.Errorf("syllabus of the student = %v", got)
	}

	// A deleted activity leaves no gap in the section it was moved to, and a
	// new one goes after the moved ones.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(d), token: c.teacher.token})
	it.assertOrder(t, "after deleting", second, b, y, a)
	it.expect(t, http.StatusNotFound, moveActivityCall(c.teacher.token, d, first, 0))
	added := page(second, "Added")
	it.assertOrder(t, "after adding", second, b, y, a, added)
}

// Every kind moves the same way: the order belongs to the activity, not to its
// details.
func TestIntegrationMoveEveryActivityKind(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	target := it.section(t, c.teacher.token, c.course.Id, "Week 2").Id

	link := "https://example.edu"
	html := "<p>Text</p>"
	source := []uuid.UUID{
		it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("Page")).Id,
		it.newActivity(t, c.teacher.token, c, c.week.Id, generated.CreateActivityRequest{
			Kind: generated.CreateActivityRequestKind(activity.KindResource), Title: "Link", ExternalUrl: &link,
		}).Id,
		it.newActivity(t, c.teacher.token, c, c.week.Id, generated.CreateActivityRequest{
			Kind: generated.CreateActivityRequestKind(activity.KindTextMedia), Title: "Text", Body: &html,
		}).Id,
	}
	for _, kind := range []string{
		activity.KindAssignment, activity.KindQuiz, activity.KindFolder, activity.KindBook, activity.KindForum,
		activity.KindChoice, activity.KindAttendance, activity.KindFeedback, activity.KindGlossary,
		activity.KindStickyNotes, activity.KindWiki, activity.KindLesson, activity.KindWorkshop,
		activity.KindDatabase, activity.KindImscp, activity.KindScorm, activity.KindH5p,
	} {
		id, err := uuid.NewV7()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = it.pool.Exec(t.Context(),
			`INSERT INTO activities (id, course_id, section_id, kind, title, position, created_by)
			 VALUES ($1, $2, $3, $4, $4, $5, $6)`,
			id, c.course.Id, c.week.Id, kind, len(source), c.teacher.ID); err != nil {
			t.Fatalf("insert %s: %v", kind, err)
		}
		source = append(source, id)
	}

	// Each goes to the start, so the target ends up in reverse order.
	var want []uuid.UUID
	for i, id := range source {
		moved := it.moveActivity(t, c.teacher.token, id, target, 0)
		if moved.Id != id || moved.SectionId != target || moved.Position != 0 {
			t.Errorf("%s = position %d in %s", moved.Kind, moved.Position, moved.SectionId)
		}
		want = slices.Insert(want, 0, id)
		it.assertOrder(t, string(moved.Kind)+" source", c.week.Id, source[i+1:]...)
		it.assertOrder(t, string(moved.Kind)+" target", target, want...)
	}
}

func TestIntegrationMoveActivityRefused(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	second := it.section(t, c.teacher.token, c.course.Id, "Week 2").Id
	a := it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("A")).Id
	b := it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("B")).Id

	// A teacher of another course, and a section of it.
	other := newClassroom(t, it)
	foreign := it.newActivity(t, other.teacher.token, other, other.week.Id, pageRequest("Foreign")).Id

	deleted := it.section(t, c.teacher.token, c.course.Id, "Deleted").Id
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: coursePath(c.course.Id, "sections", deleted.String()), token: c.teacher.token,
	})

	for name, tc := range map[string]struct {
		status int
		call   call
	}{
		"anonymous":                     {http.StatusUnauthorized, moveActivityCall("", a, second, 0)},
		"student":                       {http.StatusForbidden, moveActivityCall(c.student.token, a, second, 0)},
		"outsider":                      {http.StatusForbidden, moveActivityCall(c.outsider.token, a, second, 0)},
		"teacher of another course":     {http.StatusForbidden, moveActivityCall(other.teacher.token, a, other.week.Id, 0)},
		"into another course":           {http.StatusNotFound, moveActivityCall(c.teacher.token, a, other.week.Id, 0)},
		"admin into another course":     {http.StatusNotFound, moveActivityCall(c.admin.token, a, other.week.Id, 0)},
		"out of another course":         {http.StatusForbidden, moveActivityCall(c.teacher.token, foreign, second, 0)},
		"into a deleted section":        {http.StatusNotFound, moveActivityCall(c.teacher.token, a, deleted, 0)},
		"into an unknown section":       {http.StatusNotFound, moveActivityCall(c.teacher.token, a, uuid.New(), 0)},
		"an unknown activity":           {http.StatusNotFound, moveActivityCall(c.teacher.token, uuid.New(), second, 0)},
		"to a negative position":        {http.StatusBadRequest, moveActivityCall(c.teacher.token, a, second, -1)},
		"with a body that is not valid": {http.StatusBadRequest, call{method: http.MethodPost, path: activityPath(a) + "/move", token: c.teacher.token, body: "nonsense"}},
	} {
		t.Run(name, func(t *testing.T) { it.expect(t, tc.status, tc.call) })
	}
	it.assertOrder(t, "source after refused moves", c.week.Id, a, b)
	it.assertOrder(t, "target after refused moves", second)
	it.assertOrder(t, "the other course", other.week.Id, foreign)
}

// Moves in opposite directions between two sections, over and over, while other
// activities are pulled around three sections, added, moved and deleted: no
// request may deadlock or fail, and every order ends up without gaps or repeats.
func TestIntegrationConcurrentMoves(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	first, second := c.week.Id, it.section(t, c.teacher.token, c.course.Id, "Week 2").Id
	third := it.section(t, c.teacher.token, c.course.Id, "Week 3").Id
	var all []uuid.UUID
	for _, section := range []uuid.UUID{first, second, third} {
		for range 3 {
			all = append(all, it.newActivity(t, c.teacher.token, c, section, pageRequest("Page")).Id)
		}
	}
	a, b, shared := all[0], all[3], []uuid.UUID{all[1], all[4]}

	const rounds = 25
	ctx := context.WithoutCancel(t.Context())
	// swap sends an activity from one of the sections to the next, in turns.
	swap := func(activityID uuid.UUID, sections ...uuid.UUID) {
		for round := range rounds {
			result, err := it.send(ctx, moveActivityCall(c.teacher.token, activityID, sections[round%len(sections)], round%4))
			if err != nil || result.status != http.StatusOK {
				t.Errorf("move %d = %d, %v: %s", round, result.status, err, result.body)
				return
			}
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { swap(a, second, first) })
	wg.Go(func() { swap(b, first, second) })
	// Activities pulled several ways: their section changes under another move,
	// after that has read it and before it holds the locks.
	for _, id := range shared {
		wg.Go(func() { swap(id, second, third, first) })
		wg.Go(func() { swap(id, first, third, second) })
		wg.Go(func() { swap(id, third, first) })
	}
	// Activities that come, move and go meanwhile.
	kept := make([]uuid.UUID, 0, rounds)
	wg.Go(func() {
		for round := range rounds {
			result, err := it.send(ctx, call{
				method: http.MethodPost, path: sectionActivities(c.course.Id, first), token: c.teacher.token, body: pageRequest("Added"),
			})
			if err != nil || result.status != http.StatusCreated {
				t.Errorf("create = %d, %v", result.status, err)
				return
			}
			id := decode[generated.ActivityDetail](t, result).Id
			if result, err = it.send(ctx, moveActivityCall(c.teacher.token, id, second, 1)); err != nil || result.status != http.StatusOK {
				t.Errorf("move the added = %d, %v", result.status, err)
				return
			}
			if round%2 == 0 {
				kept = append(kept, id)
				continue
			}
			result, err = it.send(ctx, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
			if err != nil || result.status != http.StatusNoContent {
				t.Errorf("delete = %d, %v", result.status, err)
				return
			}
		}
	})
	wg.Wait()

	found := slices.Concat(it.sectionOrder(t, first), it.sectionOrder(t, second), it.sectionOrder(t, third))
	want := slices.Concat(all, kept)
	compare := func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) }
	slices.SortFunc(found, compare)
	slices.SortFunc(want, compare)
	if !slices.Equal(found, want) {
		t.Errorf("activities after the moves = %d, want the same %d", len(found), len(want))
	}
}
