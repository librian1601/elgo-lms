package course

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// CatalogFilter is the input of ListCourses.
type CatalogFilter struct {
	CategoryID *uuid.UUID
	Status     string
	Search     string
	Limit      int
	Offset     int
}

// ListCourses returns one page of the courses the viewer may see. A nil viewer is
// anonymous.
func (s *Service) ListCourses(ctx context.Context, viewerID *uuid.UUID, filter CatalogFilter) ([]Course, int64, error) {
	page, err := newPage(filter.Limit, filter.Offset)
	if err != nil {
		return nil, 0, err
	}
	switch filter.Status {
	case "", StatusDraft, StatusPublished, StatusArchived:
	default:
		return nil, 0, apperr.Invalid("status", "must be draft, published or archived")
	}
	query := CatalogQuery{CategoryID: filter.CategoryID, Status: filter.Status, Page: page}
	if search := strings.TrimSpace(filter.Search); search != "" {
		if !validText(search) || utf8.RuneCountInString(search) > maxSearchLen {
			return nil, 0, apperr.Invalid("search", "is invalid")
		}
		query.SearchPattern = "%" + likeEscaper.Replace(search) + "%"
	}
	if viewerID != nil {
		if err = s.widen(ctx, *viewerID, &query); err != nil {
			return nil, 0, fmt.Errorf("course.ListCourses: %w", err)
		}
	}

	courses, total, err := s.store.ListCourses(ctx, query)
	if err != nil {
		return nil, 0, fmt.Errorf("course.ListCourses: %w", err)
	}
	if err = s.attachTags(ctx, courses); err != nil {
		return nil, 0, fmt.Errorf("course.ListCourses: %w", err)
	}
	return courses, total, nil
}

// widen adds to the query what the viewer may see beyond open courses. It is the
// listing counterpart of mayViewCourse plus course:edit.
func (s *Service) widen(ctx context.Context, viewerID uuid.UUID, query *CatalogQuery) error {
	query.ViewerID = viewerID

	edit, err := s.authorizer.Scopes(ctx, viewerID, CapCourseEdit)
	if err != nil {
		return err
	}
	read, err := s.readScopes(ctx, viewerID)
	if err != nil {
		return err
	}

	var editCategories []uuid.UUID
	for _, scope := range edit {
		switch scope.Type {
		case rbac.ContextSystem:
			query.SeeAll = true
		case rbac.ContextCategory:
			editCategories = append(editCategories, scope.ID)
		case rbac.ContextCourse:
			query.EditCourseIDs = append(query.EditCourseIDs, scope.ID)
		case rbac.ContextActivity:
		}
	}
	if query.SeeAll {
		return nil
	}
	if len(editCategories) > 0 {
		query.EditCategoryIDs, err = s.store.ListCategorySubtrees(ctx, editCategories)
		if err != nil {
			return err
		}
	}

	var readCategories []uuid.UUID
	for _, scope := range read {
		switch scope.Type {
		case rbac.ContextCategory:
			readCategories = append(readCategories, scope.ID)
		case rbac.ContextCourse:
			query.ReadCourseIDs = append(query.ReadCourseIDs, scope.ID)
		case rbac.ContextSystem, rbac.ContextActivity:
		}
	}
	if len(readCategories) > 0 {
		query.ReadCategoryIDs, err = s.store.ListCategorySubtrees(ctx, readCategories)
	}
	return err
}

// readScopes are the course:read grants that reveal drafts and private courses:
// those in a category or course. A system-wide course:read is ignored on
// purpose, because the student role carries it and a student assigned at system
// level must not see every unpublished course. Staff are covered by course:edit.
func (s *Service) readScopes(ctx context.Context, userID uuid.UUID) ([]rbac.ContextRef, error) {
	scopes, err := s.authorizer.Scopes(ctx, userID, CapCourseRead)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(scopes), func(scope rbac.ContextRef) bool {
		return scope.Type == rbac.ContextSystem
	}), nil
}

