package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

// integrity is what PostgreSQL holds after the exam, against the expectation.
// Every count but Graded, Students, Responses and ExpectedResponses must be 0.
type integrity struct {
	Students          int            `json:"students"`
	Statuses          map[string]int `json:"attempts_by_status"`
	Graded            int            `json:"attempts_graded"`
	NotGraded         int            `json:"attempts_not_graded"`
	MissingAttempts   int            `json:"students_without_attempt"`
	ExtraAttempts     int            `json:"extra_attempts"`
	WrongSubmitReason int            `json:"wrong_submit_reason"`
	Responses         int            `json:"responses"`
	ExpectedResponses int            `json:"expected_responses"`
	MissingResponses  int            `json:"missing_responses"`
	// LostAnswers are stored answers older than the last acknowledged one, or
	// different from it; PhantomAnswers have a seq that was never sent.
	LostAnswers    int `json:"lost_answers"`
	PhantomAnswers int `json:"phantom_answers"`
	WrongGrades    int `json:"wrong_grades"`
	WrongScores    int `json:"wrong_scores"`
	// Samples describe the first mismatches.
	Samples []string `json:"samples,omitempty"`
}

func (r integrity) ok() bool {
	return r.Graded == r.Students && r.NotGraded == 0 && r.MissingAttempts == 0 && r.ExtraAttempts == 0 &&
		r.WrongSubmitReason == 0 && r.Responses == r.ExpectedResponses && r.MissingResponses == 0 &&
		r.LostAnswers == 0 && r.PhantomAnswers == 0 && r.WrongGrades == 0 && r.WrongScores == 0
}

func (r *integrity) sample(format string, args ...any) {
	if len(r.Samples) < 10 {
		r.Samples = append(r.Samples, fmt.Sprintf(format, args...))
	}
}

type storedAttempt struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	Status       string
	Score        *float64
	SubmitReason string
}

type storedResponse struct {
	Seq     int64
	Answer  generated.AnswerPayload
	Correct *bool
	Points  *float64
}

// verify reads every attempt and response of the quiz straight from the
// tables and compares them with what each student finally answered.
func verify(ctx context.Context, pool *pgxpool.Pool, w *world, waves int) (integrity, error) {
	report := integrity{Students: len(w.Students), Statuses: map[string]int{}}

	attempts, err := loadAttempts(ctx, pool, w)
	if err != nil {
		return report, err
	}
	responses, err := loadResponses(ctx, pool, w)
	if err != nil {
		return report, err
	}

	byUser := map[uuid.UUID][]storedAttempt{}
	for _, attempt := range attempts {
		report.Statuses[attempt.Status]++
		byUser[attempt.UserID] = append(byUser[attempt.UserID], attempt)
	}
	report.Graded = report.Statuses["graded"]
	report.NotGraded = len(attempts) - report.Graded
	report.ExpectedResponses = len(w.Students) * len(w.Questions)
	for _, perAttempt := range responses {
		report.Responses += len(perAttempt)
	}

	for _, st := range w.Students {
		mine := byUser[st.UserID]
		if len(mine) == 0 {
			report.MissingAttempts++
			report.MissingResponses += len(w.Questions)
			report.sample("student %d has no attempt", st.Index)
			continue
		}
		report.ExtraAttempts += len(mine) - 1
		attempt := mine[0]
		if attempt.SubmitReason != "student" {
			report.WrongSubmitReason++
			report.sample("attempt %s closed with reason %q", attempt.ID, attempt.SubmitReason)
		}
		want := expectedScore(w.Questions, st.Index, waves)
		if attempt.Score == nil || !samePoints(*attempt.Score, want) {
			report.WrongScores++
			report.sample("attempt %s score %v, want %.2f", attempt.ID, deref(attempt.Score), want)
		}
		checkResponses(&report, st, attempt, responses[attempt.ID], w.Questions, waves)
	}
	return report, nil
}

