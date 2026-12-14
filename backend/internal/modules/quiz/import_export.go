package quiz

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz/qformat"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// MaxImportSize is the maximum synchronous upload size for question bank
	// imports (5 MiB), exposed for HTTP body limiters.
	MaxImportSize = qformat.MaxImportSize

	exportBatchSize = 500
	maxExportItems  = 5000

	importExecuteCreated = "created"
	importExecuteSkipped = "skipped"
	importExecuteFailed  = "failed"
)

// ImportQuestionsInput holds the validated multipart parameters for both
// PreviewQuestionImport and ImportQuestions.
type ImportQuestionsInput struct {
	Format            string
	CategoryID        *uuid.UUID
	UseFileCategories bool
	Raw               []byte
}

// ImportPreviewItem describes one parsed item in a dry-run preview.
type ImportPreviewItem struct {
	ItemNumber     int
	Kind           string
	PromptPreview  string
	TargetCategory string
	Status         string
	ErrorCode      string
	Messages       []string
}

// ImportPreviewReport is the zero-write dry-run result of PreviewQuestionImport.
type ImportPreviewReport struct {
	Format             string
	TotalItems         int
	ValidItems         int
	WarningItems       int
	ErrorItems         int
	CategoriesToCreate []string
	Items              []ImportPreviewItem
}

// ImportExecuteItem describes the persisted outcome of one item during import.
type ImportExecuteItem struct {
	ItemNumber     int
	Kind           string
	PromptPreview  string
	TargetCategory string
	Status         string
	QuestionID     *uuid.UUID
	ErrorCode      string
	Messages       []string
}

// ImportExecuteReport is the execution summary returned by ImportQuestions.
type ImportExecuteReport struct {
	Format            string
	TotalItems        int
	CreatedCount      int
	SkippedCount      int
	FailedCount       int
	CreatedCategories []QuestionCategory
	Items             []ImportExecuteItem
}

// ExportQuestionsInput configures a question bank export.
type ExportQuestionsInput struct {
	Format               string
	CategoryID           *uuid.UUID
	IncludeSubcategories bool
	IncludeAnswers       bool
}

// ExportQuestionsResult holds the rendered export bytes and download metadata.
type ExportQuestionsResult struct {
	Content       []byte
	ContentType   string
	Filename      string
	ExportedCount int
	SkippedCount  int
}

// AuthorizeQuestionBank checks that actorID holds quiz:manage on a live course.
// Handlers call this before streaming a multipart upload body.
func (s *Service) AuthorizeQuestionBank(ctx context.Context, actorID, courseID uuid.UUID) error {
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return fmt.Errorf("quiz.AuthorizeQuestionBank: %w", err)
	}
	return nil
}

type validatedImportItem struct {
	parsed             qformat.ParsedItem
	question           *Question
	targetCategoryPath string
	targetSegments     []string
	status             string
	errorCode          string
	messages           []string
}

// PreviewQuestionImport parses, sanitizes, and validates an uploaded question
// file without writing anything to PostgreSQL.
func (s *Service) PreviewQuestionImport(ctx context.Context, actorID, courseID uuid.UUID, input ImportQuestionsInput) (ImportPreviewReport, error) {
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return ImportPreviewReport{}, fmt.Errorf("quiz.PreviewQuestionImport: %w", err)
	}
	existing, err := s.store.ListQuestionCategoriesWithCounts(ctx, courseID)
	if err != nil {
		return ImportPreviewReport{}, fmt.Errorf("quiz.PreviewQuestionImport: %w", err)
	}

	baseCat, err := resolveBaseCategory(existing, input.CategoryID)
	if err != nil {
		return ImportPreviewReport{}, fmt.Errorf("quiz.PreviewQuestionImport: %w", err)
	}
	plan, categoriesToCreate, err := prepareImportPlan(courseID, actorID, existing, baseCat, input)
	if err != nil {
		return ImportPreviewReport{}, fmt.Errorf("quiz.PreviewQuestionImport: %w", err)
	}

	report := ImportPreviewReport{
		Format:             input.Format,
		TotalItems:         len(plan),
		CategoriesToCreate: categoriesToCreate,
		Items:              make([]ImportPreviewItem, len(plan)),
	}
	for i, item := range plan {
		switch item.status {
		case qformat.StatusValid:
			report.ValidItems++
		case qformat.StatusWarning:
			report.WarningItems++
		default:
			report.ErrorItems++
		}
		report.Items[i] = ImportPreviewItem{
			ItemNumber:     item.parsed.ItemNumber,
			Kind:           item.parsed.Kind,
			PromptPreview:  truncatePreview(item.parsed.Prompt, 240),
			TargetCategory: item.targetCategoryPath,
			Status:         item.status,
			ErrorCode:      item.errorCode,
			Messages:       nonNilStrings(item.messages),
		}
	}
	return report, nil
}

