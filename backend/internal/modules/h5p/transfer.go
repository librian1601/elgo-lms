package h5p

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// TransferData holds one H5P package row (including window & h5p_meta_json)
// and its stored files manifest without any learner results.
type TransferData struct {
	Package Package
	Files   pkgzip.StoredFiles
}

// ExportInTx reads the current package metadata and files map of activityID inside tx.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (TransferData, error) {
	q := r.queries.WithTx(tx)
	row, err := q.GetH5pPackage(ctx, activityID)
	if err != nil {
		return TransferData{}, translate("ExportInTx", err)
	}
	pkg, err := packageOf(row)
	if err != nil {
		return TransferData{}, err
	}
	rawFiles, err := q.GetH5pPackageFiles(ctx, activityID)
	if err != nil {
		return TransferData{}, translate("ExportInTx", err)
	}
	files, err := decode[pkgzip.StoredFiles]("ExportInTx", rawFiles)
	if err != nil {
		return TransferData{}, err
	}
	return TransferData{Package: pkg, Files: files}, nil
}

// CreatePackageInTx inserts an H5P package revision row inside tx.
func (r *Repository) CreatePackageInTx(ctx context.Context, tx pgx.Tx, p Package, files pkgzip.StoredFiles) error {
	t := &txRepo{queries: r.queries.WithTx(tx), tx: tx, activities: r.activities}
	return t.CreatePackage(ctx, p, files)
}

func validateWindowForTransfer(w Window) (Window, error) {
	return Window{}.apply(Changes{
		OpenAt:  Optional[time.Time]{Set: true, Value: w.OpenAt},
		CloseAt: Optional[time.Time]{Set: true, Value: w.CloseAt},
	})
}

// StoreCopiedPackage copies every extracted file of src under a fresh revision
// prefix for targetCourseID/targetActivityID.
func (s *Service) StoreCopiedPackage(
	ctx context.Context,
	actorID, targetCourseID, targetActivityID uuid.UUID,
	src TransferData,
) (Package, pkgzip.StoredFiles, []string, error) {
	window, err := validateWindowForTransfer(src.Package.Window)
	if err != nil {
		return Package{}, nil, nil, err
	}
	revisionID, err := uuid.NewV7()
	if err != nil {
		return Package{}, nil, nil, fmt.Errorf("h5p.StoreCopiedPackage: %w", err)
	}
	prefix := pkgzip.RevisionPrefix(targetCourseID, targetActivityID, revisionID)
	copiedFiles, writtenKeys, err := pkgzip.CopyStoredFiles(ctx, s.files, src.Files, prefix)
	if err != nil {
		return Package{}, nil, writtenKeys, fmt.Errorf("h5p.StoreCopiedPackage: %w", err)
	}
	pkg := src.Package
	pkg.ActivityID = targetActivityID
	pkg.RevisionID = revisionID
	pkg.StoragePrefix = prefix
	pkg.FileCount = int32(len(copiedFiles)) // #nosec G115 -- bounded by Limits.MaxEntries
	pkg.TotalBytes = copiedFiles.TotalBytes()
	pkg.Window = window
	pkg.UploadedBy = &actorID
	return pkg, copiedFiles, writtenKeys, nil
}

// StoreValidatedZipForTransfer validates upload through the full M7-03 H5P
// ZIP + h5p.json + library dependency pipeline and writes its player files
// under a fresh revision prefix.
func (s *Service) StoreValidatedZipForTransfer(
	ctx context.Context,
	actorID, targetCourseID, targetActivityID uuid.UUID,
	rawWindow Window,
	upload Upload,
) (Package, pkgzip.StoredFiles, []string, error) {
	window, err := validateWindowForTransfer(rawWindow)
	if err != nil {
		return Package{}, nil, nil, err
	}
	filename := storage.SanitizeFilename(upload.Filename)
	if !strings.HasSuffix(strings.ToLower(filename), ".h5p") {
		return Package{}, nil, nil, pkgzip.Err(pkgzip.CodeNotH5P, "must be an .h5p file")
	}
	archive, err := pkgzip.Open(upload.Content, upload.Size, limits(MaxPackageBytes))
	if err != nil {
		return Package{}, nil, nil, err
	}
	described, err := readManifest(archive)
	if err != nil {
		return Package{}, nil, nil, err
	}
	kept, err := described.playerFiles(archive)
	if err != nil {
		return Package{}, nil, nil, err
	}
	revisionID, err := uuid.NewV7()
	if err != nil {
		return Package{}, nil, nil, fmt.Errorf("h5p.StoreValidatedZipForTransfer: %w", err)
	}
	prefix := pkgzip.RevisionPrefix(targetCourseID, targetActivityID, revisionID)
	files, err := kept.Store(ctx, s.files, prefix)
	if err != nil {
		return Package{}, nil, files.Keys(), fmt.Errorf("h5p.StoreValidatedZipForTransfer: %w", err)
	}
	pkg := Package{
		ActivityID:         targetActivityID,
		RevisionID:         revisionID,
		Filename:           filename,
		Size:               upload.Size,
		FileCount:          int32(len(files)), // #nosec G115 -- bounded by Limits.MaxEntries
		TotalBytes:         files.TotalBytes(),
		Title:              described.title,
		MainLibrary:        described.mainLibrary,
		MainLibraryVersion: described.mainVersion,
		Libraries:          described.libraries,
		Meta:               described.meta,
		StoragePrefix:      prefix,
		Window:             window,
		UploadedBy:         &actorID,
	}
	return pkg, files, files.Keys(), nil
}
