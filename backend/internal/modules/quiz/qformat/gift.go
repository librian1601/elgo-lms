package qformat

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

var (
	giftCategoryRe = regexp.MustCompile(`(?i)^\$CATEGORY\s*:\s*(.+)$`)
	giftFormatRe   = regexp.MustCompile(`(?i)^\[(html|markdown|plain|moodle)\]\s*`)
	giftWeightRe   = regexp.MustCompile(`^%(-?\d+(?:\.\d+)?)%\s*`)
)

// parseGIFT parses Moodle/ELGO GIFT format supporting all 5 question types
// (mcq, multi_select, true_false, short_answer, essay), ::Title::, format tags,
// feedback (# and ####), escaped control chars, and $CATEGORY: directives.
func parseGIFT(raw []byte) (ParseResult, error) {
	text, err := normalizeTextInput(raw)
	if err != nil {
		return ParseResult{}, err
	}

	// Strip full-line comments and split into blank-line-separated blocks.
	lines := strings.Split(text, "\n")
	var (
		blocks [][]string
		cur    []string
	)
	flush := func() {
		if len(cur) > 0 {
			blocks = append(blocks, cur)
			cur = nil
		}
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		if trimmed == "" {
			flush()
			continue
		}
		if giftCategoryRe.MatchString(trimmed) {
			flush()
			blocks = append(blocks, []string{trimmed})
			continue
		}
		cur = append(cur, line)
	}
	flush()

	var (
		items           []ParsedItem
		currentCategory string
	)
	for _, block := range blocks {
		joined := strings.TrimSpace(strings.Join(block, "\n"))
		if joined == "" {
			continue
		}
		if m := giftCategoryRe.FindStringSubmatch(joined); m != nil {
			currentCategory = cleanCategoryPath(m[1])
			continue
		}
		itemNo := len(items) + 1
		items = append(items, parseGIFTBlock(itemNo, joined, currentCategory))
	}
	return ParseResult{Items: items}, nil
}