// ImportQuestions re-parses and validates the uploaded file on the server,
// creates any missing file-declared categories idempotently when requested,
// and inserts all valid questions inside a single transaction.
func (s *Service) ImportQuestions(ctx context.Context, actorID, courseID uuid.UUID, input ImportQuestionsInput) (ImportExecuteReport, error) {
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: %w", err)
	}
	if !qformat.ValidImportFormat(input.Format) {
		return ImportExecuteReport{}, apperr.InvalidCode(qformat.ErrCodeInvalidFormat,
			"unsupported import format", map[string]string{"format": "must be aiken, blackboard, gift, elgo_xml or missing_word"})
	}

	var (
		report            ImportExecuteReport
		createdCategories []QuestionCategory
	)
	err := s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockQuestionCategoryTree(ctx, courseID); txErr != nil {
			return txErr
		}
		defCat, txErr := s.ensureDefaultCategory(ctx, q, courseID, actorID)
		if txErr != nil {
			return txErr
		}
		existing, txErr := q.ListQuestionCategoriesWithCounts(ctx, courseID)
		if txErr != nil {
			return txErr
		}
		baseCat, txErr := resolveBaseCategory(existing, input.CategoryID)
		if txErr != nil {
			return txErr
		}
		if baseCat == nil {
			baseCat = &defCat
		}

		plan, _, txErr := prepareImportPlan(courseID, actorID, existing, baseCat, input)
		if txErr != nil {
			return txErr
		}

		idx := newCategoryIndex(existing)
		createdCategories = []QuestionCategory{}
		report = ImportExecuteReport{
			Format:     input.Format,
			TotalItems: len(plan),
			Items:      make([]ImportExecuteItem, len(plan)),
		}

		for i, item := range plan {
			execItem := ImportExecuteItem{
				ItemNumber:     item.parsed.ItemNumber,
				Kind:           item.parsed.Kind,
				PromptPreview:  truncatePreview(item.parsed.Prompt, 240),
				TargetCategory: item.targetCategoryPath,
				ErrorCode:      item.errorCode,
				Messages:       nonNilStrings(item.messages),
			}
			if item.status == qformat.StatusError || item.question == nil {
				if item.errorCode == qformat.ErrCodeUnsupportedType {
					execItem.Status = importExecuteSkipped
					report.SkippedCount++
				} else {
					execItem.Status = importExecuteFailed
					report.FailedCount++
				}
				report.Items[i] = execItem
				continue
			}

			destCatID := baseCat.ID
			if input.UseFileCategories && len(item.targetSegments) > 0 {
				var parentID *uuid.UUID
				if !baseCat.IsDefault && input.CategoryID != nil {
					idCopy := baseCat.ID
					parentID = &idCopy
				}
				resolvedID, created, catErr := ensureCategoryPathTx(ctx, q, courseID, actorID, idx, parentID, item.targetSegments)
				if catErr != nil {
					return catErr
				}
				destCatID = resolvedID
				createdCategories = append(createdCategories, created...)
			}

			qID, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			toInsert := *item.question
			toInsert.ID = qID
			toInsert.CategoryID = &destCatID

			persisted, insErr := q.CreateQuestion(ctx, toInsert)
			if insErr != nil {
				return insErr
			}
			persistedID := persisted.ID
			execItem.Status = importExecuteCreated
			execItem.QuestionID = &persistedID
			report.CreatedCount++
			report.Items[i] = execItem
		}
		report.CreatedCategories = createdCategories
		return nil
	})
	if err != nil {
		return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: %w", err)
	}

	if report.CreatedCount > 0 {
		s.publish(ctx, QuestionsImported{
			CourseID:          courseID,
			Format:            input.Format,
			CreatedCount:      report.CreatedCount,
			CreatedCategories: len(createdCategories),
			ActorID:           actorID,
		})
	}
	return report, nil
}

