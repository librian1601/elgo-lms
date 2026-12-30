package site

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// validProps are complete properties for each widget type.
var validProps = map[string]string{
	WidgetHeroBanner: `{"eyebrow":"Portal","title":"Halo","subtitle":"Baris 1\r\nBaris 2","primary_cta_label":"Masuk","primary_cta_href":"/login",
		"secondary_cta_label":"","secondary_cta_href":"","alignment":"left","show_search":true,"media_url":"https://cdn.example.edu/a.jpg"}`,
	WidgetFeaturedCourses:  `{"title":"Kelas","subtitle":"","limit":6,"show_category_filter":true,"empty_text":"Kosong"}`,
	WidgetAnnouncements:    `{"title":"Kabar","limit":5,"show_excerpt":true}`,
	WidgetAcademicAgenda:   `{"title":"Agenda","show_term_banner":true,"show_upcoming_agenda":true,"agenda_limit":5}`,
	WidgetInstitutionStats: `{"title":"Angka","show_courses":true,"show_students":false,"show_instructors":false,"show_categories":true}`,
	WidgetRichText:         `{"title":"Teks","body_html":"<p>Isi</p>","media_url":"","media_alt":"","media_position":"left"}`,
	WidgetFeatureCards:     `{"title":"","subtitle":"","columns":3,"items":[{"icon":"globe","title":"Kartu","description":"","href":"/courses"}]}`,
	WidgetCTABanner:        `{"title":"Ayo","description":"","button_label":"Mulai","button_href":"#info","variant":"primary"}`,
	WidgetFAQ:              `{"title":"","items":[{"question":"Apa?","answer":"Ini.\nItu."}]}`,
	WidgetVideo:            `{"title":"","caption":"","embed_url":"https://youtu.be/dQw4w9WgXcQ"}`,
	WidgetSpacer:           `{"height":"md","show_divider":true}`,
}

func widgetJSON(id, kind, props string) string {
	return fmt.Sprintf(`{"id":%q,"type":%q,"hidden":false,"props":%s}`, id, kind, props)
}

func sectionJSON(id string, widgets ...string) string {
	return fmt.Sprintf(`{"id":%q,"layout":"1-col","hidden":false,"surface":"default","columns":[{"widgets":[%s]}]}`, id, strings.Join(widgets, ","))
}

func layoutJSON(sections ...string) string {
	return fmt.Sprintf(`{"schema_version":1,"sections":[%s]}`, strings.Join(sections, ","))
}

// withProp replaces one property of the valid properties of a widget type.
func withProp(t *testing.T, kind, field string, value any) string {
	t.Helper()
	var props map[string]any
	if err := json.Unmarshal([]byte(validProps[kind]), &props); err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
	props[field] = value
	raw, err := json.Marshal(props)
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
	return string(raw)
}

func problemsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	if err == nil {
		return nil
	}
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) || !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("error = %v, want a validation error", err)
	}
	return invalid.Fields
}

func TestParseHomepageLayoutAcceptsEveryWidget(t *testing.T) {
	t.Parallel()
	if len(validProps) != len(newWidgetProps) {
		t.Fatalf("%d valid examples for %d widget types", len(validProps), len(newWidgetProps))
	}
	var widgets []string
	for i, kind := range slices.Sorted(maps.Keys(newWidgetProps)) {
		widgets = append(widgets, widgetJSON(fmt.Sprintf("w%d", i), kind, validProps[kind]))
	}
	layout, clean, err := cleanLayout([]byte(layoutJSON(sectionJSON("s", widgets...))), true)
	if err != nil {
		t.Fatalf("a layout with every widget: %v", err)
	}
	if got := len(layout.widgets()); got != 11 {
		t.Errorf("%d widgets, want 11", got)
	}
	// What was stored can be saved and published again, and does not change.
	_, again, err := cleanLayout(clean, true)
	if err != nil || string(again) != string(clean) {
		t.Errorf("cleaning twice: %v\n%s\nwant\n%s", err, again, clean)
	}
	hero, ok := layout.widgets()[slices.Index(slices.Sorted(maps.Keys(newWidgetProps)), WidgetHeroBanner)].Props.(*HomepageHero)
	if !ok || hero.Subtitle != "Baris 1\nBaris 2" {
		t.Errorf("hero = %+v", hero)
	}
}

