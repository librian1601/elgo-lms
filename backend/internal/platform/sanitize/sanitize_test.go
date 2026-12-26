package sanitize

import (
	"errors"
	"io"
	"net/url"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/html"
)

var cases = []struct {
	name, in, want string
}{
	// Editor output passes through unchanged.
	{"empty", ``, ``},
	{"plain text", `plain text`, `plain text`},
	{
		"inline marks",
		`<p>Hello <strong>bold</strong> <b>b</b> <em>it</em> <i>i</i> <u>u</u> <s>s</s> <strike>st</strike> <code>c</code></p>`,
		`<p>Hello <strong>bold</strong> <b>b</b> <em>it</em> <i>i</i> <u>u</u> <s>s</s> <strike>st</strike> <code>c</code></p>`,
	},
	{"headings", `<h2>Two</h2><h3>Three</h3><h4>Four</h4>`, `<h2>Two</h2><h3>Three</h3><h4>Four</h4>`},
	{
		"lists",
		`<ol start="3"><li><p>a</p></li></ol><ul><li><p>b</p></li></ul>`,
		`<ol start="3"><li><p>a</p></li></ol><ul><li><p>b</p></li></ul>`,
	},
	{
		"blocks",
		`<blockquote><p>q</p></blockquote><pre><code>x &lt; y</code></pre><hr><p>a<br>b</p>`,
		`<blockquote><p>q</p></blockquote><pre><code>x &lt; y</code></pre><hr><p>a<br>b</p>`,
	},
	{
		"table",
		`<table><caption>c</caption><thead><tr><th colspan="2">h</th></tr></thead><tbody><tr><td rowspan="2">d</td></tr></tbody></table>`,
		`<table><caption>c</caption><thead><tr><th colspan="2">h</th></tr></thead><tbody><tr><td rowspan="2">d</td></tr></tbody></table>`,
	},
	{"escaped text", `<p>2 &lt; 3 &amp; 4</p>`, `<p>2 &lt; 3 &amp; 4</p>`},

	// Links keep only an href, and always carry the same rel and target.
	{
		"web link",
		`<p><a target="_self" rel="opener" href="https://example.com/a?b=1&amp;c=2">link</a></p>`,
		`<p><a href="https://example.com/a?b=1&amp;c=2" rel="nofollow noreferrer noopener" target="_blank">link</a></p>`,
	},
	{
		"mail link",
		`<p><a href="mailto:guru@sekolah.sch.id">mail</a></p>`,
		`<p><a href="mailto:guru@sekolah.sch.id" rel="nofollow noreferrer">mail</a></p>`,
	},
	{"relative link", `<p><a href="/courses/1">r</a></p>`, `<p> r </p>`},
	{"fragment link", `<p><a href="#top">f</a></p>`, `<p> f </p>`},

	// Attacks.
	{"script", `<script>alert(1)</script><p>after</p>`, `<p>after</p>`},
	{"nested script", `<<script>script>alert(1)<</script>/script>`, `&lt;/script&gt;`},
	{"img onerror", `<img src=x onerror=alert(1)>`, ` `},
	{"javascript url", `<a href="javascript:alert(1)">x</a>`, ` x `},
	{"mixed case scheme", `<a href="JaVaScRiPt:alert(1)">x</a>`, ` x `},
	{"entity scheme", `<a href="&#106;avascript:alert(1)">x</a>`, ` x `},
	{"tab in scheme", "<a href=\"java\tscript:alert(1)\">x</a>", ` x `},
	{"data url", `<a href="data:text/html;base64,PHNjcmlwdD4=">x</a>`, ` x `},
	{"vbscript url", `<a href="vbscript:msgbox(1)">x</a>`, ` x `},
	{"handler on link", `<a href="https://example.com" onmouseover="alert(1)">x</a>`, `<a href="https://example.com" rel="nofollow noreferrer noopener" target="_blank">x</a>`},
	{"svg onload", `<svg onload=alert(1)><circle r="1"/></svg>`, `   `},
	{"svg script", `<svg><script>alert(1)</script><text>t</text></svg>after`, `    after`},
	{"math", `<math><mi xlink:href="javascript:alert(1)">m</mi></math>`, `    `},
	{"iframe", `<iframe src="https://evil.test"></iframe>`, `  `},
	{"object embed", `<object data="x.swf"></object><embed src="x.swf">`, `   `},
	{
		"style and attributes",
		`<style>body{display:none}</style><p style="color:red" class="x" id="y" onclick="alert(1)">p</p>`,
		`<p>p</p>`,
	},
	{"style url", `<span style="background:url(javascript:alert(1))">s</span>`, `<span>s</span>`},
	{"form", `<form action="https://evil.test"><input name="q"><button>go</button></form>`, `   go  `},
	{"bad span count", `<table><tr><td rowspan="x" colspan="0">d</td></tr></table>`, `<table><tr><td>d</td></tr></table>`},
	{"noscript breakout", `<noscript><p title="</noscript><img src=x onerror=alert(1)>"></noscript>`, `   &#34;&gt; `},
	{"unlisted block", `<div>a</div><div>b</div><h1>c</h1>`, ` a  b  c `},

	// Safe inline course media images: only /api/v1/course-media/<uuid>.(png|jpg|webp).
	{
		"course media png with alt",
		`<p><img src="/api/v1/course-media/11111111-2222-4333-8444-555555555555.png" alt="Diagram" onerror="alert(1)" style="width:100%"></p>`,
		`<p><img src="/api/v1/course-media/11111111-2222-4333-8444-555555555555.png" alt="Diagram"></p>`,
	},
	{
		"course media webp without alt",
		`<img src="/api/v1/course-media/aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee.webp">`,
		`<img src="/api/v1/course-media/aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee.webp">`,
	},
	{
		"course media jpg",
		`<img src="/api/v1/course-media/01234567-89ab-4cde-8f01-23456789abcd.jpg" alt="Photo">`,
		`<img src="/api/v1/course-media/01234567-89ab-4cde-8f01-23456789abcd.jpg" alt="Photo">`,
	},
	{
		"external image rejected",
		`<p><img src="https://evil.test/track.png" alt="tracker"></p>`,
		`<p> </p>`,
	},
	{
		"data url image rejected",
		`<p><img src="data:image/png;base64,iVBORw0KGgo=" alt="inline"></p>`,
		`<p> </p>`,
	},
	{
		"javascript url image rejected",
		`<p><img src="javascript:alert(1)" alt="xss"></p>`,
		`<p> </p>`,
	},
	{
		"svg course media rejected",
		`<p><img src="/api/v1/course-media/11111111-2222-4333-8444-555555555555.svg" alt="vector"></p>`,
		`<p> </p>`,
	},
	{
		"traversal course media rejected",
		`<p><img src="/api/v1/course-media/../avatars/11111111-2222-4333-8444-555555555555.png" alt="escape"></p>`,
		`<p> </p>`,
	},
	{
		"query string course media rejected",
		`<p><img src="/api/v1/course-media/11111111-2222-4333-8444-555555555555.png?x=1" alt="q"></p>`,
		`<p> </p>`,
	},
	{
		"img without src rejected",
		`<p><img alt="orphan"></p>`,
		`<p> </p>`,
	},
}

