package workshop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

// ActivityWriter writes base activity rows inside the workshop transaction.
type ActivityWriter interface {
	CreateActivity(ctx context.Context, tx pgx.Tx, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Repository persists workshop tables via sqlc without cross-module SQL joins.
type Repository struct {
	queries
	pool       *pgxpool.Pool
	activities ActivityWriter
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool, activities ActivityWriter) *Repository {
	return &Repository{
		queries:    queries{q: sqlcdb.New(pool)},
		pool:       pool,
		activities: activities,
	}
}

// InTx executes fn inside a single database transaction.
func (r *Repository) InTx(ctx context.Context, fn func(Tx) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(txQueries{
			queries:    queries{q: sqlcdb.New(tx)},
			tx:         tx,
			activities: r.activities,
		})
	})
}

// ReferencedStorageKeys implements worker.KeyReporter so orphan storage cleanup
// preserves all workshop submission attachments (including soft-deleted rows in
// the recycle bin).
func (r *Repository) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	rows, err := r.q.ListWorkshopStorageKeys(ctx)
	if err != nil {
		return nil, translate("ReferencedStorageKeys", err)
	}
	keys := make([]string, 0, len(rows))
	for _, key := range rows {
		if key != nil && *key != "" {
			keys = append(keys, *key)
		}
	}
	return keys, nil
}

// ScopeFiles returns submission attachments belonging to activityIDs or
// authorIDs so modules/trash deletes them when purging.
func (r *Repository) ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs, authorIDs []uuid.UUID) ([]StoredFile, error) {
	if len(activityIDs) == 0 && len(authorIDs) == 0 {
		return nil, nil
	}
	if activityIDs == nil {
		activityIDs = []uuid.UUID{}
	}
	if authorIDs == nil {
		authorIDs = []uuid.UUID{}
	}
	rows, err := sqlcdb.New(tx).ListScopeWorkshopFiles(ctx, sqlcdb.ListScopeWorkshopFilesParams{
		ActivityIds: activityIDs,
		AuthorIds:   authorIDs,
	})
	if err != nil {
		return nil, translate("ScopeFiles", err)
	}
	files := make([]StoredFile, 0, len(rows))
	for _, row := range rows {
		if row.AttachmentKey == nil || *row.AttachmentKey == "" {
			continue
		}
		files = append(files, StoredFile{
			ActivityID: row.ActivityID,
			AuthorID:   row.AuthorID,
			Key:        *row.AttachmentKey,
			Size:       row.SizeBytes,
		})
	}
	return files, nil
}

type queries struct {
	q *sqlcdb.Queries
}

type txQueries struct {
	queries
	tx         pgx.Tx
	activities ActivityWriter
}

func translate(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("workshop.%s: %w", op, apperr.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case uniqueViolation:
			return fmt.Errorf("workshop.%s: %w: %w", op, apperr.ErrConflict, err)
		case foreignKeyViolation:
			return fmt.Errorf("workshop.%s: %w: %w", op, apperr.ErrNotFound, err)
		}
	}
	return fmt.Errorf("workshop.%s: %w", op, err)
}

func settingsFrom(row sqlcdb.WorkshopSetting) Settings {
	return Settings{
		ActivityID:                 row.ActivityID,
		Phase:                      row.Phase,
		SubmissionMaxScore:         row.SubmissionMaxScore,
		AssessmentMaxScore:         row.AssessmentMaxScore,
		PeersPerSubmission:         row.PeersPerSubmission,
		AllowLateSubmissions:       row.AllowLateSubmissions,
		AnonymousPeerReview:        row.AnonymousPeerReview,
		SubmissionStartAt:          row.SubmissionStartAt,
		SubmissionEndAt:            row.SubmissionEndAt,
		AssessmentStartAt:          row.AssessmentStartAt,
		AssessmentEndAt:            row.AssessmentEndAt,
		InstructionsHTML:           row.InstructionsHtml,
		AssessmentInstructionsHTML: row.AssessmentInstructionsHtml,
		CreatedAt:                  row.CreatedAt,
		UpdatedAt:                  row.UpdatedAt,
	}
}