// ListMyCourses returns the courses the user is enrolled in, teaches or created.
func (s *Service) ListMyCourses(ctx context.Context, userID uuid.UUID, limit, offset int) ([]Course, int64, error) {
	page, err := newPage(limit, offset)
	if err != nil {
		return nil, 0, err
	}
	scopes, err := s.authorizer.Scopes(ctx, userID, CapCourseEdit)
	if err != nil {
		return nil, 0, fmt.Errorf("course.ListMyCourses: %w", err)
	}
	var teaching []uuid.UUID
	for _, scope := range scopes {
		if scope.Type == rbac.ContextCourse {
			teaching = append(teaching, scope.ID)
		}
	}
	courses, total, err := s.store.ListMyCourses(ctx, userID, teaching, page)
	if err != nil {
		return nil, 0, fmt.Errorf("course.ListMyCourses: %w", err)
	}
	if err = s.attachTags(ctx, courses); err != nil {
		return nil, 0, fmt.Errorf("course.ListMyCourses: %w", err)
	}
	return courses, total, nil
}

// GetCourse returns a course with the sections the viewer may see. A nil viewer
// is anonymous and learns nothing about courses that are not open.
func (s *Service) GetCourse(ctx context.Context, viewerID *uuid.UUID, courseID uuid.UUID) (Course, []Section, error) {
	course, err := s.store.GetCourse(ctx, courseID)
	if err != nil {
		return Course{}, nil, fmt.Errorf("course.GetCourse: %w", err)
	}
	canEdit := false
	if viewerID != nil {
		canEdit, err = s.authorizer.Can(ctx, *viewerID, CapCourseEdit, rbac.ContextCourse, &course.ID)
		if err != nil {
			return Course{}, nil, fmt.Errorf("course.GetCourse: %w", err)
		}
	}
	if !course.Open() && !canEdit {
		if viewerID == nil {
			return Course{}, nil, fmt.Errorf("course.GetCourse: %w", apperr.ErrNotFound)
		}
		allowed, viewErr := s.mayViewCourse(ctx, *viewerID, course)
		if viewErr != nil {
			return Course{}, nil, fmt.Errorf("course.GetCourse: %w", viewErr)
		}
		if !allowed {
			return Course{}, nil, fmt.Errorf("course.GetCourse: %w", apperr.ErrForbidden)
		}
	}

	tags, err := s.store.ListCourseTags(ctx, courseID)
	if err != nil {
		return Course{}, nil, fmt.Errorf("course.GetCourse: %w", err)
	}
	if tags == nil {
		tags = []string{}
	}
	course.Tags = tags

	sections, err := s.store.ListSections(ctx, courseID)
	if err != nil {
		return Course{}, nil, fmt.Errorf("course.GetCourse: %w", err)
	}
	if !canEdit {
		sections = slices.DeleteFunc(sections, func(section Section) bool { return !section.IsVisible })
	}
	return course, sections, nil
}

// mayViewCourse reports whether a user without course:edit may read a course
// that is not open. Hidden courses (visible = false) are restricted strictly to
// holders of course:edit (already checked by the caller).
func (s *Service) mayViewCourse(ctx context.Context, userID uuid.UUID, course Course) (bool, error) {
	if !course.Visible {
		return false, nil
	}
	enrollment, err := s.store.GetEnrollmentByUser(ctx, course.ID, userID)
	switch {
	case err == nil && enrollment.Status != EnrollmentSuspended:
		return true, nil
	case err != nil && !errors.Is(err, apperr.ErrNotFound):
		return false, err
	}

	scopes, err := s.readScopes(ctx, userID)
	if err != nil || len(scopes) == 0 {
		return false, err
	}
	if slices.Contains(scopes, rbac.ContextRef{Type: rbac.ContextCourse, ID: course.ID}) {
		return true, nil
	}
	ancestors, err := s.resolver.ResolveAncestors(ctx, rbac.ContextCourse, course.ID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(ancestors, func(ancestor rbac.ContextRef) bool {
		return slices.Contains(scopes, ancestor)
	}), nil
}
