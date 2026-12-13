package activity

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// AuthorizeFolderManage checks that actorID may manage activityID and that it
// is a live folder activity. Handlers call it before reading multipart uploads.
func (s *Service) AuthorizeFolderManage(ctx context.Context, actorID, activityID uuid.UUID) error {
	act, err := s.manageable(ctx, actorID, activityID)
	if err != nil {
		return fmt.Errorf("activity.AuthorizeFolderManage: %w", err)
	}
	if act.Kind != KindFolder {
		return fmt.Errorf("activity.AuthorizeFolderManage: not a folder: %w", apperr.ErrNotFound)
	}
	return nil
}

// ListFolderFiles returns all files of a folder activity in display order,
// each with a short-lived signed download URL.
func (s *Service) ListFolderFiles(ctx context.Context, userID, activityID uuid.UUID) ([]FolderFileItem, error) {
	act, _, err := s.View(ctx, userID, activityID)
	if err != nil {
		return nil, fmt.Errorf("activity.ListFolderFiles: %w", err)
	}
	if act.Kind != KindFolder {
		return nil, fmt.Errorf("activity.ListFolderFiles: not a folder: %w", apperr.ErrNotFound)
	}
	files, err := s.store.ListFolderFiles(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("activity.ListFolderFiles: %w", err)
	}
	signed, err := s.signFolderFiles(files)
	if err != nil {
		return nil, fmt.Errorf("activity.ListFolderFiles: %w", err)
	}
	return signed, nil
}

// AddFolderFiles uploads one or more files into a folder activity, enforcing
// the course max_upload_bytes per file as well as per-folder file count and
// total size caps. Any storage objects written before an error are cleaned up.
func (s *Service) AddFolderFiles(ctx context.Context, actorID, activityID uuid.UUID, inputs []NewFolderFile) ([]FolderFileItem, error) {
	if len(inputs) == 0 {
		return nil, apperr.Invalid("file", "at least one file is required")
	}
	if len(inputs) > MaxFolderUploadBatch {
		return nil, apperr.Invalid("file", fmt.Sprintf("at most %d files can be uploaded at once", MaxFolderUploadBatch))
	}

	act, err := s.manageable(ctx, actorID, activityID)
	if err != nil {
		return nil, fmt.Errorf("activity.AddFolderFiles: %w", err)
	}
	if act.Kind != KindFolder {
		return nil, fmt.Errorf("activity.AddFolderFiles: not a folder: %w", apperr.ErrNotFound)
	}

	courseLimit, err := s.courses.CourseMaxUploadBytes(ctx, act.CourseID)
	if err != nil {
		return nil, fmt.Errorf("activity.AddFolderFiles: %w", err)
	}
	perFileLimit := int64(MaxFileSize)
	if courseLimit > 0 && courseLimit < perFileLimit {
		perFileLimit = courseLimit
	}

	type prepared struct {
		id          uuid.UUID
		key         string
		filename    string
		contentType string
		size        int64
		content     io.Reader
	}

	batch := make([]prepared, len(inputs))
	var batchBytes int64
	for i, in := range inputs {
		name := storage.SanitizeFilename(in.FileName)
		switch {
		case name == "":
			return nil, apperr.Invalid("file", "needs a file name")
		case in.Size <= 0:
			return nil, apperr.Invalid("file", "is empty")
		case in.Size > MaxFileSize:
			return nil, apperr.Invalid("file", "must not be larger than 25 MiB")
		case in.Size > perFileLimit:
			return nil, apperr.Invalid("file", "is larger than this course allows")
		}
		batchBytes += in.Size
		if batchBytes > MaxFolderTotalBytes {
			return nil, apperr.Invalid("file", "folder exceeds the 100 MiB total size limit")
		}
		fileID, idErr := uuid.NewV7()
		if idErr != nil {
			return nil, fmt.Errorf("activity.AddFolderFiles: %w", idErr)
		}
		key := fmt.Sprintf("courses/%s/activities/%s/folder/%s", act.CourseID, act.ID, uuid.NewString())
		batch[i] = prepared{
			id:          fileID,
			key:         key,
			filename:    name,
			contentType: storage.ContentType(in.ContentType, name),
			size:        in.Size,
			content:     in.Content,
		}
	}

	// Fast pre-check before uploading bytes to object storage.
	existing, err := s.store.ListFolderFiles(ctx, act.ID)
	if err != nil {
		return nil, fmt.Errorf("activity.AddFolderFiles: %w", err)
	}
	if err = checkFolderQuota(existing, len(batch), batchBytes); err != nil {
		return nil, err
	}

	uploadedKeys := make([]string, 0, len(batch))
	cleanupUploaded := func() {
		for _, key := range uploadedKeys {
			s.deleteStorageKey(ctx, key)
		}
	}

	for _, item := range batch {
		if _, err = s.files.Put(ctx, item.key, item.content, item.size, item.contentType); err != nil {
			cleanupUploaded()
			return nil, fmt.Errorf("activity.AddFolderFiles: store: %w", err)
		}
		uploadedKeys = append(uploadedKeys, item.key)
	}

	created := make([]FolderFile, 0, len(batch))
	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockFolder(ctx, act.ID); txErr != nil {
			return txErr
		}
		if _, txErr := q.LockActivity(ctx, act.ID); txErr != nil {
			return txErr
		}
		current, txErr := q.ListFolderFiles(ctx, act.ID)
		if txErr != nil {
			return txErr
		}
		if txErr = checkFolderQuota(current, len(batch), batchBytes); txErr != nil {
			return txErr
		}
		for _, item := range batch {
			row, createErr := q.CreateFolderFile(ctx, FolderFile{
				ID:               item.id,
				ActivityID:       act.ID,
				StorageKey:       item.key,
				OriginalFilename: item.filename,
				ContentType:      item.contentType,
				SizeBytes:        item.size,
			})
			if createErr != nil {
				return createErr
			}
			created = append(created, row)
		}
		return nil
	})
	if err != nil {
		cleanupUploaded()
		return nil, fmt.Errorf("activity.AddFolderFiles: %w", err)
	}

	s.publish(ctx, ActivityUpdated{s.change(act, actorID)})
	signed, err := s.signFolderFiles(created)
	if err != nil {
		return nil, fmt.Errorf("activity.AddFolderFiles: %w", err)
	}
	return signed, nil
}