func criterionFrom(row sqlcdb.WorkshopCriterium) Criterion {
	return Criterion{
		ID:          row.ID,
		ActivityID:  row.ActivityID,
		Position:    row.Position,
		Title:       row.Title,
		Description: row.Description,
		MaxPoints:   row.MaxPoints,
		Weight:      row.Weight,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func submissionFrom(row sqlcdb.WorkshopSubmission) Submission {
	return Submission{
		ID:              row.ID,
		ActivityID:      row.ActivityID,
		AuthorID:        row.AuthorID,
		Title:           row.Title,
		ContentHTML:     row.ContentHtml,
		AttachmentKey:   row.AttachmentKey,
		AttachmentName:  row.AttachmentName,
		AttachmentSize:  row.AttachmentSize,
		AttachmentMime:  row.AttachmentMime,
		SubmittedAt:     row.SubmittedAt,
		UpdatedAt:       row.UpdatedAt,
		OverrideGrade:   row.OverrideGrade,
		TeacherFeedback: row.TeacherFeedback,
		ComputedGrade:   row.ComputedGrade,
		GradedAt:        row.GradedAt,
	}
}

func assessmentFrom(row sqlcdb.WorkshopAssessment) Assessment {
	return Assessment{
		ID:                   row.ID,
		ActivityID:           row.ActivityID,
		SubmissionID:         row.SubmissionID,
		ReviewerID:           row.ReviewerID,
		Status:               row.Status,
		OverallFeedback:      row.OverallFeedback,
		TotalScore:           row.TotalScore,
		GradingGrade:         row.GradingGrade,
		OverrideGradingGrade: row.OverrideGradingGrade,
		SubmittedAt:          row.SubmittedAt,
		GradedAt:             row.GradedAt,
		CreatedAt:            row.CreatedAt,
		UpdatedAt:            row.UpdatedAt,
	}
}

func scoreFrom(row sqlcdb.WorkshopAssessmentScore) AssessmentScore {
	return AssessmentScore{
		ID:           row.ID,
		AssessmentID: row.AssessmentID,
		CriterionID:  row.CriterionID,
		Points:       row.Points,
		Comment:      row.Comment,
	}
}

// ---- activity writes inside Tx ----

func (t txQueries) CreateActivity(ctx context.Context, a Activity) (Activity, error) {
	return t.activities.CreateActivity(ctx, t.tx, a)
}

func (t txQueries) UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error) {
	return t.activities.UpdateActivity(ctx, t.tx, id, changes)
}

// ---- settings ----

func (s queries) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := s.q.GetWorkshopSettings(ctx, activityID)
	if err != nil {
		return Settings{}, translate("GetSettings", err)
	}
	return settingsFrom(row), nil
}

func (t txQueries) CreateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.q.CreateWorkshopSettings(ctx, sqlcdb.CreateWorkshopSettingsParams{
		ActivityID:                 settings.ActivityID,
		Phase:                      settings.Phase,
		SubmissionMaxScore:         settings.SubmissionMaxScore,
		AssessmentMaxScore:         settings.AssessmentMaxScore,
		PeersPerSubmission:         settings.PeersPerSubmission,
		AllowLateSubmissions:       settings.AllowLateSubmissions,
		AnonymousPeerReview:        settings.AnonymousPeerReview,
		SubmissionStartAt:          settings.SubmissionStartAt,
		SubmissionEndAt:            settings.SubmissionEndAt,
		AssessmentStartAt:          settings.AssessmentStartAt,
		AssessmentEndAt:            settings.AssessmentEndAt,
		InstructionsHtml:           settings.InstructionsHTML,
		AssessmentInstructionsHtml: settings.AssessmentInstructionsHTML,
	})
	if err != nil {
		return Settings{}, translate("CreateSettings", err)
	}
	return settingsFrom(row), nil
}

func (t txQueries) LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.q.LockWorkshopSettings(ctx, activityID)
	if err != nil {
		return Settings{}, translate("LockSettings", err)
	}
	return settingsFrom(row), nil
}

func (t txQueries) ShareSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.q.ShareWorkshopSettings(ctx, activityID)
	if err != nil {
		return Settings{}, translate("ShareSettings", err)
	}
	return settingsFrom(row), nil
}

