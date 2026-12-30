package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
)

// Repository backs Store with sqlc queries on audit_logs.
type Repository struct {
	queries *sqlcdb.Queries
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: sqlcdb.New(pool)}
}

// Create implements Store.
func (r *Repository) Create(ctx context.Context, entry Entry) error {
	details, err := json.Marshal(entry.Details)
	if err != nil {
		return fmt.Errorf("audit.Create: %w", err)
	}
	err = r.queries.CreateAuditLog(ctx, sqlcdb.CreateAuditLogParams{
		ID: entry.ID, ActorID: entry.ActorID, ActorEmail: entry.ActorEmail, ActorName: entry.ActorName,
		Action: entry.Action, ResourceType: entry.ResourceType, ResourceID: entry.ResourceID,
		ContextType: entry.ContextType, ContextID: entry.ContextID,
		IpAddress: entry.IPAddress, UserAgent: entry.UserAgent, RequestID: entry.RequestID,
		Summary: entry.Summary, Details: details, CreatedAt: entry.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("audit.Create: %w", err)
	}
	return nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// List implements Store.
func (r *Repository) List(ctx context.Context, filter Filter, after *cursor, limit int) ([]Entry, error) {
	params := sqlcdb.ListAuditLogsParams{
		Action: filter.Action, ResourceType: filter.ResourceType, ActorID: filter.ActorID,
		CreatedFrom: filter.From, CreatedBefore: filter.Before,
		PageLimit: int32(limit), // #nosec G115 -- bounded by the service
	}
	if filter.Search != "" {
		params.SearchPattern = "%" + likeEscaper.Replace(filter.Search) + "%"
	}
	if after != nil {
		params.HasCursor, params.CursorCreatedAt, params.CursorID = true, after.CreatedAt, after.ID
	}
	rows, err := r.queries.ListAuditLogs(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("audit.List: %w", err)
	}
	entries := make([]Entry, len(rows))
	for i, row := range rows {
		if entries[i], err = toEntry(row); err != nil {
			return nil, fmt.Errorf("audit.List: %w", err)
		}
	}
	return entries, nil
}

func toEntry(row sqlcdb.AuditLog) (Entry, error) {
	details := map[string]any{}
	if err := json.Unmarshal(row.Details, &details); err != nil {
		return Entry{}, fmt.Errorf("details of entry %s: %w", row.ID, err)
	}
	return Entry{
		ID: row.ID, ActorID: row.ActorID, ActorEmail: row.ActorEmail, ActorName: row.ActorName,
		Action: row.Action, ResourceType: row.ResourceType, ResourceID: row.ResourceID,
		ContextType: row.ContextType, ContextID: row.ContextID,
		IPAddress: row.IpAddress, UserAgent: row.UserAgent, RequestID: row.RequestID,
		Summary: row.Summary, Details: details, CreatedAt: row.CreatedAt.UTC(),
	}, nil
}
