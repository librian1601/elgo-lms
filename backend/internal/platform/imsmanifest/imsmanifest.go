// Package imsmanifest reads imsmanifest.xml, the table of contents of an IMS
// Content Package. SCORM packages are IMS Content Packages too, so both kinds
// of activity share it.
package imsmanifest

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

// FileName is the manifest at the root of every package.
const FileName = "imsmanifest.xml"

const (
	maxTitleLen = 300
	maxIDLen    = 200
	maxDepth    = 20
	maxItems    = 2000
)

// Item is a node of the table of contents. A node without Href is a heading.
type Item struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Href is relative to the root of the package and already escaped, with the
	// query and fragment of the manifest.
	Href  string `json:"href,omitempty"`
	Items []Item `json:"items,omitempty"`
}

// Manifest is the part of imsmanifest.xml that the player needs.
type Manifest struct {
	Title string
	Items []Item
	// Entry is the Href of the first page.
	Entry string
}

// Pages returns the items that open a page, in reading order.
func Pages(items []Item) []Item {
	var pages []Item
	for _, item := range items {
		if item.Href != "" {
			pages = append(pages, item)
		}
		pages = append(pages, Pages(item.Items)...)
	}
	return pages
}

type xmlManifest struct {
	XMLName       xml.Name         `xml:"manifest"`
	Base          string           `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
	Metadata      xmlMetadata      `xml:"metadata"`
	Organizations xmlOrganizations `xml:"organizations"`
	Resources     xmlResources     `xml:"resources"`
	Attrs         []xml.Attr       `xml:",any,attr"`
}

type xmlMetadata struct {
	SchemaVersion string `xml:"schemaversion"`
	// IMS Metadata 1.2 uses langstring, LOM uses string.
	LangStrings []string `xml:"lom>general>title>langstring"`
	Strings     []string `xml:"lom>general>title>string"`
}

type xmlOrganizations struct {
	Default string            `xml:"default,attr"`
	List    []xmlOrganization `xml:"organization"`
}

type xmlOrganization struct {
	Identifier string    `xml:"identifier,attr"`
	Title      string    `xml:"title"`
	Items      []xmlItem `xml:"item"`
}

type xmlItem struct {
	Identifier    string    `xml:"identifier,attr"`
	IdentifierRef string    `xml:"identifierref,attr"`
	IsVisible     string    `xml:"isvisible,attr"`
	Parameters    string    `xml:"parameters,attr"`
	Title         string    `xml:"title"`
	Items         []xmlItem `xml:"item"`
	xmlSCO
}

type xmlResources struct {
	Base string        `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
	List []xmlResource `xml:"resource"`
}

