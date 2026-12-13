package qformat

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

var zipSignature = []byte{'P', 'K', 0x03, 0x04}

// parseBlackboard parses Blackboard tab-delimited text (MC, MA, TF, SR, FIB, ESS),
// Blackboard Pool XML (<questestinterop> or <POOL>), and Blackboard ZIP export
// packages (validated against zip-slip and zip bombs).
func parseBlackboard(raw []byte) (ParseResult, error) {
	if bytes.HasPrefix(raw, zipSignature) {
		entries, err := extractSafeBlackboardZip(raw)
		if err != nil {
			return ParseResult{}, err
		}
		var all []ParsedItem
		for _, entry := range entries {
			trimmed := bytes.TrimSpace(stripUTF8BOM(entry))
			if len(trimmed) == 0 {
				continue
			}
			var sub ParseResult
			if bytes.HasPrefix(trimmed, []byte("<")) {
				sub, err = parseBlackboardXML(entry)
			} else {
				sub, err = parseBlackboardTSV(entry)
			}
			if err != nil {
				return ParseResult{}, err
			}
			for _, item := range sub.Items {
				item.ItemNumber = len(all) + 1
				all = append(all, item)
				if len(all) > MaxImportItems {
					return ParseResult{}, fileErr(ErrCodeTooManyItems,
						fmt.Sprintf("import exceeds synchronous limit of %d items", MaxImportItems))
				}
			}
		}
		return ParseResult{Items: all}, nil
	}

	trimmed := bytes.TrimSpace(stripUTF8BOM(raw))
	if bytes.HasPrefix(trimmed, []byte("<")) {
		return parseBlackboardXML(raw)
	}
	return parseBlackboardTSV(raw)
}

func parseBlackboardTSV(raw []byte) (ParseResult, error) {
	text, err := normalizeTextInput(raw)
	if err != nil {
		return ParseResult{}, err
	}
	lines := strings.Split(text, "\n")
	var items []ParsedItem
	for _, rawLine := range lines {
		line := strings.TrimRight(rawLine, " ")
		if strings.TrimSpace(line) == "" {
			continue
		}
		itemNo := len(items) + 1
		cols := strings.Split(line, "\t")
		if len(cols) < 2 {
			items = append(items, errorItem(itemNo, "", line, "",
				ErrCodeInvalidQuestion, "expected tab-delimited Blackboard columns (TYPE<TAB>QUESTION...)"))
			continue
		}
		code := strings.ToUpper(strings.TrimSpace(cols[0]))
		items = append(items, parseBlackboardTSVRow(itemNo, code, cols[1:]))
	}
	return ParseResult{Items: items}, nil
}

