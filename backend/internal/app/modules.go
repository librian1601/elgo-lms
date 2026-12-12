package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/installer"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/modules/theme"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// modules gives the installer what it needs of iam, site and theme.
type modules struct{}

var _ installer.Modules = modules{}

func (modules) SupportedLocales() []string {
	locales := site.SupportedLocales()
	names := make([]string, len(locales))
	for i, l := range locales {
		names[i] = string(l)
	}
	return names
}

func (modules) CheckAdmin(admin installer.AdminSeed) error {
	return adminFields(iam.CheckNewUser(newAdmin(admin)))
}

// newAdmin names the administrator from the installer's one name field.
func newAdmin(admin installer.AdminSeed) iam.NewUser {
	first, last := iam.SplitFullName(admin.FullName)
	return iam.NewUser{
		Email: admin.Email, Username: iam.InstallerAdminUsername,
		FirstName: first, LastName: last, LastNameOptional: true, Password: admin.Password,
	}
}

// adminFields names the fields of an iam validation error as InstallAdmin
// does, whose one name field iam splits in two.
func adminFields(err error) error {
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) {
		return err
	}
	fields := map[string]string{}
	for key, reason := range invalid.Fields {
		if key == "first_name" || key == "last_name" {
			key = "full_name"
		}
		fields[key] = reason
	}
	return &apperr.ValidationError{Fields: fields}
}

func (modules) CheckInstitution(name, presetID string) error {
	_, err := theme.InstallConfig(presetID, name, "")
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) {
		return err
	}
	// Name the fields as InstallInstitution does.
	fields := map[string]string{}
	for key, reason := range invalid.Fields {
		if key == "institution_name" {
			key = "name"
		}
		fields[key] = reason
	}
	return &apperr.ValidationError{Fields: fields}
}

func (modules) ValidateLogo(raw []byte) error {
	_, err := theme.ValidateLogoImage(raw)
	return err
}

func (modules) SaveLogo(ctx context.Context, files storage.Store, raw []byte) (string, error) {
	upload, err := theme.SaveLogo(ctx, files, raw)
	if err != nil {
		return "", err
	}
	return upload.LogoURL, nil
}

func (modules) DeleteLogo(ctx context.Context, files storage.Store, logoURL string) error {
	return theme.DeleteLogo(ctx, files, logoURL)
}

func (modules) SystemAdminExists(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	return iam.SystemAdminExists(ctx, pool)
}

func (modules) Seed(ctx context.Context, tx pgx.Tx, seed installer.Seed) (installer.Admin, error) {
	user, err := iam.CreateFirstAdmin(ctx, tx, newAdmin(seed.Admin))
	if err != nil {
		return installer.Admin{}, err
	}
	if err = site.SeedSettings(ctx, tx, site.Locale(seed.Locale), user.ID); err != nil {
		return installer.Admin{}, err
	}
	cfg, err := theme.InstallConfig(seed.Institution.PresetID, seed.Institution.Name, seed.Institution.LogoURL)
	if err != nil {
		return installer.Admin{}, err
	}
	if err = theme.SeedActiveTheme(ctx, tx, cfg, user.ID); err != nil {
		return installer.Admin{}, err
	}
	return installer.Admin{ID: user.ID, Email: user.Email, Username: user.Username}, nil
}

func (modules) ForgetCached(ctx context.Context, client *redis.Client) error {
	if err := client.Del(ctx, site.CacheKey, theme.CacheKey).Err(); err != nil {
		return fmt.Errorf("app: forget cached settings: %w", err)
	}
	return nil
}
