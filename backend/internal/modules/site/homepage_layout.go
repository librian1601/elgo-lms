package site

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// The home page layout (M7-11) is typed all the way down: sections hold columns,
// columns hold widgets, and each widget type has its own properties. Nothing in
// it is markup, script or style except HomepageRichText.BodyHTML, which is
// sanitized. api/openapi.yaml documents the same structure for the frontend.

// LayoutSchemaVersion is the only version of the structure there is so far.
const LayoutSchemaVersion = 1

// Limits of a layout.
const (
	MaxHomepageSections = 20
	MaxHomepageWidgets  = 30

	maxHomepageCards     = 6
	maxHomepageQuestions = 12

	maxLabelLen    = 60
	maxEyebrowLen  = 80
	maxCardLen     = 120
	maxHeadingLen  = 160
	maxShortLen    = 200
	maxCaptionLen  = 300
	maxLeadLen     = 400
	maxAnswerLen   = 2000
	maxRichTextLen = 20000
)

// Widget types. The first five show live data of the portal, the others what
// the administrator wrote.
const (
	WidgetHeroBanner       = "hero_banner"
	WidgetFeaturedCourses  = "featured_courses"
	WidgetAnnouncements    = "portal_announcements"
	WidgetAcademicAgenda   = "academic_agenda_term"
	WidgetInstitutionStats = "institution_stats"

	WidgetRichText     = "rich_text_media"
	WidgetFeatureCards = "feature_cards"
	WidgetCTABanner    = "cta_banner"
	WidgetFAQ          = "faq_accordion"
	WidgetVideo        = "safe_video_embed"
	WidgetSpacer       = "spacer_divider"
)

// layoutColumns is how many columns each section layout has.
var layoutColumns = map[string]int{"1-col": 1, "2-col-50-50": 2, "2-col-66-33": 2, "3-col": 3}

var (
	sectionSurfaces = []string{"default", "subtle", "accent"}
	heroAlignments  = []string{"left", "center", "split"}
	mediaPositions  = []string{"left", "right", "top", "none"}
	ctaVariants     = []string{"primary", "subtle"}
	spacerHeights   = []string{"sm", "md", "lg"}
	// featureIcons name icons the frontend draws itself.
	featureIcons = []string{
		"award", "book-open", "calendar", "chart", "clipboard-list", "globe", "graduation-cap",
		"library", "message", "monitor", "shield", "timer", "users",
	}
	// elementID is safe as an HTML id, a CSS selector and a part of a path.
	elementID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
)

// Reasons a layout is refused. The frontend translates them by their text
// (features/courses/utils/format.ts).
const (
	reasonRequired   = "is required"
	reasonTooLong    = "is too long"
	reasonCharacters = "contains invalid characters"
	reasonChoice     = "is not one of the allowed values"
	reasonRange      = "is out of range"
	reasonMalformed  = "has an unknown field or a value of the wrong type"
	reasonElementID  = "must be a unique id of letters, digits, dashes and underscores"
	reasonWidgetType = "is not a known widget type"
	reasonHref       = "must be a path of the portal, an #anchor or an http(s) address"
	reasonMedia      = "must be an uploaded image or an https address"
	reasonVideo      = "must be the address of a YouTube or Vimeo video"
	reasonNothingOn  = "must show at least one part"
	reasonNoWidget   = "must show at least one widget"
)

// HomepageLayout is the whole home page.
type HomepageLayout struct {
	SchemaVersion int               `json:"schema_version"`
	Sections      []HomepageSection `json:"sections"`
}

// HomepageSection is a band across the page.
type HomepageSection struct {
	ID      string           `json:"id"`
	Layout  string           `json:"layout"`
	Hidden  bool             `json:"hidden"`
	Surface string           `json:"surface"`
	Columns []HomepageColumn `json:"columns"`
}

// HomepageColumn holds widgets from top to bottom.
type HomepageColumn struct {
	Widgets []HomepageWidget `json:"widgets"`
}

// HomepageWidget is one widget. Type decides the type of Props.
type HomepageWidget struct {
	ID     string      `json:"id"`
	Type   string      `json:"type"`
	Hidden bool        `json:"hidden"`
	Props  WidgetProps `json:"props"`
}

// WidgetProps are the properties of one widget type.
type WidgetProps interface {
	// check normalizes the properties and reports what is wrong with them.
	check(c *layoutChecker)
}

