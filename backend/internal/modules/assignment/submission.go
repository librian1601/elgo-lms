package assignment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// cleanupTimeout bounds the removal of files that no submission refers to.
const cleanupTimeout = 10 * time.Second

// submitter loads an assignment for a user who hands in work: they may read it,
// hold assignment:submit and are actively enrolled. The capability alone is not
// enough, because the student role can be held system wide.
func (s *Service) submitter(ctx context.Context, userID, assignmentID uuid.UUID) (Assignment, error) {
	found, err := s.readable(ctx, userID, assignmentID)
	if err != nil {
		return Assignment{}, err
	}
	if err = s.require(ctx, userID, CapSubmit, assignmentID); err != nil {
		return Assignment{}, err
	}
	enrolled, err := s.enrolments.ActivelyEnrolled(ctx, found.Activity.CourseID, userID)
	if err != nil {
		return Assignment{}, err
	}
	if !enrolled {
		return Assignment{}, fmt.Errorf("assignment: not enrolled: %w", apperr.ErrForbidden)
	}
	return found, nil
}

// CheckSubmission reports whether the user could submit now. Handlers call it
// before accepting a large body; Submit checks everything again.
func (s *Service) CheckSubmission(ctx context.Context, userID, assignmentID uuid.UUID) error {
	if _, err := s.admit(ctx, userID, assignmentID); err != nil {
		return fmt.Errorf("assignment.CheckSubmission: %w", err)
	}
	return nil
}

// admit applies the rules that do not depend on the work itself.
func (s *Service) admit(ctx context.Context, userID, assignmentID uuid.UUID) (Assignment, error) {
	found, err := s.submitter(ctx, userID, assignmentID)
	if err != nil {
		return Assignment{}, err
	}
	mine, err := previous(s.store.GetSubmissionByUser(ctx, assignmentID, userID))
	if err != nil {
		return Assignment{}, err
	}
	if err = mayReplace(mine); err != nil {
		return Assignment{}, err
	}
	if _, err = lateness(found.Settings, s.now()); err != nil {
		return Assignment{}, err
	}
	return found, nil
}

// Submit hands in work, or replaces it while it is not graded and the deadlines
// allow it. A new file is written first and removed again if the submission
// cannot be saved; the file it replaces is removed after the commit.
func (s *Service) Submit(ctx context.Context, userID, assignmentID uuid.UUID, work Work) (SubmissionDetail, error) {
	found, err := s.admit(ctx, userID, assignmentID)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("assignment.Submit: %w", err)
	}
	if err = checkWork(found.Settings, work); err != nil {
		return SubmissionDetail{}, err
	}
	if work.File != nil {
		courseLimit, limitErr := s.courseMaxUploadBytes(ctx, found.Activity.CourseID)
		if limitErr != nil {
			return SubmissionDetail{}, fmt.Errorf("assignment.Submit: %w", limitErr)
		}
		if work.File.Size > courseLimit {
			return SubmissionDetail{}, apperr.Invalid("file", "is larger than this course allows")
		}
	}

	submission := Submission{AssignmentID: assignmentID, UserID: userID}
	if strings.TrimSpace(work.Text) != "" {
		submission.TextContent = work.Text
	}
	if submission.ID, err = uuid.NewV7(); err != nil {
		return SubmissionDetail{}, fmt.Errorf("assignment.Submit: %w", err)
	}
	if work.File != nil {
		if err = s.putFile(ctx, found.Activity, &submission, *work.File); err != nil {
			return SubmissionDetail{}, fmt.Errorf("assignment.Submit: %w", err)
		}
	}

	var saved Submission
	var replacedKey *string
	committing := false
	err = s.store.InTx(ctx, func(q Querier) error {
		var txErr error
		saved, replacedKey, txErr = s.save(ctx, q, submission, work)
		committing = txErr == nil
		return txErr
	})
	if err != nil {
		s.discardUpload(ctx, submission, committing)
		return SubmissionDetail{}, fmt.Errorf("assignment.Submit: %w", err)
	}
	if replacedKey != nil {
		s.deleteFile(ctx, *replacedKey, "replaced submission file left behind")
	}

	s.publish(ctx, AssignmentSubmitted{
		CourseID: found.Activity.CourseID, ActivityID: assignmentID, SubmissionID: saved.ID,
		UserID: userID, IsLate: saved.IsLate, SubmittedAt: saved.SubmittedAt,
	})
	detail, err := s.detail(saved)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("assignment.Submit: %w", err)
	}
	return detail, nil
}