func checkResponses(report *integrity, st *student, attempt storedAttempt, stored map[uuid.UUID]storedResponse, specs []questionSpec, waves int) {
	for _, spec := range specs {
		want := expectResponse(spec, finalState(st.Index, spec.Index), waves)
		got, ok := stored[spec.ID]
		switch {
		case !ok:
			report.MissingResponses++
			report.sample("attempt %s has no response to question %d", attempt.ID, spec.Index+1)
			continue
		case got.Seq > want.Seq:
			report.PhantomAnswers++
			report.sample("attempt %s question %d: seq %d was never sent (last %d)", attempt.ID, spec.Index+1, got.Seq, want.Seq)
		case got.Seq < want.Seq || !sameAnswer(got.Answer, want.Answer):
			report.LostAnswers++
			report.sample("attempt %s question %d: stored seq %d %s, want seq %d %s",
				attempt.ID, spec.Index+1, got.Seq, describe(got.Answer), want.Seq, describe(want.Answer))
		}
		if got.Correct == nil || *got.Correct != want.Correct || got.Points == nil || !samePoints(*got.Points, want.Points) {
			report.WrongGrades++
			report.sample("attempt %s question %d (%s): graded %v/%v, want %v/%.2f",
				attempt.ID, spec.Index+1, spec.Kind, deref(got.Correct), deref(got.Points), want.Correct, want.Points)
		}
	}
}