// newWidgetProps has an entry for each known widget type.
var newWidgetProps = map[string]func() WidgetProps{
	WidgetHeroBanner:       func() WidgetProps { return new(HomepageHero) },
	WidgetFeaturedCourses:  func() WidgetProps { return new(HomepageCourses) },
	WidgetAnnouncements:    func() WidgetProps { return new(HomepageAnnouncements) },
	WidgetAcademicAgenda:   func() WidgetProps { return new(HomepageAgenda) },
	WidgetInstitutionStats: func() WidgetProps { return new(HomepageStatistics) },
	WidgetRichText:         func() WidgetProps { return new(HomepageRichText) },
	WidgetFeatureCards:     func() WidgetProps { return new(HomepageFeatures) },
	WidgetCTABanner:        func() WidgetProps { return new(HomepageCTA) },
	WidgetFAQ:              func() WidgetProps { return new(HomepageFAQ) },
	WidgetVideo:            func() WidgetProps { return new(HomepageVideo) },
	WidgetSpacer:           func() WidgetProps { return new(HomepageSpacer) },
}

// ---- Widgets with live data ----

// HomepageHero opens the page.
type HomepageHero struct {
	Eyebrow           string `json:"eyebrow"`
	Title             string `json:"title"`
	Subtitle          string `json:"subtitle"`
	PrimaryCTALabel   string `json:"primary_cta_label"`
	PrimaryCTAHref    string `json:"primary_cta_href"`
	SecondaryCTALabel string `json:"secondary_cta_label"`
	SecondaryCTAHref  string `json:"secondary_cta_href"`
	Alignment         string `json:"alignment"`
	ShowSearch        bool   `json:"show_search"`
	MediaURL          string `json:"media_url"`
}

func (p *HomepageHero) check(c *layoutChecker) {
	c.line("eyebrow", &p.Eyebrow, maxEyebrowLen)
	c.line("title", &p.Title, maxHeadingLen)
	c.text("subtitle", &p.Subtitle, maxLeadLen)
	c.link("primary_cta_label", &p.PrimaryCTALabel, "primary_cta_href", &p.PrimaryCTAHref)
	c.link("secondary_cta_label", &p.SecondaryCTALabel, "secondary_cta_href", &p.SecondaryCTAHref)
	c.choice("alignment", p.Alignment, heroAlignments)
	c.media("media_url", &p.MediaURL)
	c.required("title", p.Title)
}

// HomepageCourses lists the newest public courses.
type HomepageCourses struct {
	Title              string `json:"title"`
	Subtitle           string `json:"subtitle"`
	Limit              int    `json:"limit"`
	ShowCategoryFilter bool   `json:"show_category_filter"`
	EmptyText          string `json:"empty_text"`
}

func (p *HomepageCourses) check(c *layoutChecker) {
	c.line("title", &p.Title, maxHeadingLen)
	c.text("subtitle", &p.Subtitle, maxLeadLen)
	c.between("limit", p.Limit, 1, 12)
	c.line("empty_text", &p.EmptyText, maxShortLen)
}

// HomepageAnnouncements lists portal announcements.
type HomepageAnnouncements struct {
	Title       string `json:"title"`
	Limit       int    `json:"limit"`
	ShowExcerpt bool   `json:"show_excerpt"`
}

func (p *HomepageAnnouncements) check(c *layoutChecker) {
	c.line("title", &p.Title, maxHeadingLen)
	c.between("limit", p.Limit, 1, 10)
}

// HomepageAgenda shows the academic term and the upcoming portal agenda.
type HomepageAgenda struct {
	Title              string `json:"title"`
	ShowTermBanner     bool   `json:"show_term_banner"`
	ShowUpcomingAgenda bool   `json:"show_upcoming_agenda"`
	AgendaLimit        int    `json:"agenda_limit"`
}

func (p *HomepageAgenda) check(c *layoutChecker) {
	c.line("title", &p.Title, maxHeadingLen)
	c.between("agenda_limit", p.AgendaLimit, 1, 10)
	if c.complete && !p.ShowTermBanner && !p.ShowUpcomingAgenda {
		c.fail("show_upcoming_agenda", reasonNothingOn)
	}
}

// HomepageStatistics shows counts of the portal.
type HomepageStatistics struct {
	Title           string `json:"title"`
	ShowCourses     bool   `json:"show_courses"`
	ShowStudents    bool   `json:"show_students"`
	ShowInstructors bool   `json:"show_instructors"`
	ShowCategories  bool   `json:"show_categories"`
}

func (p *HomepageStatistics) check(c *layoutChecker) {
	c.line("title", &p.Title, maxHeadingLen)
	if c.complete && !p.ShowCourses && !p.ShowStudents && !p.ShowInstructors && !p.ShowCategories {
		c.fail("show_courses", reasonNothingOn)
	}
}