func parseBlackboardTSVRow(itemNo int, code string, cols []string) ParsedItem {
	rawPrompt := strings.TrimSpace(cols[0])
	prompt, warnings := sanitizeRichText(rawPrompt)
	if sanitize.IsBlank(prompt) {
		return errorItem(itemNo, code, rawPrompt, "",
			ErrCodeInvalidQuestion, "question prompt is blank after sanitization")
	}

	switch code {
	case "MC":
		return parseBlackboardChoiceRow(itemNo, prompt, warnings, cols[1:], false)
	case "MA":
		return parseBlackboardChoiceRow(itemNo, prompt, warnings, cols[1:], true)
	case "TF":
		if len(cols) < 2 {
			return errorItem(itemNo, KindTrueFalse, prompt, "",
				ErrCodeInvalidQuestion, "TF row requires true or false answer column")
		}
		ans, ok := parseBoolAnswer(cols[1])
		if !ok {
			return errorItem(itemNo, KindTrueFalse, prompt, "",
				ErrCodeInvalidQuestion, fmt.Sprintf("invalid TF answer %q (expected true or false)", cols[1]))
		}
		return finalizeItem(itemNo, Question{
			Kind:          KindTrueFalse,
			Prompt:        prompt,
			CorrectAnswer: boolPtr(ans),
			DefaultPoints: 1,
		}, warnings)
	case "FIB":
		var accepted []string
		for _, c := range cols[1:] {
			cleaned, _ := cleanOptionText(c)
			if cleaned != "" {
				accepted = append(accepted, cleaned)
			}
		}
		if len(accepted) == 0 {
			return errorItem(itemNo, KindShortAnswer, prompt, "",
				ErrCodeInvalidQuestion, "FIB row requires at least one accepted answer")
		}
		return finalizeItem(itemNo, Question{
			Kind:            KindShortAnswer,
			Prompt:          prompt,
			AcceptedAnswers: accepted,
			CaseSensitive:   boolPtr(false),
			DefaultPoints:   1,
		}, warnings)
	case "SR":
		// Blackboard SR (Short Response): if explicit accepted answers are supplied,
		// import as short_answer; otherwise import as essay with optional sample answer.
		var answers []string
		for _, c := range cols[1:] {
			cleaned, _ := cleanOptionText(c)
			if cleaned != "" {
				answers = append(answers, cleaned)
			}
		}
		if len(answers) > 0 {
			return finalizeItem(itemNo, Question{
				Kind:            KindShortAnswer,
				Prompt:          prompt,
				AcceptedAnswers: answers,
				CaseSensitive:   boolPtr(false),
				DefaultPoints:   1,
			}, warnings)
		}
		return finalizeItem(itemNo, Question{
			Kind:          KindEssay,
			Prompt:        prompt,
			DefaultPoints: 1,
		}, warnings)
	case "ESS":
		var rubric *string
		if len(cols) >= 2 && strings.TrimSpace(cols[1]) != "" {
			cleanRubric, rWarn := sanitizeRichText(cols[1])
			warnings = append(warnings, rWarn...)
			if !sanitize.IsBlank(cleanRubric) {
				rubric = strPtr(cleanRubric)
			}
		}
		return finalizeItem(itemNo, Question{
			Kind:          KindEssay,
			Prompt:        prompt,
			Rubric:        rubric,
			DefaultPoints: 1,
		}, warnings)
	default:
		return errorItem(itemNo, strings.ToLower(code), prompt, "",
			ErrCodeUnsupportedType, fmt.Sprintf("unsupported Blackboard question type %q", code))
	}
}

func parseBlackboardChoiceRow(itemNo int, prompt string, warnings []string, pairs []string, multiple bool) ParsedItem {
	kind := KindMCQ
	if multiple {
		kind = KindMultiSelect
	}
	var (
		options    []Option
		correctIDs []string
	)
	for i := 0; i+1 < len(pairs); i += 2 {
		optText, optWarn := cleanOptionText(pairs[i])
		warnings = append(warnings, optWarn...)
		flag := strings.ToLower(strings.TrimSpace(pairs[i+1]))
		if optText == "" && flag == "" {
			continue
		}
		if optText == "" {
			return errorItem(itemNo, kind, prompt, "", ErrCodeInvalidQuestion, "choice text cannot be empty")
		}
		id := fmt.Sprintf("o%d", len(options)+1)
		options = append(options, Option{ID: id, Text: optText})
		switch flag {
		case "correct", "true", "1":
			correctIDs = append(correctIDs, id)
		case "incorrect", "false", "0", "":
		default:
			return errorItem(itemNo, kind, prompt, "",
				ErrCodeInvalidQuestion, fmt.Sprintf("invalid choice marker %q (expected correct or incorrect)", pairs[i+1]))
		}
	}
	if len(options) < 2 {
		return errorItem(itemNo, kind, prompt, "", ErrCodeInvalidQuestion, "needs at least 2 answer options")
	}
	if len(correctIDs) == 0 {
		return errorItem(itemNo, kind, prompt, "", ErrCodeInvalidQuestion, "no correct option marked")
	}
	if !multiple {
		if len(correctIDs) > 1 {
			return errorItem(itemNo, KindMCQ, prompt, "",
				ErrCodeInvalidQuestion, "MC question has multiple correct options; use MA for multi-select")
		}
		return finalizeItem(itemNo, Question{
			Kind:            KindMCQ,
			Prompt:          prompt,
			Options:         options,
			CorrectOptionID: strPtr(correctIDs[0]),
			DefaultPoints:   1,
		}, warnings)
	}
	return finalizeItem(itemNo, Question{
		Kind:             KindMultiSelect,
		Prompt:           prompt,
		Options:          options,
		CorrectOptionIDs: correctIDs,
		Scoring:          strPtr(ScoringAllOrNothing),
		DefaultPoints:    1,
	}, warnings)
}

