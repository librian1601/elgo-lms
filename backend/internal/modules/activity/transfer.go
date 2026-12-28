package activity

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// OwnedDetail carries the activity-module-owned detail tables for one activity.
type OwnedDetail struct {
	Resource     *Resource
	Page         *Page
	TextMedia    *TextMedia
	FolderFiles  []FolderFile
	BookChapters []BookChapter
}

// ListCourseMediaInTx lists every inline course media record of courseID inside tx.
func (r *Repository) ListCourseMediaInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) ([]CourseMedia, error) {
	rows, err := sqlcdb.New(tx).ListCourseMediaForTransfer(ctx, courseID)
	if err != nil {
		return nil, translate("ListCourseMediaInTx", err)
	}
	out := make([]CourseMedia, len(rows))
	for i, row := range rows {
		out[i] = CourseMedia(row)
	}
	return out, nil
}

// CreateCourseMediaInTx inserts one inline course media record inside tx.
func (r *Repository) CreateCourseMediaInTx(ctx context.Context, tx pgx.Tx, media CourseMedia) (CourseMedia, error) {
	return r.inTx(tx).CreateCourseMedia(ctx, media)
}

// ListCourseActivitiesInTx lists all live activities of courseID inside tx.
func (r *Repository) ListCourseActivitiesInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) ([]Activity, error) {
	return r.inTx(tx).ListCourseActivities(ctx, courseID)
}

// ExportOwnedDetailInTx loads detail rows owned by modules/activity for act.
func (r *Repository) ExportOwnedDetailInTx(ctx context.Context, tx pgx.Tx, act Activity) (OwnedDetail, error) {
	q := r.inTx(tx)
	var out OwnedDetail
	switch act.Kind {
	case KindResource:
		res, err := q.GetResource(ctx, act.ID)
		if err != nil {
			return OwnedDetail{}, err
		}
		out.Resource = &res
	case KindPage:
		pg, err := q.GetPage(ctx, act.ID)
		if err != nil {
			return OwnedDetail{}, err
		}
		out.Page = &pg
	case KindTextMedia:
		tm, err := q.GetTextMedia(ctx, act.ID)
		if err != nil {
			return OwnedDetail{}, err
		}
		out.TextMedia = &tm
	case KindFolder:
		files, err := q.ListFolderFiles(ctx, act.ID)
		if err != nil {
			return OwnedDetail{}, err
		}
		out.FolderFiles = files
	case KindBook:
		chapters, err := q.ListBookChapters(ctx, act.ID)
		if err != nil {
			return OwnedDetail{}, err
		}
		out.BookChapters = chapters
	}
	return out, nil
}

// CreateOwnedDetailInTx validates, sanitizes, and inserts activity-owned detail
// rows (resource, page, text_media, folder files, book chapters) inside tx.
func (r *Repository) CreateOwnedDetailInTx(ctx context.Context, tx pgx.Tx, act Activity, detail OwnedDetail) error {
	q := r.inTx(tx)
	switch act.Kind {
	case KindResource:
		if detail.Resource == nil {
			return apperr.Invalid("resource", "missing resource detail")
		}
		res := *detail.Resource
		res.ActivityID = act.ID
		switch res.Type {
		case ResourceURL:
			link, err := externalURL(valueOr(res.ExternalURL, ""))
			if err != nil {
				return err
			}
			res.ExternalURL = &link
			res.StorageKey, res.FileName, res.MimeType, res.FileSize = nil, nil, nil, nil
		case ResourceFile:
			if res.StorageKey == nil || *res.StorageKey == "" || res.FileName == nil || *res.FileName == "" {
				return apperr.Invalid("resource", "missing file metadata")
			}
			res.ExternalURL = nil
		default:
			return apperr.Invalid("resource_type", "must be file or url")
		}
		if _, err := q.CreateResource(ctx, res); err != nil {
			return fmt.Errorf("activity.CreateOwnedDetailInTx: %w", err)
		}
	case KindPage:
		if detail.Page == nil {
			return apperr.Invalid("page", "missing page detail")
		}
		normalized, err := normalizePage(Page{
			ActivityID: act.ID,
			Format:     detail.Page.Format,
			Body:       detail.Page.Body,
		})
		if err != nil {
			return err
		}
		if _, err = q.CreatePage(ctx, normalized); err != nil {
			return fmt.Errorf("activity.CreateOwnedDetailInTx: %w", err)
		}
	case KindTextMedia:
		if detail.TextMedia == nil {
			return apperr.Invalid("text_media", "missing text_media detail")
		}
		if err := prose("body", detail.TextMedia.ContentHTML, maxBodyLen); err != nil {
			return err
		}
		if _, err := q.CreateTextMedia(ctx, TextMedia{
			ActivityID:  act.ID,
			ContentHTML: sanitize.HTML(detail.TextMedia.ContentHTML),
		}); err != nil {
			return fmt.Errorf("activity.CreateOwnedDetailInTx: %w", err)
		}
	case KindFolder:
		for _, f := range detail.FolderFiles {
			id, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("activity.CreateOwnedDetailInTx: %w", err)
			}
			if _, err = q.CreateFolderFile(ctx, FolderFile{
				ID:               id,
				ActivityID:       act.ID,
				StorageKey:       f.StorageKey,
				OriginalFilename: f.OriginalFilename,
				ContentType:      f.ContentType,
				SizeBytes:        f.SizeBytes,
			}); err != nil {
				return fmt.Errorf("activity.CreateOwnedDetailInTx: %w", err)
			}
		}
	case KindBook:
		for _, ch := range detail.BookChapters {
			id, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("activity.CreateOwnedDetailInTx: %w", err)
			}
			normalized, err := normalizeBookChapter(BookChapter{
				ID:           id,
				ActivityID:   act.ID,
				Title:        ch.Title,
				ContentHTML:  ch.ContentHTML,
				IsSubchapter: ch.IsSubchapter,
				Hidden:       ch.Hidden,
			})
			if err != nil {
				return err
			}
			if _, err = q.CreateBookChapter(ctx, normalized); err != nil {
				return fmt.Errorf("activity.CreateOwnedDetailInTx: %w", err)
			}
		}
	}
	return nil
}
