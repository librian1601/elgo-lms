package mailer

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	testLink      = "https://lms.example.test/verify-email?token=abc_-123"
	testResetLink = "https://lms.example.test/reset-password?token=xyz_-789"
	testLogin     = "https://lms.example.test/login"
)

func allEmails(t *testing.T, site Site, name, reason string) map[string]Message {
	t.Helper()
	emails := map[string]Message{}
	add := func(kind string, msg Message, err error) {
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		emails[kind] = msg
	}
	msg, err := VerificationEmail(site, "user@example.test", testLink, 24*time.Hour)
	add("verification", msg, err)
	msg, err = ApprovedEmail(site, "user@example.test", name, testLogin)
	add("approved", msg, err)
	msg, err = RejectedEmail(site, "user@example.test", name, reason)
	add("rejected", msg, err)
	msg, err = TestEmail(site, "user@example.test")
	add("test", msg, err)
	msg, err = GeneratedPasswordEmail(site, "user@example.test", name, "ani_s", "Tmp!Pass99", testLogin)
	add("generated_password", msg, err)
	msg, err = PasswordResetEmail(site, "user@example.test", name, testResetLink, time.Hour)
	add("password_reset", msg, err)
	return emails
}

func TestEmailContent(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		site     Site
		lang     string
		name     string
		expected map[string][]string
	}{
		{Site{}, "id", "elgo-lms", map[string][]string{
			"verification": {testLink, "24 jam"}, "approved": {testLogin, "Halo Ani,"},
			"rejected": {"Halo Ani,", "Data tidak lengkap"}, "test": {"uji coba"},
			"generated_password": {"Halo Ani,", "ani_s", "Tmp!Pass99", testLogin},
			"password_reset":     {"Halo Ani,", testResetLink, "1 jam"},
		}},
		{Site{Name: "Portal Belajar", Locale: "id"}, "id", "Portal Belajar", map[string][]string{
			"verification": {testLink}, "rejected": {"Data tidak lengkap"},
			"generated_password": {"ani_s", "Tmp!Pass99"}, "password_reset": {testResetLink},
		}},
		{Site{Name: "Learning Portal", Locale: "en"}, "en", "Learning Portal", map[string][]string{
			"verification": {testLink, "24 hours"}, "approved": {testLogin, "Hello Ani,"},
			"rejected": {"Data tidak lengkap"}, "test": {"test email"},
			"generated_password": {"Hello Ani,", "ani_s", "Tmp!Pass99", testLogin},
			"password_reset":     {"Hello Ani,", testResetLink, "1 hour"},
		}},
		// A language pack has no texts for emails.
		{Site{Name: "Portail", Locale: "fr"}, "en", "Portail", nil},
	} {
		for kind, msg := range allEmails(t, tt.site, "Ani", "Data tidak lengkap") {
			if !strings.Contains(msg.Subject, tt.name) || msg.To != "user@example.test" {
				t.Errorf("%s: subject %q to %q", kind, msg.Subject, msg.To)
			}
			if !strings.Contains(msg.HTML, `<html lang="`+tt.lang+`">`) {
				t.Errorf("%s: not in %s:\n%s", kind, tt.lang, msg.HTML)
			}
			for _, want := range append([]string{tt.name}, tt.expected[kind]...) {
				if !strings.Contains(msg.Text, want) || !strings.Contains(msg.HTML, want) {
					t.Errorf("%s in %s: %q is missing:\n%s\n%s", kind, tt.lang, want, msg.Text, msg.HTML)
				}
			}
			for _, unwanted := range []string{"%!", "ZgotmplZ", "<no value>"} {
				if strings.Contains(msg.Subject+msg.Text+msg.HTML, unwanted) {
					t.Errorf("%s: contains %q:\n%s", kind, unwanted, msg.HTML)
				}
			}
		}
	}
}

func TestEmailContentEscapes(t *testing.T) {
	t.Parallel()
	site := Site{Name: "Portal\r\nBcc: x@example.test <b>"}
	for kind, msg := range allEmails(t, site, "<script>alert(1)</script>", "<img src=x>\nsecond line") {
		if strings.ContainsAny(msg.Subject, "\r\n") {
			t.Errorf("%s: subject %q has a line break", kind, msg.Subject)
		}
		if found := regexp.MustCompile(`<script|<img|<b>`).FindString(msg.HTML); found != "" {
			t.Errorf("%s: %q was not escaped:\n%s", kind, found, msg.HTML)
		}
	}
	rejected := allEmails(t, Site{}, "Ani", "one\ntwo")["rejected"]
	if !strings.Contains(rejected.Text, "> one\n> two") {
		t.Errorf("the reason is not quoted:\n%s", rejected.Text)
	}
}

func TestRejectedEmailWithoutReason(t *testing.T) {
	t.Parallel()
	msg := allEmails(t, Site{Locale: "en"}, "Ani", " \n")["rejected"]
	if strings.Contains(msg.Text, "reason") || strings.Contains(msg.HTML, "blockquote") {
		t.Errorf("mentions a reason that was not given:\n%s", msg.Text)
	}
}
