package qformat

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

var (
	utf8BOM = []byte{0xEF, 0xBB, 0xBF}

	// Matches DOCTYPE or ENTITY declarations anywhere in raw XML bytes
	// (case-insensitive, allowing whitespace between <! and keyword).
	unsafeXMLDeclRe = regexp.MustCompile(`(?is)<!\s*(doctype|entity)\b`)

	// Detects embedded <svg> tags or <img> tags whose src is not a safe
	// /api/v1/course-media/{uuid}.{png|jpg|webp} reference so imports report
	// dropped unsafe media cleanly.
	svgTagRe        = regexp.MustCompile(`(?i)<\s*svg\b`)
	imgTagRe        = regexp.MustCompile(`(?i)<\s*img\b[^>]*>`)
	imgSrcAttrRe    = regexp.MustCompile(`(?i)\bsrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	safeMediaPathRe = regexp.MustCompile(`^/api/v1/course-media/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(png|jpg|webp)$`)

	htmlTagStripRe = regexp.MustCompile(`<[^>]+>`)
	blockBreakRe   = regexp.MustCompile(`(?i)</?(p|div|br|li|tr|h[1-6]|blockquote)\b[^>]*>`)
	whitespaceRe   = regexp.MustCompile(`\s+`)

	// Normalizes HTML void elements to XHTML self-closing form for valid XML output.
	voidTagRe = regexp.MustCompile(`(?i)<(br|hr|img)(\s[^<>]*?)?>`)
)

func stripUTF8BOM(b []byte) []byte {
	return bytes.TrimPrefix(b, utf8BOM)
}

func normalizeTextInput(raw []byte) (string, error) {
	cleaned := stripUTF8BOM(raw)
	if !utf8.Valid(cleaned) {
		return "", fileErr(ErrCodeParseFailed, "file must be valid UTF-8 text")
	}
	if bytes.IndexByte(cleaned, 0) >= 0 {
		return "", fileErr(ErrCodeParseFailed, "file contains invalid NUL bytes")
	}
	s := strings.ReplaceAll(string(cleaned), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s, nil
}

// sanitizeRichText sanitizes HTML through platform/sanitize.HTML and reports
// whether any unsafe embedded images or SVG elements were dropped.
func sanitizeRichText(raw string) (string, []string) {
	var warnings []string
	if svgTagRe.MatchString(raw) {
		warnings = append(warnings, "SVG image or inline SVG element was dropped for security.")
	}
	for _, tag := range imgTagRe.FindAllString(raw, -1) {
		match := imgSrcAttrRe.FindStringSubmatch(tag)
		src := ""
		if len(match) >= 4 {
			src = firstNonEmpty(match[1], match[2], match[3])
		}
		if !safeMediaPathRe.MatchString(strings.TrimSpace(src)) {
			warnings = append(warnings, "Embedded or external image was dropped; upload images through course media after import.")
			break
		}
	}
	cleaned := sanitize.HTML(raw)
	return cleaned, warnings
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// plainTextFromHTML converts HTML snippets to clean single-line text for
// previews, Aiken export, and option labels.
func plainTextFromHTML(raw string) string {
	s := blockBreakRe.ReplaceAllString(raw, " ")
	s = htmlTagStripRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = whitespaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// cleanOptionText strips unsafe markup from choice labels while keeping safe
// readable text (options are rendered as markdown/text in elgo-lms).
func cleanOptionText(raw string) (string, []string) {
	sanitized, warnings := sanitizeRichText(raw)
	plain := plainTextFromHTML(sanitized)
	return plain, warnings
}

// cleanCategoryPath normalizes a category name or slash-separated path,
// removing Moodle's "$course$/top/" or "$course$/" prefix.
func cleanCategoryPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Strip HTML if a format wrapped the category path in markup.
	s = plainTextFromHTML(s)
	parts := strings.Split(s, "/")
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		lower := strings.ToLower(p)
		if len(cleaned) == 0 && (lower == "$course$" || lower == "$system$" || lower == "$cat$" || lower == "$module$") {
			continue
		}
		if len(cleaned) == 0 && lower == "top" {
			continue
		}
		cleaned = append(cleaned, p)
	}
	return strings.Join(cleaned, "/")
}

func clampPoints(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 1
	}
	rounded := math.Round(v*100) / 100
	if rounded <= 0 {
		return 1
	}
	if rounded > 9999.99 {
		return 9999.99
	}
	return rounded
}

// validateXMLSafety rejects XXE, billion-laughs entity declarations, NUL bytes,
// excessive nesting depth, and excessive token counts before full decoding.
func validateXMLSafety(raw []byte) error {
	cleaned := stripUTF8BOM(raw)
	if len(cleaned) == 0 {
		return fileErr(ErrCodeEmptyFile, "XML file is empty")
	}
	if len(cleaned) > MaxImportSize {
		return fileErr(ErrCodeFileTooLarge,
			fmt.Sprintf("XML file exceeds the %d-byte (5 MiB) limit", MaxImportSize))
	}
	if !utf8.Valid(cleaned) {
		return fileErr(ErrCodeParseFailed, "XML file must be valid UTF-8")
	}
	if bytes.IndexByte(cleaned, 0) >= 0 {
		return fileErr(ErrCodeUnsupportedXML, "XML file contains invalid NUL bytes")
	}
	if unsafeXMLDeclRe.Match(cleaned) {
		return fileErr(ErrCodeUnsupportedXML, "XML DOCTYPE and ENTITY declarations are forbidden")
	}

	dec := xml.NewDecoder(bytes.NewReader(cleaned))
	dec.Strict = true
	dec.Entity = map[string]string{}

	depth := 0
	tokens := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fileErr(ErrCodeParseFailed, "malformed XML: "+err.Error())
		}
		tokens++
		if tokens > maxXMLTokens {
			return fileErr(ErrCodeUnsupportedXML, "XML exceeds maximum allowed element complexity")
		}
		switch t := tok.(type) {
		case xml.Directive:
			upper := strings.ToUpper(string(t))
			if strings.Contains(upper, "DOCTYPE") || strings.Contains(upper, "ENTITY") {
				return fileErr(ErrCodeUnsupportedXML, "XML DOCTYPE and ENTITY declarations are forbidden")
			}
		case xml.StartElement:
			depth++
			if depth > maxXMLDepth {
				return fileErr(ErrCodeUnsupportedXML, "XML nesting exceeds maximum allowed depth")
			}
		case xml.EndElement:
			if depth > 0 {
				depth--
			}
		}
	}
	return nil
}

// extractSafeBlackboardZip validates a ZIP archive against traversal (zip-slip),
// symlinks, excessive entries, and decompression bombs, returning the candidate
// pool XML/text payloads inside.
func extractSafeBlackboardZip(raw []byte) ([][]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fileErr(ErrCodeUnsafeZip, "invalid ZIP archive: "+err.Error())
	}
	if len(zr.File) == 0 {
		return nil, fileErr(ErrCodeEmptyFile, "ZIP archive contains no files")
	}
	if len(zr.File) > maxZipEntries {
		return nil, fileErr(ErrCodeUnsafeZip,
			fmt.Sprintf("ZIP archive contains too many entries (limit %d)", maxZipEntries))
	}

	var (
		totalRead int64
		payloads  [][]byte
	)
	for _, f := range zr.File {
		if err := validateZipEntryName(f.Name); err != nil {
			return nil, err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fileErr(ErrCodeUnsafeZip, "ZIP archive must not contain symbolic links")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if f.UncompressedSize64 > uint64(maxZipEntryBytes) {
			return nil, fileErr(ErrCodeUnsafeZip, "ZIP entry exceeds maximum uncompressed size")
		}

		rc, openErr := f.Open()
		if openErr != nil {
			return nil, fileErr(ErrCodeUnsafeZip, "failed to open ZIP entry: "+openErr.Error())
		}
		entryBytes, readErr := io.ReadAll(io.LimitReader(rc, maxZipEntryBytes+1))
		closeErr := rc.Close()
		if readErr != nil {
			return nil, fileErr(ErrCodeUnsafeZip, "failed to read ZIP entry: "+readErr.Error())
		}
		if closeErr != nil {
			return nil, fileErr(ErrCodeUnsafeZip, "failed to close ZIP entry: "+closeErr.Error())
		}
		if int64(len(entryBytes)) > maxZipEntryBytes {
			return nil, fileErr(ErrCodeUnsafeZip, "ZIP entry exceeds maximum uncompressed size (possible ZIP bomb)")
		}
		totalRead += int64(len(entryBytes))
		if totalRead > maxZipTotalBytes {
			return nil, fileErr(ErrCodeUnsafeZip, "ZIP archive total uncompressed size exceeds limit (possible ZIP bomb)")
		}
		if len(entryBytes) > 64<<10 {
			compressed := f.CompressedSize64
			if compressed == 0 || uint64(len(entryBytes))/compressed > maxZipRatio {
				return nil, fileErr(ErrCodeUnsafeZip, "ZIP entry compression ratio exceeds safety threshold (possible ZIP bomb)")
			}
		}

		base := strings.ToLower(path.Base(strings.ReplaceAll(f.Name, "\\", "/")))
		if base == "imsmanifest.xml" || strings.HasPrefix(base, ".") {
			continue
		}
		ext := strings.ToLower(path.Ext(base))
		if ext == ".xml" || ext == ".dat" || ext == ".txt" {
			payloads = append(payloads, entryBytes)
		}
	}
	if len(payloads) == 0 {
		return nil, fileErr(ErrCodeEmptyFile, "ZIP archive does not contain any Blackboard question pool files")
	}
	return payloads, nil
}

func validateZipEntryName(name string) error {
	if name == "" {
		return fileErr(ErrCodeUnsafeZip, "ZIP archive contains an empty entry path")
	}
	if strings.ContainsRune(name, '\x00') {
		return fileErr(ErrCodeUnsafeZip, "ZIP entry path contains NUL bytes")
	}
	normalized := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(normalized, "/") {
		return fileErr(ErrCodeUnsafeZip, "ZIP entry path must not be absolute")
	}
	if len(normalized) >= 2 && normalized[1] == ':' {
		return fileErr(ErrCodeUnsafeZip, "ZIP entry path must not contain drive letters")
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return fileErr(ErrCodeUnsafeZip, "ZIP entry path contains directory traversal (..)")
		}
	}
	cleaned := path.Clean(normalized)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return fileErr(ErrCodeUnsafeZip, "ZIP entry path escapes archive root")
	}
	return nil
}

// toXHTMLVoidTags ensures HTML void tags (<br>, <hr>, <img>) emitted by the
// HTML sanitizer are XML-well-formed self-closing tags for XHTML output.
func toXHTMLVoidTags(sanitized string) string {
	return voidTagRe.ReplaceAllStringFunc(sanitized, func(tag string) string {
		if strings.HasSuffix(tag, "/>") {
			return tag
		}
		return tag[:len(tag)-1] + " />"
	})
}

func finalizeItem(itemNumber int, q Question, warnings []string) ParsedItem {
	status := StatusValid
	errCode := ""
	if len(warnings) > 0 {
		status = StatusWarning
		errCode = ErrCodeDroppedMedia
	}
	q.DefaultPoints = clampPoints(q.DefaultPoints)
	if q.Tags == nil {
		q.Tags = []string{}
	}
	qCopy := q
	return ParsedItem{
		ItemNumber:   itemNumber,
		Kind:         q.Kind,
		Prompt:       plainTextFromHTML(q.Prompt),
		CategoryPath: q.CategoryPath,
		Status:       status,
		ErrorCode:    errCode,
		Messages:     warnings,
		Question:     &qCopy,
	}
}

func errorItem(itemNumber int, kind, prompt, category, code, msg string) ParsedItem {
	return ParsedItem{
		ItemNumber:   itemNumber,
		Kind:         kind,
		Prompt:       plainTextFromHTML(prompt),
		CategoryPath: category,
		Status:       StatusError,
		ErrorCode:    code,
		Messages:     []string{msg},
	}
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }
