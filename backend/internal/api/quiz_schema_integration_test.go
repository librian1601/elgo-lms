package api

// Integration tests of the question bank and quiz schema (migrations 00006 and
// 00007), which no module code uses yet. Each test works in one transaction that
// is always rolled back, so nothing is left behind. The exception checks what
// happens at commit: it commits its rows and deletes them again.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	pgUniqueViolation     = "23505"
	pgCheckViolation      = "23514"
	pgForeignKeyViolation = "23503"
)

// saveAnswer is the autosave contract of quiz_responses: an upsert that applies
// only when it carries a newer sequence number.
const saveAnswer = `
INSERT INTO quiz_responses (id, attempt_id, question_id, seq, answer_payload)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (attempt_id, question_id) DO UPDATE
SET seq = EXCLUDED.seq, answer_payload = EXCLUDED.answer_payload,
    answered_at = NOW(), updated_at = NOW()
WHERE EXCLUDED.seq > quiz_responses.seq`

type quizSchema struct {
	tx                                                 pgx.Tx
	teacher, student, other                            uuid.UUID
	category, course, section, quiz, question, attempt uuid.UUID
}

func newID(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid.NewV7: %v", err)
	}
	return id
}

func (s *quizSchema) exec(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	tag, err := s.tx.Exec(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return tag.RowsAffected()
}

func (s *quizSchema) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := s.tx.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// rejects runs a statement in a savepoint and expects it to break the named
// constraint, leaving the transaction usable.
func (s *quizSchema) rejects(t *testing.T, code, constraint, sql string, args ...any) {
	t.Helper()
	savepoint, err := s.tx.Begin(t.Context())
	if err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	_, execErr := savepoint.Exec(t.Context(), sql, args...)
	if err = savepoint.Rollback(t.Context()); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
	}

	var pgErr *pgconn.PgError
	if !errors.As(execErr, &pgErr) {
		t.Errorf("%s: want violation of %s, got %v", sql, constraint, execErr)
		return
	}
	if pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Errorf("%s: got %s on %q, want %s on %q", sql, pgErr.Code, pgErr.ConstraintName, code, constraint)
	}
}

// plan returns the query plan with sequential scans discouraged, to show that an
// index can serve the query at all.
func (s *quizSchema) plan(t *testing.T, sql string) string {
	t.Helper()
	s.exec(t, "SET LOCAL enable_seqscan = off")
	rows, err := s.tx.Query(t.Context(), "EXPLAIN (COSTS OFF) "+sql)
	if err != nil {
		t.Fatalf("explain %s: %v", sql, err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("explain %s: %v", sql, err)
	}
	s.exec(t, "SET LOCAL enable_seqscan = on")
	return strings.Join(lines, "\n")
}

// newQuizSchema seeds a transaction that is rolled back when the test ends.
func newQuizSchema(t *testing.T) *quizSchema {
	t.Helper()
	return seedQuizSchema(t, beginRolledBack(t, newIntegration(t, nil)))
}

// beginRolledBack starts a transaction and, unless the test commits it, rolls it
// back when the test ends.
func beginRolledBack(t *testing.T, it *integration) pgx.Tx {
	t.Helper()
	tx, err := it.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		// t.Context is already cancelled during cleanup.
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			t.Errorf("rollback: %v", rollbackErr)
		}
	})
	return tx
}