// TestContractNamesTheSameWidgets keeps api/openapi.yaml, which types the
// frontend, in step with what the server accepts.
func TestContractNamesTheSameWidgets(t *testing.T) {
	t.Parallel()
	contract, err := os.ReadFile("../../../../api/openapi.yaml")
	if err != nil {
		t.Fatalf("read the contract: %v", err)
	}
	for kind := range newWidgetProps {
		if !strings.Contains(string(contract), "            - "+kind+"\n") {
			t.Errorf("the contract has no widget %s", kind)
		}
	}
	_, list, _ := strings.Cut(string(contract), "    HomepageFeatureIcon:\n      type: string\n      enum:\n")
	list, _, _ = strings.Cut(list, "\n\n")
	if want := "        - " + strings.Join(featureIcons, "\n        - "); list != want {
		t.Errorf("icons of the contract:\n%s\nwant\n%s", list, want)
	}
}

func TestParseHomepageLayoutRefusesOtherStructures(t *testing.T) {
	t.Parallel()
	spacer := func(id string) string { return widgetJSON(id, WidgetSpacer, validProps[WidgetSpacer]) }
	many := func(count int, item func(i int) string) []string {
		items := make([]string, count)
		for i := range items {
			items[i] = item(i)
		}
		return items
	}
	section := func(layout, surface, columns string) string {
		return layoutJSON(fmt.Sprintf(`{"id":"s","layout":%q,"hidden":false,"surface":%q,"columns":%s}`, layout, surface, columns))
	}
	for name, tt := range map[string]struct{ raw, path, reason string }{
		"null":              {`null`, "schema_version", reasonChoice},
		"no JSON":           {`{`, "layout", reasonMalformed},
		"two values":        {layoutJSON() + "{}", "layout", reasonMalformed},
		"a list":            {`[]`, "layout", reasonMalformed},
		"other version":     {`{"schema_version":2,"sections":[]}`, "schema_version", reasonChoice},
		"unknown field":     {`{"schema_version":1,"sections":[],"css":"*{}"}`, "layout", reasonMalformed},
		"field of section":  {layoutJSON(`{"id":"s","layout":"1-col","surface":"default","columns":[{"widgets":[]}],"style":"color:red"}`), "layout", reasonMalformed},
		"field of widget":   {layoutJSON(sectionJSON("s", `{"id":"w","type":"spacer_divider","html":"<b>","props":{"height":"sm"}}`)), "layout", reasonMalformed},
		"unknown widget":    {layoutJSON(sectionJSON("s", widgetJSON("w", "raw_html", `{}`))), "sections[0].columns[0].widgets[0].type", reasonWidgetType},
		"unknown property":  {layoutJSON(sectionJSON("s", widgetJSON("w", WidgetSpacer, `{"height":"sm","class":"x"}`))), "sections[0].columns[0].widgets[0].props", reasonMalformed},
		"property type":     {layoutJSON(sectionJSON("s", widgetJSON("w", WidgetAnnouncements, `{"limit":"5"}`))), "sections[0].columns[0].widgets[0].props", reasonMalformed},
		"no properties":     {layoutJSON(sectionJSON("s", `{"id":"w","type":"spacer_divider"}`)), "sections[0].columns[0].widgets[0].props", reasonMalformed},
		"unknown layout":    {section("4-col", "default", `[{"widgets":[]}]`), "sections[0].layout", reasonChoice},
		"missing column":    {section("2-col-50-50", "default", `[{"widgets":[]}]`), "sections[0].columns", reasonRange},
		"extra column":      {section("1-col", "default", `[{"widgets":[]},{"widgets":[]}]`), "sections[0].columns", reasonRange},
		"surface is a hex":  {section("1-col", "#ff0000", `[{"widgets":[]}]`), "sections[0].surface", reasonChoice},
		"id with a space":   {layoutJSON(sectionJSON("a b")), "sections[0].id", reasonElementID},
		"same section id":   {layoutJSON(sectionJSON("s"), sectionJSON("s")), "sections[1].id", reasonElementID},
		"widget id taken":   {layoutJSON(sectionJSON("s", spacer("s"))), "sections[0].columns[0].widgets[0].id", reasonElementID},
		"too many sections": {layoutJSON(many(21, func(i int) string { return sectionJSON(fmt.Sprintf("s%d", i)) })...), "sections", reasonRange},
		"too many widgets":  {layoutJSON(sectionJSON("s", many(31, func(i int) string { return spacer(fmt.Sprintf("w%d", i)) })...)), "widgets", reasonRange},
	} {
		_, err := ParseHomepageLayout([]byte(tt.raw), false)
		if problems := problemsOf(t, err); len(problems) != 1 || problems[tt.path] != tt.reason {
			t.Errorf("%s: problems = %v, want %s: %s", name, problems, tt.path, tt.reason)
		}
	}
	largest := layoutJSON(append(many(19, func(i int) string { return sectionJSON(fmt.Sprintf("s%d", i)) }),
		sectionJSON("last", many(30, func(i int) string { return spacer(fmt.Sprintf("w%d", i)) })...))...)
	if _, err := ParseHomepageLayout([]byte(largest), true); err != nil {
		t.Errorf("20 sections with 30 widgets: %v", err)
	}
}