// ExportQuestions exports the course's question bank (optionally scoped to one
// category or subtree) in aiken, gift, elgo_xml, or xhtml format.
func (s *Service) ExportQuestions(ctx context.Context, actorID, courseID uuid.UUID, input ExportQuestionsInput) (ExportQuestionsResult, error) {
	if !qformat.ValidExportFormat(input.Format) {
		return ExportQuestionsResult{}, apperr.InvalidCode(qformat.ErrCodeInvalidFormat,
			"unsupported export format", map[string]string{"format": "must be aiken, gift, elgo_xml or xhtml"})
	}
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return ExportQuestionsResult{}, fmt.Errorf("quiz.ExportQuestions: %w", err)
	}

	categories, err := s.store.ListQuestionCategoriesWithCounts(ctx, courseID)
	if err != nil {
		return ExportQuestionsResult{}, fmt.Errorf("quiz.ExportQuestions: %w", err)
	}
	pathByCatID := buildCategoryPathMap(categories)

	filter := QuestionFilter{
		CategoryID:           input.CategoryID,
		IncludeSubcategories: input.IncludeSubcategories,
	}
	if input.CategoryID != nil {
		if _, found := pathByCatID[*input.CategoryID]; !found {
			return ExportQuestionsResult{}, fmt.Errorf("quiz.ExportQuestions: %w", apperr.ErrNotFound)
		}
		if input.IncludeSubcategories {
			ids, subErr := s.store.ListQuestionCategorySubtreeIDs(ctx, courseID, *input.CategoryID)
			if subErr != nil {
				return ExportQuestionsResult{}, fmt.Errorf("quiz.ExportQuestions: %w", subErr)
			}
			if len(ids) == 0 {
				return renderExport(input, nil)
			}
			filter.CategoryIDs = ids
		} else {
			filter.CategoryIDs = []uuid.UUID{*input.CategoryID}
		}
	}

	var collected []Question
	for offset := int32(0); len(collected) < maxExportItems; offset += exportBatchSize {
		page, total, listErr := s.store.ListQuestions(ctx, courseID, filter, Page{Limit: exportBatchSize, Offset: offset})
		if listErr != nil {
			return ExportQuestionsResult{}, fmt.Errorf("quiz.ExportQuestions: %w", listErr)
		}
		collected = append(collected, page...)
		if int64(len(collected)) >= total || len(page) < exportBatchSize {
			break
		}
	}
	// ListQuestions returns newest first; reverse to preserve authoring order
	// (oldest first) for predictable exports and lossless round-trips.
	slices.Reverse(collected)

	exportItems := make([]qformat.ExportQuestion, len(collected))
	for i, q := range collected {
		catLabel := defaultQuestionCategoryName
		if q.CategoryID != nil {
			if p, ok := pathByCatID[*q.CategoryID]; ok && p != "" {
				catLabel = p
			}
		}
		exportItems[i] = qformat.ExportQuestion{
			CategoryName: catLabel,
			Question:     toFormatQuestion(q),
		}
	}
	return renderExport(input, exportItems)
}

