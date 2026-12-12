package api

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
)

// UserSummaries is the part of iam the directory needs: *iam.Service, which
// leaves out the emails the caller may not see.
type UserSummaries interface {
	ListUserSummaries(ctx context.Context, ids []uuid.UUID) ([]iam.UserSummary, error)
	SearchActiveUserSummaries(ctx context.Context, query string, excludeIDs []uuid.UUID, limit, offset int) ([]iam.UserSummary, int64, error)
}

// Directory adapts iam accounts to the course.Directory the course module asks
// for, so that neither module depends on the other's types.
type Directory struct {
	users UserSummaries
}

var _ course.Directory = Directory{}

// NewDirectory creates a Directory.
func NewDirectory(users UserSummaries) Directory {
	return Directory{users: users}
}

// Participants implements course.Directory.
func (d Directory) Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]course.Participant, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.Participants: %w", err)
	}
	participants := make(map[uuid.UUID]course.Participant, len(users))
	for _, user := range users {
		participants[user.ID] = course.Participant{
			ID: user.ID, Username: user.Username, FullName: user.FullName,
			Email: user.Email, AvatarURL: user.AvatarURL, IsActive: user.IsActive,
		}
	}
	return participants, nil
}

// SearchCandidates implements course.Directory.
func (d Directory) SearchCandidates(ctx context.Context, query string, excludeIDs []uuid.UUID, limit, offset int) ([]course.Participant, int64, error) {
	users, total, err := d.users.SearchActiveUserSummaries(ctx, query, excludeIDs, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("api.SearchCandidates: %w", err)
	}
	participants := make([]course.Participant, len(users))
	for i, user := range users {
		participants[i] = course.Participant{
			ID: user.ID, Username: user.Username, FullName: user.FullName,
			Email: user.Email, AvatarURL: user.AvatarURL, IsActive: user.IsActive,
		}
	}
	return participants, total, nil
}
