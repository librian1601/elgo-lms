package gradebook

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestNewReport(t *testing.T) {
	t.Parallel()
	named := func(i Item, title string) Item {
		i.Title = title
		return i
	}
	exams, tasks := Category{ID: catA, Name: "Ujian", Weight: 60}, Category{ID: catB, Name: "Tugas", Weight: 40}
	items := []Item{
		named(item(item1, &catB, 50, 1), "Tugas 1"),
		named(hidden(item(item2, &catA, 100, 1)), "Tersembunyi"),
		named(item(item3, &catA, 100, 1), "Ujian"),
		named(item(item4, nil, 10, 1), "Lepas"),
	}
	scores := map[uuid.UUID]float64{item1: 40, item2: 10, item4: 5}

	t.Run("weighted categories", func(t *testing.T) {
		t.Parallel()
		got := newReport([]Category{exams, tasks}, items, scores)
		// The exam has no grade yet; the loose item never counts in this mode.
		if len(got.Items) != 2 || got.Items[0].Item.Title != "Ujian" || got.Items[1].Item.Title != "Tugas 1" {
			t.Fatalf("items = %+v", got.Items)
		}
		if exam := got.Items[0]; exam.Category != "Ujian" || exam.Score != nil || exam.Result.Percent != nil || exam.Result.Counted {
			t.Errorf("ungraded item = %+v", exam)
		}
		if task := got.Items[1]; task.Category != "Tugas" || !sameFloat(task.Score, ptr(40.0)) || !sameFloat(task.Result.Percent, ptr(80.0)) ||
			task.Result.EffectiveWeight != 100 {
			t.Errorf("graded item = %+v", task)
		}
		if !sameFloat(got.FinalPercentage, ptr(80.0)) {
			t.Errorf("final = %v, want 80", show(got.FinalPercentage))
		}
	})
	t.Run("without weighted categories", func(t *testing.T) {
		t.Parallel()
		got := newReport([]Category{{ID: catB, Name: "Tugas"}}, items, scores)
		titles := make([]string, len(got.Items))
		for i, line := range got.Items {
			titles[i] = line.Category + "/" + line.Item.Title
		}
		if strings.Join(titles, " ") != "Tugas/Tugas 1 /Ujian /Lepas" {
			t.Errorf("items = %q", titles)
		}
		if !sameFloat(got.FinalPercentage, ptr(65.0)) {
			t.Errorf("final = %v, want 65", show(got.FinalPercentage))
		}
	})
	t.Run("nothing to grade", func(t *testing.T) {
		t.Parallel()
		if got := newReport(nil, nil, nil); got.FinalPercentage != nil || len(got.Items) != 0 {
			t.Errorf("report = %+v", got)
		}
	})
}