func loadAttempts(ctx context.Context, pool *pgxpool.Pool, w *world) ([]storedAttempt, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, user_id, status, score::float8, COALESCE(metadata->>'submit_reason', '')
		FROM quiz_attempts
		WHERE quiz_id = $1`, w.QuizID)
	if err != nil {
		return nil, fmt.Errorf("read attempts: %w", err)
	}
	attempts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (storedAttempt, error) {
		var a storedAttempt
		scanErr := row.Scan(&a.ID, &a.UserID, &a.Status, &a.Score, &a.SubmitReason)
		return a, scanErr
	})
	if err != nil {
		return nil, fmt.Errorf("read attempts: %w", err)
	}
	return attempts, nil
}

// loadResponses returns the responses of the quiz by attempt and question.
func loadResponses(ctx context.Context, pool *pgxpool.Pool, w *world) (map[uuid.UUID]map[uuid.UUID]storedResponse, error) {
	rows, err := pool.Query(ctx, `
		SELECT r.attempt_id, r.question_id, r.seq, r.answer_payload, r.is_correct, r.points_awarded::float8
		FROM quiz_responses r
		JOIN quiz_attempts a ON a.id = r.attempt_id
		WHERE a.quiz_id = $1`, w.QuizID)
	if err != nil {
		return nil, fmt.Errorf("read responses: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]map[uuid.UUID]storedResponse{}
	for rows.Next() {
		var attemptID, questionID uuid.UUID
		var raw []byte
		var r storedResponse
		if err = rows.Scan(&attemptID, &questionID, &r.Seq, &raw, &r.Correct, &r.Points); err != nil {
			return nil, fmt.Errorf("read responses: %w", err)
		}
		if err = json.Unmarshal(raw, &r.Answer); err != nil {
			return nil, fmt.Errorf("decode answer of attempt %s: %w", attemptID, err)
		}
		if out[attemptID] == nil {
			out[attemptID] = map[uuid.UUID]storedResponse{}
		}
		out[attemptID][questionID] = r
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read responses: %w", err)
	}
	return out, nil
}

func describe(answer generated.AnswerPayload) string {
	raw, err := json.Marshal(answer)
	if err != nil {
		return err.Error()
	}
	return string(raw)
}

func deref[T any](v *T) any {
	if v == nil {
		return nil
	}
	return *v
}

// dbStats are counters of the load test database.
type dbStats struct {
	Deadlocks   int64                 `json:"deadlocks"`
	Rollbacks   int64                 `json:"rollbacks"`
	Commits     int64                 `json:"commits"`
	Conflicts   int64                 `json:"conflicts"`
	TempBytes   int64                 `json:"temp_bytes"`
	Tables      map[string]tableStats `json:"tables"`
	MultiXactID int64                 `json:"multixact_ids_used"`
}

// tableStats count how the hot tables were read.
type tableStats struct {
	SeqScans   int64 `json:"seq_scans"`
	SeqRows    int64 `json:"seq_rows_read"`
	IndexScans int64 `json:"index_scans"`
	Inserts    int64 `json:"inserts"`
	Updates    int64 `json:"updates"`
	HotUpdates int64 `json:"hot_updates"`
	DeadTuples int64 `json:"dead_tuples"`
	LiveTuples int64 `json:"live_tuples"`
}

var hotTables = []string{
	"users", "refresh_tokens", "role_assignments", "enrollments", "courses", "activities",
	"quizzes", "quiz_questions", "questions", "quiz_attempts", "quiz_responses",
}

// snapshotStats reads the cumulative statistics of the database. Backends
// report them when they go idle, so read after the server stopped.
func snapshotStats(ctx context.Context, pool *pgxpool.Pool, database string) (dbStats, error) {
	stats := dbStats{Tables: map[string]tableStats{}}
	err := pool.QueryRow(ctx, `
		SELECT deadlocks, xact_rollback, xact_commit, conflicts, temp_bytes
		FROM pg_stat_database WHERE datname = $1`, database,
	).Scan(&stats.Deadlocks, &stats.Rollbacks, &stats.Commits, &stats.Conflicts, &stats.TempBytes)
	if err != nil {
		return stats, fmt.Errorf("read pg_stat_database: %w", err)
	}
	// Shared row locks held by several transactions at once create
	// multixacts; how many were used shows contention on FOR SHARE. mxid_age
	// reads the live counter of the cluster.
	if err = pool.QueryRow(ctx, `SELECT mxid_age(datminmxid)::bigint FROM pg_database WHERE datname = $1`, database).
		Scan(&stats.MultiXactID); err != nil {
		return stats, fmt.Errorf("read multixact counter: %w", err)
	}
	rows, err := pool.Query(ctx, `
		SELECT relname, seq_scan, seq_tup_read, COALESCE(idx_scan, 0), n_tup_ins, n_tup_upd, n_tup_hot_upd,
		       n_dead_tup, n_live_tup
		FROM pg_stat_user_tables WHERE relname = ANY($1)`, hotTables)
	if err != nil {
		return stats, fmt.Errorf("read pg_stat_user_tables: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var t tableStats
		if err = rows.Scan(&name, &t.SeqScans, &t.SeqRows, &t.IndexScans, &t.Inserts, &t.Updates,
			&t.HotUpdates, &t.DeadTuples, &t.LiveTuples); err != nil {
			return stats, fmt.Errorf("read pg_stat_user_tables: %w", err)
		}
		stats.Tables[name] = t
	}
	if err = rows.Err(); err != nil {
		return stats, fmt.Errorf("read pg_stat_user_tables: %w", err)
	}
	return stats, nil
}

// delta is what happened between two snapshots.
func (after dbStats) delta(before dbStats) dbStats {
	out := dbStats{
		Deadlocks: after.Deadlocks - before.Deadlocks, Rollbacks: after.Rollbacks - before.Rollbacks,
		Commits: after.Commits - before.Commits, Conflicts: after.Conflicts - before.Conflicts,
		TempBytes: after.TempBytes - before.TempBytes, MultiXactID: after.MultiXactID - before.MultiXactID,
		Tables: map[string]tableStats{},
	}
	for _, name := range slices.Sorted(maps.Keys(after.Tables)) {
		a, b := after.Tables[name], before.Tables[name]
		out.Tables[name] = tableStats{
			SeqScans: a.SeqScans - b.SeqScans, SeqRows: a.SeqRows - b.SeqRows, IndexScans: a.IndexScans - b.IndexScans,
			Inserts: a.Inserts - b.Inserts, Updates: a.Updates - b.Updates, HotUpdates: a.HotUpdates - b.HotUpdates,
			DeadTuples: a.DeadTuples, LiveTuples: a.LiveTuples,
		}
	}
	return out
}
