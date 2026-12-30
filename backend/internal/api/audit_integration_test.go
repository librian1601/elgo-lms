package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/audit"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
)

const auditPath = "/api/v1/admin/audit-logs"

// The entries these tests write stay in the test database: nothing can delete
// them. Every test therefore looks only at the actions of its own accounts.

func auditCall(token, path string, query url.Values) call {
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return call{method: http.MethodGet, path: path, token: token}
}

func (it *integration) auditLog(t *testing.T, token string, query url.Values) generated.AuditLogList {
	t.Helper()
	return decode[generated.AuditLogList](t, it.expect(t, http.StatusOK, auditCall(token, auditPath, query)))
}

// seedAudit writes entries as if actorID had acted, one second apart.
func (it *integration) seedAudit(t *testing.T, actorID uuid.UUID, start time.Time, entries ...audit.Entry) []uuid.UUID {
	t.Helper()
	repo := audit.NewRepository(it.pool)
	ids := make([]uuid.UUID, len(entries))
	for i, entry := range entries {
		entry.ID, entry.ActorID, entry.ContextType = uuid.New(), &actorID, "system"
		entry.CreatedAt = start.Add(time.Duration(i) * time.Second)
		if entry.Details == nil {
			entry.Details = map[string]any{}
		}
		if err := repo.Create(t.Context(), entry); err != nil {
			t.Fatalf("seed: %v", err)
		}
		ids[i] = entry.ID
	}
	return ids
}

func TestIntegrationAuditLogIsAppendOnly(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	actor := uuid.New()
	id := it.seedAudit(t, actor, time.Now(), audit.Entry{Action: "iam.user.deleted", ResourceType: "user", Summary: "kept"})[0]

	for name, statement := range map[string]string{
		"update":             "UPDATE audit_logs SET summary = 'changed' WHERE id = $1",
		"update of nothing":  "UPDATE audit_logs SET summary = summary WHERE id = $1",
		"delete":             "DELETE FROM audit_logs WHERE id = $1",
		"upsert":             "INSERT INTO audit_logs (id, action, resource_type) VALUES ($1, 'a', 'b') ON CONFLICT (id) DO UPDATE SET summary = 'changed'",
		"delete through CTE": "WITH gone AS (DELETE FROM audit_logs WHERE id = $1 RETURNING id) SELECT id FROM gone",
	} {
		_, err := it.pool.Exec(t.Context(), statement, id)
		if err == nil || !strings.Contains(err.Error(), "audit_logs is append-only and cannot be modified or deleted") {
			t.Errorf("%s: %v, want the trigger to refuse it", name, err)
		}
	}
	// In a transaction that is rolled back, should the trigger be missing.
	tx, err := it.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err = tx.Exec(t.Context(), "TRUNCATE audit_logs"); err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Errorf("truncate: %v, want the trigger to refuse it", err)
	}
	if err = tx.Rollback(t.Context()); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if count := it.countRows(t, "SELECT COUNT(*) FROM audit_logs WHERE id = $1 AND summary = 'kept'", id); count != 1 {
		t.Errorf("the entry changed or is gone (%d)", count)
	}
}

