package mailer

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"
)

// defaultSiteName is used until an administrator names the portal.
const defaultSiteName = "elgo-lms"

// Site is the portal the emails speak for.
type Site struct {
	// Name is the name of the portal; empty uses defaultSiteName.
	Name string
	// Locale is the default language of the portal. Indonesian and English are
	// written out; every other language gets English.
	Locale string
}

func (s Site) name() string {
	if name := cleanHeader(s.Name); name != "" {
		return name
	}
	return defaultSiteName
}

func (s Site) indonesian() bool {
	locale := strings.ToLower(s.Locale)
	return locale == "" || locale == "id" || strings.HasPrefix(locale, "id-")
}

// pick returns the text in the language of the site.
func (s Site) pick(indonesian, english string) string {
	if s.indonesian() {
		return indonesian
	}
	return english
}

func (s Site) greeting(name string) string {
	if name = cleanHeader(name); name != "" {
		return s.pick("Halo ", "Hello ") + name + ","
	}
	return s.pick("Halo,", "Hello,")
}

// letter is the content both versions of an email are made from.
type letter struct {
	Lang     string
	Subject  string
	Greeting string
	Before   []string
	// Quote is set apart from the text, as somebody else's words.
	Quote string
	// Action is the label of the link to URL.
	Action string
	URL    string
	// LinkHint introduces the bare link, for clients that hide the labelled one.
	LinkHint string
	After    []string
	Footer   string
}

