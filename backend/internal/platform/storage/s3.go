package storage

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// DefaultS3Region is used when no S3 region is specified.
	DefaultS3Region = "us-east-1"
	// ProbeTimeout bounds S3 connectivity and read/write verification probes.
	ProbeTimeout = 5 * time.Second

	maxBucketLen      = 63
	maxRegionLen      = 64
	maxEndpointLen    = 512
	maxPrefixLen      = 256
	maxAccessKeyLen   = 256
	maxSecretKeyLen   = 1024
	defaultMaxRetries = 2
)

var (
	bucketPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	regionPattern = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
)

// S3Options configures an S3-compatible object store such as AWS S3, MinIO,
// Cloudflare R2, or DigitalOcean Spaces.
type S3Options struct {
	// Endpoint is empty for standard AWS S3 and the service URL (http/https)
	// for compatible stores such as MinIO, Cloudflare R2, or DigitalOcean Spaces.
	Endpoint string
	// Region defaults to DefaultS3Region ("us-east-1") when empty.
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	// Prefix is an optional slash-separated folder prefix inside the bucket.
	Prefix         string
	ForcePathStyle bool
	// HTTPClient optionally overrides the underlying HTTP client (mainly for tests).
	HTTPClient *http.Client
}

// S3ErrorKind classifies S3 connectivity and permission failures into safe,
// machine-readable categories that never expose credentials.
type S3ErrorKind string

const (
	S3ErrorTimeout       S3ErrorKind = "timeout"
	S3ErrorAuthFailed    S3ErrorKind = "auth_failed"
	S3ErrorBucketMissing S3ErrorKind = "bucket_missing"
	S3ErrorNotWritable   S3ErrorKind = "not_writable"
	S3ErrorUnreachable   S3ErrorKind = "unreachable"
	S3ErrorFailed        S3ErrorKind = "failed"
)

// S3ProbeError describes why S3Store.Probe failed without leaking secrets.
type S3ProbeError struct {
	Kind    S3ErrorKind
	Message string
	Err     error
}

func (e *S3ProbeError) Error() string {
	return "storage.Probe: " + e.Message
}

func (e *S3ProbeError) Unwrap() error {
	return e.Err
}

// NormalizePrefix validates and normalizes an optional bucket key prefix.
// Leading and trailing slashes are removed; traversal segments ("..", "."),
// empty segments ("a//b"), dot-prefixed segments, spaces, and control
// characters are rejected.
func NormalizePrefix(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	cleaned := strings.Trim(trimmed, "/")
	if cleaned == "" {
		return "", nil
	}
	if len(cleaned) > maxPrefixLen {
		return "", apperr.Invalid("prefix", "must be at most 256 characters")
	}
	for segment := range strings.SplitSeq(cleaned, "/") {
		if len(segment) > maxSegmentLen || !keySegment.MatchString(segment) {
			return "", apperr.Invalid("prefix", "must contain slash-separated alphanumeric segments without traversal")
		}
	}
	return cleaned, nil
}

// ValidateS3Endpoint checks that endpoint is empty or an http(s) URL without
// credentials, query string, or fragment, and returns its trimmed form without
// trailing slashes.
func ValidateS3Endpoint(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > maxEndpointLen {
		return "", apperr.Invalid("endpoint", "must be at most 512 characters")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", apperr.Invalid("endpoint", "must be an http or https URL without credentials or query parameters")
	}
	return strings.TrimRight(trimmed, "/"), nil
}

// S3Store keeps objects in an S3-compatible object store. Its signed URLs are
// SigV4 presigned GET URLs served directly by the object store, so it does not
// implement SelfServed.
type S3Store struct {
	client    *s3.Client
	presigner *s3.PresignClient
	bucket    string
	prefix    string
	now       func() time.Time
}

var (
	_ Store       = (*S3Store)(nil)
	_ RangeOpener = (*S3Store)(nil)
)

