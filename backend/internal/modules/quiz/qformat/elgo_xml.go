package qformat

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// Native ELGO XML (<elgoquiz version="1">) and Moodle XML (<quiz>) schemas.

type xmlQuizDoc struct {
	XMLName   xml.Name      `xml:""`
	Version   string        `xml:"version,attr"`
	Questions []xmlQuestion `xml:"question"`
}

type xmlTextField struct {
	Format string `xml:"format,attr"`
	Text   string `xml:"text"`
	Raw    string `xml:",chardata"`
}

func (f xmlTextField) value() string {
	if f.Text != "" {
		return f.Text
	}
	return strings.TrimSpace(f.Raw)
}

type xmlAnswer struct {
	ID       string       `xml:"id,attr"`
	Fraction string       `xml:"fraction,attr"`
	Correct  string       `xml:"correct,attr"`
	Weight   string       `xml:"weight,attr"`
	Text     string       `xml:"text"`
	Raw      string       `xml:",chardata"`
	Feedback xmlTextField `xml:"feedback"`
}

func (a xmlAnswer) textValue() string {
	if a.Text != "" {
		return a.Text
	}
	return strings.TrimSpace(a.Raw)
}

type xmlTagItem struct {
	Text string `xml:"text"`
	Raw  string `xml:",chardata"`
}

func (t xmlTagItem) value() string {
	if strings.TrimSpace(t.Text) != "" {
		return strings.TrimSpace(t.Text)
	}
	return strings.TrimSpace(t.Raw)
}

type xmlQuestion struct {
	Type            string       `xml:"type,attr"`
	Category        xmlTextField `xml:"category"`
	Name            xmlTextField `xml:"name"`
	QuestionText    xmlTextField `xml:"questiontext"`
	Prompt          string       `xml:"prompt"`
	DefaultGrade    string       `xml:"defaultgrade"`
	DefaultPoints   string       `xml:"default_points"`
	Single          string       `xml:"single"`
	Scoring         string       `xml:"scoring"`
	UseCase         string       `xml:"usecase"`
	CaseSensitive   string       `xml:"case_sensitive"`
	CorrectAnswer   string       `xml:"correct_answer"`
	LockOptionOrder string       `xml:"lock_option_order"`
	GeneralFeedback xmlTextField `xml:"generalfeedback"`
	Explanation     xmlTextField `xml:"explanation"`
	Guidance        xmlTextField `xml:"guidance"`
	Rubric          xmlTextField `xml:"rubric"`
	GraderInfo      xmlTextField `xml:"graderinfo"`
	Answers         []xmlAnswer  `xml:"answer"`
	Options         []xmlAnswer  `xml:"options>option"`
	Accepted        []xmlTagItem `xml:"accepted_answers>answer"`
	Tags            []xmlTagItem `xml:"tags>tag"`
}

// parseElgoXML parses both native ELGO XML (<elgoquiz version="1">) and
// standard Moodle XML (<quiz>) exports after running strict XXE/depth guards.
func parseElgoXML(raw []byte) (ParseResult, error) {
	if err := validateXMLSafety(raw); err != nil {
		return ParseResult{}, err
	}
	cleaned := stripUTF8BOM(raw)

	var doc xmlQuizDoc
	if err := xml.Unmarshal(cleaned, &doc); err != nil {
		return ParseResult{}, fileErr(ErrCodeParseFailed, "failed to decode XML: "+err.Error())
	}
	root := strings.ToLower(doc.XMLName.Local)
	if root != "elgoquiz" && root != "quiz" {
		return ParseResult{}, fileErr(ErrCodeParseFailed,
			fmt.Sprintf("expected <elgoquiz> or <quiz> root element, found <%s>", doc.XMLName.Local))
	}

	var (
		items           []ParsedItem
		currentCategory string
	)
	for _, q := range doc.Questions {
		qType := strings.ToLower(strings.TrimSpace(q.Type))
		if qType == "category" {
			currentCategory = cleanCategoryPath(q.Category.value())
			continue
		}
		itemNo := len(items) + 1
		items = append(items, convertXMLQuestion(itemNo, qType, q, currentCategory))
	}
	return ParseResult{Items: items}, nil
}