// ---- Widgets with the administrator's own content ----

// HomepageRichText is formatted text with an optional image.
type HomepageRichText struct {
	Title         string `json:"title"`
	BodyHTML      string `json:"body_html"`
	MediaURL      string `json:"media_url"`
	MediaAlt      string `json:"media_alt"`
	MediaPosition string `json:"media_position"`
}

func (p *HomepageRichText) check(c *layoutChecker) {
	c.line("title", &p.Title, maxHeadingLen)
	c.richText("body_html", &p.BodyHTML)
	c.media("media_url", &p.MediaURL)
	c.line("media_alt", &p.MediaAlt, maxShortLen)
	c.choice("media_position", p.MediaPosition, mediaPositions)
	if p.MediaURL == "" || p.MediaPosition == "none" {
		c.required("body_html", p.BodyHTML)
	}
}

// HomepageFeature is one of the feature cards.
type HomepageFeature struct {
	Icon        string `json:"icon"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Href        string `json:"href"`
}

// HomepageFeatures is a grid of cards.
type HomepageFeatures struct {
	Title    string            `json:"title"`
	Subtitle string            `json:"subtitle"`
	Columns  int               `json:"columns"`
	Items    []HomepageFeature `json:"items"`
}

func (p *HomepageFeatures) check(c *layoutChecker) {
	c.line("title", &p.Title, maxHeadingLen)
	c.text("subtitle", &p.Subtitle, maxLeadLen)
	c.between("columns", p.Columns, 2, 3)
	c.between("items", len(p.Items), 1, maxHomepageCards)
	for i := range p.Items {
		item := &p.Items[i]
		c.within(fmt.Sprintf("items[%d]", i), func() {
			c.choice("icon", item.Icon, featureIcons)
			c.line("title", &item.Title, maxCardLen)
			c.text("description", &item.Description, maxLeadLen)
			c.href("href", &item.Href)
			c.required("title", item.Title)
		})
	}
}

// HomepageCTA is an invitation with one button.
type HomepageCTA struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	ButtonLabel string `json:"button_label"`
	ButtonHref  string `json:"button_href"`
	Variant     string `json:"variant"`
}

func (p *HomepageCTA) check(c *layoutChecker) {
	c.line("title", &p.Title, maxHeadingLen)
	c.text("description", &p.Description, maxLeadLen)
	c.line("button_label", &p.ButtonLabel, maxLabelLen)
	c.href("button_href", &p.ButtonHref)
	c.choice("variant", p.Variant, ctaVariants)
	c.required("title", p.Title)
	c.required("button_label", p.ButtonLabel)
	c.required("button_href", p.ButtonHref)
}

// HomepageQuestion is one entry of the FAQ.
type HomepageQuestion struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// HomepageFAQ is a list of questions whose answers unfold.
type HomepageFAQ struct {
	Title string             `json:"title"`
	Items []HomepageQuestion `json:"items"`
}

func (p *HomepageFAQ) check(c *layoutChecker) {
	c.line("title", &p.Title, maxHeadingLen)
	c.between("items", len(p.Items), 1, maxHomepageQuestions)
	for i := range p.Items {
		item := &p.Items[i]
		c.within(fmt.Sprintf("items[%d]", i), func() {
			c.line("question", &item.Question, maxShortLen)
			c.text("answer", &item.Answer, maxAnswerLen)
			c.required("question", item.Question)
			c.required("answer", item.Answer)
		})
	}
}

// HomepageVideo embeds a video of an allowed host. EmbedURL is always the
// address of its player, built by normalizeVideoURL.
type HomepageVideo struct {
	Title    string `json:"title"`
	Caption  string `json:"caption"`
	EmbedURL string `json:"embed_url"`
}

func (p *HomepageVideo) check(c *layoutChecker) {
	c.line("title", &p.Title, maxHeadingLen)
	c.text("caption", &p.Caption, maxCaptionLen)
	c.address("embed_url", &p.EmbedURL, normalizeVideoURL, reasonVideo)
	c.required("embed_url", p.EmbedURL)
}

// HomepageSpacer keeps widgets apart.
type HomepageSpacer struct {
	Height      string `json:"height"`
	ShowDivider bool   `json:"show_divider"`
}

func (p *HomepageSpacer) check(c *layoutChecker) {
	c.choice("height", p.Height, spacerHeights)
}

// ---- Reading a layout ----

// rawLayout is a layout whose widgets are not typed yet.
type rawLayout struct {
	SchemaVersion int `json:"schema_version"`
	Sections      []struct {
		ID      string `json:"id"`
		Layout  string `json:"layout"`
		Hidden  bool   `json:"hidden"`
		Surface string `json:"surface"`
		Columns []struct {
			Widgets []struct {
				ID     string          `json:"id"`
				Type   string          `json:"type"`
				Hidden bool            `json:"hidden"`
				Props  json.RawMessage `json:"props"`
			} `json:"widgets"`
		} `json:"columns"`
	} `json:"sections"`
}

// decodeStrict refuses fields that target does not have, and anything after the
// value.
func decodeStrict(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

// decodeLayout types raw without checking its values. Fields a section or a
// widget must not have, and unknown widget types, are errors.
func decodeLayout(raw []byte) (HomepageLayout, error) {
	var source rawLayout
	if err := decodeStrict(raw, &source); err != nil {
		return HomepageLayout{}, apperr.Invalid("layout", reasonMalformed)
	}
	if source.SchemaVersion != LayoutSchemaVersion {
		return HomepageLayout{}, apperr.Invalid("schema_version", reasonChoice)
	}
	if len(source.Sections) > MaxHomepageSections {
		return HomepageLayout{}, apperr.Invalid("sections", reasonRange)
	}

	layout := HomepageLayout{SchemaVersion: source.SchemaVersion, Sections: make([]HomepageSection, len(source.Sections))}
	problems, count := map[string]string{}, 0
	for s, section := range source.Sections {
		columns := make([]HomepageColumn, len(section.Columns))
		for col, column := range section.Columns {
			count += len(column.Widgets)
			if count > MaxHomepageWidgets {
				return HomepageLayout{}, apperr.Invalid("widgets", reasonRange)
			}
			columns[col].Widgets = make([]HomepageWidget, len(column.Widgets))
			for w, widget := range column.Widgets {
				path := widgetPath(s, col, w)
				construct, known := newWidgetProps[widget.Type]
				if !known {
					problems[path+".type"] = reasonWidgetType
					continue
				}
				props := construct()
				if err := decodeStrict(widget.Props, props); err != nil {
					problems[path+".props"] = reasonMalformed
					continue
				}
				columns[col].Widgets[w] = HomepageWidget{ID: widget.ID, Type: widget.Type, Hidden: widget.Hidden, Props: props}
			}
		}
		layout.Sections[s] = HomepageSection{
			ID: section.ID, Layout: section.Layout, Hidden: section.Hidden, Surface: section.Surface, Columns: columns,
		}
	}
	if len(problems) > 0 {
		return HomepageLayout{}, &apperr.ValidationError{Fields: problems}
	}
	return layout, nil
}

func widgetPath(section, column, widget int) string {
	return fmt.Sprintf("sections[%d].columns[%d].widgets[%d]", section, column, widget)
}

// ParseHomepageLayout reads a layout a client sent, normalizes and sanitizes
// it, and refuses it with every problem named by its path. A complete layout
// can be published: what it shows has all its texts, and there is something to
// show. Hidden parts may stay unfinished.
func ParseHomepageLayout(raw []byte, complete bool) (HomepageLayout, error) {
	layout, err := decodeLayout(raw)
	if err != nil {
		return HomepageLayout{}, err
	}
	c := &layoutChecker{problems: map[string]string{}, ids: map[string]bool{}}
	for s := range layout.Sections {
		section := &layout.Sections[s]
		c.within(fmt.Sprintf("sections[%d]", s), func() {
			c.uniqueID(section.ID)
			c.choice("surface", section.Surface, sectionSurfaces)
			columns, known := layoutColumns[section.Layout]
			switch {
			case !known:
				c.fail("layout", reasonChoice)
			case len(section.Columns) != columns:
				c.fail("columns", reasonRange)
			}
		})
		for col := range section.Columns {
			for w := range section.Columns[col].Widgets {
				widget := &section.Columns[col].Widgets[w]
				c.complete = complete && !section.Hidden && !widget.Hidden
				c.within(widgetPath(s, col, w), func() {
					c.uniqueID(widget.ID)
					c.within("props", func() { widget.Props.check(c) })
				})
			}
		}
	}
	if complete && len(c.problems) == 0 && len(layout.visible().Sections) == 0 {
		c.fail("sections", reasonNoWidget)
	}
	if len(c.problems) > 0 {
		return HomepageLayout{}, &apperr.ValidationError{Fields: c.problems}
	}
	return layout, nil
}

// visible is the layout as visitors may see it: without hidden sections and
// widgets, whose content is not public, and without sections left empty.
func (l HomepageLayout) visible() HomepageLayout {
	shown := HomepageLayout{SchemaVersion: l.SchemaVersion, Sections: []HomepageSection{}}
	for _, section := range l.Sections {
		if section.Hidden {
			continue
		}
		columns, widgets := make([]HomepageColumn, len(section.Columns)), 0
		for i, column := range section.Columns {
			columns[i].Widgets = make([]HomepageWidget, 0, len(column.Widgets))
			for _, widget := range column.Widgets {
				if !widget.Hidden {
					columns[i].Widgets = append(columns[i].Widgets, widget)
				}
			}
			widgets += len(columns[i].Widgets)
		}
		if widgets > 0 {
			section.Columns = columns
			shown.Sections = append(shown.Sections, section)
		}
	}
	return shown
}

// widgets returns all widgets in reading order.
func (l HomepageLayout) widgets() []HomepageWidget {
	var all []HomepageWidget
	for _, section := range l.Sections {
		for _, column := range section.Columns {
			all = append(all, column.Widgets...)
		}
	}
	return all
}

// ---- Checks ----

// layoutChecker collects what is wrong with a layout by the path of the field.
type layoutChecker struct {
	path     string
	problems map[string]string
	ids      map[string]bool
	// complete makes the texts a widget cannot do without mandatory.
	complete bool
}

func (c *layoutChecker) within(name string, check func()) {
	outer := c.path
	c.path = c.join(name)
	check()
	c.path = outer
}

func (c *layoutChecker) join(name string) string {
	if c.path == "" {
		return name
	}
	return c.path + "." + name
}

// fail keeps the first problem of a field.
func (c *layoutChecker) fail(field, reason string) {
	path := c.join(field)
	if _, reported := c.problems[path]; !reported {
		c.problems[path] = reason
	}
}

func (c *layoutChecker) uniqueID(id string) {
	if !elementID.MatchString(id) || c.ids[id] {
		c.fail("id", reasonElementID)
	}
	c.ids[id] = true
}

func (c *layoutChecker) required(field, value string) {
	if c.complete && value == "" {
		c.fail(field, reasonRequired)
	}
}

func (c *layoutChecker) choice(field, value string, allowed []string) {
	if !slices.Contains(allowed, value) {
		c.fail(field, reasonChoice)
	}
}

func (c *layoutChecker) between(field string, value, low, high int) {
	if value < low || value > high {
		c.fail(field, reasonRange)
	}
}

// line checks a text of one line, text one that may have several.
func (c *layoutChecker) line(field string, value *string, limit int) {
	c.plain(field, value, limit, false)
}

func (c *layoutChecker) text(field string, value *string, limit int) {
	c.plain(field, value, limit, true)
}

func (c *layoutChecker) plain(field string, value *string, limit int, multiline bool) {
	clean := strings.TrimSpace(strings.ReplaceAll(*value, "\r\n", "\n"))
	for _, r := range clean {
		if unicode.IsControl(r) && (!multiline || (r != '\n' && r != '\t')) {
			c.fail(field, reasonCharacters)
			return
		}
	}
	if utf8.RuneCountInString(clean) > limit {
		c.fail(field, reasonTooLong)
		return
	}
	*value = clean
}

// richText measures the sanitized text, which may be longer than what was sent,
// so that saving a stored layout again never fails.
func (c *layoutChecker) richText(field string, value *string) {
	if strings.ContainsRune(*value, 0) {
		c.fail(field, reasonCharacters)
		return
	}
	clean := sanitize.HTML(*value)
	if sanitize.IsBlank(clean) {
		clean = ""
	}
	if utf8.RuneCountInString(clean) > maxRichTextLen {
		c.fail(field, reasonTooLong)
		return
	}
	*value = clean
}

// link checks a label and its address, of which neither is any use alone.
func (c *layoutChecker) link(labelField string, label *string, hrefField string, href *string) {
	c.line(labelField, label, maxLabelLen)
	c.href(hrefField, href)
	if *label != "" {
		c.required(hrefField, *href)
	}
	if *href != "" {
		c.required(labelField, *label)
	}
}

func (c *layoutChecker) href(field string, value *string) {
	c.address(field, value, normalizeHref, reasonHref)
}

func (c *layoutChecker) media(field string, value *string) {
	c.address(field, value, normalizeMediaURL, reasonMedia)
}

// address replaces a URL with its normal form. Empty means there is none.
func (c *layoutChecker) address(field string, value *string, normalize func(string) (string, bool), reason string) {
	raw := strings.TrimSpace(*value)
	if raw != "" {
		normal, ok := normalize(raw)
		if !ok {
			c.fail(field, reason)
			return
		}
		raw = normal
	}
	*value = raw
}
