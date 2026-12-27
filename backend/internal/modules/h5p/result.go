package h5p

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Launch opens the content for the user. Staff only look at it.
func (s *Service) Launch(ctx context.Context, userID, activityID uuid.UUID) (Launch, error) {
	activity, manage, err := s.view(ctx, userID, activityID)
	if err != nil {
		return Launch{}, fmt.Errorf("h5p.Launch: %w", err)
	}
	current, err := s.store.GetPackage(ctx, activityID)
	if err != nil {
		return Launch{}, fmt.Errorf("h5p.Launch: %w", err)
	}
	mode := ModeBrowse
	if !manage {
		mode = ModeNormal
		if err = s.admit(ctx, activity, userID); err != nil {
			return Launch{}, fmt.Errorf("h5p.Launch: %w", err)
		}
		if err = current.Window.checkOpen(s.now(), 0); err != nil {
			return Launch{}, err
		}
	}

	launch := Launch{
		Href: pageName, Nonce: rand.Text(), RevisionID: current.RevisionID, Mode: mode,
		ExpiresAt: s.now().Add(pkgserve.TokenTTL).Truncate(time.Second),
	}
	launch.Token, err = s.signer.Sign(pkgserve.Claims{
		Kind: KindH5p, ActivityID: activityID, RevisionID: current.RevisionID, UserID: userID,
		ExpiresAt: launch.ExpiresAt, Context: launch.Nonce,
	})
	if err != nil {
		return Launch{}, fmt.Errorf("h5p.Launch: %w", err)
	}
	launch.BasePath = pkgserve.BasePath(launch.Token)
	if mode == ModeNormal {
		s.publish(ctx, H5pLaunched{CourseID: activity.CourseID, ActivityID: activityID, UserID: userID, OccurredAt: s.now()})
	}
	return launch, nil
}

// admit refuses users who do not take part in the course.
func (s *Service) admit(ctx context.Context, activity Activity, userID uuid.UUID) error {
	enrolled, err := s.enrolments.ActivelyEnrolled(ctx, activity.CourseID, userID)
	if err != nil {
		return err
	}
	if !enrolled {
		return apperr.ErrForbidden
	}
	return nil
}

// Record adds what the content reported about the user to their result.
func (s *Service) Record(ctx context.Context, userID, activityID uuid.UUID, report Report) (Result, error) {
	activity, manage, err := s.view(ctx, userID, activityID)
	if err != nil {
		return Result{}, fmt.Errorf("h5p.Record: %w", err)
	}
	if manage {
		return Result{}, apperr.ErrForbidden
	}
	if err = s.admit(ctx, activity, userID); err != nil {
		return Result{}, fmt.Errorf("h5p.Record: %w", err)
	}
	if report, err = report.validate(); err != nil {
		return Result{}, err
	}
	resultID, err := uuid.NewV7()
	if err != nil {
		return Result{}, fmt.Errorf("h5p.Record: %w", err)
	}

	var result Result
	var achieved bool
	now := s.now()
	err = s.store.InTx(ctx, func(tx Tx) (txErr error) {
		window, txErr := tx.ShareWindow(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if txErr = window.checkOpen(now, trackingGrace); txErr != nil {
			return txErr
		}
		result, txErr = tx.StartResult(ctx, Result{ID: resultID, ActivityID: activityID, UserID: userID, FirstInteractedAt: now})
		if txErr != nil {
			return txErr
		}
		var added int
		if added, achieved = result.record(report, now); added == 0 {
			return nil
		}
		return tx.SaveResult(ctx, result)
	})
	if err != nil {
		return Result{}, fmt.Errorf("h5p.Record: %w", err)
	}
	// Every time and not only the first: completion may have been switched on, or
	// reset, since then.
	if achieved {
		s.publish(ctx, H5pCompleted{CourseID: activity.CourseID, ActivityID: activityID, UserID: userID, OccurredAt: now})
	}
	return result, nil
}

// ---- report ----

// ListResults returns a page of the results of all participants. Requires
// activity:manage.
func (s *Service) ListResults(ctx context.Context, actorID, activityID uuid.UUID, paging Paging) (ResultPage, error) {
	paging, err := paging.normalize()
	if err != nil {
		return ResultPage{}, err
	}
	if _, err = s.manage(ctx, actorID, activityID); err != nil {
		return ResultPage{}, fmt.Errorf("h5p.ListResults: %w", err)
	}
	stats, err := s.store.ResultStats(ctx, activityID)
	if err != nil {
		return ResultPage{}, fmt.Errorf("h5p.ListResults: %w", err)
	}
	results, err := s.store.ListResults(ctx, activityID, paging)
	if err != nil {
		return ResultPage{}, fmt.Errorf("h5p.ListResults: %w", err)
	}
	rows, err := s.rows(ctx, results)
	if err != nil {
		return ResultPage{}, fmt.Errorf("h5p.ListResults: %w", err)
	}
	return ResultPage{Items: rows, Stats: stats, Paging: paging}, nil
}

// ExportCSV renders every result as a CSV file. Requires activity:manage.
func (s *Service) ExportCSV(ctx context.Context, actorID, activityID uuid.UUID) (CSVExport, error) {
	activity, err := s.manage(ctx, actorID, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("h5p.ExportCSV: %w", err)
	}
	results, err := s.store.AllResults(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("h5p.ExportCSV: %w", err)
	}
	rows, err := s.rows(ctx, results)
	if err != nil {
		return CSVExport{}, fmt.Errorf("h5p.ExportCSV: %w", err)
	}
	content, err := renderCSV(rows)
	if err != nil {
		return CSVExport{}, fmt.Errorf("h5p.ExportCSV: %w", err)
	}
	slug := storage.SanitizeFilename(activity.Title)
	if slug == "" {
		slug = "results"
	}
	return CSVExport{Filename: fmt.Sprintf("h5p-%s.csv", slug), Content: content}, nil
}

// rows names the participants of results.
func (s *Service) rows(ctx context.Context, results []Result) ([]ResultRow, error) {
	ids := make([]uuid.UUID, len(results))
	for i, result := range results {
		ids[i] = result.UserID
	}
	people, err := s.directory.People(ctx, ids)
	if err != nil {
		return nil, err
	}
	rows := make([]ResultRow, len(results))
	for i, result := range results {
		person := people[result.UserID]
		person.ID = result.UserID
		rows[i] = ResultRow{Result: result, Participant: person}
	}
	return rows, nil
}
