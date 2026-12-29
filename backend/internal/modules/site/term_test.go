package site

import (
	"strings"
	"testing"
)

func TestNormalizeAcademicTerm(t *testing.T) {
	t.Parallel()

	strPtr := func(s string) *string { return &s }

	t.Run("valid full term", func(t *testing.T) {
		t.Parallel()
		got, err := NormalizeAcademicTerm(AcademicTerm{
			Name:      "  Academic Year 2026/2027 — Term 1  ",
			StartDate: strPtr("2026-09-01"),
			EndDate:   strPtr("2027-01-31"),
			IsActive:  true,
			IsVisible: true,
		})
		if err != nil {
			t.Fatalf("NormalizeAcademicTerm: %v", err)
		}
		if got.Name != "Academic Year 2026/2027 — Term 1" {
			t.Errorf("Name = %q", got.Name)
		}
		if got.StartDate == nil || *got.StartDate != "2026-09-01" {
			t.Errorf("StartDate = %v", got.StartDate)
		}
		if got.EndDate == nil || *got.EndDate != "2027-01-31" {
			t.Errorf("EndDate = %v", got.EndDate)
		}
	})

	t.Run("empty dates become nil", func(t *testing.T) {
		t.Parallel()
		got, err := NormalizeAcademicTerm(AcademicTerm{
			Name:      "Term 2",
			StartDate: strPtr("   "),
			EndDate:   strPtr(""),
			IsActive:  false,
			IsVisible: true,
		})
		if err != nil {
			t.Fatalf("NormalizeAcademicTerm: %v", err)
		}
		if got.StartDate != nil || got.EndDate != nil {
			t.Errorf("expected nil dates, got %v / %v", got.StartDate, got.EndDate)
		}
	})

	t.Run("end before start rejected", func(t *testing.T) {
		t.Parallel()
		_, err := NormalizeAcademicTerm(AcademicTerm{
			Name:      "Invalid Term",
			StartDate: strPtr("2026-10-01"),
			EndDate:   strPtr("2026-09-01"),
		})
		if err == nil {
			t.Fatal("expected error for end_date < start_date")
		}
	})

	t.Run("name too long rejected", func(t *testing.T) {
		t.Parallel()
		_, err := NormalizeAcademicTerm(AcademicTerm{
			Name: strings.Repeat("A", MaxAcademicTermNameLen+1),
		})
		if err == nil {
			t.Fatal("expected error for overly long term name")
		}
	})

	t.Run("etag changes when academic term changes", func(t *testing.T) {
		t.Parallel()
		a := Default()
		b := Default()
		b.AcademicTerm.Name = "2026/2027 Term 1"
		if a.ETag() == b.ETag() {
			t.Errorf("expected distinct ETags when academic_term changes, got %q", a.ETag())
		}
	})
}
