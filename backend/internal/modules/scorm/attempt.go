package scorm

import (
	"context"
	"crypto/rand"
	_ "embed"
	"fmt"
	"maps"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

//go:embed runtime.js
var runtimeScript []byte

var _ pkgserve.ScriptedSource = (*Service)(nil)

// launchContext travels in the launch token.
type launchContext struct {
	// attemptID is uuid.Nil when nothing is recorded.
	attemptID uuid.UUID
	nonce     string
	scoID     string
}

// String has one field per line: none of them contains a control character.
func (c launchContext) String() string {
	return strings.Join([]string{c.attemptID.String(), c.nonce, c.scoID}, "\n")
}

func parseLaunchContext(raw string) (launchContext, error) {
	fields := strings.Split(raw, "\n")
	if len(fields) != 3 {
		return launchContext{}, fmt.Errorf("launch context of %d fields: %w", len(fields), apperr.ErrNotFound)
	}
	attemptID, err := uuid.Parse(fields[0])
	if err != nil {
		return launchContext{}, fmt.Errorf("launch context: %w", err)
	}
	return launchContext{attemptID: attemptID, nonce: fields[1], scoID: fields[2]}, nil
}

// runtimeState is what runtime.js starts from.
type runtimeState struct {
	Nonce   string            `json:"nonce"`
	Version string            `json:"version"`
	SCOID   string            `json:"sco_id"`
	Values  map[string]string `json:"values"`
}

// entryReader is what states needs of a Store or a Tx.
type entryReader interface {
	StateEntries(ctx context.Context, attemptID uuid.UUID, keys []string) (map[string]map[string]string, error)
}

// states reads what every SCO of the package reported in an attempt.
func states(ctx context.Context, store entryReader, p Package, attemptID uuid.UUID) ([]SCOState, error) {
	m := modelOf(p.Version)
	entries, err := store.StateEntries(ctx, attemptID, m.stateKeys())
	if err != nil {
		return nil, err
	}
	scos := imsmanifest.SCOs(p.Items)
	found := make([]SCOState, len(scos))
	for i, sco := range scos {
		found[i] = m.readState(sco, entries[sco.ID], p.Settings.MaxScore)
	}
	return found, nil
}

// Launch opens an item of the package for the user, by default where they left
// off. Participants resume their attempt under way or start a new one; staff
// only look at the content.
func (s *Service) Launch(ctx context.Context, userID, activityID uuid.UUID, itemID *string) (Launch, error) {
	activity, manage, err := s.view(ctx, userID, activityID)
	if err != nil {
		return Launch{}, fmt.Errorf("scorm.Launch: %w", err)
	}
	if manage {
		current, getErr := s.store.GetPackage(ctx, activityID)
		if getErr != nil {
			return Launch{}, fmt.Errorf("scorm.Launch: %w", getErr)
		}
		return s.sign(userID, current, valueOr(itemID, current.DefaultSCO), nil)
	}
	enrolled, err := s.enrolments.ActivelyEnrolled(ctx, activity.CourseID, userID)
	if err != nil {
		return Launch{}, fmt.Errorf("scorm.Launch: %w", err)
	}
	if !enrolled {
		return Launch{}, apperr.ErrForbidden
	}

	var current Package
	var attempt Attempt
	target := ""
	err = s.store.InTx(ctx, func(tx Tx) (txErr error) {
		// Launches of one package take turns, so that a participant neither gets
		// two attempts nor one too many.
		if current, txErr = tx.LockPackage(ctx, activityID); txErr != nil {
			return txErr
		}
		if itemID != nil {
			if _, found := findItem(current.Items, *itemID); !found {
				return apperr.Invalid("sco_id", "is not an item of this package")
			}
		}
		if attempt, txErr = s.startOrResume(ctx, tx, current, userID); txErr != nil {
			return txErr
		}
		reported, txErr := states(ctx, tx, current, attempt.ID)
		if txErr != nil {
			return txErr
		}
		target = valueOr(itemID, nextSCO(current, reported))
		return nil
	})
	if err != nil {
		return Launch{}, fmt.Errorf("scorm.Launch: %w", err)
	}
	return s.sign(userID, current, target, &attempt)
}

// startOrResume returns the attempt under way of the user, or a new one.
func (s *Service) startOrResume(ctx context.Context, tx Tx, p Package, userID uuid.UUID) (Attempt, error) {
	now := s.now()
	if err := p.Settings.checkOpen(now, 0); err != nil {
		return Attempt{}, err
	}
	attempts, err := tx.UserAttempts(ctx, p.ActivityID, userID)
	if err != nil {
		return Attempt{}, err
	}
	if open := openAttempt(attempts); open != nil {
		// Commits of another tab may still be under way.
		attempt, lockErr := tx.LockAttempt(ctx, p.ActivityID, open.ID)
		if lockErr != nil {
			return Attempt{}, lockErr
		}
		if attempt.Status == StatusInProgress {
			return s.closeSessions(ctx, tx, p, attempt, now)
		}
	}
	if left := p.Settings.attemptsLeft(len(attempts)); left != nil && *left == 0 {
		return Attempt{}, apperr.Conflict(CodeAttemptsExhausted, "no attempts are left")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Attempt{}, err
	}
	number := int32(1)
	if n := len(attempts); n > 0 {
		number = attempts[n-1].Number + 1
	}
	return tx.CreateAttempt(ctx, Attempt{ID: id, ActivityID: p.ActivityID, UserID: userID, Number: number, StartedAt: now})
}

// closeSessions counts the time of sessions that ended without a word, as when
// a browser is closed.
func (s *Service) closeSessions(ctx context.Context, tx Tx, p Package, attempt Attempt, now time.Time) (Attempt, error) {
	m := modelOf(p.Version)
	entries, err := tx.StateEntries(ctx, attempt.ID, []string{m.sessionTime, m.totalTime})
	if err != nil {
		return Attempt{}, err
	}
	for scoID, own := range entries {
		if err = addSession(ctx, tx, m, &attempt, scoID, own); err != nil {
			return Attempt{}, err
		}
	}
	attempt.LastAccessedAt = now
	return tx.SaveAttempt(ctx, attempt)
}

// addSession moves the session time in entries to the total of the SCO and of
// the attempt.
func addSession(ctx context.Context, tx Tx, m model, attempt *Attempt, scoID string, entries map[string]string) error {
	if _, reported := entries[m.sessionTime]; !reported {
		return nil
	}
	attempt.TotalTimeSeconds = min(attempt.TotalTimeSeconds+m.addTime(entries), maxTotalSeconds)
	if err := tx.SaveEntries(ctx, attempt.ID, scoID, map[string]string{m.totalTime: entries[m.totalTime]}); err != nil {
		return err
	}
	return tx.DeleteEntry(ctx, attempt.ID, scoID, m.sessionTime)
}

func (s *Service) sign(userID uuid.UUID, p Package, itemID string, attempt *Attempt) (Launch, error) {
	item, found := findItem(p.Items, itemID)
	if !found {
		return Launch{}, apperr.Invalid("sco_id", "is not an item of this package")
	}
	launch := Launch{
		Href: item.Href, Nonce: rand.Text(), RevisionID: p.RevisionID, SCOID: item.ID, Mode: ModeBrowse,
		ExpiresAt: s.now().Add(pkgserve.TokenTTL).Truncate(time.Second), Attempt: attempt, Settings: p.Settings,
	}
	about := launchContext{nonce: launch.Nonce, scoID: item.ID}
	if attempt != nil {
		launch.Mode, about.attemptID = ModeNormal, attempt.ID
	}
	var err error
	launch.Token, err = s.signer.Sign(pkgserve.Claims{
		Kind: KindScorm, ActivityID: p.ActivityID, RevisionID: p.RevisionID, UserID: userID,
		ExpiresAt: launch.ExpiresAt, Context: about.String(),
	})
	if err != nil {
		return Launch{}, fmt.Errorf("scorm.sign: %w", err)
	}
	launch.BasePath = pkgserve.BasePath(launch.Token)
	return launch, nil
}

// ---- serving the package ----

// PackageFile implements pkgserve.Source. A package in the recycle bin is not
// served, nor is a revision that has been replaced.
func (s *Service) PackageFile(ctx context.Context, claims pkgserve.Claims, name string) (pkgzip.StoredFile, error) {
	activity, err := s.activities.Find(ctx, claims.ActivityID)
	if err != nil {
		return pkgzip.StoredFile{}, fmt.Errorf("scorm.PackageFile: %w", err)
	}
	if activity.Kind != KindScorm {
		return pkgzip.StoredFile{}, fmt.Errorf("scorm.PackageFile: %w", apperr.ErrNotFound)
	}
	file, err := s.store.GetFile(ctx, claims.ActivityID, claims.RevisionID, name)
	if err != nil {
		return pkgzip.StoredFile{}, fmt.Errorf("scorm.PackageFile: %w", err)
	}
	return file, nil
}

// Runtime implements pkgserve.ScriptedSource.
func (s *Service) Runtime() pkgserve.Runtime {
	return pkgserve.Runtime{ScriptName: "__elgo_scorm_api.js", Script: runtimeScript, StateID: "__elgo_scorm_init"}
}

// RuntimePage implements pkgserve.ScriptedSource: the data model of the SCO as
// it was last saved. Of the participant it holds an identifier without meaning
// elsewhere and the name.
func (s *Service) RuntimePage(ctx context.Context, claims pkgserve.Claims, name string) (pkgserve.Page, error) {
	about, err := parseLaunchContext(claims.Context)
	if err != nil {
		return pkgserve.Page{}, fmt.Errorf("scorm.RuntimePage: %w", err)
	}
	current, err := s.store.GetPackage(ctx, claims.ActivityID)
	if err != nil {
		return pkgserve.Page{}, fmt.Errorf("scorm.RuntimePage: %w", err)
	}
	item, found := findItem(current.Items, about.scoID)
	if !found {
		return pkgserve.Page{}, fmt.Errorf("scorm.RuntimePage: %w", apperr.ErrNotFound)
	}
	people, err := s.directory.People(ctx, []uuid.UUID{claims.UserID})
	if err != nil {
		return pkgserve.Page{}, fmt.Errorf("scorm.RuntimePage: %w", err)
	}
	learner := people[claims.UserID]
	learner.ID = claims.UserID

	mode, entries := ModeBrowse, map[string]string(nil)
	if about.attemptID != uuid.Nil {
		mode = ModeNormal
		if entries, err = s.store.Entries(ctx, about.attemptID, item.ID); err != nil {
			return pkgserve.Page{}, fmt.Errorf("scorm.RuntimePage: %w", err)
		}
	}
	href, err := url.Parse(item.Href)
	if err != nil {
		return pkgserve.Page{}, fmt.Errorf("scorm.RuntimePage: %w", err)
	}
	return pkgserve.Page{
		Launched: href.Path == name,
		State: runtimeState{
			Nonce: about.nonce, Version: current.Version, SCOID: item.ID,
			Values: initialValues(current.Version, item, learner, mode, entries),
		},
	}, nil
}

// ---- tracking ----

// Track saves what an SCO reports in the attempt of the user, and ends its
// session if the report says so.
func (s *Service) Track(ctx context.Context, userID, activityID, attemptID uuid.UUID, report Report) (Attempt, Settings, error) {
	activity, _, err := s.view(ctx, userID, activityID)
	if err != nil {
		return Attempt{}, Settings{}, fmt.Errorf("scorm.Track: %w", err)
	}
	var attempt Attempt
	var settings Settings
	var events []eventbus.Event
	err = s.store.InTx(ctx, func(tx Tx) (txErr error) {
		current, txErr := tx.SharePackage(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		settings = current.Settings
		if attempt, txErr = tx.LockAttempt(ctx, activityID, attemptID); txErr != nil {
			return txErr
		}
		now := s.now()
		switch {
		case attempt.UserID != userID:
			return apperr.ErrForbidden
		case attempt.Status != StatusInProgress:
			return apperr.Conflict(CodeAttemptCompleted, "this attempt is completed")
		}
		if txErr = settings.checkOpen(now, trackingGrace); txErr != nil {
			return txErr
		}
		before, txErr := tx.UserAttempts(ctx, activityID, userID)
		if txErr != nil {
			return txErr
		}
		achieved := settings.achieved(attempt)
		if attempt, txErr = record(ctx, tx, current, attempt, report, now); txErr != nil {
			return txErr
		}
		after, txErr := tx.UserAttempts(ctx, activityID, userID)
		if txErr != nil {
			return txErr
		}
		if grade := gradeOf(activity, settings, after, &now); grade != nil && number(settings.finalScore(before)) != number(&grade.Score) {
			events = append(events, *grade)
		}
		if settings.achieved(attempt) && !achieved {
			events = append(events, completionOf(activity, attempt, now))
		}
		return nil
	})
	if err != nil {
		return Attempt{}, Settings{}, fmt.Errorf("scorm.Track: %w", err)
	}
	for _, event := range events {
		s.publish(ctx, event)
	}
	return attempt, settings, nil
}

// record saves a report and brings the attempt up to date with it.
func record(ctx context.Context, tx Tx, p Package, attempt Attempt, report Report, now time.Time) (Attempt, error) {
	item, found := findItem(p.Items, report.SCOID)
	if !found || item.SCO == nil {
		return Attempt{}, apperr.Invalid("sco_id", "is not an SCO of this package")
	}
	if err := checkValues(p.Version, report.Values); err != nil {
		return Attempt{}, err
	}
	if err := tx.SaveEntries(ctx, attempt.ID, item.ID, report.Values); err != nil {
		return Attempt{}, err
	}
	count, err := tx.CountEntries(ctx, attempt.ID, item.ID)
	if err != nil {
		return Attempt{}, err
	}
	if count > maxEntries {
		return Attempt{}, apperr.Invalid("values", fmt.Sprintf("an SCO cannot save more than %d elements", maxEntries))
	}
	if report.Terminate {
		if err = endSession(ctx, tx, p, item, &attempt, report.BySCO); err != nil {
			return Attempt{}, err
		}
	}
	reported, err := states(ctx, tx, p, attempt.ID)
	if err != nil {
		return Attempt{}, err
	}
	finished := attempt.rollUp(reported)
	attempt.LastAccessedAt = now
	if report.Terminate && finished {
		attempt.Status, attempt.CompletedAt = StatusCompleted, &now
	}
	return tx.SaveAttempt(ctx, attempt)
}

func endSession(ctx context.Context, tx Tx, p Package, item imsmanifest.SCORMItem, attempt *Attempt, bySCO bool) error {
	m := modelOf(p.Version)
	saved, err := tx.StateEntries(ctx, attempt.ID, m.stateKeys())
	if err != nil {
		return err
	}
	entries := saved[item.ID]
	if entries == nil {
		entries = make(map[string]string)
	}
	if err = addSession(ctx, tx, m, attempt, item.ID, entries); err != nil {
		return err
	}
	settled := maps.Clone(entries)
	m.settle(*item.SCO, settled, bySCO)
	maps.DeleteFunc(settled, func(key, value string) bool { return entries[key] == value })
	return tx.SaveEntries(ctx, attempt.ID, item.ID, settled)
}

// ---- report ----

// ListAttempts returns a page of the attempts of all participants. Requires
// activity:manage.
func (s *Service) ListAttempts(ctx context.Context, actorID, activityID uuid.UUID, paging Paging) (AttemptPage, error) {
	paging, err := paging.normalize()
	if err != nil {
		return AttemptPage{}, err
	}
	if _, err = s.manage(ctx, actorID, activityID); err != nil {
		return AttemptPage{}, fmt.Errorf("scorm.ListAttempts: %w", err)
	}
	current, err := s.store.GetPackage(ctx, activityID)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("scorm.ListAttempts: %w", err)
	}
	stats, err := s.store.AttemptStats(ctx, activityID)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("scorm.ListAttempts: %w", err)
	}
	attempts, err := s.store.ListAttempts(ctx, activityID, paging)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("scorm.ListAttempts: %w", err)
	}
	// The grade of a participant takes all of their attempts, not only those on
	// this page.
	all, err := s.store.AttemptsOf(ctx, activityID, userIDs(attempts))
	if err != nil {
		return AttemptPage{}, fmt.Errorf("scorm.ListAttempts: %w", err)
	}
	rows, err := s.rows(ctx, current.Settings, attempts, all)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("scorm.ListAttempts: %w", err)
	}
	return AttemptPage{Items: rows, Stats: stats, Settings: current.Settings, Paging: paging}, nil
}

