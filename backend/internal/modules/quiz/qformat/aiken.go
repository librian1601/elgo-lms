package qformat

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

var (
	aikenOptionRe = regexp.MustCompile(`^([A-Z])[.)]\s+(.+)$`)
	aikenAnswerRe = regexp.MustCompile(`(?i)^ANSWER\s*:\s*([A-Z])\s*$`)
)

// parseAiken parses standard Aiken MCQ format:
//
//	Question prompt (one or more lines)
//	A. First choice
//	B. Second choice
//	ANSWER: A
func parseAiken(raw []byte) (ParseResult, error) {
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
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			flush()
			continue
		}
		cur = append(cur, line)
		if aikenAnswerRe.MatchString(line) {
			flush()
		}
	}
	flush()

	items := make([]ParsedItem, 0, len(blocks))
	for idx, block := range blocks {
		itemNo := idx + 1
		items = append(items, parseAikenBlock(itemNo, block))
	}
	return ParseResult{Items: items}, nil
}

func parseAikenBlock(itemNo int, block []string) ParsedItem {
	var (
		promptLines []string
		options     []Option
		seenLetters = map[string]bool{}
		letterToID  = map[string]string{}
		answerKey   string
		inOptions   bool
	)

	for _, line := range block {
		if m := aikenAnswerRe.FindStringSubmatch(line); m != nil {
			answerKey = strings.ToUpper(m[1])
			continue
		}
		if m := aikenOptionRe.FindStringSubmatch(line); m != nil {
			inOptions = true
			letter := strings.ToUpper(m[1])
			if seenLetters[letter] {
				return errorItem(itemNo, KindMCQ, strings.Join(promptLines, " "), "",
					ErrCodeInvalidQuestion, fmt.Sprintf("duplicate option letter %s", letter))
			}
			seenLetters[letter] = true
			optText, _ := cleanOptionText(m[2])
			if optText == "" {
				return errorItem(itemNo, KindMCQ, strings.Join(promptLines, " "), "",
					ErrCodeInvalidQuestion, fmt.Sprintf("option %s has empty text", letter))
			}
			id := fmt.Sprintf("o%d", len(options)+1)
			letterToID[letter] = id
			options = append(options, Option{ID: id, Text: optText})
			continue
		}
		if !inOptions {
			promptLines = append(promptLines, line)
		} else {
			return errorItem(itemNo, KindMCQ, strings.Join(promptLines, " "), "",
				ErrCodeInvalidQuestion, "unexpected line after options: "+line)
		}
	}

	rawPrompt := strings.Join(promptLines, "\n")
	cleanedPrompt, warnings := sanitizeRichText(rawPrompt)
	if sanitize.IsBlank(cleanedPrompt) {
		return errorItem(itemNo, KindMCQ, rawPrompt, "",
			ErrCodeInvalidQuestion, "question prompt is missing or blank after sanitization")
	}
	if len(options) < 2 {
		return errorItem(itemNo, KindMCQ, cleanedPrompt, "",
			ErrCodeInvalidQuestion, "Aiken question needs at least 2 options")
	}
	if answerKey == "" {
		return errorItem(itemNo, KindMCQ, cleanedPrompt, "",
			ErrCodeInvalidQuestion, "missing ANSWER: line")
	}
	correctID, ok := letterToID[answerKey]
	if !ok {
		return errorItem(itemNo, KindMCQ, cleanedPrompt, "",
			ErrCodeInvalidQuestion, fmt.Sprintf("ANSWER %q does not match any option letter", answerKey))
	}

	return finalizeItem(itemNo, Question{
		Kind:            KindMCQ,
		Prompt:          cleanedPrompt,
		Options:         options,
		CorrectOptionID: strPtr(correctID),
		DefaultPoints:   1,
	}, warnings)
}
