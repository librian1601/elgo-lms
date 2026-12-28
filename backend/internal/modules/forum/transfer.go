package forum

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
)

// ExportInTx loads one forum's settings inside tx without any threads or posts.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (Settings, error) {
	return queries{q: sqlcdb.New(tx)}.GetSettings(ctx, activityID)
}

// ImportInTx validates and creates forum settings for targetActivityID inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, settings Settings) (Settings, error) {
	if settings.Type == "" {
		settings.Type = TypeGeneral
	}
	if err := validType(settings.Type); err != nil {
		return Settings{}, err
	}
	allowThreads := settings.AllowStudentThreads
	if settings.Type == TypeAnnouncements {
		allowThreads = false
	}
	row, err := sqlcdb.New(tx).CreateForumSettings(ctx, sqlcdb.CreateForumSettingsParams{
		ActivityID:          targetActivityID,
		ForumType:           settings.Type,
		AllowStudentThreads: allowThreads,
	})
	if err != nil {
		return Settings{}, translate("ImportInTx", err)
	}
	return Settings{
		ActivityID:          row.ActivityID,
		Type:                row.ForumType,
		AllowStudentThreads: row.AllowStudentThreads,
		CreatedAt:           row.CreatedAt,
		UpdatedAt:           row.UpdatedAt,
	}, nil
}