// TestIntegrationAuditTrail performs the recorded actions through the API and
// then reads them back. Not parallel: it changes the settings of the portal.
func TestIntegrationAuditTrail(t *testing.T) {
	it := newIntegration(t, nil)
	restore := func(ctx context.Context) {
		it.resetRegistration(ctx, t)
		if _, err := it.pool.Exec(ctx, `UPDATE site_settings SET academic_term_name = '', academic_term_start_date = NULL,
			academic_term_end_date = NULL, academic_term_active = TRUE, academic_term_visible = TRUE, updated_by = NULL`); err != nil {
			t.Errorf("reset the academic term: %v", err)
		}
		if err := it.redis.Del(ctx, site.CacheKey).Err(); err != nil {
			t.Errorf("clear the site cache: %v", err)
		}
	}
	restore(t.Context())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		restore(ctx)
	})
	c := newQuizClassroom(t, it)
	target := it.createAccount(t, "")

	// ---- iam ----
	assignment := it.assign(t, c.admin.token, target.ID, "teacher", generated.ContextTypeCourse, c.course.Id)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: userPath(target.ID) + "/roles/" + assignment.Id.String(), token: c.admin.token})
	const newPassword = "A-brand-new-Secret-42"
	for _, body := range []generated.UpdateUserRequest{{Suspended: refOf(true)}, {Suspended: refOf(false)}, {Password: refOf(newPassword)}} {
		it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: userPath(target.ID), token: c.admin.token, body: body})
	}
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: userPath(target.ID), token: c.admin.token})

	// ---- settings, with secrets that must not come back ----
	secrets := []string{newPassword, smtpSecret, "the-google-secret", "the-oidc-secret", "the-ldap-secret"}
	it.expect(t, http.StatusOK, smtpCall(c.admin.token, smtpRequest()))
	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: "/api/v1/admin/auth-settings", token: c.admin.token, body: map[string]any{
		"registration_mode": "approval", "allowed_email_domains": []string{"example.test"},
		"google_client_id": "elgo.apps.googleusercontent.com", "google_client_secret": secrets[2],
		"oidc_issuer_url": "https://idp.example.test/realm", "oidc_client_id": "elgo", "oidc_client_secret": secrets[3],
		"ldap_host": "ldap.example.test", "ldap_bind_dn": "cn=svc,dc=example", "ldap_bind_password": secrets[4], "ldap_base_dn": "dc=example",
		"cas_base_url": "https://sso.example.test/cas",
	}})
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: "/api/v1/admin/site", token: c.admin.token,
		body: generated.PatchAdminSiteSettingsRequest{AcademicTerm: &generated.AcademicTermSettings{
			Name: "Term " + uniqueName(), StartDate: nullable.NewNullableWithValue("2026-09-01"),
			EndDate: nullable.NewNullableWithValue("2027-01-31"), IsActive: true, IsVisible: true,
		}}})
	terms := decode[generated.LegalPage](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/site/legal/terms"}))
	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: "/api/v1/admin/site/legal/terms", token: c.admin.token,
		body: generated.UpdateLegalPageRequest{
			TitleId: terms.TitleId, TitleEn: terms.TitleEn, ContentHtmlId: terms.ContentHtmlId, ContentHtmlEn: terms.ContentHtmlEn,
		}})

	// ---- the gradebook, quizzes and certificates, by the teacher ----
	item := it.createGradeItem(t, c.teacher.token, c.course.Id, generated.CreateGradeItemRequest{Title: "Presentasi", MaxScore: refOf(100.0)})
	it.setEntry(t, http.StatusOK, c.teacher.token, item.Id, c.student.ID, refOf(88.0), "umpan balik pribadi")
	it.setEntry(t, http.StatusOK, c.teacher.token, item.Id, c.student.ID, nil, "")

	question := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("1+1=2?", true))
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Ujian Audit", MaxAttempts: refOf(0), TimeLimitSeconds: refOf(1800)})
	it.setQuestions(t, c.teacher.token, exam.Id, http.StatusOK, entry{id: question.Id})
	attempts := make([]uuid.UUID, 4)
	start := func(i int) {
		attempts[i] = decode[generated.Attempt](t, it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated)).Id
	}
	start(0)
	it.expect(t, http.StatusOK, call{method: http.MethodPost, token: c.teacher.token, body: generated.ProctorExtendTimeRequest{ExtendMinutes: 5},
		path: quizPath(exam.Id, "proctor", "attempts", attempts[0].String(), "extend-time")})
	it.expect(t, http.StatusOK, call{method: http.MethodPost, token: c.teacher.token, body: map[string]any{},
		path: quizPath(exam.Id, "proctor", "attempts", attempts[0].String(), "force-submit")})
	start(1)
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: quizPath(exam.Id, "force-submit"), token: c.teacher.token,
		body: generated.ForceSubmitRequest{AttemptIds: &[]uuid.UUID{attempts[1]}}})
	for i := 2; i < len(attempts); i++ {
		start(i)
		it.submitAttempt(t, c.student.token, attempts[i])
	}
	if status := it.expectDelete(t, quizPath(exam.Id, "attempts", attempts[0].String()), c.teacher.token); status >= http.StatusBadRequest {
		t.Fatalf("delete an attempt = %d", status)
	}
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: quizPath(exam.Id, "attempts", "bulk-delete"), token: c.teacher.token,
		body: generated.BulkDeleteQuizAttemptsRequest{AttemptIds: attempts[1:]}})

	it.enableCertificates(t, c.teacher.token, c.course.Id, false)
	issued := decode[generated.IssueCertificatesResponse](t, it.issueCertificates(t, http.StatusOK, c.teacher.token, c.course.Id, c.student.ID)).Items[0]
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: certificatePath(issued.Id, "revoke"), token: c.teacher.token, body: map[string]any{"reason": "Keliru"}})
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: certificatePath(issued.Id, "reinstate"), token: c.teacher.token})

	// ---- what the log says ----
	wantBy := func(actor member, want map[string]int) []generated.AuditLogEntry {
		t.Helper()
		var entries []generated.AuditLogEntry
		counts := map[string]int{}
		eventually(t, "the entries of "+actor.Username, func() bool {
			entries = it.auditLog(t, c.admin.token, url.Values{"actor_id": {actor.ID.String()}, "limit": {"200"}}).Items
			clear(counts)
			total := 0
			for _, e := range entries {
				counts[e.Action]++
			}
			for _, count := range want {
				total += count
			}
			return len(entries) >= total
		})
		for action, count := range want {
			if counts[action] != count {
				t.Errorf("%s by %s: %d entries, want %d", action, actor.Username, counts[action], count)
			}
		}
		if len(counts) != len(want) {
			t.Errorf("actions by %s = %v, want %v", actor.Username, counts, want)
		}
		for _, e := range entries {
			if e.ActorId == nil || *e.ActorId != actor.ID || e.ActorEmail != actor.Email || !strings.Contains(e.ActorName, actor.Username) ||
				e.Summary == "" || e.IpAddress != "127.0.0.1" || !strings.HasPrefix(e.UserAgent, "Go-http-client") || e.RequestId == "" {
				t.Errorf("%s: %+v", e.Action, e)
			}
		}
		return entries
	}
	byAdmin := wantBy(c.admin, map[string]int{
		// newClassroom enrols people; roles through enrolments are the course's.
		"iam.role.assigned": 1, "iam.role.revoked": 1, "iam.user.suspended": 1, "iam.user.activated": 1,
		"iam.user.password_reset": 1, "iam.user.deleted": 1,
		"site.smtp.updated": 1, "site.auth_provider.updated": 4, "site.registration.updated": 1,
		"site.settings.updated": 1, "site.legal_page.updated": 1,
	})
	byTeacher := wantBy(c.teacher, map[string]int{
		"gradebook.grade.overridden": 1, "gradebook.grade.override_removed": 1,
		"quiz.attempt.time_extended": 1, "quiz.attempt.force_submitted": 2, "quiz.attempts.deleted": 2,
		"certificate.issued": 1, "certificate.revoked": 1, "certificate.reinstated": 1,
	})

	find := func(entries []generated.AuditLogEntry, action string, match func(generated.AuditLogEntry) bool) generated.AuditLogEntry {
		t.Helper()
		for _, e := range entries {
			if e.Action == action && (match == nil || match(e)) {
				return e
			}
		}
		t.Fatalf("no matching %s", action)
		return generated.AuditLogEntry{}
	}
	if e := find(byAdmin, "iam.role.assigned", nil); e.ResourceId != assignment.Id.String() || e.ContextType != "course" ||
		e.ContextId == nil || *e.ContextId != c.course.Id || e.Details["role"] != "teacher" || e.Details["user_email"] != target.Email {
		t.Errorf("role = %+v", e)
	}
	// The account is gone, its name is not.
	if e := find(byAdmin, "iam.user.deleted", nil); e.ResourceId != target.ID.String() || e.Details["user_email"] != target.Email {
		t.Errorf("deletion = %+v", e)
	}
	if e := find(byAdmin, "site.smtp.updated", nil); e.Details["host"] != "smtp.example.test" || !listed(e.Details["changed_fields"], "password") {
		t.Errorf("SMTP = %+v", e)
	}
	for provider, field := range map[string]string{"google": "client_secret", "oidc": "client_secret", "ldap": "bind_password", "cas": "base_url"} {
		e := find(byAdmin, "site.auth_provider.updated", func(e generated.AuditLogEntry) bool { return e.ResourceId == provider })
		if e.ResourceType != "auth_provider" || !listed(e.Details["changed_fields"], field) {
			t.Errorf("%s = %+v", provider, e)
		}
	}
	if e := find(byTeacher, "gradebook.grade.overridden", nil); e.Details["override_score"] != 88.0 || e.Details["previous_override"] != nil ||
		e.Details["user_id"] != c.student.ID.String() || e.ContextId == nil || *e.ContextId != c.course.Id {
		t.Errorf("grade = %+v", e)
	}
	bulk := find(byTeacher, "quiz.attempts.deleted", func(e generated.AuditLogEntry) bool { return e.Details["deleted_count"] == 3.0 })
	if bulk.ResourceId != exam.Id.String() || !listed(bulk.Details["attempt_ids"], attempts[3].String()) || !strings.Contains(bulk.Summary, "Ujian Audit") {
		t.Errorf("bulk deletion = %+v", bulk)
	}
	for _, id := range attempts[:2] {
		find(byTeacher, "quiz.attempt.force_submitted", func(e generated.AuditLogEntry) bool { return e.ResourceId == id.String() })
	}

	// Neither the entries nor the export hold any secret, nor private feedback.
	for _, actor := range []member{c.admin, c.teacher} {
		mine := url.Values{"actor_id": {actor.ID.String()}, "limit": {"200"}}
		raw := string(it.expect(t, http.StatusOK, auditCall(c.admin.token, auditPath, mine)).body)
		mine.Del("limit")
		raw += string(it.expect(t, http.StatusOK, auditCall(c.admin.token, auditPath+"/export", mine)).body)
		for _, secret := range append(secrets, integrationPassword, "umpan balik pribadi", actor.token) {
			if strings.Contains(raw, secret) {
				t.Errorf("the log of %s contains %q", actor.Username, secret)
			}
		}
	}

	// The trail outlives the account of the actor.
	if _, err := it.pool.Exec(t.Context(), "DELETE FROM courses WHERE id = $1", c.course.Id); err != nil {
		t.Fatalf("delete the course: %v", err)
	}
	if _, err := it.pool.Exec(t.Context(), "DELETE FROM users WHERE id = $1", c.teacher.ID); err != nil {
		t.Fatalf("delete the teacher: %v", err)
	}
	if left := it.auditLog(t, c.admin.token, url.Values{"actor_id": {c.teacher.ID.String()}}).Items; len(left) != len(byTeacher) {
		t.Errorf("%d entries after the teacher was purged, want %d", len(left), len(byTeacher))
	}
}

