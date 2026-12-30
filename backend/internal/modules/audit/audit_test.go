package audit

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/certificate"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// fakeStore keeps the entries in memory. List honors the cursor and the limit
// only; the filters are the database's work.
type fakeStore struct {
	mu        sync.Mutex
	entries   []Entry
	createErr error
	listErr   error
	// failAfter makes List fail once it was called that often.
	failAfter int
	lists     int
}

func (f *fakeStore) Create(_ context.Context, entry Entry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return f.createErr
	}
	f.entries = append(f.entries, entry)
	return nil
}

func (f *fakeStore) List(_ context.Context, _ Filter, after *cursor, limit int) ([]Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists++
	if f.listErr != nil || (f.failAfter > 0 && f.lists > f.failAfter) {
		return nil, errors.Join(f.listErr, errors.New("list failed"))
	}
	sorted := slices.Clone(f.entries)
	slices.SortFunc(sorted, func(a, b Entry) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return bytes.Compare(b.ID[:], a.ID[:])
	})
	if after != nil {
		sorted = slices.DeleteFunc(sorted, func(e Entry) bool {
			c := e.CreatedAt.Compare(after.CreatedAt)
			return c > 0 || (c == 0 && bytes.Compare(e.ID[:], after.ID[:]) >= 0)
		})
	}
	return sorted[:min(limit, len(sorted))], nil
}

type fakeDirectory map[uuid.UUID]Person

func (f fakeDirectory) People(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error) {
	if f == nil {
		return nil, errors.New("directory is down")
	}
	found := map[uuid.UUID]Person{}
	for _, id := range ids {
		if person, ok := f[id]; ok {
			found[id] = person
		}
	}
	return found, nil
}

type fakeCourses map[uuid.UUID]string

func (f fakeCourses) CourseTitle(_ context.Context, id uuid.UUID) (string, error) { return f[id], nil }

type fakePortal string

func (f fakePortal) DefaultLocale(context.Context) (string, error) { return string(f), nil }

type fakeAuthorizer map[uuid.UUID]bool

func (f fakeAuthorizer) Can(_ context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, _ *uuid.UUID) (bool, error) {
	return f[userID] && capability == CapSystemManage && contextType == rbac.ContextSystem, nil
}

type fixture struct {
	service                *Service
	store                  *fakeStore
	bus                    *eventbus.Bus
	logs                   *bytes.Buffer
	admin, student, course uuid.UUID
}

func newFixture(t *testing.T, locale string) fixture {
	t.Helper()
	f := fixture{store: &fakeStore{}, logs: &bytes.Buffer{}, admin: uuid.New(), student: uuid.New(), course: uuid.New()}
	logger := slog.New(slog.NewTextHandler(f.logs, nil))
	f.bus = eventbus.New(logger)
	f.service = NewService(Dependencies{
		Store: f.store, Authorizer: fakeAuthorizer{f.admin: true},
		Directory: fakeDirectory{
			f.admin:   {Name: "Ayu Admin", Email: "ayu@example.test"},
			f.student: {Name: "Budi Siswa", Email: "budi@example.test"},
		},
		Courses: fakeCourses{f.course: "Algoritma"}, Portal: fakePortal(locale), Logger: logger,
	})
	t.Cleanup(f.service.Subscribe(f.bus))
	return f
}

func (f fixture) publish(t *testing.T, event eventbus.Event) []Entry {
	t.Helper()
	before := len(f.store.entries)
	ctx := httpserver.WithRequestMeta(t.Context(), httpserver.RequestMeta{ClientIP: "192.0.2.7", UserAgent: "probe/1.0", RequestID: "request-7"})
	if err := f.bus.Publish(ctx, event); err != nil {
		t.Fatalf("publish %s: %v", event.EventName(), err)
	}
	return f.store.entries[before:]
}

