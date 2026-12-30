package iam

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

func TestAccountChangesAreAnnounced(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	update := func(changes UserChanges) []eventbus.Event {
		t.Helper()
		f.publisher.published = nil
		if _, err := f.service.UpdateUser(t.Context(), f.adminID, f.userID, changes); err != nil {
			t.Fatalf("UpdateUser(%+v): %v", changes, err)
		}
		return f.publisher.published
	}
	yes, no := true, false
	password, email, name := "a-new-Password-1", "moved@example.test", "Renamed"

	for _, step := range []struct {
		label   string
		changes UserChanges
		want    []string
	}{
		{"a name", UserChanges{FirstName: &name}, nil},
		{"suspend", UserChanges{Suspended: &yes}, []string{EventUserSuspended}},
		{"suspend again", UserChanges{Suspended: &yes}, nil},
		{"activate", UserChanges{Suspended: &no}, []string{EventUserActivated}},
		{"password", UserChanges{Password: &password}, []string{EventUserPasswordChanged}},
		{"email", UserChanges{Email: &email}, []string{EventUserSignInChanged}},
		{"forced change", UserChanges{ForcePasswordChange: &yes}, []string{EventUserSignInChanged}},
	} {
		events := update(step.changes)
		names := make([]string, len(events))
		for i, event := range events {
			names[i] = event.EventName()
		}
		if !slices.Equal(names, step.want) {
			t.Errorf("%s: events = %v, want %v", step.label, names, step.want)
		}
		if strings.Contains(fmt.Sprintf("%+v", events), password) {
			t.Errorf("%s: an event carries the password: %+v", step.label, events)
		}
	}

	f.publisher.published = nil
	if err := f.service.DeleteUser(t.Context(), f.adminID, f.userID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if len(f.publisher.published) != 1 {
		t.Fatalf("events = %+v, want one", f.publisher.published)
	}
	deleted, ok := f.publisher.published[0].(UserDeleted)
	if !ok || deleted.UserID != f.userID || deleted.ActorID != f.adminID || deleted.Email != email ||
		!strings.HasPrefix(deleted.Name, name) || deleted.OccurredAt.IsZero() {
		t.Errorf("event = %+v, want the deleted account by name", f.publisher.published[0])
	}
}

func TestOwnAccountChangesAreNotAnnounced(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	name := "Renamed"
	if _, err := f.service.UpdateAccount(t.Context(), f.userID, AccountChanges{FirstName: &name}); err != nil {
		t.Fatalf("UpdateAccount: %v", err)
	}
	if len(f.publisher.events) != 0 {
		t.Errorf("events = %v, want none", f.publisher.events)
	}
}

func TestSettingsEventsNameSecretsOnly(t *testing.T) {
	t.Parallel()
	f, _ := newEnterpriseFixture(t)
	yes := true
	issuer, clientID, host := "https://reader:idp-user-info@idp.example.test/realm", "elgo", "ldap.example.test"
	bindDN, baseDN, filter := "cn=svc,dc=example", "dc=example", "(uid={{username}})"
	secrets := []string{"the-smtp-secret", "the-oidc-secret", "the-ldap-secret", "idp-user-info"}

	if _, err := f.service.UpdateSMTPSettings(t.Context(), f.adminID, SMTPChanges{
		Enabled: true, Host: "smtp.example.test", Port: 465, Encryption: "tls", Username: "mailer",
		Password: secrets[0], FromAddress: "a@example.test",
	}); err != nil {
		t.Fatalf("UpdateSMTPSettings: %v", err)
	}
	mail, ok := f.publisher.published[0].(SMTPSettingsUpdated)
	if !ok || mail.ActorID != f.adminID || !mail.Enabled || mail.Host != "smtp.example.test" || mail.Port != 465 ||
		!slices.Equal(mail.ChangedFields, []string{"enabled", "host", "port", "encryption", "username", "password", "from_address"}) {
		t.Errorf("event = %+v", f.publisher.published[0])
	}

	f.publisher.published = nil
	update := func(changes AuthSettingsChanges) AuthSettingsUpdated {
		t.Helper()
		if _, err := f.service.UpdateAuthSettings(t.Context(), f.adminID, changes); err != nil {
			t.Fatalf("UpdateAuthSettings: %v", err)
		}
		event, isUpdate := f.publisher.published[len(f.publisher.published)-1].(AuthSettingsUpdated)
		if !isUpdate || event.ActorID != f.adminID {
			t.Fatalf("event = %+v", f.publisher.published)
		}
		return event
	}
	first := update(AuthSettingsChanges{
		RegistrationMode: RegistrationOpen, OIDCEnabled: &yes, OIDCIssuerURL: &issuer, OIDCClientID: &clientID,
		OIDCClientSecret: secrets[1], LDAPEnabled: &yes, LDAPHost: &host, LDAPBindDN: &bindDN,
		LDAPBindPassword: secrets[2], LDAPBaseDN: &baseDN, LDAPUserFilter: &filter,
	})
	areas := map[string]AuthAreaChange{}
	for _, change := range first.Changes {
		areas[change.Area] = change
	}
	if len(areas) != 3 || !areas[AreaOIDC].Enabled || !slices.Contains(areas[AreaOIDC].ChangedFields, "client_secret") ||
		areas[AreaLDAP].Host != host || !slices.Contains(areas[AreaLDAP].ChangedFields, "bind_password") ||
		!areas[AreaRegistration].Enabled || first.RegistrationMode != RegistrationOpen {
		t.Errorf("changes = %+v", first.Changes)
	}
	if again := update(AuthSettingsChanges{RegistrationMode: RegistrationOpen}); len(again.Changes) != 0 {
		t.Errorf("saving the same settings changed %+v", again.Changes)
	}

	said := fmt.Sprintf("%+v", append(f.publisher.published, mail))
	for _, secret := range secrets {
		if strings.Contains(said, secret) {
			t.Errorf("the events carry the secret %q", secret)
		}
	}
}
