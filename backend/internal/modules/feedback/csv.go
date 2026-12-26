package feedback

import (
	"bytes"
	"encoding/csv"
	"fmt"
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

// SafeCell neutralizes a cell that a spreadsheet would interpret as a formula
// by prefixing an apostrophe.
func SafeCell(value string) string {
	if value != "" && strings.ContainsRune(formulaPrefixes, rune(value[0])) {
		return "'" + value
	}
	return value
}

// renderCSV writes one row per response and one column per question as a UTF-8
// BOM CSV with formula-safe cells. Labels ask nothing and have no column. The
// file of an anonymous survey has no column about the respondent at all.
func renderCSV(anonymous bool, questions []Question, submissions []SubmissionView) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(utf8BOM)
	out := csv.NewWriter(&buf)

	header := []string{"Response"}
	if !anonymous {
		header = append(header, "Full name", "Email", "Submitted at (UTC)")
	}
	asked := make([]Question, 0, len(questions))
	for _, question := range questions {
		if question.Kind != QuestionLabel {
			asked = append(asked, question)
			header = append(header, question.Prompt)
		}
	}
	if err := out.Write(safeRow(header)); err != nil {
		return nil, fmt.Errorf("feedback.renderCSV: %w", err)
	}

	for i, submission := range submissions {
		row := []string{strconv.Itoa(i + 1)}
		if !anonymous {
			row = append(row, respondentCells(submission)...)
		}
		answers := make(map[uuid.UUID]Answer, len(submission.Answers))
		for _, answer := range submission.Answers {
			answers[answer.QuestionID] = answer
		}
		for _, question := range asked {
			row = append(row, answerCell(question, answers[question.ID]))
		}
		if err := out.Write(safeRow(row)); err != nil {
			return nil, fmt.Errorf("feedback.renderCSV: %w", err)
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return nil, fmt.Errorf("feedback.renderCSV: %w", err)
	}
	return buf.Bytes(), nil
}

func respondentCells(submission SubmissionView) []string {
	cells := make([]string, 3)
	if submission.Respondent != nil {
		cells[0] = submission.Respondent.FullName
		cells[1] = submission.Respondent.Email
	}
	if submission.SubmittedAt != nil {
		cells[2] = submission.SubmittedAt.UTC().Format(time.RFC3339)
	}
	return cells
}

func answerCell(question Question, answer Answer) string {
	switch {
	case answer.Text != nil:
		return *answer.Text
	case answer.Rating != nil:
		return strconv.Itoa(*answer.Rating)
	}
	labels := make([]string, 0, len(answer.OptionIDs))
	for _, id := range answer.OptionIDs {
		for _, option := range question.Options {
			if option.ID == id {
				labels = append(labels, option.Label)
			}
		}
	}
	return strings.Join(labels, "; ")
}

func safeRow(cells []string) []string {
	for i, cell := range cells {
		cells[i] = SafeCell(cell)
	}
	return cells
}
