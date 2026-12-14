package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	dirPerm            = 0o750
	filePerm           = 0o640
	defaultContentType = "application/octet-stream"
)

// LocalStore keeps objects as files below one directory. All access goes through
// os.Root, so neither a crafted key nor a symlink can reach outside of it. Next
// to each object a dot file records its content type.
type LocalStore struct {
	root   *os.Root
	signer signer
	now    func() time.Time
}

var _ SelfServed = (*LocalStore)(nil)

type objectMeta struct {
	ContentType string `json:"content_type"`
}

// NewLocal creates dir if needed and returns a store on it.
func NewLocal(dir, signingSecret string) (*LocalStore, error) {
	signing, err := newSigner(signingSecret)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, fmt.Errorf("storage.NewLocal: directory is required: %w", apperr.ErrValidation)
	}
	if err = os.MkdirAll(dir, dirPerm); err != nil {
		return nil, fmt.Errorf("storage.NewLocal: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("storage.NewLocal: %w", err)
	}
	return &LocalStore{root: root, signer: signing, now: time.Now}, nil
}

// Close releases the directory handle.
func (s *LocalStore) Close() error {
	if err := s.root.Close(); err != nil {
		return fmt.Errorf("storage.Close: %w", err)
	}
	return nil
}

// HealthCheck verifies that the storage root directory remains accessible.
func (s *LocalStore) HealthCheck(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("storage.LocalStore.HealthCheck: %w", err)
	}
	info, err := s.root.Stat(".")
	if err != nil {
		return fmt.Errorf("storage.LocalStore.HealthCheck: %w", err)
	}
	if !info.IsDir() {
		return errors.New("storage.LocalStore.HealthCheck: root is not a directory")
	}
	return nil
}

func metaPath(key string) string {
	return path.Join(path.Dir(key), "."+path.Base(key)+".meta")
}

// Put implements Store. The object appears atomically: it is written to a
// temporary file and renamed into place.
func (s *LocalStore) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (info ObjectInfo, err error) {
	if err = ValidateKey(key); err != nil {
		return ObjectInfo{}, err
	}
	if size < 0 {
		return ObjectInfo{}, apperr.Invalid("size", "must not be negative")
	}
	if contentType == "" {
		contentType = defaultContentType
	}
	dir := path.Dir(key)
	if err = s.root.MkdirAll(dir, dirPerm); err != nil {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", err)
	}

	meta, err := json.Marshal(objectMeta{ContentType: contentType})
	if err != nil {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", err)
	}
	dataTemp := path.Join(dir, ".tmp-"+uuid.NewString())
	metaTemp := path.Join(dir, ".tmp-"+uuid.NewString())
	defer func() {
		// After a successful rename there is nothing left to remove.
		err = errors.Join(err, s.remove(dataTemp), s.remove(metaTemp))
	}()

	if err = s.writeNew(ctx, dataTemp, r, size); err != nil {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", err)
	}
	if err = s.root.WriteFile(metaTemp, meta, filePerm); err != nil {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", err)
	}
	// The metadata goes first: the rename of the data is what publishes the object.
	if err = s.root.Rename(metaTemp, metaPath(key)); err != nil {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", err)
	}
	if err = s.root.Rename(dataTemp, key); err != nil {
		return ObjectInfo{}, fmt.Errorf("storage.Put: %w", err)
	}
	return ObjectInfo{Key: key, Size: size, ContentType: contentType, ModifiedAt: s.now().UTC()}, nil
}

// writeNew copies exactly size bytes of r into a new, synced file.
func (s *LocalStore) writeNew(ctx context.Context, name string, r io.Reader, size int64) (err error) {
	file, err := s.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, filePerm)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	// One byte more than announced reveals a longer input.
	written, err := io.Copy(file, io.LimitReader(contextReader{ctx: ctx, r: r}, size+1))
	if err != nil {
		return err
	}
	if written != size {
		return apperr.Invalid("size", "does not match the content")
	}
	return file.Sync()
}