func parseBoolAnswer(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "t", "yes", "1":
		return true, true
	case "false", "f", "no", "0":
		return false, true
	default:
		return false, false
	}
}

// ---- Blackboard Pool XML (<questestinterop> QTI 1.2 & <POOL>) ----

type bbQuestestInterop struct {
	XMLName    xml.Name     `xml:"questestinterop"`
	Assessment bbAssessment `xml:"assessment"`
}

type bbAssessment struct {
	Title    string      `xml:"title,attr"`
	Sections []bbSection `xml:"section"`
}

type bbSection struct {
	Items []bbQTIItem `xml:"item"`
}

type bbQTIItem struct {
	Title        string          `xml:"title,attr"`
	Metadata     []bbMetadata    `xml:"itemmetadata>bbmd_questiontype"`
	ScoreMeta    string          `xml:"itemmetadata>qmd_absolutescore_max"`
	Presentation bbPresentation  `xml:"presentation"`
	ResProc      bbResprocessing `xml:"resprocessing"`
	Feedbacks    []bbItemFB      `xml:"itemfeedback"`
}

type bbMetadata struct {
	Value string `xml:",chardata"`
}

type bbPresentation struct {
	Materials []bbMaterial `xml:"flow>flow>material"`
	DirectMat []bbMaterial `xml:"material"`
	ResLids   []bbResLid   `xml:"flow>flow>response_lid"`
	DirectLid []bbResLid   `xml:"response_lid"`
}

type bbMaterial struct {
	Texts []string `xml:"mat_extension>mat_formattedtext"`
	Plain []string `xml:"mattext"`
}

func (m bbMaterial) text() string {
	for _, t := range m.Texts {
		if strings.TrimSpace(t) != "" {
			return t
		}
	}
	for _, t := range m.Plain {
		if strings.TrimSpace(t) != "" {
			return t
		}
	}
	return ""
}

type bbResLid struct {
	RCardinality string            `xml:"rcardinality,attr"`
	Labels       []bbResponseLabel `xml:"render_choice>flow_label>response_label"`
	DirectLabels []bbResponseLabel `xml:"render_choice>response_label"`
}

type bbResponseLabel struct {
	Ident     string       `xml:"ident,attr"`
	Materials []bbMaterial `xml:"flow_mat>material"`
	DirectMat []bbMaterial `xml:"material"`
}

func (l bbResponseLabel) text() string {
	for _, m := range append(l.Materials, l.DirectMat...) {
		if t := m.text(); t != "" {
			return t
		}
	}
	return ""
}

type bbResprocessing struct {
	RespConditions []bbRespCondition `xml:"respcondition"`
}

type bbRespCondition struct {
	Title        string     `xml:"title,attr"`
	VarEquals    []string   `xml:"conditionvar>varequal"`
	AndVarEquals []string   `xml:"conditionvar>and>varequal"`
	SetVars      []bbSetVar `xml:"setvar"`
	DisplayFBs   []bbDispFB `xml:"displayfeedback"`
}

type bbSetVar struct {
	Value string `xml:",chardata"`
}

type bbDispFB struct {
	LinkRefID string `xml:"linkrefid,attr"`
}

type bbItemFB struct {
	Ident     string       `xml:"ident,attr"`
	Materials []bbMaterial `xml:"flow_mat>material"`
	DirectMat []bbMaterial `xml:"material"`
}

func (fb bbItemFB) text() string {
	for _, m := range append(fb.Materials, fb.DirectMat...) {
		if t := m.text(); t != "" {
			return t
		}
	}
	return ""
}