func TestHTML(t *testing.T) {
	t.Parallel()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := HTML(tt.in)
			if got != tt.want {
				t.Errorf("HTML(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
			if again := HTML(got); again != got {
				t.Errorf("not idempotent: %q became %q", got, again)
			}
			checkAllowlist(t, got)
		})
	}
}

// The policy is shared by every request, so it must give each caller the
// same answer when they run at once. Run with -race.
func TestHTMLConcurrent(t *testing.T) {
	t.Parallel()
	const workers = 16
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for _, tt := range cases {
				if got := HTML(tt.in); got != tt.want {
					t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
				}
			}
		})
	}
	wg.Wait()
}

func FuzzHTML(f *testing.F) {
	for _, tt := range cases {
		f.Add(tt.in)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		checkAllowlist(t, HTML(raw))
	})
}

// allowedAttrs lists, per allowed element, the attributes it may keep.
var allowedAttrs = map[string]map[string]bool{
	"a":   {"href": true, "rel": true, "target": true},
	"img": {"src": true, "alt": true},
	"ol":  {"start": true},
	"th":  {"colspan": true, "rowspan": true},
	"td":  {"colspan": true, "rowspan": true},
}

var allowedElements = map[string]bool{
	"p": true, "br": true, "hr": true, "strong": true, "b": true, "em": true, "i": true,
	"u": true, "s": true, "strike": true, "span": true, "h2": true, "h3": true, "h4": true,
	"ul": true, "ol": true, "li": true, "blockquote": true, "code": true, "pre": true, "a": true,
	"img": true, "table": true, "caption": true, "thead": true, "tbody": true, "tfoot": true,
	"tr": true, "th": true, "td": true,
}

