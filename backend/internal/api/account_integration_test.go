package api

// Integration tests of suspension, the sign-in method, forced password
// changes, generated passwords, self-service profiles, pictures and interests.

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
)

const chosenPassword = "a-chosen-password"

func problemOf(t *testing.T, r reply) generated.ProblemDetail {
	t.Helper()
	return decode[generated.ProblemDetail](t, r)
}

// fieldError is the explanation of field in a validation problem.
func fieldError(t *testing.T, r reply, field string) string {
	t.Helper()
	problem := problemOf(t, r)
	if problem.Details == nil {
		return ""
	}
	return (*problem.Details)[field]
}

func changePasswordCall(token, current, next string) call {
	return call{method: http.MethodPost, path: "/api/v1/account/password", token: token,
		body: generated.ChangePasswordRequest{CurrentPassword: current, NewPassword: next}}
}

func TestIntegrationSuspensionAndNoLogin(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access

	for _, tt := range []struct {
		name      string
		body      generated.UpdateUserRequest
		suspended bool
		code      string
	}{
		{"suspended", generated.UpdateUserRequest{Suspended: refOf(true)}, true, "account_suspended"},
		{"nologin", generated.UpdateUserRequest{AuthMethod: refOf(generated.AuthMethod(iam.AuthNoLogin))}, false, "login_disabled"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			user := it.createAccount(t, "student")
			devices := []session{it.login(t, user.Username), it.login(t, user.Email)}
			updated := decode[generated.UserDetail](t, it.expect(t, http.StatusOK,
				call{method: http.MethodPatch, path: userPath(user.ID), token: admin, body: tt.body}))
			if updated.Suspended != tt.suspended || updated.IsActive == tt.suspended {
				t.Errorf("suspended = %v, is_active = %v", updated.Suspended, updated.IsActive)
			}

			// Every refresh token of the user was revoked by the same request.
			var active int
			if err := it.pool.QueryRow(t.Context(),
				"SELECT COUNT(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL", user.ID,
			).Scan(&active); err != nil || active != 0 {
				t.Errorf("active refresh tokens = %d, %v", active, err)
			}
			for _, device := range devices {
				it.expect(t, http.StatusUnauthorized, meCall(device.access))
				refreshed := it.expect(t, http.StatusUnauthorized, refreshCall(device.refresh))
				assertClearedCookie(t, refreshed)
				if got := problemOf(t, refreshed).Code; got != tt.code {
					t.Errorf("refresh code = %q, want %q", got, tt.code)
				}
			}

			// Only a caller who knows the password learns why.
			if got := problemOf(t, it.expect(t, http.StatusUnauthorized,
				loginCall(user.Username, integrationPassword))).Code; got != tt.code {
				t.Errorf("login code = %q, want %q", got, tt.code)
			}
			if got := problemOf(t, it.expect(t, http.StatusUnauthorized,
				loginCall(user.Username, "wrong-password"))).Code; got != "unauthorized" {
				t.Errorf("wrong password code = %q", got)
			}
		})
	}
}