func TestEventsBecomeEntries(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "id")
	english := newFixture(t, "en")
	english.course, english.student, english.admin = f.course, f.student, f.admin
	english.service.courses, english.service.directory = f.service.courses, f.service.directory
	at := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	id, quizID := uuid.New(), uuid.New()
	score := func(v float64) *float64 { return &v }
	account := iam.AccountChange{UserID: f.student, Name: "Budi Siswa", Email: "budi@example.test", ActorID: f.admin, OccurredAt: at}
	role := iam.RoleChange{
		AssignmentID: id, UserID: f.student, RoleSlug: "teacher", ContextType: rbac.ContextCourse, ContextID: &f.course,
		ActorID: &f.admin, OccurredAt: at,
	}
	proctor := quiz.ProctorActionRecorded{
		CourseID: f.course, QuizID: quizID, QuizTitle: "UTS", AttemptID: id, UserID: f.student, ActorID: f.admin,
		Action: quiz.ProctorActionForceSubmit, Reason: "Waktu habis", OccurredAt: at,
	}
	extended := proctor
	extended.Action, extended.DeltaSeconds = quiz.ProctorActionExtendTime, 600
	grade := gradebook.GradeOverridden{
		CourseID: f.course, ItemID: id, ItemTitle: "Tugas 1", MaxScore: 100, UserID: f.student,
		RawScore: score(60), OverrideScore: score(87.5), ActorID: f.admin, OccurredAt: at,
	}
	removed := grade
	removed.PreviousOverride, removed.OverrideScore = score(87.5), nil
	issued := certificate.CertificateIssued{
		CertificateID: id, CourseID: f.course, UserID: f.student, RecipientName: "Budi Siswa", Code: "CERT-1",
		CourseTitle: "Algoritma", ActorID: &f.admin, OccurredAt: at,
	}

	for _, tt := range []struct {
		event                    eventbus.Event
		action, resource, id     string
		context                  string
		indonesian, englishWords string
	}{
		{iam.RoleAssigned{RoleChange: role}, ActionRoleAssigned, ResourceRoleAssignment, id.String(), "course",
			"Memberikan peran teacher kepada Budi Siswa di kursus Algoritma", "Assigned the role teacher to Budi Siswa in the course Algoritma"},
		{iam.RoleRevoked{RoleChange: role}, ActionRoleRevoked, ResourceRoleAssignment, id.String(), "course",
			"Mencabut peran teacher dari Budi Siswa di kursus Algoritma", "Revoked the role teacher from Budi Siswa in the course Algoritma"},
		{iam.UserSuspended{AccountChange: account}, ActionUserSuspended, ResourceUser, f.student.String(), "system",
			"Menangguhkan akun Budi Siswa", "Suspended the account of Budi Siswa"},
		{iam.UserActivated{AccountChange: account}, ActionUserActivated, ResourceUser, f.student.String(), "system",
			"Mengaktifkan kembali akun Budi Siswa", "Reactivated the account of Budi Siswa"},
		{iam.UserDeleted{AccountChange: account}, ActionUserDeleted, ResourceUser, f.student.String(), "system",
			"Menghapus akun Budi Siswa", "Deleted the account of Budi Siswa"},
		{iam.UserPasswordChanged{AccountChange: account}, ActionUserPasswordReset, ResourceUser, f.student.String(), "system",
			"Mengatur ulang kata sandi akun Budi Siswa", "Reset the password of Budi Siswa"},
		{iam.UserSignInChanged{AccountChange: account, ChangedFields: []string{"email"}}, ActionUserSignInUpdated, ResourceUser, f.student.String(), "system",
			"Mengubah pengaturan masuk akun Budi Siswa", "Changed how Budi Siswa signs in"},
		{iam.SMTPSettingsUpdated{Host: "smtp.example.test", ChangedFields: []string{"password"}, ActorID: f.admin, OccurredAt: at},
			ActionSMTPUpdated, ResourceSiteSettings, "smtp", "system",
			"Mengubah pengaturan server email (SMTP)", "Changed the mail server (SMTP) settings"},
		{iam.AuthSettingsUpdated{Changes: []iam.AuthAreaChange{{Area: iam.AreaLDAP, ChangedFields: []string{"bind_password"}}}, ActorID: f.admin, OccurredAt: at},
			ActionAuthProviderUpdated, ResourceAuthProvider, "ldap", "system",
			"Mengubah pengaturan masuk dengan LDAP", "Changed the settings of signing in with LDAP"},
		{iam.AuthSettingsUpdated{Changes: []iam.AuthAreaChange{{Area: iam.AreaRegistration, ChangedFields: []string{"registration_mode"}}}, ActorID: f.admin, OccurredAt: at},
			ActionRegistrationUpdated, ResourceSiteSettings, "registration", "system",
			"Mengubah pengaturan pendaftaran akun", "Changed the settings of account registration"},
		{grade, ActionGradeOverridden, ResourceGrade, id.String() + ":" + f.student.String(), "course",
			"Mengganti nilai Budi Siswa pada Tugas 1 menjadi 87.5 dari 100 di kursus Algoritma",
			"Overrode the grade of Budi Siswa for Tugas 1 with 87.5 out of 100 in the course Algoritma"},
		{removed, ActionGradeOverrideRemoved, ResourceGrade, id.String() + ":" + f.student.String(), "course",
			"Menghapus nilai pengganti Budi Siswa pada Tugas 1 di kursus Algoritma",
			"Removed the overridden grade of Budi Siswa for Tugas 1 in the course Algoritma"},
		{quiz.AttemptsDeleted{CourseID: f.course, QuizID: quizID, QuizTitle: "UTS", AttemptIDs: []uuid.UUID{id}, UserIDs: []uuid.UUID{f.student}, ActorID: f.admin, OccurredAt: at},
			ActionAttemptsDeleted, ResourceQuiz, quizID.String(), "course",
			"Menghapus percobaan kuis UTS milik Budi Siswa di kursus Algoritma", "Deleted an attempt of the quiz UTS by Budi Siswa in the course Algoritma"},
		{quiz.AttemptsDeleted{CourseID: f.course, QuizID: quizID, QuizTitle: "UTS", AttemptIDs: make([]uuid.UUID, 300), UserIDs: make([]uuid.UUID, 300), ActorID: f.admin, OccurredAt: at},
			ActionAttemptsDeleted, ResourceQuiz, quizID.String(), "course",
			"Menghapus 300 percobaan kuis UTS di kursus Algoritma", "Deleted 300 attempts of the quiz UTS in the course Algoritma"},
		{proctor, ActionAttemptForceSubmit, ResourceQuizAttempt, id.String(), "course",
			"Mengakhiri paksa percobaan kuis UTS milik Budi Siswa di kursus Algoritma",
			"Force-submitted the attempt of the quiz UTS by Budi Siswa in the course Algoritma"},
		{extended, ActionAttemptTimeExtended, ResourceQuizAttempt, id.String(), "course",
			"Menambah waktu 10 menit pada percobaan kuis UTS milik Budi Siswa di kursus Algoritma",
			"Added 10 minutes to the attempt of the quiz UTS by Budi Siswa in the course Algoritma"},
		{site.SettingsUpdated{ActorID: f.admin, DefaultLocale: "id", ChangedFields: []string{"academic_term"}, OccurredAt: at},
			ActionSettingsUpdated, ResourceSiteSettings, "site", "system", "Mengubah pengaturan situs", "Changed the site settings"},
		{site.LegalPageUpdated{ActorID: f.admin, Slug: "privacy", OccurredAt: at},
			ActionLegalPageUpdated, ResourceLegalPage, "privacy", "system", "Mengubah halaman legal privacy", "Changed the legal page privacy"},
		{site.HomepagePublished{ActorID: f.admin, Version: 3, Sections: 2, Widgets: 4, OccurredAt: at},
			ActionHomepagePublished, ResourceHomepage, "home", "system", "Menerbitkan tata letak beranda", "Published the home page layout"},
		{site.HomepageReset{ActorID: f.admin, Version: 4, WasPublished: true, OccurredAt: at},
			ActionHomepageReset, ResourceHomepage, "home", "system", "Mengembalikan beranda ke tampilan bawaan", "Returned to the built-in home page"},
		{issued, ActionCertificateIssued, ResourceCertificate, id.String(), "course",
			"Menerbitkan sertifikat CERT-1 untuk Budi Siswa di kursus Algoritma", "Issued the certificate CERT-1 to Budi Siswa in the course Algoritma"},
		{certificate.CertificateRevoked{CertificateID: id, CourseID: f.course, UserID: f.student, RecipientName: "Budi Siswa", Code: "CERT-1", CourseTitle: "Algoritma", ActorID: f.admin, Reason: "Keliru", OccurredAt: at},
			ActionCertificateRevoked, ResourceCertificate, id.String(), "course",
			"Mencabut sertifikat CERT-1 milik Budi Siswa di kursus Algoritma", "Revoked the certificate CERT-1 of Budi Siswa in the course Algoritma"},
		{certificate.CertificateReinstated{CertificateID: id, CourseID: f.course, UserID: f.student, RecipientName: "Budi Siswa", Code: "CERT-1", CourseTitle: "Algoritma", ActorID: f.admin, OccurredAt: at},
			ActionCertificateRestored, ResourceCertificate, id.String(), "course",
			"Memulihkan sertifikat CERT-1 milik Budi Siswa di kursus Algoritma", "Reinstated the certificate CERT-1 of Budi Siswa in the course Algoritma"},
	} {
		entries := f.publish(t, tt.event)
		if len(entries) != 1 {
			t.Errorf("%s: %d entries, want 1", tt.action, len(entries))
			continue
		}
		got := entries[0]
		if got.Action != tt.action || got.ResourceType != tt.resource || got.ResourceID != tt.id || got.ContextType != tt.context ||
			got.Summary != tt.indonesian || !got.CreatedAt.Equal(at) {
			t.Errorf("entry = %+v\nwant %+v", got, tt)
		}
		if got.ActorID == nil || *got.ActorID != f.admin || got.ActorName != "Ayu Admin" || got.ActorEmail != "ayu@example.test" ||
			got.IPAddress != "192.0.2.7" || got.UserAgent != "probe/1.0" || got.RequestID != "request-7" {
			t.Errorf("%s: origin = %+v", tt.action, got)
		}
		if (tt.context == "course") != (got.ContextID != nil && *got.ContextID == f.course) {
			t.Errorf("%s: context = %v", tt.action, got.ContextID)
		}
		if !slices.Contains(Actions(), got.Action) || !slices.Contains(ResourceTypes(), got.ResourceType) {
			t.Errorf("%s on %s is missing from the filters", got.Action, got.ResourceType)
		}
		if list, ok := got.Details["attempt_ids"].([]string); ok && len(list) > maxListedIDs {
			t.Errorf("%d IDs in the details", len(list))
		}
		if said := english.publish(t, tt.event); len(said) != 1 || said[0].Summary != tt.englishWords {
			t.Errorf("English summary = %+v, want %q", said, tt.englishWords)
		}
	}
}

