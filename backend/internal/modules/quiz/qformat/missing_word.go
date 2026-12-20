package qformat

import (
	"fmt"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// parseMissingWord parses Missing Word format:
//
//	The capital of Indonesia is {=Jakarta ~Bandung ~Surabaya}.
//	Water freezes at {=0 =zero} degrees Celsius.
//
// Each blank-line-separated block replaces `{...}` with `___` in the prompt.
// Blocks with `=` and `~` become `mcq` (or `multi_select` if multiple `=`);
// blocks with only `=` entries become `short_answer`.
func parseMissingWord(raw []byte) (ParseResult, error) {
	text, err := normalizeTextInput(raw)
	if err != nil {
		return ParseResult{}, err
	}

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
		cur = append(cur, trimmed)
	}
	flush()

	var (
		items           []ParsedItem
		currentCategory string
	)
	for _, block := range blocks {
		joined := strings.TrimSpace(strings.Join(block, " "))
		if joined == "" {
			continue
		}
		if m := giftCategoryRe.FindStringSubmatch(joined); m != nil {
			currentCategory = cleanCategoryPath(m[1])
			continue
		}
		itemNo := len(items) + 1
		items = append(items, parseMissingWordBlock(itemNo, joined, currentCategory))
	}
	return ParseResult{Items: items}, nil
}

func parseMissingWordBlock(itemNo int, block, category string) ParsedItem {
	openIdx := findUnescapedByte(block, '{', 0)
	if openIdx < 0 {
		prompt, _ := sanitizeRichText(unescapeGIFT(block))
		return errorItem(itemNo, "", prompt, category,
			ErrCodeInvalidQuestion, "missing '{...}' answer blank in Missing Word item")
	}
	closeIdx := findUnescapedByte(block, '}', openIdx+1)
	if closeIdx < 0 {
		prompt, _ := sanitizeRichText(unescapeGIFT(block[:openIdx]))
		return errorItem(itemNo, "", prompt, category,
			ErrCodeInvalidQuestion, "unclosed '{' in Missing Word item")
	}

	before := strings.TrimSpace(block[:openIdx])
	answerBody := strings.TrimSpace(block[openIdx+1 : closeIdx])
	after := strings.TrimSpace(block[closeIdx+1:])

	if findUnescapedByte(after, '{', 0) >= 0 {
		prompt, _ := sanitizeRichText(unescapeGIFT(before))
		return errorItem(itemNo, "cloze", prompt, category,
			ErrCodeUnsupportedType, "multiple blanks in a single Missing Word item are not supported")
	}

	var parts []string
	if before != "" {
		parts = append(parts, unescapeGIFT(before))
	}
	parts = append(parts, "___")
	if after != "" {
		suffix := unescapeGIFT(after)
		// Attach punctuation cleanly without a stray leading space.
		if strings.HasPrefix(suffix, ".") || strings.HasPrefix(suffix, ",") ||
			strings.HasPrefix(suffix, "?") || strings.HasPrefix(suffix, "!") ||
			strings.HasPrefix(suffix, ";") || strings.HasPrefix(suffix, ":") {
			parts[len(parts)-1] = "___" + suffix
		} else {
			parts = append(parts, suffix)
		}
	}
	rawPrompt := strings.Join(parts, " ")
	prompt, warnings := sanitizeRichText(rawPrompt)
	if sanitize.IsBlank(prompt) {
		return errorItem(itemNo, "", rawPrompt, category,
			ErrCodeInvalidQuestion, "question prompt is blank after sanitization")
	}

	choices, err := splitGIFTChoices(answerBody)
	if err != nil {
		return errorItem(itemNo, "", prompt, category, ErrCodeInvalidQuestion, err.Error())
	}

	hasTilde := false
	for _, ch := range choices {
		if ch.prefix == '~' {
			hasTilde = true
			break
		}
	}

	var explanation *string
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
				cleanFB, fbW := sanitizeRichText(unescapeGIFT(ch.feedback))
				warnings = append(warnings, fbW...)
				if !sanitize.IsBlank(cleanFB) {
					explanation = strPtr(cleanFB)
				}
			}
		}
		if len(accepted) == 0 {
			return errorItem(itemNo, KindShortAnswer, prompt, category,
				ErrCodeInvalidQuestion, "Missing Word item has no accepted answers")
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

	var (
		options    []Option
		correctIDs []string
	)
	for _, ch := range choices {
		txt, w := cleanOptionText(unescapeGIFT(ch.text))
		warnings = append(warnings, w...)
		if txt == "" {
			return errorItem(itemNo, KindMCQ, prompt, category,
				ErrCodeInvalidQuestion, "Missing Word choice cannot be empty")
		}
		id := fmt.Sprintf("o%d", len(options)+1)
		options = append(options, Option{ID: id, Text: txt})
		if ch.isCorrect() {
			correctIDs = append(correctIDs, id)
			if explanation == nil && ch.feedback != "" {
				cleanFB, fbW := sanitizeRichText(unescapeGIFT(ch.feedback))
				warnings = append(warnings, fbW...)
				if !sanitize.IsBlank(cleanFB) {
					explanation = strPtr(cleanFB)
				}
			}
		}
	}
	if len(options) < 2 {
		return errorItem(itemNo, KindMCQ, prompt, category,
			ErrCodeInvalidQuestion, "Missing Word choice question needs at least 2 options")
	}
	if len(correctIDs) == 0 {
		return errorItem(itemNo, KindMCQ, prompt, category,
			ErrCodeInvalidQuestion, "Missing Word choice question has no correct answer")
	}
	if len(correctIDs) > 1 {
		return finalizeItem(itemNo, Question{
			Kind:             KindMultiSelect,
			Prompt:           prompt,
			Options:          options,
			CorrectOptionIDs: correctIDs,
			Scoring:          strPtr(ScoringAllOrNothing),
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
