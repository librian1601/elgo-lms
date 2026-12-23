package quiz

import (
	"context"
	"errors"
	"fmt"
	stdhtml "html"
	"log/slog"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	xnethtml "golang.org/x/net/html"

	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz/qformat"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
)

const (
	// MaxImportSize is the maximum synchronous upload size for question bank
	// imports (5 MiB), exposed for HTTP body limiters.
	MaxImportSize = qformat.MaxImportSize

	defaultImportMediaMaxBytes     = 2 << 20
	defaultImportMediaMaxDimension = 4096
	importMediaCleanupTimeout      = 10 * time.Second

	exportBatchSize = 500
	maxExportItems  = 5000

	// previewRunes bounds the prompt and explanation previews of a report.
	previewRunes = 240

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
	// MCQMapping is a qformat.MCQMapping*; empty means standard.
	MCQMapping string
	Raw        []byte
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
	MediaCount     int
	OptionsPreview []string
	// OptionWeights follows OptionsPreview for a weighted_mcq.
	OptionWeights []float64
	// DefaultPoints is nil for an item that cannot be imported.
	DefaultPoints *float64
	// ExplanationPreview is plain text; empty when the item has no explanation.
	ExplanationPreview string
}

// ImportPreviewReport is the zero-write dry-run result of PreviewQuestionImport.
type ImportPreviewReport struct {
	Format             string
	TotalItems         int
	ValidItems         int
	WarningItems       int
	ErrorItems         int
	BundledMediaCount  int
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
	MediaCount     int
	OptionsPreview []string
	// OptionWeights follows OptionsPreview for a weighted_mcq.
	OptionWeights []float64
	// DefaultPoints is nil for an item that cannot be imported.
	DefaultPoints *float64
	// ExplanationPreview is plain text; empty when the item has no explanation.
	ExplanationPreview string
}

// ImportExecuteReport is the execution summary returned by ImportQuestions.
type ImportExecuteReport struct {
	Format             string
	TotalItems         int
	CreatedCount       int
	SkippedCount       int
	FailedCount        int
	ImportedMediaCount int
	CreatedCategories  []QuestionCategory
	Items              []ImportExecuteItem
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
// file (including any archive-bundled images) without writing anything to
// PostgreSQL or object storage.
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
	mediaLimits, err := s.importMediaLimits(ctx, courseID)
	if err != nil {
		return ImportPreviewReport{}, fmt.Errorf("quiz.PreviewQuestionImport: %w", err)
	}
	parsed, err := parseImportUpload(input, dryRunMediaResolver(mediaLimits))
	if err != nil {
		return ImportPreviewReport{}, fmt.Errorf("quiz.PreviewQuestionImport: %w", err)
	}
	plan, categoriesToCreate := buildImportPlan(courseID, actorID, existing, baseCat, input, parsed)

	placeholderToName := bundledImageNames(parsed)
	neededMedia := collectNeededMediaKeys(plan)
	report := ImportPreviewReport{
		Format:             input.Format,
		TotalItems:         len(plan),
		BundledMediaCount:  len(neededMedia),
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
		var optPreviews []string
		if item.question != nil && len(item.question.Payload.Options) > 0 {
			optPreviews = make([]string, len(item.question.Payload.Options))
			for j, opt := range item.question.Payload.Options {
				optPreviews[j] = renderPreviewOption(opt.Text, placeholderToName)
			}
		}
		report.Items[i] = ImportPreviewItem{
			ItemNumber:     item.parsed.ItemNumber,
			Kind:           item.parsed.Kind,
			PromptPreview:  truncatePreview(item.parsed.Prompt, previewRunes),
			TargetCategory: item.targetCategoryPath,
			Status:         item.status,
			ErrorCode:      item.errorCode,
			Messages:       nonNilStrings(item.messages),
			MediaCount:     len(item.parsed.MediaKeys),
			OptionsPreview: optPreviews,
		}
		if item.question != nil {
			report.Items[i].OptionWeights = optionWeights(item.question.Payload.Options)
			report.Items[i].DefaultPoints = &item.question.DefaultPoints
			report.Items[i].ExplanationPreview = explanationPreview(item.question.Payload.Explanation, placeholderToName)
		}
	}
	return report, nil
}