// contextReader stops a copy once the caller has given up.
type contextReader struct {
	ctx context.Context //nolint:containedctx // lives only for one copy
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// Open implements Store.
func (s *LocalStore) Open(ctx context.Context, key string) (io.ReadCloser, ObjectInfo, error) {
	if err := ValidateKey(key); err != nil {
		return nil, ObjectInfo{}, err
	}
	if err := ctx.Err(); err != nil {
		return nil, ObjectInfo{}, fmt.Errorf("storage.Open: %w", err)
	}
	stat, err := s.stat(key)
	if err != nil {
		return nil, ObjectInfo{}, fmt.Errorf("storage.Open: %w", err)
	}
	info := ObjectInfo{
		Key: key, Size: stat.Size(), ContentType: defaultContentType, ModifiedAt: stat.ModTime().UTC(),
	}
	raw, err := s.root.ReadFile(metaPath(key))
	switch {
	case err == nil:
		var meta objectMeta
		if err = json.Unmarshal(raw, &meta); err != nil {
			return nil, ObjectInfo{}, fmt.Errorf("storage.Open: %w", err)
		}
		info.ContentType = meta.ContentType
	case !errors.Is(err, fs.ErrNotExist):
		return nil, ObjectInfo{}, fmt.Errorf("storage.Open: %w", err)
	}

	file, err := s.root.Open(key)
	if err != nil {
		return nil, ObjectInfo{}, fmt.Errorf("storage.Open: %w", err)
	}
	return file, info, nil
}

// stat describes an object; directories and missing files are not objects.
func (s *LocalStore) stat(key string) (fs.FileInfo, error) {
	stat, err := s.root.Stat(key)
	// ENOTDIR: a parent of the key is a file.
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, apperr.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() {
		return nil, apperr.ErrNotFound
	}
	return stat, nil
}

// Delete implements Store.
func (s *LocalStore) Delete(ctx context.Context, key string) error {
	if err := ValidateKey(key); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("storage.Delete: %w", err)
	}
	_, err := s.stat(key)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("storage.Delete: %w", err)
	}
	if err = errors.Join(s.remove(key), s.remove(metaPath(key))); err != nil {
		return fmt.Errorf("storage.Delete: %w", err)
	}
	return nil
}

func (s *LocalStore) remove(name string) error {
	if err := s.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// SignDownloadURL implements Store. It does not check that the object exists.
func (s *LocalStore) SignDownloadURL(key, filename string, ttl time.Duration) (string, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	if ttl < time.Second || ttl > MaxURLTTL {
		return "", apperr.Invalid("ttl", "must be between one second and one day")
	}
	name := SanitizeFilename(filename)
	if name == "" {
		name = fallbackFilename
	}
	return s.signer.downloadURL(key, name, s.now().Add(ttl)), nil
}

// VerifyDownloadURL reports whether the parameters were signed by this store and
// have not expired.
func (s *LocalStore) VerifyDownloadURL(key, filename string, expires int64, signature string) bool {
	return ValidateKey(key) == nil && s.signer.verify(key, filename, expires, signature, s.now())
}

// ListObjects implements Lister, returning every stored object under the local
// root while skipping internal dot-files (.meta, .tmp-*).
func (s *LocalStore) ListObjects(ctx context.Context) ([]ListedObject, error) {
	var objects []ListedObject
	err := fs.WalkDir(s.root.FS(), ".", func(p string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return walkErr
		}
		if p == "." {
			return nil
		}
		base := path.Base(p)
		if strings.HasPrefix(base, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			if errors.Is(statErr, fs.ErrNotExist) {
				return nil
			}
			return statErr
		}
		if keyErr := ValidateKey(p); keyErr != nil {
			// Skip stray files in the storage directory that are not valid object keys.
			return nil //nolint:nilerr // intentionally ignore non-object entries while walking
		}
		objects = append(objects, ListedObject{
			Key:        p,
			Size:       info.Size(),
			ModifiedAt: info.ModTime().UTC(),
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("storage.ListObjects: %w", err)
	}
	return objects, nil
}