// DeleteFolderFile deletes one file from a folder activity, closes the position
// gap atomically, and removes the object from storage after the DB commit.
func (s *Service) DeleteFolderFile(ctx context.Context, actorID, activityID, fileID uuid.UUID) error {
	act, err := s.manageable(ctx, actorID, activityID)
	if err != nil {
		return fmt.Errorf("activity.DeleteFolderFile: %w", err)
	}
	if act.Kind != KindFolder {
		return fmt.Errorf("activity.DeleteFolderFile: not a folder: %w", apperr.ErrNotFound)
	}

	var removed FolderFile
	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockFolder(ctx, act.ID); txErr != nil {
			return txErr
		}
		if _, txErr := q.LockActivity(ctx, act.ID); txErr != nil {
			return txErr
		}
		var txErr error
		if removed, txErr = q.DeleteFolderFile(ctx, act.ID, fileID); txErr != nil {
			return txErr
		}
		return q.CloseFolderFileGap(ctx, act.ID, removed.Position)
	})
	if err != nil {
		return fmt.Errorf("activity.DeleteFolderFile: %w", err)
	}

	s.deleteStorageKey(ctx, removed.StorageKey)
	s.publish(ctx, ActivityUpdated{s.change(act, actorID)})
	return nil
}

// ReorderFolderFiles puts every file of a folder activity in the exact order
// given by fileIDs.
func (s *Service) ReorderFolderFiles(ctx context.Context, actorID, activityID uuid.UUID, fileIDs []uuid.UUID) ([]FolderFileItem, error) {
	act, err := s.manageable(ctx, actorID, activityID)
	if err != nil {
		return nil, fmt.Errorf("activity.ReorderFolderFiles: %w", err)
	}
	if act.Kind != KindFolder {
		return nil, fmt.Errorf("activity.ReorderFolderFiles: not a folder: %w", apperr.ErrNotFound)
	}

	var reordered []FolderFile
	err = s.store.InTx(ctx, func(q Querier) error {
		if txErr := q.LockFolder(ctx, act.ID); txErr != nil {
			return txErr
		}
		if _, txErr := q.LockActivity(ctx, act.ID); txErr != nil {
			return txErr
		}
		current, txErr := q.ListFolderFiles(ctx, act.ID)
		if txErr != nil {
			return txErr
		}
		if !isFolderFilePermutation(current, fileIDs) {
			return apperr.Invalid("file_ids", "must list every file of the folder exactly once")
		}
		if len(fileIDs) > 0 {
			if txErr = q.ReorderFolderFiles(ctx, act.ID, fileIDs); txErr != nil {
				return txErr
			}
		}
		reordered, txErr = q.ListFolderFiles(ctx, act.ID)
		return txErr
	})
	if err != nil {
		return nil, fmt.Errorf("activity.ReorderFolderFiles: %w", err)
	}

	s.publish(ctx, ActivityUpdated{s.change(act, actorID)})
	signed, err := s.signFolderFiles(reordered)
	if err != nil {
		return nil, fmt.Errorf("activity.ReorderFolderFiles: %w", err)
	}
	return signed, nil
}

