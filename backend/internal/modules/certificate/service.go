package certificate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// MaxIssueBatch is the largest number of students of one manual issue.
	MaxIssueBatch      = 200
	maxReasonRunes     = 500
	fileCleanupTimeout = 10 * time.Second
	verifyPath         = "/certificates/verify/"
)

// Dependencies bundles the collaborators of Service.
type Dependencies struct {
	Store       Store
	Authorizer  Authorizer
	Courses     Courses
	Directory   Directory
	Completions Completions
	Grades      Grades
	Institution Institution
	Files       Files
	Publisher   Publisher
	// FrontendOrigin is the origin of the web app, where the verification page is.
	FrontendOrigin string
	// SettleDelay is how long automatic issuing waits after a course was
	// completed. Handing in a quiz publishes its submission and its grade as two
	// independent events; without the wait, a certificate triggered by the first
	// could miss the grade carried by the second.
	SettleDelay time.Duration
	Logger      *slog.Logger
}

// Service implements certificate templates, issuing, download and verification.
type Service struct {
	store       Store
	authorizer  Authorizer
	courses     Courses
	directory   Directory
	completions Completions
	grades      Grades
	institution Institution
	files       Files
	publisher   Publisher
	origin      string
	settleDelay time.Duration
	logger      *slog.Logger
	now         func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	logger := deps.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{
		store: deps.Store, authorizer: deps.Authorizer, courses: deps.Courses, directory: deps.Directory,
		completions: deps.Completions, grades: deps.Grades, institution: deps.Institution, files: deps.Files,
		publisher: deps.Publisher, origin: strings.TrimRight(deps.FrontendOrigin, "/"),
		settleDelay: deps.SettleDelay, logger: logger, now: time.Now,
	}
}

// VerifyURL is the public page that proves the certificate with code.
func (s *Service) VerifyURL(code string) string {
	return s.origin + verifyPath + url.PathEscape(code)
}

// ---- permissions ----

// courseFor returns the course if actorID holds one of capabilities on it.
func (s *Service) courseFor(ctx context.Context, actorID, courseID uuid.UUID, capabilities ...string) (Course, error) {
	course, err := s.courses.Course(ctx, courseID)
	if err != nil {
		return Course{}, err
	}
	allowed, err := s.canAny(ctx, actorID, courseID, capabilities...)
	if err != nil {
		return Course{}, err
	}
	if !allowed {
		return Course{}, fmt.Errorf("missing %s: %w", strings.Join(capabilities, " or "), apperr.ErrForbidden)
	}
	return course, nil
}

func (s *Service) canAny(ctx context.Context, actorID, courseID uuid.UUID, capabilities ...string) (bool, error) {
	for _, capability := range capabilities {
		allowed, err := s.authorizer.Can(ctx, actorID, capability, rbac.ContextCourse, &courseID)
		if err != nil || allowed {
			return allowed, err
		}
	}
	return false, nil
}

// ---- template ----

// Template returns the template of courseID, or the default one while none is stored.
func (s *Service) Template(ctx context.Context, actorID, courseID uuid.UUID) (TemplateView, error) {
	course, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit)
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.Template: %w", err)
	}
	locale, err := s.locale(ctx, course)
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.Template: %w", err)
	}
	template, err := s.store.GetTemplate(ctx, courseID)
	if errors.Is(err, apperr.ErrNotFound) {
		template, err = defaultTemplate(course, locale), nil
	}
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.Template: %w", err)
	}
	return newTemplateView(template, locale), nil
}

func newTemplateView(t Template, locale string) TemplateView {
	t.Transcript = t.Transcript.withScale(locale)
	return TemplateView{Template: t, Defaults: defaultLayouts(locale), DefaultScale: defaultGradeScale(locale)}
}

