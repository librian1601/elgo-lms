package installer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	maxPayloadBytes = 64 << 10
	// maxLogoBytes is the 2 MiB of the theme's logo validation; a larger file
	// is refused before it is read completely.
	maxLogoBytes = 2 << 20

	formPayload = "payload"
	formLogo    = "logo"
)

// Handler implements the generated installer server.
type Handler struct {
	service *Service
}

var _ installapi.StrictServerInterface = (*Handler)(nil)

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// GetInstallStatus implements installapi.StrictServerInterface.
func (h *Handler) GetInstallStatus(context.Context, installapi.GetInstallStatusRequestObject) (installapi.GetInstallStatusResponseObject, error) {
	return installapi.GetInstallStatus200JSONResponse(h.service.Status()), nil
}

// VerifySetupToken implements installapi.StrictServerInterface. The token was
// checked by requireToken before the request got here.
func (h *Handler) VerifySetupToken(context.Context, installapi.VerifySetupTokenRequestObject) (installapi.VerifySetupTokenResponseObject, error) {
	return installapi.VerifySetupToken200JSONResponse{Valid: true}, nil
}

// GetInstallHostProfile implements installapi.StrictServerInterface. The token
// was verified by requireToken and Cache-Control: no-store was set by
// noStoreHeaders before the request reached the handler.
func (h *Handler) GetInstallHostProfile(context.Context, installapi.GetInstallHostProfileRequestObject) (installapi.GetInstallHostProfileResponseObject, error) {
	return installapi.GetInstallHostProfile200JSONResponse(h.service.HostProfile()), nil
}

// TestInstallConnections implements installapi.StrictServerInterface.
func (h *Handler) TestInstallConnections(ctx context.Context, request installapi.TestInstallConnectionsRequestObject) (installapi.TestInstallConnectionsResponseObject, error) {
	if request.Body == nil {
		return nil, apperr.Invalid("body", "is required")
	}
	return installapi.TestInstallConnections200JSONResponse(h.service.TestConnections(ctx, *request.Body)), nil
}

// CompleteInstall implements installapi.StrictServerInterface.
func (h *Handler) CompleteInstall(ctx context.Context, request installapi.CompleteInstallRequestObject) (installapi.CompleteInstallResponseObject, error) {
	payload, logo, err := readCompleteForm(request.Body)
	if err != nil {
		return nil, err
	}
	result, err := h.service.Complete(ctx, payload, logo)
	if err != nil {
		return nil, err
	}
	return installapi.CompleteInstall200JSONResponse{
		Installed: true,
		Admin: installapi.InstallAdminAccount{
			Id:       result.Admin.ID,
			Email:    result.Admin.Email,
			Username: result.Admin.Username,
		},
		DeploymentArtifacts: result.DeploymentArtifacts,
	}, nil
}

// readCompleteForm streams the multipart form without spooling it to disk: one
// JSON payload and at most one logo.
func readCompleteForm(form *multipart.Reader) (installapi.InstallCompletePayload, []byte, error) {
	var payload installapi.InstallCompletePayload
	if form == nil {
		return payload, nil, apperr.Invalid(formPayload, "is required")
	}
	var logo []byte
	seen := map[string]bool{}
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return payload, nil, formError(formPayload, err)
		}
		name := part.FormName()
		switch {
		case name != formPayload && name != formLogo:
			err = apperr.Invalid("form", "has a field other than payload and logo")
		case seen[name]:
			err = apperr.Invalid(name, "must be sent once")
		case name == formPayload:
			err = decodePayload(part, &payload)
		default:
			logo, err = readLogo(part)
		}
		seen[name] = true
		if closeErr := part.Close(); err == nil && closeErr != nil {
			err = formError(name, closeErr)
		}
		if err != nil {
			return payload, nil, err
		}
	}
	if !seen[formPayload] {
		return payload, nil, apperr.Invalid(formPayload, "is required")
	}
	return payload, logo, nil
}

func decodePayload(r io.Reader, payload *installapi.InstallCompletePayload) error {
	raw, err := io.ReadAll(io.LimitReader(r, maxPayloadBytes+1))
	if err != nil {
		return formError(formPayload, err)
	}
	if len(raw) > maxPayloadBytes {
		return apperr.Invalid(formPayload, "must be at most 64 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(payload); err != nil {
		if errors.Is(err, openapi_types.ErrValidationEmail) {
			return apperr.Invalid("admin.email", "must be a valid email address")
		}
		return apperr.Invalid(formPayload, "must be JSON matching InstallCompletePayload")
	}
	return nil
}

// readLogo returns nil when the form names no file, as an empty file input does.
func readLogo(part *multipart.Part) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(part, maxLogoBytes+1))
	if err != nil {
		return nil, formError(formLogo, err)
	}
	if len(raw) > maxLogoBytes {
		return nil, apperr.Invalid(formLogo, "must not be larger than 2 MiB")
	}
	if len(raw) == 0 && part.FileName() == "" {
		return nil, nil
	}
	return raw, nil
}

func formError(field string, err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.Invalid(field, "the request is too large")
	}
	return fmt.Errorf("installer: read form: %w: %w", apperr.ErrValidation, err)
}
