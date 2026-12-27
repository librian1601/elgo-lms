package api

// Integration tests of the stickynotes module (M7-01 Wave 2B).

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/stickynotes"
)

func stickyNotesPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/sticky-notes", id.String()}, rest...), "/")
}

func (it *integration) newStickyNotes(t *testing.T, c classroom, body generated.CreateStickyNotesRequest) generated.StickyNotesBoard {
	t.Helper()
	if body.Title == "" {
		body.Title = "Papan Retrospektif"
	}
	return decode[generated.StickyNotesBoard](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "sticky-notes"),
		token:  c.teacher.token,
		body:   body,
	}))
}

func (it *integration) newStickyColumn(t *testing.T, token string, boardID uuid.UUID, title string, tone generated.StickyNoteColumnTone) generated.StickyNoteColumn {
	t.Helper()
	return decode[generated.StickyNoteColumn](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   stickyNotesPath(boardID, "columns"),
		token:  token,
		body:   generated.CreateStickyNoteColumnRequest{Title: title, Tone: &tone},
	}))
}

func (it *integration) newStickyNote(t *testing.T, token string, boardID, columnID uuid.UUID, body string) generated.StickyNote {
	t.Helper()
	return decode[generated.StickyNote](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   stickyNotesPath(boardID, "notes"),
		token:  token,
		body:   generated.CreateStickyNoteRequest{ColumnId: columnID, Body: body},
	}))
}

func TestIntegrationStickyNotesColumnsNotesAndMove(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)

	// Student cannot create board.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "sticky-notes"),
		token:  c.student.token,
		body:   generated.CreateStickyNotesRequest{Title: "Unauthorized"},
	})

	board := it.newStickyNotes(t, c, generated.CreateStickyNotesRequest{})
	id := board.Activity.Id
	if board.Activity.Kind != generated.ActivityKindStickyNotes || !board.AllowVotes || board.AnonymousAuthors || board.Locked || !board.CanManage {
		t.Fatalf("board = %+v", board)
	}
	it.requireSubmit(t, c, id)
	events := it.events(stickynotes.EventNoteCreated)

	// Only teacher manages columns.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: stickyNotesPath(id, "columns"), token: c.student.token,
		body: generated.CreateStickyNoteColumnRequest{Title: "Forbidden"},
	})
	colA := it.newStickyColumn(t, c.teacher.token, id, "Berjalan Baik", generated.StickyNoteColumnToneSuccess)
	colB := it.newStickyColumn(t, c.teacher.token, id, "Perlu Ditingkatkan", generated.StickyNoteColumnToneWarning)
	colC := it.newStickyColumn(t, c.teacher.token, id, "Aksi Lanjut", generated.StickyNoteColumnToneAccent)

	// Rename & re-tone column.
	updatedCol := decode[generated.StickyNoteColumn](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: stickyNotesPath(id, "columns", colA.Id.String()), token: c.teacher.token,
		body: generated.UpdateStickyNoteColumnRequest{Title: refOf("Hal Positif"), Tone: refOf(generated.StickyNoteColumnToneInfo)},
	}))
	if updatedCol.Title != "Hal Positif" || updatedCol.Tone != generated.StickyNoteColumnToneInfo {
		t.Fatalf("updatedCol = %+v", updatedCol)
	}

	// Reorder columns.
	reordered := decode[generated.StickyNoteColumnList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: stickyNotesPath(id, "columns", "reorder"), token: c.teacher.token,
		body: generated.ReorderStickyNoteColumnsRequest{ColumnIds: []uuid.UUID{colC.Id, colA.Id, colB.Id}},
	}))
	gotOrder := []uuid.UUID{reordered.Items[0].Id, reordered.Items[1].Id, reordered.Items[2].Id}
	if !slices.Equal(gotOrder, []uuid.UUID{colC.Id, colA.Id, colB.Id}) {
		t.Fatalf("reordered = %v", gotOrder)
	}

	// Student posts a note -> triggers post-commit completion event.
	note := it.newStickyNote(t, c.student.token, id, colA.Id, "  Diskusi kelompok sangat aktif  ")
	if note.Body != "Diskusi kelompok sangat aktif" || !note.IsMine || !note.CanEdit || !note.CanMove || note.Author == nil || note.Author.Id != c.student.ID {
		t.Fatalf("note = %+v", note)
	}
	if ev, ok := nextEvent(t, events).(stickynotes.NoteCreated); !ok || ev.AuthorID != c.student.ID || ev.NoteID != note.Id {
		t.Fatalf("event = %+v", ev)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)

	// Classmate cannot edit, move, or delete student's note.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPatch, path: stickyNotesPath(id, "notes", note.Id.String()), token: classmate.token,
		body: generated.UpdateStickyNoteRequest{Body: refOf("Hijack")},
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodDelete, path: stickyNotesPath(id, "notes", note.Id.String()), token: classmate.token,
	})

	// Student edits and moves own note to colB.
	moved := decode[generated.StickyNote](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: stickyNotesPath(id, "notes", note.Id.String()), token: c.student.token,
		body: generated.UpdateStickyNoteRequest{Body: refOf("Diskusi aktif & terarah"), ColumnId: &colB.Id},
	}))
	if moved.ColumnId != colB.Id || moved.Body != "Diskusi aktif & terarah" {
		t.Fatalf("moved = %+v", moved)
	}

	// Teacher can edit/move any note and delete a column along with its notes.
	otherNote := it.newStickyNote(t, classmate.token, id, colC.Id, "Catatan di kolom C")
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: stickyNotesPath(id, "notes", otherNote.Id.String()), token: c.teacher.token,
		body: generated.UpdateStickyNoteRequest{Body: refOf("Diedit pengajar")},
	})
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: stickyNotesPath(id, "columns", colC.Id.String()), token: c.teacher.token,
	})
	if n := it.countRows(t, "SELECT COUNT(*) FROM sticky_notes WHERE id = $1", otherNote.Id); n != 0 {
		t.Errorf("notes remaining after column delete = %d, want 0", n)
	}

	// Outsider is forbidden.
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: stickyNotesPath(id), token: c.outsider.token})
}