// NewS3 validates opts and creates an S3-compatible Store. It does not perform
// network calls; call Probe to verify bucket reachability and permissions.
func NewS3(opts S3Options) (*S3Store, error) {
	bucket := strings.TrimSpace(opts.Bucket)
	if bucket == "" || len(bucket) > maxBucketLen || !bucketPattern.MatchString(bucket) || strings.Contains(bucket, "..") {
		return nil, fmt.Errorf("storage.NewS3: %w", apperr.Invalid("bucket", "must be 1-63 valid bucket characters"))
	}

	region := strings.TrimSpace(opts.Region)
	if region == "" {
		region = DefaultS3Region
	}
	if len(region) > maxRegionLen || !regionPattern.MatchString(region) {
		return nil, fmt.Errorf("storage.NewS3: %w", apperr.Invalid("region", "must be 1-64 letters, digits, or hyphens"))
	}

	endpoint, err := ValidateS3Endpoint(opts.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("storage.NewS3: %w", err)
	}

	accessKeyID := strings.TrimSpace(opts.AccessKeyID)
	if accessKeyID == "" || len(accessKeyID) > maxAccessKeyLen || hasControlRune(accessKeyID) {
		return nil, fmt.Errorf("storage.NewS3: %w", apperr.Invalid("access_key_id", "is required"))
	}

	secretAccessKey := opts.SecretAccessKey
	if secretAccessKey == "" || len(secretAccessKey) > maxSecretKeyLen || strings.ContainsRune(secretAccessKey, 0) {
		return nil, fmt.Errorf("storage.NewS3: %w", apperr.Invalid("secret_access_key", "is required"))
	}

	prefix, err := NormalizePrefix(opts.Prefix)
	if err != nil {
		return nil, fmt.Errorf("storage.NewS3: %w", err)
	}

	awsCfg := aws.Config{
		Region:           region,
		Credentials:      credentials.NewStaticCredentialsProvider(accessKeyID, secretAccessKey, ""),
		RetryMaxAttempts: defaultMaxRetries,
	}
	if opts.HTTPClient != nil {
		awsCfg.HTTPClient = opts.HTTPClient
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
		o.UsePathStyle = opts.ForcePathStyle
		// Avoid trailing CRC32 chunked checksums that break Cloudflare R2,
		// MinIO, and DigitalOcean Spaces while remaining AWS S3 compliant.
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})

	return &S3Store{
		client:    client,
		presigner: s3.NewPresignClient(client),
		bucket:    bucket,
		prefix:    prefix,
		now:       time.Now,
	}, nil
}

func (s *S3Store) objectKey(key string) string {
	if s.prefix == "" {
		return key
	}
	return s.prefix + "/" + key
}

// ListObjects implements Lister via paginated ListObjectsV2 calls.
func (s *S3Store) ListObjects(ctx context.Context) ([]ListedObject, error) {
	input := &s3.ListObjectsV2Input{Bucket: aws.String(s.bucket)}
	prefixWithSlash := ""
	if s.prefix != "" {
		prefixWithSlash = s.prefix + "/"
		input.Prefix = aws.String(prefixWithSlash)
	}
	paginator := s3.NewListObjectsV2Paginator(s.client, input)
	var objects []ListedObject
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("storage.ListObjects: %w", err)
		}
		for _, obj := range page.Contents {
			if obj.Key == nil {
				continue
			}
			key := strings.TrimPrefix(*obj.Key, prefixWithSlash)
			if key == "" || ValidateKey(key) != nil {
				continue
			}
			var size int64
			if obj.Size != nil {
				size = *obj.Size
			}
			var mod time.Time
			if obj.LastModified != nil {
				mod = obj.LastModified.UTC()
			}
			objects = append(objects, ListedObject{
				Key:        key,
				Size:       size,
				ModifiedAt: mod,
				ETag:       strings.Trim(aws.ToString(obj.ETag), `"`),
			})
		}
	}
	return objects, nil
}