func TestSystemAndEmptyChangesAreNotRecorded(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "id")
	for _, event := range []eventbus.Event{
		iam.RoleAssigned{RoleChange: iam.RoleChange{UserID: f.student, RoleSlug: "student"}}, // someone registered
		certificate.CertificateIssued{CertificateID: uuid.New(), CourseID: f.course},         // completing the course issued it
		iam.SMTPSettingsUpdated{ActorID: f.admin},
		iam.AuthSettingsUpdated{ActorID: f.admin},
		site.SettingsUpdated{ActorID: f.admin},
	} {
		if entries := f.publish(t, event); len(entries) != 0 {
			t.Errorf("%s was recorded: %+v", event.EventName(), entries)
		}
	}
}

func TestLostEntriesAreLoggedOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "id")
	f.store.createErr = errors.New("database is down")
	f.publish(t, iam.UserDeleted{AccountChange: iam.AccountChange{UserID: f.student, ActorID: f.admin}})
	for _, want := range []string{"level=ERROR", "audit entry lost", ActionUserDeleted, f.admin.String(), f.student.String(), "database is down"} {
		if !strings.Contains(f.logs.String(), want) {
			t.Errorf("the log lacks %q: %s", want, f.logs)
		}
	}
}

func TestRecordCleansTextFromOutside(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "id")
	f.service.directory = fakeDirectory(nil) // fails
	ctx := httpserver.WithRequestMeta(t.Context(), httpserver.RequestMeta{
		UserAgent: "evil\x00\xff\r\nagent " + strings.Repeat("x", 2*maxUserAgentRunes), RequestID: "a\x00b\tc",
	})
	err := f.service.Record(ctx, Record{
		ActorID: f.admin, Action: ActionUserDeleted, ResourceType: ResourceUser, Summary: "nul\x00 and\nline",
		Details: map[string]any{"reason": "a\x00b", "list": []string{"\xffok"}, "nested": map[string]any{"deep": "\x00z"}, "count": 3},
	})
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	got := f.store.entries[0]
	if !strings.HasPrefix(got.UserAgent, "evil  agent x") || utf8.RuneCountInString(got.UserAgent) != maxUserAgentRunes ||
		got.RequestID != "ab c" || got.Summary != "nul and line" {
		t.Errorf("entry = %+v", got)
	}
	if want := "map[count:3 list:[ok] nested:map[deep:z] reason:ab]"; fmt.Sprint(got.Details) != want {
		t.Errorf("details = %v, want %s", got.Details, want)
	}
	if got.ActorID == nil || got.ActorName != "" || got.ContextType != "system" || got.CreatedAt.IsZero() {
		t.Errorf("entry = %+v, want one without the name of the actor", got)
	}
}

