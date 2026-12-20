package course

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// MaxImageSize is the largest course cover image accepted, in bytes (2 MiB).
	MaxImageSize      = 2 << 20
	maxImageDimension = 4096
	// ImageURLPrefix is the path under which course cover images are served.
	ImageURLPrefix     = "/api/v1/course-images/"
	imageStoragePrefix = "courses/images/"
	fileCleanupTimeout = 10 * time.Second
)

var imageLimits = imagecheck.Limits{MaxBytes: MaxImageSize, MaxDimension: maxImageDimension}

// Files stores course cover images. platform/storage.Store implements it.
type Files interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (storage.ObjectInfo, error)
	Open(ctx context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error)
	Delete(ctx context.Context, key string) error
}

// ImageURL returns the served URL for a stored course cover image key, or empty.
func ImageURL(key *string) string {
	if key == nil {
		return ""
	}
	name, ok := strings.CutPrefix(*key, imageStoragePrefix)
	if !ok || name == "" {
		return ""
	}
	return ImageURLPrefix + name
}

// ImageUpload describes a newly stored course cover image.
type ImageUpload struct {
	URL         string
	ContentType string
	Size        int64
}

// CourseImage is a course cover image stream ready to be served.
type CourseImage struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64
	// Open is true when the owning course is publicly visible in the catalog.
	Open bool
}

// AuthorizeCourseImage checks that actorID holds course:edit on courseID.
// Handlers call it before reading an uploaded body.
func (s *Service) AuthorizeCourseImage(ctx context.Context, actorID, courseID uuid.UUID) error {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit); err != nil {
		return fmt.Errorf("course.AuthorizeCourseImage: %w", err)
	}
	return nil
}

// SetCourseImage validates r via imagecheck (PNG, JPEG or WebP only, <= 2 MiB,
// <= 4096px), stores it under a random UUID key, updates the course row, and
// deletes any replaced cover image after commit.
func (s *Service) SetCourseImage(ctx context.Context, actorID, courseID uuid.UUID, r io.Reader) (ImageUpload, error) {
	if err := s.AuthorizeCourseImage(ctx, actorID, courseID); err != nil {
		return ImageUpload{}, err
	}
	if s.files == nil {
		return ImageUpload{}, errors.New("course.SetCourseImage: no file storage")
	}
	raw, err := io.ReadAll(io.LimitReader(r, MaxImageSize+1))
	if err != nil {
		return ImageUpload{}, fmt.Errorf("course.SetCourseImage: read: %w", err)
	}
	img, err := imagecheck.Validate(raw, imageLimits)
	if err != nil {
		return ImageUpload{}, fmt.Errorf("course.SetCourseImage: %w", err)
	}
	name, err := imagecheck.ObjectName(img.Format)
	if err != nil {
		return ImageUpload{}, fmt.Errorf("course.SetCourseImage: %w", err)
	}
	key := imageStoragePrefix + name
	info, err := s.files.Put(ctx, key, bytes.NewReader(img.Data), int64(len(img.Data)), img.ContentType)
	if err != nil {
		return ImageUpload{}, fmt.Errorf("course.SetCourseImage: store: %w", err)
	}

	var replaced string
	err = s.store.InTx(ctx, func(q Querier) error {
		c, lockErr := q.LockCourse(ctx, courseID)
		if lockErr != nil {
			return lockErr
		}
		if c.ImageStorageKey != nil {
			replaced = *c.ImageStorageKey
		}
		nextKey := key
		c.ImageStorageKey = &nextKey
		_, lockErr = q.UpdateCourse(ctx, c)
		return lockErr
	})
	if err != nil {
		s.deleteFile(ctx, key)
		return ImageUpload{}, fmt.Errorf("course.SetCourseImage: %w", err)
	}
	s.deleteFile(ctx, replaced)
	return ImageUpload{URL: ImageURL(&key), ContentType: img.ContentType, Size: info.Size}, nil
}

// DeleteCourseImage clears the cover image of courseID and removes the file
// from storage after commit.
func (s *Service) DeleteCourseImage(ctx context.Context, actorID, courseID uuid.UUID) error {
	if err := s.AuthorizeCourseImage(ctx, actorID, courseID); err != nil {
		return err
	}
	var removed string
	err := s.store.InTx(ctx, func(q Querier) error {
		c, lockErr := q.LockCourse(ctx, courseID)
		if lockErr != nil || c.ImageStorageKey == nil || *c.ImageStorageKey == "" {
			return lockErr
		}
		removed = *c.ImageStorageKey
		c.ImageStorageKey = nil
		_, lockErr = q.UpdateCourse(ctx, c)
		return lockErr
	})
	if err != nil {
		return fmt.Errorf("course.DeleteCourseImage: %w", err)
	}
	s.deleteFile(ctx, removed)
	return nil
}

// OpenCourseImage opens filename if it is the active cover image of a live
// course that viewerID may see under catalog visibility rules. The caller
// closes the returned Body.
func (s *Service) OpenCourseImage(ctx context.Context, viewerID *uuid.UUID, filename string) (CourseImage, error) {
	format, ok := imagecheck.ParseObjectName(filename)
	if !ok || s.files == nil {
		return CourseImage{}, fmt.Errorf("course.OpenCourseImage: %w", apperr.ErrNotFound)
	}
	key := imageStoragePrefix + filename
	c, err := s.store.GetCourseByImageKey(ctx, key)
	if err != nil {
		return CourseImage{}, fmt.Errorf("course.OpenCourseImage: %w", err)
	}
	if !c.Open() {
		if viewerID == nil {
			return CourseImage{}, fmt.Errorf("course.OpenCourseImage: %w", apperr.ErrNotFound)
		}
		canEdit, editErr := s.authorizer.Can(ctx, *viewerID, CapCourseEdit, rbac.ContextCourse, &c.ID)
		if editErr != nil {
			return CourseImage{}, fmt.Errorf("course.OpenCourseImage: %w", editErr)
		}
		if !canEdit {
			allowed, viewErr := s.mayViewCourse(ctx, *viewerID, c)
			if viewErr != nil {
				return CourseImage{}, fmt.Errorf("course.OpenCourseImage: %w", viewErr)
			}
			if !allowed {
				return CourseImage{}, fmt.Errorf("course.OpenCourseImage: %w", apperr.ErrForbidden)
			}
		}
	}
	body, info, err := s.files.Open(ctx, key)
	if err != nil {
		return CourseImage{}, fmt.Errorf("course.OpenCourseImage: %w", err)
	}
	return CourseImage{Body: body, ContentType: format.ContentType, Size: info.Size, Open: c.Open()}, nil
}

func (s *Service) deleteFile(ctx context.Context, key string) {
	if key == "" || s.files == nil {
		return
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), fileCleanupTimeout)
	defer cancel()
	if err := s.files.Delete(cleanup, key); err != nil {
		s.logger.WarnContext(ctx, "remove unused course image", slog.String("key", key), slog.Any("error", err))
	}
}
