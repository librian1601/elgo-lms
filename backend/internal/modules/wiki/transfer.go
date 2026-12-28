package wiki

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ExportInTx loads one wiki's settings inside tx without learner page history.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (Settings, error) {
	return reader{queries: r.queries.WithTx(tx)}.GetSettings(ctx, activityID)
}

// ImportInTx validates and creates wiki settings together with a fresh empty
// home page and version 1 authored by actorID inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID, actorID uuid.UUID, settings Settings) error {
	firstTitle, err := checkFirstPageTitle(settings.FirstPageTitle)
	if err != nil {
		return err
	}
	homeSlug, err := checkSlug("", firstTitle, defaultHomeSlug)
	if err != nil {
		return err
	}
	homePageID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("wiki.ImportInTx: %w", err)
	}
	versionID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("wiki.ImportInTx: %w", err)
	}

	t := &transaction{reader: reader{queries: r.queries.WithTx(tx)}, tx: tx, activities: r.activities}
	if _, err = t.CreateSettings(ctx, Settings{
		ActivityID:     targetActivityID,
		FirstPageTitle: firstTitle,
		Locked:         settings.Locked,
	}); err != nil {
		return fmt.Errorf("wiki.ImportInTx: %w", err)
	}
	if _, err = t.CreatePage(ctx, Page{
		ID:                   homePageID,
		ActivityID:           targetActivityID,
		Slug:                 homeSlug,
		Title:                firstTitle,
		IsHome:               true,
		CurrentVersionNumber: 1,
		Locked:               false,
		CreatedBy:            actorID,
	}); err != nil {
		return fmt.Errorf("wiki.ImportInTx: %w", err)
	}
	if _, err = t.CreatePageVersion(ctx, PageVersion{
		ID:            versionID,
		PageID:        homePageID,
		VersionNumber: 1,
		ContentHTML:   "",
		EditSummary:   "",
		AuthorID:      actorID,
	}); err != nil {
		return fmt.Errorf("wiki.ImportInTx: %w", err)
	}
	return nil
}
