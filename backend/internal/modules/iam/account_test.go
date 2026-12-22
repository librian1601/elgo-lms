package iam

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestSuspensionEndsEverySessionAtOnce(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	devices := []Session{f.login(t), f.login(t)}
	suspended := true
	if _, err := f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{Suspended: &suspended}); err != nil {
		t.Fatalf("suspend: %v", err)
	}

	for id, token := range f.store.tokens {
		if token.RevokedAt == nil {
			t.Errorf("refresh token %s survived the suspension", id)
		}
	}
	for i, device := range devices {
		if _, err := f.service.Authenticate(t.Context(), device.AccessToken); !errors.Is(err, apperr.ErrUnauthorized) {
			t.Errorf("device %d access token: %v", i, err)
		}
		// Told why, and not taken for a stolen token being reused.
		if _, err := f.refresh(t, device.RefreshToken); deniedCode(err) != "account_suspended" {
			t.Errorf("device %d refresh: %v", i, err)
		}
	}
	if !slices.Contains(f.authorizer.invalidated, f.userID) {
		t.Error("the cached permissions of the suspended user were kept")
	}

	// A refresh of a live session of a suspended account says why.
	suspended = false
	if _, err := f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{Suspended: &suspended}); err != nil {
		t.Fatalf("lift: %v", err)
	}
	session := f.login(t)
	user := f.store.users[f.userID]
	user.Suspended = true
	f.store.users[f.userID] = user
	if _, err := f.refresh(t, session.RefreshToken); deniedCode(err) != "account_suspended" {
		t.Errorf("refresh of a suspended account: %v", err)
	}
	for _, token := range f.store.tokens {
		if token.RevokedAt == nil {
			t.Error("the family of a suspended account must be revoked")
		}
	}
	if strings.Contains(f.logs.String(), "reuse") {
		t.Errorf("a suspension was logged as token reuse: %s", f.logs.String())
	}
}

func TestForcedPasswordChange(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	force := true
	if _, err := f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{ForcePasswordChange: &force}); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	old := f.login(t)
	caller, err := f.service.AuthenticateSession(t.Context(), old.AccessToken)
	if err != nil || !caller.MustChangePassword || caller.UserID != f.userID {
		t.Fatalf("AuthenticateSession = %+v, %v", caller, err)
	}
	if _, err = f.service.Authenticate(t.Context(), old.AccessToken); deniedCode(err) != "password_change_required" ||
		!errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("Authenticate = %v, want password_change_required", err)
	}

	const next = "a-brand-new-password"
	rejected := []struct{ name, current, next, field string }{
		{"wrong current password", "not-my-password", next, "current_password"},
		{"empty current password", "", next, "current_password"},
		{"short new password", userPassword, "short", "new_password"},
		{"unchanged password", userPassword, userPassword, "new_password"},
	}
	for _, tt := range rejected {
		_, err = f.service.ChangePassword(t.Context(), f.userID, tt.current, tt.next, ClientInfo{})
		var invalid *apperr.ValidationError
		if !errors.As(err, &invalid) || invalid.Fields[tt.field] == "" {
			t.Errorf("%s: %v, want an error on %s", tt.name, err, tt.field)
		}
	}

	session, err := f.service.ChangePassword(t.Context(), f.userID, userPassword, next, ClientInfo{UserAgent: "test"})
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if session.User.ForcePasswordChange || f.store.users[f.userID].ForcePasswordChange {
		t.Error("the flag was not cleared")
	}
	caller, err = f.service.AuthenticateSession(t.Context(), session.AccessToken)
	if err != nil || caller.MustChangePassword {
		t.Errorf("new session = %+v, %v", caller, err)
	}
	if _, err = f.service.Authenticate(t.Context(), old.AccessToken); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Errorf("the old session lives on: %v", err)
	}
	if _, err = f.refresh(t, old.RefreshToken); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Errorf("the old refresh token works: %v", err)
	}
	if _, err = f.refresh(t, session.RefreshToken); err != nil {
		t.Errorf("the new refresh token fails: %v", err)
	}
	if _, err = f.service.Login(t.Context(), "ani", next, ClientInfo{}); err != nil {
		t.Errorf("login with the new password: %v", err)
	}
}

