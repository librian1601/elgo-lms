package certificate

import (
	"context"
	"encoding/json"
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
	uniqueViolation = "23505"
	codeConstraint  = "certificates_certificate_code_key"
)

// errCodeTaken reports that a generated code is in use already.
var errCodeTaken = errors.New("certificate code is taken")

type queries struct {
	q *sqlcdb.Queries
}

// Repository backs Store with sqlc queries on certificate_templates and certificates.
type Repository struct {
	queries
	pool *pgxpool.Pool
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: queries{q: sqlcdb.New(pool)}, pool: pool}
}

// InTx implements Store.
func (r *Repository) InTx(ctx context.Context, fn func(q Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(queries{q: sqlcdb.New(tx)})
	})
}

func translate(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("certificate.%s: %w", operation, apperr.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == codeConstraint {
		return fmt.Errorf("certificate.%s: %w", operation, errCodeTaken)
	}
	return fmt.Errorf("certificate.%s: %w", operation, err)
}

// ---- templates ----

func (s queries) GetTemplate(ctx context.Context, courseID uuid.UUID) (Template, error) {
	row, err := s.q.GetCertificateTemplateByCourse(ctx, courseID)
	if err != nil {
		return Template{}, translate("GetTemplate", err)
	}
	return mapTemplate(row)
}

func (s queries) LockTemplate(ctx context.Context, courseID uuid.UUID) (Template, error) {
	row, err := s.q.LockCertificateTemplateByCourse(ctx, courseID)
	if err != nil {
		return Template{}, translate("LockTemplate", err)
	}
	return mapTemplate(row)
}

func (s queries) CreateTemplate(ctx context.Context, t Template, actorID uuid.UUID) error {
	elements, transcript, err := marshalTemplate(t.TemplateSettings)
	if err != nil {
		return fmt.Errorf("certificate.CreateTemplate: %w", err)
	}
	// No affected row means that another request stored the template first.
	_, err = s.q.CreateCertificateTemplate(ctx, sqlcdb.CreateCertificateTemplateParams{
		ID: t.ID, CourseID: t.CourseID, Title: t.Title, IsEnabled: t.Enabled, AutoIssueOnCompletion: t.AutoIssue,
		Orientation: string(t.Orientation), CodePrefix: t.CodePrefix, Elements: elements, TranscriptConfig: transcript,
		ActorID: &actorID,
	})
	return translate("CreateTemplate", err)
}

func (s queries) UpdateTemplate(ctx context.Context, courseID uuid.UUID, settings TemplateSettings, actorID uuid.UUID) (Template, error) {
	elements, transcript, err := marshalTemplate(settings)
	if err != nil {
		return Template{}, fmt.Errorf("certificate.UpdateTemplate: %w", err)
	}
	row, err := s.q.UpdateCertificateTemplate(ctx, sqlcdb.UpdateCertificateTemplateParams{
		CourseID: courseID, Title: settings.Title, IsEnabled: settings.Enabled, AutoIssueOnCompletion: settings.AutoIssue,
		Orientation: string(settings.Orientation), CodePrefix: settings.CodePrefix, Elements: elements, TranscriptConfig: transcript,
		ActorID: &actorID,
	})
	if err != nil {
		return Template{}, translate("UpdateTemplate", err)
	}
	return mapTemplate(row)
}

func (s queries) SetBackground(ctx context.Context, courseID uuid.UUID, background *Background, actorID uuid.UUID) (Template, error) {
	params := sqlcdb.SetCertificateTemplateBackgroundParams{CourseID: courseID, ActorID: &actorID}
	if background != nil {
		width, height := int32(background.Width), int32(background.Height) // #nosec G115 -- at most maxBackgroundDimension
		params.BackgroundStorageKey, params.BackgroundMime = &background.Key, &background.Mime
		params.BackgroundWidth, params.BackgroundHeight = &width, &height
	}
	row, err := s.q.SetCertificateTemplateBackground(ctx, params)
	if err != nil {
		return Template{}, translate("SetBackground", err)
	}
	return mapTemplate(row)
}

// ReferencedStorageKeys implements worker.KeyReporter for background images.
func (s queries) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	keys, err := s.q.ListReferencedCertificateBackgroundKeys(ctx)
	return keys, translate("ReferencedStorageKeys", err)
}

