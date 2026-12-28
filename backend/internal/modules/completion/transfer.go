package completion

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// CourseTransfer holds completion rules and prerequisite edges of a course
// without any learner completion progress.
type CourseTransfer struct {
	Rules []Rule
	Edges []PrerequisiteEdge
}

// ExportCourseTransferInTx reads all completion rules and prerequisite edges
// for activityIDs inside tx.
func (r *Repository) ExportCourseTransferInTx(ctx context.Context, tx pgx.Tx, activityIDs []uuid.UUID) (CourseTransfer, error) {
	if len(activityIDs) == 0 {
		return CourseTransfer{}, nil
	}
	txRepo := &Repository{pool: r.pool, q: r.q.WithTx(tx)}
	rules, err := txRepo.ListRules(ctx, activityIDs)
	if err != nil {
		return CourseTransfer{}, fmt.Errorf("completion.ExportCourseTransferInTx: %w", err)
	}
	edges, err := txRepo.ListPrerequisitesByActivities(ctx, activityIDs)
	if err != nil {
		return CourseTransfer{}, fmt.Errorf("completion.ExportCourseTransferInTx: %w", err)
	}
	return CourseTransfer{Rules: rules, Edges: edges}, nil
}

// ImportCourseTransferInTx validates and writes remapped completion rules and
// acyclic prerequisite edges for a cloned or restored course inside tx.
func (r *Repository) ImportCourseTransferInTx(
	ctx context.Context,
	tx pgx.Tx,
	data CourseTransfer,
	activityKinds map[uuid.UUID]string,
) error {
	txRepo := &Repository{pool: r.pool, q: r.q.WithTx(tx)}
	for _, rule := range data.Rules {
		if _, ok := activityKinds[rule.ActivityID]; !ok {
			return apperr.Invalid("completion_rules", "references unknown activity")
		}
		normalized, err := normalizeRuleInput(rule.ActivityID, RuleInput{
			Mode:            rule.Mode,
			RequireView:     rule.RequireView,
			RequireSubmit:   rule.RequireSubmit,
			RequireGrade:    rule.RequireGrade,
			MinGradePercent: rule.MinGradePercent,
		})
		if err != nil {
			return err
		}
		if _, err = txRepo.UpsertRule(ctx, normalized); err != nil {
			return fmt.Errorf("completion.ImportCourseTransferInTx: %w", err)
		}
	}

	if len(data.Edges) == 0 {
		return nil
	}
	adj := make(map[uuid.UUID][]uuid.UUID, len(activityKinds))
	type edgeKey struct{ act, prereq uuid.UUID }
	seen := make(map[edgeKey]bool, len(data.Edges))
	for _, edge := range data.Edges {
		if _, ok := activityKinds[edge.ActivityID]; !ok {
			return apperr.Invalid("prerequisites", "references unknown activity")
		}
		prereqKind, ok := activityKinds[edge.PrerequisiteActivityID]
		if !ok {
			return apperr.Invalid("prerequisites", "references unknown prerequisite activity")
		}
		if edge.ActivityID == edge.PrerequisiteActivityID {
			return apperr.Conflict(CodePrerequisiteCycle, "an activity cannot depend on itself")
		}
		if prereqKind == kindTextMedia {
			return apperr.Invalid("prerequisites", "text_media activities cannot be prerequisites")
		}
		key := edgeKey{act: edge.ActivityID, prereq: edge.PrerequisiteActivityID}
		if seen[key] {
			continue
		}
		seen[key] = true
		adj[edge.ActivityID] = append(adj[edge.ActivityID], edge.PrerequisiteActivityID)
	}
	for actID, prereqs := range adj {
		if createsCycle(actID, prereqs, adj) {
			return apperr.Conflict(CodePrerequisiteCycle, "prerequisite configuration introduces a circular dependency")
		}
	}
	q := sqlcdb.New(tx)
	for actID, prereqs := range adj {
		for _, pid := range prereqs {
			if err := q.InsertActivityPrerequisite(ctx, sqlcdb.InsertActivityPrerequisiteParams{
				ActivityID:             actID,
				PrerequisiteActivityID: pid,
			}); err != nil {
				return fmt.Errorf("completion.ImportCourseTransferInTx: %w", err)
			}
		}
	}
	return nil
}
