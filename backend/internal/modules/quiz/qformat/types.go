// Package qformat implements multi-format question bank parsers and exporters
// for elgo-lms (Aiken, Blackboard, GIFT, ELGO XML / Moodle XML, Missing Word,
// and XHTML) using only the Go standard library and platform/sanitize.
package qformat

import (
	"errors"
	"fmt"
)

// Supported import and export formats.
const (
	FormatAiken       = "aiken"
	FormatBlackboard  = "blackboard"
	FormatGIFT        = "gift"
	FormatElgoXML     = "elgo_xml"
	FormatMissingWord = "missing_word"
	FormatXHTML       = "xhtml"
)

// Question kinds matching modules/quiz.
const (
	KindMCQ         = "mcq"
	KindMultiSelect = "multi_select"
	KindTrueFalse   = "true_false"
	KindShortAnswer = "short_answer"
	KindEssay       = "essay"
	KindWeightedMCQ = "weighted_mcq"

	ScoringAllOrNothing = "all_or_nothing"
	ScoringPartial      = "partial"
)

// Hard safety caps enforced across every parser.
const (
	// MaxImportSize is the largest upload accepted for synchronous question
	// bank import (5 MiB).
	MaxImportSize = 5 << 20
	// MaxImportItems is the maximum number of items accepted in one synchronous
	// import batch before background workers (M6C-03).
	MaxImportItems = 500

	maxXMLDepth      = 32
	maxXMLTokens     = 200_000
	maxZipEntries    = 2000
	maxZipEntryBytes = 5 << 20
	maxZipTotalBytes = 25 << 20
	zipRatioMinBytes = 1 << 20
	maxZipRatio      = 100
)

// Per-item preview/import statuses.
const (
	StatusValid   = "valid"
	StatusWarning = "warning"
	StatusError   = "error"
)

// Machine-readable file-level and item-level error codes.
const (
	ErrCodeFileMissing       = "missing_file"
	ErrCodeFileTooLarge      = "file_too_large"
	ErrCodeEmptyFile         = "empty_file"
	ErrCodeTooManyItems      = "too_many_items"
	ErrCodeInvalidFormat     = "invalid_format"
	ErrCodeUnsupportedXML    = "unsafe_xml"
	ErrCodeUnsafeZip         = "unsafe_zip"
	ErrCodeZipTooManyEntries = "zip_too_many_entries"
	ErrCodeZipTooLarge       = "zip_too_large"
	ErrCodeParseFailed       = "parse_failed"
	ErrCodeUnsupportedType   = "unsupported_type"
	ErrCodeInvalidQuestion   = "invalid_question"
	ErrCodeDroppedMedia      = "dropped_unsafe_media"
)

// FileError marks a file-level rejection (oversize, XXE, ZIP bomb, etc.) with a
// machine-readable Code that handlers translate into HTTP 400.
type FileError struct {
	Code    string
	Message string
}

func (e *FileError) Error() string { return e.Message }

func fileErr(code, msg string) error {
	return &FileError{Code: code, Message: msg}
}

// IsFileError reports whether err is a *FileError and returns it.
func IsFileError(err error) (*FileError, bool) {
	var fe *FileError
	if errors.As(err, &fe) {
		return fe, true
	}
	return nil, false
}

// Option is one choice of an mcq, multi_select or weighted_mcq question.
type Option struct {
	ID   string
	Text string
	// Weight is set on every option of a weighted_mcq and on no other kind.
	Weight *float64
}

// Question is the normalized intermediate representation of one bank question.
type Question struct {
	Kind             string
	Prompt           string
	Options          []Option
	CorrectOptionID  *string
	CorrectOptionIDs []string
	Scoring          *string
	CorrectAnswer    *bool
	AcceptedAnswers  []string
	CaseSensitive    *bool
	Guidance         *string
	Rubric           *string
	Explanation      *string
	// LockOptionOrder keeps the authored order of a weighted_mcq's options.
	LockOptionOrder *bool
	DefaultPoints   float64
	Tags            []string
	// CategoryPath is an optional category name or slash-separated path carried
	// by formats such as GIFT ($CATEGORY:) or ELGO/Moodle XML.
	CategoryPath string
}

