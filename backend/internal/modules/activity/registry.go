package activity

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// ModuleCategory distinguishes interactive activities from static resources in
// the Activity Chooser (also referred to as a module's archetype).
type ModuleCategory string

const (
	ModuleCategoryActivity ModuleCategory = "activity"
	ModuleCategoryResource ModuleCategory = "resource"
)

// Canonical module type keys for active Activity Chooser entries.
// Only modules that are fully implemented end-to-end are registered in
// defaultModules. Wave 1A (M6B-03) adds text_media, folder, and book; Wave 1B
// (M6B-04) adds forum, choice, and attendance; Wave 2A (M7-01) adds feedback and
// glossary; Wave 2B (M7-01) adds sticky_notes and wiki; Wave 3 (M7-02) adds
// lesson, workshop, and database; Wave 4 (M7-03) adds imscp, scorm,
// and h5p.
const (
	ModuleTypeAssignment  = "assignment"
	ModuleTypeQuiz        = "quiz"
	ModuleTypeFile        = "file"
	ModuleTypePage        = "page"
	ModuleTypeURL         = "url"
	ModuleTypeTextMedia   = "text_media"
	ModuleTypeFolder      = "folder"
	ModuleTypeBook        = "book"
	ModuleTypeForum       = "forum"
	ModuleTypeChoice      = "choice"
	ModuleTypeAttendance  = "attendance"
	ModuleTypeFeedback    = "feedback"
	ModuleTypeGlossary    = "glossary"
	ModuleTypeStickyNotes = "sticky_notes"
	ModuleTypeWiki        = "wiki"
	ModuleTypeLesson      = "lesson"
	ModuleTypeWorkshop    = "workshop"
	ModuleTypeDatabase    = "database"
	ModuleTypeImscp       = "imscp"
	ModuleTypeScorm       = "scorm"
	ModuleTypeH5p         = "h5p"
)

// ModuleDefinition describes one registered activity or resource module.
// Available gates whether the module is exposed in the Activity Chooser and
// accepted when creating new activities.
type ModuleDefinition struct {
	Type               string
	Kind               string
	Category           ModuleCategory
	DefaultOrder       int
	NameKey            string
	DescriptionKey     string
	TipsKey            string
	RequiredCapability string
	Available          bool
}

// ModuleInfo is a ModuleDefinition enriched with the caller's star status.
type ModuleInfo struct {
	ModuleDefinition
	Starred bool
}

// Registry is the single backend source of truth for activity and resource
// modules. It is immutable after construction and safe for concurrent reads.
type Registry struct {
	ordered        []ModuleDefinition
	byType         map[string]ModuleDefinition
	availableKinds map[string]bool
}

// NewRegistry builds a validated, deterministically ordered Registry.
func NewRegistry(defs ...ModuleDefinition) (*Registry, error) {
	ordered := make([]ModuleDefinition, 0, len(defs))
	byType := make(map[string]ModuleDefinition, len(defs))
	availableKinds := make(map[string]bool, len(defs))

	for _, def := range defs {
		if err := validateModuleDefinition(def); err != nil {
			return nil, err
		}
		if _, exists := byType[def.Type]; exists {
			return nil, fmt.Errorf("activity.NewRegistry: duplicate module type %q", def.Type)
		}
		ordered = append(ordered, def)
		byType[def.Type] = def
		if def.Available {
			availableKinds[def.Kind] = true
		}
	}

	slices.SortFunc(ordered, func(a, b ModuleDefinition) int {
		if c := cmp.Compare(a.DefaultOrder, b.DefaultOrder); c != 0 {
			return c
		}
		return cmp.Compare(a.Type, b.Type)
	})

	return &Registry{
		ordered:        ordered,
		byType:         byType,
		availableKinds: availableKinds,
	}, nil
}