func TestGeneratedPassword(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	created, err := f.service.CreateUser(t.Context(), f.adminID, NewUser{
		Email: "citra@example.com", Username: "citra", FirstName: "Citra", LastName: "Dewi",
		Password: "ignored-because-generated", GeneratePassword: true,
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	password := created.GeneratedPassword
	if len(password) != generatedPasswordLen || strings.Trim(password, generatedAlphabet) != "" {
		t.Errorf("generated password %q is not %d characters of the alphabet", password, generatedPasswordLen)
	}
	if !created.User.ForcePasswordChange {
		t.Error("a generated password must be changed at the first sign-in")
	}
	if _, err = f.service.Login(t.Context(), "citra", "ignored-because-generated", ClientInfo{}); err == nil {
		t.Error("the password in the request was used")
	}
	session, err := f.service.Login(t.Context(), "citra", password, ClientInfo{})
	if err != nil {
		t.Fatalf("login with the generated password: %v", err)
	}
	if caller, err := f.service.AuthenticateSession(t.Context(), session.AccessToken); err != nil || !caller.MustChangePassword {
		t.Errorf("session = %+v, %v", caller, err)
	}
	if strings.Contains(f.logs.String(), password) {
		t.Error("the generated password was logged")
	}

	seen := map[string]bool{password: true}
	for range 200 {
		next, err := generatePassword()
		if err != nil || seen[next] {
			t.Fatalf("generatePassword = %q, %v (repeated: %v)", next, err, seen[next])
		}
		seen[next] = true
	}
}

func TestDescriptionIsSanitized(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	hostile := `<p onclick="steal()">Hi <a href="javascript:alert(1)">x</a><script>alert(1)</script></p>` +
		`<img src=x onerror=alert(1)><svg onload=alert(1)><circle/></svg>`
	created, err := f.service.CreateUser(t.Context(), f.adminID, NewUser{
		Email: "dedi@example.com", Username: "dedi", FirstName: "Dedi", LastName: "Kurniawan", Password: "password-1",
		Profile: ProfileChanges{Description: &hostile},
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	stored := f.store.profiles[created.User.ID].Description
	for _, banned := range []string{"onclick", "javascript:", "<script", "alert", "<img", "<svg", "onerror"} {
		if strings.Contains(stored, banned) {
			t.Errorf("stored description keeps %q: %s", banned, stored)
		}
	}
	if !strings.HasPrefix(stored, "<p>Hi ") {
		t.Errorf("stored description = %q", stored)
	}

	for _, empty := range []string{"<p></p>", "  <p><br></p> ", "<script>x</script>"} {
		var profile Profile
		profile, err = f.service.UpdateAccount(t.Context(), f.userID, AccountChanges{
			Profile: ProfileChanges{Description: &empty},
		})
		if err != nil || profile.Details.Description != "" {
			t.Errorf("description %q = %q, %v; want it empty", empty, profile.Details.Description, err)
		}
	}
	bio := `<p>Teaches <strong>maths</strong><iframe src="https://evil.example"></iframe></p>`
	profile, err := f.service.UpdateAccount(t.Context(), f.userID, AccountChanges{Profile: ProfileChanges{Description: &bio}})
	// Stripped tags leave a space behind, so that words never run together.
	got := profile.Details.Description
	if err != nil || !strings.HasPrefix(got, "<p>Teaches <strong>maths</strong>") || strings.Contains(got, "iframe") {
		t.Errorf("own description = %q, %v", got, err)
	}
}

func TestAccountChangesAreLimitedToTheProfile(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	before := f.store.users[f.userID]
	first, idNumber, visibility, city := "Anisa", "ADMIN-ONLY-42", EmailHidden, "Bandung"
	profile, err := f.service.UpdateAccount(t.Context(), f.userID, AccountChanges{
		FirstName: &first, EmailVisibility: &visibility,
		Profile:   ProfileChanges{City: &city, IDNumber: &idNumber},
		Interests: &[]string{"Biology", " biology ", "Rock   climbing"},
	})
	if err != nil {
		t.Fatalf("UpdateAccount: %v", err)
	}
	after := f.store.users[f.userID]
	if after.FirstName != "Anisa" || after.FullName != "Anisa" || after.EmailVisibility != EmailHidden {
		t.Errorf("user = %+v", after)
	}
	if after.Username != before.Username || after.Email != before.Email || after.Suspended ||
		after.AuthMethod != AuthManual || after.PasswordHash != before.PasswordHash {
		t.Errorf("an administrator's field changed: %+v", after)
	}
	if profile.Details.City != "Bandung" || profile.Details.IDNumber != "" {
		t.Errorf("profile = %+v", profile.Details)
	}
	if want := []string{"Biology", "Rock climbing"}; !slices.Equal(profile.Interests, want) {
		t.Errorf("interests = %v, want %v", profile.Interests, want)
	}
	if got, err := f.service.SearchInterests(t.Context(), "  ROCK "); err != nil || !slices.Equal(got, []string{"Rock climbing"}) {
		t.Errorf("SearchInterests = %v, %v", got, err)
	}

	// The administrator's endpoints stay closed to the user, their own account
	// included.
	suspended, nologin, role := true, AuthNoLogin, "teacher"
	for name, changes := range map[string]UserChanges{
		"suspended": {Suspended: &suspended}, "auth_method": {AuthMethod: &nologin}, "id_number": {Profile: ProfileChanges{IDNumber: &idNumber}},
	} {
		if _, err := f.service.UpdateUser(t.Context(), f.userID, f.userID, changes); !errors.Is(err, apperr.ErrForbidden) {
			t.Errorf("%s through UpdateUser: %v", name, err)
		}
	}
	if _, err := f.service.AssignRole(t.Context(), f.userID, f.userID, role, "system", nil); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("own role: %v", err)
	}
}

func TestProfileChangesMerge(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	city, country := "  Yogyakarta ", "id"
	if _, err := f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{
		Profile: ProfileChanges{City: &city, Country: &country},
	}); err != nil {
		t.Fatalf("first update: %v", err)
	}
	timezone := "UTC"
	profile, err := f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{
		Profile: ProfileChanges{Timezone: &timezone},
	})
	if err != nil {
		t.Fatalf("second update: %v", err)
	}
	want := DefaultProfile()
	want.City, want.Country, want.Timezone = "Yogyakarta", "ID", "UTC"
	if profile.Details != want {
		t.Errorf("profile = %+v, want %+v", profile.Details, want)
	}
}

func TestMeReportsSavedPreferredLanguage(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	before, err := f.service.Me(ctx, f.userID)
	if err != nil {
		t.Fatalf("Me before profile save: %v", err)
	}
	if before.Details.PreferredLanguage != "" {
		t.Errorf("Me before save preferred_language = %q, want empty", before.Details.PreferredLanguage)
	}

	langEn := "en"
	if _, err = f.service.UpdateAccount(ctx, f.userID, AccountChanges{
		Profile: ProfileChanges{PreferredLanguage: &langEn},
	}); err != nil {
		t.Fatalf("UpdateAccount(en): %v", err)
	}

	afterEn, err := f.service.Me(ctx, f.userID)
	if err != nil {
		t.Fatalf("Me after en save: %v", err)
	}
	if afterEn.Details.PreferredLanguage != "en" {
		t.Errorf("Me after en save preferred_language = %q, want %q", afterEn.Details.PreferredLanguage, "en")
	}

	langId := "id"
	if _, err = f.service.UpdateAccount(ctx, f.userID, AccountChanges{
		Profile: ProfileChanges{PreferredLanguage: &langId},
	}); err != nil {
		t.Fatalf("UpdateAccount(id): %v", err)
	}

	afterId, err := f.service.Me(ctx, f.userID)
	if err != nil {
		t.Fatalf("Me after id save: %v", err)
	}
	if afterId.Details.PreferredLanguage != "id" {
		t.Errorf("Me after id save preferred_language = %q, want %q", afterId.Details.PreferredLanguage, "id")
	}
}

func TestAvatars(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	picture := encodeTestPNG(t)

	first, err := f.service.SetAvatar(ctx, f.userID, f.userID, bytes.NewReader(picture))
	if err != nil {
		t.Fatalf("SetAvatar: %v", err)
	}
	if !strings.HasPrefix(first.URL, AvatarURLPrefix) || !strings.HasSuffix(first.URL, ".png") ||
		first.ContentType != "image/png" || first.Size != int64(len(picture)) {
		t.Errorf("upload = %+v", first)
	}
	filename := strings.TrimPrefix(first.URL, AvatarURLPrefix)
	opened, err := f.service.OpenAvatar(ctx, filename)
	if err != nil {
		t.Fatalf("OpenAvatar: %v", err)
	}
	served, err := io.ReadAll(opened.Body)
	if err != nil || !bytes.Equal(served, picture) || opened.ContentType != "image/png" {
		t.Errorf("served %d bytes as %s, %v", len(served), opened.ContentType, err)
	}

	rejected := map[string][]byte{
		"svg":         []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`),
		"gif":         []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"),
		"html as png": append([]byte("\x89PNG\r\n\x1a\n"), "<script>alert(1)</script>"...),
		"too large":   append(slices.Clone(picture), make([]byte, MaxAvatarSize)...),
	}
	for name, raw := range rejected {
		if _, err = f.service.SetAvatar(ctx, f.userID, f.userID, bytes.NewReader(raw)); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%s: %v, want a validation error", name, err)
		}
	}
	if keys := f.files.keys(); len(keys) != 1 {
		t.Errorf("rejected uploads were stored: %v", keys)
	}

	// Another user's picture needs user:manage.
	if _, err = f.service.SetAvatar(ctx, f.userID, f.adminID, bytes.NewReader(picture)); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("someone else's picture: %v", err)
	}
	second, err := f.service.SetAvatar(ctx, f.adminID, f.userID, bytes.NewReader(picture))
	if err != nil {
		t.Fatalf("administrator's upload: %v", err)
	}
	if second.URL == first.URL {
		t.Error("a new picture must get a new name")
	}
	if keys := f.files.keys(); len(keys) != 1 || !strings.HasSuffix(second.URL, strings.TrimPrefix(keys[0], avatarStoragePrefix)) {
		t.Errorf("the replaced picture was kept: %v", keys)
	}
	if _, err := f.service.OpenAvatar(ctx, filename); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("replaced picture is served: %v", err)
	}
	for _, name := range []string{"../secret.png", filename + ".svg", "avatar.png", ""} {
		if _, err := f.service.OpenAvatar(ctx, name); !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("OpenAvatar(%q) = %v", name, err)
		}
	}

	if err := f.service.DeleteAvatar(ctx, f.userID, f.userID); err != nil {
		t.Fatalf("DeleteAvatar: %v", err)
	}
	if keys := f.files.keys(); len(keys) != 0 || f.store.users[f.userID].AvatarKey != "" {
		t.Errorf("after delete: files %v, key %q", keys, f.store.users[f.userID].AvatarKey)
	}
	if err := f.service.DeleteAvatar(ctx, f.userID, f.userID); err != nil {
		t.Errorf("deleting no picture: %v", err)
	}

	// A deleted account's picture is no longer served, but stays stored for the
	// recycle bin, which brings it back with the account or deletes it on purge.
	kept, setErr := f.service.SetAvatar(ctx, f.userID, f.userID, bytes.NewReader(picture))
	if setErr != nil {
		t.Fatalf("SetAvatar: %v", setErr)
	}
	keptName := strings.TrimPrefix(kept.URL, AvatarURLPrefix)
	if _, openErr := f.service.OpenAvatar(ctx, keptName); openErr != nil {
		t.Fatalf("OpenAvatar before deletion: %v", openErr)
	}
	if deleteErr := f.service.DeleteUser(ctx, f.adminID, f.userID); deleteErr != nil {
		t.Fatalf("DeleteUser: %v", deleteErr)
	}
	if keys := f.files.keys(); len(keys) != 1 {
		t.Errorf("the deleted account's picture = %v, want it kept for the recycle bin", keys)
	}
	if _, openErr := f.service.OpenAvatar(ctx, keptName); !errors.Is(openErr, apperr.ErrNotFound) {
		t.Errorf("a deleted account's picture is served: %v", openErr)
	}
}

func encodeTestPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatalf("encode: %v", err)
	}
	return buf.Bytes()
}

func TestSplitFullName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string][2]string{
		"Ani": {"Ani", ""}, "  Budi  Santoso ": {"Budi", "Santoso"}, "Siti Nur Aisyah": {"Siti", "Nur Aisyah"},
		"": {"", ""}, "Ani\tBudi": {"Ani", "Budi"},
	} {
		if first, last := SplitFullName(name); first != want[0] || last != want[1] {
			t.Errorf("SplitFullName(%q) = %q, %q", name, first, last)
		}
	}
}