func seed(f fixture, count int) {
	at := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	for i := range count {
		// Pairs share a time, so that the ID decides their order.
		f.store.entries = append(f.store.entries, Entry{ID: uuid.New(), Action: ActionUserDeleted, Details: map[string]any{}, CreatedAt: at.Add(time.Duration(i/2) * time.Second)})
	}
}

func TestListPages(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "id")
	seed(f, 7)
	seen := map[uuid.UUID]bool{}
	var sizes []int
	for next := ""; ; {
		page, err := f.service.List(t.Context(), f.admin, Filter{}, 3, next)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		sizes = append(sizes, len(page.Items))
		for _, entry := range page.Items {
			seen[entry.ID] = true
		}
		if page.NextCursor == nil {
			break
		}
		next = *page.NextCursor
	}
	if !slices.Equal(sizes, []int{3, 3, 1}) || len(seen) != 7 {
		t.Errorf("pages of %v with %d entries", sizes, len(seen))
	}
}

func TestListRejects(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "id")
	now := time.Now()
	earlier := now.Add(-time.Hour)
	for name, tt := range map[string]struct {
		filter Filter
		limit  int
		cursor string
		field  string
	}{
		"NUL in the search":    {filter: Filter{Search: "a\x00"}, field: "q"},
		"broken UTF-8":         {filter: Filter{Action: "\xff"}, field: "action"},
		"a long resource type": {filter: Filter{ResourceType: strings.Repeat("x", maxFilterRunes+1)}, field: "resource_type"},
		"a reversed period":    {filter: Filter{From: &now, Before: &earlier}, field: "to"},
		"a negative limit":     {limit: -1, field: "limit"},
		"a huge limit":         {limit: MaxLimit + 1, field: "limit"},
		"no base64":            {cursor: "%%%", field: "cursor"},
		"no cursor":            {cursor: "bm9wZQ", field: "cursor"},
	} {
		_, err := f.service.List(t.Context(), f.admin, tt.filter, tt.limit, tt.cursor)
		var invalid *apperr.ValidationError
		if !errors.As(err, &invalid) || invalid.Fields[tt.field] == "" {
			t.Errorf("%s: %v, want an error for %s", name, err, tt.field)
		}
	}
	if _, err := f.service.List(t.Context(), f.student, Filter{}, 0, ""); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("List as a student: %v", err)
	}
	if _, err := f.service.Export(t.Context(), f.student, Filter{}); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("Export as a student: %v", err)
	}
	if f.store.lists != 0 {
		t.Errorf("the store was read %d times", f.store.lists)
	}
}

