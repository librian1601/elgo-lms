package api

import (
	"context"
	"fmt"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// downloadHandler serves the signed URLs of a self-served store. There is no
// session: whoever was allowed to read the file was given a signature.
type downloadHandler struct {
	// files is nil when the object store serves its own URLs.
	files storage.SelfServed
}

// DownloadFile implements generated.StrictServerInterface.
func (h downloadHandler) DownloadFile(ctx context.Context, request generated.DownloadFileRequestObject) (generated.DownloadFileResponseObject, error) {
	if h.files == nil {
		return nil, apperr.ErrNotFound
	}
	params := request.Params
	if !h.files.VerifyDownloadURL(params.Key, params.Filename, params.Expires, params.Signature) {
		return nil, fmt.Errorf("api.DownloadFile: invalid or expired signature: %w", apperr.ErrForbidden)
	}
	// The response writer closes the file after copying it.
	content, info, err := h.files.Open(ctx, params.Key)
	if err != nil {
		return nil, fmt.Errorf("api.DownloadFile: %w", err)
	}

	disposition := storage.ContentDisposition(params.Filename)
	// The content is whatever a user uploaded: never sniff, render or cache it.
	cache, policy, sniffing := "private, no-store", "default-src 'none'; sandbox", "nosniff"
	return generated.DownloadFile200AsteriskResponse{
		Body: content, ContentType: info.ContentType, ContentLength: info.Size,
		Headers: generated.DownloadFile200ResponseHeaders{
			ContentDisposition: &disposition, CacheControl: &cache,
			ContentSecurityPolicy: &policy, XContentTypeOptions: &sniffing,
		},
	}, nil
}
