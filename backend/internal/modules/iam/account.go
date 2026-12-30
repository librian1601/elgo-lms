package iam

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// maxInterestSuggestions bounds an autocomplete answer.
const maxInterestSuggestions = 10

// AccountChanges is what users may change of their own account; nil fields
// are left unchanged. Their username, email, sign-in method, suspension, ID
// number and roles are for administrators only, so they are not here.
type AccountChanges struct {
	FirstName         *string
	LastName          *string
	EmailVisibility   *string
	AvatarDescription *string
	// Profile.IDNumber is ignored.
	Profile ProfileChanges
	// Interests, if not nil, replace the user's interests.
	Interests *[]string
}

// Account returns the caller's own account, roles and profile.
func (s *Service) Account(ctx context.Context, userID uuid.UUID) (Profile, error) {
	profile, err := s.fullProfile(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.Account: %w", err)
	}
	return profile, nil
}

// UpdateAccount changes the caller's own account.
func (s *Service) UpdateAccount(ctx context.Context, userID uuid.UUID, changes AccountChanges) (Profile, error) {
	changes.Profile.IDNumber = nil
	_, updated, err := s.updateUser(ctx, userID, UserChanges{
		FirstName: changes.FirstName, LastName: changes.LastName,
		EmailVisibility: changes.EmailVisibility, AvatarDescription: changes.AvatarDescription,
		Profile: changes.Profile, Interests: changes.Interests,
	})
	if err != nil {
		return Profile{}, fmt.Errorf("iam.UpdateAccount: %w", err)
	}
	profile, err := s.withDetails(ctx, updated)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.UpdateAccount: %w", err)
	}
	return profile, nil
}

// ChangePassword replaces the caller's password after checking the current
// one. Every session of the user ends, and a new one starts for this device;
// a required password change is then done.
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, current, next string, client ClientInfo) (Session, error) {
	f := fieldErrors{}
	if current == "" || utf8.RuneCountInString(current) > maxPasswordLen {
		f.add("current_password", "is incorrect")
	}
	f.password("new_password", next)
	if err := f.err(); err != nil {
		return Session{}, err
	}

	user, err := s.store.GetUser(ctx, userID)
	if err != nil {
		return Session{}, fmt.Errorf("iam.ChangePassword: %w", err)
	}
	matches, err := VerifyPassword(ctx, current, user.PasswordHash)
	if err != nil {
		return Session{}, fmt.Errorf("iam.ChangePassword: %w", err)
	}
	if !matches {
		return Session{}, apperr.Invalid("current_password", "is incorrect")
	}
	if next == current {
		return Session{}, apperr.Invalid("new_password", "must differ from the current password")
	}
	hash, err := s.hash(ctx, next)
	if err != nil {
		return Session{}, fmt.Errorf("iam.ChangePassword: %w", err)
	}
	familyID, err := uuid.NewV7()
	if err != nil {
		return Session{}, fmt.Errorf("iam.ChangePassword: %w", err)
	}

	var session Session
	err = s.store.InTx(ctx, func(q Querier) error {
		locked, lockErr := q.LockUser(ctx, userID)
		if lockErr != nil {
			return lockErr
		}
		// Changed by someone else while the password was checked.
		if locked.PasswordHash != user.PasswordHash {
			return apperr.Invalid("current_password", "is incorrect")
		}
		if refusal := signInRefusal(locked); refusal != nil {
			return refusal
		}
		locked.PasswordHash, locked.ForcePasswordChange = hash, false
		saved, saveErr := q.UpdateUser(ctx, locked)
		if saveErr != nil {
			return saveErr
		}
		if saveErr = q.RevokeUserTokens(ctx, userID); saveErr != nil {
			return saveErr
		}
		issued, _, issueErr := s.issueSession(ctx, q, saved, familyID, client)
		session = issued
		return issueErr
	})
	if err != nil {
		return Session{}, fmt.Errorf("iam.ChangePassword: %w", err)
	}
	return session, nil
}

// SearchInterests suggests the interests other users listed that start with
// query, in any case.
func (s *Service) SearchInterests(ctx context.Context, query string) ([]string, error) {
	query = strings.ToLower(strings.Join(strings.Fields(query), " "))
	if query == "" {
		return []string{}, nil
	}
	if !utf8.ValidString(query) || strings.ContainsRune(query, 0) || utf8.RuneCountInString(query) > maxInterestLen {
		return nil, apperr.Invalid("q", fmt.Sprintf("must be at most %d characters", maxInterestLen))
	}
	names, err := s.store.SearchInterests(ctx, likeEscaper.Replace(query)+"%", maxInterestSuggestions)
	if err != nil {
		return nil, fmt.Errorf("iam.SearchInterests: %w", err)
	}
	return names, nil
}