func renderExport(input ExportQuestionsInput, items []qformat.ExportQuestion) (ExportQuestionsResult, error) {
	rendered, err := qformat.Export(input.Format, items, qformat.ExportOptions{
		IncludeAnswers: input.IncludeAnswers,
	})
	if err != nil {
		if fe, ok := qformat.IsFileError(err); ok {
			return ExportQuestionsResult{}, apperr.InvalidCode(fe.Code, fe.Message, map[string]string{"format": fe.Message})
		}
		return ExportQuestionsResult{}, err
	}

	filename := "question-bank-" + input.Format + rendered.Extension
	if input.Format == qformat.FormatXHTML && input.IncludeAnswers {
		filename = "question-bank-answer-key" + rendered.Extension
	}
	return ExportQuestionsResult{
		Content:       rendered.Content,
		ContentType:   rendered.ContentType,
		Filename:      filename,
		ExportedCount: rendered.ExportedCount,
		SkippedCount:  rendered.SkippedCount,
	}, nil
}

// ---- helpers ----

func resolveBaseCategory(existing []QuestionCategory, requestedID *uuid.UUID) (*QuestionCategory, error) {
	if requestedID != nil {
		for i := range existing {
			if existing[i].ID == *requestedID {
				cat := existing[i]
				return &cat, nil
			}
		}
		return nil, apperr.Invalid("category_id", "category does not exist in this course")
	}
	for i := range existing {
		if existing[i].IsDefault {
			cat := existing[i]
			return &cat, nil
		}
	}
	return nil, nil
}

func prepareImportPlan(
	courseID, actorID uuid.UUID,
	existing []QuestionCategory,
	baseCat *QuestionCategory,
	input ImportQuestionsInput,
) ([]validatedImportItem, []string, error) {
	if !qformat.ValidImportFormat(input.Format) {
		return nil, nil, apperr.InvalidCode(qformat.ErrCodeInvalidFormat,
			"unsupported import format", map[string]string{"format": "must be aiken, blackboard, gift, elgo_xml or missing_word"})
	}
	parsed, err := qformat.Parse(input.Format, input.Raw)
	if err != nil {
		if fe, ok := qformat.IsFileError(err); ok {
			return nil, nil, apperr.InvalidCode(fe.Code, fe.Message, map[string]string{"file": fe.Message})
		}
		return nil, nil, err
	}

	idx := newCategoryIndex(existing)
	baseName := defaultQuestionCategoryName
	baseDepth := 0
	var rootParent *uuid.UUID
	if baseCat != nil {
		baseName = baseCat.Name
		if !baseCat.IsDefault && input.CategoryID != nil {
			idCopy := baseCat.ID
			rootParent = &idCopy
			baseDepth = categoryDepth(existing, baseCat.ID)
		}
	}

	seenNewPaths := map[string]bool{}
	categoriesToCreate := []string{}
	plan := make([]validatedImportItem, len(parsed.Items))

	for i, item := range parsed.Items {
		entry := validatedImportItem{
			parsed:             item,
			targetCategoryPath: baseName,
			status:             item.Status,
			errorCode:          item.ErrorCode,
			messages:           slices.Clone(item.Messages),
		}

		// Resolve optional file category path.
		if input.UseFileCategories && strings.TrimSpace(item.CategoryPath) != "" {
			segs, segErr := validateCategorySegments(item.CategoryPath, baseDepth)
			if segErr != nil {
				entry.status = qformat.StatusError
				entry.errorCode = qformat.ErrCodeInvalidQuestion
				entry.messages = append(entry.messages, segErr.Error())
				plan[i] = entry
				continue
			}
			entry.targetSegments = segs
			if rootParent != nil {
				entry.targetCategoryPath = baseName + " / " + strings.Join(segs, " / ")
			} else {
				entry.targetCategoryPath = strings.Join(segs, " / ")
			}

			// Determine which new categories would be created (only for importable items).
			if item.Status != qformat.StatusError && item.Question != nil {
				for _, missingPath := range findMissingCategoryPaths(idx, rootParent, baseName, segs) {
					key := strings.ToLower(missingPath)
					if !seenNewPaths[key] {
						seenNewPaths[key] = true
						categoriesToCreate = append(categoriesToCreate, missingPath)
					}
				}
			}
		}

		if item.Status == qformat.StatusError || item.Question == nil {
			plan[i] = entry
			continue
		}

		domainQ := fromFormatQuestion(courseID, actorID, *item.Question)
		normalized, normErr := normalizeQuestion(domainQ)
		if normErr != nil {
			entry.status = qformat.StatusError
			entry.errorCode = qformat.ErrCodeInvalidQuestion
			entry.messages = append(entry.messages, validationReason(normErr))
			plan[i] = entry
			continue
		}
		entry.question = &normalized
		plan[i] = entry
	}
	return plan, categoriesToCreate, nil
}