// SaveTemplate stores the settings and elements of the template of courseID.
func (s *Service) SaveTemplate(ctx context.Context, actorID, courseID uuid.UUID, in TemplateSettings) (TemplateView, error) {
	course, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit)
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.SaveTemplate: %w", err)
	}
	settings, err := normalizeSettings(in)
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.SaveTemplate: %w", err)
	}
	locale, err := s.locale(ctx, course)
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.SaveTemplate: %w", err)
	}
	settings.Transcript = settings.Transcript.withScale(locale)
	var saved Template
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := lockOrCreate(ctx, q, defaultTemplate(course, locale), actorID); lockErr != nil {
			return lockErr
		}
		var updateErr error
		saved, updateErr = q.UpdateTemplate(ctx, courseID, settings, actorID)
		return updateErr
	})
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.SaveTemplate: %w", err)
	}
	s.publish(ctx, TemplateUpdated{CourseID: courseID, ActorID: actorID, OccurredAt: s.now().UTC()})
	return newTemplateView(saved, locale), nil
}

// lockOrCreate locks the stored template of a course, storing initial first if
// there is none.
func lockOrCreate(ctx context.Context, q Querier, initial Template, actorID uuid.UUID) (Template, error) {
	found, err := q.LockTemplate(ctx, initial.CourseID)
	if !errors.Is(err, apperr.ErrNotFound) {
		return found, err
	}
	if initial.ID, err = uuid.NewV7(); err != nil {
		return Template{}, err
	}
	if err = q.CreateTemplate(ctx, initial, actorID); err != nil {
		return Template{}, err
	}
	return q.LockTemplate(ctx, initial.CourseID)
}

// ---- background ----

// AuthorizeTemplate checks that actorID may edit the template of courseID.
// Handlers call it before they read an uploaded body.
func (s *Service) AuthorizeTemplate(ctx context.Context, actorID, courseID uuid.UUID) error {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit); err != nil {
		return fmt.Errorf("certificate.AuthorizeTemplate: %w", err)
	}
	return nil
}

// SetBackground checks and stores a background image, and deletes the image it
// replaces once the change is committed.
func (s *Service) SetBackground(ctx context.Context, actorID, courseID uuid.UUID, raw []byte) (TemplateView, error) {
	course, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit)
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.SetBackground: %w", err)
	}
	img, err := checkBackground(raw)
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.SetBackground: %w", err)
	}
	locale, err := s.locale(ctx, course)
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.SetBackground: %w", err)
	}
	name, err := imagecheck.ObjectName(img.Format)
	if err != nil {
		return TemplateView{}, fmt.Errorf("certificate.SetBackground: %w", err)
	}
	next := Background{Key: backgroundPrefix + name, Mime: img.ContentType, Width: img.Width, Height: img.Height}
	if _, err = s.files.Put(ctx, next.Key, bytes.NewReader(img.Data), int64(len(img.Data)), next.Mime); err != nil {
		return TemplateView{}, fmt.Errorf("certificate.SetBackground: store: %w", err)
	}

	var replaced *Background
	var saved Template
	err = s.store.InTx(ctx, func(q Querier) error {
		current, txErr := lockOrCreate(ctx, q, defaultTemplate(course, locale), actorID)
		if txErr != nil {
			return txErr
		}
		replaced = current.Background
		saved, txErr = q.SetBackground(ctx, courseID, &next, actorID)
		return txErr
	})
	if err != nil {
		s.deleteFile(ctx, &next)
		return TemplateView{}, fmt.Errorf("certificate.SetBackground: %w", err)
	}
	s.deleteFile(ctx, replaced)
	s.publish(ctx, TemplateUpdated{CourseID: courseID, ActorID: actorID, OccurredAt: s.now().UTC()})
	return newTemplateView(saved, locale), nil
}

// RemoveBackground removes the background image, if there is one.
func (s *Service) RemoveBackground(ctx context.Context, actorID, courseID uuid.UUID) error {
	if err := s.AuthorizeTemplate(ctx, actorID, courseID); err != nil {
		return err
	}
	var removed *Background
	err := s.store.InTx(ctx, func(q Querier) error {
		current, err := q.LockTemplate(ctx, courseID)
		if errors.Is(err, apperr.ErrNotFound) {
			return nil
		}
		if err != nil || current.Background == nil {
			return err
		}
		removed = current.Background
		_, err = q.SetBackground(ctx, courseID, nil, actorID)
		return err
	})
	if err != nil {
		return fmt.Errorf("certificate.RemoveBackground: %w", err)
	}
	if removed != nil {
		s.deleteFile(ctx, removed)
		s.publish(ctx, TemplateUpdated{CourseID: courseID, ActorID: actorID, OccurredAt: s.now().UTC()})
	}
	return nil
}

