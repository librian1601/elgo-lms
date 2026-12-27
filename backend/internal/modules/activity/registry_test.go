package activity

import (
	"bytes"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestDefaultRegistry(t *testing.T) {
	t.Parallel()

	reg := DefaultRegistry()
	got := reg.Available()

	wantTypes := []string{
		ModuleTypeAssignment,
		ModuleTypeQuiz,
		ModuleTypeFile,
		ModuleTypePage,
		ModuleTypeURL,
		ModuleTypeTextMedia,
		ModuleTypeFolder,
		ModuleTypeBook,
		ModuleTypeForum,
		ModuleTypeChoice,
		ModuleTypeAttendance,
		ModuleTypeFeedback,
		ModuleTypeGlossary,
		ModuleTypeStickyNotes,
		ModuleTypeWiki,
		ModuleTypeLesson,
		ModuleTypeWorkshop,
		ModuleTypeDatabase,
		ModuleTypeImscp,
		ModuleTypeScorm,
		ModuleTypeH5p,
	}
	gotTypes := make([]string, len(got))
	for i, m := range got {
		gotTypes[i] = m.Type
		if !m.Available {
			t.Errorf("module %q in Available() has Available=false", m.Type)
		}
		if i > 0 && got[i-1].DefaultOrder > m.DefaultOrder {
			t.Errorf("modules not ordered by DefaultOrder: %d > %d", got[i-1].DefaultOrder, m.DefaultOrder)
		}
	}
	if !slices.Equal(gotTypes, wantTypes) {
		t.Fatalf("DefaultRegistry.Available() types = %v, want %v", gotTypes, wantTypes)
	}

	wantCategories := map[string]ModuleCategory{
		ModuleTypeAssignment:  ModuleCategoryActivity,
		ModuleTypeQuiz:        ModuleCategoryActivity,
		ModuleTypeFile:        ModuleCategoryResource,
		ModuleTypePage:        ModuleCategoryResource,
		ModuleTypeURL:         ModuleCategoryResource,
		ModuleTypeTextMedia:   ModuleCategoryResource,
		ModuleTypeFolder:      ModuleCategoryResource,
		ModuleTypeBook:        ModuleCategoryResource,
		ModuleTypeForum:       ModuleCategoryActivity,
		ModuleTypeChoice:      ModuleCategoryActivity,
		ModuleTypeAttendance:  ModuleCategoryActivity,
		ModuleTypeFeedback:    ModuleCategoryActivity,
		ModuleTypeGlossary:    ModuleCategoryActivity,
		ModuleTypeStickyNotes: ModuleCategoryActivity,
		ModuleTypeWiki:        ModuleCategoryActivity,
		ModuleTypeLesson:      ModuleCategoryActivity,
		ModuleTypeWorkshop:    ModuleCategoryActivity,
		ModuleTypeDatabase:    ModuleCategoryActivity,
		ModuleTypeImscp:       ModuleCategoryResource,
		ModuleTypeScorm:       ModuleCategoryActivity,
		ModuleTypeH5p:         ModuleCategoryActivity,
	}
	for _, m := range got {
		if want := wantCategories[m.Type]; m.Category != want {
			t.Errorf("module %q category = %q, want %q", m.Type, m.Category, want)
		}
		if m.NameKey == "" || m.DescriptionKey == "" || m.TipsKey == "" || m.RequiredCapability == "" {
			t.Errorf("module %q missing required metadata: %+v", m.Type, m)
		}
	}

	// Mutating the returned slice must not affect the registry.
	got[0].Type = "tampered"
	if reg.Available()[0].Type != ModuleTypeAssignment {
		t.Fatalf("Available() exposed internal slice to caller mutation")
	}

	for _, kind := range []string{KindAssignment, KindQuiz, KindResource, KindPage, KindTextMedia, KindFolder, KindBook, KindForum, KindChoice, KindAttendance, KindFeedback, KindGlossary, KindStickyNotes, KindWiki, KindLesson, KindWorkshop, KindDatabase, KindImscp, KindScorm, KindH5p} {
		if !reg.IsKindAvailable(kind) {
			t.Errorf("IsKindAvailable(%q) = false, want true", kind)
		}
	}
	for _, unknown := range []string{"lti", "nonexistent", ""} {
		if reg.IsAvailable(unknown) {
			t.Errorf("IsAvailable(%q) = true, want false", unknown)
		}
		if reg.IsKindAvailable(unknown) {
			t.Errorf("IsKindAvailable(%q) = true, want false", unknown)
		}
	}
}

func TestNewRegistryValidationAndOrdering(t *testing.T) {
	t.Parallel()

	valid := ModuleDefinition{
		Type:               "sample",
		Kind:               "sample",
		Category:           ModuleCategoryActivity,
		DefaultOrder:       10,
		NameKey:            "k.name",
		DescriptionKey:     "k.desc",
		TipsKey:            "k.tips",
		RequiredCapability: CapActivityManage,
		Available:          true,
	}

	invalidCases := map[string][]ModuleDefinition{
		"empty type":         {func() ModuleDefinition { d := valid; d.Type = ""; return d }()},
		"spaced type":        {func() ModuleDefinition { d := valid; d.Type = "a b"; return d }()},
		"empty kind":         {func() ModuleDefinition { d := valid; d.Kind = ""; return d }()},
		"bad category":       {func() ModuleDefinition { d := valid; d.Category = "other"; return d }()},
		"negative order":     {func() ModuleDefinition { d := valid; d.DefaultOrder = -1; return d }()},
		"missing copy keys":  {func() ModuleDefinition { d := valid; d.TipsKey = ""; return d }()},
		"missing capability": {func() ModuleDefinition { d := valid; d.RequiredCapability = ""; return d }()},
		"duplicate type":     {valid, valid},
	}
	for name, defs := range invalidCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := NewRegistry(defs...); err == nil {
				t.Errorf("NewRegistry(%s) succeeded, want error", name)
			}
		})
	}

	// Deterministic tie-breaking by Type when DefaultOrder matches.
	b := valid
	b.Type = "beta"
	a := valid
	a.Type = "alpha"
	c := valid
	c.Type = "gamma"
	c.DefaultOrder = 5
	reg, err := NewRegistry(b, a, c)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	avail := reg.Available()
	got := []string{avail[0].Type, avail[1].Type, avail[2].Type}
	want := []string{"gamma", "alpha", "beta"}
	if !slices.Equal(got, want) {
		t.Errorf("ordered types = %v, want %v", got, want)
	}
}