func (t txQueries) UpdateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.q.UpdateWorkshopSettings(ctx, sqlcdb.UpdateWorkshopSettingsParams{
		ActivityID:                 settings.ActivityID,
		SubmissionMaxScore:         settings.SubmissionMaxScore,
		AssessmentMaxScore:         settings.AssessmentMaxScore,
		PeersPerSubmission:         settings.PeersPerSubmission,
		AllowLateSubmissions:       settings.AllowLateSubmissions,
		AnonymousPeerReview:        settings.AnonymousPeerReview,
		SubmissionStartAt:          settings.SubmissionStartAt,
		SubmissionEndAt:            settings.SubmissionEndAt,
		AssessmentStartAt:          settings.AssessmentStartAt,
		AssessmentEndAt:            settings.AssessmentEndAt,
		InstructionsHtml:           settings.InstructionsHTML,
		AssessmentInstructionsHtml: settings.AssessmentInstructionsHTML,
	})
	if err != nil {
		return Settings{}, translate("UpdateSettings", err)
	}
	return settingsFrom(row), nil
}

func (t txQueries) UpdatePhase(ctx context.Context, activityID uuid.UUID, phase string) (Settings, error) {
	row, err := t.q.UpdateWorkshopPhase(ctx, sqlcdb.UpdateWorkshopPhaseParams{
		ActivityID: activityID,
		Phase:      phase,
	})
	if err != nil {
		return Settings{}, translate("UpdatePhase", err)
	}
	return settingsFrom(row), nil
}

// ---- criteria ----

func (s queries) ListCriteria(ctx context.Context, activityID uuid.UUID) ([]Criterion, error) {
	rows, err := s.q.ListWorkshopCriteria(ctx, activityID)
	if err != nil {
		return nil, translate("ListCriteria", err)
	}
	items := make([]Criterion, len(rows))
	for i, row := range rows {
		items[i] = criterionFrom(row)
	}
	return items, nil
}

func (s queries) GetCriterion(ctx context.Context, activityID, criterionID uuid.UUID) (Criterion, error) {
	row, err := s.q.GetWorkshopCriterion(ctx, sqlcdb.GetWorkshopCriterionParams{
		ID:         criterionID,
		ActivityID: activityID,
	})
	if err != nil {
		return Criterion{}, translate("GetCriterion", err)
	}
	return criterionFrom(row), nil
}

func (s queries) CountCriteria(ctx context.Context, activityID uuid.UUID) (int, error) {
	n, err := s.q.CountWorkshopCriteria(ctx, activityID)
	return int(n), translate("CountCriteria", err)
}

func (t txQueries) CreateCriterion(ctx context.Context, c Criterion) (Criterion, error) {
	row, err := t.q.CreateWorkshopCriterion(ctx, sqlcdb.CreateWorkshopCriterionParams{
		ID:          c.ID,
		ActivityID:  c.ActivityID,
		Title:       c.Title,
		Description: c.Description,
		MaxPoints:   c.MaxPoints,
		Weight:      c.Weight,
	})
	if err != nil {
		return Criterion{}, translate("CreateCriterion", err)
	}
	return criterionFrom(row), nil
}

func (t txQueries) UpdateCriterion(ctx context.Context, c Criterion) (Criterion, error) {
	row, err := t.q.UpdateWorkshopCriterion(ctx, sqlcdb.UpdateWorkshopCriterionParams{
		ID:          c.ID,
		ActivityID:  c.ActivityID,
		Title:       c.Title,
		Description: c.Description,
		MaxPoints:   c.MaxPoints,
		Weight:      c.Weight,
	})
	if err != nil {
		return Criterion{}, translate("UpdateCriterion", err)
	}
	return criterionFrom(row), nil
}

func (t txQueries) DeleteCriterion(ctx context.Context, activityID, criterionID uuid.UUID) error {
	rows, err := t.q.DeleteWorkshopCriterion(ctx, sqlcdb.DeleteWorkshopCriterionParams{
		ID:         criterionID,
		ActivityID: activityID,
	})
	if err != nil {
		return translate("DeleteCriterion", err)
	}
	if rows == 0 {
		return fmt.Errorf("workshop.DeleteCriterion: %w", apperr.ErrNotFound)
	}
	return nil
}

