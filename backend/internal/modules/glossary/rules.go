package glossary

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// member is what one reader of a glossary is in its course.
type member struct {
	userID uuid.UUID
	// manage is activity:manage on the glossary: teachers and administrators.
	manage bool
	// enrolled is an active enrolment. Staff who only read have neither.
	enrolled bool
}

// viewer limits the pending entries a member sees to their own, unless they
// manage the glossary.
func (m member) viewer() *uuid.UUID {
	if m.manage {
		return nil
	}
	return &m.userID
}

func (m member) canSee(entry Entry) bool {
	return m.manage || entry.Status == StatusApproved || entry.AuthorID == m.userID
}

func (m member) canAdd(settings Settings) bool {
	return m.manage || (m.enrolled && settings.AllowStudentEntries)
}

func (m member) canEdit(settings Settings, entry Entry) bool {
	return m.manage || (m.canAdd(settings) && entry.AuthorID == m.userID)
}

func (m member) canApprove(entry Entry) bool {
	return m.manage && entry.Status == StatusPending
}

// checkAdd refuses a new entry the member may not write.
func (m member) checkAdd(settings Settings) error {
	switch {
	case m.canAdd(settings):
		return nil
	case m.enrolled:
		return errEntriesByStaff()
	}
	return apperr.ErrForbidden
}

// checkEdit refuses to let the member change or delete an entry. One they cannot
// see does not exist for them.
func (m member) checkEdit(settings Settings, entry Entry) error {
	switch {
	case !m.canSee(entry):
		return apperr.ErrNotFound
	case m.canEdit(settings, entry):
		return nil
	case m.enrolled && entry.AuthorID == m.userID:
		return errEntriesByStaff()
	}
	return apperr.ErrForbidden
}

func errEntriesByStaff() error {
	return apperr.Forbidden(CodeEntriesByStaff, "participants cannot write entries in this glossary")
}

func errNotPending() error {
	return apperr.Conflict(CodeNotPending, "this entry is not waiting for approval")
}

// review sets the status of an entry its author wrote or changed. What a manager
// writes is approved at once; what a participant writes waits when the glossary
// requires approval, also when it was approved before the change.
func (m member) review(settings Settings, entry Entry, now time.Time) Entry {
	if !m.manage && settings.RequireApproval {
		entry.Status, entry.ApprovedBy, entry.ApprovedAt = StatusPending, nil, nil
		return entry
	}
	if entry.Status == StatusApproved {
		return entry
	}
	entry.Status, entry.ApprovedAt = StatusApproved, &now
	if m.manage {
		entry.ApprovedBy = &m.userID
	}
	return entry
}

// checkContent cleans what an author wrote. The sanitized HTML is the only form
// of the definition that is stored.
func checkContent(input EntryInput) (Content, error) {
	concept, err := name("concept", input.Concept, maxConcept)
	if err != nil {
		return Content{}, err
	}
	aliases, err := checkAliases(input.Aliases, concept)
	if err != nil {
		return Content{}, err
	}
	raw := input.DefinitionHTML
	switch {
	case !utf8.ValidString(raw) || strings.ContainsRune(raw, 0):
		return Content{}, apperr.Invalid("definition_html", "contains invalid characters")
	case utf8.RuneCountInString(raw) > maxDefinition:
		return Content{}, apperr.Invalid("definition_html", "is too long")
	}
	clean := sanitize.HTML(raw)
	if sanitize.IsBlank(clean) {
		return Content{}, apperr.Invalid("definition_html", "is required")
	}
	return Content{
		Concept: concept, DefinitionHTML: clean, DefinitionText: sanitize.Text(clean), Aliases: aliases,
	}, nil
}

// checkAliases drops repeated aliases and those that repeat the concept.
func checkAliases(raw []string, concept string) ([]string, error) {
	if len(raw) > maxAliases {
		return nil, apperr.Invalid("aliases", fmt.Sprintf("must have at most %d aliases", maxAliases))
	}
	seen := map[string]bool{strings.ToLower(concept): true}
	aliases := make([]string, 0, len(raw))
	for i, value := range raw {
		alias, err := name(fmt.Sprintf("aliases[%d]", i), value, maxAlias)
		if err != nil {
			return nil, err
		}
		if key := strings.ToLower(alias); !seen[key] {
			seen[key] = true
			aliases = append(aliases, alias)
		}
	}
	return aliases, nil
}

// name returns a concept or alias on one line, with single spaces.
func name(field, raw string, maxLen int) (string, error) {
	value := strings.Join(strings.Fields(raw), " ")
	switch {
	case !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl):
		return "", apperr.Invalid(field, "contains invalid characters")
	case value == "":
		return "", apperr.Invalid(field, "is required")
	case utf8.RuneCountInString(value) > maxLen:
		return "", apperr.Invalid(field, "is too long")
	}
	return value, nil
}

// filter checks a search and limits it to what the member may see.
func (m member) filter(activityID uuid.UUID, search Search) (Filter, error) {
	page, err := search.Page.normalize()
	if err != nil {
		return Filter{}, err
	}
	filter := Filter{ActivityID: activityID, Viewer: m.viewer(), Page: page}

	query := strings.Join(strings.Fields(search.Query), " ")
	switch {
	case !utf8.ValidString(query) || strings.ContainsRune(query, 0):
		return Filter{}, apperr.Invalid("q", "contains invalid characters")
	case utf8.RuneCountInString(query) > maxSearch:
		return Filter{}, apperr.Invalid("q", "is too long")
	case query != "":
		pattern := likePattern(query)
		filter.Pattern = &pattern
	}
	if search.Letter != "" {
		if search.Letter != otherLetters && (len(search.Letter) != 1 || search.Letter < "A" || search.Letter > "Z") {
			return Filter{}, apperr.Invalid("letter", "must be a letter from A to Z or #")
		}
		filter.Letter = &search.Letter
	}
	if search.Status != "" {
		if search.Status != StatusApproved && search.Status != StatusPending {
			return Filter{}, apperr.Invalid("status", "must be approved or pending")
		}
		filter.Status = &search.Status
	}
	return filter, nil
}

// likePattern returns the ILIKE pattern of texts that contain search, which may
// hold the wildcards of LIKE as plain characters.
func likePattern(search string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
}

// normalize applies the default page size and rejects values out of range.
func (p Page) normalize() (Page, error) {
	if p.Limit == 0 {
		p.Limit = DefaultPageSize
	}
	if p.Limit < 1 || p.Limit > MaxPageSize {
		return Page{}, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if p.Offset < 0 || p.Offset > 1<<30 {
		return Page{}, apperr.Invalid("offset", "is out of range")
	}
	return p, nil
}