// Legacy Blackboard <POOL> XML structures.
type bbLegacyPool struct {
	XMLName xml.Name       `xml:"POOL"`
	Title   bbTextHolder   `xml:"TITLE"`
	List    bbQuestionList `xml:"QUESTIONLIST"`
	MC      []bbPoolChoice `xml:"QUESTION_MULTIPLECHOICE"`
	MA      []bbPoolChoice `xml:"QUESTION_MULTIPLEANSWER"`
	TF      []bbPoolChoice `xml:"QUESTION_TRUEFALSE"`
	ESS     []bbPoolEssay  `xml:"QUESTION_ESSAY"`
	FIB     []bbPoolFIB    `xml:"QUESTION_FILLINBLANK"`
}

type bbTextHolder struct {
	Value string `xml:"value,attr"`
	Text  string `xml:"TEXT"`
}

type bbQuestionList struct {
	Questions []bbQuestionRef `xml:"QUESTION"`
}

type bbQuestionRef struct {
	ID    string `xml:"id,attr"`
	Class string `xml:"class,attr"`
}

type bbPoolChoice struct {
	ID      string         `xml:"id,attr"`
	Body    bbTextHolder   `xml:"BODY"`
	Answers []bbPoolAnswer `xml:"ANSWER"`
	Correct []bbGradable   `xml:"GRADABLE>CORRECTANSWER"`
	FB      bbTextHolder   `xml:"GRADABLE>FEEDBACK_WHEN_CORRECT"`
}

type bbPoolAnswer struct {
	ID   string `xml:"id,attr"`
	Text string `xml:"TEXT"`
}

type bbGradable struct {
	AnswerID string `xml:"answer_id,attr"`
}

type bbPoolEssay struct {
	ID     string       `xml:"id,attr"`
	Body   bbTextHolder `xml:"BODY"`
	Answer bbTextHolder `xml:"ANSWER"`
}

type bbPoolFIB struct {
	ID      string         `xml:"id,attr"`
	Body    bbTextHolder   `xml:"BODY"`
	Answers []bbPoolAnswer `xml:"ANSWER"`
}

func parseBlackboardXML(raw []byte) (ParseResult, error) {
	if err := validateXMLSafety(raw); err != nil {
		return ParseResult{}, err
	}
	cleaned := stripUTF8BOM(raw)

	// Peek root element name.
	dec := xml.NewDecoder(bytes.NewReader(cleaned))
	var rootName string
	for {
		tok, err := dec.Token()
		if err != nil {
			return ParseResult{}, fileErr(ErrCodeParseFailed, "invalid Blackboard XML: "+err.Error())
		}
		if se, ok := tok.(xml.StartElement); ok {
			rootName = strings.ToLower(se.Name.Local)
			break
		}
	}

	switch rootName {
	case "questestinterop":
		var doc bbQuestestInterop
		if err := xml.Unmarshal(cleaned, &doc); err != nil {
			return ParseResult{}, fileErr(ErrCodeParseFailed, "failed to decode Blackboard QTI XML: "+err.Error())
		}
		return convertBBQuestest(doc), nil
	case "pool":
		var doc bbLegacyPool
		if err := xml.Unmarshal(cleaned, &doc); err != nil {
			return ParseResult{}, fileErr(ErrCodeParseFailed, "failed to decode Blackboard POOL XML: "+err.Error())
		}
		return convertBBLegacyPool(doc), nil
	default:
		return ParseResult{}, fileErr(ErrCodeParseFailed,
			fmt.Sprintf("unrecognized Blackboard XML root element <%s>", rootName))
	}
}

func convertBBQuestest(doc bbQuestestInterop) ParseResult {
	catPath := cleanCategoryPath(doc.Assessment.Title)
	var items []ParsedItem
	for _, sec := range doc.Assessment.Sections {
		for _, it := range sec.Items {
			itemNo := len(items) + 1
			items = append(items, convertBBItem(itemNo, catPath, it))
		}
	}
	return ParseResult{Items: items}
}