func listed(value any, want string) bool {
	list, ok := value.([]any)
	return ok && slices.Contains(list, any(want))
}

func (it *integration) expectDelete(t *testing.T, path, token string) int {
	t.Helper()
	result, err := it.send(t.Context(), call{method: http.MethodDelete, path: path, token: token})
	if err != nil {
		t.Fatalf("DELETE %s: %v", path, err)
	}
	return result.status
}

func TestIntegrationAuditLogQueries(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin, teacher, student := it.member(t, "system_admin"), it.member(t, "teacher"), it.member(t, "student")

	for _, path := range []string{auditPath, auditPath + "/export"} {
		it.expect(t, http.StatusUnauthorized, auditCall("", path, nil))
		for _, other := range []member{teacher, student} {
			it.expect(t, http.StatusForbidden, auditCall(other.token, path, nil))
		}
		for field, value := range map[string]string{"from": "yesterday", "to": "30/12/2026", "actor_id": "me", "q": "a\x00b"} {
			it.expect(t, http.StatusBadRequest, auditCall(admin.token, path, url.Values{field: {value}}))
		}
	}
	for field, value := range map[string]string{"limit": "0", "cursor": "nope"} {
		it.expect(t, http.StatusBadRequest, auditCall(admin.token, auditPath, url.Values{field: {value}}))
	}

	actor, start := uuid.New(), time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	ids := it.seedAudit(t, actor, start,
		audit.Entry{Action: "iam.user.suspended", ResourceType: "user", ResourceID: "res-1", Summary: "Menangguhkan akun 100%_Budi", ActorName: "Ayu", RequestID: "req-abc"},
		audit.Entry{Action: "iam.user.deleted", ResourceType: "user", ResourceID: "res-2", Summary: "Menghapus akun 100x Budi", IPAddress: "198.51.100.23"},
		audit.Entry{Action: "quiz.attempts.deleted", ResourceType: "quiz", ResourceID: "res-3", Summary: "=CMD|'/C calc'!A0", UserAgent: "@SUM(1)",
			ActorName: "+62 Ayu", ActorEmail: "-ayu@example.test", Details: map[string]any{"deleted_count": 2}},
		audit.Entry{Action: "iam.user.suspended", ResourceType: "user", ResourceID: "res-4", Summary: "Menangguhkan akun Citra"},
	)
	for name, tt := range map[string]struct {
		query url.Values
		want  []int // indexes of ids, newest first
	}{
		"everything":           {url.Values{}, []int{3, 2, 1, 0}},
		"an action":            {url.Values{"action": {"iam.user.suspended"}}, []int{3, 0}},
		"a resource type":      {url.Values{"resource_type": {"quiz"}}, []int{2}},
		"both":                 {url.Values{"action": {"iam.user.deleted"}, "resource_type": {"quiz"}}, nil},
		"from":                 {url.Values{"from": {"2026-03-01T10:00:02Z"}}, []int{3, 2}},
		"to, exclusive":        {url.Values{"to": {"2026-03-01T17:00:02+07:00"}}, []int{1, 0}},
		"one day":              {url.Values{"from": {"2026-03-01"}, "to": {"2026-03-01"}}, []int{3, 2, 1, 0}},
		"another day":          {url.Values{"from": {"2026-03-02"}}, nil},
		"text, any case":       {url.Values{"q": {"menangguhkan AKUN"}}, []int{3, 0}},
		"text with a wildcard": {url.Values{"q": {"100%_budi"}}, []int{0}},
		"the actor":            {url.Values{"q": {"ayu@example"}}, []int{2}},
		"the resource ID":      {url.Values{"q": {"res-4"}}, []int{3}},
		"the IP address":       {url.Values{"q": {"198.51.100.23"}}, []int{1}},
		"the request ID":       {url.Values{"q": {"req-abc"}}, []int{0}},
	} {
		tt.query.Set("actor_id", actor.String())
		var got []uuid.UUID
		for _, e := range it.auditLog(t, admin.token, tt.query).Items {
			got = append(got, e.Id)
		}
		var want []uuid.UUID
		for _, i := range tt.want {
			want = append(want, ids[i])
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}

	// Pages of three, then the rest, without gaps or repeats.
	query := url.Values{"actor_id": {actor.String()}, "limit": {"3"}}
	first := it.auditLog(t, admin.token, query)
	if len(first.Items) != 3 || first.NextCursor == nil || !slices.Contains(first.AvailableActions, "iam.user.deleted") ||
		!slices.Contains(first.AvailableResourceTypes, "quiz") {
		t.Fatalf("first page = %+v", first)
	}
	query.Set("cursor", *first.NextCursor)
	if second := it.auditLog(t, admin.token, query); len(second.Items) != 1 || second.Items[0].Id != ids[0] || second.NextCursor != nil {
		t.Errorf("second page = %+v", second)
	}

	exported := it.expect(t, http.StatusOK, auditCall(admin.token, auditPath+"/export", url.Values{"actor_id": {actor.String()}, "resource_type": {"quiz"}}))
	for header, want := range map[string]string{
		"Content-Type": "text/csv; charset=utf-8", "Content-Disposition": `attachment; filename="elgo-audit-logs.csv"`,
		"X-Content-Type-Options": "nosniff", "Cache-Control": "private, no-store",
	} {
		if got := exported.header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(exported.body), "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("export = %q, %v", exported.body, err)
	}
	for _, want := range []string{"'=CMD|'/C calc'!A0", "'@SUM(1)", "'+62 Ayu", "'-ayu@example.test", `{"deleted_count":2}`, actor.String(), start.Add(2 * time.Second).Format(time.RFC3339)} {
		if !slices.Contains(rows[1], want) {
			t.Errorf("the export lacks %q: %q", want, rows[1])
		}
	}
	for _, cell := range rows[1] {
		if cell != "" && strings.ContainsAny(cell[:1], "=+-@\t\r") {
			t.Errorf("a cell starts a formula: %q", cell)
		}
	}
}

// TestIntegrationAuditSurvivesHostileHeaders sends headers that PostgreSQL would
// refuse to store.
func TestIntegrationAuditSurvivesHostileHeaders(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin, target := it.member(t, "system_admin"), it.createAccount(t, "")
	body, err := json.Marshal(generated.UpdateUserRequest{Suspended: refOf(true)})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPatch, it.server.URL+userPath(target.ID), strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+admin.token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "agent-\xff\xfe-"+strings.Repeat("x", 4000))
	request.Header.Set("X-Request-Id", "id-\xc3\x28")
	response, err := it.server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if err = response.Body.Close(); err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("status %d, %v", response.StatusCode, err)
	}
	eventually(t, "the entry", func() bool {
		entries := it.auditLog(t, admin.token, url.Values{"actor_id": {admin.ID.String()}}).Items
		return len(entries) == 1 && entries[0].RequestId == "id-(" && strings.HasPrefix(entries[0].UserAgent, "agent--xxx") &&
			len(entries[0].UserAgent) < 600
	})
}
