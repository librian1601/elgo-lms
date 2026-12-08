package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// S3Options configures an S3-compatible object store such as AWS S3, MinIO or
// Cloudflare R2. Credentials are to come from the usual AWS_* variables.
type S3Options struct {
	Bucket string
	Region string
	// Endpoint is empty for AWS and the service URL for compatible stores.
	Endpoint string
}

// ErrS3Unavailable reports that the S3 driver has not been written yet.
var ErrS3Unavailable = errors.New("storage: the s3 driver is not implemented yet; use STORAGE_DRIVER=local")

// S3Store is the place for the S3 driver. Its signed URLs will be presigned URLs
// of the object store, so it is deliberately not SelfServed and callers need no
// change. Until then it cannot be constructed.
type S3Store struct{}

var _ Store = (*S3Store)(nil)

// NewS3 fails, so that a server configured for S3 stops at startup instead of
// losing uploads later.
func NewS3(S3Options) (*S3Store, error) {
	return nil, ErrS3Unavailable
}

// Put implements Store.
func (*S3Store) Put(context.Context, string, io.Reader, int64, string) (ObjectInfo, error) {
	return ObjectInfo{}, ErrS3Unavailable
}

// Open implements Store.
func (*S3Store) Open(context.Context, string) (io.ReadCloser, ObjectInfo, error) {
	return nil, ObjectInfo{}, ErrS3Unavailable
}

// Delete implements Store.
func (*S3Store) Delete(context.Context, string) error {
	return ErrS3Unavailable
}

// SignDownloadURL implements Store.
func (*S3Store) SignDownloadURL(string, string, time.Duration) (string, error) {
	return "", ErrS3Unavailable
}
