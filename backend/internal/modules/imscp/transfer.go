package imscp

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// TransferData holds one IMSCP package row and its stored file manifest.
type TransferData struct {
	Package Package
	Files   pkgzip.StoredFiles
}

// ExportInTx reads the current package metadata and files map of activityID inside tx.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (TransferData, error) {
	q := r.queries.WithTx(tx)
	row, err := q.GetImscpPackage(ctx, activityID)
	if err != nil {
		return TransferData{}, translate("ExportInTx", err)
	}
	toc, err := decode[[]imsmanifest.Item]("ExportInTx", row.TocJson)
	if err != nil {
		return TransferData{}, err
	}
	rawFiles, err := q.GetImscpPackageFiles(ctx, activityID)
	if err != nil {
		return TransferData{}, translate("ExportInTx", err)
	}
	files, err := decode[pkgzip.StoredFiles]("ExportInTx", rawFiles)
	if err != nil {
		return TransferData{}, err
	}
	return TransferData{
		Package: Package{
			ActivityID: row.ActivityID, RevisionID: row.RevisionID, Filename: row.PackageFilename, Size: row.PackageSize,
			FileCount: row.FileCount, TotalBytes: row.TotalExtractedBytes, ManifestTitle: row.ManifestTitle, TOC: toc,
			Entry: row.DefaultEntryPath, StoragePrefix: row.StoragePrefix, UploadedBy: row.UploadedBy,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		},
		Files: files,
	}, nil
}

// CreatePackageInTx inserts a package revision row inside tx.
func (r *Repository) CreatePackageInTx(ctx context.Context, tx pgx.Tx, p Package, files pkgzip.StoredFiles) error {
	t := &txRepo{tx: tx, queries: r.queries.WithTx(tx), activities: r.activities}
	_, err := t.CreatePackage(ctx, p, files)
	return err
}

// StoreCopiedPackage copies every extracted file of src under a fresh revision
// prefix for targetCourseID/targetActivityID. Returns the keys written so
// callers can clean up on failure.
func (s *Service) StoreCopiedPackage(
	ctx context.Context,
	actorID, targetCourseID, targetActivityID uuid.UUID,
	src TransferData,
) (Package, pkgzip.StoredFiles, []string, error) {
	revisionID, err := uuid.NewV7()
	if err != nil {
		return Package{}, nil, nil, fmt.Errorf("imscp.StoreCopiedPackage: %w", err)
	}
	prefix := pkgzip.RevisionPrefix(targetCourseID, targetActivityID, revisionID)
	copiedFiles, writtenKeys, err := pkgzip.CopyStoredFiles(ctx, s.files, src.Files, prefix)
	if err != nil {
		return Package{}, nil, writtenKeys, fmt.Errorf("imscp.StoreCopiedPackage: %w", err)
	}
	pkg := src.Package
	pkg.ActivityID = targetActivityID
	pkg.RevisionID = revisionID
	pkg.StoragePrefix = prefix
	pkg.FileCount = int32(len(copiedFiles)) // #nosec G115 -- bounded by Limits.MaxEntries
	pkg.TotalBytes = copiedFiles.TotalBytes()
	pkg.UploadedBy = &actorID
	return pkg, copiedFiles, writtenKeys, nil
}

// StoreValidatedZipForTransfer validates upload through the full M7-03 IMSCP
// ZIP + imsmanifest.xml pipeline and writes its extracted files under a fresh
// revision prefix.
func (s *Service) StoreValidatedZipForTransfer(
	ctx context.Context,
	actorID, targetCourseID, targetActivityID uuid.UUID,
	upload Upload,
) (Package, pkgzip.StoredFiles, []string, error) {
	filename := storage.SanitizeFilename(upload.Filename)
	if !strings.EqualFold(extensionOf(filename), ".zip") {
		return Package{}, nil, nil, pkgzip.Err(pkgzip.CodeInvalidZip, "must be a .zip file")
	}
	archive, err := pkgzip.Open(upload.Content, upload.Size, pkgzip.DefaultLimits(MaxPackageBytes))
	if err != nil {
		return Package{}, nil, nil, err
	}
	manifest, err := imsmanifest.Read(archive)
	if err != nil {
		return Package{}, nil, nil, err
	}
	revisionID, err := uuid.NewV7()
	if err != nil {
		return Package{}, nil, nil, fmt.Errorf("imscp.StoreValidatedZipForTransfer: %w", err)
	}
	prefix := pkgzip.RevisionPrefix(targetCourseID, targetActivityID, revisionID)
	files, err := archive.Store(ctx, s.files, prefix)
	if err != nil {
		return Package{}, nil, files.Keys(), fmt.Errorf("imscp.StoreValidatedZipForTransfer: %w", err)
	}
	pkg := Package{
		ActivityID:    targetActivityID,
		RevisionID:    revisionID,
		Filename:      filename,
		Size:          upload.Size,
		FileCount:     int32(len(files)), // #nosec G115 -- bounded by Limits.MaxEntries
		TotalBytes:    files.TotalBytes(),
		ManifestTitle: manifest.Title,
		TOC:           manifest.Items,
		Entry:         manifest.Entry,
		StoragePrefix: prefix,
		UploadedBy:    &actorID,
	}
	return pkg, files, files.Keys(), nil
}