func TestServiceActivityModulesAndStars(t *testing.T) {
	t.Parallel()

	// Every module of the product is available. This one exists only here, so that
	// a module that is registered but switched off stays tested.
	const hidden = "synthetic_unavailable"
	f := newFixture(t)
	defs := append(slices.Clone(defaultModules), ModuleDefinition{
		Type:               hidden,
		Kind:               hidden,
		Category:           ModuleCategoryActivity,
		DefaultOrder:       900,
		NameKey:            "activity.module.synthetic.name",
		DescriptionKey:     "activity.module.synthetic.description",
		TipsKey:            "activity.module.synthetic.tips",
		RequiredCapability: CapActivityManage,
		Available:          false, // registered-but-unavailable fixture
	})
	reg, err := NewRegistry(defs...)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	svc := NewServiceWithRegistry(f.store, f.checker, f.resolver, f.courses, f.files, f.published, reg, slog.New(slog.DiscardHandler))

	userA := uuid.New()
	userB := uuid.New()

	// Even if a stale star exists in storage for an unavailable module, it must never surface.
	if err = f.store.StarActivityModule(t.Context(), userA, hidden); err != nil {
		t.Fatalf("seed stale star: %v", err)
	}

	// Starring or unstarring unavailable / unregistered modules is rejected with ErrNotFound.
	for _, bad := range []string{hidden, "nonexistent", ""} {
		if err = svc.StarActivityModule(t.Context(), userA, bad); !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("StarActivityModule(%q) = %v, want ErrNotFound", bad, err)
		}
		if err = svc.UnstarActivityModule(t.Context(), userA, bad); !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("UnstarActivityModule(%q) = %v, want ErrNotFound", bad, err)
		}
	}

	// Idempotent star for userA.
	if err = svc.StarActivityModule(t.Context(), userA, ModuleTypeQuiz); err != nil {
		t.Fatalf("first star quiz: %v", err)
	}
	if err = svc.StarActivityModule(t.Context(), userA, ModuleTypeQuiz); err != nil {
		t.Fatalf("repeat star quiz: %v", err)
	}
	if err = svc.StarActivityModule(t.Context(), userA, ModuleTypeURL); err != nil {
		t.Fatalf("star url: %v", err)
	}

	listA, err := svc.ListActivityModules(t.Context(), userA)
	if err != nil {
		t.Fatalf("ListActivityModules(userA): %v", err)
	}
	if len(listA) != 21 {
		t.Fatalf("len(listA) = %d, want 21 (the unavailable module must be excluded)", len(listA))
	}
	if reg.IsAvailable(hidden) || reg.IsKindAvailable(hidden) {
		t.Errorf("the unavailable module can be used to create activities")
	}
	for _, m := range listA {
		wantStar := m.Type == ModuleTypeQuiz || m.Type == ModuleTypeURL
		if m.Starred != wantStar {
			t.Errorf("userA module %q starred = %v, want %v", m.Type, m.Starred, wantStar)
		}
	}

	// User B is completely isolated from User A's stars.
	listB, err := svc.ListActivityModules(t.Context(), userB)
	if err != nil {
		t.Fatalf("ListActivityModules(userB): %v", err)
	}
	for _, m := range listB {
		if m.Starred {
			t.Errorf("userB module %q starred = true, want false", m.Type)
		}
	}

	// Idempotent unstar (starred module twice + unstarred module).
	if err = svc.UnstarActivityModule(t.Context(), userA, ModuleTypeQuiz); err != nil {
		t.Fatalf("first unstar quiz: %v", err)
	}
	if err = svc.UnstarActivityModule(t.Context(), userA, ModuleTypeQuiz); err != nil {
		t.Fatalf("repeat unstar quiz: %v", err)
	}
	if err = svc.UnstarActivityModule(t.Context(), userA, ModuleTypePage); err != nil {
		t.Fatalf("unstar never-starred page: %v", err)
	}

	listA, err = svc.ListActivityModules(t.Context(), userA)
	if err != nil {
		t.Fatalf("ListActivityModules(userA) after unstar: %v", err)
	}
	for _, m := range listA {
		wantStar := m.Type == ModuleTypeURL
		if m.Starred != wantStar {
			t.Errorf("userA after unstar module %q starred = %v, want %v", m.Type, m.Starred, wantStar)
		}
	}
}