func parseGIFTBlock(itemNo int, block, category string) ParsedItem {
	rest := strings.TrimSpace(block)

	// Optional ::Title:: prefix (ignoring escaped \: inside title).
	if strings.HasPrefix(rest, "::") {
		if end := findUnescaped(rest, "::", 2); end >= 0 {
			rest = strings.TrimSpace(rest[end+2:])
		}
	}

	// Optional format prefix [html] / [markdown] / [plain] / [moodle].
	if m := giftFormatRe.FindStringIndex(rest); m != nil {
		rest = strings.TrimSpace(rest[m[1]:])
	}

	// Find unescaped answer block { ... }.
	openIdx := findUnescapedByte(rest, '{', 0)
	if openIdx < 0 {
		// GIFT description (no answer block) -> unsupported type rather than silently dropped.
		prompt, _ := sanitizeRichText(unescapeGIFT(rest))
		return errorItem(itemNo, "description", prompt, category,
			ErrCodeUnsupportedType, "GIFT description blocks without answers are not supported")
	}
	closeIdx := findUnescapedByte(rest, '}', openIdx+1)
	if closeIdx < 0 {
		prompt, _ := sanitizeRichText(unescapeGIFT(rest[:openIdx]))
		return errorItem(itemNo, "", prompt, category,
			ErrCodeInvalidQuestion, "unclosed '{' in GIFT answer block")
	}

	before := strings.TrimSpace(rest[:openIdx])
	answerBody := strings.TrimSpace(rest[openIdx+1 : closeIdx])
	after := strings.TrimSpace(rest[closeIdx+1:])

	// Check for stray second answer block.
	if findUnescapedByte(after, '{', 0) >= 0 {
		prompt, _ := sanitizeRichText(unescapeGIFT(before))
		return errorItem(itemNo, "cloze", prompt, category,
			ErrCodeUnsupportedType, "multiple inline answer blocks (cloze) are not supported")
	}

	// Construct full prompt (if suffix exists after '}', insert ___ blank).
	rawPrompt := unescapeGIFT(before)
	if after != "" {
		if rawPrompt != "" {
			rawPrompt = rawPrompt + " ___ " + unescapeGIFT(after)
		} else {
			rawPrompt = "___ " + unescapeGIFT(after)
		}
	}

	prompt, warnings := sanitizeRichText(rawPrompt)
	if sanitize.IsBlank(prompt) {
		return errorItem(itemNo, "", rawPrompt, category,
			ErrCodeInvalidQuestion, "question prompt is blank after sanitization")
	}

	// Extract optional general feedback starting with unescaped "####".
	var generalFB string
	if fbIdx := findUnescaped(answerBody, "####", 0); fbIdx >= 0 {
		generalFB = strings.TrimSpace(unescapeGIFT(answerBody[fbIdx+4:]))
		answerBody = strings.TrimSpace(answerBody[:fbIdx])
	}

	var explanation *string
	if generalFB != "" {
		cleanFB, fbWarn := sanitizeRichText(generalFB)
		warnings = append(warnings, fbWarn...)
		if !sanitize.IsBlank(cleanFB) {
			explanation = strPtr(cleanFB)
		}
	}

	// Empty {} -> Essay.
	if answerBody == "" {
		return finalizeItem(itemNo, Question{
			Kind:          KindEssay,
			Prompt:        prompt,
			Explanation:   explanation,
			DefaultPoints: 1,
			CategoryPath:  category,
		}, warnings)
	}

	// Numerical {#...} -> unsupported.
	if strings.HasPrefix(answerBody, "#") {
		return errorItem(itemNo, "numerical", prompt, category,
			ErrCodeUnsupportedType, "GIFT numerical questions are not supported")
	}

	// True / False: {T}, {F}, {TRUE}, {FALSE} with optional #feedback.
	if tf, tfFB, ok := parseGIFTTrueFalse(answerBody); ok {
		if explanation == nil && tfFB != "" {
			cleanFB, fbWarn := sanitizeRichText(tfFB)
			warnings = append(warnings, fbWarn...)
			if !sanitize.IsBlank(cleanFB) {
				explanation = strPtr(cleanFB)
			}
		}
		return finalizeItem(itemNo, Question{
			Kind:          KindTrueFalse,
			Prompt:        prompt,
			CorrectAnswer: boolPtr(tf),
			Explanation:   explanation,
			DefaultPoints: 1,
			CategoryPath:  category,
		}, warnings)
	}

	// Tokenize choices starting with unescaped '=' or '~'.
	choices, err := splitGIFTChoices(answerBody)
	if err != nil {
		return errorItem(itemNo, "", prompt, category, ErrCodeInvalidQuestion, err.Error())
	}

	// Matching questions contain "->" inside '=' choices.
	for _, ch := range choices {
		if ch.prefix == '=' && findUnescaped(ch.rawText, "->", 0) >= 0 {
			return errorItem(itemNo, "matching", prompt, category,
				ErrCodeUnsupportedType, "GIFT matching questions are not supported")
		}
	}

	hasTilde := false
	hasWeighted := false
	hasNegativeWeight := false
	correctCount := 0
	for _, ch := range choices {
		if ch.prefix == '~' {
			hasTilde = true
		}
		if ch.hasWeight {
			hasWeighted = true
			if ch.weight < 0 {
				hasNegativeWeight = true
			}
		}
		if ch.isCorrect() {
			correctCount++
		}
	}

	// Only '=' entries and no '~' -> Short Answer!
	if !hasTilde {
		var accepted []string
		for _, ch := range choices {
			if !ch.isCorrect() {
				continue
			}
			txt, w := cleanPlainAnswerText(unescapeGIFT(ch.text))
			warnings = append(warnings, w...)
			if txt != "" {
				accepted = append(accepted, txt)
			}
			if explanation == nil && ch.feedback != "" {
				cleanFB, fbWarn := sanitizeRichText(unescapeGIFT(ch.feedback))
				warnings = append(warnings, fbWarn...)
				if !sanitize.IsBlank(cleanFB) {
					explanation = strPtr(cleanFB)
				}
			}
		}
		if len(accepted) == 0 {
			return errorItem(itemNo, KindShortAnswer, prompt, category,
				ErrCodeInvalidQuestion, "GIFT short answer question has no accepted answers")
		}
		return finalizeItem(itemNo, Question{
			Kind:            KindShortAnswer,
			Prompt:          prompt,
			AcceptedAnswers: accepted,
			CaseSensitive:   boolPtr(false),
			Explanation:     explanation,
			DefaultPoints:   1,
			CategoryPath:    category,
		}, warnings)
	}

	// Otherwise MCQ or Multi-Select.
	var (
		options    []Option
		correctIDs []string
	)
	for _, ch := range choices {
		txt, w := cleanOptionText(unescapeGIFT(ch.text))
		warnings = append(warnings, w...)
		if txt == "" {
			return errorItem(itemNo, KindMCQ, prompt, category,
				ErrCodeInvalidQuestion, "GIFT choice option text cannot be empty")
		}
		id := fmt.Sprintf("o%d", len(options)+1)
		options = append(options, Option{ID: id, Text: txt})
		if ch.isCorrect() {
			correctIDs = append(correctIDs, id)
			if explanation == nil && ch.feedback != "" {
				cleanFB, fbWarn := sanitizeRichText(unescapeGIFT(ch.feedback))
				warnings = append(warnings, fbWarn...)
				if !sanitize.IsBlank(cleanFB) {
					explanation = strPtr(cleanFB)
				}
			}
		}
	}
	if len(options) < 2 {
		return errorItem(itemNo, KindMCQ, prompt, category,
			ErrCodeInvalidQuestion, "GIFT choice question needs at least 2 options")
	}
	if len(correctIDs) == 0 {
		return errorItem(itemNo, KindMCQ, prompt, category,
			ErrCodeInvalidQuestion, "GIFT choice question has no correct option")
	}

	// Several choices earning credit make a weighted single choice, unless
	// their percentages add up to 100% as a multiple answer's do. A question
	// with only plain '=' answers stays as before.
	if giftWeightedSingle(choices) {
		weighted := make([]Option, len(options))
		for i, option := range options {
			weighted[i] = Option{ID: option.ID, Text: option.Text, Weight: floatPtr(weightFromPercent(choices[i].percent(), 1))}
		}
		return finalizeItem(itemNo, Question{
			Kind:          KindWeightedMCQ,
			Prompt:        prompt,
			Options:       weighted,
			Explanation:   explanation,
			DefaultPoints: 1,
			CategoryPath:  category,
		}, warnings)
	}

	// Single choice vs multi-select: multi_select if >1 correct option OR weighted
	// partial positive choices (<100%).
	isMulti := correctCount > 1 || (hasWeighted && hasPartialPositive(choices))
	if isMulti {
		scoring := ScoringAllOrNothing
		if hasNegativeWeight {
			scoring = ScoringPartial
		}
		return finalizeItem(itemNo, Question{
			Kind:             KindMultiSelect,
			Prompt:           prompt,
			Options:          options,
			CorrectOptionIDs: correctIDs,
			Scoring:          strPtr(scoring),
			Explanation:      explanation,
			DefaultPoints:    1,
			CategoryPath:     category,
		}, warnings)
	}

	return finalizeItem(itemNo, Question{
		Kind:            KindMCQ,
		Prompt:          prompt,
		Options:         options,
		CorrectOptionID: strPtr(correctIDs[0]),
		Explanation:     explanation,
		DefaultPoints:   1,
		CategoryPath:    category,
	}, warnings)
}