// OpenBackground opens the background image for the editor. The caller closes
// its Body.
func (s *Service) OpenBackground(ctx context.Context, actorID, courseID uuid.UUID) (BackgroundFile, error) {
	if err := s.AuthorizeTemplate(ctx, actorID, courseID); err != nil {
		return BackgroundFile{}, err
	}
	template, err := s.store.GetTemplate(ctx, courseID)
	if err != nil {
		return BackgroundFile{}, fmt.Errorf("certificate.OpenBackground: %w", err)
	}
	if template.Background == nil {
		return BackgroundFile{}, fmt.Errorf("certificate.OpenBackground: %w", apperr.ErrNotFound)
	}
	body, info, err := s.files.Open(ctx, template.Background.Key)
	if err != nil {
		return BackgroundFile{}, fmt.Errorf("certificate.OpenBackground: %w", err)
	}
	return BackgroundFile{Body: body, ContentType: template.Background.Mime, Size: info.Size}, nil
}

func (s *Service) deleteFile(ctx context.Context, background *Background) {
	if background == nil {
		return
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), fileCleanupTimeout)
	defer cancel()
	if err := s.files.Delete(cleanup, background.Key); err != nil {
		s.logger.WarnContext(ctx, "remove unused certificate background",
			slog.String("key", background.Key), slog.Any("error", err))
	}
}

// ---- documents ----

// Preview renders in, saved or not, with sample data.
func (s *Service) Preview(ctx context.Context, actorID, courseID uuid.UUID, in TemplateSettings) (Document, error) {
	course, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit)
	if err != nil {
		return Document{}, fmt.Errorf("certificate.Preview: %w", err)
	}
	settings, err := normalizeSettings(in)
	if err != nil {
		return Document{}, fmt.Errorf("certificate.Preview: %w", err)
	}
	facts, err := s.facts(ctx, course)
	if err != nil {
		return Document{}, fmt.Errorf("certificate.Preview: %w", err)
	}
	stored, err := s.store.GetTemplate(ctx, courseID)
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		return Document{}, fmt.Errorf("certificate.Preview: %w", err)
	}
	recipients, err := s.directory.Recipients(ctx, []uuid.UUID{actorID})
	if err != nil {
		return Document{}, fmt.Errorf("certificate.Preview: %w", err)
	}
	name := "Nama Lengkap Peserta"
	if facts.locale == LocaleEN {
		name = "Full Name of Student"
	}
	now := s.now()
	settings.Transcript = settings.Transcript.withScale(facts.locale)
	grades := newGradeSnapshot(sampleGrades(facts.locale), settings.Transcript.GradeScale)
	sample := Certificate{
		CourseID: courseID, Code: SampleCode, RecipientName: name, CourseTitle: course.Title,
		InstitutionName: facts.institution, CompletionDate: now, FinalGrade: grades.finalGrade(), Grades: grades, IssuedAt: now,
		Print: PrintSettings{Locale: facts.locale, TimeZone: recipients[actorID].TimeZone},
	}
	stored.TemplateSettings = settings
	return s.render(ctx, stored, sample)
}

// Download renders the certificate id for its holder or for staff who may edit
// the course. A revoked certificate is refused to the holder, and marked as
// revoked for staff.
func (s *Service) Download(ctx context.Context, actorID, id uuid.UUID) (Document, error) {
	c, err := s.store.GetCertificate(ctx, id)
	if err != nil {
		return Document{}, fmt.Errorf("certificate.Download: %w", err)
	}
	holder := c.UserID == actorID
	if !holder || c.Revoked() {
		staff, canErr := s.canAny(ctx, actorID, c.CourseID, CapCourseEdit)
		if canErr != nil {
			return Document{}, fmt.Errorf("certificate.Download: %w", canErr)
		}
		switch {
		case staff:
		case holder:
			return Document{}, fmt.Errorf("certificate.Download: %w",
				apperr.Forbidden(CodeRevoked, "this certificate was revoked and can no longer be downloaded"))
		default:
			return Document{}, fmt.Errorf("certificate.Download: not the holder: %w", apperr.ErrForbidden)
		}
	}
	template, err := s.store.GetTemplate(ctx, c.CourseID)
	if errors.Is(err, apperr.ErrNotFound) {
		template, err = defaultTemplate(Course{ID: c.CourseID}, c.Print.Locale), nil
	}
	if err != nil {
		return Document{}, fmt.Errorf("certificate.Download: %w", err)
	}
	return s.render(ctx, template, c)
}