// StreamFolderZip returns a streaming ZIP archive of every file in a folder
// activity. Entry names are strictly sanitized against zip-slip traversal and
// deduplicated case-insensitively; total streamed bytes are capped by
// MaxFolderTotalBytes. The caller closes Body.
func (s *Service) StreamFolderZip(ctx context.Context, userID, activityID uuid.UUID) (FolderZipStream, error) {
	act, _, err := s.View(ctx, userID, activityID)
	if err != nil {
		return FolderZipStream{}, fmt.Errorf("activity.StreamFolderZip: %w", err)
	}
	if act.Kind != KindFolder {
		return FolderZipStream{}, fmt.Errorf("activity.StreamFolderZip: not a folder: %w", apperr.ErrNotFound)
	}
	files, err := s.store.ListFolderFiles(ctx, act.ID)
	if err != nil {
		return FolderZipStream{}, fmt.Errorf("activity.StreamFolderZip: %w", err)
	}
	if len(files) == 0 {
		return FolderZipStream{}, apperr.Invalid("folder", "has no files to download")
	}

	var totalBytes int64
	for _, f := range files {
		totalBytes += f.SizeBytes
	}
	if totalBytes > MaxFolderTotalBytes {
		return FolderZipStream{}, apperr.Invalid("folder", "exceeds the maximum ZIP download size")
	}

	zipName := storage.SanitizeFilename(act.Title)
	if zipName == "" {
		zipName = "folder"
	}
	if !strings.HasSuffix(strings.ToLower(zipName), ".zip") {
		zipName += ".zip"
	}

	pr, pw := io.Pipe()
	go s.writeFolderZip(ctx, pw, files)
	return FolderZipStream{Body: pr, FileName: zipName}, nil
}

func (s *Service) writeFolderZip(ctx context.Context, pw *io.PipeWriter, files []FolderFile) {
	zw := zip.NewWriter(pw)
	used := make(map[string]int, len(files))
	var written int64

	fail := func(err error) {
		if closeErr := zw.Close(); closeErr != nil {
			s.logger.DebugContext(ctx, "close aborted zip writer", slog.Any("error", closeErr))
		}
		if pipeErr := pw.CloseWithError(err); pipeErr != nil {
			s.logger.DebugContext(ctx, "close zip pipe with error", slog.Any("error", pipeErr))
		}
	}

	for _, f := range files {
		if err := ctx.Err(); err != nil {
			fail(err)
			return
		}
		entryName := safeZipEntryName(f.OriginalFilename, used)
		obj, _, err := s.files.Open(ctx, f.StorageKey)
		if err != nil {
			fail(fmt.Errorf("activity.StreamFolderZip: open %s: %w", f.ID, err))
			return
		}

		header := &zip.FileHeader{
			Name:     entryName,
			Method:   zip.Deflate,
			Modified: f.CreatedAt.UTC(),
		}
		entryWriter, err := zw.CreateHeader(header)
		if err != nil {
			if closeErr := obj.Close(); closeErr != nil {
				s.logger.WarnContext(ctx, "close folder object", slog.Any("error", closeErr))
			}
			fail(err)
			return
		}

		remaining := MaxFolderTotalBytes - written
		n, copyErr := io.Copy(entryWriter, io.LimitReader(obj, remaining+1))
		closeErr := obj.Close()
		if copyErr != nil {
			fail(copyErr)
			return
		}
		if closeErr != nil {
			fail(closeErr)
			return
		}
		written += n
		if written > MaxFolderTotalBytes {
			fail(errors.New("activity.StreamFolderZip: archive exceeded size limit"))
			return
		}
	}

	if err := zw.Close(); err != nil {
		if pipeErr := pw.CloseWithError(err); pipeErr != nil {
			s.logger.DebugContext(ctx, "close zip pipe after writer error", slog.Any("error", pipeErr))
		}
		return
	}
	if err := pw.Close(); err != nil {
		s.logger.DebugContext(ctx, "close zip pipe", slog.Any("error", err))
	}
}