func TestIntegrationGeneratedPasswordAndForcedChange(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access

	request := newUserRequest("Generated Password")
	request.Password = nil
	request.GeneratePassword = refOf(true)
	request.NotifyUser = refOf(true)
	created := decode[generated.CreateUserResponse](t, it.createViaAPI(t, http.StatusCreated, admin, request))
	if created.GeneratedPassword == nil || len(*created.GeneratedPassword) < 16 || created.EmailNotified ||
		!created.ForcePasswordChange {
		t.Fatalf("created = %+v", created)
	}
	generatedPassword := *created.GeneratedPassword
	// Shown once: reading the user again never returns it.
	again := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: userPath(created.Id), token: admin})
	if bytes.Contains(again.body, []byte(generatedPassword)) || bytes.Contains(again.body, []byte("generated_password")) {
		t.Error("the generated password can be read again")
	}

	device := sessionFrom(t, it.expect(t, http.StatusOK, loginCall(request.Username, generatedPassword)))
	if !decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(device.access))).ForcePasswordChange {
		t.Error("me does not say the password must change")
	}
	for _, c := range []call{
		{method: http.MethodGet, path: "/api/v1/account/profile"},
		{method: http.MethodGet, path: "/api/v1/courses/mine"},
		{method: http.MethodGet, path: "/api/v1/interests?q=a"},
		{method: http.MethodDelete, path: "/api/v1/account/avatar"},
	} {
		c.token = device.access
		if got := problemOf(t, it.expect(t, http.StatusForbidden, c)).Code; got != "password_change_required" {
			t.Errorf("%s %s code = %q", c.method, c.path, got)
		}
	}
	// Public routes stay open, and so does refreshing the session.
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/site", token: device.access})
	device = sessionFrom(t, it.expect(t, http.StatusOK, refreshCall(device.refresh)))

	if fieldError(t, it.expect(t, http.StatusBadRequest,
		changePasswordCall(device.access, "not-it", chosenPassword)), "current_password") == "" {
		t.Error("a wrong current password is not reported on its field")
	}
	if fieldError(t, it.expect(t, http.StatusBadRequest,
		changePasswordCall(device.access, generatedPassword, generatedPassword)), "new_password") == "" {
		t.Error("the same password is accepted")
	}
	changed := it.expect(t, http.StatusOK, changePasswordCall(device.access, generatedPassword, chosenPassword))
	assertSessionCookie(t, changed)
	next := sessionFrom(t, changed)

	// The change ends every other session and opens a new one.
	it.expect(t, http.StatusUnauthorized, meCall(device.access))
	it.expect(t, http.StatusUnauthorized, refreshCall(device.refresh))
	if decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(next.access))).ForcePasswordChange {
		t.Error("the flag survived the change")
	}
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/account/profile", token: next.access})
	it.expect(t, http.StatusOK, refreshCall(next.refresh))
	it.expect(t, http.StatusUnauthorized, loginCall(request.Username, generatedPassword))
	it.expect(t, http.StatusOK, loginCall(request.Username, chosenPassword))
}

func TestIntegrationAdminForcesPasswordChange(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access
	user := it.createAccount(t, "student")
	device := it.login(t, user.Username)

	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: userPath(user.ID), token: admin,
		body: generated.UpdateUserRequest{ForcePasswordChange: refOf(true)}})
	// The session goes on, held at the password change.
	if got := problemOf(t, it.expect(t, http.StatusForbidden,
		call{method: http.MethodGet, path: "/api/v1/courses/mine", token: device.access})).Code; got != "password_change_required" {
		t.Errorf("code = %q", got)
	}
	if !decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(device.access))).ForcePasswordChange {
		t.Error("me does not say so")
	}
	next := sessionFrom(t, it.expect(t, http.StatusOK, changePasswordCall(device.access, integrationPassword, chosenPassword)))
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/courses/mine", token: next.access})
}