func convertBBItem(itemNo int, catPath string, it bbQTIItem) ParsedItem {
	bbType := ""
	if len(it.Metadata) > 0 {
		bbType = strings.TrimSpace(it.Metadata[0].Value)
	}
	rawPrompt := ""
	for _, m := range append(it.Presentation.Materials, it.Presentation.DirectMat...) {
		if t := m.text(); t != "" {
			rawPrompt = t
			break
		}
	}
	prompt, warnings := sanitizeRichText(rawPrompt)
	if sanitize.IsBlank(prompt) {
		return errorItem(itemNo, bbType, rawPrompt, catPath,
			ErrCodeInvalidQuestion, "question prompt is blank after sanitization")
	}

	points := 1.0
	if p, err := strconv.ParseFloat(strings.TrimSpace(it.ScoreMeta), 64); err == nil && p > 0 {
		points = clampPoints(p)
	}

	var explanation *string
	for _, fb := range it.Feedbacks {
		if strings.EqualFold(fb.Ident, "correct") || strings.EqualFold(fb.Ident, "general") {
			if txt := fb.text(); txt != "" {
				cleanFB, fbWarn := sanitizeRichText(txt)
				warnings = append(warnings, fbWarn...)
				if !sanitize.IsBlank(cleanFB) {
					explanation = strPtr(cleanFB)
					break
				}
			}
		}
	}

	correctVars := map[string]bool{}
	var orderedCorrect []string
	for _, rc := range it.ResProc.RespConditions {
		isCorrect := strings.EqualFold(strings.TrimSpace(rc.Title), "correct")
		if !isCorrect {
			for _, sv := range rc.SetVars {
				if val, err := strconv.ParseFloat(strings.TrimSpace(sv.Value), 64); err == nil && val > 0 {
					isCorrect = true
					break
				}
			}
		}
		if !isCorrect {
			continue
		}
		for _, v := range append(rc.VarEquals, rc.AndVarEquals...) {
			trimmed := strings.TrimSpace(v)
			if trimmed != "" && !correctVars[trimmed] {
				correctVars[trimmed] = true
				orderedCorrect = append(orderedCorrect, trimmed)
			}
		}
	}

	lids := append(it.Presentation.ResLids, it.Presentation.DirectLid...)
	lowerType := strings.ToLower(bbType)
	switch {
	case lowerType == "multiple choice" || lowerType == "multiple answer" ||
		(lowerType == "" && len(lids) > 0):
		multiple := lowerType == "multiple answer" || (len(lids) > 0 && strings.EqualFold(lids[0].RCardinality, "Multiple"))
		kind := KindMCQ
		if multiple {
			kind = KindMultiSelect
		}
		var (
			options    []Option
			correctIDs []string
		)
		if len(lids) > 0 {
			for _, lbl := range append(lids[0].Labels, lids[0].DirectLabels...) {
				optText, optWarn := cleanOptionText(lbl.text())
				warnings = append(warnings, optWarn...)
				if optText == "" {
					continue
				}
				id := fmt.Sprintf("o%d", len(options)+1)
				options = append(options, Option{ID: id, Text: optText})
				if correctVars[strings.TrimSpace(lbl.Ident)] {
					correctIDs = append(correctIDs, id)
				}
			}
		}
		if len(options) < 2 || len(correctIDs) == 0 {
			return errorItem(itemNo, kind, prompt, catPath,
				ErrCodeInvalidQuestion, "Blackboard choice question needs at least 2 options and 1 correct answer")
		}
		if multiple || len(correctIDs) > 1 {
			return finalizeItem(itemNo, Question{
				Kind:             KindMultiSelect,
				Prompt:           prompt,
				Options:          options,
				CorrectOptionIDs: correctIDs,
				Scoring:          strPtr(ScoringAllOrNothing),
				Explanation:      explanation,
				DefaultPoints:    points,
				CategoryPath:     catPath,
			}, warnings)
		}
		return finalizeItem(itemNo, Question{
			Kind:            KindMCQ,
			Prompt:          prompt,
			Options:         options,
			CorrectOptionID: strPtr(correctIDs[0]),
			Explanation:     explanation,
			DefaultPoints:   points,
			CategoryPath:    catPath,
		}, warnings)

	case lowerType == "true/false" || lowerType == "true_false" || lowerType == "either/or":
		if len(orderedCorrect) == 0 {
			return errorItem(itemNo, KindTrueFalse, prompt, catPath,
				ErrCodeInvalidQuestion, "Blackboard True/False item is missing a correct answer")
		}
		ans, ok := parseBoolAnswer(orderedCorrect[0])
		if !ok {
			return errorItem(itemNo, KindTrueFalse, prompt, catPath,
				ErrCodeInvalidQuestion, "invalid True/False answer: "+orderedCorrect[0])
		}
		return finalizeItem(itemNo, Question{
			Kind:          KindTrueFalse,
			Prompt:        prompt,
			CorrectAnswer: boolPtr(ans),
			Explanation:   explanation,
			DefaultPoints: points,
			CategoryPath:  catPath,
		}, warnings)

	case lowerType == "fill in the blank" || lowerType == "short response":
		var accepted []string
		for _, v := range orderedCorrect {
			cleaned, _ := cleanOptionText(v)
			if cleaned != "" {
				accepted = append(accepted, cleaned)
			}
		}
		if len(accepted) == 0 && lowerType == "short response" {
			return finalizeItem(itemNo, Question{
				Kind:          KindEssay,
				Prompt:        prompt,
				Explanation:   explanation,
				DefaultPoints: points,
				CategoryPath:  catPath,
			}, warnings)
		}
		if len(accepted) == 0 {
			return errorItem(itemNo, KindShortAnswer, prompt, catPath,
				ErrCodeInvalidQuestion, "Blackboard Fill-in-the-Blank item has no accepted answers")
		}
		return finalizeItem(itemNo, Question{
			Kind:            KindShortAnswer,
			Prompt:          prompt,
			AcceptedAnswers: accepted,
			CaseSensitive:   boolPtr(false),
			Explanation:     explanation,
			DefaultPoints:   points,
			CategoryPath:    catPath,
		}, warnings)

	case lowerType == "essay":
		return finalizeItem(itemNo, Question{
			Kind:          KindEssay,
			Prompt:        prompt,
			Explanation:   explanation,
			DefaultPoints: points,
			CategoryPath:  catPath,
		}, warnings)

	default:
		return errorItem(itemNo, lowerType, prompt, catPath,
			ErrCodeUnsupportedType, fmt.Sprintf("unsupported Blackboard question type %q", bbType))
	}
}