// Backgrounds returns the background images of courseIDs, deleted courses
// included, for the purge of the recycle bin.
func (r *Repository) Backgrounds(ctx context.Context, tx pgx.Tx, courseIDs []uuid.UUID) ([]StoredBackground, error) {
	if len(courseIDs) == 0 {
		return nil, nil
	}
	rows, err := sqlcdb.New(tx).ListCertificateBackgroundFiles(ctx, courseIDs)
	if err != nil {
		return nil, translate("Backgrounds", err)
	}
	out := make([]StoredBackground, len(rows))
	for i, row := range rows {
		out[i] = StoredBackground{CourseID: row.CourseID, Key: row.StorageKey}
	}
	return out, nil
}

// marshalTemplate returns the JSON columns of settings.
func marshalTemplate(settings TemplateSettings) (elements, transcript []byte, err error) {
	placed := settings.Elements
	if placed == nil {
		placed = []Element{}
	}
	if elements, err = json.Marshal(placed); err != nil {
		return nil, nil, err
	}
	transcript, err = json.Marshal(settings.Transcript)
	return elements, transcript, err
}

func mapTemplate(row sqlcdb.CertificateTemplate) (Template, error) {
	t := Template{
		ID: row.ID, CourseID: row.CourseID, UpdatedAt: row.UpdatedAt,
		TemplateSettings: TemplateSettings{
			Title: row.Title, Enabled: row.IsEnabled, AutoIssue: row.AutoIssueOnCompletion,
			Orientation: Orientation(row.Orientation), CodePrefix: row.CodePrefix,
			// What the stored object leaves out keeps its default.
			Transcript: defaultTranscript(),
		},
	}
	if err := json.Unmarshal(row.Elements, &t.Elements); err != nil {
		return Template{}, fmt.Errorf("certificate.mapTemplate: elements: %w", err)
	}
	if err := json.Unmarshal(row.TranscriptConfig, &t.Transcript); err != nil {
		return Template{}, fmt.Errorf("certificate.mapTemplate: transcript: %w", err)
	}
	// The table's CHECK allows all four columns or none.
	if row.BackgroundStorageKey != nil && row.BackgroundMime != nil && row.BackgroundWidth != nil && row.BackgroundHeight != nil {
		t.Background = &Background{
			Key: *row.BackgroundStorageKey, Mime: *row.BackgroundMime,
			Width: int(*row.BackgroundWidth), Height: int(*row.BackgroundHeight),
		}
	}
	return t, nil
}

// ---- certificates ----

func (s queries) CreateCertificate(ctx context.Context, c Certificate) (Certificate, bool, error) {
	metadata, err := json.Marshal(c.Print)
	if err != nil {
		return Certificate{}, false, fmt.Errorf("certificate.CreateCertificate: %w", err)
	}
	grades, err := json.Marshal(c.Grades)
	if err != nil {
		return Certificate{}, false, fmt.Errorf("certificate.CreateCertificate: %w", err)
	}
	row, err := s.q.CreateCertificate(ctx, sqlcdb.CreateCertificateParams{
		ID: c.ID, CourseID: c.CourseID, TemplateID: c.TemplateID, UserID: c.UserID, CertificateCode: c.Code,
		RecipientName: c.RecipientName, CourseTitle: c.CourseTitle, InstitutionName: c.InstitutionName,
		CompletionDate: c.CompletionDate, FinalGrade: c.FinalGrade, GradeSnapshot: grades, IssuedBy: c.IssuedBy,
		IssuedAt: c.IssuedAt, Metadata: metadata,
	})
	return mapChanged("CreateCertificate", row, err)
}

func (s queries) GetCertificate(ctx context.Context, id uuid.UUID) (Certificate, error) {
	row, err := s.q.GetCertificate(ctx, id)
	if err != nil {
		return Certificate{}, translate("GetCertificate", err)
	}
	return mapCertificate(row)
}

func (s queries) GetCertificateByCode(ctx context.Context, code string) (Certificate, error) {
	row, err := s.q.GetCertificateByCode(ctx, code)
	if err != nil {
		return Certificate{}, translate("GetCertificateByCode", err)
	}
	return mapCertificate(certificateRow(row).full())
}