func TestParseHomepageLayoutChecksProperties(t *testing.T) {
	t.Parallel()
	long := func(n int) string { return strings.Repeat("é", n) }
	card := func(n int) []map[string]string {
		return slices.Repeat([]map[string]string{{"icon": "globe", "title": "A", "question": "A", "answer": "B"}}, n)
	}
	cards := func(n int) any {
		items := card(n)
		for i := range items {
			items[i] = map[string]string{"icon": "globe", "title": "A"}
		}
		return items
	}
	questions := func(n int) any {
		items := card(n)
		for i := range items {
			items[i] = map[string]string{"question": "A", "answer": "B"}
		}
		return items
	}
	for _, tt := range []struct {
		kind, field string
		value       any
		reason      string // empty: accepted
	}{
		{WidgetHeroBanner, "title", long(160), ""},
		{WidgetHeroBanner, "title", long(161), reasonTooLong},
		{WidgetHeroBanner, "title", "satu\ndua", reasonCharacters},
		{WidgetHeroBanner, "subtitle", "a\x00b", reasonCharacters},
		{WidgetHeroBanner, "alignment", "justify", reasonChoice},
		{WidgetHeroBanner, "primary_cta_href", "javascript:alert(1)", reasonHref},
		{WidgetHeroBanner, "media_url", "http://cdn.example.edu/a.jpg", reasonMedia},
		{WidgetFeaturedCourses, "limit", 12, ""},
		{WidgetFeaturedCourses, "limit", 13, reasonRange},
		{WidgetFeaturedCourses, "limit", 0, reasonRange},
		{WidgetAnnouncements, "limit", 11, reasonRange},
		{WidgetAcademicAgenda, "agenda_limit", -1, reasonRange},
		{WidgetRichText, "media_position", "center", reasonChoice},
		{WidgetRichText, "body_html", "<p>" + long(20001) + "</p>", reasonTooLong},
		{WidgetFeatureCards, "columns", 4, reasonRange},
		{WidgetFeatureCards, "items", cards(6), ""},
		{WidgetFeatureCards, "items", cards(7), reasonRange},
		{WidgetFeatureCards, "items", cards(0), reasonRange},
		{WidgetCTABanner, "button_href", "data:text/html,x", reasonHref},
		{WidgetCTABanner, "variant", "danger", reasonChoice},
		{WidgetFAQ, "items", questions(12), ""},
		{WidgetFAQ, "items", questions(13), reasonRange},
		{WidgetVideo, "embed_url", "https://evil.example/embed/dQw4w9WgXcQ", reasonVideo},
		{WidgetSpacer, "height", "100vh", reasonChoice},
	} {
		raw := layoutJSON(sectionJSON("s", widgetJSON("w", tt.kind, withProp(t, tt.kind, tt.field, tt.value))))
		_, err := ParseHomepageLayout([]byte(raw), false)
		problems := problemsOf(t, err)
		if got := problems["sections[0].columns[0].widgets[0].props."+tt.field]; got != tt.reason || (tt.reason == "" && err != nil) {
			t.Errorf("%s.%s = %.40v: problems %v, want %q", tt.kind, tt.field, tt.value, problems, tt.reason)
		}
	}

	raw := layoutJSON(sectionJSON("s", widgetJSON("w", WidgetFeatureCards,
		`{"columns":2,"items":[{"icon":"globe","title":"A"},{"icon":"<svg>","title":"B","href":"vbscript:x"}]}`)))
	_, err := ParseHomepageLayout([]byte(raw), false)
	want := map[string]string{
		"sections[0].columns[0].widgets[0].props.items[1].icon": reasonChoice,
		"sections[0].columns[0].widgets[0].props.items[1].href": reasonHref,
	}
	if problems := problemsOf(t, err); !maps.Equal(problems, want) {
		t.Errorf("problems of a card = %v, want %v", problems, want)
	}
}

