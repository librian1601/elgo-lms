package qformat

import (
	"bytes"
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// ExportOptions configures question export rendering.
type ExportOptions struct {
	CourseTitle    string
	IncludeAnswers bool
}

// Export renders questions into one of the 4 supported export formats:
// aiken, gift, elgo_xml, or xhtml.
func Export(format string, questions []ExportQuestion, opts ExportOptions) (ExportResult, error) {
	switch format {
	case FormatAiken:
		return exportAiken(questions), nil
	case FormatGIFT:
		return exportGIFT(questions), nil
	case FormatElgoXML:
		return exportElgoXML(questions), nil
	case FormatXHTML:
		return exportXHTML(questions, opts), nil
	default:
		return ExportResult{}, fileErr(ErrCodeInvalidFormat, "unsupported export format: "+format)
	}
}

// exportAiken exports single-choice MCQ questions in Aiken format. Non-MCQ
// questions, weighted_mcq included, and MCQs with >26 options are skipped
// cleanly and counted in SkippedCount without failing the export.
func exportAiken(questions []ExportQuestion) ExportResult {
	var (
		buf      bytes.Buffer
		exported int
		skipped  int
	)
	for _, entry := range questions {
		q := entry.Question
		if q.Kind != KindMCQ || len(q.Options) < 2 || len(q.Options) > 26 || q.CorrectOptionID == nil {
			skipped++
			continue
		}
		prompt := plainTextFromHTML(q.Prompt)
		if prompt == "" {
			skipped++
			continue
		}
		answerLetter := ""
		for i, opt := range q.Options {
			if opt.ID == *q.CorrectOptionID {
				answerLetter = optionLabel(i)
				break
			}
		}
		if answerLetter == "" {
			skipped++
			continue
		}
		if exported > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString(prompt)
		buf.WriteByte('\n')
		for i, opt := range q.Options {
			buf.WriteString(optionLabel(i))
			buf.WriteString(". ")
			buf.WriteString(plainTextFromHTML(opt.Text))
			buf.WriteByte('\n')
		}
		buf.WriteString("ANSWER: ")
		buf.WriteString(answerLetter)
		buf.WriteByte('\n')
		exported++
	}
	return ExportResult{
		Content:       buf.Bytes(),
		ContentType:   "text/plain; charset=utf-8",
		Extension:     ".txt",
		ExportedCount: exported,
		SkippedCount:  skipped,
	}
}

// exportGIFT exports every question type in valid GIFT syntax with $CATEGORY:
// headers and properly escaped control characters. A weighted_mcq writes each
// option's weight as a percentage of the highest one.
func exportGIFT(questions []ExportQuestion) ExportResult {
	var (
		buf          bytes.Buffer
		lastCategory string
		exported     int
	)
	for _, entry := range questions {
		cat := strings.TrimSpace(entry.CategoryName)
		if cat != "" && cat != lastCategory {
			if buf.Len() > 0 {
				buf.WriteByte('\n')
			}
			buf.WriteString("$CATEGORY: ")
			buf.WriteString(cat)
			buf.WriteString("\n\n")
			lastCategory = cat
		} else if exported > 0 {
			buf.WriteByte('\n')
		}

		q := entry.Question
		if strings.Contains(q.Prompt, "<") && strings.Contains(q.Prompt, ">") {
			buf.WriteString("[html]")
		}
		buf.WriteString(escapeGIFT(q.Prompt))
		buf.WriteString(" {")

		switch q.Kind {
		case KindMCQ:
			buf.WriteByte('\n')
			for _, opt := range q.Options {
				prefix := "~"
				if q.CorrectOptionID != nil && *q.CorrectOptionID == opt.ID {
					prefix = "="
				}
				buf.WriteString("  ")
				buf.WriteString(prefix)
				buf.WriteString(escapeGIFT(opt.Text))
				buf.WriteByte('\n')
			}

		case KindMultiSelect:
			buf.WriteByte('\n')
			correctSet := map[string]bool{}
			for _, id := range q.CorrectOptionIDs {
				correctSet[id] = true
			}
			posWeight := 100.0
			if len(q.CorrectOptionIDs) > 0 {
				posWeight = math.Round((100.0/float64(len(q.CorrectOptionIDs)))*100000) / 100000
			}
			wrongCount := len(q.Options) - len(q.CorrectOptionIDs)
			partial := q.Scoring != nil && *q.Scoring == ScoringPartial
			negWeight := 0.0
			if partial && wrongCount > 0 {
				negWeight = -math.Round((100.0/float64(wrongCount))*100000) / 100000
			}
			for _, opt := range q.Options {
				buf.WriteString("  ~")
				if correctSet[opt.ID] {
					buf.WriteString("%")
					buf.WriteString(strconv.FormatFloat(posWeight, 'f', -1, 64))
					buf.WriteString("%")
				} else if partial && negWeight < 0 {
					buf.WriteString("%")
					buf.WriteString(strconv.FormatFloat(negWeight, 'f', -1, 64))
					buf.WriteString("%")
				}
				buf.WriteString(escapeGIFT(opt.Text))
				buf.WriteByte('\n')
			}

		case KindWeightedMCQ:
			buf.WriteByte('\n')
			highest := maxOptionWeight(q.Options)
			for _, opt := range q.Options {
				buf.WriteString("  ~")
				if w := optionWeightOf(opt); w > 0 {
					buf.WriteString("%")
					buf.WriteString(percentOfMax(w, highest))
					buf.WriteString("%")
				}
				buf.WriteString(escapeGIFT(opt.Text))
				buf.WriteByte('\n')
			}

		case KindTrueFalse:
			if q.CorrectAnswer != nil && *q.CorrectAnswer {
				buf.WriteString("TRUE")
			} else {
				buf.WriteString("FALSE")
			}

		case KindShortAnswer:
			buf.WriteByte('\n')
			for _, ans := range q.AcceptedAnswers {
				buf.WriteString("  =")
				buf.WriteString(escapeGIFT(ans))
				buf.WriteByte('\n')
			}

		case KindEssay:
			// Empty braces {} denote an essay question in GIFT.
		}

		if q.Explanation != nil && strings.TrimSpace(*q.Explanation) != "" {
			if q.Kind == KindTrueFalse || q.Kind == KindEssay {
				buf.WriteByte(' ')
			} else {
				buf.WriteString("  ")
			}
			buf.WriteString("####")
			buf.WriteString(escapeGIFT(*q.Explanation))
			if q.Kind != KindTrueFalse && q.Kind != KindEssay {
				buf.WriteByte('\n')
			}
		}

		buf.WriteString("}\n")
		exported++
	}
	return ExportResult{
		Content:       buf.Bytes(),
		ContentType:   "text/plain; charset=utf-8",
		Extension:     ".gift.txt",
		ExportedCount: exported,
	}
}

func exportElgoXML(questions []ExportQuestion) ExportResult {
	return ExportResult{
		Content:       marshalElgoXML(questions),
		ContentType:   "application/xml; charset=utf-8",
		Extension:     ".xml",
		ExportedCount: len(questions),
	}
}

// exportXHTML produces a well-formed, print-friendly XHTML archival document
// with optional answer keys and explanations.
func exportXHTML(questions []ExportQuestion, opts ExportOptions) ExportResult {
	var buf bytes.Buffer
	title := strings.TrimSpace(opts.CourseTitle)
	if title == "" {
		title = "Question Bank"
	}
	docTitle := title + " — Question Bank"
	if opts.IncludeAnswers {
		docTitle += " (Answer Key)"
	}

	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Strict//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-strict.dtd">` + "\n")
	buf.WriteString(`<html xmlns="http://www.w3.org/1999/xhtml" lang="en">` + "\n")
	buf.WriteString("<head>\n")
	buf.WriteString(`  <meta http-equiv="Content-Type" content="application/xhtml+xml; charset=UTF-8" />` + "\n")
	buf.WriteString("  <title>" + html.EscapeString(docTitle) + "</title>\n")
	buf.WriteString("  <style type=\"text/css\">\n")
	buf.WriteString("    body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; color: #1a1f24; line-height: 1.55; max-width: 820px; margin: 2rem auto; padding: 0 1.25rem; }\n")
	buf.WriteString("    h1 { font-size: 1.5rem; margin-bottom: 0.25rem; }\n")
	buf.WriteString("    .meta { color: #5a6570; font-size: 0.875rem; margin-bottom: 2rem; border-bottom: 1px solid #d8dee4; padding-bottom: 0.75rem; }\n")
	buf.WriteString("    h2.category { font-size: 1.125rem; margin-top: 2rem; border-bottom: 1px solid #e5e9ee; padding-bottom: 0.35rem; }\n")
	buf.WriteString("    .question { margin: 1.25rem 0; padding: 1rem 1.25rem; border: 1px solid #e5e9ee; border-radius: 6px; page-break-inside: avoid; }\n")
	buf.WriteString("    .q-head { display: flex; justify-content: space-between; font-size: 0.8125rem; color: #5a6570; margin-bottom: 0.5rem; }\n")
	buf.WriteString("    .q-prompt { margin-bottom: 0.75rem; }\n")
	buf.WriteString("    .options { list-style: none; padding-left: 0; margin: 0.5rem 0 0; }\n")
	buf.WriteString("    .options li { padding: 0.25rem 0; }\n")
	buf.WriteString("    .correct { font-weight: 600; color: #0f5132; }\n")
	buf.WriteString("    .answer-box { margin-top: 0.75rem; padding: 0.65rem 0.85rem; background: #f6f8fa; border-left: 3px solid #0d6efd; font-size: 0.875rem; }\n")
	buf.WriteString("    @media print { body { margin: 0; max-width: none; } .question { border-color: #cccccc; } }\n")
	buf.WriteString("  </style>\n")
	buf.WriteString("</head>\n<body>\n")
	buf.WriteString("  <h1>" + html.EscapeString(title) + "</h1>\n")
	buf.WriteString("  <p class=\"meta\">" + fmt.Sprintf("%d questions", len(questions)))
	if opts.IncludeAnswers {
		buf.WriteString(" · Includes answer key")
	} else {
		buf.WriteString(" · Student sheet (answers hidden)")
	}
	buf.WriteString("</p>\n")

	lastCategory := ""
	for i, entry := range questions {
		cat := strings.TrimSpace(entry.CategoryName)
		if cat != "" && cat != lastCategory {
			lastCategory = cat
			buf.WriteString("  <h2 class=\"category\">" + html.EscapeString(cat) + "</h2>\n")
		}
		q := entry.Question
		buf.WriteString("  <div class=\"question\">\n")
		buf.WriteString("    <div class=\"q-head\"><span>Question " + strconv.Itoa(i+1) + " · " + html.EscapeString(q.Kind) + "</span>")
		buf.WriteString("<span>" + strconv.FormatFloat(clampPoints(q.DefaultPoints), 'f', -1, 64) + " pts</span></div>\n")

		safePrompt := toXHTMLVoidTags(sanitize.HTML(q.Prompt))
		buf.WriteString("    <div class=\"q-prompt\">" + safePrompt + "</div>\n")

		switch q.Kind {
		case KindMCQ, KindMultiSelect:
			correctSet := map[string]bool{}
			if q.CorrectOptionID != nil {
				correctSet[*q.CorrectOptionID] = true
			}
			for _, id := range q.CorrectOptionIDs {
				correctSet[id] = true
			}
			buf.WriteString("    <ul class=\"options\">\n")
			for idx, opt := range q.Options {
				letter := optionLabel(idx)
				cls := ""
				mark := ""
				if opts.IncludeAnswers && correctSet[opt.ID] {
					cls = ` class="correct"`
					mark = " [Correct]"
				}
				safeOpt := toXHTMLVoidTags(sanitize.HTML(opt.Text))
				buf.WriteString("      <li" + cls + ">" + html.EscapeString(letter+". ") + safeOpt + html.EscapeString(mark) + "</li>\n")
			}
			buf.WriteString("    </ul>\n")

		case KindWeightedMCQ:
			highest := maxOptionWeight(q.Options)
			buf.WriteString("    <ul class=\"options\">\n")
			for idx, opt := range q.Options {
				letter := optionLabel(idx)
				cls := ""
				mark := ""
				if opts.IncludeAnswers {
					w := optionWeightOf(opt)
					mark = " [Weight " + formatWeight(w) + "]"
					if highest > 0 && w >= highest {
						cls = ` class="correct"`
					}
				}
				safeOpt := toXHTMLVoidTags(sanitize.HTML(opt.Text))
				buf.WriteString("      <li" + cls + ">" + html.EscapeString(letter+". ") + safeOpt + html.EscapeString(mark) + "</li>\n")
			}
			buf.WriteString("    </ul>\n")

		case KindTrueFalse:
			buf.WriteString("    <ul class=\"options\">\n")
			trueCls, falseCls := "", ""
			trueMark, falseMark := "", ""
			if opts.IncludeAnswers && q.CorrectAnswer != nil {
				if *q.CorrectAnswer {
					trueCls, trueMark = ` class="correct"`, " [Correct]"
				} else {
					falseCls, falseMark = ` class="correct"`, " [Correct]"
				}
			}
			buf.WriteString("      <li" + trueCls + ">True" + trueMark + "</li>\n")
			buf.WriteString("      <li" + falseCls + ">False" + falseMark + "</li>\n")
			buf.WriteString("    </ul>\n")

		case KindShortAnswer:
			if opts.IncludeAnswers && len(q.AcceptedAnswers) > 0 {
				buf.WriteString("    <div class=\"answer-box\"><strong>Accepted answers:</strong> ")
				buf.WriteString(html.EscapeString(strings.Join(q.AcceptedAnswers, ", ")))
				buf.WriteString("</div>\n")
			}

		case KindEssay:
			if q.Guidance != nil && strings.TrimSpace(*q.Guidance) != "" {
				buf.WriteString("    <div class=\"q-guidance\">" + toXHTMLVoidTags(sanitize.HTML(*q.Guidance)) + "</div>\n")
			}
			if opts.IncludeAnswers && q.Rubric != nil && strings.TrimSpace(*q.Rubric) != "" {
				buf.WriteString("    <div class=\"answer-box\"><strong>Rubric:</strong> " + toXHTMLVoidTags(sanitize.HTML(*q.Rubric)) + "</div>\n")
			}
		}

		if opts.IncludeAnswers && q.Explanation != nil && strings.TrimSpace(*q.Explanation) != "" {
			buf.WriteString("    <div class=\"answer-box\"><strong>Explanation:</strong> " + toXHTMLVoidTags(sanitize.HTML(*q.Explanation)) + "</div>\n")
		}

		buf.WriteString("  </div>\n")
	}

	buf.WriteString("</body>\n</html>\n")
	return ExportResult{
		Content:       buf.Bytes(),
		ContentType:   "application/xhtml+xml; charset=utf-8",
		Extension:     ".xhtml",
		ExportedCount: len(questions),
	}
}

const optionLetters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func optionLabel(idx int) string {
	if idx >= 0 && idx < len(optionLetters) {
		return optionLetters[idx : idx+1]
	}
	return strconv.Itoa(idx + 1)
}