func validationReason(err error) string {
	var ve *apperr.ValidationError
	if errors.As(err, &ve) && len(ve.Fields) > 0 {
		parts := make([]string, 0, len(ve.Fields))
		for k, v := range ve.Fields {
			parts = append(parts, k+": "+v)
		}
		slices.Sort(parts)
		return strings.Join(parts, "; ")
	}
	return err.Error()
}

func validateCategorySegments(rawPath string, baseDepth int) ([]string, error) {
	rawSegs := strings.Split(rawPath, "/")
	segs := make([]string, 0, len(rawSegs))
	for _, s := range rawSegs {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		clean, err := normalizeCategoryName(trimmed)
		if err != nil {
			return nil, fmt.Errorf("invalid category segment %q: %w", trimmed, err)
		}
		segs = append(segs, clean)
	}
	if baseDepth+len(segs) > maxQuestionCategoryDepth {
		return nil, fmt.Errorf("category path %q exceeds maximum nesting depth (%d)", rawPath, maxQuestionCategoryDepth)
	}
	return segs, nil
}

type categoryKey struct {
	parent uuid.UUID // uuid.Nil for root
	lower  string
}

type categoryIndex struct {
	byKey map[categoryKey]QuestionCategory
}

func newCategoryIndex(existing []QuestionCategory) *categoryIndex {
	idx := &categoryIndex{byKey: make(map[categoryKey]QuestionCategory, len(existing))}
	for _, cat := range existing {
		idx.add(cat)
	}
	return idx
}

func (idx *categoryIndex) add(cat QuestionCategory) {
	parent := uuid.Nil
	if cat.ParentID != nil {
		parent = *cat.ParentID
	}
	idx.byKey[categoryKey{parent: parent, lower: strings.ToLower(strings.TrimSpace(cat.Name))}] = cat
}

func (idx *categoryIndex) lookup(parentID *uuid.UUID, name string) (QuestionCategory, bool) {
	parent := uuid.Nil
	if parentID != nil {
		parent = *parentID
	}
	cat, ok := idx.byKey[categoryKey{parent: parent, lower: strings.ToLower(strings.TrimSpace(name))}]
	return cat, ok
}

func findMissingCategoryPaths(idx *categoryIndex, rootParent *uuid.UUID, baseName string, segs []string) []string {
	var missing []string
	curParent := rootParent
	prefix := ""
	if rootParent != nil {
		prefix = baseName
	}
	diverged := false
	for _, seg := range segs {
		if prefix == "" {
			prefix = seg
		} else {
			prefix = prefix + " / " + seg
		}
		if !diverged {
			if found, ok := idx.lookup(curParent, seg); ok {
				idCopy := found.ID
				curParent = &idCopy
				continue
			}
			diverged = true
		}
		missing = append(missing, prefix)
	}
	return missing
}