type giftChoice struct {
	prefix    byte // '=' or '~'
	rawText   string
	text      string
	feedback  string
	hasWeight bool
	weight    float64
}

func (c giftChoice) isCorrect() bool {
	if c.hasWeight {
		return c.weight > 0
	}
	return c.prefix == '='
}

// percent is the credit of the choice: its %n% weight, else 100 for '=' and 0
// for '~'.
func (c giftChoice) percent() float64 {
	if c.hasWeight {
		return c.weight
	}
	if c.prefix == '=' {
		return 100
	}
	return 0
}

// giftWeightedSingle reports whether choices form a weighted single choice:
// at least two of them earn credit, one through an explicit %n%, and the
// credit is not a multiple answer's set of percentages adding up to 100.
func giftWeightedSingle(choices []giftChoice) bool {
	var (
		positive int
		explicit bool
		plain    bool
		sum      float64
	)
	for _, ch := range choices {
		pct := ch.percent()
		if pct <= 0 {
			continue
		}
		positive++
		sum += pct
		if ch.hasWeight {
			explicit = true
		} else {
			plain = true
		}
	}
	if positive < 2 || !explicit {
		return false
	}
	return plain || math.Abs(sum-100) > giftPercentTolerance
}

// giftPercentTolerance absorbs rounding such as 3 × 33.33333%.
const giftPercentTolerance = 0.5

