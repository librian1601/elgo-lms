package imsmanifest

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

// SCORM versions told apart by ReadSCORM. SCORM2004 stands for all editions.
const (
	SCORM12   = "1.2"
	SCORM2004 = "2004"
)

// maxLaunchData is how much text a manifest may hand to an SCO, in bytes.
const maxLaunchData = 64 << 10

// SCO holds what the manifest tells the runtime about a sharable content
// object. Values that make no sense are left out rather than refused.
type SCO struct {
	LaunchData string `json:"launch_data,omitempty"`
	// MasteryScore is the raw score, of 100, that passes in SCORM 1.2.
	MasteryScore *float64 `json:"mastery_score,omitempty"`
	// PassingScore is the scaled score, from -1 to 1, that passes in SCORM 2004.
	PassingScore *float64 `json:"passing_score,omitempty"`
	// CompletionThreshold is the progress, from 0 to 1, that completes the SCO
	// in SCORM 2004.
	CompletionThreshold *float64 `json:"completion_threshold,omitempty"`
	MaxTimeAllowed      string   `json:"max_time_allowed,omitempty"`
	TimeLimitAction     string   `json:"time_limit_action,omitempty"`
}

// SCORMItem is a node of the organization of a SCORM package. Without SCO it is
// an asset, which is shown but not tracked, or without Href a heading.
type SCORMItem struct {
	ID    string      `json:"id"`
	Title string      `json:"title"`
	Href  string      `json:"href,omitempty"`
	SCO   *SCO        `json:"sco,omitempty"`
	Items []SCORMItem `json:"items,omitempty"`
}

// SCORMManifest is the part of a SCORM manifest that the player needs.
type SCORMManifest struct {
	Version string
	Title   string
	Items   []SCORMItem
}

// Launchable returns the items that open a page, in the order of the package.
func Launchable(items []SCORMItem) []SCORMItem {
	var found []SCORMItem
	for _, item := range items {
		if item.Href != "" {
			found = append(found, item)
		}
		found = append(found, Launchable(item.Items)...)
	}
	return found
}

// SCOs returns the items that are tracked, in the order of the package.
func SCOs(items []SCORMItem) []SCORMItem {
	var found []SCORMItem
	for _, item := range Launchable(items) {
		if item.SCO != nil {
			found = append(found, item)
		}
	}
	return found
}

// xmlSCO holds the SCORM elements of an item. SCORM 1.2 and 2004 spell some of
// them differently.
type xmlSCO struct {
	MasteryScore        string         `xml:"masteryscore"`
	LaunchData12        string         `xml:"datafromlms"`
	LaunchData2004      string         `xml:"dataFromLMS"`
	MaxTimeAllowed      string         `xml:"maxtimeallowed"`
	TimeLimitAction12   string         `xml:"timelimitaction"`
	TimeLimitAction2004 string         `xml:"timeLimitAction"`
	CompletionThreshold xmlThreshold   `xml:"completionThreshold"`
	Primary             []xmlObjective `xml:"sequencing>objectives>primaryObjective"`
	TimeLimit           xmlTimeLimit   `xml:"sequencing>limitConditions"`
}

type xmlThreshold struct {
	// Value is the threshold in the 3rd Edition, the attributes in the 4th.
	Value       string `xml:",chardata"`
	ByMeasure   string `xml:"completedByMeasure,attr"`
	MinProgress string `xml:"minProgressMeasure,attr"`
}

type xmlObjective struct {
	SatisfiedByMeasure string  `xml:"satisfiedByMeasure,attr"`
	MinMeasure         *string `xml:"minNormalizedMeasure"`
}

type xmlTimeLimit struct {
	Duration string `xml:"attemptAbsoluteDurationLimit,attr"`
}

