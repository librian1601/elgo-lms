package qformat

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

var (
	aikenOptionRe = regexp.MustCompile(`^([A-Z])[.)]\s+(.+)$`)
	aikenAnswerRe = regexp.MustCompile(`(?i)^ANS(?:WER)?\s*:\s*([A-Z])\s*$`)
	// aikenWeightedRe spots a weighted answer line (ANSWER: A=3, B=5, …); its
	// pairs are read by aikenWeightRe and checked by parseAikenWeights.
	aikenWeightedRe = regexp.MustCompile(`(?i)^ANS(?:WER)?\s*:\s*([A-Z]\s*=.*)$`)
	aikenWeightRe   = regexp.MustCompile(`(?i)([A-Z])\s*=\s*(\d+(?:\.\d+)?)`)
	aikenWeightSep  = regexp.MustCompile(`^[\s,;]*$`)
)

// parseAiken parses standard Aiken MCQ format:
//
//	Question prompt (one or more lines)
//	A. First choice
//	B. Second choice
//	ANSWER: A
//
// ANS: is accepted for ANSWER:. A weighted answer line such as
// "ANSWER: A=3, B=5, C=1" (pairs split by spaces, commas or semicolons, in any
// case) makes the question a weighted_mcq worth its highest weight.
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
		if aikenAnswerRe.MatchString(line) || aikenWeightedRe.MatchString(line) {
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
		weightsLine string
		inOptions   bool
	)

	for _, line := range block {
		if m := aikenAnswerRe.FindStringSubmatch(line); m != nil {
			answerKey = strings.ToUpper(m[1])
			continue
		}
		if m := aikenWeightedRe.FindStringSubmatch(line); m != nil {
			weightsLine = m[1]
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
	if weightsLine != "" {
		return parseAikenWeights(itemNo, cleanedPrompt, options, letterToID, weightsLine, warnings)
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

// parseAikenWeights reads "A=3, B=5, …" into the weights of the options: every
// option needs exactly one weight. The question is worth its highest weight.
func parseAikenWeights(
	itemNo int,
	prompt string,
	options []Option,
	letterToID map[string]string,
	line string,
	warnings []string,
) ParsedItem {
	fail := func(msg string) ParsedItem {
		return errorItem(itemNo, KindWeightedMCQ, prompt, "", ErrCodeInvalidQuestion, msg)
	}
	if !aikenWeightSep.MatchString(aikenWeightRe.ReplaceAllString(line, "")) {
		return fail("weighted ANSWER line must list pairs such as A=5, B=4")
	}
	weights := make(map[string]float64, len(options))
	for _, m := range aikenWeightRe.FindAllStringSubmatch(line, -1) {
		letter := strings.ToUpper(m[1])
		id, ok := letterToID[letter]
		if !ok {
			return fail(fmt.Sprintf("ANSWER weight %s does not match any option letter", letter))
		}
		if _, dup := weights[id]; dup {
			return fail(fmt.Sprintf("ANSWER gives option %s more than one weight", letter))
		}
		w, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return fail(fmt.Sprintf("ANSWER weight of option %s is not a number", letter))
		}
		weights[id] = w
	}
	idToLetter := make(map[string]string, len(letterToID))
	for letter, id := range letterToID {
		idToLetter[id] = letter
	}
	weighted := make([]Option, len(options))
	highest := 0.0
	for i, option := range options {
		w, ok := weights[option.ID]
		if !ok {
			return fail(fmt.Sprintf("ANSWER has no weight for option %s", idToLetter[option.ID]))
		}
		highest = max(highest, w)
		weighted[i] = Option{ID: option.ID, Text: option.Text, Weight: floatPtr(w)}
	}
	if highest <= 0 {
		return fail("weighted ANSWER needs at least one weight above 0")
	}
	return finalizeItem(itemNo, Question{
		Kind:          KindWeightedMCQ,
		Prompt:        prompt,
		Options:       weighted,
		DefaultPoints: highest,
	}, warnings)
}