func hasPartialPositive(choices []giftChoice) bool {
	for _, ch := range choices {
		if ch.hasWeight && ch.weight > 0 && ch.weight < 100 {
			return true
		}
	}
	return false
}

func parseGIFTTrueFalse(body string) (bool, string, bool) {
	head := body
	var fb string
	if idx := findUnescapedByte(body, '#', 0); idx >= 0 {
		head = strings.TrimSpace(body[:idx])
		fbPart := body[idx+1:]
		// True/false can have #wrong_fb#right_fb; keep right feedback if two exist.
		if second := findUnescapedByte(fbPart, '#', 0); second >= 0 {
			fb = strings.TrimSpace(unescapeGIFT(fbPart[second+1:]))
			if fb == "" {
				fb = strings.TrimSpace(unescapeGIFT(fbPart[:second]))
			}
		} else {
			fb = strings.TrimSpace(unescapeGIFT(fbPart))
		}
	}
	switch strings.ToUpper(strings.TrimSpace(head)) {
	case "T", "TRUE":
		return true, fb, true
	case "F", "FALSE":
		return false, fb, true
	default:
		return false, "", false
	}
}

func splitGIFTChoices(body string) ([]giftChoice, error) {
	var choices []giftChoice
	n := len(body)
	i := 0
	for i < n {
		for i < n && (body[i] == ' ' || body[i] == '\t' || body[i] == '\n') {
			i++
		}
		if i >= n {
			break
		}
		prefix := body[i]
		if prefix != '=' && prefix != '~' {
			return nil, fmt.Errorf("unexpected token %q in GIFT answer block (expected '=' or '~')", string(prefix))
		}
		i++
		start := i
		for i < n {
			if body[i] == '\\' && i+1 < n {
				i += 2
				continue
			}
			if body[i] == '=' || body[i] == '~' {
				break
			}
			i++
		}
		seg := strings.TrimSpace(body[start:i])
		ch := giftChoice{prefix: prefix, rawText: seg}

		// Split optional #feedback inside choice.
		if fbIdx := findUnescapedByte(seg, '#', 0); fbIdx >= 0 {
			ch.feedback = strings.TrimSpace(seg[fbIdx+1:])
			seg = strings.TrimSpace(seg[:fbIdx])
		}
		// Parse optional %weight% prefix.
		if m := giftWeightRe.FindStringSubmatchIndex(seg); m != nil {
			w, err := strconv.ParseFloat(seg[m[2]:m[3]], 64)
			if err != nil {
				return nil, fmt.Errorf("invalid GIFT percentage weight: %w", err)
			}
			ch.hasWeight = true
			ch.weight = w
			seg = strings.TrimSpace(seg[m[1]:])
		}
		ch.text = seg
		choices = append(choices, ch)
	}
	if len(choices) == 0 {
		return nil, fmt.Errorf("empty GIFT answer block")
	}
	return choices, nil
}

func findUnescapedByte(s string, target byte, from int) int {
	for i := from; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == target {
			return i
		}
	}
	return -1
}

func findUnescaped(s, sub string, from int) int {
	for i := from; i+len(sub) <= len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func unescapeGIFT(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			next := s[i+1]
			switch next {
			case '~', '=', '#', '{', '}', ':', '\\':
				b.WriteByte(next)
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func escapeGIFT(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`~`, `\~`,
		`=`, `\=`,
		`#`, `\#`,
		`{`, `\{`,
		`}`, `\}`,
		`:`, `\:`,
	)
	return replacer.Replace(s)
}