// safeZipEntryName guarantees a flat, traversal-free filename inside a ZIP
// archive and deduplicates colliding names case-insensitively.
func safeZipEntryName(raw string, used map[string]int) string {
	clean := storage.SanitizeFilename(raw)
	clean = strings.TrimLeft(clean, ".")
	clean = strings.TrimSpace(clean)
	if clean == "" || strings.ContainsAny(clean, `/\`) {
		clean = "file"
	}

	ext := path.Ext(clean)
	stem := strings.TrimSuffix(clean, ext)
	if stem == "" {
		stem = "file"
		ext = ""
	}

	candidate := stem + ext
	key := strings.ToLower(candidate)
	if used[key] == 0 {
		used[key] = 1
		return candidate
	}
	for n := used[key] + 1; ; n++ {
		candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		nextKey := strings.ToLower(candidate)
		if used[nextKey] == 0 {
			used[key] = n
			used[nextKey] = 1
			return candidate
		}
	}
}

func checkFolderQuota(existing []FolderFile, addCount int, addBytes int64) error {
	if len(existing)+addCount > MaxFolderFiles {
		return apperr.Invalid("file", fmt.Sprintf("a folder may hold at most %d files", MaxFolderFiles))
	}
	var currentBytes int64
	for _, f := range existing {
		currentBytes += f.SizeBytes
	}
	if currentBytes+addBytes > MaxFolderTotalBytes {
		return apperr.Invalid("file", "folder exceeds the 100 MiB total size limit")
	}
	return nil
}

func isFolderFilePermutation(files []FolderFile, ids []uuid.UUID) bool {
	if len(files) != len(ids) {
		return false
	}
	remaining := make(map[uuid.UUID]bool, len(files))
	for _, f := range files {
		remaining[f.ID] = true
	}
	for _, id := range ids {
		if !remaining[id] {
			return false
		}
		delete(remaining, id)
	}
	return true
}

func (s *Service) signFolderFiles(files []FolderFile) ([]FolderFileItem, error) {
	expiresAt := s.now().Add(DownloadTTL).UTC()
	out := make([]FolderFileItem, len(files))
	for i, f := range files {
		url, err := s.files.SignDownloadURL(f.StorageKey, f.OriginalFilename, DownloadTTL)
		if err != nil {
			return nil, err
		}
		out[i] = FolderFileItem{
			FolderFile:        f,
			DownloadURL:       url,
			DownloadExpiresAt: expiresAt,
		}
	}
	return out, nil
}

func (s *Service) deleteStorageKey(ctx context.Context, key string) {
	if key == "" || s.files == nil {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := s.files.Delete(cleanupCtx, key); err != nil {
		s.logger.WarnContext(ctx, "remove unused activity file", slog.String("storage_key", key), slog.Any("error", err))
	}
}

func visibleChapters(chapters []BookChapter, canManage bool) []BookChapter {
	if canManage {
		return chapters
	}
	return slices.DeleteFunc(slices.Clone(chapters), func(ch BookChapter) bool {
		return ch.Hidden
	})
}