func (x xmlSCO) describe() SCO {
	sco := SCO{
		LaunchData:      firstText(x.LaunchData2004, x.LaunchData12),
		MasteryScore:    number(x.MasteryScore, 0, 100),
		MaxTimeAllowed:  firstText(x.TimeLimit.Duration, x.MaxTimeAllowed),
		TimeLimitAction: strings.ToLower(firstText(x.TimeLimitAction2004, x.TimeLimitAction12)),
	}
	if len(sco.LaunchData) > maxLaunchData {
		sco.LaunchData = strings.ToValidUTF8(sco.LaunchData[:maxLaunchData], "")
	}
	if len(sco.MaxTimeAllowed) > 100 {
		sco.MaxTimeAllowed = ""
	}
	switch sco.TimeLimitAction {
	case "exit,message", "exit,no message", "continue,message", "continue,no message":
	default:
		sco.TimeLimitAction = ""
	}
	if threshold := x.CompletionThreshold; isTrue(threshold.ByMeasure) {
		one := 1.0
		if sco.CompletionThreshold = number(threshold.MinProgress, 0, 1); sco.CompletionThreshold == nil {
			sco.CompletionThreshold = &one
		}
	} else if threshold.ByMeasure == "" {
		sco.CompletionThreshold = number(threshold.Value, 0, 1)
	}
	if len(x.Primary) > 0 && isTrue(x.Primary[0].SatisfiedByMeasure) {
		one := 1.0
		sco.PassingScore = &one
		if x.Primary[0].MinMeasure != nil {
			sco.PassingScore = number(*x.Primary[0].MinMeasure, -1, 1)
		}
	}
	return sco
}

func isTrue(raw string) bool {
	raw = strings.TrimSpace(raw)
	return raw == "1" || strings.EqualFold(raw, "true")
}

func firstText(candidates ...string) string {
	for _, candidate := range candidates {
		if candidate = strings.TrimSpace(candidate); candidate != "" && utf8.ValidString(candidate) {
			return candidate
		}
	}
	return ""
}

// number is nil unless raw is a number from lowest to highest.
func number(raw string, lowest, highest float64) *float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(value) || value < lowest || value > highest {
		return nil
	}
	return &value
}

// isSCO reads adlcp:scormtype, spelled scormType in SCORM 2004.
func (r xmlResource) isSCO() bool {
	for _, attr := range r.Attrs {
		if strings.EqualFold(attr.Name.Local, "scormtype") {
			return strings.EqualFold(strings.TrimSpace(attr.Value), "sco")
		}
	}
	return false
}

// scormVersion goes by the version the manifest states, or else by the ADL
// namespace it declares. It is "" for a package that is not SCORM.
func (m xmlManifest) scormVersion() string {
	switch stated := strings.ToLower(strings.TrimSpace(m.Metadata.SchemaVersion)); {
	case stated == SCORM12:
		return SCORM12
	case strings.HasPrefix(stated, SCORM2004), stated == "cam 1.3", stated == "1.3":
		return SCORM2004
	}
	for _, attr := range m.Attrs {
		if !isNamespace(attr) {
			continue
		}
		switch namespace := strings.ToLower(attr.Value); {
		case strings.Contains(namespace, "adlcp_rootv1p2"):
			return SCORM12
		case strings.Contains(namespace, "adlcp_v1p3"):
			return SCORM2004
		}
	}
	return ""
}

func isNamespace(attr xml.Attr) bool { return attr.Name.Space == "xmlns" || attr.Name.Local == "xmlns" }

// ReadSCORM parses the manifest of a SCORM 1.2 or SCORM 2004 package. On top of
// the checks of Read, the package needs an SCO that opens an HTML page.
func ReadSCORM(archive *pkgzip.Archive) (SCORMManifest, error) {
	document, manifest, b, err := parse(archive)
	if err != nil {
		return SCORMManifest{}, err
	}
	version := document.scormVersion()
	if version == "" {
		return SCORMManifest{}, pkgzip.Err(pkgzip.CodeNotSCORM, "is not a SCORM 1.2 or SCORM 2004 package")
	}
	result := SCORMManifest{Version: version, Title: manifest.Title, Items: b.scormItems(manifest.Items)}
	if len(SCOs(result.Items)) == 0 {
		return SCORMManifest{}, pkgzip.Err(pkgzip.CodeNoSCO, "contains no SCO that opens an HTML page")
	}
	return result, nil
}

func (b *builder) scormItems(items []Item) []SCORMItem {
	out := make([]SCORMItem, len(items))
	for i, item := range items {
		out[i] = SCORMItem{ID: item.ID, Title: item.Title, Href: item.Href, Items: b.scormItems(item.Items)}
		if sco, found := b.scos[item.ID]; found {
			out[i].SCO = &sco
		}
	}
	return out
}