func TestRichTextIsSanitized(t *testing.T) {
	t.Parallel()
	props := withProp(t, WidgetRichText, "body_html",
		`<h2 onclick="x()">Judul</h2><script>steal()</script><img src=x onerror=alert(1)><iframe src="https://evil.example"></iframe>`+
			`<p style="position:fixed">Isi <a href="javascript:alert(1)">satu</a> <a href="https://example.edu">dua</a></p>`)
	layout, clean, err := cleanLayout([]byte(layoutJSON(sectionJSON("s", widgetJSON("w", WidgetRichText, props)))), true)
	if err != nil {
		t.Fatalf("clean: %v", err)
	}
	text, ok := layout.widgets()[0].Props.(*HomepageRichText)
	if !ok {
		t.Fatalf("widget = %+v", layout.widgets()[0])
	}
	body := text.BodyHTML
	for _, unsafe := range []string{"script", "steal", "onclick", "onerror", "iframe", "style", "javascript", "<img"} {
		if strings.Contains(body, unsafe) || strings.Contains(string(clean), unsafe) {
			t.Errorf("%q is left in %s", unsafe, body)
		}
	}
	for _, kept := range []string{"<h2>Judul</h2>", `href="https://example.edu"`, "Isi"} {
		if !strings.Contains(body, kept) {
			t.Errorf("%q is missing in %s", kept, body)
		}
	}

	empty := withProp(t, WidgetRichText, "body_html", "<p> </p><script>x()</script>")
	raw := []byte(layoutJSON(sectionJSON("s", widgetJSON("w", WidgetRichText, empty))))
	if _, err = ParseHomepageLayout(raw, true); problemsOf(t, err)["sections[0].columns[0].widgets[0].props.body_html"] != reasonRequired {
		t.Errorf("a text that is only a script: %v", err)
	}
}

