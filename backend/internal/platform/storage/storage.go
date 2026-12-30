// Package storage keeps uploaded files behind one interface, so that modules do
// not care whether the bytes are on a local disk or in an object store.
package storage

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Drivers selectable with STORAGE_DRIVER.
const (
	DriverLocal = "local"
	DriverS3    = "s3"
)

// DownloadPath is the route that serves the signed URLs of self-served drivers.
const DownloadPath = "/api/v1/storage/download"

const (
	maxKeyLen     = 512
	maxSegmentLen = 200
	// MaxURLTTL bounds how long a signed URL can be made to live.
	MaxURLTTL = 24 * time.Hour
)

// ObjectInfo describes a stored object.
type ObjectInfo struct {
	Key         string
	Size        int64
	ContentType string
	ModifiedAt  time.Time
}

// Store keeps objects under slash-separated keys; see ValidateKey. Missing
// objects are reported as apperr.ErrNotFound and unusable keys as
// apperr.ErrValidation. Implementations are safe for concurrent use.
type Store interface {
	// Put stores exactly size bytes of r, replacing any object under key. On
	// error nothing is stored and an existing object is left as it was.
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (ObjectInfo, error)
	// Open returns the content of an object. The caller closes the reader.
	Open(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error)
	// Delete removes an object. Deleting a missing object succeeds.
	Delete(ctx context.Context, key string) error
	// SignDownloadURL returns a URL that lets its holder download the object
	// under the name filename, without other credentials, for at most ttl. A
	// URL starting with "/" is relative to the API server.
	SignDownloadURL(key string, filename string, ttl time.Duration) (string, error)
}

// ListedObject describes one object key returned during a storage scan.
type ListedObject struct {
	Key        string
	Size       int64
	ModifiedAt time.Time
	// ETag is the version an object store reports for the content, without
	// quotes. The local driver has none.
	ETag string
}

// Lister is implemented by stores that support enumerating stored object keys
// for background maintenance such as orphan cleanup.
type Lister interface {
	ListObjects(ctx context.Context) ([]ListedObject, error)
}

// SelfServed is a Store whose signed URLs point back at this server, which then
// has to verify them. Object stores that serve their own URLs do not need it.
type SelfServed interface {
	Store
	VerifyDownloadURL(key, filename string, expires int64, signature string) bool
}

// RangeOpener is implemented by stores whose Open returns a stream that cannot
// seek. The others return an io.Seeker.
type RangeOpener interface {
	// OpenRange returns the content of an object from offset to its end.
	OpenRange(ctx context.Context, key string, offset int64) (io.ReadCloser, error)
}

// HealthChecker is implemented by storage drivers that support lightweight
// readiness verification (without writing probe objects on every scrape).
type HealthChecker interface {
	HealthCheck(ctx context.Context) error
}

// Options selects and configures a driver.
type Options struct {
	Driver string
	// LocalDir is the root directory of the local driver.
	LocalDir string
	// SigningSecret signs the download URLs of the local driver.
	SigningSecret string
	S3            S3Options
}

// New creates the configured Store.
func New(options Options) (Store, error) {
	switch options.Driver {
	case DriverLocal:
		return NewLocal(options.LocalDir, options.SigningSecret)
	case DriverS3:
		return NewS3(options.S3)
	default:
		return nil, fmt.Errorf("storage.New: unknown driver %q: %w", options.Driver, apperr.ErrValidation)
	}
}

// A segment cannot start with a dot, which excludes "." and ".." and leaves
// such names free for the drivers' own bookkeeping files.
var keySegment = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*$`)

// ValidateKey accepts relative slash-separated paths of plain ASCII names. Keys
// that could leave the storage root are rejected rather than cleaned up.
func ValidateKey(key string) error {
	if len(key) > maxKeyLen {
		return apperr.Invalid("key", "is too long")
	}
	for segment := range strings.SplitSeq(key, "/") {
		if len(segment) > maxSegmentLen || !keySegment.MatchString(segment) {
			return apperr.Invalid("key", "is not a valid object key")
		}
	}
	return nil
}
