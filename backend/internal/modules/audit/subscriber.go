package audit

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/certificate"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Subscribe records the high-impact actions announced on bus. The returned
// function removes the subscriptions.
func (s *Service) Subscribe(bus *eventbus.Bus) (unsubscribe func()) {
	removers := []func(){
		on(s, bus, iam.EventRoleAssigned, func(ctx context.Context, e iam.RoleAssigned) []Record {
			return s.roleChanged(ctx, e.RoleChange, ActionRoleAssigned, "Memberikan peran %s kepada %s", "Assigned the role %s to %s")
		}),
		on(s, bus, iam.EventRoleRevoked, func(ctx context.Context, e iam.RoleRevoked) []Record {
			return s.roleChanged(ctx, e.RoleChange, ActionRoleRevoked, "Mencabut peran %s dari %s", "Revoked the role %s from %s")
		}),
		on(s, bus, iam.EventUserSuspended, func(ctx context.Context, e iam.UserSuspended) []Record {
			return s.accountChanged(ctx, e.AccountChange, ActionUserSuspended, "Menangguhkan akun %s", "Suspended the account of %s")
		}),
		on(s, bus, iam.EventUserActivated, func(ctx context.Context, e iam.UserActivated) []Record {
			return s.accountChanged(ctx, e.AccountChange, ActionUserActivated, "Mengaktifkan kembali akun %s", "Reactivated the account of %s")
		}),
		on(s, bus, iam.EventUserDeleted, func(ctx context.Context, e iam.UserDeleted) []Record {
			return s.accountChanged(ctx, e.AccountChange, ActionUserDeleted, "Menghapus akun %s", "Deleted the account of %s")
		}),
		on(s, bus, iam.EventUserPasswordChanged, func(ctx context.Context, e iam.UserPasswordChanged) []Record {
			return s.accountChanged(ctx, e.AccountChange, ActionUserPasswordReset, "Mengatur ulang kata sandi akun %s", "Reset the password of %s")
		}),
		on(s, bus, iam.EventUserSignInChanged, s.signInChanged),
		on(s, bus, iam.EventSMTPSettingsUpdated, s.smtpUpdated),
		on(s, bus, iam.EventAuthSettingsUpdated, s.authUpdated),
		on(s, bus, gradebook.EventGradeOverridden, s.gradeOverridden),
		on(s, bus, quiz.EventAttemptsDeleted, s.attemptsDeleted),
		on(s, bus, quiz.EventProctorAction, s.proctorAction),
		on(s, bus, site.EventSettingsUpdated, s.siteUpdated),
		on(s, bus, site.EventLegalPageUpdated, s.legalPageUpdated),
		on(s, bus, site.EventHomepagePublished, s.homepagePublished),
		on(s, bus, site.EventHomepageReset, s.homepageReset),
		on(s, bus, certificate.EventCertificateIssued, s.certificateIssued),
		on(s, bus, certificate.EventCertificateRevoked, s.certificateRevoked),
		on(s, bus, certificate.EventCertificateReinstated, s.certificateReinstated),
	}
	return func() {
		for _, remove := range removers {
			remove()
		}
	}
}

// on records what describe makes of every event of type E. The action itself is
// committed already, so an entry that cannot be written is logged with what it
// would have said, and nothing else fails.
func on[E eventbus.Event](s *Service, bus *eventbus.Bus, name string, describe func(context.Context, E) []Record) func() {
	return bus.Subscribe(name, func(ctx context.Context, event eventbus.Event) error {
		typed, ok := event.(E)
		if !ok {
			return fmt.Errorf("audit: %s carries a %T", name, event)
		}
		for _, record := range describe(ctx, typed) {
			if err := s.Record(ctx, record); err != nil {
				s.logger.ErrorContext(ctx, "audit entry lost",
					slog.String("action", record.Action), slog.String("actor_id", record.ActorID.String()),
					slog.String("resource_type", record.ResourceType), slog.String("resource_id", record.ResourceID),
					slog.Time("occurred_at", record.OccurredAt), slog.Any("error", err))
			}
		}
		return nil
	})
}

// pick returns the text in the default language of the portal.
func (s *Service) pick(ctx context.Context, indonesian, english string) string {
	if s.indonesian(ctx) {
		return indonesian
	}
	return english
}

// nameOf names an account by its name, its email, or at least its ID.
func nameOf(person Person, id uuid.UUID) string {
	switch {
	case strings.TrimSpace(person.Name) != "":
		return person.Name
	case person.Email != "":
		return person.Email
	}
	return id.String()
}

// inCourse adds the course to a sentence, if its title is known.
func (s *Service) inCourse(ctx context.Context, sentence, courseTitle string) string {
	if courseTitle == "" {
		return sentence
	}
	return fmt.Sprintf(s.pick(ctx, "%s di kursus %s", "%s in the course %s"), sentence, courseTitle)
}