func TestIntegrationStickyNotesQuotaRaceAndAnonymityAndVotes(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)

	board := it.newStickyNotes(t, c, generated.CreateStickyNotesRequest{
		AllowVotes:       refOf(true),
		AnonymousAuthors: refOf(true),
		MaxNotesPerUser:  nullable.NewNullableWithValue(2),
	})
	id := board.Activity.Id
	col := it.newStickyColumn(t, c.teacher.token, id, "Ide", generated.StickyNoteColumnToneNeutral)

	// Concurrent note creation enforces max_notes_per_user = 2 with zero race leaks.
	const attempts = 6
	start := make(chan struct{})
	var created, limited atomic.Int32
	var wg sync.WaitGroup
	for range attempts {
		wg.Go(func() {
			<-start
			res, err := it.send(t.Context(), call{
				method: http.MethodPost, path: stickyNotesPath(id, "notes"), token: c.student.token,
				body: generated.CreateStickyNoteRequest{ColumnId: col.Id, Body: "Ide serentak"},
			})
			switch {
			case err != nil:
				t.Errorf("send: %v", err)
			case res.status == http.StatusCreated:
				created.Add(1)
			case res.status == http.StatusConflict:
				wantCode(t, res, stickynotes.CodeNoteLimitReached)
				limited.Add(1)
			default:
				t.Errorf("unexpected status %d: %s", res.status, res.body)
			}
		})
	}
	close(start)
	wg.Wait()
	if created.Load() != 2 || limited.Load() != attempts-2 {
		t.Fatalf("created=%d limited=%d, want 2 and %d", created.Load(), limited.Load(), attempts-2)
	}

	// Classmate posts one note; check anonymous_authors privacy rules.
	classmateNote := it.newStickyNote(t, classmate.token, id, col.Id, "Ide teman")

	studentBoard := decode[generated.StickyNotesBoard](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: stickyNotesPath(id), token: c.student.token,
	}))
	if studentBoard.CanAddNote || studentBoard.MyNoteCount != 2 {
		t.Fatalf("studentBoard quota flags = %+v", studentBoard)
	}
	sawMine, sawOther := false, false
	for _, n := range studentBoard.Columns[0].Notes {
		if n.Author != nil {
			t.Errorf("student saw author %+v when anonymous_authors=true", n.Author)
		}
		if n.IsMine {
			sawMine = true
			if !n.CanEdit {
				t.Error("student cannot edit own note under anonymous_authors=true")
			}
		} else {
			sawOther = true
			if n.CanEdit {
				t.Error("student can edit other's note")
			}
		}
	}
	if !sawMine || !sawOther {
		t.Fatalf("sawMine=%v sawOther=%v", sawMine, sawOther)
	}

	// Teacher still sees authors for moderation.
	teacherBoard := decode[generated.StickyNotesBoard](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: stickyNotesPath(id), token: c.teacher.token,
	}))
	for _, n := range teacherBoard.Columns[0].Notes {
		if n.Author == nil {
			t.Errorf("teacher did not see author on note %s", n.Id)
		}
	}

	// Toggle vote: +1 -> 0 -> +1.
	voteCall := call{method: http.MethodPost, path: stickyNotesPath(id, "notes", classmateNote.Id.String(), "vote"), token: c.student.token}
	v1 := decode[generated.StickyNoteVoteResult](t, it.expect(t, http.StatusOK, voteCall))
	if !v1.Voted || v1.VoteCount != 1 {
		t.Fatalf("v1 = %+v", v1)
	}
	v2 := decode[generated.StickyNoteVoteResult](t, it.expect(t, http.StatusOK, voteCall))
	if v2.Voted || v2.VoteCount != 0 {
		t.Fatalf("v2 = %+v", v2)
	}

	// Disable votes -> 403 sticky_notes_votes_disabled.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: stickyNotesPath(id), token: c.teacher.token,
		body: generated.UpdateStickyNotesRequest{AllowVotes: refOf(false)},
	})
	wantCode(t, it.expect(t, http.StatusForbidden, voteCall), stickynotes.CodeVotesDisabled)

	// Lock board and clear quota -> student is blocked by lock, teacher still adds note.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: stickyNotesPath(id), token: c.teacher.token,
		body: generated.UpdateStickyNotesRequest{
			AllowVotes:      refOf(true),
			Locked:          refOf(true),
			MaxNotesPerUser: nullable.NewNullNullable[int](),
		},
	})
	wantCode(t, it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: stickyNotesPath(id, "notes"), token: c.student.token,
		body: generated.CreateStickyNoteRequest{ColumnId: col.Id, Body: "Blocked"},
	}), stickynotes.CodeBoardLocked)
	wantCode(t, it.expect(t, http.StatusForbidden, voteCall), stickynotes.CodeBoardLocked)
	it.newStickyNote(t, c.teacher.token, id, col.Id, "Catatan pengajar saat terkunci")

	// Section deletion guardrail protects live board with notes, and deleting board keeps notes until purge.
	sectionDel := call{method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token}
	wantCode(t, it.expect(t, http.StatusConflict, sectionDel), course.CodeSectionNotEmpty)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	it.expect(t, http.StatusNoContent, sectionDel)
	if n := it.countRows(t, "SELECT COUNT(*) FROM sticky_notes WHERE activity_id = $1", id); n != 4 {
		t.Errorf("notes kept after soft delete = %d, want 4", n)
	}
}

func TestIntegrationStickyNotesViewCompletion(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newStickyNotes(t, c, generated.CreateStickyNotesRequest{}).Activity.Id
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