// putFile writes the file of a submission and records where it went.
func (s *Service) putFile(ctx context.Context, activity Activity, submission *Submission, upload Upload) error {
	filename := storage.SanitizeFilename(upload.FileName)
	if filename == "" {
		return apperr.Invalid("file", "needs a file name")
	}
	// The key is built from identifiers only; the file name stays in the database.
	key := fmt.Sprintf("courses/%s/assignments/%s/users/%s/%s",
		activity.CourseID, activity.ID, submission.UserID, uuid.NewString())
	contentType := storage.ContentType(upload.ContentType, filename)
	if _, err := s.files.Put(ctx, key, upload.Content, upload.Size, contentType); err != nil {
		return err
	}
	size := upload.Size
	submission.StorageKey, submission.FileName = &key, &filename
	submission.MimeType, submission.FileSize = &contentType, &size
	return nil
}

// save writes the submission inside a transaction, with the settings and any
// earlier submission locked, so that neither a grade nor a changed deadline can
// slip in between check and write. It returns the key of a replaced file.
func (s *Service) save(ctx context.Context, q Querier, submission Submission, work Work) (Submission, *string, error) {
	if err := q.LockSubmissionSlot(ctx, submission.AssignmentID, submission.UserID); err != nil {
		return Submission{}, nil, err
	}
	settings, err := q.LockAssignmentForShare(ctx, submission.AssignmentID)
	if err != nil {
		return Submission{}, nil, err
	}
	existing, err := previous(q.LockSubmissionByUser(ctx, submission.AssignmentID, submission.UserID))
	if err != nil {
		return Submission{}, nil, err
	}
	if err = mayReplace(existing); err != nil {
		return Submission{}, nil, err
	}
	if err = checkWork(settings, work); err != nil {
		return Submission{}, nil, err
	}
	// The time of submission is when the server has received all of it.
	submission.SubmittedAt = s.now().UTC().Truncate(time.Microsecond)
	if submission.IsLate, err = lateness(settings, submission.SubmittedAt); err != nil {
		return Submission{}, nil, err
	}

	if existing == nil {
		saved, createErr := q.CreateSubmission(ctx, submission)
		return saved, nil, createErr
	}
	submission.ID = existing.ID
	saved, err := q.ReplaceSubmission(ctx, submission)
	return saved, existing.StorageKey, err
}

// discardUpload removes the file of a submission that was not saved. If the
// commit itself failed it may still have reached the database, so the file is
// kept unless the stored submission is known not to refer to it.
func (s *Service) discardUpload(ctx context.Context, submission Submission, committing bool) {
	if submission.StorageKey == nil {
		return
	}
	key := *submission.StorageKey
	if committing {
		lookupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		stored, err := previous(s.store.GetSubmissionByUser(lookupCtx, submission.AssignmentID, submission.UserID))
		if err != nil || (stored != nil && stored.StorageKey != nil && *stored.StorageKey == key) {
			s.logger.ErrorContext(ctx, "keeping upload after an uncertain commit",
				slog.String("storage_key", key), slog.Any("error", err))
			return
		}
	}
	s.deleteFile(ctx, key, "orphaned upload")
}

// deleteFile removes a file on a best effort basis, even for a cancelled request.
func (s *Service) deleteFile(ctx context.Context, key, failure string) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := s.files.Delete(cleanupCtx, key); err != nil {
		s.logger.ErrorContext(ctx, failure, slog.String("storage_key", key), slog.Any("error", err))
	}
}

// detail adds a download URL to a submission with a file. Call it only after the
// caller was allowed to see the submission: the URL works without further checks.
func (s *Service) detail(submission Submission) (SubmissionDetail, error) {
	detail := SubmissionDetail{Submission: submission}
	if submission.StorageKey == nil || submission.FileName == nil {
		return detail, nil
	}
	url, err := s.files.SignDownloadURL(*submission.StorageKey, *submission.FileName, DownloadTTL)
	if err != nil {
		return SubmissionDetail{}, err
	}
	detail.DownloadURL = url
	detail.DownloadExpiresAt = s.now().Add(DownloadTTL).UTC()
	return detail, nil
}

// MySubmission returns the user's own submission.
func (s *Service) MySubmission(ctx context.Context, userID, assignmentID uuid.UUID) (SubmissionDetail, error) {
	if _, err := s.readable(ctx, userID, assignmentID); err != nil {
		return SubmissionDetail{}, fmt.Errorf("assignment.MySubmission: %w", err)
	}
	submission, err := s.store.GetSubmissionByUser(ctx, assignmentID, userID)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("assignment.MySubmission: %w", err)
	}
	detail, err := s.detail(submission)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("assignment.MySubmission: %w", err)
	}
	return detail, nil
}