// ImportQuestions re-parses and validates the uploaded file on the server,
// extracts and EXIF-strips any referenced bundled images into course_media
// (deduplicated per archive asset, with cleanup on failure), creates any
// missing file-declared categories idempotently when requested, and inserts
// all valid questions inside a single transaction.
func (s *Service) ImportQuestions(ctx context.Context, actorID, courseID uuid.UUID, input ImportQuestionsInput) (ImportExecuteReport, error) {
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: %w", err)
	}
	if !qformat.ValidImportFormat(input.Format) {
		return ImportExecuteReport{}, apperr.InvalidCode(qformat.ErrCodeInvalidFormat,
			"unsupported import format", map[string]string{"format": "must be aiken, blackboard, gift, elgo_xml or missing_word"})
	}

	mediaLimits, err := s.importMediaLimits(ctx, courseID)
	if err != nil {
		return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: %w", err)
	}
	// Stage 1: Parse and validate outside the DB transaction so heavy ZIP/image
	// validation and storage uploads never hold LockQuestionCategoryTree.
	parsed, err := parseImportUpload(input, dryRunMediaResolver(mediaLimits))
	if err != nil {
		return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: %w", err)
	}

	preExisting, err := s.store.ListQuestionCategoriesWithCounts(ctx, courseID)
	if err != nil {
		return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: %w", err)
	}
	preBaseCat, err := resolveBaseCategory(preExisting, input.CategoryID)
	if err != nil {
		return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: %w", err)
	}
	prePlan, _ := buildImportPlan(courseID, actorID, preExisting, preBaseCat, input, parsed)
	neededKeys := collectNeededMediaKeys(prePlan)

	// Stage 2: Store each unique referenced image once via course_media
	// (validates magic bytes, dimensions, and strips EXIF). Roll back all
	// uploaded objects if any store or DB commit fails.
	var (
		uploadedIDs   []uuid.UUID
		uploadedByKey = make(map[string]StoredMedia, len(neededKeys))
		urlRewrites   = make([]string, 0, len(neededKeys)*2)
	)
	if len(neededKeys) > 0 {
		if s.media == nil {
			return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: course media storage is not configured")
		}
		for _, archiveKey := range neededKeys {
			rawImg, ok := parsed.BundledMedia[archiveKey]
			if !ok {
				continue
			}
			stored, storeErr := s.media.Store(ctx, actorID, courseID, rawImg)
			if storeErr != nil {
				s.cleanupImportedMedia(ctx, uploadedIDs)
				return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: store bundled image %q: %w", path.Base(archiveKey), storeErr)
			}
			uploadedIDs = append(uploadedIDs, stored.ID)
			uploadedByKey[archiveKey] = stored
			if placeholderURL, hasPlaceholder := parsed.BundledMediaURLs[archiveKey]; hasPlaceholder {
				urlRewrites = append(urlRewrites, placeholderURL, stored.URL)
			}
		}
	}
	placeholderToName := bundledImageNames(parsed)
	var urlReplacer *strings.Replacer
	if len(urlRewrites) > 0 {
		urlReplacer = strings.NewReplacer(urlRewrites...)
	}

	// Stage 3: Rewrite placeholder URLs -> canonical /api/v1/course-media/...
	// URLs, re-run platform/sanitize.HTML via normalizeQuestion, and persist
	// categories + questions atomically.
	var (
		report            ImportExecuteReport
		createdCategories []QuestionCategory
		usedMediaKeys     = map[string]bool{}
	)
	err = s.store.InTx(ctx, func(q Querier) error {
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

		plan, _ := buildImportPlan(courseID, actorID, existing, baseCat, input, parsed)

		idx := newCategoryIndex(existing)
		createdCategories = []QuestionCategory{}
		usedMediaKeys = map[string]bool{}
		report = ImportExecuteReport{
			Format:     input.Format,
			TotalItems: len(plan),
			Items:      make([]ImportExecuteItem, len(plan)),
		}

		for i, item := range plan {
			execItem := ImportExecuteItem{
				ItemNumber:     item.parsed.ItemNumber,
				Kind:           item.parsed.Kind,
				PromptPreview:  truncatePreview(item.parsed.Prompt, previewRunes),
				TargetCategory: item.targetCategoryPath,
				ErrorCode:      item.errorCode,
				Messages:       nonNilStrings(item.messages),
				MediaCount:     len(item.parsed.MediaKeys),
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

			toInsert := *item.question
			if urlReplacer != nil {
				rewritten := rewriteQuestionMedia(toInsert, urlReplacer)
				reNormalized, normErr := normalizeQuestion(rewritten)
				if normErr != nil {
					execItem.Status = importExecuteFailed
					execItem.ErrorCode = qformat.ErrCodeInvalidQuestion
					execItem.Messages = append(execItem.Messages, validationReason(normErr))
					report.FailedCount++
					report.Items[i] = execItem
					continue
				}
				toInsert = reNormalized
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
			toInsert.ID = qID
			toInsert.CategoryID = &destCatID

			persisted, insErr := q.CreateQuestion(ctx, toInsert)
			if insErr != nil {
				return insErr
			}
			for _, key := range item.parsed.MediaKeys {
				if _, stored := uploadedByKey[key]; stored {
					usedMediaKeys[key] = true
				}
			}
			persistedID := persisted.ID
			execItem.Status = importExecuteCreated
			execItem.QuestionID = &persistedID
			if len(persisted.Payload.Options) > 0 {
				opts := make([]string, len(persisted.Payload.Options))
				for j, opt := range persisted.Payload.Options {
					opts[j] = opt.Text
				}
				execItem.OptionsPreview = opts
			}
			execItem.OptionWeights = optionWeights(persisted.Payload.Options)
			execItem.DefaultPoints = &persisted.DefaultPoints
			// Taken before the rewrite, where images still map to their file names.
			execItem.ExplanationPreview = explanationPreview(item.question.Payload.Explanation, placeholderToName)
			report.CreatedCount++
			report.Items[i] = execItem
		}
		report.CreatedCategories = createdCategories
		report.ImportedMediaCount = len(usedMediaKeys)
		return nil
	})
	if err != nil {
		s.cleanupImportedMedia(ctx, uploadedIDs)
		return ImportExecuteReport{}, fmt.Errorf("quiz.ImportQuestions: %w", err)
	}

	// Clean up any pre-uploaded image that ended up unused (e.g. if an item
	// failed category depth validation concurrently inside InTx).
	var unusedIDs []uuid.UUID
	for key, stored := range uploadedByKey {
		if !usedMediaKeys[key] {
			unusedIDs = append(unusedIDs, stored.ID)
		}
	}
	if len(unusedIDs) > 0 {
		s.cleanupImportedMedia(ctx, unusedIDs)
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

func (s *Service) importMediaLimits(ctx context.Context, courseID uuid.UUID) (imagecheck.Limits, error) {
	maxBytes := int64(defaultImportMediaMaxBytes)
	if s.media != nil {
		courseLimit, err := s.media.MaxUploadBytes(ctx, courseID)
		if err != nil {
			return imagecheck.Limits{}, err
		}
		if courseLimit > 0 && courseLimit < maxBytes {
			maxBytes = courseLimit
		}
	}
	return imagecheck.Limits{
		MaxBytes:     int(maxBytes), // #nosec G115 -- capped at defaultImportMediaMaxBytes (2 MiB)
		MaxDimension: defaultImportMediaMaxDimension,
	}, nil
}

func dryRunMediaResolver(limits imagecheck.Limits) qformat.MediaResolver {
	var seq int
	return func(_ string, raw []byte) (string, error) {
		img, err := imagecheck.Validate(raw, limits)
		if err != nil {
			var ve *apperr.ValidationError
			if errors.As(err, &ve) && ve.Fields[imagecheck.Field] != "" {
				return "", errors.New(ve.Fields[imagecheck.Field])
			}
			return "", err
		}
		seq++
		return fmt.Sprintf("/api/v1/course-media/00000000-0000-4000-8000-%012d.%s", seq, img.Ext), nil
	}
}

func parseImportUpload(input ImportQuestionsInput, resolver qformat.MediaResolver) (qformat.ParseResult, error) {
	if !qformat.ValidImportFormat(input.Format) {
		return qformat.ParseResult{}, apperr.InvalidCode(qformat.ErrCodeInvalidFormat,
			"unsupported import format", map[string]string{"format": "must be aiken, blackboard, gift, elgo_xml or missing_word"})
	}
	if !qformat.ValidMCQMapping(input.MCQMapping) {
		return qformat.ParseResult{}, apperr.Invalid("mcq_mapping", "must be standard, weighted_desc or weighted_asc")
	}
	parsed, err := qformat.ParseWithMedia(input.Format, input.Raw, resolver)
	if err != nil {
		if fe, ok := qformat.IsFileError(err); ok {
			return qformat.ParseResult{}, apperr.InvalidCode(fe.Code, fe.Message, map[string]string{"file": fe.Message})
		}
		return qformat.ParseResult{}, err
	}
	return qformat.ApplyMCQMapping(parsed, input.MCQMapping), nil
}

// optionWeights lists the option weights of a weighted question in order, or
// nil when its options carry none.
func optionWeights(options []Option) []float64 {
	if !slices.ContainsFunc(options, func(option Option) bool { return option.Weight != nil }) {
		return nil
	}
	weights := make([]float64, len(options))
	for i, option := range options {
		if option.Weight != nil {
			weights[i] = *option.Weight
		}
	}
	return weights
}

func collectNeededMediaKeys(plan []validatedImportItem) []string {
	seen := map[string]bool{}
	var keys []string
	for _, item := range plan {
		if item.status == qformat.StatusError || item.question == nil {
			continue
		}
		for _, key := range item.parsed.MediaKeys {
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}
	slices.Sort(keys)
	return keys
}

func rewriteQuestionMedia(q Question, replacer *strings.Replacer) Question {
	q.Prompt = replacer.Replace(q.Prompt)
	if len(q.Payload.Options) > 0 {
		opts := make([]Option, len(q.Payload.Options))
		for i, opt := range q.Payload.Options {
			opts[i] = Option{ID: opt.ID, Text: replacer.Replace(opt.Text), Weight: opt.Weight}
		}
		q.Payload.Options = opts
	}
	if q.Payload.Explanation != nil {
		replaced := replacer.Replace(*q.Payload.Explanation)
		q.Payload.Explanation = &replaced
	}
	if q.Payload.Guidance != nil {
		replaced := replacer.Replace(*q.Payload.Guidance)
		q.Payload.Guidance = &replaced
	}
	if q.Payload.Rubric != nil {
		replaced := replacer.Replace(*q.Payload.Rubric)
		q.Payload.Rubric = &replaced
	}
	return q
}

// renderPreviewOption replaces dry-run synthetic placeholder <img> tags with a
// readable filename badge so the browser preview never triggers 404 requests to
// unpersisted UUIDs, while preserving existing real /api/v1/course-media/ tags.
func renderPreviewOption(optText string, placeholderToName map[string]string) string {
	if len(placeholderToName) == 0 || !strings.Contains(optText, "<img") {
		return optText
	}
	var b strings.Builder
	b.Grow(len(optText))
	z := xnethtml.NewTokenizer(strings.NewReader(optText))
	for {
		tt := z.Next()
		if tt == xnethtml.ErrorToken {
			break
		}
		if tt == xnethtml.StartTagToken || tt == xnethtml.SelfClosingTagToken {
			tok := z.Token()
			if tok.Data == "img" {
				replaced := false
				for _, attr := range tok.Attr {
					if attr.Key == "src" {
						if name, ok := placeholderToName[attr.Val]; ok {
							b.WriteString("<code>[")
							b.WriteString(stdhtml.EscapeString(name))
							b.WriteString("]</code>")
							replaced = true
							break
						}
					}
				}
				if replaced {
					continue
				}
			}
		}
		b.Write(z.Raw())
	}
	return strings.TrimSpace(b.String())
}

// bundledImageNames maps the dry-run URL of every bundled image to its file name.
func bundledImageNames(parsed qformat.ParseResult) map[string]string {
	names := make(map[string]string, len(parsed.BundledMediaURLs))
	for archiveKey, placeholderURL := range parsed.BundledMediaURLs {
		names[placeholderURL] = path.Base(archiveKey)
	}
	return names
}

// wordBreakTags are the elements that separate words when markup is dropped.
var wordBreakTags = []string{"p", "br", "hr", "h2", "h3", "h4", "li", "td", "th", "blockquote", "pre"}

// explanationPreview renders a sanitized explanation as one line of text, with
// each image as its file name in square brackets, so that an explanation that is
// only an image still shows. It returns "" when there is no explanation.
func explanationPreview(explanation *string, placeholderToName map[string]string) string {
	if explanation == nil {
		return ""
	}
	var b strings.Builder
	z := xnethtml.NewTokenizer(strings.NewReader(*explanation))
	for {
		tt := z.Next()
		if tt == xnethtml.ErrorToken {
			break
		}
		tok := z.Token()
		switch {
		case tt == xnethtml.TextToken:
			b.WriteString(tok.Data)
		case tok.Data == "img":
			for _, attr := range tok.Attr {
				if attr.Key != "src" {
					continue
				}
				name, ok := placeholderToName[attr.Val]
				if !ok {
					name = path.Base(attr.Val)
				}
				b.WriteString(" [" + name + "] ")
			}
		case slices.Contains(wordBreakTags, tok.Data):
			b.WriteByte(' ')
		}
	}
	return truncatePreview(strings.Join(strings.Fields(b.String()), " "), previewRunes)
}

func (s *Service) cleanupImportedMedia(ctx context.Context, ids []uuid.UUID) {
	if s.media == nil || len(ids) == 0 {
		return
	}
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), importMediaCleanupTimeout)
	defer cancel()
	for _, id := range ids {
		if err := s.media.Delete(cleanCtx, id); err != nil && s.logger != nil {
			s.logger.WarnContext(cleanCtx, "cleanup imported course media",
				slog.String("media_id", id.String()),
				slog.Any("err", err),
			)
		}
	}
}

func buildImportPlan(
	courseID, actorID uuid.UUID,
	existing []QuestionCategory,
	baseCat *QuestionCategory,
	input ImportQuestionsInput,
	parsed qformat.ParseResult,
) ([]validatedImportItem, []string) {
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
	return plan, categoriesToCreate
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
		opts[i] = Option{ID: o.ID, Text: o.Text, Weight: o.Weight}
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
			LockOptionOrder:  q.LockOptionOrder,
		},
		DefaultPoints: q.DefaultPoints,
		Tags:          q.Tags,
		CreatedBy:     actorID,
	}
}

func toFormatQuestion(q Question) qformat.Question {
	opts := make([]qformat.Option, len(q.Payload.Options))
	for i, o := range q.Payload.Options {
		opts[i] = qformat.Option{ID: o.ID, Text: o.Text, Weight: o.Weight}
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
		LockOptionOrder:  q.Payload.LockOptionOrder,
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