func (s *Service) render(ctx context.Context, t Template, c Certificate) (Document, error) {
	p := page{
		Title: t.Title, Orientation: t.Orientation, Elements: t.Elements,
		RecipientName: c.RecipientName, CourseTitle: c.CourseTitle, InstitutionName: c.InstitutionName,
		CompletionDay: c.CompletionDay(), FinalGrade: c.FinalGrade, FinalLetter: c.Grades.Letter, FinalPredicate: c.Grades.Predicate,
		Code: c.Code, VerifyURL: s.VerifyURL(c.Code), IssuedAt: c.IssuedAt, Locale: c.Print.Locale, Revoked: c.Revoked(),
	}
	if t.Transcript.Enabled && c.Grades.taken() {
		p.Transcript = &transcript{Config: t.Transcript, Grades: c.Grades}
	}
	if p.Title == "" {
		p.Title = c.CourseTitle
	}
	if t.Background != nil {
		raw, err := s.readBackground(ctx, t.Background)
		if err != nil {
			return Document{}, err
		}
		p.Background, p.BackgroundMime = raw, t.Background.Mime
	}
	content, err := renderPDF(p)
	if err != nil {
		return Document{}, err
	}
	return Document{Filename: strings.ToLower(c.Code) + ".pdf", Content: content}, nil
}

// readBackground returns nil for a file that is gone from storage, so that the
// certificate is still available, with the built-in frame.
func (s *Service) readBackground(ctx context.Context, background *Background) (raw []byte, err error) {
	body, _, err := s.files.Open(ctx, background.Key)
	if errors.Is(err, apperr.ErrNotFound) {
		s.logger.WarnContext(ctx, "certificate background is missing from storage", slog.String("key", background.Key))
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("certificate.readBackground: %w", err)
	}
	defer func() {
		if closeErr := body.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("certificate.readBackground: %w", closeErr)
		}
	}()
	if raw, err = io.ReadAll(io.LimitReader(body, MaxBackgroundSize)); err != nil {
		return nil, fmt.Errorf("certificate.readBackground: %w", err)
	}
	return raw, nil
}

// ---- issuing ----

// courseFacts are the parts of a snapshot that every certificate of a course shares.
type courseFacts struct {
	course      Course
	institution string
	locale      string
}

func (s *Service) facts(ctx context.Context, course Course) (courseFacts, error) {
	institution, err := s.institution.Name(ctx)
	if err != nil {
		return courseFacts{}, err
	}
	locale, err := s.locale(ctx, course)
	if err != nil {
		return courseFacts{}, err
	}
	return courseFacts{course: course, institution: strings.TrimSpace(institution), locale: locale}, nil
}

// locale is the language of the documents of course: its own language if it
// forces one, otherwise that of the site.
func (s *Service) locale(ctx context.Context, course Course) (string, error) {
	language := course.ForceLanguage
	if language == "" {
		var err error
		if language, err = s.institution.DefaultLocale(ctx); err != nil {
			return "", err
		}
	}
	if language == LocaleID || strings.HasPrefix(language, LocaleID+"-") {
		return LocaleID, nil
	}
	return LocaleEN, nil
}