func validateModuleDefinition(def ModuleDefinition) error {
	if def.Type == "" || strings.TrimSpace(def.Type) != def.Type || strings.ContainsFunc(def.Type, unicode.IsSpace) || strings.ContainsFunc(def.Type, unicode.IsControl) {
		return fmt.Errorf("activity.NewRegistry: invalid module type %q", def.Type)
	}
	if def.Kind == "" || strings.TrimSpace(def.Kind) != def.Kind {
		return fmt.Errorf("activity.NewRegistry: module %q has empty kind", def.Type)
	}
	if def.Category != ModuleCategoryActivity && def.Category != ModuleCategoryResource {
		return fmt.Errorf("activity.NewRegistry: module %q has invalid category %q", def.Type, def.Category)
	}
	if def.DefaultOrder < 0 {
		return fmt.Errorf("activity.NewRegistry: module %q has negative default_order %d", def.Type, def.DefaultOrder)
	}
	if def.NameKey == "" || def.DescriptionKey == "" || def.TipsKey == "" {
		return fmt.Errorf("activity.NewRegistry: module %q must define name, description, and tips copy keys", def.Type)
	}
	if def.RequiredCapability == "" {
		return fmt.Errorf("activity.NewRegistry: module %q must define required_capability", def.Type)
	}
	return nil
}

// Available returns a copy of all registered modules marked Available, ordered
// by DefaultOrder and then Type.
func (r *Registry) Available() []ModuleDefinition {
	if r == nil {
		return nil
	}
	out := make([]ModuleDefinition, 0, len(r.ordered))
	for _, def := range r.ordered {
		if def.Available {
			out = append(out, def)
		}
	}
	return out
}

// Lookup returns the registered definition for moduleType, regardless of
// whether it is currently available.
func (r *Registry) Lookup(moduleType string) (ModuleDefinition, bool) {
	if r == nil {
		return ModuleDefinition{}, false
	}
	def, ok := r.byType[moduleType]
	return def, ok
}

// IsAvailable reports whether moduleType is registered and marked Available.
func (r *Registry) IsAvailable(moduleType string) bool {
	def, ok := r.Lookup(moduleType)
	return ok && def.Available
}

// IsKindAvailable reports whether at least one Available module persists rows
// under activities.kind == kind.
func (r *Registry) IsKindAvailable(kind string) bool {
	if r == nil {
		return false
	}
	return r.availableKinds[kind]
}