// seedQuizSchema creates a course with a quiz of one question and a running
// attempt of the student.
func seedQuizSchema(t *testing.T, tx pgx.Tx) *quizSchema {
	t.Helper()
	s := &quizSchema{
		tx: tx, teacher: newID(t), student: newID(t), other: newID(t),
		category: newID(t), course: newID(t), section: newID(t), quiz: newID(t), question: newID(t), attempt: newID(t),
	}
	for _, userID := range []uuid.UUID{s.teacher, s.student, s.other} {
		s.exec(t, `INSERT INTO users (id, email, username, first_name, last_name, password_hash)
			VALUES ($1, $2, $3, 'Quiz', 'Schema', 'x')`, userID, userID.String()+"@schema.test", userID.String())
	}
	s.exec(t, "INSERT INTO categories (id, name, slug) VALUES ($1, 'Schema', $2)", s.category, s.category.String())
	s.exec(t, "INSERT INTO courses (id, category_id, code, title, created_by) VALUES ($1, $2, $3, 'Schema', $4)",
		s.course, s.category, s.course.String(), s.teacher)
	s.exec(t, "INSERT INTO course_sections (id, course_id, title) VALUES ($1, $2, 'S')", s.section, s.course)
	s.exec(t, `INSERT INTO activities (id, course_id, section_id, kind, title, created_by)
		VALUES ($1, $2, $3, 'quiz', 'Q', $4)`, s.quiz, s.course, s.section, s.teacher)
	s.exec(t, "INSERT INTO quizzes (activity_id) VALUES ($1)", s.quiz)
	s.exec(t, "INSERT INTO questions (id, course_id, kind, prompt, created_by) VALUES ($1, $2, 'mcq', 'p', $3)",
		s.question, s.course, s.teacher)
	s.exec(t, "INSERT INTO quiz_questions (id, quiz_id, question_id, points) VALUES ($1, $2, $3, 1)",
		newID(t), s.quiz, s.question)
	s.exec(t, `INSERT INTO quiz_attempts (id, quiz_id, user_id, attempt_number, max_score)
		VALUES ($1, $2, $3, 1, 100)`, s.attempt, s.quiz, s.student)
	return s
}

func TestQuizSchemaOneRunningAttempt(t *testing.T) {
	s := newQuizSchema(t)
	const start = `INSERT INTO quiz_attempts (id, quiz_id, user_id, attempt_number, max_score)
		VALUES ($1, $2, $3, $4, 100)`

	s.rejects(t, pgUniqueViolation, "uq_quiz_attempts_active_user", start, newID(t), s.quiz, s.student, 2)
	// Another student is not affected.
	s.exec(t, start, newID(t), s.quiz, s.other, 1)

	// Once the first attempt is over, a second one may start.
	s.exec(t, "UPDATE quiz_attempts SET status = 'submitted', submitted_at = NOW() WHERE id = $1", s.attempt)
	s.rejects(t, pgUniqueViolation, "uq_quiz_attempts_user_number", start, newID(t), s.quiz, s.student, 1)
	s.exec(t, start, newID(t), s.quiz, s.student, 2)
	// A finished attempt cannot be reopened beside a running one.
	s.rejects(t, pgUniqueViolation, "uq_quiz_attempts_active_user",
		"UPDATE quiz_attempts SET status = 'in_progress' WHERE id = $1", s.attempt)
}

func TestQuizSchemaIdempotentAutosave(t *testing.T) {
	s := newQuizSchema(t)

	steps := []struct {
		name    string
		seq     int64
		answer  string
		applied int64
		stored  string
	}{
		{"first save", 1, "a", 1, "a"},
		{"newer save", 3, "c", 1, "c"},
		{"replay of the same save", 3, "replayed", 0, "c"},
		{"late arrival of an older save", 2, "b", 0, "c"},
		{"next save", 4, "d", 1, "d"},
	}
	for _, step := range steps {
		applied := s.exec(t, saveAnswer, newID(t), s.attempt, s.question, step.seq,
			map[string]string{"choice": step.answer})
		var stored string
		if err := s.tx.QueryRow(t.Context(),
			"SELECT answer_payload->>'choice' FROM quiz_responses WHERE attempt_id = $1 AND question_id = $2",
			s.attempt, s.question).Scan(&stored); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if applied != step.applied || stored != step.stored {
			t.Errorf("%s: applied %d, stored %q; want %d, %q", step.name, applied, stored, step.applied, step.stored)
		}
	}
	if n := s.count(t, "SELECT COUNT(*) FROM quiz_responses WHERE attempt_id = $1", s.attempt); n != 1 {
		t.Errorf("responses = %d, want 1", n)
	}

	s.rejects(t, pgUniqueViolation, "uq_quiz_responses_attempt_question",
		"INSERT INTO quiz_responses (id, attempt_id, question_id, seq) VALUES ($1, $2, $3, 9)",
		newID(t), s.attempt, s.question)
}

func TestQuizSchemaChecks(t *testing.T) {
	s := newQuizSchema(t)

	// Equal and half-open windows are allowed.
	s.exec(t, "UPDATE quizzes SET open_at = NOW(), close_at = NOW() WHERE activity_id = $1", s.quiz)
	s.exec(t, "UPDATE quizzes SET open_at = NULL WHERE activity_id = $1", s.quiz)

	tests := []struct {
		constraint string
		sql        string
		id         uuid.UUID
	}{
		{"chk_quizzes_window", "UPDATE quizzes SET open_at = NOW(), close_at = NOW() - INTERVAL '1 second' WHERE activity_id = $1", s.quiz},
		{"quizzes_time_limit_seconds_check", "UPDATE quizzes SET time_limit_seconds = 0 WHERE activity_id = $1", s.quiz},
		{"quizzes_max_attempts_check", "UPDATE quizzes SET max_attempts = -1 WHERE activity_id = $1", s.quiz},
		{"quizzes_show_results_mode_check", "UPDATE quizzes SET show_results_mode = 'later' WHERE activity_id = $1", s.quiz},
		{"quizzes_max_score_check", "UPDATE quizzes SET max_score = 0 WHERE activity_id = $1", s.quiz},
		{"questions_kind_check", "UPDATE questions SET kind = 'matching' WHERE id = $1", s.question},
		{"questions_payload_check", "UPDATE questions SET payload = '[]' WHERE id = $1", s.question},
		{"questions_default_points_check", "UPDATE questions SET default_points = 0 WHERE id = $1", s.question},
		{"quiz_questions_points_check", "UPDATE quiz_questions SET points = 0 WHERE question_id = $1", s.question},
		{"quiz_questions_position_check", "UPDATE quiz_questions SET position = -1 WHERE question_id = $1", s.question},
		{"quiz_questions_page_number_check", "UPDATE quiz_questions SET page_number = 0 WHERE question_id = $1", s.question},
		{"chk_quiz_questions_slot", "UPDATE quiz_questions SET question_id = NULL WHERE question_id = $1", s.question},
		{"chk_quiz_questions_slot", "UPDATE quiz_questions SET slot_type = 'random' WHERE question_id = $1", s.question},
		{"quiz_attempts_status_check", "UPDATE quiz_attempts SET status = 'paused' WHERE id = $1", s.attempt},
		{"chk_quiz_attempts_deadline", "UPDATE quiz_attempts SET deadline_at = started_at - INTERVAL '1 second' WHERE id = $1", s.attempt},
		{"quiz_attempts_question_order_check", "UPDATE quiz_attempts SET question_order = '{}' WHERE id = $1", s.attempt},
		{"quiz_attempts_score_check", "UPDATE quiz_attempts SET score = -1 WHERE id = $1", s.attempt},
		{"quiz_responses_seq_check", "INSERT INTO quiz_responses (id, attempt_id, question_id, seq) VALUES (gen_random_uuid(), $1, gen_random_uuid(), -1)", s.attempt},
		{"quiz_responses_answer_payload_check", `INSERT INTO quiz_responses (id, attempt_id, question_id, answer_payload) VALUES (gen_random_uuid(), $1, gen_random_uuid(), '"a"')`, s.attempt},
	}
	for _, test := range tests {
		s.rejects(t, pgCheckViolation, test.constraint, test.sql, test.id)
	}
}