func (s *Service) roleChanged(ctx context.Context, e iam.RoleChange, action, indonesian, english string) []Record {
	if e.ActorID == nil {
		// The system granted it, for example to someone who registered.
		return nil
	}
	target := s.person(ctx, e.UserID)
	summary := fmt.Sprintf(s.pick(ctx, indonesian, english), e.RoleSlug, nameOf(target, e.UserID))
	details := map[string]any{
		"role": e.RoleSlug, "user_id": e.UserID.String(), "user_name": target.Name, "user_email": target.Email,
	}
	if e.ContextType == rbac.ContextCourse && e.ContextID != nil {
		if title := s.courseTitle(ctx, *e.ContextID); title != "" {
			details["course_title"] = title
			summary = s.inCourse(ctx, summary, title)
		}
	}
	return []Record{{
		ActorID: *e.ActorID, Action: action, ResourceType: ResourceRoleAssignment, ResourceID: e.AssignmentID.String(),
		ContextType: e.ContextType, ContextID: e.ContextID, Summary: summary, Details: details, OccurredAt: e.OccurredAt,
	}}
}

func (s *Service) accountChanged(ctx context.Context, e iam.AccountChange, action, indonesian, english string) []Record {
	target := Person{Name: e.Name, Email: e.Email}
	return []Record{{
		ActorID: e.ActorID, Action: action, ResourceType: ResourceUser, ResourceID: e.UserID.String(),
		Summary:    fmt.Sprintf(s.pick(ctx, indonesian, english), nameOf(target, e.UserID)),
		Details:    map[string]any{"user_name": e.Name, "user_email": e.Email},
		OccurredAt: e.OccurredAt,
	}}
}

func (s *Service) signInChanged(ctx context.Context, e iam.UserSignInChanged) []Record {
	records := s.accountChanged(ctx, e.AccountChange, ActionUserSignInUpdated,
		"Mengubah pengaturan masuk akun %s", "Changed how %s signs in")
	records[0].Details["changed_fields"] = e.ChangedFields
	return records
}

func (s *Service) smtpUpdated(ctx context.Context, e iam.SMTPSettingsUpdated) []Record {
	if len(e.ChangedFields) == 0 {
		return nil
	}
	return []Record{{
		ActorID: e.ActorID, Action: ActionSMTPUpdated, ResourceType: ResourceSiteSettings, ResourceID: "smtp",
		Summary: s.pick(ctx, "Mengubah pengaturan server email (SMTP)", "Changed the mail server (SMTP) settings"),
		Details: map[string]any{
			"changed_fields": e.ChangedFields, "enabled": e.Enabled, "host": e.Host, "port": e.Port, "encryption": e.Encryption,
		},
		OccurredAt: e.OccurredAt,
	}}
}

var providerNames = map[string]string{
	iam.AreaGoogle: "Google", iam.AreaOIDC: "OpenID Connect", iam.AreaLDAP: "LDAP", iam.AreaCAS: "CAS",
}

func (s *Service) authUpdated(ctx context.Context, e iam.AuthSettingsUpdated) []Record {
	records := make([]Record, 0, len(e.Changes))
	for _, change := range e.Changes {
		record := Record{
			ActorID: e.ActorID, Action: ActionAuthProviderUpdated, ResourceType: ResourceAuthProvider, ResourceID: change.Area,
			Summary: fmt.Sprintf(s.pick(ctx, "Mengubah pengaturan masuk dengan %s", "Changed the settings of signing in with %s"),
				providerNames[change.Area]),
			Details: map[string]any{
				"provider": change.Area, "changed_fields": change.ChangedFields, "enabled": change.Enabled,
			},
			OccurredAt: e.OccurredAt,
		}
		if change.Host != "" {
			record.Details["host"] = change.Host
		}
		if change.Area == iam.AreaRegistration {
			record.Action, record.ResourceType = ActionRegistrationUpdated, ResourceSiteSettings
			record.Summary = s.pick(ctx, "Mengubah pengaturan pendaftaran akun", "Changed the settings of account registration")
			record.Details = map[string]any{"changed_fields": change.ChangedFields, "registration_mode": e.RegistrationMode}
		}
		records = append(records, record)
	}
	return records
}

func score(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }

func (s *Service) gradeOverridden(ctx context.Context, e gradebook.GradeOverridden) []Record {
	student := s.person(ctx, e.UserID)
	details := map[string]any{
		"item_id": e.ItemID.String(), "item_title": e.ItemTitle, "max_score": e.MaxScore,
		"user_id": e.UserID.String(), "user_name": student.Name, "user_email": student.Email,
		"raw_score": e.RawScore, "previous_override": e.PreviousOverride, "override_score": e.OverrideScore,
	}
	action := ActionGradeOverridden
	var summary string
	if e.OverrideScore == nil {
		action = ActionGradeOverrideRemoved
		summary = fmt.Sprintf(s.pick(ctx, "Menghapus nilai pengganti %s pada %s", "Removed the overridden grade of %s for %s"),
			nameOf(student, e.UserID), e.ItemTitle)
	} else {
		summary = fmt.Sprintf(s.pick(ctx, "Mengganti nilai %s pada %s menjadi %s dari %s", "Overrode the grade of %s for %s with %s out of %s"),
			nameOf(student, e.UserID), e.ItemTitle, score(*e.OverrideScore), score(e.MaxScore))
	}
	if title := s.courseTitle(ctx, e.CourseID); title != "" {
		details["course_title"] = title
		summary = s.inCourse(ctx, summary, title)
	}
	return []Record{{
		ActorID: e.ActorID, Action: action, ResourceType: ResourceGrade, ResourceID: e.ItemID.String() + ":" + e.UserID.String(),
		ContextType: rbac.ContextCourse, ContextID: &e.CourseID, Summary: summary, Details: details, OccurredAt: e.OccurredAt,
	}}
}

func (s *Service) attemptsDeleted(ctx context.Context, e quiz.AttemptsDeleted) []Record {
	details := map[string]any{
		"quiz_title": e.QuizTitle, "deleted_count": len(e.AttemptIDs), "active_count": e.ActiveCount,
		"attempt_ids": idList(e.AttemptIDs), "user_ids": idList(e.UserIDs),
	}
	var summary string
	if len(e.AttemptIDs) == 1 && len(e.UserIDs) == 1 {
		student := s.person(ctx, e.UserIDs[0])
		details["user_name"], details["user_email"] = student.Name, student.Email
		summary = fmt.Sprintf(s.pick(ctx, "Menghapus percobaan kuis %s milik %s", "Deleted an attempt of the quiz %s by %s"),
			e.QuizTitle, nameOf(student, e.UserIDs[0]))
	} else {
		summary = fmt.Sprintf(s.pick(ctx, "Menghapus %d percobaan kuis %s", "Deleted %d attempts of the quiz %s"),
			len(e.AttemptIDs), e.QuizTitle)
	}
	if title := s.courseTitle(ctx, e.CourseID); title != "" {
		details["course_title"] = title
		summary = s.inCourse(ctx, summary, title)
	}
	return []Record{{
		ActorID: e.ActorID, Action: ActionAttemptsDeleted, ResourceType: ResourceQuiz, ResourceID: e.QuizID.String(),
		ContextType: rbac.ContextCourse, ContextID: &e.CourseID, Summary: summary, Details: details, OccurredAt: e.OccurredAt,
	}}
}

// idList shortens long lists; their length is recorded next to them.
func idList(ids []uuid.UUID) []string {
	texts := make([]string, 0, min(len(ids), maxListedIDs))
	for _, id := range ids[:min(len(ids), maxListedIDs)] {
		texts = append(texts, id.String())
	}
	return texts
}

func (s *Service) proctorAction(ctx context.Context, e quiz.ProctorActionRecorded) []Record {
	student := s.person(ctx, e.UserID)
	record := Record{
		ActorID: e.ActorID, ResourceType: ResourceQuizAttempt, ResourceID: e.AttemptID.String(),
		ContextType: rbac.ContextCourse, ContextID: &e.CourseID, OccurredAt: e.OccurredAt,
		Details: map[string]any{
			"quiz_id": e.QuizID.String(), "quiz_title": e.QuizTitle,
			"user_id": e.UserID.String(), "user_name": student.Name, "user_email": student.Email,
		},
	}
	if e.Reason != "" {
		record.Details["reason"] = e.Reason
	}
	name := nameOf(student, e.UserID)
	switch e.Action {
	case quiz.ProctorActionForceSubmit:
		record.Action = ActionAttemptForceSubmit
		record.Summary = fmt.Sprintf(s.pick(ctx, "Mengakhiri paksa percobaan kuis %s milik %s", "Force-submitted the attempt of the quiz %s by %s"),
			e.QuizTitle, name)
	case quiz.ProctorActionExtendTime:
		record.Action = ActionAttemptTimeExtended
		record.Details["added_seconds"] = e.DeltaSeconds
		record.Summary = fmt.Sprintf(s.pick(ctx, "Menambah waktu %s menit pada percobaan kuis %s milik %s", "Added %s minutes to the attempt of the quiz %s by %s"),
			score(float64(e.DeltaSeconds)/60), e.QuizTitle, name)
	default:
		return nil
	}
	if title := s.courseTitle(ctx, e.CourseID); title != "" {
		record.Details["course_title"] = title
		record.Summary = s.inCourse(ctx, record.Summary, title)
	}
	return []Record{record}
}