var defaultModules = []ModuleDefinition{
	{
		Type:               ModuleTypeAssignment,
		Kind:               KindAssignment,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       10,
		NameKey:            "activity.module.assignment.name",
		DescriptionKey:     "activity.module.assignment.description",
		TipsKey:            "activity.module.assignment.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeQuiz,
		Kind:               KindQuiz,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       20,
		NameKey:            "activity.module.quiz.name",
		DescriptionKey:     "activity.module.quiz.description",
		TipsKey:            "activity.module.quiz.tips",
		RequiredCapability: CapQuizManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeFile,
		Kind:               KindResource,
		Category:           ModuleCategoryResource,
		DefaultOrder:       30,
		NameKey:            "activity.module.file.name",
		DescriptionKey:     "activity.module.file.description",
		TipsKey:            "activity.module.file.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypePage,
		Kind:               KindPage,
		Category:           ModuleCategoryResource,
		DefaultOrder:       40,
		NameKey:            "activity.module.page.name",
		DescriptionKey:     "activity.module.page.description",
		TipsKey:            "activity.module.page.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeURL,
		Kind:               KindResource,
		Category:           ModuleCategoryResource,
		DefaultOrder:       50,
		NameKey:            "activity.module.url.name",
		DescriptionKey:     "activity.module.url.description",
		TipsKey:            "activity.module.url.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeTextMedia,
		Kind:               KindTextMedia,
		Category:           ModuleCategoryResource,
		DefaultOrder:       60,
		NameKey:            "activity.module.text_media.name",
		DescriptionKey:     "activity.module.text_media.description",
		TipsKey:            "activity.module.text_media.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeFolder,
		Kind:               KindFolder,
		Category:           ModuleCategoryResource,
		DefaultOrder:       70,
		NameKey:            "activity.module.folder.name",
		DescriptionKey:     "activity.module.folder.description",
		TipsKey:            "activity.module.folder.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeBook,
		Kind:               KindBook,
		Category:           ModuleCategoryResource,
		DefaultOrder:       80,
		NameKey:            "activity.module.book.name",
		DescriptionKey:     "activity.module.book.description",
		TipsKey:            "activity.module.book.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeForum,
		Kind:               KindForum,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       90,
		NameKey:            "activity.module.forum.name",
		DescriptionKey:     "activity.module.forum.description",
		TipsKey:            "activity.module.forum.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeChoice,
		Kind:               KindChoice,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       100,
		NameKey:            "activity.module.choice.name",
		DescriptionKey:     "activity.module.choice.description",
		TipsKey:            "activity.module.choice.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeAttendance,
		Kind:               KindAttendance,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       110,
		NameKey:            "activity.module.attendance.name",
		DescriptionKey:     "activity.module.attendance.description",
		TipsKey:            "activity.module.attendance.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeFeedback,
		Kind:               KindFeedback,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       120,
		NameKey:            "activity.module.feedback.name",
		DescriptionKey:     "activity.module.feedback.description",
		TipsKey:            "activity.module.feedback.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeGlossary,
		Kind:               KindGlossary,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       130,
		NameKey:            "activity.module.glossary.name",
		DescriptionKey:     "activity.module.glossary.description",
		TipsKey:            "activity.module.glossary.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeStickyNotes,
		Kind:               KindStickyNotes,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       140,
		NameKey:            "activity.module.sticky_notes.name",
		DescriptionKey:     "activity.module.sticky_notes.description",
		TipsKey:            "activity.module.sticky_notes.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeWiki,
		Kind:               KindWiki,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       150,
		NameKey:            "activity.module.wiki.name",
		DescriptionKey:     "activity.module.wiki.description",
		TipsKey:            "activity.module.wiki.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeLesson,
		Kind:               KindLesson,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       160,
		NameKey:            "activity.module.lesson.name",
		DescriptionKey:     "activity.module.lesson.description",
		TipsKey:            "activity.module.lesson.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeWorkshop,
		Kind:               KindWorkshop,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       170,
		NameKey:            "activity.module.workshop.name",
		DescriptionKey:     "activity.module.workshop.description",
		TipsKey:            "activity.module.workshop.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeDatabase,
		Kind:               KindDatabase,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       180,
		NameKey:            "activity.module.database.name",
		DescriptionKey:     "activity.module.database.description",
		TipsKey:            "activity.module.database.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeImscp,
		Kind:               KindImscp,
		Category:           ModuleCategoryResource,
		DefaultOrder:       190,
		NameKey:            "activity.module.imscp.name",
		DescriptionKey:     "activity.module.imscp.description",
		TipsKey:            "activity.module.imscp.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeScorm,
		Kind:               KindScorm,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       200,
		NameKey:            "activity.module.scorm.name",
		DescriptionKey:     "activity.module.scorm.description",
		TipsKey:            "activity.module.scorm.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
	{
		Type:               ModuleTypeH5p,
		Kind:               KindH5p,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       210,
		NameKey:            "activity.module.h5p.name",
		DescriptionKey:     "activity.module.h5p.description",
		TipsKey:            "activity.module.h5p.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	},
}

var defaultRegistry = mustNewRegistry(defaultModules...)

func mustNewRegistry(defs ...ModuleDefinition) *Registry {
	reg, err := NewRegistry(defs...)
	if err != nil {
		panic(err)
	}
	return reg
}

// DefaultRegistry returns the canonical Activity Registry containing all
// currently active activity and resource modules.
func DefaultRegistry() *Registry {
	return defaultRegistry
}
