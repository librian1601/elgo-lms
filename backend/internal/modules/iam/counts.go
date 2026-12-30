package iam

import (
	"context"
	"fmt"
)

// PeopleCounts are the numbers of people who learn and teach.
type PeopleCounts struct {
	Students    int64
	Instructors int64
}

// CountPeopleByRole counts the accounts in use with the role of a student or a
// teacher anywhere, each once per role.
func (r *Repository) CountPeopleByRole(ctx context.Context) (PeopleCounts, error) {
	row, err := r.q.CountPeopleByRole(ctx)
	if err != nil {
		return PeopleCounts{}, fmt.Errorf("iam.CountPeopleByRole: %w", err)
	}
	return PeopleCounts{Students: row.Students, Instructors: row.Instructors}, nil
}