func TestIntegrationAccountProfile(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access
	account := it.createAccount(t, "student")
	student := it.login(t, account.Username).access
	if meBefore := decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(student))); meBefore.PreferredLanguage != nil {
		t.Errorf("me before profile save preferred_language = %v, want nil", *meBefore.PreferredLanguage)
	}
	before := decode[generated.UserDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: userPath(account.ID), token: admin}))

	tag := "Astro" + uniqueName()
	hobby := "Climbing " + uniqueName()
	it.removeTagsAfterTest(t, tag, hobby)

	// Fields only administrators may change are not part of the request, and
	// sending them changes nothing.
	updated := decode[generated.UserDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: "/api/v1/account/profile", token: student,
		body: map[string]any{
			"first_name": "Selfie", "last_name": "Service", "city": "Surabaya", "country": "id",
			"timezone": "Asia/Makassar", "preferred_language": "en", "email_visibility": "hidden",
			"description": `<p onclick="x()">Hello<script>alert(1)</script></p>`,
			"interests":   []string{tag, strings.ToLower(tag), hobby},
			"suspended":   true, "auth_method": "nologin", "username": "hijacked", "email": "hijack@example.test",
			"id_number": "ADMIN-ONLY", "role_slug": "system_admin", "force_password_change": true,
		},
	}))
	if updated.FullName != "Selfie Service" || updated.EmailVisibility != generated.EmailVisibility(iam.EmailHidden) ||
		updated.Profile.City != "Surabaya" || updated.Profile.Country != "ID" || updated.Profile.Timezone != "Asia/Makassar" ||
		updated.Profile.PreferredLanguage != generated.SiteLocale("en") ||
		!slices.Equal(updated.Profile.Interests, []string{tag, hobby}) {
		t.Errorf("updated = %+v", updated)
	}
	if description := updated.Profile.Description; strings.Contains(description, "script") ||
		strings.Contains(description, "onclick") || !strings.Contains(description, "Hello") {
		t.Errorf("description = %q", description)
	}
	after := decode[generated.UserDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: userPath(account.ID), token: admin}))
	if after.Suspended || after.AuthMethod != generated.AuthMethod(iam.AuthManual) || after.Username != before.Username ||
		after.Email != before.Email || after.Profile.IdNumber != "" || after.ForcePasswordChange ||
		len(after.Roles) != 1 || after.Roles[0].RoleSlug != "student" {
		t.Errorf("an administrator's field changed: %+v", after)
	}
	meAfter := decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(student)))
	if meAfter.PreferredLanguage == nil || *meAfter.PreferredLanguage != generated.SiteLocale("en") {
		t.Errorf("me after profile save preferred_language = %v, want en", meAfter.PreferredLanguage)
	}
	mine := decode[generated.UserDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: "/api/v1/account/profile", token: student}))
	if mine.Profile.City != "Surabaya" || !slices.Equal(mine.Profile.Interests, []string{tag, hobby}) {
		t.Errorf("own profile = %+v", mine.Profile)
	}

	// The administrators' endpoints stay closed, even for the own account.
	it.expect(t, http.StatusForbidden, call{method: http.MethodPatch, path: userPath(account.ID), token: student,
		body: generated.UpdateUserRequest{Suspended: refOf(true)}})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: userPath(account.ID), token: student})

	invalid := problemOf(t, it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: "/api/v1/account/profile", token: student,
		body: map[string]any{"first_name": " ", "country": "XX", "timezone": "Local", "preferred_language": "fr"},
	}))
	if invalid.Details == nil || len(*invalid.Details) != 4 {
		t.Errorf("every invalid field is reported: %+v", invalid)
	}

	// Interests are shared tags: another user's spelling reuses the first one.
	other := it.login(t, it.createAccount(t, "student").Username).access
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: "/api/v1/account/profile", token: other,
		body: map[string]any{"interests": []string{strings.ToUpper(tag)}}})
	suggested := decode[generated.InterestList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: "/api/v1/interests?q=" + strings.ToLower(tag[:len(tag)-4]), token: other}))
	if !slices.Equal(suggested.Items, []string{tag}) {
		t.Errorf("suggestions = %v", suggested.Items)
	}
	none := decode[generated.InterestList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: "/api/v1/interests?q=" + tag[:5] + "%25", token: other}))
	if len(none.Items) != 0 {
		t.Errorf("a LIKE wildcard matched: %v", none.Items)
	}
}