func TestServiceRejectsUnavailableModulesOnCreate(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	disabled := make([]ModuleDefinition, len(defaultModules))
	copy(disabled, defaultModules)
	for i := range disabled {
		disabled[i].Available = false
	}
	reg, err := NewRegistry(disabled...)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	svc := NewServiceWithRegistry(f.store, f.checker, f.resolver, f.courses, f.files, f.published, reg, slog.New(slog.DiscardHandler))

	link := "https://example.com/resource"
	if _, err = svc.CreateActivity(t.Context(), f.teacher, f.course, f.visible, NewActivity{
		Kind: KindPage, Title: "Unavailable Page",
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("CreateActivity(page unavailable) = %v, want ErrValidation", err)
	}
	if _, err = svc.CreateActivity(t.Context(), f.teacher, f.course, f.visible, NewActivity{
		Kind: KindResource, Title: "Unavailable URL", ExternalURL: &link,
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("CreateActivity(url unavailable) = %v, want ErrValidation", err)
	}
	if _, err = svc.CreateFileActivity(t.Context(), f.teacher, f.course, f.visible, NewFile{
		Title: "Unavailable File", FileName: "doc.txt", ContentType: "text/plain", Size: 4, Content: bytes.NewReader([]byte("test")),
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("CreateFileActivity(file unavailable) = %v, want ErrValidation", err)
	}
}