func convertBBLegacyPool(doc bbLegacyPool) ParseResult {
	catPath := cleanCategoryPath(firstNonEmpty(doc.Title.Value, doc.Title.Text))
	var items []ParsedItem
	addChoice := func(list []bbPoolChoice, multiple bool) {
		for _, q := range list {
			itemNo := len(items) + 1
			prompt, warnings := sanitizeRichText(q.Body.Text)
			if sanitize.IsBlank(prompt) {
				items = append(items, errorItem(itemNo, KindMCQ, q.Body.Text, catPath,
					ErrCodeInvalidQuestion, "question prompt is blank"))
				continue
			}
			correctSet := map[string]bool{}
			for _, c := range q.Correct {
				correctSet[c.AnswerID] = true
			}
			var (
				options    []Option
				correctIDs []string
			)
			for _, a := range q.Answers {
				txt, w := cleanOptionText(a.Text)
				warnings = append(warnings, w...)
				if txt == "" {
					continue
				}
				id := fmt.Sprintf("o%d", len(options)+1)
				options = append(options, Option{ID: id, Text: txt})
				if correctSet[a.ID] {
					correctIDs = append(correctIDs, id)
				}
			}
			if len(options) < 2 || len(correctIDs) == 0 {
				items = append(items, errorItem(itemNo, KindMCQ, prompt, catPath,
					ErrCodeInvalidQuestion, "needs at least 2 options and 1 correct option"))
				continue
			}
			var explanation *string
			if strings.TrimSpace(q.FB.Text) != "" {
				cleanFB, w := sanitizeRichText(q.FB.Text)
				warnings = append(warnings, w...)
				if !sanitize.IsBlank(cleanFB) {
					explanation = strPtr(cleanFB)
				}
			}
			if multiple || len(correctIDs) > 1 {
				items = append(items, finalizeItem(itemNo, Question{
					Kind: KindMultiSelect, Prompt: prompt, Options: options,
					CorrectOptionIDs: correctIDs, Scoring: strPtr(ScoringAllOrNothing),
					Explanation: explanation, DefaultPoints: 1, CategoryPath: catPath,
				}, warnings))
			} else {
				items = append(items, finalizeItem(itemNo, Question{
					Kind: KindMCQ, Prompt: prompt, Options: options,
					CorrectOptionID: strPtr(correctIDs[0]),
					Explanation:     explanation, DefaultPoints: 1, CategoryPath: catPath,
				}, warnings))
			}
		}
	}
	addChoice(doc.MC, false)
	addChoice(doc.MA, true)
	for _, q := range doc.TF {
		itemNo := len(items) + 1
		prompt, warnings := sanitizeRichText(q.Body.Text)
		if sanitize.IsBlank(prompt) {
			items = append(items, errorItem(itemNo, KindTrueFalse, q.Body.Text, catPath, ErrCodeInvalidQuestion, "question prompt is blank"))
			continue
		}
		correctSet := map[string]bool{}
		for _, c := range q.Correct {
			correctSet[c.AnswerID] = true
		}
		var ans *bool
		for _, a := range q.Answers {
			if correctSet[a.ID] {
				if parsed, ok := parseBoolAnswer(a.Text); ok {
					ans = boolPtr(parsed)
					break
				}
			}
		}
		if ans == nil {
			items = append(items, errorItem(itemNo, KindTrueFalse, prompt, catPath, ErrCodeInvalidQuestion, "missing true/false answer"))
			continue
		}
		items = append(items, finalizeItem(itemNo, Question{
			Kind: KindTrueFalse, Prompt: prompt, CorrectAnswer: ans, DefaultPoints: 1, CategoryPath: catPath,
		}, warnings))
	}
	for _, q := range doc.FIB {
		itemNo := len(items) + 1
		prompt, warnings := sanitizeRichText(q.Body.Text)
		if sanitize.IsBlank(prompt) {
			items = append(items, errorItem(itemNo, KindShortAnswer, q.Body.Text, catPath, ErrCodeInvalidQuestion, "question prompt is blank"))
			continue
		}
		var accepted []string
		for _, a := range q.Answers {
			if txt, _ := cleanOptionText(a.Text); txt != "" {
				accepted = append(accepted, txt)
			}
		}
		if len(accepted) == 0 {
			items = append(items, errorItem(itemNo, KindShortAnswer, prompt, catPath, ErrCodeInvalidQuestion, "missing accepted answers"))
			continue
		}
		items = append(items, finalizeItem(itemNo, Question{
			Kind: KindShortAnswer, Prompt: prompt, AcceptedAnswers: accepted, CaseSensitive: boolPtr(false),
			DefaultPoints: 1, CategoryPath: catPath,
		}, warnings))
	}
	for _, q := range doc.ESS {
		itemNo := len(items) + 1
		prompt, warnings := sanitizeRichText(q.Body.Text)
		if sanitize.IsBlank(prompt) {
			items = append(items, errorItem(itemNo, KindEssay, q.Body.Text, catPath, ErrCodeInvalidQuestion, "question prompt is blank"))
			continue
		}
		var rubric *string
		if strings.TrimSpace(q.Answer.Text) != "" {
			cleanR, w := sanitizeRichText(q.Answer.Text)
			warnings = append(warnings, w...)
			if !sanitize.IsBlank(cleanR) {
				rubric = strPtr(cleanR)
			}
		}
		items = append(items, finalizeItem(itemNo, Question{
			Kind: KindEssay, Prompt: prompt, Rubric: rubric, DefaultPoints: 1, CategoryPath: catPath,
		}, warnings))
	}
	return ParseResult{Items: items}
}
