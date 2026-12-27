package pkgzip

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// storeWorkers bounds the files of one package written at the same time.
const storeWorkers = 8

// StoredFile is a package file in the object store.
type StoredFile struct {
	Key         string `json:"key"`
	Size        int64  `json:"size"`
	ContentType string `json:"type"`
}

// StoredFiles maps the path inside the package to the stored file. It is what a
// module keeps in its files_json column.
type StoredFiles map[string]StoredFile

// Keys returns the object keys of the files.
func (f StoredFiles) Keys() []string {
	keys := make([]string, 0, len(f))
	for _, file := range f {
		keys = append(keys, file.Key)
	}
	return keys
}

// TotalBytes returns the size of the files together.
func (f StoredFiles) TotalBytes() int64 {
	var total int64
	for _, file := range f {
		total += file.Size
	}
	return total
}

// RevisionPrefix returns the storage prefix of one revision of a package.
// Every upload gets a revision of its own, so replacing a package never
// overwrites files that are being read.
func RevisionPrefix(courseID, activityID, revisionID uuid.UUID) string {
	return fmt.Sprintf("courses/%s/packages/%s/%s", courseID, activityID, revisionID)
}

// Store writes the web content of the archive below prefix. Object keys are
// numbered: file names of a package may hold spaces or any script, which keys
// may not. On error it returns the files that may have been written, for the
// caller to delete.
func (a *Archive) Store(ctx context.Context, files storage.Store, prefix string) (StoredFiles, error) {
	stored := make(StoredFiles)
	jobs := make([]File, 0, len(a.files))
	for _, file := range a.files {
		if file.ContentType == "" {
			continue
		}
		key := fmt.Sprintf("%s/%05d%s", prefix, len(jobs)+1, strings.ToLower(path.Ext(file.Path)))
		stored[file.Path] = StoredFile{Key: key, Size: file.Size, ContentType: file.ContentType}
		jobs = append(jobs, file)
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	queue := make(chan File)
	var workers sync.WaitGroup
	for range min(storeWorkers, len(jobs)) {
		workers.Go(func() {
			for file := range queue {
				if err := put(ctx, files, file, stored[file.Path]); err != nil {
					cancel(err)
				}
			}
		})
	}
feed:
	for _, file := range jobs {
		select {
		case queue <- file:
		case <-ctx.Done():
			break feed
		}
	}
	close(queue)
	workers.Wait()
	if err := context.Cause(ctx); err != nil {
		return stored, fmt.Errorf("pkgzip.Store: %w", err)
	}
	return stored, nil
}

func put(ctx context.Context, files storage.Store, file File, target StoredFile) (err error) {
	if err = ctx.Err(); err != nil {
		return err
	}
	content, err := file.Open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, content.Close()) }()
	_, err = files.Put(ctx, target.Key, content, target.Size, target.ContentType)
	return err
}

// Remove deletes the objects under keys. It goes on after a failure and
// returns the errors together; what is left is for the orphan cleanup.
func Remove(ctx context.Context, files storage.Store, keys []string) error {
	queue := make(chan string)
	failures := make([]error, min(storeWorkers, len(keys)))
	var workers sync.WaitGroup
	for i := range failures {
		workers.Go(func() {
			for key := range queue {
				if err := files.Delete(ctx, key); err != nil && failures[i] == nil {
					failures[i] = fmt.Errorf("pkgzip.Remove: %w", err)
				}
			}
		})
	}
	for _, key := range keys {
		queue <- key
	}
	close(queue)
	workers.Wait()
	return errors.Join(failures...)
}
