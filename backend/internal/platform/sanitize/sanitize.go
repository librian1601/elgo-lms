// Package sanitize cleans untrusted rich text before it is stored.
//
// The allowlist matches what the shared rich text editor produces
// (frontend/src/components/editor): paragraphs, headings h2–h4, emphasis,
// lists, quotes, code, rules, links and basic tables. Everything else is
// removed: scripts and other active content, every attribute that is not
// listed (event handlers and style included), and links that are not
// absolute http, https or mailto URLs.
//
// The frontend sanitizes again when it renders (SafeContent), so neither layer
// is the only thing standing between author content and the page.
package sanitize

import (
	"regexp"

	"github.com/microcosm-cc/bluemonday"
)

// smallCount accepts the numbers an ordered list start or a table span holds.
var smallCount = regexp.MustCompile(`^[1-9][0-9]{0,3}$`)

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

	// Links: absolute http(s) and mailto only, so that no href can run script
	// (javascript:, vbscript:, data:) or point somewhere inside the app.
	p.AllowAttrs("href").OnElements("a")
	p.AllowURLSchemes("http", "https", "mailto")
	p.RequireParseableURLs(true)
	p.AllowRelativeURLs(false)
	// rel and target are not in the allowlist, so whatever the input says is
	// dropped and replaced: every link gets rel="nofollow noreferrer", and links
	// to another site also open in a new tab with rel="noopener". The output
	// is therefore the same however often it is sanitized.
	p.RequireNoFollowOnLinks(true)
	p.RequireNoReferrerOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)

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
	return policy.Sanitize(raw)
}