// Put implements Store. It validates key and exact size before completing the
// upload, so mismatched lengths never publish an object.
func (s *S3Store) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (ObjectInfo, error) {
	if err := ValidateKey(key); err != nil {
		return ObjectInfo{}, err
	}
	if size < 0 {
		return ObjectInfo{}, apperr.Invalid("size", "must not be negative")
	}
	if err := ctx.Err(); err != nil {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", err)
	}
	if contentType == "" {
		contentType = defaultContentType
	}

	fullKey := s.objectKey(key)

	if size == 0 {
		// Verify there are no trailing bytes on a zero-length upload.
		var extra [1]byte
		n, readErr := r.Read(extra[:])
		if n > 0 {
			return ObjectInfo{}, apperr.Invalid("size", "does not match the content")
		}
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return ObjectInfo{}, fmt.Errorf("storage.Put: %w", readErr)
		}
		_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
			Bucket:        &s.bucket,
			Key:           &fullKey,
			Body:          bytes.NewReader(nil),
			ContentLength: aws.Int64(0),
			ContentType:   &contentType,
		})
		if err != nil {
			return ObjectInfo{}, fmt.Errorf("storage.Put: %w", err)
		}
		return ObjectInfo{Key: key, Size: 0, ContentType: contentType, ModifiedAt: s.now().UTC()}, nil
	}

	exact := &exactSizeReader{r: contextReader{ctx: ctx, r: r}, expected: size}
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        &s.bucket,
		Key:           &fullKey,
		Body:          exact,
		ContentLength: aws.Int64(size),
		ContentType:   &contentType,
	},
		s3.WithAPIOptions(v4.SwapComputePayloadSHA256ForUnsignedPayloadMiddleware),
		func(o *s3.Options) {
			// Streaming bodies cannot be rewound safely on retry.
			o.RetryMaxAttempts = 1
		},
	)
	if exact.err != nil {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", exact.err)
	}
	if err != nil {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", err)
	}
	if !exact.verified || exact.read != size {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", apperr.Invalid("size", "does not match the content"))
	}

	return ObjectInfo{Key: key, Size: size, ContentType: contentType, ModifiedAt: s.now().UTC()}, nil
}

// Open implements Store. Missing keys return apperr.ErrNotFound.
func (s *S3Store) Open(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) {
	if err := ValidateKey(key); err != nil {
		return nil, ObjectInfo{}, err
	}
	if err := ctx.Err(); err != nil {
		return nil, ObjectInfo{}, fmt.Errorf("storage.Open: %w", err)
	}

	fullKey := s.objectKey(key)
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: &s.bucket,
		Key:    &fullKey,
	})
	if err != nil {
		if isS3NotFound(err) {
			return nil, ObjectInfo{}, fmt.Errorf("storage.Open: %w", apperr.ErrNotFound)
		}
		return nil, ObjectInfo{}, fmt.Errorf("storage.Open: %w", err)
	}

	ct := aws.ToString(out.ContentType)
	if ct == "" {
		ct = defaultContentType
	}
	modified := aws.ToTime(out.LastModified)
	if !modified.IsZero() {
		modified = modified.UTC()
	}

	return out.Body, ObjectInfo{
		Key:         key,
		Size:        aws.ToInt64(out.ContentLength),
		ContentType: ct,
		ModifiedAt:  modified,
	}, nil
}

// OpenRange implements RangeOpener.
func (s *S3Store) OpenRange(ctx context.Context, key string, offset int64) (io.ReadCloser, error) {
	if err := ValidateKey(key); err != nil {
		return nil, err
	}
	if offset < 0 {
		return nil, apperr.Invalid("offset", "must not be negative")
	}
	fullKey := s.objectKey(key)
	input := &s3.GetObjectInput{Bucket: &s.bucket, Key: &fullKey}
	if offset > 0 {
		input.Range = aws.String(fmt.Sprintf("bytes=%d-", offset))
	}
	out, err := s.client.GetObject(ctx, input)
	if err != nil {
		if isS3NotFound(err) {
			return nil, fmt.Errorf("storage.OpenRange: %w", apperr.ErrNotFound)
		}
		return nil, fmt.Errorf("storage.OpenRange: %w", err)
	}
	return out.Body, nil
}

// Delete implements Store. Deleting a missing object succeeds.
func (s *S3Store) Delete(ctx context.Context, key string) error {
	if err := ValidateKey(key); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("storage.Delete: %w", err)
	}

	fullKey := s.objectKey(key)
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: &s.bucket,
		Key:    &fullKey,
	})
	if err != nil && !isS3NotFound(err) {
		return fmt.Errorf("storage.Delete: %w", err)
	}
	return nil
}

