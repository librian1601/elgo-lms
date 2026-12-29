package forum

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// ThreadNotificationInfo carries the forum thread details needed by
// modules/notification without cross-module SQL joins.
type ThreadNotificationInfo struct {
	ForumID     uuid.UUID
	ThreadID    uuid.UUID
	ThreadTitle string
	ForumType   string
	GroupID     *uuid.UUID
}

// GetThreadNotificationInfo resolves a live forum thread and its forum type.
func (r *Repository) GetThreadNotificationInfo(ctx context.Context, forumID, threadID uuid.UUID) (ThreadNotificationInfo, error) {
	settings, err := r.GetSettings(ctx, forumID)
	if err != nil {
		return ThreadNotificationInfo{}, fmt.Errorf("forum.GetThreadNotificationInfo: %w", err)
	}
	thread, err := r.GetThread(ctx, threadID)
	if err != nil {
		return ThreadNotificationInfo{}, fmt.Errorf("forum.GetThreadNotificationInfo: %w", err)
	}
	return ThreadNotificationInfo{
		ForumID:     forumID,
		ThreadID:    thread.ID,
		ThreadTitle: thread.Title,
		ForumType:   settings.Type,
		GroupID:     thread.GroupID,
	}, nil
}