func TestExportWritesEveryBatchSafely(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "id")
	seed(f, 2*exportBatch)
	f.store.entries[0].ActorName, f.store.entries[0].UserAgent = "=CMD|'/C calc'!A0", "@SUM(1)"
	f.store.entries[0].Summary, f.store.entries[0].Details = "-1+1", map[string]any{"q": `a "quoted", value`}
	export, err := f.service.Export(t.Context(), f.admin, Filter{})
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	var out bytes.Buffer
	if err = export.Write(&out); err != nil {
		t.Fatalf("Write: %v", err)
	}
	body, found := strings.CutPrefix(out.String(), "\ufeff")
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil || !found || len(rows) != 2*exportBatch+1 || !slices.Equal(rows[0], csvHeaderID) {
		t.Fatalf("%d rows, header %v, BOM %t: %v", len(rows), rows[0], found, err)
	}
	first := rows[len(rows)-1]
	if f.store.entries[1].ActorName == "" && first[1] == "" {
		first = rows[len(rows)-2] // shares its time with the other entry
	}
	if first[1] != "'=CMD|'/C calc'!A0" || first[9] != "'-1+1" || first[11] != "'@SUM(1)" || first[13] != `{"q":"a \"quoted\", value"}` {
		t.Errorf("row = %q", first)
	}
}