// ListSubmissions returns a page of the submissions, oldest first, for a
// grader. groupID keeps the submissions of the members of one group of the
// course.
func (s *Service) ListSubmissions(ctx context.Context, graderID, assignmentID uuid.UUID, status string, groupID *uuid.UUID, page Page) (SubmissionPage, error) {
	switch status {
	case "", StatusSubmitted, StatusGraded:
	default:
		return SubmissionPage{}, apperr.Invalid("status", "must be submitted or graded")
	}
	found, err := s.privileged(ctx, graderID, assignmentID, CapGrade)
	if err != nil {
		return SubmissionPage{}, fmt.Errorf("assignment.ListSubmissions: %w", err)
	}
	filter := SubmissionFilter{Status: status}
	if groupID != nil {
		members, groupErr := s.groups.ListGroupMemberIDs(ctx, found.Activity.CourseID, *groupID)
		if errors.Is(groupErr, apperr.ErrNotFound) {
			return SubmissionPage{}, apperr.Invalid("group_id", "is not a group of this course")
		}
		if groupErr != nil {
			return SubmissionPage{}, fmt.Errorf("assignment.ListSubmissions: %w", groupErr)
		}
		filter.OnlyUsers, filter.UserIDs = true, members
	}
	submissions, total, err := s.store.ListSubmissions(ctx, assignmentID, filter, page)
	if err != nil {
		return SubmissionPage{}, fmt.Errorf("assignment.ListSubmissions: %w", err)
	}
	items, err := s.withUsers(ctx, submissions...)
	if err != nil {
		return SubmissionPage{}, fmt.Errorf("assignment.ListSubmissions: %w", err)
	}
	return SubmissionPage{Items: items, Total: total, Page: page}, nil
}

// withUsers prepares submissions for a grader.
func (s *Service) withUsers(ctx context.Context, submissions ...Submission) ([]SubmissionDetail, error) {
	ids := make([]uuid.UUID, len(submissions))
	for i, submission := range submissions {
		ids[i] = submission.UserID
	}
	users, err := s.directory.Participants(ctx, ids)
	if err != nil {
		return nil, err
	}
	details := make([]SubmissionDetail, len(submissions))
	for i, submission := range submissions {
		if details[i], err = s.detail(submission); err != nil {
			return nil, err
		}
		if user, ok := users[submission.UserID]; ok {
			details[i].User = &user
		}
	}
	return details, nil
}

// GradeSubmission sets the score and feedback of a submission, or replaces them.
func (s *Service) GradeSubmission(ctx context.Context, graderID, assignmentID, submissionID uuid.UUID, grade Grade) (SubmissionDetail, error) {
	if err := prose("feedback", grade.Feedback, maxFeedbackLen); err != nil {
		return SubmissionDetail{}, err
	}
	found, err := s.privileged(ctx, graderID, assignmentID, CapGrade)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("assignment.GradeSubmission: %w", err)
	}

	var graded Submission
	var maxScore float64
	err = s.store.InTx(ctx, func(q Querier) error {
		settings, txErr := q.LockAssignmentForShare(ctx, assignmentID)
		if txErr != nil {
			return txErr
		}
		maxScore = settings.MaxScore
		if txErr = checkScore(grade.Score, maxScore); txErr != nil {
			return txErr
		}
		submission, txErr := q.LockSubmission(ctx, assignmentID, submissionID)
		if txErr != nil {
			return txErr
		}
		if grade.SubmittedAt != nil && !grade.SubmittedAt.Equal(submission.SubmittedAt) {
			return apperr.Conflict(CodeSubmissionChanged, "the student submitted again, review the new work")
		}
		gradedAt := s.now().UTC().Truncate(time.Microsecond)
		submission.Score, submission.Feedback = &grade.Score, grade.Feedback
		submission.GradedBy, submission.GradedAt = &graderID, &gradedAt
		graded, txErr = q.GradeSubmission(ctx, submission)
		return txErr
	})
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("assignment.GradeSubmission: %w", err)
	}

	if graded.Score == nil || graded.GradedAt == nil {
		return SubmissionDetail{}, errors.New("assignment.GradeSubmission: stored grade is incomplete")
	}
	s.publish(ctx, AssignmentGraded{
		CourseID: found.Activity.CourseID, ActivityID: assignmentID, SubmissionID: graded.ID,
		UserID: graded.UserID, Title: found.Activity.Title, Score: *graded.Score, MaxScore: maxScore,
		GradedBy: graderID, GradedAt: *graded.GradedAt,
	})

	details, err := s.withUsers(ctx, graded)
	if err != nil {
		// The grade is saved, so do not report a failure.
		s.logger.WarnContext(ctx, "look up participant", slog.Any("error", err))
		return SubmissionDetail{Submission: graded}, nil
	}
	return details[0], nil
}
