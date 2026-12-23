package qformat

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"fmt"
	"html"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

var zipSignature = []byte{'P', 'K', 0x03, 0x04}

// parseBlackboardWithMedia parses Blackboard tab-delimited text (MC, MA, TF,
// SR, FIB, ESS), Blackboard/ExamView Pool XML (<questestinterop> or <POOL>),
// and Blackboard/ExamView ZIP export packages (validated against zip-slip,
// symlinks, and zip bombs) with optional bundled-image resolution.
func parseBlackboardWithMedia(raw []byte, resolver MediaResolver) (ParseResult, error) {
	if bytes.HasPrefix(raw, zipSignature) {
		pkg, err := extractSafeBlackboardZip(raw)
		if err != nil {
			return ParseResult{}, err
		}
		mediaCtx := newZipMediaContext(&pkg, resolver)

		var all []ParsedItem
		for _, entry := range pkg.PoolEntries {
			trimmed := bytes.TrimSpace(stripUTF8BOM(entry.Data))
			if len(trimmed) == 0 {
				continue
			}
			poolMedia := mediaCtx.forPool(entry.Path)
			var sub ParseResult
			if bytes.HasPrefix(trimmed, []byte("<")) {
				sub, err = parseBlackboardXMLWithMedia(entry.Data, poolMedia, true)
			} else {
				sub, err = parseBlackboardTSVWithMedia(entry.Data, poolMedia)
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
		res := ParseResult{Items: all}
		if len(mediaCtx.resolvedRaw) > 0 {
			res.BundledMedia = mediaCtx.resolvedRaw
			res.BundledMediaURLs = mediaCtx.resolvedURLs
		}
		return res, nil
	}

	trimmed := bytes.TrimSpace(stripUTF8BOM(raw))
	if bytes.HasPrefix(trimmed, []byte("<")) {
		return parseBlackboardXMLWithMedia(raw, nil, false)
	}
	return parseBlackboardTSVWithMedia(raw, nil)
}

func parseBlackboardTSVWithMedia(raw []byte, media *zipMediaContext) (ParseResult, error) {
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
		items = append(items, parseBlackboardTSVRow(itemNo, code, cols[1:], media))
	}
	return ParseResult{Items: items}, nil
}

func parseBlackboardTSVRow(itemNo int, code string, cols []string, media *zipMediaContext) ParsedItem {
	rawPrompt := strings.TrimSpace(cols[0])
	prompt, warnings, mediaKeys := sanitizeRichTextWithMedia(rawPrompt, media)
	if sanitize.IsBlank(prompt) {
		return errorItem(itemNo, code, rawPrompt, "",
			ErrCodeInvalidQuestion, "question prompt is blank after sanitization")
	}

	switch code {
	case "MC":
		return parseBlackboardChoiceRow(itemNo, prompt, warnings, mediaKeys, cols[1:], false, media)
	case "MA":
		return parseBlackboardChoiceRow(itemNo, prompt, warnings, mediaKeys, cols[1:], true, media)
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
		return finalizeItemWithMedia(itemNo, Question{
			Kind:          KindTrueFalse,
			Prompt:        prompt,
			CorrectAnswer: boolPtr(ans),
			DefaultPoints: 1,
		}, warnings, mediaKeys)
	case "FIB":
		var accepted []string
		for _, c := range cols[1:] {
			cleaned, _ := cleanPlainAnswerText(c)
			if cleaned != "" {
				accepted = append(accepted, cleaned)
			}
		}
		if len(accepted) == 0 {
			return errorItem(itemNo, KindShortAnswer, prompt, "",
				ErrCodeInvalidQuestion, "FIB row requires at least one accepted answer")
		}
		return finalizeItemWithMedia(itemNo, Question{
			Kind:            KindShortAnswer,
			Prompt:          prompt,
			AcceptedAnswers: accepted,
			CaseSensitive:   boolPtr(false),
			DefaultPoints:   1,
		}, warnings, mediaKeys)
	case "SR":
		// Blackboard SR (Short Response): if explicit accepted answers are supplied,
		// import as short_answer; otherwise import as essay with optional sample answer.
		var answers []string
		for _, c := range cols[1:] {
			cleaned, _ := cleanPlainAnswerText(c)
			if cleaned != "" {
				answers = append(answers, cleaned)
			}
		}
		if len(answers) > 0 {
			return finalizeItemWithMedia(itemNo, Question{
				Kind:            KindShortAnswer,
				Prompt:          prompt,
				AcceptedAnswers: answers,
				CaseSensitive:   boolPtr(false),
				DefaultPoints:   1,
			}, warnings, mediaKeys)
		}
		return finalizeItemWithMedia(itemNo, Question{
			Kind:          KindEssay,
			Prompt:        prompt,
			DefaultPoints: 1,
		}, warnings, mediaKeys)
	case "ESS":
		var rubric *string
		if len(cols) >= 2 && strings.TrimSpace(cols[1]) != "" {
			cleanRubric, rWarn, rMedia := sanitizeRichTextWithMedia(cols[1], media)
			warnings = append(warnings, rWarn...)
			mediaKeys = mergeUniqueStrings(mediaKeys, rMedia)
			if !sanitize.IsBlank(cleanRubric) {
				rubric = strPtr(cleanRubric)
			}
		}
		return finalizeItemWithMedia(itemNo, Question{
			Kind:          KindEssay,
			Prompt:        prompt,
			Rubric:        rubric,
			DefaultPoints: 1,
		}, warnings, mediaKeys)
	default:
		return errorItem(itemNo, strings.ToLower(code), prompt, "",
			ErrCodeUnsupportedType, fmt.Sprintf("unsupported Blackboard question type %q", code))
	}
}

func parseBlackboardChoiceRow(
	itemNo int,
	prompt string,
	warnings []string,
	mediaKeys []string,
	pairs []string,
	multiple bool,
	media *zipMediaContext,
) ParsedItem {
	kind := KindMCQ
	if multiple {
		kind = KindMultiSelect
	}
	var (
		options    []Option
		correctIDs []string
	)
	for i := 0; i+1 < len(pairs); i += 2 {
		optText, optWarn, optMedia := cleanOptionTextWithMedia(pairs[i], media)
		warnings = append(warnings, optWarn...)
		mediaKeys = mergeUniqueStrings(mediaKeys, optMedia)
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
		return finalizeItemWithMedia(itemNo, Question{
			Kind:            KindMCQ,
			Prompt:          prompt,
			Options:         options,
			CorrectOptionID: strPtr(correctIDs[0]),
			DefaultPoints:   1,
		}, warnings, mediaKeys)
	}
	return finalizeItemWithMedia(itemNo, Question{
		Kind:             KindMultiSelect,
		Prompt:           prompt,
		Options:          options,
		CorrectOptionIDs: correctIDs,
		Scoring:          strPtr(ScoringAllOrNothing),
		DefaultPoints:    1,
	}, warnings, mediaKeys)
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

// ---- Blackboard 6+ / ExamView Pool XML (<questestinterop> QTI 1.2 & <POOL>) ----

type bbQuestestInterop struct {
	XMLName    xml.Name     `xml:"questestinterop"`
	Assessment bbAssessment `xml:"assessment"`
	Sections   []bbSection  `xml:"section"`
}

type bbAssessment struct {
	Title    string      `xml:"title,attr"`
	Sections []bbSection `xml:"section"`
}

type bbSection struct {
	Title    string      `xml:"title,attr"`
	Items    []bbQTIItem `xml:"item"`
	Sections []bbSection `xml:"section"`
}

type bbQTIItem struct {
	Title        string          `xml:"title,attr"`
	Metadata     bbItemMetadata  `xml:"itemmetadata"`
	Presentation bbPresentation  `xml:"presentation"`
	ResProc      bbResprocessing `xml:"resprocessing"`
	Feedbacks    []bbItemFB      `xml:"itemfeedback"`
}

type bbItemMetadata struct {
	QuestionTypes []string         `xml:"bbmd_questiontype"`
	ScoreMax      string           `xml:"qmd_absolutescore_max"`
	Weighting     string           `xml:"qmd_weighting"`
	QTIFields     []bbQTIMetaField `xml:"qtimetadata>qtimetadatafield"`
}

type bbQTIMetaField struct {
	Label string `xml:"fieldlabel"`
	Entry string `xml:"fieldentry"`
}

func (m bbItemMetadata) questionType() string {
	for _, t := range m.QuestionTypes {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			return trimmed
		}
	}
	for _, f := range m.QTIFields {
		label := strings.ToLower(strings.TrimSpace(f.Label))
		if label == "bbmd_questiontype" || label == "qmd_questiontype" || label == "question_type" {
			if trimmed := strings.TrimSpace(f.Entry); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

// maxScore returns the points the metadata states outright, or 0.
func (m bbItemMetadata) maxScore() float64 {
	return m.firstPoints(m.ScoreMax, "qmd_absolutescore_max", "points_possible")
}

// weight returns the item's weighting, or 0. Blackboard writes a weighting of 0
// on items that have none.
func (m bbItemMetadata) weight() float64 {
	return m.firstPoints(m.Weighting, "qmd_weighting", "cc_weighting")
}

// firstPoints returns the first usable points value among element and the
// qtimetadata fields with the given labels, or 0.
func (m bbItemMetadata) firstPoints(element string, labels ...string) float64 {
	if p := parseBBPoints(element); p > 0 {
		return p
	}
	for _, label := range labels {
		for _, f := range m.QTIFields {
			if !strings.EqualFold(strings.TrimSpace(f.Label), label) {
				continue
			}
			if p := parseBBPoints(f.Entry); p > 0 {
				return p
			}
		}
	}
	return 0
}

// parseBBPoints reads a points value, rounded to what default_points stores. It
// returns 0 for anything that is not a positive number.
func parseBBPoints(raw string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0.005 {
		return 0
	}
	return clampPoints(v)
}

type bbPresentation struct {
	Flows     []bbFlow     `xml:"flow"`
	Materials []bbMaterial `xml:"material"`
	ResLids   []bbResLid   `xml:"response_lid"`
}

type bbFlow struct {
	Class     string       `xml:"class,attr"`
	Materials []bbMaterial `xml:"material"`
	ResLids   []bbResLid   `xml:"response_lid"`
	Flows     []bbFlow     `xml:"flow"`
}

func (p bbPresentation) collectMaterials() []bbMaterial {
	var out []bbMaterial
	out = append(out, p.Materials...)
	var walk func(flows []bbFlow)
	walk = func(flows []bbFlow) {
		for _, fl := range flows {
			out = append(out, fl.Materials...)
			walk(fl.Flows)
		}
	}
	walk(p.Flows)
	return out
}

func (p bbPresentation) collectResLids() []bbResLid {
	var out []bbResLid
	out = append(out, p.ResLids...)
	var walk func(flows []bbFlow)
	walk = func(flows []bbFlow) {
		for _, fl := range flows {
			out = append(out, fl.ResLids...)
			walk(fl.Flows)
		}
	}
	walk(p.Flows)
	return out
}

type bbMaterial struct {
	ExtFormatted []string     `xml:"mat_extension>mat_formattedtext"`
	Formatted    []string     `xml:"mat_formattedtext"`
	Plain        []string     `xml:"mattext"`
	Images       []bbMatImage `xml:"matimage"`
}

type bbMatImage struct {
	URI   string `xml:"uri,attr"`
	Label string `xml:"label,attr"`
}

func (m bbMaterial) text() string {
	var parts []string
	for _, t := range m.ExtFormatted {
		if strings.TrimSpace(t) != "" {
			parts = append(parts, t)
		}
	}
	for _, t := range m.Formatted {
		if strings.TrimSpace(t) != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) == 0 {
		for _, t := range m.Plain {
			if strings.TrimSpace(t) != "" {
				parts = append(parts, t)
			}
		}
	}
	for _, img := range m.Images {
		uri := strings.TrimSpace(img.URI)
		if uri == "" {
			continue
		}
		alt := strings.TrimSpace(img.Label)
		parts = append(parts, fmt.Sprintf(`<img src="%s" alt="%s">`,
			html.EscapeString(uri), html.EscapeString(alt)))
	}
	return strings.Join(parts, "\n")
}

type bbResLid struct {
	RCardinality string            `xml:"rcardinality,attr"`
	FlowLabels   []bbFlowLabel     `xml:"render_choice>flow_label"`
	DirectLabels []bbResponseLabel `xml:"render_choice>response_label"`
}

type bbFlowLabel struct {
	Labels     []bbResponseLabel `xml:"response_label"`
	FlowLabels []bbFlowLabel     `xml:"flow_label"`
}

func (r bbResLid) collectLabels() []bbResponseLabel {
	var out []bbResponseLabel
	var walk func(flows []bbFlowLabel)
	walk = func(flows []bbFlowLabel) {
		for _, fl := range flows {
			out = append(out, fl.Labels...)
			walk(fl.FlowLabels)
		}
	}
	walk(r.FlowLabels)
	out = append(out, r.DirectLabels...)
	return out
}

type bbFlowMat struct {
	Materials []bbMaterial `xml:"material"`
	FlowMats  []bbFlowMat  `xml:"flow_mat"`
}

func collectFlowMatMaterials(direct []bbMaterial, flows []bbFlowMat) []bbMaterial {
	var out []bbMaterial
	var walk func(list []bbFlowMat)
	walk = func(list []bbFlowMat) {
		for _, fm := range list {
			out = append(out, fm.Materials...)
			walk(fm.FlowMats)
		}
	}
	walk(flows)
	out = append(out, direct...)
	return out
}

func joinMaterials(materials []bbMaterial) string {
	var parts []string
	for _, m := range materials {
		if t := m.text(); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

type bbResponseLabel struct {
	Ident     string       `xml:"ident,attr"`
	FlowMats  []bbFlowMat  `xml:"flow_mat"`
	DirectMat []bbMaterial `xml:"material"`
}

func (l bbResponseLabel) text() string {
	return joinMaterials(collectFlowMatMaterials(l.DirectMat, l.FlowMats))
}

type bbResprocessing struct {
	DecVars        []bbDecVar        `xml:"outcomes>decvar"`
	RespConditions []bbRespCondition `xml:"respcondition"`
}

type bbDecVar struct {
	VarName  string `xml:"varname,attr"`
	MaxValue string `xml:"maxvalue,attr"`
}

// declaredMax returns the highest score the outcomes declare, taking the SCORE
// variable over any other, or 0.
func (r bbResprocessing) declaredMax() float64 {
	other := 0.0
	for _, dv := range r.DecVars {
		p := parseBBPoints(dv.MaxValue)
		if p == 0 {
			continue
		}
		if isBBScoreVar(dv.VarName) {
			return p
		}
		if other == 0 {
			other = p
		}
	}
	return other
}

// awardedScore returns the most a response condition sets SCORE to, or 0. When
// several conditions add to SCORE, their parts say nothing certain about the
// total: they can be alternatives as well as shares.
func (r bbResprocessing) awardedScore() float64 {
	highest, awards, adds := 0.0, 0, false
	for _, rc := range r.RespConditions {
		for _, sv := range rc.SetVars {
			p := parseBBPoints(sv.Value)
			if p == 0 || !isBBScoreVar(firstNonEmpty(sv.VarName, sv.VariableName)) {
				continue
			}
			awards++
			adds = adds || strings.EqualFold(strings.TrimSpace(sv.Action), "add")
			highest = max(highest, p)
		}
	}
	if adds && awards > 1 {
		return 0
	}
	return highest
}

// isBBScoreVar reports whether name is the score variable, which is also what
// an unnamed variable means in QTI 1.2.
func isBBScoreVar(name string) bool {
	name = strings.TrimSpace(name)
	return name == "" || strings.EqualFold(name, "SCORE") || strings.EqualFold(name, "SCORE.max")
}

// bbPercentScale is the top of the percentage scale many QTI writers score on.
const bbPercentScale = 100

// points returns the item's points: the stated maximum, else the declared one,
// else its weighting, else what a correct response awards, else 1. A score of
// 100 is a percentage, not points, when the item also has a weighting or awards
// exactly 100.
func (it bbQTIItem) points() float64 {
	if p := it.Metadata.maxScore(); p > 0 {
		return p
	}
	weight, declared, awarded := it.Metadata.weight(), it.ResProc.declaredMax(), it.ResProc.awardedScore()
	switch {
	case declared > 0 && (declared != bbPercentScale || (weight == 0 && awarded != bbPercentScale)):
		return declared
	case weight > 0:
		return weight
	case awarded > 0 && awarded != bbPercentScale:
		return awarded
	default:
		return 1
	}
}

type bbRespCondition struct {
	Title        string     `xml:"title,attr"`
	VarEquals    []string   `xml:"conditionvar>varequal"`
	AndVarEquals []string   `xml:"conditionvar>and>varequal"`
	OrVarEquals  []string   `xml:"conditionvar>or>varequal"`
	SetVars      []bbSetVar `xml:"setvar"`
	DisplayFBs   []bbDispFB `xml:"displayfeedback"`
}

type bbSetVar struct {
	VarName string `xml:"varname,attr"`
	// VariableName is how Blackboard spells varname.
	VariableName string `xml:"variablename,attr"`
	Action       string `xml:"action,attr"`
	Value        string `xml:",chardata"`
}

type bbDispFB struct {
	LinkRefID string `xml:"linkrefid,attr"`
}

type bbItemFB struct {
	Ident     string               `xml:"ident,attr"`
	FlowMats  []bbFlowMat          `xml:"flow_mat"`
	DirectMat []bbMaterial         `xml:"material"`
	Solutions []bbSolutionMaterial `xml:"solution>solutionmaterial"`
}

type bbSolutionMaterial struct {
	FlowMats  []bbFlowMat  `xml:"flow_mat"`
	DirectMat []bbMaterial `xml:"material"`
}

func (fb bbItemFB) text() string {
	materials := collectFlowMatMaterials(fb.DirectMat, fb.FlowMats)
	for _, sol := range fb.Solutions {
		materials = append(materials, collectFlowMatMaterials(sol.DirectMat, sol.FlowMats)...)
	}
	return joinMaterials(materials)
}

// rank orders feedback for reading: general first, then for a correct and an
// incorrect answer, then the solution, then that of single answers, whose
// idents are generated.
func (fb bbItemFB) rank() int {
	ident := strings.ToLower(strings.TrimSpace(fb.Ident))
	switch strings.TrimSuffix(ident, "_fb") {
	case "general":
		return 0
	case "correct":
		return 1
	case "incorrect", "general_incorrect":
		return 2
	case "solution":
		return 3
	default:
		return 4
	}
}

// feedbackTexts returns the raw text of every feedback of the item, in reading
// order.
func (it bbQTIItem) feedbackTexts() []string {
	ordered := slices.Clone(it.Feedbacks)
	slices.SortStableFunc(ordered, func(a, b bbItemFB) int { return cmp.Compare(a.rank(), b.rank()) })
	texts := make([]string, len(ordered))
	for i, fb := range ordered {
		texts[i] = fb.text()
	}
	return texts
}

// feedbackBlockRe finds the block elements platform/sanitize keeps.
var feedbackBlockRe = regexp.MustCompile(`(?i)<(p|h[2-4]|ul|ol|blockquote|pre|table|hr)\b`)

// explanationFromFeedback sanitizes the raw feedback texts of a question and
// joins them into its explanation, or nil when nothing is left. ExamView writes
// the same rationale as the feedback for a correct and for an incorrect answer,
// so a text that differs only in whitespace from an earlier one is left out. An
// image on its own counts as content.
func explanationFromFeedback(raws []string, media *zipMediaContext) (*string, []string, []string) {
	var parts, seen, warnings, mediaKeys []string
	for _, raw := range raws {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		clean, warned, keys := sanitizeRichTextWithMedia(raw, media)
		warnings = mergeUniqueStrings(warnings, warned)
		mediaKeys = mergeUniqueStrings(mediaKeys, keys)
		if sanitize.IsBlank(clean) {
			continue
		}
		clean = strings.TrimSpace(clean)
		key := feedbackKey(clean)
		if slices.Contains(seen, key) {
			continue
		}
		seen = append(seen, key)
		parts = append(parts, clean)
	}
	switch len(parts) {
	case 0:
		return nil, warnings, mediaKeys
	case 1:
		return strPtr(parts[0]), warnings, mediaKeys
	}
	for i, part := range parts {
		if !feedbackBlockRe.MatchString(part) {
			parts[i] = "<p>" + part + "</p>"
		}
	}
	return strPtr(strings.Join(parts, "\n")), warnings, mediaKeys
}

// feedbackKey is a sanitized feedback text with its whitespace normalized.
func feedbackKey(clean string) string {
	clean = strings.NewReplacer("&nbsp;", " ", "\u00a0", " ").Replace(unwrapSingleParagraph(clean))
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(clean, " "))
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

// bbQuestionRef lists a question of the pool; this is where its points are.
type bbQuestionRef struct {
	ID     string `xml:"id,attr"`
	Class  string `xml:"class,attr"`
	Points string `xml:"points,attr"`
}

// pointsByID maps each listed question to its points. Questions without usable
// points are absent.
func (l bbQuestionList) pointsByID() map[string]float64 {
	points := make(map[string]float64, len(l.Questions))
	for _, ref := range l.Questions {
		if p := parseBBPoints(ref.Points); p > 0 {
			points[ref.ID] = p
		}
	}
	return points
}

type bbPoolChoice struct {
	ID      string         `xml:"id,attr"`
	Body    bbTextHolder   `xml:"BODY"`
	Answers []bbPoolAnswer `xml:"ANSWER"`
	Grading bbPoolGrading  `xml:"GRADABLE"`
}

type bbPoolGrading struct {
	Correct       []bbGradable     `xml:"CORRECTANSWER"`
	WhenCorrect   []bbPoolFeedback `xml:"FEEDBACK_WHEN_CORRECT"`
	WhenIncorrect []bbPoolFeedback `xml:"FEEDBACK_WHEN_INCORRECT"`
}

// bbPoolFeedback holds its text directly, as ExamView writes it, or in <TEXT>.
type bbPoolFeedback struct {
	Direct string   `xml:",chardata"`
	Texts  []string `xml:"TEXT"`
}

func (g bbPoolGrading) feedbackTexts() []string {
	var texts []string
	for _, fb := range slices.Concat(g.WhenCorrect, g.WhenIncorrect) {
		texts = append(texts, fb.Direct)
		texts = append(texts, fb.Texts...)
	}
	return texts
}

type bbPoolAnswer struct {
	ID   string `xml:"id,attr"`
	Text string `xml:"TEXT"`
}

type bbGradable struct {
	AnswerID string `xml:"answer_id,attr"`
}

type bbPoolEssay struct {
	ID      string        `xml:"id,attr"`
	Body    bbTextHolder  `xml:"BODY"`
	Answer  bbTextHolder  `xml:"ANSWER"`
	Grading bbPoolGrading `xml:"GRADABLE"`
}

type bbPoolFIB struct {
	ID      string         `xml:"id,attr"`
	Body    bbTextHolder   `xml:"BODY"`
	Answers []bbPoolAnswer `xml:"ANSWER"`
	Grading bbPoolGrading  `xml:"GRADABLE"`
}

func parseBlackboardXMLWithMedia(raw []byte, media *zipMediaContext, skipNonPool bool) (ParseResult, error) {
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
		return convertBBQuestest(doc, media), nil
	case "pool":
		var doc bbLegacyPool
		if err := xml.Unmarshal(cleaned, &doc); err != nil {
			return ParseResult{}, fileErr(ErrCodeParseFailed, "failed to decode Blackboard POOL XML: "+err.Error())
		}
		return convertBBLegacyPool(doc, media), nil
	default:
		if skipNonPool {
			// Blackboard/ExamView ZIP archives often include auxiliary .dat/.xml
			// descriptors (e.g. course settings, assessment metadata, manifests).
			return ParseResult{}, nil
		}
		return ParseResult{}, fileErr(ErrCodeParseFailed,
			fmt.Sprintf("unrecognized Blackboard XML root element <%s>", rootName))
	}
}

func convertBBQuestest(doc bbQuestestInterop, media *zipMediaContext) ParseResult {
	catPath := cleanCategoryPath(doc.Assessment.Title)
	var items []ParsedItem
	var walkSection func(sec bbSection)
	walkSection = func(sec bbSection) {
		for _, it := range sec.Items {
			itemNo := len(items) + 1
			items = append(items, convertBBItem(itemNo, catPath, it, media))
		}
		for _, sub := range sec.Sections {
			walkSection(sub)
		}
	}
	for _, sec := range doc.Assessment.Sections {
		walkSection(sec)
	}
	for _, sec := range doc.Sections {
		walkSection(sec)
	}
	return ParseResult{Items: items}
}

func convertBBItem(itemNo int, catPath string, it bbQTIItem, media *zipMediaContext) ParsedItem {
	bbType := it.Metadata.questionType()
	rawPrompt := joinMaterials(it.Presentation.collectMaterials())
	prompt, warnings, mediaKeys := sanitizeRichTextWithMedia(rawPrompt, media)
	if sanitize.IsBlank(prompt) {
		return errorItem(itemNo, bbType, rawPrompt, catPath,
			ErrCodeInvalidQuestion, "question prompt is blank after sanitization")
	}

	points := it.points()
	explanation, fbWarnings, fbMedia := explanationFromFeedback(it.feedbackTexts(), media)
	warnings = append(warnings, fbWarnings...)
	mediaKeys = mergeUniqueStrings(mediaKeys, fbMedia)

	correctVars := map[string]bool{}
	var orderedCorrect []string
	for _, rc := range it.ResProc.RespConditions {
		isCorrect := strings.EqualFold(strings.TrimSpace(rc.Title), "correct")
		if !isCorrect {
			for _, sv := range rc.SetVars {
				trimmedVal := strings.TrimSpace(sv.Value)
				if strings.EqualFold(trimmedVal, "SCORE.max") {
					isCorrect = true
					break
				}
				if val, err := strconv.ParseFloat(trimmedVal, 64); err == nil && val > 0 {
					isCorrect = true
					break
				}
			}
		}
		if !isCorrect {
			continue
		}
		vars := append(append(slices.Clone(rc.VarEquals), rc.AndVarEquals...), rc.OrVarEquals...)
		for _, v := range vars {
			trimmed := strings.TrimSpace(v)
			if trimmed != "" && !correctVars[trimmed] {
				correctVars[trimmed] = true
				orderedCorrect = append(orderedCorrect, trimmed)
			}
		}
	}

	lids := it.Presentation.collectResLids()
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
			for _, lbl := range lids[0].collectLabels() {
				optText, optWarn, optMedia := cleanOptionTextWithMedia(lbl.text(), media)
				warnings = append(warnings, optWarn...)
				mediaKeys = mergeUniqueStrings(mediaKeys, optMedia)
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
			return finalizeItemWithMedia(itemNo, Question{
				Kind:             KindMultiSelect,
				Prompt:           prompt,
				Options:          options,
				CorrectOptionIDs: correctIDs,
				Scoring:          strPtr(ScoringAllOrNothing),
				Explanation:      explanation,
				DefaultPoints:    points,
				CategoryPath:     catPath,
			}, warnings, mediaKeys)
		}
		return finalizeItemWithMedia(itemNo, Question{
			Kind:            KindMCQ,
			Prompt:          prompt,
			Options:         options,
			CorrectOptionID: strPtr(correctIDs[0]),
			Explanation:     explanation,
			DefaultPoints:   points,
			CategoryPath:    catPath,
		}, warnings, mediaKeys)

	case lowerType == "true/false" || lowerType == "true_false" || lowerType == "either/or" || lowerType == "yes/no":
		if len(orderedCorrect) == 0 {
			return errorItem(itemNo, KindTrueFalse, prompt, catPath,
				ErrCodeInvalidQuestion, "Blackboard True/False item is missing a correct answer")
		}
		ans, ok := parseBoolAnswer(orderedCorrect[0])
		if !ok {
			return errorItem(itemNo, KindTrueFalse, prompt, catPath,
				ErrCodeInvalidQuestion, "invalid True/False answer: "+orderedCorrect[0])
		}
		return finalizeItemWithMedia(itemNo, Question{
			Kind:          KindTrueFalse,
			Prompt:        prompt,
			CorrectAnswer: boolPtr(ans),
			Explanation:   explanation,
			DefaultPoints: points,
			CategoryPath:  catPath,
		}, warnings, mediaKeys)

	case lowerType == "fill in the blank" || lowerType == "short response" || lowerType == "short answer":
		var accepted []string
		for _, v := range orderedCorrect {
			cleaned, _ := cleanPlainAnswerText(v)
			if cleaned != "" {
				accepted = append(accepted, cleaned)
			}
		}
		if len(accepted) == 0 && (lowerType == "short response" || lowerType == "short answer") {
			return finalizeItemWithMedia(itemNo, Question{
				Kind:          KindEssay,
				Prompt:        prompt,
				Explanation:   explanation,
				DefaultPoints: points,
				CategoryPath:  catPath,
			}, warnings, mediaKeys)
		}
		if len(accepted) == 0 {
			return errorItem(itemNo, KindShortAnswer, prompt, catPath,
				ErrCodeInvalidQuestion, "Blackboard Fill-in-the-Blank item has no accepted answers")
		}
		return finalizeItemWithMedia(itemNo, Question{
			Kind:            KindShortAnswer,
			Prompt:          prompt,
			AcceptedAnswers: accepted,
			CaseSensitive:   boolPtr(false),
			Explanation:     explanation,
			DefaultPoints:   points,
			CategoryPath:    catPath,
		}, warnings, mediaKeys)

	case lowerType == "essay":
		return finalizeItemWithMedia(itemNo, Question{
			Kind:          KindEssay,
			Prompt:        prompt,
			Explanation:   explanation,
			DefaultPoints: points,
			CategoryPath:  catPath,
		}, warnings, mediaKeys)

	default:
		return errorItem(itemNo, lowerType, prompt, catPath,
			ErrCodeUnsupportedType, fmt.Sprintf("unsupported Blackboard question type %q", bbType))
	}
}

func convertBBLegacyPool(doc bbLegacyPool, media *zipMediaContext) ParseResult {
	catPath := cleanCategoryPath(firstNonEmpty(doc.Title.Value, doc.Title.Text))
	pointsByID := doc.List.pointsByID()
	var items []ParsedItem
	// finish adds what every kind shares: points, category and explanation.
	finish := func(id string, grading bbPoolGrading, q Question, warnings, mediaKeys []string) {
		explanation, fbWarnings, fbMedia := explanationFromFeedback(grading.feedbackTexts(), media)
		q.Explanation = explanation
		q.CategoryPath = catPath
		q.DefaultPoints = 1
		if p, ok := pointsByID[id]; ok {
			q.DefaultPoints = p
		}
		items = append(items, finalizeItemWithMedia(len(items)+1, q,
			append(warnings, fbWarnings...), mergeUniqueStrings(mediaKeys, fbMedia)))
	}
	addChoice := func(list []bbPoolChoice, multiple bool) {
		for _, q := range list {
			itemNo := len(items) + 1
			prompt, warnings, mediaKeys := sanitizeRichTextWithMedia(q.Body.Text, media)
			if sanitize.IsBlank(prompt) {
				items = append(items, errorItem(itemNo, KindMCQ, q.Body.Text, catPath,
					ErrCodeInvalidQuestion, "question prompt is blank"))
				continue
			}
			correctSet := map[string]bool{}
			for _, c := range q.Grading.Correct {
				correctSet[c.AnswerID] = true
			}
			var (
				options    []Option
				correctIDs []string
			)
			for _, a := range q.Answers {
				txt, w, optMedia := cleanOptionTextWithMedia(a.Text, media)
				warnings = append(warnings, w...)
				mediaKeys = mergeUniqueStrings(mediaKeys, optMedia)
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
			question := Question{
				Kind: KindMCQ, Prompt: prompt, Options: options, CorrectOptionID: strPtr(correctIDs[0]),
			}
			if multiple || len(correctIDs) > 1 {
				question = Question{
					Kind: KindMultiSelect, Prompt: prompt, Options: options,
					CorrectOptionIDs: correctIDs, Scoring: strPtr(ScoringAllOrNothing),
				}
			}
			finish(q.ID, q.Grading, question, warnings, mediaKeys)
		}
	}
	addChoice(doc.MC, false)
	addChoice(doc.MA, true)
	for _, q := range doc.TF {
		itemNo := len(items) + 1
		prompt, warnings, mediaKeys := sanitizeRichTextWithMedia(q.Body.Text, media)
		if sanitize.IsBlank(prompt) {
			items = append(items, errorItem(itemNo, KindTrueFalse, q.Body.Text, catPath, ErrCodeInvalidQuestion, "question prompt is blank"))
			continue
		}
		correctSet := map[string]bool{}
		for _, c := range q.Grading.Correct {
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
		finish(q.ID, q.Grading, Question{Kind: KindTrueFalse, Prompt: prompt, CorrectAnswer: ans}, warnings, mediaKeys)
	}
	for _, q := range doc.FIB {
		itemNo := len(items) + 1
		prompt, warnings, mediaKeys := sanitizeRichTextWithMedia(q.Body.Text, media)
		if sanitize.IsBlank(prompt) {
			items = append(items, errorItem(itemNo, KindShortAnswer, q.Body.Text, catPath, ErrCodeInvalidQuestion, "question prompt is blank"))
			continue
		}
		var accepted []string
		for _, a := range q.Answers {
			if txt, _ := cleanPlainAnswerText(a.Text); txt != "" {
				accepted = append(accepted, txt)
			}
		}
		if len(accepted) == 0 {
			items = append(items, errorItem(itemNo, KindShortAnswer, prompt, catPath, ErrCodeInvalidQuestion, "missing accepted answers"))
			continue
		}
		finish(q.ID, q.Grading, Question{
			Kind: KindShortAnswer, Prompt: prompt, AcceptedAnswers: accepted, CaseSensitive: boolPtr(false),
		}, warnings, mediaKeys)
	}
	for _, q := range doc.ESS {
		itemNo := len(items) + 1
		prompt, warnings, mediaKeys := sanitizeRichTextWithMedia(q.Body.Text, media)
		if sanitize.IsBlank(prompt) {
			items = append(items, errorItem(itemNo, KindEssay, q.Body.Text, catPath, ErrCodeInvalidQuestion, "question prompt is blank"))
			continue
		}
		var rubric *string
		if strings.TrimSpace(q.Answer.Text) != "" {
			cleanR, w, rMedia := sanitizeRichTextWithMedia(q.Answer.Text, media)
			warnings = append(warnings, w...)
			mediaKeys = mergeUniqueStrings(mediaKeys, rMedia)
			if !sanitize.IsBlank(cleanR) {
				rubric = strPtr(cleanR)
			}
		}
		finish(q.ID, q.Grading, Question{Kind: KindEssay, Prompt: prompt, Rubric: rubric}, warnings, mediaKeys)
	}
	return ParseResult{Items: items}
}

func mergeUniqueStrings(dst, src []string) []string {
	for _, s := range src {
		if !slices.Contains(dst, s) {
			dst = append(dst, s)
		}
	}
	return dst
}