func (s queries) GetUserCertificate(ctx context.Context, courseID, userID uuid.UUID) (Certificate, error) {
	row, err := s.q.GetCertificateByCourseAndUser(ctx, sqlcdb.GetCertificateByCourseAndUserParams{CourseID: courseID, UserID: userID})
	if err != nil {
		return Certificate{}, translate("GetUserCertificate", err)
	}
	return mapCertificate(row)
}

func (s queries) ListCourseCertificates(ctx context.Context, courseID uuid.UUID) ([]Certificate, error) {
	rows, err := s.q.ListCertificatesByCourse(ctx, courseID)
	if err != nil {
		return nil, translate("ListCourseCertificates", err)
	}
	return mapCertificates(rows, func(row sqlcdb.ListCertificatesByCourseRow) certificateRow { return certificateRow(row) })
}

func (s queries) ListUserCertificates(ctx context.Context, userID uuid.UUID) ([]Certificate, error) {
	rows, err := s.q.ListCertificatesByUser(ctx, userID)
	if err != nil {
		return nil, translate("ListUserCertificates", err)
	}
	return mapCertificates(rows, func(row sqlcdb.ListCertificatesByUserRow) certificateRow { return certificateRow(row) })
}

func (s queries) RevokeCertificate(ctx context.Context, id, actorID uuid.UUID, at time.Time, reason string) (Certificate, bool, error) {
	row, err := s.q.RevokeCertificate(ctx, sqlcdb.RevokeCertificateParams{
		ID: id, RevokedAt: at, RevokedBy: &actorID, RevokeReason: reason,
	})
	return mapChanged("RevokeCertificate", row, err)
}

func (s queries) ReinstateCertificate(ctx context.Context, id uuid.UUID) (Certificate, bool, error) {
	row, err := s.q.ReinstateCertificate(ctx, id)
	return mapChanged("ReinstateCertificate", row, err)
}

// mapChanged maps the row of a conditional write, which returns no row when it
// changed nothing.
func mapChanged(operation string, row sqlcdb.Certificate, err error) (Certificate, bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return Certificate{}, false, nil
	}
	if err != nil {
		return Certificate{}, false, translate(operation, err)
	}
	c, err := mapCertificate(row)
	return c, err == nil, err
}

// certificateRow is a row of the queries that leave the grade snapshot out.
type certificateRow sqlcdb.GetCertificateByCodeRow

func (r certificateRow) full() sqlcdb.Certificate {
	return sqlcdb.Certificate{
		ID: r.ID, CourseID: r.CourseID, TemplateID: r.TemplateID, UserID: r.UserID, CertificateCode: r.CertificateCode,
		RecipientName: r.RecipientName, CourseTitle: r.CourseTitle, InstitutionName: r.InstitutionName,
		CompletionDate: r.CompletionDate, FinalGrade: r.FinalGrade, GradeSnapshot: []byte("{}"), IssuedBy: r.IssuedBy,
		IssuedAt: r.IssuedAt, RevokedAt: r.RevokedAt, RevokedBy: r.RevokedBy, RevokeReason: r.RevokeReason, Metadata: r.Metadata,
	}
}

func mapCertificates[R any](rows []R, lean func(R) certificateRow) ([]Certificate, error) {
	out := make([]Certificate, len(rows))
	for i, row := range rows {
		c, err := mapCertificate(lean(row).full())
		if err != nil {
			return nil, err
		}
		out[i] = c
	}
	return out, nil
}

func mapCertificate(row sqlcdb.Certificate) (Certificate, error) {
	c := Certificate{
		ID: row.ID, CourseID: row.CourseID, TemplateID: row.TemplateID, UserID: row.UserID, Code: row.CertificateCode,
		RecipientName: row.RecipientName, CourseTitle: row.CourseTitle, InstitutionName: row.InstitutionName,
		CompletionDate: row.CompletionDate, FinalGrade: row.FinalGrade, IssuedBy: row.IssuedBy, IssuedAt: row.IssuedAt,
		RevokedAt: row.RevokedAt, RevokedBy: row.RevokedBy, RevokeReason: row.RevokeReason,
	}
	if err := json.Unmarshal(row.Metadata, &c.Print); err != nil {
		return Certificate{}, fmt.Errorf("certificate.mapCertificate: metadata: %w", err)
	}
	if err := json.Unmarshal(row.GradeSnapshot, &c.Grades); err != nil {
		return Certificate{}, fmt.Errorf("certificate.mapCertificate: grades: %w", err)
	}
	return c, nil
}