func TestQuizSchemaReferences(t *testing.T) {
	s := newQuizSchema(t)
	s.exec(t, saveAnswer, newID(t), s.attempt, s.question, 1, map[string]string{})
	s.exec(t, "UPDATE quiz_responses SET graded_by = $1, graded_at = NOW() WHERE attempt_id = $2", s.other, s.attempt)

	// Removing the grader keeps the graded response.
	s.exec(t, "DELETE FROM users WHERE id = $1", s.other)
	if n := s.count(t, "SELECT COUNT(*) FROM quiz_responses WHERE graded_by IS NULL AND attempt_id = $1", s.attempt); n != 1 {
		t.Errorf("responses kept after removing the grader = %d, want 1", n)
	}

	// Removing the activity removes the quiz and everything under it, and leaves
	// the bank alone.
	s.exec(t, "DELETE FROM activities WHERE id = $1", s.quiz)
	left := s.count(t, `SELECT (SELECT COUNT(*) FROM quizzes WHERE activity_id = $1)
		+ (SELECT COUNT(*) FROM quiz_questions WHERE quiz_id = $1)
		+ (SELECT COUNT(*) FROM quiz_attempts WHERE quiz_id = $1)
		+ (SELECT COUNT(*) FROM quiz_responses WHERE attempt_id = $2)`, s.quiz, s.attempt)
	if left != 0 {
		t.Errorf("rows left under a removed quiz = %d, want 0", left)
	}
	if n := s.count(t, "SELECT COUNT(*) FROM questions WHERE id = $1", s.question); n != 1 {
		t.Errorf("questions = %d, want 1", n)
	}
}

func TestQuizSchemaDeletesAtCommit(t *testing.T) {
	it := newIntegration(t, nil)
	tx := beginRolledBack(t, it)
	s := seedQuizSchema(t, tx)
	s.exec(t, saveAnswer, newID(t), s.attempt, s.question, 1, map[string]string{})
	// A second question that is in the quiz but has no answer.
	listed := newID(t)
	s.exec(t, "INSERT INTO questions (id, course_id, kind, prompt, created_by) VALUES ($1, $2, 'essay', 'p', $3)",
		listed, s.course, s.teacher)
	s.exec(t, "INSERT INTO quiz_questions (id, quiz_id, question_id, points) VALUES ($1, $2, $3, 1)",
		newID(t), s.quiz, listed)

	// Registered before the commit and run in reverse order: course first.
	for _, userID := range []uuid.UUID{s.teacher, s.student, s.other} {
		it.cleanupExec(t, userID, "DELETE FROM users WHERE id = $1")
	}
	it.cleanupExec(t, s.category, "DELETE FROM categories WHERE id = $1")
	it.cleanupExec(t, s.course, "DELETE FROM courses WHERE id = $1")
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit fixtures: %v", err)
	}

	const rows = `SELECT (SELECT COUNT(*) FROM courses WHERE id = $1)
		+ (SELECT COUNT(*) FROM questions WHERE course_id = $1)
		+ (SELECT COUNT(*) FROM activities WHERE course_id = $1)
		+ (SELECT COUNT(*) FROM quizzes WHERE activity_id = $2)
		+ (SELECT COUNT(*) FROM quiz_questions WHERE quiz_id = $2)
		+ (SELECT COUNT(*) FROM quiz_attempts WHERE quiz_id = $2)
		+ (SELECT COUNT(*) FROM quiz_responses WHERE attempt_id = $3)`
	countRows := func() int {
		var n int
		if err := it.pool.QueryRow(t.Context(), rows, s.course, s.quiz, s.attempt).Scan(&n); err != nil {
			t.Fatalf("count rows: %v", err)
		}
		return n
	}
	// course, 2 questions, activity, quiz, 2 quiz questions, attempt, response
	const seeded = 9
	if n := countRows(); n != seeded {
		t.Fatalf("seeded rows = %d, want %d", n, seeded)
	}

	refused := []struct {
		name       string
		statements []string
		question   uuid.UUID
		constraint string
	}{
		{
			name:       "question listed in a quiz",
			statements: []string{"DELETE FROM questions WHERE id = $1"},
			question:   listed,
			constraint: "quiz_questions_question_id_fkey",
		},
		{
			name: "question with an answer, taken off the quiz",
			statements: []string{
				"DELETE FROM quiz_questions WHERE question_id = $1",
				"DELETE FROM questions WHERE id = $1",
			},
			question:   s.question,
			constraint: "quiz_responses_question_id_fkey",
		},
	}
	for _, test := range refused {
		attempt := &quizSchema{tx: beginRolledBack(t, it)}
		// The statements themselves succeed; only the commit refuses.
		for _, statement := range test.statements {
			attempt.exec(t, statement, test.question)
		}
		err := attempt.tx.Commit(t.Context())
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != pgForeignKeyViolation || pgErr.ConstraintName != test.constraint {
			t.Errorf("%s: commit = %v, want violation of %s", test.name, err, test.constraint)
		}
		if n := countRows(); n != seeded {
			t.Fatalf("%s: rows after the refused commit = %d, want %d", test.name, n, seeded)
		}
	}

	// The whole course, quiz and answers included, can be removed.
	deletion := &quizSchema{tx: beginRolledBack(t, it)}
	deletion.exec(t, "DELETE FROM courses WHERE id = $1", s.course)
	if err := deletion.tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit course deletion: %v", err)
	}
	if n := countRows(); n != 0 {
		t.Errorf("rows left after removing the course = %d, want 0", n)
	}
}