type xmlResource struct {
	Identifier string    `xml:"identifier,attr"`
	Base       string    `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
	Href       string    `xml:"href,attr"`
	Files      []xmlFile `xml:"file"`
	// Attrs holds the SCORM type, whose spelling depends on the version.
	Attrs []xml.Attr `xml:",any,attr"`
}

type xmlFile struct {
	Href string `xml:"href,attr"`
}

// Read parses the manifest of an archive and checks that everything it refers
// to is in the archive.
func Read(archive *pkgzip.Archive) (Manifest, error) {
	_, manifest, b, err := parse(archive)
	if err != nil {
		return Manifest{}, err
	}
	pages := Pages(manifest.Items)
	if len(pages) == 0 {
		// A package may leave its structure out: list its pages instead.
		manifest.Items = b.pagesOfResources()
		pages = manifest.Items
	}
	if len(pages) == 0 {
		return Manifest{}, pkgzip.Err(pkgzip.CodeNoEntry, "contains no page to open")
	}
	manifest.Entry = pages[0].Href
	return manifest, nil
}

// parse reads the manifest with the items of its default organization.
func parse(archive *pkgzip.Archive) (xmlManifest, Manifest, *builder, error) {
	file, found := archive.Lookup(FileName)
	if !found {
		return xmlManifest{}, Manifest{}, nil, pkgzip.Err(pkgzip.CodeManifestMissing, "needs "+FileName+" at its root")
	}
	raw, err := file.ReadFile(pkgzip.MaxXMLBytes)
	if err != nil {
		return xmlManifest{}, Manifest{}, nil, err
	}
	var document xmlManifest
	if err = pkgzip.DecodeXML(raw, &document); err != nil {
		return xmlManifest{}, Manifest{}, nil, err
	}

	b := &builder{
		archive: archive, resources: make(map[string]target), ids: make(map[string]struct{}), scos: make(map[string]SCO),
	}
	if err = b.addResources(document); err != nil {
		return xmlManifest{}, Manifest{}, nil, err
	}
	manifest := Manifest{Title: title(append(document.Metadata.LangStrings, document.Metadata.Strings...)...)}
	if organization, exists := document.Organizations.pick(); exists {
		if manifest.Items, err = b.items(organization.Items, 1); err != nil {
			return xmlManifest{}, Manifest{}, nil, err
		}
		if own := title(organization.Title); own != "" {
			manifest.Title = own
		}
	}
	return document, manifest, b, nil
}

// pick returns the default organization, or the first if none is named.
func (o xmlOrganizations) pick() (xmlOrganization, bool) {
	if len(o.List) == 0 {
		return xmlOrganization{}, false
	}
	for _, organization := range o.List {
		if o.Default != "" && organization.Identifier == o.Default {
			return organization, true
		}
	}
	return o.List[0], true
}

// target is the page a resource opens. The zero target opens nothing.
type target struct {
	file     pkgzip.File
	query    string
	fragment string
	sco      bool
}

func (t target) href(parameters string) (string, error) {
	if t.file.Path == "" {
		return "", nil
	}
	query, fragment := t.query, t.fragment
	if parameters = strings.TrimSpace(parameters); parameters != "" {
		if !strings.HasPrefix(parameters, "?") && !strings.HasPrefix(parameters, "#") {
			parameters = "?" + strings.TrimPrefix(parameters, "&")
		}
		// Only its query and fragment are used, so it cannot name another page.
		extra, err := url.Parse(parameters)
		if err != nil {
			return "", pkgzip.Err(pkgzip.CodeManifestInvalid, "the manifest has an item with invalid parameters")
		}
		if extra.RawQuery != "" {
			query = strings.TrimPrefix(query+"&"+extra.RawQuery, "&")
		}
		if extra.Fragment != "" {
			fragment = extra.Fragment
		}
	}
	return t.url(query, fragment), nil
}

func (t target) url(query, fragment string) string {
	location := url.URL{Path: t.file.Path, RawQuery: query, Fragment: fragment}
	// String protects a colon in the first segment with "./". The player
	// appends the result to a base path, where it needs no protection.
	return strings.TrimPrefix(location.String(), "./")
}

type builder struct {
	archive   *pkgzip.Archive
	resources map[string]target
	order     []string
	ids       map[string]struct{}
	// scos holds what the items that open an SCO say about it, by Item.ID.
	scos  map[string]SCO
	count int
}

func (b *builder) addResources(document xmlManifest) error {
	for _, resource := range document.Resources.List {
		base := []string{document.Base, document.Resources.Base, resource.Base}
		var page target
		if strings.TrimSpace(resource.Href) != "" {
			var err error
			if page, err = b.resolve(base, resource.Href); err != nil {
				return err
			}
			if page.file.ContentType == "" {
				return pkgzip.Err(pkgzip.CodeBrokenReference, "the manifest opens a file type that cannot be shown: "+page.file.Path)
			}
		}
		page.sco = resource.isSCO() && pkgzip.IsDocument(page.file.ContentType)
		for _, file := range resource.Files {
			if _, err := b.resolve(base, file.Href); err != nil {
				return err
			}
		}
		if _, exists := b.resources[resource.Identifier]; !exists {
			b.order = append(b.order, resource.Identifier)
		}
		b.resources[resource.Identifier] = page
	}
	return nil
}

// resolve finds the file that href names. Anything but a relative path to a
// file of the archive is refused: other schemes would run or load content from
// outside the package.
func (b *builder) resolve(base []string, href string) (target, error) {
	href = strings.TrimSpace(href)
	reference, err := relative(href)
	if err != nil {
		return target{}, err
	}
	location := ""
	for _, raw := range base {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		part, baseErr := relative(raw)
		if baseErr != nil {
			return target{}, baseErr
		}
		location = path.Join(location, part.Path)
	}
	// Joined only after the check for "..", which Join would resolve.
	name, err := pkgzip.CleanPath(path.Join(location, reference.Path))
	if err != nil {
		return target{}, err
	}
	file, found := b.archive.Lookup(name)
	if !found {
		return target{}, pkgzip.Err(pkgzip.CodeBrokenReference, "the manifest refers to a missing file: "+shorten(name))
	}
	return target{file: file, query: reference.RawQuery, fragment: reference.Fragment}, nil
}

func relative(raw string) (*url.URL, error) {
	reference, err := url.Parse(raw)
	if err != nil || reference.Scheme != "" || reference.Opaque != "" || reference.Host != "" || reference.User != nil || reference.Path == "" {
		return nil, pkgzip.Err(pkgzip.CodeBrokenReference, "the manifest refers to something outside the package: "+shorten(raw))
	}
	if _, err = pkgzip.CleanPath(strings.TrimSuffix(reference.Path, "/")); err != nil {
		return nil, err
	}
	return reference, nil
}

func (b *builder) items(source []xmlItem, depth int) ([]Item, error) {
	if depth > maxDepth {
		return nil, pkgzip.Err(pkgzip.CodeManifestInvalid, "the table of contents is nested too deeply")
	}
	items := make([]Item, 0, len(source))
	for _, raw := range source {
		if b.count++; b.count > maxItems {
			return nil, pkgzip.Err(pkgzip.CodeManifestInvalid, fmt.Sprintf("the table of contents has more than %d items", maxItems))
		}
		children, err := b.items(raw.Items, depth+1)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(strings.TrimSpace(raw.IsVisible), "false") {
			// Hiding an item does not hide what is below it.
			items = append(items, children...)
			continue
		}
		item := Item{Title: title(raw.Title), Items: children}
		sco := false
		if raw.IdentifierRef != "" {
			page, found := b.resources[raw.IdentifierRef]
			if !found {
				return nil, pkgzip.Err(pkgzip.CodeBrokenReference, "the manifest refers to a missing resource: "+shorten(raw.IdentifierRef))
			}
			if item.Href, err = page.href(raw.Parameters); err != nil {
				return nil, err
			}
			if item.Title == "" && item.Href != "" {
				item.Title = title(path.Base(page.file.Path))
			}
			sco = page.sco
		}
		if item.Href == "" && len(children) == 0 {
			continue // a heading of nothing
		}
		item.ID = b.uniqueID(raw.Identifier)
		if item.Title == "" {
			item.Title = item.ID
		}
		if sco {
			b.scos[item.ID] = raw.describe()
		}
		items = append(items, item)
	}
	return items, nil
}

func (b *builder) pagesOfResources() []Item {
	var items []Item
	for _, identifier := range b.order {
		page := b.resources[identifier]
		if !pkgzip.IsDocument(page.file.ContentType) || len(items) == maxItems {
			continue
		}
		items = append(items, Item{
			ID: b.uniqueID(identifier), Title: title(path.Base(page.file.Path)), Href: page.url(page.query, page.fragment),
		})
	}
	return items
}

// uniqueID returns identifier, changed if it is unusable or already taken:
// reading progress is stored by it.
func (b *builder) uniqueID(identifier string) string {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" || len(identifier) > maxIDLen || strings.ContainsFunc(identifier, unicode.IsControl) {
		identifier = "item"
	}
	id := identifier
	for n := 2; ; n++ {
		if _, taken := b.ids[id]; !taken {
			b.ids[id] = struct{}{}
			return id
		}
		id = identifier + "-" + strconv.Itoa(n)
	}
}

// title returns the first candidate with text, on one line.
func title(candidates ...string) string {
	for _, candidate := range candidates {
		if text := strings.Join(strings.Fields(candidate), " "); text != "" {
			return truncate(text, maxTitleLen)
		}
	}
	return ""
}

func shorten(s string) string { return truncate(s, 120) }

// truncate cuts s after at most limit characters.
func truncate(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit-1]) + "…"
}