func convertXMLQuestion(itemNo int, qType string, q xmlQuestion, category string) ParsedItem {
	rawPrompt := q.Prompt
	if strings.TrimSpace(rawPrompt) == "" {
		rawPrompt = q.QuestionText.value()
	}
	prompt, warnings := sanitizeRichText(rawPrompt)

	points := 1.0
	for _, rawPts := range []string{q.DefaultPoints, q.DefaultGrade} {
		if strings.TrimSpace(rawPts) != "" {
			if parsed, err := strconv.ParseFloat(strings.TrimSpace(rawPts), 64); err == nil && parsed > 0 {
				points = clampPoints(parsed)
				break
			}
		}
	}

	var explanation *string
	rawExp := firstNonEmpty(q.Explanation.value(), q.GeneralFeedback.value())
	if strings.TrimSpace(rawExp) != "" {
		cleanExp, w := sanitizeRichText(rawExp)
		warnings = append(warnings, w...)
		if !sanitize.IsBlank(cleanExp) {
			explanation = strPtr(cleanExp)
		}
	}

	tags := make([]string, 0, len(q.Tags))
	for _, tag := range q.Tags {
		val := strings.ToLower(strings.TrimSpace(tag.value()))
		if val != "" {
			tags = append(tags, val)
		}
	}

	switch qType {
	case KindMCQ, KindMultiSelect, "multichoice":
		if sanitize.IsBlank(prompt) {
			return errorItem(itemNo, qType, rawPrompt, category, ErrCodeInvalidQuestion, "question prompt is blank")
		}
		return convertXMLChoice(itemNo, qType, q, prompt, warnings, explanation, points, tags, category)

	case KindWeightedMCQ:
		if sanitize.IsBlank(prompt) {
			return errorItem(itemNo, KindWeightedMCQ, rawPrompt, category, ErrCodeInvalidQuestion, "question prompt is blank")
		}
		return convertXMLWeighted(itemNo, q, Question{
			Kind:          KindWeightedMCQ,
			Prompt:        prompt,
			Explanation:   explanation,
			DefaultPoints: points,
			Tags:          tags,
			CategoryPath:  category,
		}, warnings)

	case KindTrueFalse, "truefalse":
		if sanitize.IsBlank(prompt) {
			return errorItem(itemNo, KindTrueFalse, rawPrompt, category, ErrCodeInvalidQuestion, "question prompt is blank")
		}
		var correct *bool
		if strings.TrimSpace(q.CorrectAnswer) != "" {
			if parsed, ok := parseBoolAnswer(q.CorrectAnswer); ok {
				correct = boolPtr(parsed)
			}
		}
		if correct == nil {
			for _, ans := range q.Answers {
				frac, fracErr := strconv.ParseFloat(strings.TrimSpace(ans.Fraction), 64)
				if (fracErr == nil && frac > 0) || strings.EqualFold(strings.TrimSpace(ans.Correct), "true") {
					if parsed, ok := parseBoolAnswer(ans.textValue()); ok {
						correct = boolPtr(parsed)
						if explanation == nil && strings.TrimSpace(ans.Feedback.value()) != "" {
							cleanFB, w := sanitizeRichText(ans.Feedback.value())
							warnings = append(warnings, w...)
							if !sanitize.IsBlank(cleanFB) {
								explanation = strPtr(cleanFB)
							}
						}
						break
					}
				}
			}
		}
		if correct == nil {
			return errorItem(itemNo, KindTrueFalse, prompt, category,
				ErrCodeInvalidQuestion, "true/false question is missing a correct answer")
		}
		return finalizeItem(itemNo, Question{
			Kind:          KindTrueFalse,
			Prompt:        prompt,
			CorrectAnswer: correct,
			Explanation:   explanation,
			DefaultPoints: points,
			Tags:          tags,
			CategoryPath:  category,
		}, warnings)

	case KindShortAnswer, "shortanswer":
		if sanitize.IsBlank(prompt) {
			return errorItem(itemNo, KindShortAnswer, rawPrompt, category, ErrCodeInvalidQuestion, "question prompt is blank")
		}
		var accepted []string
		for _, a := range q.Accepted {
			if txt, _ := cleanPlainAnswerText(a.value()); txt != "" {
				accepted = append(accepted, txt)
			}
		}
		for _, a := range q.Answers {
			frac, err := strconv.ParseFloat(strings.TrimSpace(a.Fraction), 64)
			if err == nil && frac <= 0 {
				continue
			}
			if txt, _ := cleanPlainAnswerText(a.textValue()); txt != "" {
				accepted = append(accepted, txt)
			}
		}
		if len(accepted) == 0 {
			return errorItem(itemNo, KindShortAnswer, prompt, category,
				ErrCodeInvalidQuestion, "short answer question needs at least one accepted answer")
		}
		caseSensitive := strings.EqualFold(strings.TrimSpace(q.CaseSensitive), "true") ||
			strings.TrimSpace(q.CaseSensitive) == "1" ||
			strings.TrimSpace(q.UseCase) == "1" ||
			strings.EqualFold(strings.TrimSpace(q.UseCase), "true")
		return finalizeItem(itemNo, Question{
			Kind:            KindShortAnswer,
			Prompt:          prompt,
			AcceptedAnswers: accepted,
			CaseSensitive:   boolPtr(caseSensitive),
			Explanation:     explanation,
			DefaultPoints:   points,
			Tags:            tags,
			CategoryPath:    category,
		}, warnings)

	case KindEssay:
		if sanitize.IsBlank(prompt) {
			return errorItem(itemNo, KindEssay, rawPrompt, category, ErrCodeInvalidQuestion, "question prompt is blank")
		}
		var guidance, rubric *string
		if rawG := q.Guidance.value(); strings.TrimSpace(rawG) != "" {
			cleanG, w := sanitizeRichText(rawG)
			warnings = append(warnings, w...)
			if !sanitize.IsBlank(cleanG) {
				guidance = strPtr(cleanG)
			}
		}
		if rawR := firstNonEmpty(q.Rubric.value(), q.GraderInfo.value()); strings.TrimSpace(rawR) != "" {
			cleanR, w := sanitizeRichText(rawR)
			warnings = append(warnings, w...)
			if !sanitize.IsBlank(cleanR) {
				rubric = strPtr(cleanR)
			}
		}
		return finalizeItem(itemNo, Question{
			Kind:          KindEssay,
			Prompt:        prompt,
			Guidance:      guidance,
			Rubric:        rubric,
			Explanation:   explanation,
			DefaultPoints: points,
			Tags:          tags,
			CategoryPath:  category,
		}, warnings)

	default:
		return errorItem(itemNo, qType, prompt, category,
			ErrCodeUnsupportedType, fmt.Sprintf("unsupported XML question type %q", qType))
	}
}

