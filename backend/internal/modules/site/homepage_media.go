package site

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// MaxHomepageMediaSize is the largest home page image accepted (5 MiB).
	MaxHomepageMediaSize = 5 << 20
	// HomepageMediaURLPrefix is the path under which home page images are served.
	HomepageMediaURLPrefix = "/api/v1/portal/homepage/media/"

	homepageMediaDimension     = 4096
	homepageMediaStoragePrefix = "portal/homepage/"
	homepageFormMemory         = 1 << 20

	// The name of an image is random and its content never changes.
	homepageMediaCacheControl = "public, max-age=31536000, immutable"
	homepageMediaCSP          = "default-src 'none'; sandbox"
)

const reasonMediaSize = "must not be larger than 5 MiB"

// homepageMediaName finds the images a stored layout uses, wherever they are.
var homepageMediaName = regexp.MustCompile(
	regexp.QuoteMeta(HomepageMediaURLPrefix) + `([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\.[a-z]+)`)

// Files stores the images of the home page. platform/storage.Store implements it.
type Files interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (storage.ObjectInfo, error)
	Open(ctx context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error)
}

// HomepageMedia describes a stored image.
type HomepageMedia struct {
	URL           string
	ContentType   string
	Size          int64
	Width, Height int
}

// HomepageMediaStream is an image to serve. The caller closes Body.
type HomepageMediaStream struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64
}

// UploadHomepageMedia stores raw if it is a PNG, JPEG or WebP image, without
// its metadata. Requires system:manage. An image that no saved layout uses is
// removed by the orphan cleanup, as is one that is replaced.
func (s *Service) UploadHomepageMedia(ctx context.Context, actorID uuid.UUID, raw []byte) (HomepageMedia, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return HomepageMedia{}, err
	}
	if s.files == nil {
		return HomepageMedia{}, errors.New("site.UploadHomepageMedia: no storage")
	}
	image, err := imagecheck.Validate(raw, imagecheck.Limits{MaxBytes: MaxHomepageMediaSize, MaxDimension: homepageMediaDimension})
	if err != nil {
		return HomepageMedia{}, err
	}
	name, err := imagecheck.ObjectName(image.Format)
	if err != nil {
		return HomepageMedia{}, fmt.Errorf("site.UploadHomepageMedia: %w", err)
	}
	size := int64(len(image.Data))
	if _, err = s.files.Put(ctx, homepageMediaStoragePrefix+name, bytes.NewReader(image.Data), size, image.ContentType); err != nil {
		return HomepageMedia{}, fmt.Errorf("site.UploadHomepageMedia: %w", err)
	}
	return HomepageMedia{
		URL: HomepageMediaURLPrefix + name, ContentType: image.ContentType, Size: size,
		Width: image.Width, Height: image.Height,
	}, nil
}

// OpenHomepageMedia streams a stored image. Names that UploadHomepageMedia
// cannot have made do not exist.
func (s *Service) OpenHomepageMedia(ctx context.Context, name string) (HomepageMediaStream, error) {
	format, ok := imagecheck.ParseObjectName(name)
	if !ok || s.files == nil {
		return HomepageMediaStream{}, fmt.Errorf("site.OpenHomepageMedia: %w", apperr.ErrNotFound)
	}
	body, info, err := s.files.Open(ctx, homepageMediaStoragePrefix+name)
	if err != nil {
		return HomepageMediaStream{}, fmt.Errorf("site.OpenHomepageMedia: %w", err)
	}
	return HomepageMediaStream{Body: body, ContentType: format.ContentType, Size: info.Size}, nil
}

// ReferencedStorageKeys implements worker.KeyReporter: the images of the draft
// and the published layout. It searches the stored text, so that not even a
// layout this version cannot read loses its images.
func (s *Service) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	if s.homepage == nil {
		return nil, nil
	}
	record, err := s.homepage.GetHomepage(ctx)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("site.ReferencedStorageKeys: %w", err)
	}
	var keys []string
	for _, layout := range [][]byte{record.Draft, record.Published} {
		for _, match := range homepageMediaName.FindAllSubmatch(layout, -1) {
			keys = append(keys, homepageMediaStoragePrefix+string(match[1]))
		}
	}
	return keys, nil
}

// ---- HTTP Handler ----

// UploadHomepageMedia implements generated.StrictServerInterface.
func (h *Handler) UploadHomepageMedia(ctx context.Context, request generated.UploadHomepageMediaRequestObject) (generated.UploadHomepageMediaResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	// Before anything of the body is read.
	if err = h.service.authorizeManage(ctx, actorID); err != nil {
		return nil, err
	}
	form, err := request.Body.ReadForm(homepageFormMemory)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, apperr.Invalid(imagecheck.Field, reasonMediaSize)
		}
		return nil, fmt.Errorf("site: read form: %w: %w", apperr.ErrValidation, err)
	}
	defer func() {
		if removeErr := form.RemoveAll(); removeErr != nil {
			h.service.logger.WarnContext(ctx, "remove home page upload", slog.Any("error", removeErr))
		}
	}()
	files := form.File[imagecheck.Field]
	if len(files) != 1 {
		return nil, apperr.Invalid(imagecheck.Field, "exactly one file is required")
	}
	if files[0].Size > MaxHomepageMediaSize {
		return nil, apperr.Invalid(imagecheck.Field, reasonMediaSize)
	}
	file, err := files[0].Open()
	if err != nil {
		return nil, fmt.Errorf("site: open upload: %w", err)
	}
	raw, err := io.ReadAll(file)
	if err = errors.Join(err, file.Close()); err != nil {
		return nil, fmt.Errorf("site: read upload: %w", err)
	}

	media, err := h.service.UploadHomepageMedia(ctx, actorID, raw)
	if err != nil {
		return nil, err
	}
	return generated.UploadHomepageMedia201JSONResponse{
		MediaUrl: media.URL, ContentType: media.ContentType, FileSize: media.Size,
		Width: media.Width, Height: media.Height,
	}, nil
}

// GetPortalHomepageMedia implements generated.StrictServerInterface.
func (h *Handler) GetPortalHomepageMedia(ctx context.Context, request generated.GetPortalHomepageMediaRequestObject) (generated.GetPortalHomepageMediaResponseObject, error) {
	stream, err := h.service.OpenHomepageMedia(ctx, request.Key)
	if err != nil {
		return nil, err
	}
	cache, csp, noSniff := homepageMediaCacheControl, homepageMediaCSP, "nosniff"
	return generated.GetPortalHomepageMedia200AsteriskResponse{
		Body: stream.Body, ContentType: stream.ContentType, ContentLength: stream.Size,
		Headers: generated.GetPortalHomepageMedia200ResponseHeaders{
			CacheControl: &cache, ContentSecurityPolicy: &csp, XContentTypeOptions: &noSniff,
		},
	}, nil
}