func (t txQueries) ReorderCriteria(ctx context.Context, activityID uuid.UUID, ids []uuid.UUID) error {
	_, err := t.q.ReorderWorkshopCriteria(ctx, sqlcdb.ReorderWorkshopCriteriaParams{
		ActivityID:   activityID,
		CriterionIds: ids,
	})
	return translate("ReorderCriteria", err)
}

func (s queries) CriterionHasScores(ctx context.Context, criterionID uuid.UUID) (bool, error) {
	has, err := s.q.WorkshopCriterionHasScores(ctx, criterionID)
	return has, translate("CriterionHasScores", err)
}

func (s queries) HasSubmittedAssessments(ctx context.Context, activityID uuid.UUID) (bool, error) {
	has, err := s.q.WorkshopHasSubmittedAssessments(ctx, activityID)
	return has, translate("HasSubmittedAssessments", err)
}

// ---- submissions ----

func (t txQueries) LockSubmissionSlot(ctx context.Context, activityID, authorID uuid.UUID) error {
	return translate("LockSubmissionSlot", t.q.LockWorkshopSubmissionSlot(ctx,
		"workshop.submission:"+activityID.String()+":"+authorID.String()))
}

func (s queries) GetSubmissionByAuthor(ctx context.Context, activityID, authorID uuid.UUID) (Submission, error) {
	row, err := s.q.GetWorkshopSubmissionByAuthor(ctx, sqlcdb.GetWorkshopSubmissionByAuthorParams{
		ActivityID: activityID,
		AuthorID:   authorID,
	})
	if err != nil {
		return Submission{}, translate("GetSubmissionByAuthor", err)
	}
	return submissionFrom(row), nil
}

func (s queries) GetSubmission(ctx context.Context, activityID, submissionID uuid.UUID) (Submission, error) {
	row, err := s.q.GetWorkshopSubmission(ctx, sqlcdb.GetWorkshopSubmissionParams{
		ID:         submissionID,
		ActivityID: activityID,
	})
	if err != nil {
		return Submission{}, translate("GetSubmission", err)
	}
	return submissionFrom(row), nil
}

func (t txQueries) LockSubmission(ctx context.Context, activityID, submissionID uuid.UUID) (Submission, error) {
	row, err := t.q.LockWorkshopSubmission(ctx, sqlcdb.LockWorkshopSubmissionParams{
		ID:         submissionID,
		ActivityID: activityID,
	})
	if err != nil {
		return Submission{}, translate("LockSubmission", err)
	}
	return submissionFrom(row), nil
}

func (s queries) ListSubmissions(ctx context.Context, activityID uuid.UUID) ([]Submission, error) {
	rows, err := s.q.ListWorkshopSubmissions(ctx, activityID)
	if err != nil {
		return nil, translate("ListSubmissions", err)
	}
	items := make([]Submission, len(rows))
	for i, row := range rows {
		items[i] = submissionFrom(row)
	}
	return items, nil
}

func (t txQueries) CreateSubmission(ctx context.Context, sub Submission) (Submission, error) {
	row, err := t.q.CreateWorkshopSubmission(ctx, sqlcdb.CreateWorkshopSubmissionParams{
		ID:             sub.ID,
		ActivityID:     sub.ActivityID,
		AuthorID:       sub.AuthorID,
		Title:          sub.Title,
		ContentHtml:    sub.ContentHTML,
		AttachmentKey:  sub.AttachmentKey,
		AttachmentName: sub.AttachmentName,
		AttachmentSize: sub.AttachmentSize,
		AttachmentMime: sub.AttachmentMime,
		SubmittedAt:    sub.SubmittedAt,
	})
	if err != nil {
		return Submission{}, translate("CreateSubmission", err)
	}
	return submissionFrom(row), nil
}

func (t txQueries) UpdateSubmission(ctx context.Context, sub Submission) (Submission, error) {
	row, err := t.q.UpdateWorkshopSubmission(ctx, sqlcdb.UpdateWorkshopSubmissionParams{
		ID:             sub.ID,
		ActivityID:     sub.ActivityID,
		Title:          sub.Title,
		ContentHtml:    sub.ContentHTML,
		AttachmentKey:  sub.AttachmentKey,
		AttachmentName: sub.AttachmentName,
		AttachmentSize: sub.AttachmentSize,
		AttachmentMime: sub.AttachmentMime,
		SubmittedAt:    sub.SubmittedAt,
	})
	if err != nil {
		return Submission{}, translate("UpdateSubmission", err)
	}
	return submissionFrom(row), nil
}

