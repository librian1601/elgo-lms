package scorm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// TransferData holds one SCORM package row (including settings) and its stored
// files manifest without any learner attempts or CMI entries.
type TransferData struct {
	Package Package
	Files   pkgzip.StoredFiles
}

// ExportInTx reads the current package metadata and files map of activityID inside tx.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (TransferData, error) {
	q := r.queries.WithTx(tx)
	row, err := q.GetScormPackage(ctx, activityID)
	if err != nil {
		return TransferData{}, translate("ExportInTx", err)
	}
	pkg, err := packageOf(row)
	if err != nil {
		return TransferData{}, err
	}
	rawFiles, err := q.GetScormPackageFiles(ctx, activityID)
	if err != nil {
		return TransferData{}, translate("ExportInTx", err)
	}
	files, err := decode[pkgzip.StoredFiles]("ExportInTx", rawFiles)
	if err != nil {
		return TransferData{}, err
	}
	return TransferData{Package: pkg, Files: files}, nil
}

// CreatePackageInTx inserts a SCORM package revision row inside tx.
func (r *Repository) CreatePackageInTx(ctx context.Context, tx pgx.Tx, p Package, files pkgzip.StoredFiles) error {
	t := &txRepo{reader: reader{queries: r.queries.WithTx(tx)}, tx: tx, activities: r.activities}
	return t.CreatePackage(ctx, p, files)
}

func validateSettingsForTransfer(s Settings) (Settings, error) {
	if s.MaxScore <= 0 {
		s.MaxScore = defaultMaxScore
	}
	if s.GradingMethod == "" {
		s.GradingMethod = GradingHighest
	}
	return Settings{MaxScore: defaultMaxScore, GradingMethod: GradingHighest}.apply(Changes{
		MaxScore:      &s.MaxScore,
		MaxAttempts:   Optional[int32]{Set: true, Value: s.MaxAttempts},
		GradingMethod: &s.GradingMethod,
		PassingScore:  Optional[float64]{Set: true, Value: s.PassingScore},
		OpenAt:        Optional[time.Time]{Set: true, Value: s.OpenAt},
		CloseAt:       Optional[time.Time]{Set: true, Value: s.CloseAt},
	})
}

// StoreCopiedPackage copies every extracted file of src under a fresh revision
// prefix for targetCourseID/targetActivityID.
func (s *Service) StoreCopiedPackage(
	ctx context.Context,
	actorID, targetCourseID, targetActivityID uuid.UUID,
	src TransferData,
) (Package, pkgzip.StoredFiles, []string, error) {
	settings, err := validateSettingsForTransfer(src.Package.Settings)
	if err != nil {
		return Package{}, nil, nil, err
	}
	revisionID, err := uuid.NewV7()
	if err != nil {
		return Package{}, nil, nil, fmt.Errorf("scorm.StoreCopiedPackage: %w", err)
	}
	prefix := pkgzip.RevisionPrefix(targetCourseID, targetActivityID, revisionID)
	copiedFiles, writtenKeys, err := pkgzip.CopyStoredFiles(ctx, s.files, src.Files, prefix)
	if err != nil {
		return Package{}, nil, writtenKeys, fmt.Errorf("scorm.StoreCopiedPackage: %w", err)
	}
	pkg := src.Package
	pkg.ActivityID = targetActivityID
	pkg.RevisionID = revisionID
	pkg.StoragePrefix = prefix
	pkg.FileCount = int32(len(copiedFiles)) // #nosec G115 -- bounded by Limits.MaxEntries
	pkg.TotalBytes = copiedFiles.TotalBytes()
	pkg.Settings = settings
	pkg.UploadedBy = &actorID
	return pkg, copiedFiles, writtenKeys, nil
}

// StoreValidatedZipForTransfer validates upload through the full M7-03 SCORM
// ZIP + imsmanifest.xml pipeline and writes its extracted files under a fresh
// revision prefix.
func (s *Service) StoreValidatedZipForTransfer(
	ctx context.Context,
	actorID, targetCourseID, targetActivityID uuid.UUID,
	rawSettings Settings,
	upload Upload,
) (Package, pkgzip.StoredFiles, []string, error) {
	settings, err := validateSettingsForTransfer(rawSettings)
	if err != nil {
		return Package{}, nil, nil, err
	}
	filename := storage.SanitizeFilename(upload.Filename)
	if !strings.HasSuffix(strings.ToLower(filename), ".zip") {
		return Package{}, nil, nil, pkgzip.Err(pkgzip.CodeInvalidZip, "must be a .zip file")
	}
	archive, err := pkgzip.Open(upload.Content, upload.Size, pkgzip.DefaultLimits(MaxPackageBytes))
	if err != nil {
		return Package{}, nil, nil, err
	}
	manifest, err := imsmanifest.ReadSCORM(archive)
	if err != nil {
		return Package{}, nil, nil, err
	}
	revisionID, err := uuid.NewV7()
	if err != nil {
		return Package{}, nil, nil, fmt.Errorf("scorm.StoreValidatedZipForTransfer: %w", err)
	}
	prefix := pkgzip.RevisionPrefix(targetCourseID, targetActivityID, revisionID)
	files, err := archive.Store(ctx, s.files, prefix)
	if err != nil {
		return Package{}, nil, files.Keys(), fmt.Errorf("scorm.StoreValidatedZipForTransfer: %w", err)
	}
	pkg := Package{
		ActivityID:    targetActivityID,
		RevisionID:    revisionID,
		Version:       manifest.Version,
		Filename:      filename,
		Size:          upload.Size,
		FileCount:     int32(len(files)), // #nosec G115 -- bounded by Limits.MaxEntries
		TotalBytes:    files.TotalBytes(),
		ManifestTitle: manifest.Title,
		Items:         manifest.Items,
		DefaultSCO:    imsmanifest.SCOs(manifest.Items)[0].ID,
		StoragePrefix: prefix,
		Settings:      settings,
		UploadedBy:    &actorID,
	}
	return pkg, files, files.Keys(), nil
}

// AnnounceTransferred publishes ScormCreated after commit so the gradebook
// provisions its grade item.
func (s *Service) AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings Settings) {
	s.publish(ctx, ScormCreated{
		CourseID:   courseID,
		ActivityID: activityID,
		Title:      title,
		MaxScore:   settings.MaxScore,
		OccurredAt: s.now(),
	})
}