func TestQuizSchemaIndexes(t *testing.T) {
	s := newQuizSchema(t)
	// Enough rows, with a rare tag, for the planner to have a real choice.
	s.exec(t, `INSERT INTO questions (id, course_id, kind, prompt, created_by, tags, deleted_at)
		SELECT gen_random_uuid(), $1, 'essay', 'p', $2,
			CASE WHEN n <= 3 THEN ARRAY['rare', 'algebra'] ELSE ARRAY['common'] END,
			CASE WHEN n = 3 THEN NOW() END
		FROM generate_series(1, 500) AS n`, s.course, s.teacher)
	s.exec(t, "ANALYZE questions")

	const byTag = "SELECT id FROM questions WHERE tags @> ARRAY['rare'] AND deleted_at IS NULL"
	if n := s.count(t, "SELECT COUNT(*) FROM ("+byTag+") AS found"); n != 2 {
		t.Errorf("questions tagged rare = %d, want 2 (the deleted one is hidden)", n)
	}
	if plan := s.plan(t, byTag); !strings.Contains(plan, "idx_questions_tags_active") {
		t.Errorf("tag search does not use the GIN index:\n%s", plan)
	}

	// Likewise for the sweeper: many running attempts, half of them untimed and
	// only three expired. Without them the planner sees an empty table, and any
	// index of running attempts costs the same.
	prefix := s.quiz.String() + "-"
	s.exec(t, `INSERT INTO users (id, email, username, first_name, last_name, password_hash)
		SELECT gen_random_uuid(), $1 || n || '@schema.test', $1 || n, 'Quiz', 'Schema', 'x'
		FROM generate_series(1, 500) AS n`, prefix)
	s.exec(t, `INSERT INTO quiz_attempts (id, quiz_id, user_id, attempt_number, max_score, started_at, deadline_at)
		SELECT gen_random_uuid(), $1, id, 1, 100, NOW() - INTERVAL '2 hours',
			CASE WHEN n <= 3 THEN NOW() - INTERVAL '1 hour' WHEN n % 2 = 0 THEN NULL ELSE NOW() + INTERVAL '1 hour' END
		FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS n FROM users WHERE username LIKE $2 || '%') AS students`,
		s.quiz, prefix)
	s.exec(t, "ANALYZE quiz_attempts")

	sweep := "SELECT id FROM quiz_attempts WHERE status = 'in_progress' AND deadline_at IS NOT NULL AND deadline_at < NOW()"
	if n := s.count(t, "SELECT COUNT(*) FROM ("+sweep+") AS expired"); n != 3 {
		t.Errorf("expired running attempts = %d, want 3", n)
	}
	if plan := s.plan(t, sweep); !strings.Contains(plan, "idx_quiz_attempts_deadline_in_progress") {
		t.Errorf("sweeper query does not use its partial index:\n%s", plan)
	}
}