func (t txQueries) UpdateSubmissionOverride(ctx context.Context, activityID, submissionID uuid.UUID, override *float64, feedback *string, gradedAt *time.Time) (Submission, error) {
	row, err := t.q.UpdateWorkshopSubmissionOverride(ctx, sqlcdb.UpdateWorkshopSubmissionOverrideParams{
		ID:              submissionID,
		ActivityID:      activityID,
		OverrideGrade:   override,
		TeacherFeedback: feedback,
		GradedAt:        gradedAt,
	})
	if err != nil {
		return Submission{}, translate("UpdateSubmissionOverride", err)
	}
	return submissionFrom(row), nil
}

func (t txQueries) UpdateSubmissionComputedGrade(ctx context.Context, activityID, submissionID uuid.UUID, computed *float64, gradedAt time.Time) error {
	return translate("UpdateSubmissionComputedGrade", t.q.UpdateWorkshopSubmissionComputedGrade(ctx, sqlcdb.UpdateWorkshopSubmissionComputedGradeParams{
		ID:            submissionID,
		ActivityID:    activityID,
		ComputedGrade: computed,
		GradedAt:      &gradedAt,
	}))
}

// ---- assessments & scores ----

func (t txQueries) CreateAssessment(ctx context.Context, a Assessment) (Assessment, bool, error) {
	row, err := t.q.CreateWorkshopAssessment(ctx, sqlcdb.CreateWorkshopAssessmentParams{
		ID:           a.ID,
		ActivityID:   a.ActivityID,
		SubmissionID: a.SubmissionID,
		ReviewerID:   a.ReviewerID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Assessment{}, false, nil
	}
	if err != nil {
		return Assessment{}, false, translate("CreateAssessment", err)
	}
	return assessmentFrom(row), true, nil
}

func (s queries) GetAssessment(ctx context.Context, activityID, assessmentID uuid.UUID) (Assessment, error) {
	row, err := s.q.GetWorkshopAssessment(ctx, sqlcdb.GetWorkshopAssessmentParams{
		ID:         assessmentID,
		ActivityID: activityID,
	})
	if err != nil {
		return Assessment{}, translate("GetAssessment", err)
	}
	return assessmentFrom(row), nil
}

func (t txQueries) LockAssessment(ctx context.Context, activityID, assessmentID uuid.UUID) (Assessment, error) {
	row, err := t.q.LockWorkshopAssessment(ctx, sqlcdb.LockWorkshopAssessmentParams{
		ID:         assessmentID,
		ActivityID: activityID,
	})
	if err != nil {
		return Assessment{}, translate("LockAssessment", err)
	}
	return assessmentFrom(row), nil
}

func (t txQueries) DeletePendingAssessment(ctx context.Context, activityID, assessmentID uuid.UUID) (bool, error) {
	rows, err := t.q.DeleteWorkshopPendingAssessment(ctx, sqlcdb.DeleteWorkshopPendingAssessmentParams{
		ID:         assessmentID,
		ActivityID: activityID,
	})
	if err != nil {
		return false, translate("DeletePendingAssessment", err)
	}
	return rows > 0, nil
}

func (s queries) ListAssessments(ctx context.Context, activityID uuid.UUID) ([]Assessment, error) {
	rows, err := s.q.ListWorkshopAssessments(ctx, activityID)
	if err != nil {
		return nil, translate("ListAssessments", err)
	}
	items := make([]Assessment, len(rows))
	for i, row := range rows {
		items[i] = assessmentFrom(row)
	}
	return items, nil
}

func (s queries) ListAssessmentsByReviewer(ctx context.Context, activityID, reviewerID uuid.UUID) ([]Assessment, error) {
	rows, err := s.q.ListWorkshopAssessmentsByReviewer(ctx, sqlcdb.ListWorkshopAssessmentsByReviewerParams{
		ActivityID: activityID,
		ReviewerID: reviewerID,
	})
	if err != nil {
		return nil, translate("ListAssessmentsByReviewer", err)
	}
	items := make([]Assessment, len(rows))
	for i, row := range rows {
		items[i] = assessmentFrom(row)
	}
	return items, nil
}

func (s queries) ListAssessmentsBySubmission(ctx context.Context, activityID, submissionID uuid.UUID) ([]Assessment, error) {
	rows, err := s.q.ListWorkshopAssessmentsBySubmission(ctx, sqlcdb.ListWorkshopAssessmentsBySubmissionParams{
		ActivityID:   activityID,
		SubmissionID: submissionID,
	})
	if err != nil {
		return nil, translate("ListAssessmentsBySubmission", err)
	}
	items := make([]Assessment, len(rows))
	for i, row := range rows {
		items[i] = assessmentFrom(row)
	}
	return items, nil
}

func (t txQueries) SubmitAssessment(ctx context.Context, activityID, assessmentID uuid.UUID, feedback string, totalScore float64, submittedAt time.Time) (Assessment, error) {
	row, err := t.q.SubmitWorkshopAssessment(ctx, sqlcdb.SubmitWorkshopAssessmentParams{
		ID:              assessmentID,
		ActivityID:      activityID,
		OverallFeedback: feedback,
		TotalScore:      &totalScore,
		SubmittedAt:     &submittedAt,
	})
	if err != nil {
		return Assessment{}, translate("SubmitAssessment", err)
	}
	return assessmentFrom(row), nil
}

func (t txQueries) UpdateAssessmentGradingGrade(ctx context.Context, activityID, assessmentID uuid.UUID, grade *float64, gradedAt time.Time) error {
	return translate("UpdateAssessmentGradingGrade", t.q.UpdateWorkshopAssessmentGradingGrade(ctx, sqlcdb.UpdateWorkshopAssessmentGradingGradeParams{
		ID:           assessmentID,
		ActivityID:   activityID,
		GradingGrade: grade,
		GradedAt:     &gradedAt,
	}))
}

func (t txQueries) UpdateReviewerOverrideGrade(ctx context.Context, activityID, reviewerID uuid.UUID, override *float64, gradedAt time.Time) (int64, error) {
	rows, err := t.q.UpdateWorkshopReviewerOverrideGrade(ctx, sqlcdb.UpdateWorkshopReviewerOverrideGradeParams{
		ActivityID:           activityID,
		ReviewerID:           reviewerID,
		OverrideGradingGrade: override,
		GradedAt:             &gradedAt,
	})
	return rows, translate("UpdateReviewerOverrideGrade", err)
}

func (s queries) ListAssessmentScores(ctx context.Context, assessmentID uuid.UUID) ([]AssessmentScore, error) {
	rows, err := s.q.ListWorkshopAssessmentScores(ctx, assessmentID)
	if err != nil {
		return nil, translate("ListAssessmentScores", err)
	}
	items := make([]AssessmentScore, len(rows))
	for i, row := range rows {
		items[i] = scoreFrom(row)
	}
	return items, nil
}

func (s queries) ListAllAssessmentScores(ctx context.Context, activityID uuid.UUID) ([]AssessmentScore, error) {
	rows, err := s.q.ListWorkshopAllAssessmentScores(ctx, activityID)
	if err != nil {
		return nil, translate("ListAllAssessmentScores", err)
	}
	items := make([]AssessmentScore, len(rows))
	for i, row := range rows {
		items[i] = scoreFrom(row)
	}
	return items, nil
}

func (t txQueries) UpsertAssessmentScore(ctx context.Context, sc AssessmentScore) (AssessmentScore, error) {
	row, err := t.q.UpsertWorkshopAssessmentScore(ctx, sqlcdb.UpsertWorkshopAssessmentScoreParams{
		ID:           sc.ID,
		AssessmentID: sc.AssessmentID,
		CriterionID:  sc.CriterionID,
		Points:       sc.Points,
		Comment:      sc.Comment,
	})
	if err != nil {
		return AssessmentScore{}, translate("UpsertAssessmentScore", err)
	}
	return scoreFrom(row), nil
}
