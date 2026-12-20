package activity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// AuthorizeCourseMediaUpload verifies the course exists and actorID holds
// activity:manage or course:edit on courseID. Handlers call this before reading
// the uploaded multipart body.
func (s *Service) AuthorizeCourseMediaUpload(ctx context.Context, actorID, courseID uuid.UUID) error {
	if _, err := s.courses.CourseMaxUploadBytes(ctx, courseID); err != nil {
		return fmt.Errorf("activity.AuthorizeCourseMediaUpload: %w", err)
	}
	canManage, err := s.authorizer.Can(ctx, actorID, CapActivityManage, rbac.ContextCourse, &courseID)
	if err != nil {
		return fmt.Errorf("activity.AuthorizeCourseMediaUpload: %w", err)
	}
	if canManage {
		return nil
	}
	canEdit, err := s.authorizer.Can(ctx, actorID, CapCourseEdit, rbac.ContextCourse, &courseID)
	if err != nil {
		return fmt.Errorf("activity.AuthorizeCourseMediaUpload: %w", err)
	}
	if !canEdit {
		return fmt.Errorf("activity.AuthorizeCourseMediaUpload: missing %s: %w", CapActivityManage, apperr.ErrForbidden)
	}
	return nil
}

// CourseMediaMaxBytes returns the effective per-image byte cap for inline
// course media on courseID: min(MaxInlineMediaSize, course.max_upload_bytes).
func (s *Service) CourseMediaMaxBytes(ctx context.Context, courseID uuid.UUID) (int64, error) {
	courseLimit, err := s.courses.CourseMaxUploadBytes(ctx, courseID)
	if err != nil {
		return 0, fmt.Errorf("activity.CourseMediaMaxBytes: %w", err)
	}
	maxBytes := int64(MaxInlineMediaSize)
	if courseLimit > 0 && courseLimit < maxBytes {
		maxBytes = courseLimit
	}
	return maxBytes, nil
}

// UploadCourseMedia validates a raster image (PNG, JPEG, or WebP only, <= min(2 MiB,
// course.max_upload_bytes), <= 4096px per side), stores it under a random UUID
// object key, records it in course_media, and returns its permanent relative URL.
func (s *Service) UploadCourseMedia(ctx context.Context, actorID, courseID uuid.UUID, r io.Reader) (CourseMediaUpload, error) {
	if err := s.AuthorizeCourseMediaUpload(ctx, actorID, courseID); err != nil {
		return CourseMediaUpload{}, err
	}
	return s.StoreCourseMedia(ctx, actorID, courseID, r)
}

// StoreCourseMedia validates and EXIF-strips a raster image (PNG, JPEG, or WebP
// only, <= min(2 MiB, course.max_upload_bytes), <= 4096px per side), stores it
// under a random UUID object key, records it in course_media, and returns its
// permanent relative URL. Callers must enforce their own module authorization
// (e.g. activity:manage, course:edit, or quiz:manage) before invoking this.
func (s *Service) StoreCourseMedia(ctx context.Context, actorID, courseID uuid.UUID, r io.Reader) (CourseMediaUpload, error) {
	maxBytes, err := s.CourseMediaMaxBytes(ctx, courseID)
	if err != nil {
		return CourseMediaUpload{}, fmt.Errorf("activity.StoreCourseMedia: %w", err)
	}

	raw, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return CourseMediaUpload{}, fmt.Errorf("activity.StoreCourseMedia: read: %w", err)
	}
	img, err := imagecheck.Validate(raw, imagecheck.Limits{
		MaxBytes:     int(maxBytes), // #nosec G115 -- capped at MaxInlineMediaSize (2 MiB)
		MaxDimension: maxInlineMediaDimension,
	})
	if err != nil {
		return CourseMediaUpload{}, fmt.Errorf("activity.StoreCourseMedia: %w", err)
	}

	filename, err := imagecheck.ObjectName(img.Format)
	if err != nil {
		return CourseMediaUpload{}, fmt.Errorf("activity.StoreCourseMedia: %w", err)
	}
	mediaID, err := uuid.NewV7()
	if err != nil {
		return CourseMediaUpload{}, fmt.Errorf("activity.StoreCourseMedia: %w", err)
	}
	key := fmt.Sprintf("courses/%s/media/%s", courseID, filename)
	info, err := s.files.Put(ctx, key, bytes.NewReader(img.Data), int64(len(img.Data)), img.ContentType)
	if err != nil {
		return CourseMediaUpload{}, fmt.Errorf("activity.StoreCourseMedia: store: %w", err)
	}

	record, err := s.store.CreateCourseMedia(ctx, CourseMedia{
		ID:          mediaID,
		CourseID:    courseID,
		Filename:    filename,
		StorageKey:  key,
		ContentType: img.ContentType,
		SizeBytes:   info.Size,
		Width:       int32(img.Width),  // #nosec G115 -- bounded by maxInlineMediaDimension (4096)
		Height:      int32(img.Height), // #nosec G115 -- bounded by maxInlineMediaDimension (4096)
		UploadedBy:  actorID,
	})
	if err != nil {
		s.deleteStorageKey(ctx, key)
		return CourseMediaUpload{}, fmt.Errorf("activity.StoreCourseMedia: %w", err)
	}

	return CourseMediaUpload{
		ID:          record.ID,
		URL:         CourseMediaURLPrefix + record.Filename,
		ContentType: record.ContentType,
		Size:        record.SizeBytes,
		Width:       int(record.Width),
		Height:      int(record.Height),
	}, nil
}

// DeleteCourseMedia removes a stored course_media row and deletes its backing
// storage object. It is intended for internal cleanup (such as rolling back a
// failed question import transaction).
func (s *Service) DeleteCourseMedia(ctx context.Context, mediaID uuid.UUID) error {
	key, err := s.store.DeleteCourseMedia(ctx, mediaID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("activity.DeleteCourseMedia: %w", err)
	}
	s.deleteStorageKey(ctx, key)
	return nil
}

// OpenCourseMedia opens a stored inline course media image after checking course
// visibility and access. Open courses (published, public, visible) are served
// to anonymous and authenticated callers; non-open courses require an
// authenticated participant or staff member of the course.
func (s *Service) OpenCourseMedia(ctx context.Context, viewerID *uuid.UUID, filename string) (CourseMediaStream, error) {
	format, ok := imagecheck.ParseObjectName(filename)
	if !ok {
		return CourseMediaStream{}, fmt.Errorf("activity.OpenCourseMedia: %w", apperr.ErrNotFound)
	}
	media, err := s.store.GetCourseMediaByFilename(ctx, filename)
	if err != nil {
		return CourseMediaStream{}, fmt.Errorf("activity.OpenCourseMedia: %w", err)
	}
	open, err := s.courses.IsCourseOpen(ctx, media.CourseID)
	if err != nil {
		return CourseMediaStream{}, fmt.Errorf("activity.OpenCourseMedia: %w", err)
	}
	if !open {
		if viewerID == nil {
			return CourseMediaStream{}, fmt.Errorf("activity.OpenCourseMedia: %w", apperr.ErrNotFound)
		}
		_, read, accessErr := s.access(ctx, *viewerID, media.CourseID, rbac.ContextRef{
			Type: rbac.ContextCourse,
			ID:   media.CourseID,
		})
		if accessErr != nil {
			return CourseMediaStream{}, fmt.Errorf("activity.OpenCourseMedia: %w", accessErr)
		}
		if !read {
			return CourseMediaStream{}, fmt.Errorf("activity.OpenCourseMedia: %w", apperr.ErrForbidden)
		}
	}
	body, info, err := s.files.Open(ctx, media.StorageKey)
	if err != nil {
		return CourseMediaStream{}, fmt.Errorf("activity.OpenCourseMedia: %w", err)
	}
	return CourseMediaStream{
		Body:        body,
		ContentType: format.ContentType,
		Size:        info.Size,
		Open:        open,
	}, nil
}
