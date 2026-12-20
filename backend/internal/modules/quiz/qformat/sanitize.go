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
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	xnethtml "golang.org/x/net/html"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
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

	// Strips Blackboard/ExamView embedded file tokens such as
	// "@X@EmbeddedFile.requestUrlStub@X@" or "@X@EmbeddedFile.location@X@".
	bbEmbeddedPrefixRe = regexp.MustCompile(`(?i)^@X@EmbeddedFile\.[A-Za-z0-9_]+@X@`)

	// Matches a single outer <p>...</p> wrapper without nested block tags.
	singleParagraphRe = regexp.MustCompile(`(?is)^<p>([\s\S]*)</p>$`)

	// Default image limits used by the built-in zero-write preview resolver.
	defaultBundledImageLimits = imagecheck.Limits{
		MaxBytes:     2 << 20,
		MaxDimension: 4096,
	}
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
	cleaned, warnings, _ := sanitizeRichTextWithMedia(raw, nil)
	return cleaned, warnings
}

// sanitizeRichTextWithMedia resolves any archive-bundled images referenced in
// raw (when media != nil), then passes the result through platform/sanitize.HTML
// so only canonical /api/v1/course-media/<uuid>.(png|jpg|webp) URLs survive.
func sanitizeRichTextWithMedia(raw string, media *zipMediaContext) (string, []string, []string) {
	var (
		warnings  []string
		mediaKeys []string
	)
	if svgTagRe.MatchString(raw) {
		warnings = append(warnings, "SVG image or inline SVG element was dropped for security.")
	}

	rewritten := raw
	var handledByZip bool
	if media != nil && strings.Contains(strings.ToLower(raw), "<img") {
		rewritten, warnings, mediaKeys, handledByZip = rewriteBundledImages(raw, media, warnings)
	}

	if !handledByZip {
		for _, tag := range imgTagRe.FindAllString(rewritten, -1) {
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
	}

	cleaned := sanitize.HTML(rewritten)
	return cleaned, warnings, mediaKeys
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
// previews, Aiken export, and short-answer matching.
func plainTextFromHTML(raw string) string {
	s := blockBreakRe.ReplaceAllString(raw, " ")
	s = htmlTagStripRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = whitespaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// cleanPlainAnswerText returns plain single-line text for short-answer keys.
func cleanPlainAnswerText(raw string) (string, []string) {
	sanitized, warnings := sanitizeRichText(raw)
	return plainTextFromHTML(sanitized), warnings
}

// cleanOptionText sanitizes an MCQ/multi_select option. It preserves sanitized
// HTML (such as inline <img src="/api/v1/course-media/..."> formulas or inline
// formatting) while collapsing plain text choices into clean strings.
func cleanOptionText(raw string) (string, []string) {
	text, warnings, _ := cleanOptionTextWithMedia(raw, nil)
	return text, warnings
}

func cleanOptionTextWithMedia(raw string, media *zipMediaContext) (string, []string, []string) {
	sanitized, warnings, mediaKeys := sanitizeRichTextWithMedia(raw, media)
	if sanitize.IsBlank(sanitized) {
		return "", warnings, mediaKeys
	}
	trimmed := strings.TrimSpace(sanitized)
	unwrapped := unwrapSingleParagraph(trimmed)
	if strings.Contains(unwrapped, "<") {
		return unwrapped, warnings, mediaKeys
	}
	return plainTextFromHTML(sanitized), warnings, mediaKeys
}

func unwrapSingleParagraph(sanitized string) string {
	m := singleParagraphRe.FindStringSubmatch(sanitized)
	if len(m) != 2 {
		return sanitized
	}
	inner := strings.TrimSpace(m[1])
	// Do not unwrap if there are multiple sibling paragraphs inside.
	if strings.Contains(strings.ToLower(inner), "</p>") {
		return sanitized
	}
	return inner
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

type zipPoolEntry struct {
	Path string
	Data []byte
}

type zipPackage struct {
	PoolEntries []zipPoolEntry
	// MediaFiles maps normalized lowercase POSIX archive path -> raw file bytes.
	MediaFiles map[string][]byte
	// MediaKeys preserves deterministic archive order for suffix/basename lookups.
	MediaKeys []string
}

type zipMediaContext struct {
	pkg          *zipPackage
	poolPath     string
	resolver     MediaResolver
	resolvedURLs map[string]string
	resolvedRaw  map[string][]byte
	failedErrors map[string]string
}

func newDefaultDryRunResolver() MediaResolver {
	var seq int
	return func(_ string, raw []byte) (string, error) {
		img, err := imagecheck.Validate(raw, defaultBundledImageLimits)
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

func newZipMediaContext(pkg *zipPackage, resolver MediaResolver) *zipMediaContext {
	if resolver == nil {
		resolver = newDefaultDryRunResolver()
	}
	return &zipMediaContext{
		pkg:          pkg,
		resolver:     resolver,
		resolvedURLs: map[string]string{},
		resolvedRaw:  map[string][]byte{},
		failedErrors: map[string]string{},
	}
}

func (m *zipMediaContext) forPool(poolPath string) *zipMediaContext {
	return &zipMediaContext{
		pkg:          m.pkg,
		poolPath:     poolPath,
		resolver:     m.resolver,
		resolvedURLs: m.resolvedURLs,
		resolvedRaw:  m.resolvedRaw,
		failedErrors: m.failedErrors,
	}
}

func (m *zipMediaContext) lookup(rawSrc string) (string, []byte, bool) {
	trimmed := strings.TrimSpace(html.UnescapeString(rawSrc))
	if trimmed == "" {
		return "", nil, false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "//") ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "javascript:") ||
		strings.HasPrefix(lower, "vbscript:") {
		return "", nil, false
	}

	stripped := bbEmbeddedPrefixRe.ReplaceAllString(trimmed, "")
	if idx := strings.IndexAny(stripped, "?#"); idx >= 0 {
		stripped = stripped[:idx]
	}
	stripped = strings.ReplaceAll(stripped, "\\", "/")
	if unescaped, err := url.PathUnescape(stripped); err == nil {
		stripped = unescaped
	}
	stripped = strings.TrimLeft(stripped, "/")
	cleaned := path.Clean(stripped)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", nil, false
	}
	needle := strings.ToLower(cleaned)

	// 1. Exact path match inside archive.
	if data, ok := m.pkg.MediaFiles[needle]; ok {
		return needle, data, true
	}

	// 2. Relative to the pool resource directory (e.g. res00000.dat -> res00000/...).
	if m.poolPath != "" {
		normPool := strings.ToLower(strings.ReplaceAll(m.poolPath, "\\", "/"))
		ext := path.Ext(normPool)
		poolBase := strings.TrimSuffix(normPool, ext)
		candidates := []string{poolBase + "/" + needle}
		if dir := path.Dir(normPool); dir != "." && dir != "" {
			candidates = append(candidates, dir+"/"+needle)
		}
		for _, cand := range candidates {
			if data, ok := m.pkg.MediaFiles[cand]; ok {
				return cand, data, true
			}
		}
	}

	// 3. Unique path suffix match (e.g. ppg/examview/10_math/mc001-1.jpg -> res00000/ppg/examview/10_math/mc001-1.jpg).
	suffix := "/" + needle
	var suffixMatch string
	suffixHits := 0
	for _, key := range m.pkg.MediaKeys {
		if strings.HasSuffix(key, suffix) {
			suffixMatch = key
			suffixHits++
		}
	}
	if suffixHits == 1 {
		return suffixMatch, m.pkg.MediaFiles[suffixMatch], true
	}

	// 4. Unique basename fallback when the reference has no directory component.
	if !strings.Contains(needle, "/") {
		var baseMatch string
		baseHits := 0
		for _, key := range m.pkg.MediaKeys {
			if path.Base(key) == needle {
				baseMatch = key
				baseHits++
			}
		}
		if baseHits == 1 {
			return baseMatch, m.pkg.MediaFiles[baseMatch], true
		}
	}
	return "", nil, false
}

func rewriteBundledImages(raw string, media *zipMediaContext, warnings []string) (string, []string, []string, bool) {
	var (
		out             strings.Builder
		mediaKeys       []string
		droppedExternal bool
	)
	out.Grow(len(raw))

	z := xnethtml.NewTokenizer(strings.NewReader(raw))
	for {
		tt := z.Next()
		if tt == xnethtml.ErrorToken {
			break
		}
		if tt == xnethtml.StartTagToken || tt == xnethtml.SelfClosingTagToken {
			tok := z.Token()
			if tok.Data == "img" {
				srcIdx := -1
				for i, attr := range tok.Attr {
					if attr.Key == "src" {
						srcIdx = i
						break
					}
				}
				if srcIdx < 0 {
					continue
				}
				src := strings.TrimSpace(tok.Attr[srcIdx].Val)
				if safeMediaPathRe.MatchString(src) {
					out.Write(z.Raw())
					continue
				}

				key, imgData, found := media.lookup(src)
				if !found {
					lower := strings.ToLower(src)
					if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
						strings.HasPrefix(lower, "//") || strings.HasPrefix(lower, "data:") ||
						strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") {
						if !droppedExternal {
							droppedExternal = true
							warnings = append(warnings, "Embedded or external image was dropped; upload images through course media after import.")
						}
					} else {
						displayName := path.Base(strings.ReplaceAll(bbEmbeddedPrefixRe.ReplaceAllString(src, ""), "\\", "/"))
						warnings = appendUnique(warnings, fmt.Sprintf("Bundled image %q was not found in the ZIP archive and was skipped.", displayName))
					}
					continue
				}

				if prevErr, failed := media.failedErrors[key]; failed {
					warnings = appendUnique(warnings, fmt.Sprintf("Bundled image %q was rejected (%s).", path.Base(key), prevErr))
					continue
				}

				resolvedURL, ok := media.resolvedURLs[key]
				if !ok {
					u, resolveErr := media.resolver(key, imgData)
					if resolveErr != nil || !safeMediaPathRe.MatchString(u) {
						reason := "unsupported image format"
						if resolveErr != nil {
							reason = resolveErr.Error()
						}
						media.failedErrors[key] = reason
						warnings = appendUnique(warnings, fmt.Sprintf("Bundled image %q was rejected (%s).", path.Base(key), reason))
						continue
					}
					resolvedURL = u
					media.resolvedURLs[key] = resolvedURL
					media.resolvedRaw[key] = imgData
				}

				tok.Attr[srcIdx].Val = resolvedURL
				out.WriteString(tok.String())
				if !slices.Contains(mediaKeys, key) {
					mediaKeys = append(mediaKeys, key)
				}
				continue
			}
		}
		out.Write(z.Raw())
	}
	return out.String(), warnings, mediaKeys, true
}

func appendUnique(list []string, msg string) []string {
	if slices.Contains(list, msg) {
		return list
	}
	return append(list, msg)
}

func isMediaExtension(ext string) bool {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".svg", ".svgz", ".bmp", ".tif", ".tiff":
		return true
	default:
		return false
	}
}

// extractSafeBlackboardZip validates a ZIP archive against traversal (zip-slip),
// symlinks, excessive entries, and decompression bombs, returning pool XML/text
// payloads together with any bundled media assets inside the archive.
func extractSafeBlackboardZip(raw []byte) (zipPackage, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return zipPackage{}, fileErr(ErrCodeUnsafeZip, "invalid ZIP archive: "+err.Error())
	}
	if len(zr.File) == 0 {
		return zipPackage{}, fileErr(ErrCodeEmptyFile, "ZIP archive contains no files")
	}
	if len(zr.File) > maxZipEntries {
		return zipPackage{}, fileErr(ErrCodeZipTooManyEntries,
			fmt.Sprintf("ZIP archive contains %d entries, exceeding the safety limit of %d", len(zr.File), maxZipEntries))
	}

	pkg := zipPackage{
		MediaFiles: map[string][]byte{},
	}
	var totalRead int64
	for _, f := range zr.File {
		normalizedPath, pathErr := validateZipEntryName(f.Name)
		if pathErr != nil {
			return zipPackage{}, pathErr
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return zipPackage{}, fileErr(ErrCodeUnsafeZip, "ZIP archive must not contain symbolic links")
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(normalizedPath, "/") {
			continue
		}
		if f.UncompressedSize64 > uint64(maxZipEntryBytes) {
			return zipPackage{}, fileErr(ErrCodeZipTooLarge,
				fmt.Sprintf("ZIP entry %q exceeds maximum uncompressed file size of 5 MiB", path.Base(normalizedPath)))
		}

		remainingTotal := maxZipTotalBytes - totalRead
		if remainingTotal <= 0 {
			return zipPackage{}, fileErr(ErrCodeZipTooLarge,
				"ZIP archive total uncompressed size exceeds the 25 MiB safety limit")
		}
		readCap := min(int64(maxZipEntryBytes), remainingTotal)

		rc, openErr := f.Open()
		if openErr != nil {
			return zipPackage{}, fileErr(ErrCodeUnsafeZip, "failed to open ZIP entry: "+openErr.Error())
		}
		entryBytes, readErr := io.ReadAll(io.LimitReader(rc, readCap+1))
		closeErr := rc.Close()
		if readErr != nil {
			return zipPackage{}, fileErr(ErrCodeUnsafeZip, "failed to read ZIP entry: "+readErr.Error())
		}
		if closeErr != nil {
			return zipPackage{}, fileErr(ErrCodeUnsafeZip, "failed to close ZIP entry: "+closeErr.Error())
		}
		if int64(len(entryBytes)) > int64(maxZipEntryBytes) {
			return zipPackage{}, fileErr(ErrCodeZipTooLarge,
				fmt.Sprintf("ZIP entry %q exceeds maximum uncompressed size of 5 MiB", path.Base(normalizedPath)))
		}
		totalRead += int64(len(entryBytes))
		if totalRead > maxZipTotalBytes {
			return zipPackage{}, fileErr(ErrCodeZipTooLarge,
				"ZIP archive total uncompressed size exceeds the 25 MiB safety limit")
		}
		if len(entryBytes) > zipRatioMinBytes {
			compressed := f.CompressedSize64
			if compressed == 0 || uint64(len(entryBytes))/compressed > maxZipRatio {
				return zipPackage{}, fileErr(ErrCodeUnsafeZip,
					"ZIP entry compression ratio exceeds safety threshold (possible ZIP bomb)")
			}
		}

		base := strings.ToLower(path.Base(normalizedPath))
		if base == "imsmanifest.xml" || strings.HasPrefix(base, ".") ||
			strings.HasPrefix(strings.ToLower(normalizedPath), "__macosx/") {
			continue
		}
		ext := strings.ToLower(path.Ext(base))
		switch {
		case ext == ".xml" || ext == ".dat" || ext == ".txt":
			pkg.PoolEntries = append(pkg.PoolEntries, zipPoolEntry{
				Path: normalizedPath,
				Data: entryBytes,
			})
		case isMediaExtension(ext):
			key := strings.ToLower(normalizedPath)
			if _, exists := pkg.MediaFiles[key]; !exists {
				pkg.MediaKeys = append(pkg.MediaKeys, key)
			}
			pkg.MediaFiles[key] = entryBytes
		}
	}
	if len(pkg.PoolEntries) == 0 {
		return zipPackage{}, fileErr(ErrCodeEmptyFile, "ZIP archive does not contain any Blackboard question pool files")
	}
	return pkg, nil
}

func validateZipEntryName(name string) (string, error) {
	if name == "" {
		return "", fileErr(ErrCodeUnsafeZip, "ZIP archive contains an empty entry path")
	}
	if strings.ContainsRune(name, '\x00') {
		return "", fileErr(ErrCodeUnsafeZip, "ZIP entry path contains NUL bytes")
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return "", fileErr(ErrCodeUnsafeZip, "ZIP entry path contains illegal control characters")
	}
	normalized := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(normalized, "/") {
		return "", fileErr(ErrCodeUnsafeZip, "ZIP entry path must not be absolute")
	}
	if len(normalized) >= 2 && normalized[1] == ':' {
		return "", fileErr(ErrCodeUnsafeZip, "ZIP entry path must not contain drive letters")
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return "", fileErr(ErrCodeUnsafeZip, "ZIP entry path contains directory traversal (..)")
		}
	}
	isDir := strings.HasSuffix(normalized, "/")
	cleaned := path.Clean(normalized)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fileErr(ErrCodeUnsafeZip, "ZIP entry path escapes archive root")
	}
	if isDir && cleaned != "." {
		return cleaned + "/", nil
	}
	return cleaned, nil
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
	return finalizeItemWithMedia(itemNumber, q, warnings, nil)
}

func finalizeItemWithMedia(itemNumber int, q Question, warnings []string, mediaKeys []string) ParsedItem {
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
		MediaKeys:    mediaKeys,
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