func TestSafeCell(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"": "", "plain": "plain", "=1": "'=1", "+1": "'+1", "-1": "'-1", "@a": "'@a", "\ta": "'\ta", "\ra": "'\ra", "a=1": "a=1", "ß": "ß",
	} {
		if got := SafeCell(in); got != want {
			t.Errorf("SafeCell(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFailingExportBreaksOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "id")
	seed(f, 2*exportBatch)
	f.store.failAfter = 1
	export, err := f.service.Export(t.Context(), f.admin, Filter{})
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	defer func() {
		if recovered := recover(); recovered != http.ErrAbortHandler { //nolint:errorlint // the very value net/http looks for
			t.Errorf("recovered %v, want http.ErrAbortHandler", recovered)
		}
	}()
	err = csvResponse{export: export, logger: slog.New(slog.DiscardHandler)}.VisitExportAuditLogsResponse(httptest.NewRecorder())
	t.Errorf("the export ended with %v", err)
}

func TestParseFilterPeriod(t *testing.T) {
	t.Parallel()
	day, at, bad := "2026-12-30", "2026-12-30T17:00:00+07:00", "30/12/2026"
	filter, err := parseFilter(nil, nil, nil, &day, &day)
	if err != nil || !filter.From.Equal(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)) ||
		!filter.Before.Equal(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("a day = %v to %v, %v", filter.From, filter.Before, err)
	}
	filter, err = parseFilter(nil, nil, nil, nil, &at)
	if err != nil || filter.From != nil || !filter.Before.Equal(time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("a time = %v to %v, %v", filter.From, filter.Before, err)
	}
	var invalid *apperr.ValidationError
	if _, err = parseFilter(nil, nil, nil, &bad, &bad); !errors.As(err, &invalid) || len(invalid.Fields) != 2 {
		t.Errorf("a bad date: %v", err)
	}
}