// SignDownloadURL implements Store. It returns an S3 SigV4 presigned GET URL
// with an attachment Content-Disposition header for filename.
func (s *S3Store) SignDownloadURL(key, filename string, ttl time.Duration) (string, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	if ttl < time.Second || ttl > MaxURLTTL {
		return "", apperr.Invalid("ttl", "must be between one second and one day")
	}

	fullKey := s.objectKey(key)
	disposition := ContentDisposition(filename)
	presigned, err := s.presigner.PresignGetObject(context.Background(), &s3.GetObjectInput{
		Bucket:                     &s.bucket,
		Key:                        &fullKey,
		ResponseContentDisposition: &disposition,
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("storage.SignDownloadURL: %w", err)
	}
	return presigned.URL, nil
}

// HealthCheck performs a lightweight HeadBucket check suitable for readiness
// probes without writing or deleting objects.
func (s *S3Store) HealthCheck(ctx context.Context) error {
	checkCtx := ctx
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > ProbeTimeout {
		var cancel context.CancelFunc
		checkCtx, cancel = context.WithTimeout(ctx, ProbeTimeout)
		defer cancel()
	}
	noRetry := func(o *s3.Options) {
		o.RetryMaxAttempts = 1
	}
	if _, err := s.client.HeadBucket(checkCtx, &s3.HeadBucketInput{Bucket: &s.bucket}, noRetry); err != nil {
		return classifyS3ProbeError("head_bucket", err)
	}
	return nil
}

// Probe verifies bucket access and write+delete permissions within ProbeTimeout
// (5 seconds) by checking the bucket with HeadBucket, writing a tiny temporary
// probe object, and immediately deleting it.
func (s *S3Store) Probe(ctx context.Context) error {
	probeCtx := ctx
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > ProbeTimeout {
		var cancel context.CancelFunc
		probeCtx, cancel = context.WithTimeout(ctx, ProbeTimeout)
		defer cancel()
	}

	noRetry := func(o *s3.Options) {
		o.RetryMaxAttempts = 1
	}

	if _, err := s.client.HeadBucket(probeCtx, &s3.HeadBucketInput{Bucket: &s.bucket}, noRetry); err != nil {
		return classifyS3ProbeError("head_bucket", err)
	}

	// Dot-prefixed bookkeeping keys are reserved by ValidateKey and never
	// collide with application objects.
	probeKey := ".elgo-probe-" + uuid.NewString()
	if s.prefix != "" {
		probeKey = s.prefix + "/" + probeKey
	}

	payload := []byte("ok")
	contentType := "text/plain"
	if _, err := s.client.PutObject(probeCtx, &s3.PutObjectInput{
		Bucket:        &s.bucket,
		Key:           &probeKey,
		Body:          bytes.NewReader(payload),
		ContentLength: aws.Int64(int64(len(payload))),
		ContentType:   &contentType,
	}, noRetry); err != nil {
		return classifyS3ProbeError("put_object", err)
	}

	if _, err := s.client.DeleteObject(probeCtx, &s3.DeleteObjectInput{
		Bucket: &s.bucket,
		Key:    &probeKey,
	}, noRetry); err != nil {
		return classifyS3ProbeError("delete_object", err)
	}

	return nil
}

// exactSizeReader ensures r yields exactly expected bytes, recording the exact
// error if the stream is shorter, longer, or fails mid-read.
type exactSizeReader struct {
	r        io.Reader
	expected int64
	read     int64
	verified bool
	err      error
}

func (e *exactSizeReader) Read(p []byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	if e.verified {
		return 0, io.EOF
	}

	remaining := e.expected - e.read
	if remaining == 0 {
		return 0, e.verifyEOF()
	}

	buf := p
	if int64(len(buf)) > remaining {
		buf = buf[:remaining]
	}

	n, err := e.r.Read(buf)
	e.read += int64(n)

	if errors.Is(err, io.EOF) {
		if e.read != e.expected {
			e.err = apperr.Invalid("size", "does not match the content")
			return 0, e.err
		}
		e.verified = true
		return n, io.EOF
	}
	if err != nil {
		e.err = err
		return 0, err
	}
	if e.read == e.expected {
		if verifyErr := e.verifyEOF(); !errors.Is(verifyErr, io.EOF) {
			return 0, verifyErr
		}
		return n, io.EOF
	}
	return n, nil
}

func (e *exactSizeReader) verifyEOF() error {
	var extra [1]byte
	n, err := e.r.Read(extra[:])
	if n > 0 {
		e.err = apperr.Invalid("size", "does not match the content")
		return e.err
	}
	if err != nil && !errors.Is(err, io.EOF) {
		e.err = err
		return err
	}
	e.verified = true
	return io.EOF
}

func isS3NotFound(err error) bool {
	var noSuchKey *s3types.NoSuchKey
	if errors.As(err, &noSuchKey) {
		return true
	}
	var notFound *s3types.NotFound
	if errors.As(err, &notFound) {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchKey", "NotFound", "404":
			return true
		}
	}
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	return false
}