func (s *Service) siteUpdated(ctx context.Context, e site.SettingsUpdated) []Record {
	if len(e.ChangedFields) == 0 {
		return nil
	}
	return []Record{{
		ActorID: e.ActorID, Action: ActionSettingsUpdated, ResourceType: ResourceSiteSettings, ResourceID: "site",
		Summary:    s.pick(ctx, "Mengubah pengaturan situs", "Changed the site settings"),
		Details:    map[string]any{"changed_fields": e.ChangedFields, "default_locale": string(e.DefaultLocale)},
		OccurredAt: e.OccurredAt,
	}}
}

func (s *Service) legalPageUpdated(ctx context.Context, e site.LegalPageUpdated) []Record {
	return []Record{{
		ActorID: e.ActorID, Action: ActionLegalPageUpdated, ResourceType: ResourceLegalPage, ResourceID: e.Slug,
		Summary:    fmt.Sprintf(s.pick(ctx, "Mengubah halaman legal %s", "Changed the legal page %s"), e.Slug),
		Details:    map[string]any{"slug": e.Slug},
		OccurredAt: e.OccurredAt,
	}}
}

// homepageID is the only home page there is.
const homepageID = "home"

func (s *Service) homepagePublished(ctx context.Context, e site.HomepagePublished) []Record {
	return []Record{{
		ActorID: e.ActorID, Action: ActionHomepagePublished, ResourceType: ResourceHomepage, ResourceID: homepageID,
		Summary:    s.pick(ctx, "Menerbitkan tata letak beranda", "Published the home page layout"),
		Details:    map[string]any{"version": e.Version, "section_count": e.Sections, "widget_count": e.Widgets},
		OccurredAt: e.OccurredAt,
	}}
}

func (s *Service) homepageReset(ctx context.Context, e site.HomepageReset) []Record {
	return []Record{{
		ActorID: e.ActorID, Action: ActionHomepageReset, ResourceType: ResourceHomepage, ResourceID: homepageID,
		Summary:    s.pick(ctx, "Mengembalikan beranda ke tampilan bawaan", "Returned to the built-in home page"),
		Details:    map[string]any{"version": e.Version, "was_published": e.WasPublished},
		OccurredAt: e.OccurredAt,
	}}
}

func (s *Service) certificateIssued(ctx context.Context, e certificate.CertificateIssued) []Record {
	if e.ActorID == nil {
		// Completing the course issued it.
		return nil
	}
	return []Record{s.certificateRecord(ctx, ActionCertificateIssued, *e.ActorID,
		certificate.CertificateReinstated{
			CertificateID: e.CertificateID, CourseID: e.CourseID, UserID: e.UserID, RecipientName: e.RecipientName,
			Code: e.Code, CourseTitle: e.CourseTitle, OccurredAt: e.OccurredAt,
		}, "Menerbitkan sertifikat %s untuk %s", "Issued the certificate %s to %s")}
}

func (s *Service) certificateRevoked(ctx context.Context, e certificate.CertificateRevoked) []Record {
	record := s.certificateRecord(ctx, ActionCertificateRevoked, e.ActorID,
		certificate.CertificateReinstated{
			CertificateID: e.CertificateID, CourseID: e.CourseID, UserID: e.UserID, RecipientName: e.RecipientName,
			Code: e.Code, CourseTitle: e.CourseTitle, OccurredAt: e.OccurredAt,
		}, "Mencabut sertifikat %s milik %s", "Revoked the certificate %s of %s")
	record.Details["reason"] = e.Reason
	return []Record{record}
}

func (s *Service) certificateReinstated(ctx context.Context, e certificate.CertificateReinstated) []Record {
	return []Record{s.certificateRecord(ctx, ActionCertificateRestored, e.ActorID, e,
		"Memulihkan sertifikat %s milik %s", "Reinstated the certificate %s of %s")}
}

// certificateRecord describes a change of a certificate, whose data every event
// about certificates carries alike.
func (s *Service) certificateRecord(ctx context.Context, action string, actorID uuid.UUID,
	c certificate.CertificateReinstated, indonesian, english string) Record {
	return Record{
		ActorID: actorID, Action: action, ResourceType: ResourceCertificate, ResourceID: c.CertificateID.String(),
		ContextType: rbac.ContextCourse, ContextID: &c.CourseID,
		Summary: s.inCourse(ctx, fmt.Sprintf(s.pick(ctx, indonesian, english), c.Code, c.RecipientName), c.CourseTitle),
		Details: map[string]any{
			"code": c.Code, "course_title": c.CourseTitle, "user_id": c.UserID.String(), "user_name": c.RecipientName,
		},
		OccurredAt: c.OccurredAt,
	}
}
