package course

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const maxCourseTagSuggestions = 10

// SearchCourseTags suggests active course tags whose lowercase name starts
// with query, for autocomplete.
func (s *Service) SearchCourseTags(ctx context.Context, query string) ([]string, error) {
	query = strings.ToLower(strings.TrimSpace(query))
	if !validText(query) || strings.ContainsFunc(query, unicode.IsControl) ||
		utf8.RuneCountInString(query) > maxCourseTagLen {
		return nil, apperr.Invalid("q", "is invalid")
	}
	names, err := s.store.SearchCourseTags(ctx, likeEscaper.Replace(query)+"%", maxCourseTagSuggestions)
	if err != nil {
		return nil, fmt.Errorf("course.SearchCourseTags: %w", err)
	}
	return names, nil
}

// attachTags loads tags for every course in a single batch query so listings
// never trigger N+1 round trips.
func (s *Service) attachTags(ctx context.Context, courses []Course) error {
	if len(courses) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(courses))
	for i, c := range courses {
		ids[i] = c.ID
	}
	byCourse, err := s.store.ListCourseTagsByCourseIDs(ctx, ids)
	if err != nil {
		return err
	}
	for i := range courses {
		tags := byCourse[courses[i].ID]
		if tags == nil {
			tags = []string{}
		}
		courses[i].Tags = tags
	}
	return nil
}
