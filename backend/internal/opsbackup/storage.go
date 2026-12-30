package opsbackup

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	checksumSHA256 = "sha256"
	checksumETag   = "etag"
)

// listStorage describes the stored files. Local files are read for their
// checksum, and copied into the archive if includeFiles; objects of an S3 bucket
// are only listed, with the ETag the service reports.
func listStorage(ctx context.Context, options storage.Options, includeFiles bool, w *writer) (listing storageManifest, err error) {
	listing = storageManifest{Driver: options.Driver, Checksum: checksumETag, Objects: []storageObject{}}
	if options.Driver == storage.DriverLocal {
		listing.Checksum = checksumSHA256
		// Opening the store would create the directory.
		if _, err = os.Stat(options.LocalDir); errors.Is(err, fs.ErrNotExist) {
			return listing, nil
		}
	}
	store, err := storage.New(options)
	if err != nil {
		return storageManifest{}, fmt.Errorf("open the storage: %w", err)
	}
	if closer, ok := store.(io.Closer); ok {
		defer func() { err = errors.Join(err, closer.Close()) }()
	}
	lister, ok := store.(storage.Lister)
	if !ok {
		return storageManifest{}, fmt.Errorf("the %s storage cannot list its files", options.Driver)
	}
	objects, err := lister.ListObjects(ctx)
	if err != nil {
		return storageManifest{}, fmt.Errorf("list the stored files: %w", err)
	}
	slices.SortFunc(objects, func(a, b storage.ListedObject) int { return strings.Compare(a.Key, b.Key) })

	for _, object := range objects {
		entry := storageObject{Key: object.Key, Size: object.Size, SHA256OrETag: object.ETag, ModifiedAt: object.ModifiedAt.UTC()}
		if options.Driver == storage.DriverLocal {
			err = readObject(ctx, store, &entry, includeFiles, w)
			if errors.Is(err, apperr.ErrNotFound) {
				// It was deleted since it was listed.
				continue
			}
			if err != nil {
				return storageManifest{}, fmt.Errorf("read the stored file %s: %w", object.Key, err)
			}
		}
		listing.Objects = append(listing.Objects, entry)
	}
	return listing, nil
}

// readObject completes entry with what reading the object tells.
func readObject(ctx context.Context, store storage.Store, entry *storageObject, include bool, w *writer) (err error) {
	content, info, err := store.Open(ctx, entry.Key)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, content.Close()) }()
	entry.ContentType, entry.ModifiedAt = info.ContentType, info.ModifiedAt

	if include {
		out, done, createErr := w.create(objectsPrefix + entry.Key)
		if createErr != nil {
			return createErr
		}
		if _, err = io.Copy(out, content); err != nil {
			return err
		}
		file := done()
		entry.Size, entry.SHA256OrETag = file.Size, file.SHA256
		return nil
	}
	sum := &checksum{ctx: ctx, hash: sha256.New()}
	if _, err = io.Copy(sum, content); err != nil {
		return err
	}
	entry.Size, entry.SHA256OrETag = sum.size, hex.EncodeToString(sum.hash.Sum(nil))
	return nil
}

// checkStorageDir refuses to replace files, without creating anything.
func checkStorageDir(dir string, objects []storageObject) (err error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, object := range objects {
		if _, err = root.Lstat(filepath.FromSlash(object.Key)); err == nil {
			return fmt.Errorf("%s in %s: %w; use --force to replace it", object.Key, dir, ErrExists)
		} else if !errors.Is(err, fs.ErrNotExist) {
			// A parent of the file is itself a file, or cannot be read.
			return fmt.Errorf("%s in %s: %w", object.Key, dir, err)
		}
	}
	return nil
}

// restoreStorage writes the files of the archive through the local driver, which
// checks their names again and cannot be led out of dir by a symbolic link.
func restoreStorage(ctx context.Context, a *archive, dir string, objects []storageObject) (err error) {
	// The store wants a secret to sign URLs with, which this one never does.
	unused := make([]byte, 32)
	if _, err = rand.Read(unused); err != nil {
		return err
	}
	store, err := storage.NewLocal(dir, hex.EncodeToString(unused))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	for _, object := range objects {
		if err = restoreObject(ctx, a, store, object); err != nil {
			return fmt.Errorf("restore the file %s: %w", object.Key, err)
		}
	}
	return nil
}

func restoreObject(ctx context.Context, a *archive, store *storage.LocalStore, object storageObject) (err error) {
	content, err := a.open(ctx, objectsPrefix+object.Key)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, content.Close()) }()
	_, err = store.Put(ctx, object.Key, content, object.Size, object.ContentType)
	return err
}
