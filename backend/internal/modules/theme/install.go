package theme

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// The curated presets the web installer offers. They match the presets of the
// Theme Studio (frontend/src/features/theme/data/themePresets.ts).
const (
	PresetPaperInk          = "paper-ink"
	PresetOxfordNavy        = "oxford-navy"
	PresetBotanicalSage     = "botanical-sage"
	PresetTerracottaLibrary = "terracotta-library"
)

var presets = map[string]Config{
	PresetPaperInk: {
		RadiusPreset: RadiusBalanced,
		FontPreset:   FontEditorialSerif,
		Light:        Default().Light,
		Dark:         Default().Dark,
	},
	PresetOxfordNavy: {
		RadiusPreset: RadiusSharp,
		FontPreset:   FontClassicAcademic,
		Light:        Palette{Primary: "#1E3A5F", PrimaryHover: "#162C49", Accent: "#B47B2B", Bg: "#F9F9F7", Surface: "#FFFFFF"},
		Dark:         Palette{Primary: "#6FA0D8", PrimaryHover: "#83B0E2", Accent: "#DFAA55", Bg: "#141618", Surface: "#1C1F22"},
	},
	PresetBotanicalSage: {
		RadiusPreset: RadiusSoft,
		FontPreset:   FontEditorialSerif,
		Light:        Palette{Primary: "#3A5A40", PrimaryHover: "#2E4833", Accent: "#C06C3E", Bg: "#F7F8F4", Surface: "#FFFFFF"},
		Dark:         Palette{Primary: "#7EAD84", PrimaryHover: "#90BC96", Accent: "#E29264", Bg: "#141614", Surface: "#1C1F1C"},
	},
	PresetTerracottaLibrary: {
		RadiusPreset: RadiusBalanced,
		FontPreset:   FontModernSans,
		Light:        Palette{Primary: "#8C3B2B", PrimaryHover: "#702E21", Accent: "#B87324", Bg: "#FBF8F5", Surface: "#FFFFFF"},
		Dark:         Palette{Primary: "#DF8673", PrimaryHover: "#E79988", Accent: "#E2A354", Bg: "#181413", Surface: "#211C1A"},
	},
}

// PresetIDs lists the presets in a stable order.
func PresetIDs() []string {
	ids := make([]string, 0, len(presets))
	for id := range presets {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// InstallConfig builds the theme of a new installation: the palette, typography
// and radius of a preset, with the institution's name and logo. It is
// validated as Update validates a theme.
func InstallConfig(presetID, institutionName, logoURL string) (Config, error) {
	cfg, ok := presets[presetID]
	if !ok {
		return Config{}, apperr.Invalid("preset_id", "is not a known theme preset")
	}
	cfg.InstitutionName = institutionName
	cfg.LogoURL = logoURL
	return NormalizeAndValidate(cfg)
}

// SeedActiveTheme saves cfg as the active theme inside tx, which the caller
// commits. The installer clears the cache once the transaction has committed,
// and no event is published: the event bus does not run yet.
func SeedActiveTheme(ctx context.Context, tx pgx.Tx, cfg Config, actorID uuid.UUID) error {
	validated, err := NormalizeAndValidate(cfg)
	if err != nil {
		return err
	}
	payload, metadata, err := encodeConfig(validated)
	if err != nil {
		return fmt.Errorf("theme.SeedActiveTheme: %w", err)
	}
	_, err = sqlcdb.New(tx).UpsertInstitutionSetting(ctx, sqlcdb.UpsertInstitutionSettingParams{
		Key:       SettingKeyActiveTheme,
		Payload:   payload,
		Metadata:  metadata,
		UpdatedBy: &actorID,
	})
	if err != nil {
		return fmt.Errorf("theme.SeedActiveTheme: %w", err)
	}
	return nil
}

// DeleteLogo removes a logo stored by SaveLogo, such as the one of an
// installation that failed after the upload. Other URLs are ignored.
func DeleteLogo(ctx context.Context, files Files, logoURL string) error {
	key, ok := ExtractLocalLogoKey(logoURL)
	if !ok {
		return nil
	}
	if err := files.Delete(ctx, key); err != nil {
		return fmt.Errorf("theme.DeleteLogo: %w", err)
	}
	return nil
}