// Issue issues certificates to students of courseID by hand. Students who have a
// valid one keep it, and a revoked one is reinstated.
func (s *Service) Issue(ctx context.Context, actorID, courseID uuid.UUID, userIDs []uuid.UUID) (IssueResult, error) {
	course, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit, CapGradebookEdit)
	if err != nil {
		return IssueResult{}, fmt.Errorf("certificate.Issue: %w", err)
	}
	ids := unique(userIDs)
	if len(ids) == 0 {
		return IssueResult{}, apperr.Invalid("user_ids", "must name at least one student")
	}
	if len(ids) > MaxIssueBatch {
		return IssueResult{}, apperr.Invalid("user_ids", fmt.Sprintf("must not name more than %d students", MaxIssueBatch))
	}
	template, err := s.store.GetTemplate(ctx, courseID)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && !template.Enabled) {
		return IssueResult{}, apperr.Conflict(CodeDisabled, "certificates are not enabled for this course")
	}
	if err != nil {
		return IssueResult{}, fmt.Errorf("certificate.Issue: %w", err)
	}
	students, err := s.courses.Students(ctx, courseID, ids)
	if err != nil {
		return IssueResult{}, fmt.Errorf("certificate.Issue: %w", err)
	}
	if len(unique(students)) != len(ids) {
		return IssueResult{}, apperr.Invalid("user_ids", "must all be students enrolled in the course")
	}
	drafts, err := s.drafts(ctx, course, template, ids)
	if err != nil {
		return IssueResult{}, fmt.Errorf("certificate.Issue: %w", err)
	}

	result := IssueResult{Certificates: make([]Certificate, 0, len(drafts))}
	for _, draft := range drafts {
		draft.IssuedBy = &actorID
		c, created, err := s.create(ctx, draft, template.CodePrefix)
		if err != nil {
			return IssueResult{}, fmt.Errorf("certificate.Issue: %w", err)
		}
		if created {
			result.Issued++
			result.Certificates = append(result.Certificates, c)
			continue
		}
		c, reinstated, err := s.reinstate(ctx, actorID, c)
		if err != nil {
			return IssueResult{}, fmt.Errorf("certificate.Issue: %w", err)
		}
		if reinstated {
			result.Reinstated++
		} else {
			result.Existing++
		}
		result.Certificates = append(result.Certificates, c)
	}
	return result, nil
}

// issueAutomatically issues the certificate of a student who completed courseID,
// if the course asks for that. It never touches an existing certificate: one
// that a person revoked stays revoked.
func (s *Service) issueAutomatically(ctx context.Context, courseID, userID uuid.UUID) error {
	template, err := s.store.GetTemplate(ctx, courseID)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && (!template.Enabled || !template.AutoIssue)) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.store.GetUserCertificate(ctx, courseID, userID)
	if !errors.Is(err, apperr.ErrNotFound) {
		return err // they have one, or the lookup failed
	}
	students, err := s.courses.Students(ctx, courseID, []uuid.UUID{userID})
	if err != nil {
		return err
	}
	if len(students) == 0 {
		return nil // for example a teacher trying out the activities
	}
	completedAt, err := s.completions.CourseCompletedAt(ctx, courseID, userID)
	if err != nil {
		return err
	}
	if completedAt == nil {
		return nil // reopened in the meantime
	}
	course, err := s.courses.Course(ctx, courseID)
	if err != nil {
		return err
	}
	drafts, err := s.drafts(ctx, course, template, []uuid.UUID{userID})
	if err != nil {
		return err
	}
	for _, draft := range drafts {
		draft.CompletionDate = *completedAt
		draft.Print.Automatic = true
		if _, _, err := s.create(ctx, draft, template.CodePrefix); err != nil {
			return err
		}
	}
	return nil
}