func TestPublishingNeedsACompleteLayout(t *testing.T) {
	t.Parallel()
	const at = "sections[0].columns[0].widgets[0].props."
	for _, tt := range []struct{ kind, props, field, reason string }{
		{WidgetHeroBanner, `{"alignment":"left"}`, "title", reasonRequired},
		{WidgetHeroBanner, `{"alignment":"left","title":"A","primary_cta_label":"Masuk"}`, "primary_cta_href", reasonRequired},
		{WidgetHeroBanner, `{"alignment":"left","title":"A","secondary_cta_href":"/courses"}`, "secondary_cta_label", reasonRequired},
		{WidgetAcademicAgenda, `{"agenda_limit":3}`, "show_upcoming_agenda", reasonNothingOn},
		{WidgetInstitutionStats, `{"title":"Angka"}`, "show_courses", reasonNothingOn},
		{WidgetRichText, `{"media_position":"left"}`, "body_html", reasonRequired},
		{WidgetRichText, `{"media_position":"none","media_url":"https://cdn.example.edu/a.jpg"}`, "body_html", reasonRequired},
		{WidgetFeatureCards, `{"columns":2,"items":[{"icon":"globe"}]}`, "items[0].title", reasonRequired},
		{WidgetCTABanner, `{"title":"Ayo","button_label":"Mulai","variant":"subtle"}`, "button_href", reasonRequired},
		{WidgetFAQ, `{"items":[{"question":"Apa?"}]}`, "items[0].answer", reasonRequired},
		{WidgetVideo, `{}`, "embed_url", reasonRequired},
	} {
		widget := widgetJSON("w", tt.kind, tt.props)
		raw := []byte(layoutJSON(sectionJSON("s", widget)))
		if _, err := ParseHomepageLayout(raw, false); err != nil {
			t.Errorf("%s as a draft: %v", tt.kind, err)
		}
		_, err := ParseHomepageLayout(raw, true)
		if problems := problemsOf(t, err); len(problems) != 1 || problems[at+tt.field] != tt.reason {
			t.Errorf("%s: problems = %v, want %s: %s", tt.kind, problems, tt.field, tt.reason)
		}
		// Nobody sees a hidden widget, so it may wait.
		hidden := strings.Replace(widget, `"hidden":false`, `"hidden":true`, 1)
		raw = []byte(layoutJSON(sectionJSON("s", hidden, widgetJSON("x", WidgetSpacer, validProps[WidgetSpacer]))))
		if _, err = ParseHomepageLayout(raw, true); err != nil {
			t.Errorf("%s, hidden: %v", tt.kind, err)
		}
	}
	for name, raw := range map[string]string{
		"no section": layoutJSON(),
		"no widget":  layoutJSON(sectionJSON("s")),
		"all hidden": layoutJSON(strings.Replace(sectionJSON("s", widgetJSON("w", WidgetSpacer, validProps[WidgetSpacer])), `"hidden":false`, `"hidden":true`, 1)),
	} {
		if _, err := ParseHomepageLayout([]byte(raw), false); err != nil {
			t.Errorf("%s as a draft: %v", name, err)
		}
		if _, err := ParseHomepageLayout([]byte(raw), true); problemsOf(t, err)["sections"] != reasonNoWidget {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestVisibleLeavesHiddenPartsOut(t *testing.T) {
	t.Parallel()
	spacer := widgetJSON("w1", WidgetSpacer, validProps[WidgetSpacer])
	secret := strings.Replace(widgetJSON("w2", WidgetCTABanner, validProps[WidgetCTABanner]), `"hidden":false`, `"hidden":true`, 1)
	hiddenSection := strings.Replace(sectionJSON("s2", widgetJSON("w3", WidgetFAQ, validProps[WidgetFAQ])), `"hidden":false`, `"hidden":true`, 1)
	onlyHidden := sectionJSON("s3", strings.Replace(secret, "w2", "w4", 1))
	layout, err := ParseHomepageLayout([]byte(layoutJSON(sectionJSON("s1", spacer, secret), hiddenSection, onlyHidden)), true)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	shown := layout.visible()
	if len(shown.Sections) != 1 || len(shown.widgets()) != 1 || shown.widgets()[0].ID != "w1" {
		t.Errorf("visible = %+v", shown)
	}
	if len(layout.widgets()) != 4 {
		t.Errorf("the layout itself changed: %+v", layout)
	}
}

func TestDefaultHomepageLayoutCanBePublished(t *testing.T) {
	t.Parallel()
	texts := map[Locale]string{}
	for _, locale := range []Locale{LocaleID, LocaleEN, "fr"} {
		raw, err := json.Marshal(DefaultHomepageLayout(locale))
		if err != nil {
			t.Fatalf("%s: %v", locale, err)
		}
		if _, clean, err := cleanLayout(raw, true); err != nil || string(clean) != string(raw) {
			t.Errorf("%s: %v\n%s\nwant\n%s", locale, err, clean, raw)
		}
		texts[locale] = string(raw)
	}
	if texts[LocaleID] == texts[LocaleEN] || texts["fr"] != texts[LocaleEN] {
		t.Error("the texts do not follow the language of the portal")
	}
}

func TestNormalizeHref(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"/":                                 "/",
		"/courses":                          "/courses",
		"/courses/":                         "/courses/",
		"/courses?q=a&category=1#top":       "/courses?q=a&category=1#top",
		"#section-news":                     "#section-news",
		"https://example.edu":               "https://example.edu",
		"HTTPS://example.edu/a?b=c#d":       "https://example.edu/a?b=c#d",
		"http://localhost:3000/x":           "http://localhost:3000/x",
		"//evil.example":                    "",
		"/\\evil.example":                   "",
		"/a\\..\\b":                         "",
		"/..//evil.example":                 "",
		"/%2e%2e//evil.example":             "",
		"/a//b":                             "",
		"/a\tb":                             "",
		"#":                                 "",
		"#a b":                              "",
		"courses":                           "",
		"?q=1":                              "",
		"javascript:alert(1)":               "",
		"JavaScript:alert(1)":               "",
		" javascript:alert(1)":              "",
		"java\nscript:alert(1)":             "",
		"\x01javascript:alert(1)":           "",
		"javascript://example.edu/%0aa()":   "",
		"data:text/html,<script>":           "",
		"vbscript:x":                        "",
		"file:///etc/passwd":                "",
		"ftp://example.edu":                 "",
		"mailto:a@example.edu":              "",
		"https://":                          "",
		"https:example.edu":                 "",
		"https://good.example@evil.example": "",
		"https://example.edu/" + strings.Repeat("a", 500): "",
	} {
		got, ok := normalizeHref(raw)
		if ok != (want != "") || (ok && got != want) {
			t.Errorf("normalizeHref(%q) = %q, %v, want %q", raw, got, ok, want)
		}
	}
}

func TestNormalizeMediaURL(t *testing.T) {
	t.Parallel()
	const name = "0b5e1c52-3a4d-4c1e-9f57-0a1b2c3d4e5f"
	for raw, want := range map[string]bool{
		HomepageMediaURLPrefix + name + ".png":      true,
		HomepageMediaURLPrefix + name + ".webp":     true,
		"https://cdn.example.edu/a.jpg":             true,
		HomepageMediaURLPrefix + name + ".svg":      false,
		HomepageMediaURLPrefix + "../../theme/logo": false,
		HomepageMediaURLPrefix + name + ".png?x=1":  false,
		"/api/v1/course-media/" + name + ".png":     false,
		"http://cdn.example.edu/a.jpg":              false,
		"//cdn.example.edu/a.jpg":                   false,
		"data:image/png;base64,AAAA":                false,
		"javascript:alert(1)":                       false,
		"https://user@cdn.example.edu/a.jpg":        false,
	} {
		if got, ok := normalizeMediaURL(raw); ok != want || (ok && got != raw) {
			t.Errorf("normalizeMediaURL(%q) = %q, %v, want %v", raw, got, ok, want)
		}
	}
}

func TestNormalizeVideoURL(t *testing.T) {
	t.Parallel()
	const (
		tube  = "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ"
		vimeo = "https://player.vimeo.com/video/76979871"
	)
	for raw, want := range map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ":           tube,
		"http://youtube.com/watch?list=PL1&v=dQw4w9WgXcQ&t=42s": tube,
		"https://m.youtube.com/watch?v=dQw4w9WgXcQ":             tube,
		"https://youtu.be/dQw4w9WgXcQ?si=abc":                   tube,
		"https://www.youtube.com/embed/dQw4w9WgXcQ?autoplay=1":  tube,
		"https://www.youtube.com/shorts/dQw4w9WgXcQ":            tube,
		"https://www.youtube.com/live/dQw4w9WgXcQ":              tube,
		tube:                                    tube,
		"https://vimeo.com/76979871":            vimeo,
		"https://www.vimeo.com/76979871/":       vimeo,
		vimeo:                                   vimeo,
		"https://vimeo.com/76979871/abcdef1234": vimeo + "?h=abcdef1234",
		vimeo + "?h=abcdef1234&autoplay=1":      vimeo + "?h=abcdef1234",

		"https://evil.example/embed/dQw4w9WgXcQ":                   "",
		"https://youtube.com.evil.example/watch?v=dQw4w9WgXcQ":     "",
		"https://evilyoutube.com/watch?v=dQw4w9WgXcQ":              "",
		"https://www.youtube.com@evil.example/watch?v=dQw4w9WgXcQ": "",
		"https://www.youtube.com:8443/watch?v=dQw4w9WgXcQ":         "",
		"https://www.youtube.com/watch":                            "",
		"https://www.youtube.com/watch?v=short":                    "",
		"https://www.youtube.com/redirect?q=https://evil.example":  "",
		"https://www.youtube.com/channel/dQw4w9WgXcQ":              "",
		`https://youtu.be/dQw4w9WgXc"`:                             "",
		"https://vimeo.com/about":                                  "",
		"https://vimeo.com/76979871/<script>":                      "",
		"https://player.vimeo.com/76979871":                        "",
		"javascript:alert(1)":                                      "",
		"data:text/html,<iframe>":                                  "",
		"http://127.0.0.1/embed/dQw4w9WgXcQ":                       "",
		"http://192.168.1.10/watch?v=dQw4w9WgXcQ":                  "",
		"http://[::1]/watch?v=dQw4w9WgXcQ":                         "",
		"http://localhost/watch?v=dQw4w9WgXcQ":                     "",
		"//www.youtube.com/watch?v=dQw4w9WgXcQ":                    "",
		"youtube.com/watch?v=dQw4w9WgXcQ":                          "",
	} {
		got, ok := normalizeVideoURL(raw)
		if ok != (want != "") || got != want {
			t.Errorf("normalizeVideoURL(%q) = %q, %v, want %q", raw, got, ok, want)
		}
	}
}
