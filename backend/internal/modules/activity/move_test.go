package activity

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// order returns the activities of a section and fails unless their positions
// run from 0 without gaps.
func (f *fixture) order(t *testing.T, section uuid.UUID) []uuid.UUID {
	t.Helper()
	activities, err := f.store.ListSectionActivities(t.Context(), section)
	if err != nil {
		t.Fatal(err)
	}
	for i, activity := range activities {
		if int(activity.Position) != i {
			t.Errorf("position of %s = %d, want %d", activity.ID, activity.Position, i)
		}
	}
	return activityIDs(activities)
}

func TestMoveActivity(t *testing.T) {
	t.Parallel()

	// Section 1 holds a, b, c; section 2 holds x, y.
	for name, tc := range map[string]struct {
		move     string
		toSecond bool
		position int
		first    string
		second   string
		events   int
	}{
		"to the start of its section":  {move: "c", position: 0, first: "cab", second: "xy", events: 1},
		"to the middle of its section": {move: "a", position: 1, first: "bac", second: "xy", events: 1},
		"to the end of its section":    {move: "a", position: 2, first: "bca", second: "xy", events: 1},
		"past the end of its section":  {move: "a", position: 99, first: "bca", second: "xy", events: 1},
		"to where it already is":       {move: "b", position: 1, first: "abc", second: "xy"},
		"past the end when last":       {move: "c", position: 3, first: "abc", second: "xy"},
		"to the start of another":      {move: "b", toSecond: true, position: 0, first: "ac", second: "bxy", events: 1},
		"to the middle of another":     {move: "a", toSecond: true, position: 1, first: "bc", second: "xay", events: 1},
		"to the end of another":        {move: "c", toSecond: true, position: 2, first: "ab", second: "xyc", events: 1},
		"past the end of another":      {move: "c", toSecond: true, position: 1 << 40, first: "ab", second: "xyc", events: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			named := map[string]uuid.UUID{}
			for _, letter := range []string{"a", "b", "c"} {
				named[letter] = f.page(t, f.visible, true)
			}
			for _, letter := range []string{"x", "y"} {
				named[letter] = f.page(t, f.hidden, true)
			}
			spell := func(ids []uuid.UUID) (word string) {
				for _, id := range ids {
					for letter, candidate := range named {
						if candidate == id {
							word += letter
						}
					}
				}
				return word
			}
			target := f.visible
			if tc.toSecond {
				target = f.hidden
			}

			moved, err := f.service.MoveActivity(t.Context(), f.teacher, named[tc.move], target, tc.position)
			if err != nil {
				t.Fatal(err)
			}
			first, second := f.order(t, f.visible), f.order(t, f.hidden)
			if spell(first) != tc.first || spell(second) != tc.second {
				t.Errorf("order = %q, %q, want %q, %q", spell(first), spell(second), tc.first, tc.second)
			}
			if moved.SectionID != target || moved.Activity != f.store.activities[named[tc.move]] {
				t.Errorf("answer = %+v, not the stored activity", moved.Activity)
			}
			if len(f.published.events) != tc.events || slices.ContainsFunc(f.published.events, func(name string) bool { return name != EventActivityUpdated }) {
				t.Errorf("events = %v, want %d of %s", f.published.events, tc.events, EventActivityUpdated)
			}
		})
	}
}

func TestMoveActivityToAndFromEmptySection(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	only := f.page(t, f.visible, true)

	for _, target := range []uuid.UUID{f.hidden, f.visible} {
		if _, err := f.service.MoveActivity(t.Context(), f.teacher, only, target, 5); err != nil {
			t.Fatal(err)
		}
		if got := f.order(t, target); !slices.Equal(got, []uuid.UUID{only}) {
			t.Errorf("target = %v", got)
		}
	}
	if got := f.order(t, f.hidden); len(got) != 0 {
		t.Errorf("source = %v, want it empty", got)
	}
}

func TestMoveActivityRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.page(t, f.visible, true), f.page(t, f.visible, true)
	foreignCourse, foreignSection := uuid.New(), uuid.New()
	f.courses.sections[foreignCourse] = []Section{{ID: foreignSection, IsVisible: true}}
	elsewhere := f.grants.give(rbac.ContextRef{Type: rbac.ContextCourse, ID: foreignCourse}, teacherCaps...)

	for name, tc := range map[string]struct {
		actor, activity, section uuid.UUID
		position                 int
		want                     error
	}{
		"student":                      {f.student, a, f.hidden, 0, apperr.ErrForbidden},
		"student, foreign section":     {f.student, a, foreignSection, 0, apperr.ErrForbidden},
		"teacher of another course":    {elsewhere, a, foreignSection, 0, apperr.ErrForbidden},
		"section of another course":    {f.teacher, a, foreignSection, 0, apperr.ErrNotFound},
		"unknown section":              {f.teacher, a, uuid.New(), 0, apperr.ErrNotFound},
		"unknown activity":             {f.teacher, uuid.New(), f.hidden, 0, apperr.ErrNotFound},
		"negative position":            {f.teacher, a, f.hidden, -1, apperr.ErrValidation},
		"negative position, same home": {f.teacher, a, f.visible, -1, apperr.ErrValidation},
	} {
		if _, err := f.service.MoveActivity(t.Context(), tc.actor, tc.activity, tc.section, tc.position); !errors.Is(err, tc.want) {
			t.Errorf("%s = %v, want %v", name, err, tc.want)
		}
	}

	// The target was deleted between the check and the transaction.
	f.store.liveSectionErr = apperr.ErrNotFound
	if _, err := f.service.MoveActivity(t.Context(), f.teacher, a, f.hidden, 0); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("deleted meanwhile = %v", err)
	}
	if got := f.order(t, f.visible); !slices.Equal(got, []uuid.UUID{a, b}) {
		t.Errorf("order after refused moves = %v", got)
	}
	if len(f.published.events) != 0 {
		t.Errorf("events = %v", f.published.events)
	}
}

// Either capability is enough: activity:manage on the activity alone, or
// course:edit on the course.
func TestMoveActivityCapabilities(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.page(t, f.visible, true)
	manager := f.grants.give(rbac.ContextRef{Type: rbac.ContextActivity, ID: a}, CapActivityManage)
	editor := f.grants.give(rbac.ContextRef{Type: rbac.ContextCourse, ID: f.course}, CapCourseEdit)

	for name, actor := range map[string]uuid.UUID{"activity:manage": manager, "course:edit": editor} {
		if _, err := f.service.MoveActivity(t.Context(), actor, a, f.hidden, 0); err != nil {
			t.Errorf("%s = %v", name, err)
		}
	}
}

// Two moves in opposite directions must lock the two sections in one order, and
// the placement of the activity before either.
func TestMoveActivityLockOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.page(t, f.visible, true), f.page(t, f.hidden, true)
	low, high := f.visible, f.hidden
	if bytes.Compare(low[:], high[:]) > 0 {
		low, high = high, low
	}

	for _, move := range []struct {
		activity, target uuid.UUID
		want             []uuid.UUID
	}{
		{a, f.hidden, []uuid.UUID{a, low, high}},
		{b, f.visible, []uuid.UUID{b, low, high}},
		{b, f.visible, []uuid.UUID{b, f.visible}},
	} {
		f.store.locks = nil
		if _, err := f.service.MoveActivity(t.Context(), f.teacher, move.activity, move.target, 0); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(f.store.locks, move.want) {
			t.Errorf("locks = %v, want %v", f.store.locks, move.want)
		}
	}

	// Deleting locks the section the activity was moved to.
	f.store.locks = nil
	if err := f.service.DeleteActivity(t.Context(), f.teacher, a); err != nil {
		t.Fatal(err)
	}
	if want := []uuid.UUID{a, f.hidden}; !slices.Equal(f.store.locks, want) {
		t.Errorf("delete locks = %v, want %v", f.store.locks, want)
	}
}