// drafts takes the snapshot for userIDs, without id and code.
func (s *Service) drafts(ctx context.Context, course Course, template Template, userIDs []uuid.UUID) ([]Certificate, error) {
	facts, err := s.facts(ctx, course)
	if err != nil {
		return nil, err
	}
	recipients, err := s.directory.Recipients(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	// The grades are always frozen, so that a second page enabled later also
	// works for the certificates issued before.
	reports, err := s.grades.Reports(ctx, course.ID, userIDs)
	if err != nil {
		return nil, err
	}
	scale := template.Transcript.withScale(facts.locale).GradeScale
	now := s.now().UTC()
	out := make([]Certificate, 0, len(userIDs))
	for _, userID := range userIDs {
		recipient, ok := recipients[userID]
		if !ok || strings.TrimSpace(recipient.Name) == "" {
			return nil, fmt.Errorf("certificate: no name for user %s: %w", userID, apperr.ErrNotFound)
		}
		completedAt, err := s.completions.CourseCompletedAt(ctx, course.ID, userID)
		if err != nil {
			return nil, err
		}
		if completedAt == nil {
			// Issued by hand before, or without, completion tracking.
			completedAt = &now
		}
		grades := newGradeSnapshot(reports[userID], scale)
		out = append(out, Certificate{
			CourseID: course.ID, TemplateID: &template.ID, UserID: userID,
			RecipientName: strings.TrimSpace(recipient.Name), CourseTitle: course.Title, InstitutionName: facts.institution,
			CompletionDate: completedAt.UTC(), FinalGrade: grades.finalGrade(), Grades: grades, IssuedAt: now,
			Print: PrintSettings{Locale: facts.locale, TimeZone: recipient.TimeZone},
		})
	}
	return out, nil
}

// create stores draft under a new code. When the user already has a certificate
// in the course it returns that one and false.
func (s *Service) create(ctx context.Context, draft Certificate, prefix string) (Certificate, bool, error) {
	var err error
	if draft.ID, err = uuid.NewV7(); err != nil {
		return Certificate{}, false, err
	}
	year := draft.IssuedAt.In(draft.Print.location()).Year()
	for range maxCodeAttempts {
		if draft.Code, err = newCode(prefix, year); err != nil {
			return Certificate{}, false, err
		}
		c, created, createErr := s.store.CreateCertificate(ctx, draft)
		if errors.Is(createErr, errCodeTaken) {
			err = createErr
			continue
		}
		if createErr != nil {
			return Certificate{}, false, createErr
		}
		if !created {
			existing, getErr := s.store.GetUserCertificate(ctx, draft.CourseID, draft.UserID)
			return existing, false, getErr
		}
		s.publish(ctx, CertificateIssued{
			CertificateID: c.ID, CourseID: c.CourseID, UserID: c.UserID, RecipientName: c.RecipientName,
			Code: c.Code, CourseTitle: c.CourseTitle, ActorID: c.IssuedBy, OccurredAt: c.IssuedAt,
		})
		return c, true, nil
	}
	return Certificate{}, false, err
}

// reinstate makes c valid again and reports whether it was revoked.
func (s *Service) reinstate(ctx context.Context, actorID uuid.UUID, c Certificate) (Certificate, bool, error) {
	if !c.Revoked() {
		return c, false, nil
	}
	valid, changed, err := s.store.ReinstateCertificate(ctx, c.ID)
	if err != nil {
		return Certificate{}, false, err
	}
	if !changed {
		// Someone else reinstated it in the meantime.
		c, err = s.store.GetCertificate(ctx, c.ID)
		return c, false, err
	}
	s.publish(ctx, CertificateReinstated{
		CertificateID: valid.ID, CourseID: valid.CourseID, UserID: valid.UserID, RecipientName: valid.RecipientName,
		Code: valid.Code, CourseTitle: valid.CourseTitle, ActorID: actorID, OccurredAt: s.now().UTC(),
	})
	return valid, true, nil
}

// certificateFor returns the certificate if actorID may manage it.
func (s *Service) certificateFor(ctx context.Context, actorID, id uuid.UUID) (Certificate, error) {
	c, err := s.store.GetCertificate(ctx, id)
	if err != nil {
		return Certificate{}, err
	}
	if _, err := s.courseFor(ctx, actorID, c.CourseID, CapCourseEdit, CapGradebookEdit); err != nil {
		return Certificate{}, err
	}
	return c, nil
}

// Revoke makes the certificate id invalid. The reason is public.
func (s *Service) Revoke(ctx context.Context, actorID, id uuid.UUID, reason string) (Certificate, error) {
	if _, err := s.certificateFor(ctx, actorID, id); err != nil {
		return Certificate{}, fmt.Errorf("certificate.Revoke: %w", err)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Certificate{}, apperr.Invalid("reason", "must not be blank")
	}
	if utf8.RuneCountInString(reason) > maxReasonRunes || hasControl(reason, true) {
		return Certificate{}, apperr.Invalid("reason", fmt.Sprintf("must be plain text of at most %d characters", maxReasonRunes))
	}
	now := s.now().UTC()
	revoked, changed, err := s.store.RevokeCertificate(ctx, id, actorID, now, reason)
	if err != nil {
		return Certificate{}, fmt.Errorf("certificate.Revoke: %w", err)
	}
	if !changed {
		return Certificate{}, apperr.Conflict(CodeAlreadyRevoked, "this certificate is revoked already")
	}
	s.publish(ctx, CertificateRevoked{
		CertificateID: revoked.ID, CourseID: revoked.CourseID, UserID: revoked.UserID, RecipientName: revoked.RecipientName,
		Code: revoked.Code, CourseTitle: revoked.CourseTitle, ActorID: actorID, Reason: reason, OccurredAt: now,
	})
	return revoked, nil
}

// Reinstate makes the revoked certificate id valid again.
func (s *Service) Reinstate(ctx context.Context, actorID, id uuid.UUID) (Certificate, error) {
	c, err := s.certificateFor(ctx, actorID, id)
	if err != nil {
		return Certificate{}, fmt.Errorf("certificate.Reinstate: %w", err)
	}
	valid, changed, err := s.reinstate(ctx, actorID, c)
	if err != nil {
		return Certificate{}, fmt.Errorf("certificate.Reinstate: %w", err)
	}
	if !changed {
		return Certificate{}, apperr.Conflict(CodeNotRevoked, "this certificate is not revoked")
	}
	return valid, nil
}

// ---- reading ----

// CourseCertificates lists the certificates of courseID for its staff.
func (s *Service) CourseCertificates(ctx context.Context, actorID, courseID uuid.UUID) ([]Certificate, error) {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit, CapGradebookEdit); err != nil {
		return nil, fmt.Errorf("certificate.CourseCertificates: %w", err)
	}
	items, err := s.store.ListCourseCertificates(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("certificate.CourseCertificates: %w", err)
	}
	return items, nil
}