// MediaResolver validates or stores an image bundled inside an archive (such as
// a Blackboard/ExamView ZIP) and returns its canonical /api/v1/course-media/...
// URL. Returning an error drops that image from the item with a warning.
type MediaResolver func(archiveKey string, raw []byte) (string, error)

// ParsedItem describes one item read from an import file.
type ParsedItem struct {
	ItemNumber   int
	Kind         string
	Prompt       string
	CategoryPath string
	Status       string // valid | warning | error
	ErrorCode    string
	Messages     []string
	// MediaKeys lists the deduplicated archive keys of validated bundled images
	// referenced by this item (prompt, options, explanation, guidance, rubric).
	MediaKeys []string
	Question  *Question
}

// ParseResult holds every parsed item from one upload.
type ParseResult struct {
	Items []ParsedItem
	// BundledMedia maps each validated archive key referenced by at least one
	// item to its raw bytes inside the uploaded archive.
	BundledMedia map[string][]byte
	// BundledMediaURLs maps each validated archive key to the canonical URL
	// returned by the MediaResolver (synthetic placeholder during dry-run).
	BundledMediaURLs map[string]string
}

// ExportQuestion pairs a normalized Question with its category label.
type ExportQuestion struct {
	CategoryName string
	Question     Question
}

// ExportResult is the rendered export payload and metadata.
type ExportResult struct {
	Content       []byte
	ContentType   string
	Extension     string
	ExportedCount int
	SkippedCount  int
}

// ValidImportFormat reports whether format is one of the 5 supported importers.
func ValidImportFormat(format string) bool {
	switch format {
	case FormatAiken, FormatBlackboard, FormatGIFT, FormatElgoXML, FormatMissingWord:
		return true
	default:
		return false
	}
}

// ValidExportFormat reports whether format is one of the 4 supported exporters.
func ValidExportFormat(format string) bool {
	switch format {
	case FormatAiken, FormatGIFT, FormatElgoXML, FormatXHTML:
		return true
	default:
		return false
	}
}

// Parse dispatches raw uploaded bytes to the requested importer while enforcing
// the global size and item count caps.
func Parse(format string, raw []byte) (ParseResult, error) {
	return ParseWithMedia(format, raw, nil)
}

// ParseWithMedia behaves like Parse while routing archive-bundled images (such
// as Blackboard/ExamView ZIP assets) through resolver. When resolver is nil, a
// zero-write imagecheck validator is used for preview/testing.
func ParseWithMedia(format string, raw []byte, resolver MediaResolver) (ParseResult, error) {
	if len(raw) == 0 {
		return ParseResult{}, fileErr(ErrCodeEmptyFile, "uploaded file is empty")
	}
	if len(raw) > MaxImportSize {
		return ParseResult{}, fileErr(ErrCodeFileTooLarge,
			fmt.Sprintf("uploaded file exceeds the %d-byte (5 MiB) limit", MaxImportSize))
	}

	var (
		res ParseResult
		err error
	)
	switch format {
	case FormatAiken:
		res, err = parseAiken(raw)
	case FormatBlackboard:
		res, err = parseBlackboardWithMedia(raw, resolver)
	case FormatGIFT:
		res, err = parseGIFT(raw)
	case FormatElgoXML:
		res, err = parseElgoXML(raw)
	case FormatMissingWord:
		res, err = parseMissingWord(raw)
	default:
		return ParseResult{}, fileErr(ErrCodeInvalidFormat, "unsupported import format: "+format)
	}
	if err != nil {
		return ParseResult{}, err
	}
	if len(res.Items) == 0 {
		return ParseResult{}, fileErr(ErrCodeEmptyFile, "no questions were found in the uploaded file")
	}
	if len(res.Items) > MaxImportItems {
		return ParseResult{}, fileErr(ErrCodeTooManyItems,
			fmt.Sprintf("import contains %d items, exceeding the synchronous limit of %d items", len(res.Items), MaxImportItems))
	}
	return res, nil
}