func TestIntegrationAvatars(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access
	account := it.createAccount(t, "student")
	student := it.login(t, account.Username).access
	other := it.createAccount(t, "student")

	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatalf("encode: %v", err)
	}
	picture := buf.Bytes()

	uploaded := decode[generated.AvatarUploadResponse](t,
		it.uploadAvatar(t, http.StatusCreated, "/api/v1/account/avatar", student, "me.png", picture))
	if !strings.HasPrefix(uploaded.AvatarUrl, iam.AvatarURLPrefix) || uploaded.ContentType != "image/png" ||
		uploaded.FileSize != int64(len(picture)) {
		t.Fatalf("uploaded = %+v", uploaded)
	}
	served := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: uploaded.AvatarUrl})
	if !bytes.Equal(served.body, picture) || served.header.Get("Content-Type") != "image/png" ||
		served.header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(served.header.Get("Content-Security-Policy"), "sandbox") ||
		!strings.HasPrefix(served.header.Get("Cache-Control"), "private") {
		t.Errorf("served %d bytes with %v", len(served.body), served.header)
	}
	me := decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(student)))
	if me.AvatarUrl == nil || *me.AvatarUrl != uploaded.AvatarUrl {
		t.Errorf("me.avatar_url = %v", me.AvatarUrl)
	}

	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`)
	for name, raw := range map[string][]byte{
		"evil.svg":  svg,
		"evil.png":  svg,
		"anim.gif":  []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"),
		"fake.png":  append([]byte("\x89PNG\r\n\x1a\n"), "<html><script>alert(1)</script>"...),
		"page.html": []byte("<!DOCTYPE html><script>alert(1)</script>"),
		"big.png":   append(slices.Clone(picture), make([]byte, iam.MaxAvatarSize)...),
	} {
		if fieldError(t, it.uploadAvatar(t, http.StatusBadRequest, "/api/v1/account/avatar", student, name, raw), "file") == "" {
			t.Errorf("%s: the file field is not explained", name)
		}
	}
	// The rejected files left the old picture alone.
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: uploaded.AvatarUrl})

	// Someone else's picture needs user:manage.
	it.uploadAvatar(t, http.StatusForbidden, userPath(other.ID)+"/avatar", student, "x.png", picture)
	it.expect(t, http.StatusForbidden, call{method: http.MethodDelete, path: userPath(other.ID) + "/avatar", token: student})
	it.uploadAvatar(t, http.StatusNotFound, userPath(uuid.New())+"/avatar", admin, "x.png", picture)

	replaced := decode[generated.AvatarUploadResponse](t,
		it.uploadAvatar(t, http.StatusCreated, userPath(account.ID)+"/avatar", admin, "new.png", picture))
	if replaced.AvatarUrl == uploaded.AvatarUrl {
		t.Error("a new picture must get a new name")
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: uploaded.AvatarUrl})
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: replaced.AvatarUrl})

	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: "/api/v1/account/avatar", token: student})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: replaced.AvatarUrl})
	if me := decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(student))); me.AvatarUrl != nil {
		t.Errorf("me.avatar_url = %v after the delete", *me.AvatarUrl)
	}
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: "/api/v1/account/avatar", token: student})
	for _, path := range []string{
		"/api/v1/avatars/" + uuid.NewString() + ".png",
		"/api/v1/avatars/" + uuid.NewString() + ".svg",
		"/api/v1/avatars/..%2F..%2Fetc%2Fpasswd",
	} {
		it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: path})
	}
}

// uploadAvatar posts raw as the picture at path and checks the status.
func (it *integration) uploadAvatar(t *testing.T, status int, path, token, filename string, raw []byte) reply {
	t.Helper()
	result := it.upload(t, token, path, filename, raw, nil)
	if result.status != status {
		t.Fatalf("POST %s with %s = %d %s, want %d", path, filename, result.status, result.body, status)
	}
	return result
}

// removeTagsAfterTest deletes the interest tags, which outlive their users.
func (it *integration) removeTagsAfterTest(t *testing.T, names ...string) {
	t.Helper()
	keys := make([]string, len(names))
	for i, name := range names {
		keys[i] = strings.ToLower(name)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, err := it.pool.Exec(ctx, "DELETE FROM interest_tags WHERE name_key = ANY($1)", keys); err != nil {
			t.Errorf("delete interest tags: %v", err)
		}
	})
}

func TestIntegrationParticipantEmailVisibility(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	private := generated.CourseVisibilityPrivate
	created := it.publishedCourse(t, admin, func(r *generated.CreateCourseRequest) { r.Visibility = &private })
	path := coursePath(created.Id, "enrollments")
	teacher, hidden, shown := it.member(t, ""), it.member(t, ""), it.member(t, "")
	teacherRole := generated.CourseRoleTeacher
	it.expect(t, http.StatusCreated, call{method: http.MethodPost, path: path, token: admin.token,
		body: generated.CreateEnrollmentRequest{UserId: teacher.ID, RoleSlug: &teacherRole}})
	for _, student := range []member{hidden, shown} {
		it.expect(t, http.StatusCreated, call{method: http.MethodPost, path: path, token: teacher.token,
			body: generated.CreateEnrollmentRequest{UserId: student.ID}})
	}
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: "/api/v1/account/profile", token: hidden.token,
		body: generated.UpdateAccountProfileRequest{EmailVisibility: refOf(generated.EmailVisibility(iam.EmailHidden))}})

	emails := func(token string) map[uuid.UUID]*string {
		t.Helper()
		list := decode[generated.EnrollmentList](t, it.expect(t, http.StatusOK,
			call{method: http.MethodGet, path: path, token: token}))
		got := map[uuid.UUID]*string{}
		for _, enrollment := range list.Items {
			if enrollment.User != nil {
				got[enrollment.UserId] = enrollment.User.Email
			}
		}
		return got
	}
	// Course staff share the course with the students, but not a hidden email.
	byTeacher := emails(teacher.token)
	if byTeacher[hidden.ID] != nil {
		t.Errorf("the teacher sees the hidden email %q", *byTeacher[hidden.ID])
	}
	if email := byTeacher[shown.ID]; email == nil || !strings.EqualFold(*email, shown.Email) {
		t.Errorf("the teacher does not see the shared email: %v", email)
	}
	// Who administers users sees every email, as in the user administration.
	if email := emails(admin.token)[hidden.ID]; email == nil || !strings.EqualFold(*email, hidden.Email) {
		t.Errorf("the administrator does not see the hidden email: %v", email)
	}
}
