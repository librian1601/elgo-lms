package quiz

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// utf8BOM makes spreadsheet programs read the file as UTF-8.
const utf8BOM = "\xef\xbb\xbf"

// formulaPrefixes start cells that spreadsheet programs run as formulas
// (OWASP CSV injection).
const formulaPrefixes = "=+-@\t\r"

// AttemptsExport is a CSV file of the attempts of a quiz.
type AttemptsExport struct {
	Filename string
	Content  []byte
}

// ExportAttempts writes the real attempts of a quiz, under the filters of
// ListAttempts, as a CSV file for a grader.
func (s *Service) ExportAttempts(ctx context.Context, graderID, quizID uuid.UUID, status string, groupID *uuid.UUID) (AttemptsExport, error) {
	found, filter, err := s.attemptFilter(ctx, graderID, quizID, status, groupID)
	if err != nil {
		return AttemptsExport{}, fmt.Errorf("quiz.ExportAttempts: %w", err)
	}
	attempts, err := s.store.ListAttemptsForExport(ctx, quizID, filter)
	if err != nil {
		return AttemptsExport{}, fmt.Errorf("quiz.ExportAttempts: %w", err)
	}
	sections, err := s.store.ListSections(ctx, quizID)
	if err != nil {
		return AttemptsExport{}, fmt.Errorf("quiz.ExportAttempts: %w", err)
	}
	listed, err := s.store.ListQuizQuestions(ctx, quizID)
	if err != nil {
		return AttemptsExport{}, fmt.Errorf("quiz.ExportAttempts: %w", err)
	}
	summaries, err := s.withParticipants(ctx, attempts)
	if err != nil {
		return AttemptsExport{}, fmt.Errorf("quiz.ExportAttempts: %w", err)
	}
	var buf bytes.Buffer
	if err = WriteAttemptsCSV(&buf, sectionDetails(sections, listed), summaries); err != nil {
		return AttemptsExport{}, fmt.Errorf("quiz.ExportAttempts: %w", err)
	}
	return AttemptsExport{Filename: found.Activity.Title + " - attempts.csv", Content: buf.Bytes()}, nil
}

// sectionColumn is the score of one sub-test, on one scale: a sub-test whose
// maximum changed between attempts has a column for each.
type sectionColumn struct {
	// SectionID is uuid.Nil for the questions outside every sub-test.
	SectionID uuid.UUID
	Title     string
	MaxScore  float64
	// Judged says that some attempt had a passing score to meet.
	Judged bool
}

func (c sectionColumn) holds(score SectionScore) bool {
	return valueOr(score.SectionID, uuid.Nil) == c.SectionID && score.MaxScore == c.MaxScore
}

// sectionColumns lists the sub-tests of the quiz in order, then those that only
// attempts still know, then the questions outside of any.
func sectionColumns(sections []SectionDetail, attempts []AttemptSummary) []sectionColumn {
	order := make([]uuid.UUID, 0, len(sections)+1)
	columns := map[uuid.UUID][]sectionColumn{}
	for _, section := range sections {
		order = append(order, section.ID)
	}
	for _, item := range attempts {
		for _, score := range item.Attempt.SectionScores {
			id := valueOr(score.SectionID, uuid.Nil)
			if !slices.Contains(order, id) {
				order = append(order, id)
			}
			i := slices.IndexFunc(columns[id], func(c sectionColumn) bool { return c.holds(score) })
			if i < 0 {
				i = len(columns[id])
				columns[id] = append(columns[id], sectionColumn{SectionID: id, Title: score.Title, MaxScore: score.MaxScore})
			}
			columns[id][i].Judged = columns[id][i].Judged || score.Passed != nil
		}
	}
	for _, section := range sections {
		if len(columns[section.ID]) == 0 && section.QuestionCount > 0 {
			columns[section.ID] = []sectionColumn{{
				MaxScore: section.EffectiveMaxScore(), Judged: section.PassingScore != nil,
			}}
		}
		for i := range columns[section.ID] {
			columns[section.ID][i].SectionID, columns[section.ID][i].Title = section.ID, section.Title
		}
	}
	listed := make([]sectionColumn, 0, len(order))
	for _, id := range order {
		if id != uuid.Nil {
			listed = append(listed, columns[id]...)
		}
	}
	for _, column := range columns[uuid.Nil] {
		column.Title = "Other questions"
		listed = append(listed, column)
	}
	return listed
}

// WriteAttemptsCSV writes a header, then one row per attempt: who made it and
// when, the score of every sub-test, the total, and whether the passing scores
// were met. Cells stay empty until an attempt is graded. Every cell goes
// through safeCell.
func WriteAttemptsCSV(w io.Writer, sections []SectionDetail, attempts []AttemptSummary) error {
	if _, err := io.WriteString(w, utf8BOM); err != nil {
		return fmt.Errorf("quiz.WriteAttemptsCSV: %w", err)
	}
	out := csv.NewWriter(w)
	columns := sectionColumns(sections, attempts)

	header := []string{"Username", "Full name", "Email", "Attempt", "Status", "Started at (UTC)", "Submitted at (UTC)"}
	for _, column := range columns {
		header = append(header, fmt.Sprintf("%s (max %s)", column.Title, formatScore(column.MaxScore)))
	}
	header = append(header, "Total score", "Max score")
	for _, column := range columns {
		if column.Judged {
			header = append(header, column.Title+" result")
		}
	}
	header = append(header, "Result")
	if err := out.Write(safeRow(header)); err != nil {
		return fmt.Errorf("quiz.WriteAttemptsCSV: %w", err)
	}

	for _, item := range attempts {
		attempt, user := item.Attempt, valueOr(item.User, Participant{})
		row := []string{
			user.Username, user.FullName, user.Email, strconv.Itoa(int(attempt.Number)), attempt.Status,
			formatTime(&attempt.StartedAt), formatTime(attempt.SubmittedAt),
		}
		results := make([]string, 0, len(columns)+1)
		for _, column := range columns {
			score, result := "", ""
			if i := slices.IndexFunc(attempt.SectionScores, column.holds); i >= 0 {
				score, result = formatScore(attempt.SectionScores[i].Score), formatPassed(attempt.SectionScores[i].Passed)
			}
			row = append(row, score)
			if column.Judged {
				results = append(results, result)
			}
		}
		total := ""
		if attempt.Score != nil {
			total = formatScore(*attempt.Score)
		}
		row = append(row, total, formatScore(attempt.MaxScore))
		row = append(row, results...)
		row = append(row, formatPassed(passedAll(attempt.SectionScores)))
		if err := out.Write(safeRow(row)); err != nil {
			return fmt.Errorf("quiz.WriteAttemptsCSV: %w", err)
		}
	}

	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("quiz.WriteAttemptsCSV: %w", err)
	}
	return nil
}

// safeCell neutralizes a cell that a spreadsheet would interpret as a formula
// by prefixing an apostrophe.
func safeCell(value string) string {
	if value != "" && strings.ContainsRune(formulaPrefixes, rune(value[0])) {
		return "'" + value
	}
	return value
}

func safeRow(cells []string) []string {
	for i, cell := range cells {
		cells[i] = safeCell(cell)
	}
	return cells
}

// formatScore writes a score with at most two decimals.
func formatScore(v float64) string {
	return strconv.FormatFloat(round2(v), 'f', -1, 64)
}

func formatTime(at *time.Time) string {
	if at == nil {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

func formatPassed(passed *bool) string {
	switch {
	case passed == nil:
		return ""
	case *passed:
		return "Passed"
	default:
		return "Not passed"
	}
}