// MyCertificates lists the certificates of userID in every course.
func (s *Service) MyCertificates(ctx context.Context, userID uuid.UUID) ([]Certificate, error) {
	items, err := s.store.ListUserCertificates(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("certificate.MyCertificates: %w", err)
	}
	return items, nil
}

// MyCourseCertificate returns the certificate of userID in courseID. It stays
// readable after they left the course; without one they must be able to read it.
func (s *Service) MyCourseCertificate(ctx context.Context, userID, courseID uuid.UUID) (CourseStatus, error) {
	status := CourseStatus{CourseID: courseID}
	c, err := s.store.GetUserCertificate(ctx, courseID, userID)
	switch {
	case err == nil:
		status.Certificate = &c
	case errors.Is(err, apperr.ErrNotFound):
		if _, err = s.courseFor(ctx, userID, courseID, CapCourseRead); err != nil {
			return CourseStatus{}, fmt.Errorf("certificate.MyCourseCertificate: %w", err)
		}
	default:
		return CourseStatus{}, fmt.Errorf("certificate.MyCourseCertificate: %w", err)
	}
	template, err := s.store.GetTemplate(ctx, courseID)
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		return CourseStatus{}, fmt.Errorf("certificate.MyCourseCertificate: %w", err)
	}
	status.Enabled = template.Enabled
	return status, nil
}

// Verify looks a certificate up by its code, for anyone. Callers show only what
// the document itself states.
func (s *Service) Verify(ctx context.Context, rawCode string) (Certificate, error) {
	code, ok := normalizeCode(rawCode)
	if !ok {
		return Certificate{}, fmt.Errorf("certificate.Verify: malformed code: %w", apperr.ErrNotFound)
	}
	c, err := s.store.GetCertificateByCode(ctx, code)
	if err != nil {
		return Certificate{}, fmt.Errorf("certificate.Verify: %w", err)
	}
	return c, nil
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

func formatGrade(percent float64) string { return fmt.Sprintf("%.2f%%", percent) }

func unique(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id != uuid.Nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

var _ Files = storage.Store(nil)