func convertXMLChoice(
	itemNo int,
	qType string,
	q xmlQuestion,
	prompt string,
	warnings []string,
	explanation *string,
	points float64,
	tags []string,
	category string,
) ParsedItem {
	rawChoices := q.Options
	if len(rawChoices) == 0 {
		rawChoices = q.Answers
	}
	var (
		options     []Option
		percents    []float64
		correctIDs  []string
		hasNegative bool
	)
	for _, a := range rawChoices {
		txt, w := cleanOptionText(a.textValue())
		warnings = append(warnings, w...)
		if txt == "" {
			continue
		}
		id := strings.TrimSpace(a.ID)
		if id == "" {
			id = fmt.Sprintf("o%d", len(options)+1)
		}
		options = append(options, Option{ID: id, Text: txt})
		frac, err := strconv.ParseFloat(strings.TrimSpace(a.Fraction), 64)
		if err != nil {
			percents = append(percents, 0)
		} else {
			percents = append(percents, frac)
		}
		isRight := strings.EqualFold(strings.TrimSpace(a.Correct), "true") ||
			strings.TrimSpace(a.Correct) == "1" ||
			(err == nil && frac > 0)
		if err == nil && frac < 0 {
			hasNegative = true
		}
		if isRight {
			correctIDs = append(correctIDs, id)
			if explanation == nil && strings.TrimSpace(a.Feedback.value()) != "" {
				cleanFB, fbW := sanitizeRichText(a.Feedback.value())
				warnings = append(warnings, fbW...)
				if !sanitize.IsBlank(cleanFB) {
					explanation = strPtr(cleanFB)
				}
			}
		}
	}

	// A Moodle single-answer multichoice where several answers earn credit is
	// a weighted single choice: each weighs its fraction of the points.
	single := strings.EqualFold(strings.TrimSpace(q.Single), "true") || strings.TrimSpace(q.Single) == "1"
	if single && qType != KindMultiSelect && countPositive(percents) >= 2 {
		weighted := make([]Option, len(options))
		for i, option := range options {
			weighted[i] = Option{ID: option.ID, Text: option.Text, Weight: floatPtr(weightFromPercent(percents[i], points))}
		}
		return finalizeItem(itemNo, Question{
			Kind:          KindWeightedMCQ,
			Prompt:        prompt,
			Options:       weighted,
			Explanation:   explanation,
			DefaultPoints: points,
			Tags:          tags,
			CategoryPath:  category,
		}, warnings)
	}

	isMulti := qType == KindMultiSelect ||
		strings.EqualFold(strings.TrimSpace(q.Single), "false") ||
		strings.TrimSpace(q.Single) == "0" ||
		len(correctIDs) > 1

	kind := KindMCQ
	if isMulti {
		kind = KindMultiSelect
	}
	if len(options) < 2 {
		return errorItem(itemNo, kind, prompt, category,
			ErrCodeInvalidQuestion, "choice question needs at least 2 options")
	}
	if len(correctIDs) == 0 {
		return errorItem(itemNo, kind, prompt, category,
			ErrCodeInvalidQuestion, "choice question has no correct answer marked")
	}

	if isMulti {
		scoring := ScoringAllOrNothing
		switch strings.ToLower(strings.TrimSpace(q.Scoring)) {
		case ScoringPartial:
			scoring = ScoringPartial
		case ScoringAllOrNothing:
			scoring = ScoringAllOrNothing
		default:
			if hasNegative {
				scoring = ScoringPartial
			}
		}
		return finalizeItem(itemNo, Question{
			Kind:             KindMultiSelect,
			Prompt:           prompt,
			Options:          options,
			CorrectOptionIDs: correctIDs,
			Scoring:          strPtr(scoring),
			Explanation:      explanation,
			DefaultPoints:    points,
			Tags:             tags,
			CategoryPath:     category,
		}, warnings)
	}

	return finalizeItem(itemNo, Question{
		Kind:            KindMCQ,
		Prompt:          prompt,
		Options:         options,
		CorrectOptionID: strPtr(correctIDs[0]),
		Explanation:     explanation,
		DefaultPoints:   points,
		Tags:            tags,
		CategoryPath:    category,
	}, warnings)
}