// ExportCSV renders every attempt as a CSV file. Requires activity:manage.
func (s *Service) ExportCSV(ctx context.Context, actorID, activityID uuid.UUID) (CSVExport, error) {
	activity, err := s.manage(ctx, actorID, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("scorm.ExportCSV: %w", err)
	}
	current, err := s.store.GetPackage(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("scorm.ExportCSV: %w", err)
	}
	attempts, err := s.store.AllAttempts(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("scorm.ExportCSV: %w", err)
	}
	rows, err := s.rows(ctx, current.Settings, attempts, attempts)
	if err != nil {
		return CSVExport{}, fmt.Errorf("scorm.ExportCSV: %w", err)
	}
	content, err := renderCSV(current.Settings, rows)
	if err != nil {
		return CSVExport{}, fmt.Errorf("scorm.ExportCSV: %w", err)
	}
	slug := storage.SanitizeFilename(activity.Title)
	if slug == "" {
		slug = "attempts"
	}
	return CSVExport{Filename: fmt.Sprintf("scorm-%s.csv", slug), Content: content}, nil
}

// rows names the participants of attempts and grades them by all, which must be
// grouped by participant.
func (s *Service) rows(ctx context.Context, settings Settings, attempts, all []Attempt) ([]AttemptRow, error) {
	people, err := s.directory.People(ctx, userIDs(attempts))
	if err != nil {
		return nil, err
	}
	final := make(map[uuid.UUID]*float64)
	for _, own := range byParticipant(all) {
		final[own[0].UserID] = settings.finalScore(own)
	}
	rows := make([]AttemptRow, len(attempts))
	for i, attempt := range attempts {
		person := people[attempt.UserID]
		person.ID = attempt.UserID
		rows[i] = AttemptRow{Attempt: attempt, Participant: person, FinalScore: final[attempt.UserID]}
	}
	return rows, nil
}

func userIDs(attempts []Attempt) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(attempts))
	ids := make([]uuid.UUID, 0, len(attempts))
	for _, attempt := range attempts {
		if _, known := seen[attempt.UserID]; !known {
			seen[attempt.UserID] = struct{}{}
			ids = append(ids, attempt.UserID)
		}
	}
	return ids
}
