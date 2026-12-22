package api

import (
	"context"
	"fmt"

	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/modules/theme"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
)

// ThemeConfig is the part of theme the emails need: *theme.Service.
type ThemeConfig interface {
	Get(ctx context.Context) (theme.Config, error)
}

// SiteSettings is the part of site the emails need: *site.Service.
type SiteSettings interface {
	Get(ctx context.Context) (site.Settings, error)
}

// MailSite tells iam the name and language of the portal its emails speak for,
// so that it depends on neither the theme nor the site module.
type MailSite struct {
	theme ThemeConfig
	site  SiteSettings
}

var _ iam.SiteInfo = MailSite{}

// NewMailSite creates a MailSite.
func NewMailSite(themes ThemeConfig, sites SiteSettings) MailSite {
	return MailSite{theme: themes, site: sites}
}

// MailSite implements iam.SiteInfo.
func (m MailSite) MailSite(ctx context.Context) (mailer.Site, error) {
	config, err := m.theme.Get(ctx)
	if err != nil {
		return mailer.Site{}, fmt.Errorf("api.MailSite: %w", err)
	}
	settings, err := m.site.Get(ctx)
	if err != nil {
		return mailer.Site{}, fmt.Errorf("api.MailSite: %w", err)
	}
	return mailer.Site{Name: config.InstitutionName, Locale: string(settings.DefaultLocale)}, nil
}