func countPositive(values []float64) int {
	n := 0
	for _, v := range values {
		if v > 0 {
			n++
		}
	}
	return n
}

// convertXMLWeighted reads a native <question type="weighted_mcq">: every
// option carries a weight attribute, and <lock_option_order> is optional.
func convertXMLWeighted(itemNo int, q xmlQuestion, base Question, warnings []string) ParsedItem {
	fail := func(msg string) ParsedItem {
		return errorItem(itemNo, KindWeightedMCQ, base.Prompt, base.CategoryPath, ErrCodeInvalidQuestion, msg)
	}
	rawChoices := q.Options
	if len(rawChoices) == 0 {
		rawChoices = q.Answers
	}
	var options []Option
	for _, a := range rawChoices {
		txt, w := cleanOptionText(a.textValue())
		warnings = append(warnings, w...)
		if txt == "" {
			continue
		}
		id := strings.TrimSpace(a.ID)
		if id == "" {
			id = fmt.Sprintf("o%d", len(options)+1)
		}
		weight, err := strconv.ParseFloat(strings.TrimSpace(a.Weight), 64)
		if err != nil {
			return fail(fmt.Sprintf("option %s needs a numeric weight attribute", id))
		}
		options = append(options, Option{ID: id, Text: txt, Weight: floatPtr(weight)})
	}
	if len(options) < 2 {
		return fail("weighted question needs at least 2 options")
	}
	if maxOptionWeight(options) <= 0 {
		return fail("weighted question needs at least one weight above 0")
	}
	if lock := strings.TrimSpace(q.LockOptionOrder); lock != "" {
		parsed, ok := parseBoolAnswer(lock)
		if !ok {
			return fail("lock_option_order must be true or false")
		}
		base.LockOptionOrder = boolPtr(parsed)
	}
	base.Options = options
	return finalizeItem(itemNo, base, warnings)
}

