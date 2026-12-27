// Package sanitize cleans untrusted rich text before it is stored.
//
// The allowlist matches what the shared rich text editor produces
// (frontend/src/components/editor): paragraphs, headings h2–h4, emphasis,
// lists, quotes, code, rules, links, basic tables, and safe inline course media
// images (<img src="/api/v1/course-media/<uuid>.(png|jpg|webp)" alt="...">).
// Everything else is removed: scripts and other active content, every attribute
// that is not listed (event handlers and style included), external/data/SVG
// image sources, and links that are not absolute http, https or mailto URLs.
//
// The frontend sanitizes again when it renders (SafeContent), so neither layer
// is the only thing standing between author content and the page.
package sanitize

import (
	"errors"
	"io"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

var (
	// smallCount accepts the numbers an ordered list start or a table span holds.
	smallCount = regexp.MustCompile(`^[1-9][0-9]{0,3}$`)
	// absoluteHref keeps <a href> restricted to absolute http, https, or mailto
	// URLs even while relative paths are permitted specifically for course media.
	absoluteHref = regexp.MustCompile(`^(?i)(?:https?://|mailto:)`)
	// courseMediaSrc matches ONLY canonical server-issued safe raster course media
	// URLs: /api/v1/course-media/<uuid>.(png|jpg|webp).
	courseMediaSrc = regexp.MustCompile(
		`^/api/v1/course-media/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(png|jpg|webp)$`,
	)
)

// policy is built once. A bluemonday policy is safe for concurrent use as long
// as nothing changes it after it is built, and nothing does.
var policy = newPolicy()

func newPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()

	p.AllowElements(
		"p", "br", "hr",
		"strong", "b", "em", "i", "u", "s", "strike", "span",
		"h2", "h3", "h4",
		"ul", "ol", "li",
		"blockquote", "code", "pre",
		"table", "caption", "thead", "tbody", "tfoot", "tr", "th", "td",
	)
	p.AllowAttrs("start").Matching(smallCount).OnElements("ol")
	p.AllowAttrs("colspan", "rowspan").Matching(smallCount).OnElements("th", "td")

	// Allow relative paths on URL attributes so img[src] can match
	// /api/v1/course-media/<uuid>.(png|jpg|webp); a[href] still enforces
	// absoluteHref + scheme allowlist so relative and fragment links stay stripped.
	p.AllowURLSchemes("http", "https", "mailto")
	p.RequireParseableURLs(true)
	p.AllowRelativeURLs(true)

	// Links: absolute http(s) and mailto only, so that no href can run script
	// (javascript:, vbscript:, data:) or point somewhere inside the app.
	p.AllowAttrs("href").Matching(absoluteHref).OnElements("a")
	// rel and target are not in the allowlist, so whatever the input says is
	// dropped and replaced: every link gets rel="nofollow noreferrer", and links
	// to another site also open in a new tab with rel="noopener". The output
	// is therefore the same however often it is sanitized.
	p.RequireNoFollowOnLinks(true)
	p.RequireNoReferrerOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)

	// Safe inline course media images only: server-issued UUID raster paths
	// (/api/v1/course-media/<uuid>.(png|jpg|webp)) and optional alt text.
	p.AllowAttrs("src").Matching(courseMediaSrc).OnElements("img")
	p.AllowAttrs("alt").OnElements("img")

	// Removed with everything inside them, not only their tags. bluemonday
	// already does this for script, style, iframe, object and a few more.
	p.SkipElementsContent("svg", "math", "template", "textarea", "select")
	// Keeps words apart where a removed tag stood between them.
	p.AddSpaceWhenStrippingTag(true)
	return p
}

// HTML returns raw with every element, attribute and URL outside the allowlist
// removed. It is safe for concurrent use.
func HTML(raw string) string {
	out := policy.Sanitize(raw)
	if !strings.Contains(out, "<img") {
		return out
	}
	return dropInvalidImages(out)
}

// IsBlank reports whether cleaned HTML shows nothing: no image and no text
// other than white space. Call it on the output of HTML.
func IsBlank(clean string) bool {
	z := html.NewTokenizer(strings.NewReader(clean))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return true
		case html.TextToken:
			if strings.TrimSpace(string(z.Text())) != "" {
				return false
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			if name, _ := z.TagName(); string(name) == "img" {
				return false
			}
		}
	}
}

// inline lists the allowed elements that do not separate words.
var inline = map[string]bool{
	"strong": true, "b": true, "em": true, "i": true, "u": true, "s": true,
	"strike": true, "span": true, "code": true, "a": true,
}

// Text returns what cleaned HTML says: no markup, entities decoded, and white
// space collapsed, with a space wherever a block or a line ends. It is for
// searching, not for display. Call it on the output of HTML.
func Text(clean string) string {
	var b strings.Builder
	b.Grow(len(clean))
	z := html.NewTokenizer(strings.NewReader(clean))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(b.String()), " ")
		case html.TextToken:
			b.Write(z.Text())
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			if name, _ := z.TagName(); !inline[string(name)] {
				b.WriteByte(' ')
			}
		}
	}
}

// dropInvalidImages removes any <img> tag whose src was stripped by bluemonday
// (for example <img src="https://evil.test/x.png" alt="x"> leaving <img alt="x">)
// so that every surviving <img> carries a validated /api/v1/course-media/ src.
func dropInvalidImages(in string) string {
	var b strings.Builder
	b.Grow(len(in))
	z := html.NewTokenizer(strings.NewReader(in))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			if errors.Is(z.Err(), io.EOF) {
				return b.String()
			}
			// Tokenizing bluemonday output should never fail; return safe text.
			return b.String()
		}
		if tt == html.StartTagToken || tt == html.SelfClosingTagToken {
			tok := z.Token()
			if tok.Data == "img" {
				if !hasValidCourseMediaSrc(tok.Attr) {
					b.WriteByte(' ')
					continue
				}
				b.WriteString(tok.String())
				continue
			}
		}
		b.Write(z.Raw())
	}
}

func hasValidCourseMediaSrc(attrs []html.Attribute) bool {
	for _, attr := range attrs {
		if attr.Key == "src" && courseMediaSrc.MatchString(attr.Val) {
			return true
		}
	}
	return false
}
