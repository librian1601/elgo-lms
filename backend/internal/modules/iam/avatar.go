package iam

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
)

const (
	// MaxAvatarSize is the largest picture accepted, in bytes.
	MaxAvatarSize      = 2 << 20
	maxAvatarDimension = 4096
	// AvatarURLPrefix is the public path pictures are served under.
	AvatarURLPrefix     = "/api/v1/avatars/"
	avatarStoragePrefix = "users/avatars/"
	fileCleanupTimeout  = 10 * time.Second
)

var avatarLimits = imagecheck.Limits{MaxBytes: MaxAvatarSize, MaxDimension: maxAvatarDimension}

// AvatarURL is where the picture stored under key is served, or empty.
func AvatarURL(key string) string {
	name, ok := strings.CutPrefix(key, avatarStoragePrefix)
	if !ok || name == "" {
		return ""
	}
	return AvatarURLPrefix + name
}

// AvatarUpload describes a stored picture.
type AvatarUpload struct {
	URL         string
	ContentType string
	Size        int64
}

// Avatar is a picture being served.
type Avatar struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64
}

// AuthorizeAvatar checks that actorID may change the picture of userID: their
// own, or anyone's with user:manage. Handlers call it before reading an upload.
func (s *Service) AuthorizeAvatar(ctx context.Context, actorID, userID uuid.UUID) error {
	if actorID == userID {
		return nil
	}
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return fmt.Errorf("iam.AuthorizeAvatar: %w", err)
	}
	return nil
}

// SetAvatar stores r, a PNG, JPEG or WebP picture of at most MaxAvatarSize, as
// the picture of userID under a new random name, and removes the one it
// replaces. Anything else, SVG and GIF included, is refused.
func (s *Service) SetAvatar(ctx context.Context, actorID, userID uuid.UUID, r io.Reader) (AvatarUpload, error) {
	if err := s.AuthorizeAvatar(ctx, actorID, userID); err != nil {
		return AvatarUpload{}, err
	}
	if s.files == nil {
		return AvatarUpload{}, errors.New("iam.SetAvatar: no file storage")
	}
	raw, err := io.ReadAll(io.LimitReader(r, MaxAvatarSize+1))
	if err != nil {
		return AvatarUpload{}, fmt.Errorf("iam.SetAvatar: read: %w", err)
	}
	img, err := imagecheck.Validate(raw, avatarLimits)
	if err != nil {
		return AvatarUpload{}, fmt.Errorf("iam.SetAvatar: %w", err)
	}
	name, err := imagecheck.ObjectName(img.Format)
	if err != nil {
		return AvatarUpload{}, fmt.Errorf("iam.SetAvatar: %w", err)
	}
	key := avatarStoragePrefix + name
	info, err := s.files.Put(ctx, key, bytes.NewReader(img.Data), int64(len(img.Data)), img.ContentType)
	if err != nil {
		return AvatarUpload{}, fmt.Errorf("iam.SetAvatar: store: %w", err)
	}

	var replaced string
	err = s.store.InTx(ctx, func(q Querier) error {
		user, lockErr := q.LockUser(ctx, userID)
		if lockErr != nil {
			return lockErr
		}
		replaced, user.AvatarKey = user.AvatarKey, key
		_, lockErr = q.UpdateUser(ctx, user)
		return lockErr
	})
	if err != nil {
		s.deleteFile(ctx, key)
		return AvatarUpload{}, fmt.Errorf("iam.SetAvatar: %w", err)
	}
	s.deleteFile(ctx, replaced)
	return AvatarUpload{URL: AvatarURL(key), ContentType: img.ContentType, Size: info.Size}, nil
}

// DeleteAvatar removes the picture of userID, if there is one.
func (s *Service) DeleteAvatar(ctx context.Context, actorID, userID uuid.UUID) error {
	if err := s.AuthorizeAvatar(ctx, actorID, userID); err != nil {
		return err
	}
	var removed string
	err := s.store.InTx(ctx, func(q Querier) error {
		user, err := q.LockUser(ctx, userID)
		if err != nil || user.AvatarKey == "" {
			return err
		}
		removed, user.AvatarKey = user.AvatarKey, ""
		_, err = q.UpdateUser(ctx, user)
		return err
	})
	if err != nil {
		return fmt.Errorf("iam.DeleteAvatar: %w", err)
	}
	s.deleteFile(ctx, removed)
	return nil
}

// OpenAvatar opens the picture named filename, if it belongs to an account
// that is not deleted. The caller closes its Body.
func (s *Service) OpenAvatar(ctx context.Context, filename string) (Avatar, error) {
	format, ok := imagecheck.ParseObjectName(filename)
	if !ok || s.files == nil {
		return Avatar{}, fmt.Errorf("iam.OpenAvatar: %w", apperr.ErrNotFound)
	}
	key := avatarStoragePrefix + filename
	inUse, err := s.store.AvatarInUse(ctx, key)
	if err != nil {
		return Avatar{}, fmt.Errorf("iam.OpenAvatar: %w", err)
	}
	if !inUse {
		return Avatar{}, fmt.Errorf("iam.OpenAvatar: %w", apperr.ErrNotFound)
	}
	body, info, err := s.files.Open(ctx, key)
	if err != nil {
		return Avatar{}, fmt.Errorf("iam.OpenAvatar: %w", err)
	}
	return Avatar{Body: body, ContentType: format.ContentType, Size: info.Size}, nil
}

// deleteFile removes a picture that is no longer used, even when the request
// has ended. A failure leaves an orphaned file, which is only logged.
func (s *Service) deleteFile(ctx context.Context, key string) {
	if key == "" || s.files == nil {
		return
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), fileCleanupTimeout)
	defer cancel()
	if err := s.files.Delete(cleanup, key); err != nil {
		s.logger.WarnContext(ctx, "remove unused picture", slog.String("key", key), slog.Any("error", err))
	}
}
