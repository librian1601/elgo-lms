package theme

import (
	"errors"
	"slices"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestInstallConfig(t *testing.T) {
	t.Parallel()

	ids := PresetIDs()
	want := []string{PresetBotanicalSage, PresetOxfordNavy, PresetPaperInk, PresetTerracottaLibrary}
	if !slices.Equal(ids, want) {
		t.Fatalf("PresetIDs = %v, want %v", ids, want)
	}
	for _, id := range ids {
		cfg, err := InstallConfig(id, "  Universitas Contoh  ", LogoURLPrefix+"01890a5d-ac96-774b-bcce-b302099a8057.png")
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		if cfg.InstitutionName != "Universitas Contoh" || cfg.IsDefault {
			t.Errorf("%s: name = %q, default = %v", id, cfg.InstitutionName, cfg.IsDefault)
		}
	}

	paper, err := InstallConfig(PresetPaperInk, "Kampus", "")
	if err != nil || paper.Light != Default().Light || paper.FontPreset != Default().FontPreset {
		t.Errorf("paper-ink = %+v, %v; want the built-in palette", paper, err)
	}

	for name, args := range map[string][2]string{
		"unknown preset": {"neon", "Kampus"},
		"missing name":   {PresetOxfordNavy, "   "},
	} {
		if _, err := InstallConfig(args[0], args[1], ""); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
}