// No colours: the mail client's own fit its light or dark appearance.
var htmlLetter = template.Must(template.New("letter").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Subject}}</title>
</head>
<body style="font-family: sans-serif; font-size: 16px; line-height: 1.5;">
<div style="max-width: 36em; margin: 0 auto; padding: 1em;">
<p>{{.Greeting}}</p>
{{range .Before}}<p>{{.}}</p>
{{end}}{{if .Quote}}<blockquote style="white-space: pre-line;">{{.Quote}}</blockquote>
{{end}}{{if .URL}}<p><a href="{{.URL}}"><strong>{{.Action}}</strong></a></p>
<p>{{.LinkHint}}<br><a href="{{.URL}}" style="word-break: break-all;">{{.URL}}</a></p>
{{end}}{{range .After}}<p>{{.}}</p>
{{end}}<p><small>{{.Footer}}</small></p>
</div>
</body>
</html>
`))

func (l letter) text() string {
	paragraphs := append([]string{l.Greeting}, l.Before...)
	if l.Quote != "" {
		paragraphs = append(paragraphs, "> "+strings.ReplaceAll(l.Quote, "\n", "\n> "))
	}
	if l.URL != "" {
		paragraphs = append(paragraphs, l.Action+":\n"+l.URL)
	}
	paragraphs = append(paragraphs, l.After...)
	return strings.Join(append(paragraphs, "-- \n"+l.Footer), "\n\n") + "\n"
}

func (s Site) message(to string, l letter) (Message, error) {
	l.Lang = s.pick("id", "en")
	l.LinkHint = s.pick("Atau salin tautan ini ke peramban Anda:", "Or copy this link into your browser:")
	l.Footer = fmt.Sprintf(s.pick(
		"Email ini dikirim otomatis oleh %s. Anda tidak perlu membalasnya.",
		"This email was sent automatically by %s. There is no need to reply."), s.name())
	var html bytes.Buffer
	if err := htmlLetter.Execute(&html, l); err != nil {
		return Message{}, fmt.Errorf("mailer: render email: %w", err)
	}
	return Message{To: to, Subject: l.Subject, Text: l.text(), HTML: html.String()}, nil
}

// VerificationEmail asks the owner of an address to confirm it by opening link.
//
// It does not repeat the name given at registration: nobody has confirmed yet
// that the recipient is the one who registered, and the site must not carry a
// stranger's text to an address of their choosing.
func VerificationEmail(site Site, to, link string, validFor time.Duration) (Message, error) {
	hours := int(validFor.Hours())
	return site.message(to, letter{
		Subject:  fmt.Sprintf(site.pick("Verifikasi alamat email Anda di %s", "Verify your email address for %s"), site.name()),
		Greeting: site.greeting(""),
		Before: []string{fmt.Sprintf(site.pick(
			"Alamat email ini dipakai untuk mendaftar akun di %s. Buka tautan berikut untuk memverifikasinya.",
			"This email address was used to register an account at %s. Open the link below to verify it."), site.name())},
		Action: site.pick("Verifikasi alamat email", "Verify email address"),
		URL:    link,
		After: []string{
			fmt.Sprintf(site.pick(
				"Tautan ini berlaku selama %d jam dan hanya dapat dipakai satu kali.",
				"The link is valid for %d hours and can be used once."), hours),
			site.pick(
				"Jika Anda tidak merasa mendaftar, abaikan email ini.",
				"If you did not register, you can ignore this email."),
		},
	})
}

// ApprovedEmail tells a user that an administrator approved their account.
func ApprovedEmail(site Site, to, name, loginURL string) (Message, error) {
	return site.message(to, letter{
		Subject:  fmt.Sprintf(site.pick("Akun Anda di %s telah disetujui", "Your account at %s has been approved"), site.name()),
		Greeting: site.greeting(name),
		Before: []string{fmt.Sprintf(site.pick(
			"Administrator telah menyetujui pendaftaran akun Anda di %s. Anda sekarang dapat masuk.",
			"An administrator has approved your registration at %s. You can now sign in."), site.name())},
		Action: site.pick("Masuk", "Sign in"),
		URL:    loginURL,
	})
}

// RejectedEmail tells a user that an administrator turned their registration
// down, with the reason if one was given.
func RejectedEmail(site Site, to, name, reason string) (Message, error) {
	body := letter{
		Subject:  fmt.Sprintf(site.pick("Pendaftaran akun Anda di %s tidak disetujui", "Your registration at %s was not approved"), site.name()),
		Greeting: site.greeting(name),
		Before: []string{fmt.Sprintf(site.pick(
			"Administrator telah meninjau pendaftaran akun Anda di %s dan tidak menyetujuinya.",
			"An administrator has reviewed your registration at %s and did not approve it."), site.name())},
		After: []string{site.pick(
			"Jika menurut Anda ini keliru, hubungi administrator.",
			"If you think this is a mistake, please contact the administrator.")},
	}
	if reason = strings.TrimSpace(reason); reason != "" {
		body.Before = append(body.Before, site.pick("Alasan yang diberikan:", "The reason given:"))
		body.Quote = reason
	}
	return site.message(to, body)
}

// TestEmail shows an administrator that the SMTP settings work.
func TestEmail(site Site, to string) (Message, error) {
	return site.message(to, letter{
		Subject:  fmt.Sprintf(site.pick("Uji coba email dari %s", "Test email from %s"), site.name()),
		Greeting: site.greeting(""),
		Before: []string{fmt.Sprintf(site.pick(
			"Ini email uji coba dari %s. Jika Anda menerimanya, pengaturan SMTP sudah benar.",
			"This is a test email from %s. If you received it, the SMTP settings are correct."), site.name())},
	})
}

// GeneratedPasswordEmail sends a newly created user their sign-in details and
// one-time temporary password, reminding them to change it on first sign-in.
func GeneratedPasswordEmail(site Site, to, name, username, temporaryPassword, loginURL string) (Message, error) {
	credentials := fmt.Sprintf(site.pick(
		"Nama pengguna: %s\nEmail: %s\nKata sandi sementara: %s",
		"Username: %s\nEmail: %s\nTemporary password: %s"),
		cleanHeader(username), cleanHeader(to), temporaryPassword)
	return site.message(to, letter{
		Subject:  fmt.Sprintf(site.pick("Akun Anda di %s telah dibuat", "Your account at %s is ready"), site.name()),
		Greeting: site.greeting(name),
		Before: []string{fmt.Sprintf(site.pick(
			"Administrator telah membuat akun untuk Anda di %s. Gunakan kredensial berikut untuk masuk pertama kali:",
			"An administrator has created an account for you at %s. Use the credentials below to sign in for the first time:"), site.name())},
		Quote:  credentials,
		Action: site.pick("Masuk sekarang", "Sign in"),
		URL:    loginURL,
		After: []string{
			site.pick(
				"Demi keamanan, Anda akan diminta mengganti kata sandi sementara ini segera setelah masuk.",
				"For your security, you will be required to change this temporary password immediately after signing in."),
			site.pick(
				"Jangan bagikan kata sandi ini kepada siapa pun.",
				"Do not share this password with anyone."),
		},
	})
}

// PasswordResetEmail sends a single-use password reset link valid for validFor.
func PasswordResetEmail(site Site, to, name, resetURL string, validFor time.Duration) (Message, error) {
	minutes := max(1, int(validFor.Minutes()))
	var validity string
	if minutes >= 60 && minutes%60 == 0 {
		hours := minutes / 60
		if hours == 1 {
			validity = site.pick(
				"Tautan ini berlaku selama 1 jam dan hanya dapat dipakai satu kali.",
				"This link is valid for 1 hour and can only be used once.")
		} else {
			validity = fmt.Sprintf(site.pick(
				"Tautan ini berlaku selama %d jam dan hanya dapat dipakai satu kali.",
				"This link is valid for %d hours and can only be used once."), hours)
		}
	} else {
		validity = fmt.Sprintf(site.pick(
			"Tautan ini berlaku selama %d menit dan hanya dapat dipakai satu kali.",
			"This link is valid for %d minutes and can only be used once."), minutes)
	}
	return site.message(to, letter{
		Subject:  fmt.Sprintf(site.pick("Atur ulang kata sandi Anda di %s", "Reset your password for %s"), site.name()),
		Greeting: site.greeting(name),
		Before: []string{fmt.Sprintf(site.pick(
			"Kami menerima permintaan untuk mengatur ulang kata sandi akun Anda di %s. Buka tautan berikut untuk membuat kata sandi baru.",
			"We received a request to reset the password for your account at %s. Open the link below to choose a new password."), site.name())},
		Action: site.pick("Atur ulang kata sandi", "Reset password"),
		URL:    resetURL,
		After: []string{
			validity,
			site.pick(
				"Jika Anda tidak meminta pengaturan ulang kata sandi, abaikan email ini. Kata sandi Anda tidak akan berubah.",
				"If you did not request a password reset, you can safely ignore this email. Your password will remain unchanged."),
		},
	})
}

// NotificationEmail formats a clean plain-text and HTML email for an in-app
// notification when the recipient has email delivery enabled and SMTP is active.
func NotificationEmail(site Site, to, name, title, body, actionURL string) (Message, error) {
	subject := cleanHeader(title)
	if subject == "" {
		subject = fmt.Sprintf(site.pick("Notifikasi baru di %s", "New notification from %s"), site.name())
	} else {
		subject = fmt.Sprintf("[%s] %s", site.name(), subject)
	}
	before := []string{}
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		before = append(before, trimmed)
	}
	if trimmed := strings.TrimSpace(body); trimmed != "" {
		before = append(before, trimmed)
	}
	if len(before) == 0 {
		before = append(before, fmt.Sprintf(site.pick(
			"Anda memiliki pembaruan baru di %s.",
			"You have a new update on %s."), site.name()))
	}
	return site.message(to, letter{
		Subject:  subject,
		Greeting: site.greeting(name),
		Before:   before,
		Action:   site.pick("Buka di portal", "Open in portal"),
		URL:      strings.TrimSpace(actionURL),
	})
}