// checkAllowlist parses sanitized output the way a browser tokenizes it and
// fails on any element, attribute or link scheme outside the allowlist.
func checkAllowlist(t *testing.T, out string) {
	t.Helper()
	z := html.NewTokenizer(strings.NewReader(out))
	for {
		switch z.Next() {
		case html.ErrorToken:
			if err := z.Err(); !errors.Is(err, io.EOF) {
				t.Fatalf("tokenizing %q: %v", out, err)
			}
			return
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			token := z.Token()
			if !allowedElements[token.Data] {
				t.Fatalf("element <%s> in %q", token.Data, out)
			}
			hasValidSrc := false
			for _, attr := range token.Attr {
				if !allowedAttrs[token.Data][attr.Key] {
					t.Fatalf("attribute %s on <%s> in %q", attr.Key, token.Data, out)
				}
				if attr.Key == "href" {
					checkHref(t, attr.Val, out)
				}
				if token.Data == "img" && attr.Key == "src" {
					if !courseMediaSrc.MatchString(attr.Val) {
						t.Fatalf("img src %q outside /api/v1/course-media/ allowlist in %q", attr.Val, out)
					}
					hasValidSrc = true
				}
			}
			if token.Data == "img" && !hasValidSrc {
				t.Fatalf("img without valid course-media src in %q", out)
			}
		case html.CommentToken, html.DoctypeToken:
			t.Fatalf("comment or doctype in %q", out)
		case html.TextToken:
		}
	}
}

func checkHref(t *testing.T, href, out string) {
	t.Helper()
	parsed, err := url.Parse(href)
	if err != nil {
		t.Fatalf("unparseable href %q in %q", href, out)
	}
	switch parsed.Scheme {
	case "http", "https", "mailto":
	default:
		t.Fatalf("href scheme %q in %q", parsed.Scheme, out)
	}
}

func TestText(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, in, want string }{
		{"empty", ``, ``},
		{"blocks are apart", `<p>satu</p><p>dua</p><ul><li>tiga</li><li>empat</li></ul>`, `satu dua tiga empat`},
		{"inline marks do not split words", `<p>foto<strong>sin</strong><em>tesis</em></p>`, `fotosintesis`},
		{"line breaks and cells are apart", `<p>a<br>b</p><table><tr><td>c</td><td>d</td></tr></table>`, `a b c d`},
		{"entities are decoded", `<p>R&amp;D, x &lt; y, it&#39;s</p>`, `R&D, x < y, it's`},
		{"white space collapses", "<p>  a \n\t b&nbsp; </p>", `a b`},
		{"attributes are not text", `<p><a href="https://example.com/rahasia">tautan</a></p>`, `tautan`},
		{"images say nothing", `<p>x<img src="/api/v1/course-media/018f0000-0000-7000-8000-000000000000.png" alt="y">z</p>`, `x z`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Text(tt.in); got != tt.want {
				t.Errorf("Text(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
