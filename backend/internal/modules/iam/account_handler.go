package iam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
)

const (
	// Picture names are random and never reused, so a copy never goes stale; it
	// stays out of shared caches all the same.
	avatarCacheControl = "private, max-age=31536000, immutable"
	avatarCSP          = "default-src 'none'; sandbox"
	avatarNoSniff      = "nosniff"
)

// GetAccountProfile implements generated.StrictServerInterface.
func (h *Handler) GetAccountProfile(ctx context.Context, _ generated.GetAccountProfileRequestObject) (generated.GetAccountProfileResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	profile, err := h.service.Account(ctx, userID)
	if err != nil {
		return nil, err
	}
	return generated.GetAccountProfile200JSONResponse(userDetail(profile)), nil
}

// UpdateAccountProfile implements generated.StrictServerInterface. The request
// type has no field that only administrators may change.
func (h *Handler) UpdateAccountProfile(ctx context.Context, request generated.UpdateAccountProfileRequestObject) (generated.UpdateAccountProfileResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	body := request.Body
	profile, err := h.service.UpdateAccount(ctx, userID, AccountChanges{
		FirstName: body.FirstName, LastName: body.LastName,
		EmailVisibility: (*string)(body.EmailVisibility), AvatarDescription: body.AvatarDescription,
		Profile: ProfileChanges{
			City: body.City, Country: body.Country, Timezone: body.Timezone,
			PreferredLanguage: localeOf(body.PreferredLanguage), Description: body.Description,
			FirstNamePhonetic: body.FirstNamePhonetic, LastNamePhonetic: body.LastNamePhonetic,
			MiddleName: body.MiddleName, AlternateName: body.AlternateName,
			Institution: body.Institution, Department: body.Department, Phone: body.Phone,
			MobilePhone: body.MobilePhone, Address: body.Address,
		},
		Interests: body.Interests,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateAccountProfile200JSONResponse(userDetail(profile)), nil
}

// ChangeAccountPassword implements generated.StrictServerInterface.
func (h *Handler) ChangeAccountPassword(ctx context.Context, request generated.ChangeAccountPasswordRequestObject) (generated.ChangeAccountPasswordResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	session, err := h.service.ChangePassword(ctx, userID,
		request.Body.CurrentPassword, request.Body.NewPassword, clientInfo(ctx))
	if err != nil {
		return nil, err
	}
	cookie := h.sessionCookie(session)
	return generated.ChangeAccountPassword200JSONResponse{
		Body:    sessionResponse(session),
		Headers: generated.ChangeAccountPassword200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// UploadAccountAvatar implements generated.StrictServerInterface.
func (h *Handler) UploadAccountAvatar(ctx context.Context, request generated.UploadAccountAvatarRequestObject) (generated.UploadAccountAvatarResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	uploaded, err := h.uploadAvatar(ctx, userID, userID, request.Body)
	if err != nil {
		return nil, err
	}
	return generated.UploadAccountAvatar201JSONResponse(uploaded), nil
}

// DeleteAccountAvatar implements generated.StrictServerInterface.
func (h *Handler) DeleteAccountAvatar(ctx context.Context, _ generated.DeleteAccountAvatarRequestObject) (generated.DeleteAccountAvatarResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteAvatar(ctx, userID, userID); err != nil {
		return nil, err
	}
	return generated.DeleteAccountAvatar204Response{}, nil
}

// UploadUserAvatar implements generated.StrictServerInterface.
func (h *Handler) UploadUserAvatar(ctx context.Context, request generated.UploadUserAvatarRequestObject) (generated.UploadUserAvatarResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	uploaded, err := h.uploadAvatar(ctx, actorID, request.Id, request.Body)
	if err != nil {
		return nil, err
	}
	return generated.UploadUserAvatar201JSONResponse(uploaded), nil
}

// DeleteUserAvatar implements generated.StrictServerInterface.
func (h *Handler) DeleteUserAvatar(ctx context.Context, request generated.DeleteUserAvatarRequestObject) (generated.DeleteUserAvatarResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteAvatar(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteUserAvatar204Response{}, nil
}

// GetAvatar implements generated.StrictServerInterface.
func (h *Handler) GetAvatar(ctx context.Context, request generated.GetAvatarRequestObject) (generated.GetAvatarResponseObject, error) {
	avatar, err := h.service.OpenAvatar(ctx, request.Filename)
	if err != nil {
		return nil, err
	}
	cacheControl, csp, noSniff := avatarCacheControl, avatarCSP, avatarNoSniff
	return generated.GetAvatar200AsteriskResponse{
		Body:          avatar.Body,
		ContentType:   avatar.ContentType,
		ContentLength: avatar.Size,
		Headers: generated.GetAvatar200ResponseHeaders{
			CacheControl: &cacheControl, ContentSecurityPolicy: &csp, XContentTypeOptions: &noSniff,
		},
	}, nil
}

// ListInterests implements generated.StrictServerInterface.
func (h *Handler) ListInterests(ctx context.Context, request generated.ListInterestsRequestObject) (generated.ListInterestsResponseObject, error) {
	if _, err := caller(ctx); err != nil {
		return nil, err
	}
	names, err := h.service.SearchInterests(ctx, deref(request.Params.Q))
	if err != nil {
		return nil, err
	}
	return generated.ListInterests200JSONResponse{Items: names}, nil
}

// uploadAvatar checks the permission before it reads the body, so that nobody
// can make the server receive a file they may not store.
func (h *Handler) uploadAvatar(ctx context.Context, actorID, userID uuid.UUID, body *multipart.Reader) (generated.AvatarUploadResponse, error) {
	if err := h.service.AuthorizeAvatar(ctx, actorID, userID); err != nil {
		return generated.AvatarUploadResponse{}, err
	}
	if body == nil {
		return generated.AvatarUploadResponse{}, apperr.Invalid(imagecheck.Field, "exactly one file is required")
	}
	raw, err := readFilePart(body)
	if err != nil {
		return generated.AvatarUploadResponse{}, err
	}
	uploaded, err := h.service.SetAvatar(ctx, actorID, userID, bytes.NewReader(raw))
	if err != nil {
		return generated.AvatarUploadResponse{}, err
	}
	return generated.AvatarUploadResponse{
		AvatarUrl: uploaded.URL, ContentType: uploaded.ContentType, FileSize: uploaded.Size,
	}, nil
}

// readFilePart reads the "file" part of an upload, up to one byte past the
// largest picture, so that imagecheck can tell a file that is too large.
func readFilePart(body *multipart.Reader) ([]byte, error) {
	for {
		part, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, apperr.Invalid(imagecheck.Field, "exactly one file is required")
		}
		if err != nil {
			return nil, uploadError(err)
		}
		if part.FormName() != imagecheck.Field {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(part, MaxAvatarSize+1))
		if err != nil {
			return nil, uploadError(err)
		}
		return raw, nil
	}
}

func uploadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.Invalid(imagecheck.Field, "must not be larger than 2 MiB")
	}
	return fmt.Errorf("iam: read upload: %w: %w", apperr.ErrValidation, err)
}