func ensureCategoryPathTx(
	ctx context.Context,
	q Querier,
	courseID, actorID uuid.UUID,
	idx *categoryIndex,
	rootParent *uuid.UUID,
	segs []string,
) (uuid.UUID, []QuestionCategory, error) {
	var created []QuestionCategory
	curParent := rootParent
	for _, seg := range segs {
		if found, ok := idx.lookup(curParent, seg); ok {
			idCopy := found.ID
			curParent = &idCopy
			continue
		}
		id, err := uuid.NewV7()
		if err != nil {
			return uuid.Nil, nil, err
		}
		cat, err := q.CreateQuestionCategory(ctx, QuestionCategory{
			ID:        id,
			CourseID:  courseID,
			ParentID:  curParent,
			Name:      seg,
			Position:  0,
			CreatedBy: &actorID,
		})
		if err != nil {
			return uuid.Nil, nil, err
		}
		idx.add(cat)
		created = append(created, cat)
		idCopy := cat.ID
		curParent = &idCopy
	}
	if curParent == nil {
		return uuid.Nil, created, nil
	}
	return *curParent, created, nil
}

func categoryDepth(categories []QuestionCategory, id uuid.UUID) int {
	byID := make(map[uuid.UUID]QuestionCategory, len(categories))
	for _, cat := range categories {
		byID[cat.ID] = cat
	}
	depth := 0
	cur := id
	for range maxQuestionCategoryDepth + 1 {
		cat, ok := byID[cur]
		if !ok {
			break
		}
		depth++
		if cat.ParentID == nil {
			break
		}
		cur = *cat.ParentID
	}
	return depth
}

func buildCategoryPathMap(categories []QuestionCategory) map[uuid.UUID]string {
	byID := make(map[uuid.UUID]QuestionCategory, len(categories))
	for _, cat := range categories {
		byID[cat.ID] = cat
	}
	paths := make(map[uuid.UUID]string, len(categories))
	for _, cat := range categories {
		var segs []string
		cur := cat
		for range maxQuestionCategoryDepth + 2 {
			segs = append(segs, cur.Name)
			if cur.ParentID == nil {
				break
			}
			parent, ok := byID[*cur.ParentID]
			if !ok {
				break
			}
			cur = parent
		}
		slices.Reverse(segs)
		paths[cat.ID] = strings.Join(segs, "/")
	}
	return paths
}

func fromFormatQuestion(courseID, actorID uuid.UUID, q qformat.Question) Question {
	opts := make([]Option, len(q.Options))
	for i, o := range q.Options {
		opts[i] = Option{ID: o.ID, Text: o.Text}
	}
	var optSlice []Option
	if len(opts) > 0 {
		optSlice = opts
	}
	return Question{
		CourseID: courseID,
		Kind:     q.Kind,
		Prompt:   q.Prompt,
		Payload: Payload{
			Options:          optSlice,
			CorrectOptionID:  q.CorrectOptionID,
			CorrectOptionIDs: q.CorrectOptionIDs,
			Scoring:          q.Scoring,
			CorrectAnswer:    q.CorrectAnswer,
			AcceptedAnswers:  q.AcceptedAnswers,
			CaseSensitive:    q.CaseSensitive,
			Guidance:         q.Guidance,
			Rubric:           q.Rubric,
			Explanation:      q.Explanation,
		},
		DefaultPoints: q.DefaultPoints,
		Tags:          q.Tags,
		CreatedBy:     actorID,
	}
}

func toFormatQuestion(q Question) qformat.Question {
	opts := make([]qformat.Option, len(q.Payload.Options))
	for i, o := range q.Payload.Options {
		opts[i] = qformat.Option{ID: o.ID, Text: o.Text}
	}
	return qformat.Question{
		Kind:             q.Kind,
		Prompt:           q.Prompt,
		Options:          opts,
		CorrectOptionID:  q.Payload.CorrectOptionID,
		CorrectOptionIDs: q.Payload.CorrectOptionIDs,
		Scoring:          q.Payload.Scoring,
		CorrectAnswer:    q.Payload.CorrectAnswer,
		AcceptedAnswers:  q.Payload.AcceptedAnswers,
		CaseSensitive:    q.Payload.CaseSensitive,
		Guidance:         q.Payload.Guidance,
		Rubric:           q.Payload.Rubric,
		Explanation:      q.Payload.Explanation,
		DefaultPoints:    q.DefaultPoints,
		Tags:             q.Tags,
	}
}

func truncatePreview(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes-1]) + "…"
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