func classifyS3ProbeError(operation string, err error) *S3ProbeError {
	if errors.Is(err, context.DeadlineExceeded) {
		return &S3ProbeError{Kind: S3ErrorTimeout, Message: "S3 did not answer within 5 seconds", Err: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &S3ProbeError{Kind: S3ErrorTimeout, Message: "S3 did not answer within 5 seconds", Err: err}
	}

	var apiErr smithy.APIError
	apiCode := ""
	if errors.As(err, &apiErr) {
		apiCode = apiErr.ErrorCode()
	}

	var respErr *smithyhttp.ResponseError
	statusCode := 0
	if errors.As(err, &respErr) {
		statusCode = respErr.HTTPStatusCode()
	}

	switch apiCode {
	case "NoSuchBucket":
		return &S3ProbeError{Kind: S3ErrorBucketMissing, Message: "the S3 bucket does not exist", Err: err}
	case "InvalidAccessKeyId", "SignatureDoesNotMatch", "InvalidToken", "ExpiredToken", "InvalidClientTokenId", "AuthFailure":
		return &S3ProbeError{Kind: S3ErrorAuthFailed, Message: "S3 rejected the access key or secret key", Err: err}
	case "AccessDenied":
		if operation == "put_object" || operation == "delete_object" {
			return &S3ProbeError{Kind: S3ErrorNotWritable, Message: "S3 credentials cannot write or delete objects in this bucket", Err: err}
		}
		return &S3ProbeError{Kind: S3ErrorAuthFailed, Message: "S3 denied access to this bucket", Err: err}
	}

	switch statusCode {
	case http.StatusNotFound:
		if operation == "head_bucket" {
			return &S3ProbeError{Kind: S3ErrorBucketMissing, Message: "the S3 bucket does not exist", Err: err}
		}
	case http.StatusUnauthorized:
		return &S3ProbeError{Kind: S3ErrorAuthFailed, Message: "S3 rejected the access key or secret key", Err: err}
	case http.StatusForbidden:
		if operation == "put_object" || operation == "delete_object" {
			return &S3ProbeError{Kind: S3ErrorNotWritable, Message: "S3 credentials cannot write or delete objects in this bucket", Err: err}
		}
		return &S3ProbeError{Kind: S3ErrorAuthFailed, Message: "S3 denied access to this bucket", Err: err}
	}

	var certErr x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	if errors.As(err, &certErr) || errors.As(err, &hostErr) {
		return &S3ProbeError{Kind: S3ErrorFailed, Message: "TLS certificate verification failed for the S3 endpoint", Err: err}
	}

	var opErr *net.OpError
	var dnsErr *net.DNSError
	var urlErr *url.Error
	if errors.As(err, &opErr) || errors.As(err, &dnsErr) || (errors.As(err, &urlErr) && statusCode == 0) {
		return &S3ProbeError{Kind: S3ErrorUnreachable, Message: "S3 endpoint is not reachable", Err: err}
	}

	return &S3ProbeError{Kind: S3ErrorFailed, Message: "S3 request failed", Err: err}
}

func hasControlRune(s string) bool {
	for _, r := range s {
		if r < 32 || r == 127 {
			return true
		}
	}
	return false
}