// MarshalElgoXML formats questions into the native <elgoquiz version="1"> XML.
func marshalElgoXML(questions []ExportQuestion) []byte {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<elgoquiz version="1">` + "\n")

	lastCategory := ""
	for _, entry := range questions {
		cat := strings.TrimSpace(entry.CategoryName)
		if cat != "" && cat != lastCategory {
			lastCategory = cat
			buf.WriteString("  <question type=\"category\">\n")
			buf.WriteString("    <category><text>")
			writeXMLEscaped(&buf, cat)
			buf.WriteString("</text></category>\n")
			buf.WriteString("  </question>\n")
		}

		q := entry.Question
		buf.WriteString(`  <question type="`)
		writeXMLEscaped(&buf, q.Kind)
		buf.WriteString("\">\n")

		buf.WriteString("    <prompt>")
		writeXMLEscaped(&buf, q.Prompt)
		buf.WriteString("</prompt>\n")

		buf.WriteString("    <default_points>")
		buf.WriteString(strconv.FormatFloat(clampPoints(q.DefaultPoints), 'f', -1, 64))
		buf.WriteString("</default_points>\n")

		if len(q.Tags) > 0 {
			buf.WriteString("    <tags>\n")
			for _, tag := range q.Tags {
				buf.WriteString("      <tag><text>")
				writeXMLEscaped(&buf, tag)
				buf.WriteString("</text></tag>\n")
			}
			buf.WriteString("    </tags>\n")
		}

		switch q.Kind {
		case KindMCQ:
			buf.WriteString("    <options>\n")
			for _, opt := range q.Options {
				correct := q.CorrectOptionID != nil && *q.CorrectOptionID == opt.ID
				buf.WriteString(`      <option id="`)
				writeXMLEscaped(&buf, opt.ID)
				if correct {
					buf.WriteString(`" correct="true">`)
				} else {
					buf.WriteString(`" correct="false">`)
				}
				writeXMLEscaped(&buf, opt.Text)
				buf.WriteString("</option>\n")
			}
			buf.WriteString("    </options>\n")

		case KindMultiSelect:
			scoring := ScoringAllOrNothing
			if q.Scoring != nil && *q.Scoring != "" {
				scoring = *q.Scoring
			}
			buf.WriteString("    <scoring>")
			writeXMLEscaped(&buf, scoring)
			buf.WriteString("</scoring>\n")

			correctSet := map[string]bool{}
			for _, cid := range q.CorrectOptionIDs {
				correctSet[cid] = true
			}
			buf.WriteString("    <options>\n")
			for _, opt := range q.Options {
				buf.WriteString(`      <option id="`)
				writeXMLEscaped(&buf, opt.ID)
				if correctSet[opt.ID] {
					buf.WriteString(`" correct="true">`)
				} else {
					buf.WriteString(`" correct="false">`)
				}
				writeXMLEscaped(&buf, opt.Text)
				buf.WriteString("</option>\n")
			}
			buf.WriteString("    </options>\n")

		case KindWeightedMCQ:
			lock := "false"
			if q.LockOptionOrder != nil && *q.LockOptionOrder {
				lock = "true"
			}
			buf.WriteString("    <lock_option_order>" + lock + "</lock_option_order>\n")
			buf.WriteString("    <options>\n")
			for _, opt := range q.Options {
				buf.WriteString(`      <option id="`)
				writeXMLEscaped(&buf, opt.ID)
				buf.WriteString(`" weight="`)
				buf.WriteString(formatWeight(optionWeightOf(opt)))
				buf.WriteString(`">`)
				writeXMLEscaped(&buf, opt.Text)
				buf.WriteString("</option>\n")
			}
			buf.WriteString("    </options>\n")

		case KindTrueFalse:
			val := "false"
			if q.CorrectAnswer != nil && *q.CorrectAnswer {
				val = "true"
			}
			buf.WriteString("    <correct_answer>" + val + "</correct_answer>\n")

		case KindShortAnswer:
			cs := "false"
			if q.CaseSensitive != nil && *q.CaseSensitive {
				cs = "true"
			}
			buf.WriteString("    <case_sensitive>" + cs + "</case_sensitive>\n")
			buf.WriteString("    <accepted_answers>\n")
			for _, ans := range q.AcceptedAnswers {
				buf.WriteString("      <answer><text>")
				writeXMLEscaped(&buf, ans)
				buf.WriteString("</text></answer>\n")
			}
			buf.WriteString("    </accepted_answers>\n")

		case KindEssay:
			if q.Guidance != nil && *q.Guidance != "" {
				buf.WriteString("    <guidance><text>")
				writeXMLEscaped(&buf, *q.Guidance)
				buf.WriteString("</text></guidance>\n")
			}
			if q.Rubric != nil && *q.Rubric != "" {
				buf.WriteString("    <rubric><text>")
				writeXMLEscaped(&buf, *q.Rubric)
				buf.WriteString("</text></rubric>\n")
			}
		}

		if q.Explanation != nil && *q.Explanation != "" {
			buf.WriteString("    <explanation><text>")
			writeXMLEscaped(&buf, *q.Explanation)
			buf.WriteString("</text></explanation>\n")
		}

		buf.WriteString("  </question>\n")
	}

	buf.WriteString("</elgoquiz>\n")
	return buf.Bytes()
}

var xmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&quot;",
	"'", "&#39;",
)

func writeXMLEscaped(buf *bytes.Buffer, s string) {
	buf.WriteString(xmlEscaper.Replace(s))
}
