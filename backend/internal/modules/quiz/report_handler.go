package quiz

import (
	"bytes"
	"context"

	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// GetQuizAnalysisReport implements generated.StrictServerInterface.
func (h *Handler) GetQuizAnalysisReport(ctx context.Context, request generated.GetQuizAnalysisReportRequestObject) (generated.GetQuizAnalysisReportResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	scope := ""
	if request.Params.AttemptScope != nil {
		scope = string(*request.Params.AttemptScope)
	}
	report, err := h.service.GetAnalysisReport(ctx, actorID, request.Id, scope, request.Params.GroupId)
	if err != nil {
		return nil, err
	}
	return generated.GetQuizAnalysisReport200JSONResponse(analysisReportResponse(report)), nil
}

// ExportQuizReport implements generated.StrictServerInterface.
func (h *Handler) ExportQuizReport(ctx context.Context, request generated.ExportQuizReportRequestObject) (generated.ExportQuizReportResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	format := ""
	if request.Params.Format != nil {
		format = string(*request.Params.Format)
	}
	scope := ""
	if request.Params.AttemptScope != nil {
		scope = string(*request.Params.AttemptScope)
	}
	export, err := h.service.ExportReport(ctx, actorID, request.Id, format, scope, request.Params.GroupId)
	if err != nil {
		return nil, err
	}
	disposition := storage.ContentDisposition(export.Filename)
	nosniff := "nosniff"
	cache := "private, no-store"
	headers := generated.ExportQuizReport200ResponseHeaders{
		ContentDisposition:  &disposition,
		XContentTypeOptions: &nosniff,
		CacheControl:        &cache,
	}
	body := bytes.NewReader(export.Content)
	length := int64(len(export.Content))

	switch export.Format {
	case FormatXLSX:
		return generated.ExportQuizReport200ApplicationvndOpenxmlformatsOfficedocumentSpreadsheetmlSheetResponse{
			Body: body, ContentLength: length, Headers: headers,
		}, nil
	case FormatPDF:
		return generated.ExportQuizReport200ApplicationpdfResponse{
			Body: body, ContentLength: length, Headers: headers,
		}, nil
	default:
		return generated.ExportQuizReport200TextcsvCharsetUtf8Response{
			Body: body, ContentLength: length, Headers: headers,
		}, nil
	}
}

func analysisReportResponse(r AnalysisReport) generated.QuizAnalysisReport {
	histogram := make([]generated.QuizScoreBucket, len(r.Histogram))
	for i, b := range r.Histogram {
		histogram[i] = generated.QuizScoreBucket{
			Index:    b.Index,
			MinPct:   b.MinPct,
			MaxPct:   b.MaxPct,
			MinScore: b.MinScore,
			MaxScore: b.MaxScore,
			Count:    b.Count,
		}
	}

	sections := make([]generated.QuizSectionAnalysis, len(r.Sections))
	for i, sec := range r.Sections {
		sections[i] = generated.QuizSectionAnalysis{
			SectionId:        nullableOf(sec.SectionID),
			Title:            sec.Title,
			Position:         sec.Position,
			QuestionCount:    sec.QuestionCount,
			MaxPoints:        sec.MaxPoints,
			PassingScore:     nullableOf(sec.PassingScore),
			ParticipantCount: sec.ParticipantCount,
			MeanScore:        nullableOf(sec.MeanScore),
			MedianScore:      nullableOf(sec.MedianScore),
			MinScore:         nullableOf(sec.MinScore),
			MaxScore:         nullableOf(sec.MaxScore),
			MeanPct:          nullableOf(sec.MeanPct),
			PassedCount:      nullableOf(sec.PassedCount),
			PassRate:         nullableOf(sec.PassRate),
		}
	}

	categories := make([]generated.QuizCategoryAnalysis, len(r.Categories))
	for i, cat := range r.Categories {
		categories[i] = generated.QuizCategoryAnalysis{
			CategoryId:    nullableOf(cat.CategoryID),
			Name:          cat.Name,
			QuestionCount: cat.QuestionCount,
			ResponseCount: cat.ResponseCount,
			MeanPct:       nullableOf(cat.MeanPct),
		}
	}

	items := make([]generated.QuizItemAnalysis, len(r.Items))
	for i, it := range r.Items {
		opts := make([]generated.QuizOptionDistribution, len(it.Options))
		for oi, o := range it.Options {
			opts[oi] = generated.QuizOptionDistribution{
				OptionId:      o.OptionID,
				Label:         o.Label,
				TextPreview:   o.TextPreview,
				IsCorrect:     o.IsCorrect,
				Weight:        nullableOf(o.Weight),
				SelectedCount: o.SelectedCount,
				SelectedPct:   o.SelectedPct,
				UpperPct:      nullableOf(o.UpperPct),
				LowerPct:      nullableOf(o.LowerPct),
				AvgTotalScore: nullableOf(o.AvgTotalScore),
			}
		}

		saStats := nullable.NewNullNullable[generated.QuizShortAnswerStats]()
		if it.ShortAnswerStats != nil {
			top := make([]generated.QuizShortAnswerTopEntry, len(it.ShortAnswerStats.TopAnswers))
			for ti, ta := range it.ShortAnswerStats.TopAnswers {
				top[ti] = generated.QuizShortAnswerTopEntry{
					Text:      ta.Text,
					Count:     ta.Count,
					IsCorrect: ta.IsCorrect,
				}
			}
			saStats = nullable.NewNullableWithValue(generated.QuizShortAnswerStats{
				CorrectCount:    it.ShortAnswerStats.CorrectCount,
				IncorrectCount:  it.ShortAnswerStats.IncorrectCount,
				UnansweredCount: it.ShortAnswerStats.UnansweredCount,
				TopAnswers:      top,
			})
		}

		essayStats := nullable.NewNullNullable[generated.QuizEssayStats]()
		if it.EssayStats != nil {
			essayStats = nullable.NewNullableWithValue(generated.QuizEssayStats{
				GradedCount:   it.EssayStats.GradedCount,
				UngradedCount: it.EssayStats.UngradedCount,
				MeanScore:     nullableOf(it.EssayStats.MeanScore),
				MinScore:      nullableOf(it.EssayStats.MinScore),
				MaxScore:      nullableOf(it.EssayStats.MaxScore),
			})
		}

		items[i] = generated.QuizItemAnalysis{
			QuestionId:        it.QuestionID,
			Position:          it.Position,
			SectionId:         nullableOf(it.SectionID),
			SectionTitle:      nullableOf(it.SectionTitle),
			CategoryId:        nullableOf(it.CategoryID),
			CategoryName:      it.CategoryName,
			Kind:              generated.QuestionKind(it.Kind),
			PromptPreview:     it.PromptPreview,
			MaxPoints:         it.MaxPoints,
			ShownCount:        it.ShownCount,
			AnsweredCount:     it.AnsweredCount,
			UnansweredCount:   it.UnansweredCount,
			GradedCount:       it.GradedCount,
			CorrectCount:      it.CorrectCount,
			FacilityIndex:     nullableOf(it.FacilityIndex),
			DiscriminationR:   nullableOf(it.DiscriminationR),
			DiscriminationD27: nullableOf(it.DiscriminationD27),
			Options:           opts,
			ShortAnswerStats:  saStats,
			EssayStats:        essayStats,
		}
	}

	return generated.QuizAnalysisReport{
		QuizId:            r.QuizID,
		CourseId:          r.CourseID,
		QuizTitle:         r.QuizTitle,
		CourseTitle:       r.CourseTitle,
		InstitutionName:   r.InstitutionName,
		GradingMethod:     generated.QuizGradingMethod(r.GradingMethod),
		AttemptScope:      generated.QuizReportAttemptScope(r.AttemptScope),
		EffectiveRuleNote: r.EffectiveRuleNote,
		GeneratedAt:       r.GeneratedAt,
		Summary: generated.QuizAnalysisSummary{
			UniqueParticipants:     r.Summary.UniqueParticipants,
			AnalyzedAttempts:       r.Summary.AnalyzedAttempts,
			GradedAttempts:         r.Summary.GradedAttempts,
			PendingGradingAttempts: r.Summary.PendingGradingAttempts,
			MaxScore:               r.Summary.MaxScore,
			PassingScore:           nullableOf(r.Summary.PassingScore),
			Mean:                   nullableOf(r.Summary.Mean),
			Median:                 nullableOf(r.Summary.Median),
			StdDev:                 nullableOf(r.Summary.StdDev),
			MinScore:               nullableOf(r.Summary.MinScore),
			MaxAchievedScore:       nullableOf(r.Summary.MaxAchievedScore),
			P25:                    nullableOf(r.Summary.P25),
			P75:                    nullableOf(r.Summary.P75),
			AvgDurationSeconds:     nullableOf(r.Summary.AvgDurationSeconds),
			PassedCount:            nullableOf(r.Summary.PassedCount),
			PassRate:               nullableOf(r.Summary.PassRate),
			AllSectionsPassedCount: nullableOf(r.Summary.AllSectionsPassedCount),
			AllSectionsPassRate:    nullableOf(r.Summary.AllSectionsPassRate),
		},
		Histogram:  histogram,
		Sections:   sections,
		Categories: categories,
		Items:      items,
	}
}
