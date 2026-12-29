package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

// JobTypeSendEmail is the background job type registered on platform/worker for
// outbound notification emails.
const JobTypeSendEmail = "notification.send_email"

// EmailJobPayload is the serialized JSON payload of a JobTypeSendEmail job.
type EmailJobPayload struct {
	UserID   uuid.UUID `json:"user_id"`
	Category Category  `json:"category"`
	Title    string    `json:"title"`
	Body     string    `json:"body"`
	LinkURL  string    `json:"link_url"`
}

type emailJobResult struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func encodeEmailJobResult(res emailJobResult) json.RawMessage {
	raw, err := json.Marshal(res)
	if err != nil {
		return json.RawMessage(`{"status":"ok"}`)
	}
	return raw
}

// HandleSendEmailJob executes one asynchronous notification email job on
// platform/worker. When SMTP is disabled or the recipient account is inactive,
// the job completes cleanly as a graceful no-op (no error, no retries).
func (s *Service) HandleSendEmailJob(ctx context.Context, job worker.Job) (json.RawMessage, error) {
	if s.mailer == nil || s.users == nil {
		return encodeEmailJobResult(emailJobResult{Status: "skipped", Reason: "mailer_unavailable"}), nil
	}

	var payload EmailJobPayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return nil, fmt.Errorf("notification.HandleSendEmailJob: decode payload: %w", err)
	}
	if payload.UserID == uuid.Nil {
		return encodeEmailJobResult(emailJobResult{Status: "skipped", Reason: "missing_user_id"}), nil
	}

	configured, err := s.mailer.IsSMTPConfigured(ctx)
	if err != nil {
		return nil, fmt.Errorf("notification.HandleSendEmailJob: check smtp: %w", err)
	}
	if !configured {
		return encodeEmailJobResult(emailJobResult{Status: "skipped", Reason: "smtp_disabled"}), nil
	}

	recipient, err := s.users.GetRecipient(ctx, payload.UserID)
	if errors.Is(err, apperr.ErrNotFound) {
		return encodeEmailJobResult(emailJobResult{Status: "skipped", Reason: "user_not_found"}), nil
	}
	if err != nil {
		return nil, fmt.Errorf("notification.HandleSendEmailJob: lookup recipient: %w", err)
	}
	if !recipient.Active || strings.TrimSpace(recipient.Email) == "" {
		return encodeEmailJobResult(emailJobResult{Status: "skipped", Reason: "user_inactive"}), nil
	}

	sent, err := s.mailer.SendNotificationEmail(
		ctx,
		recipient.Email,
		recipient.FullName,
		payload.Title,
		payload.Body,
		sanitizeInternalLink(payload.LinkURL),
	)
	if err != nil {
		s.logger.WarnContext(ctx, "notification email delivery failed",
			slog.String("user_id", payload.UserID.String()),
			slog.String("category", string(payload.Category)),
			slog.Any("error", err))
		return nil, fmt.Errorf("notification.HandleSendEmailJob: %w", err)
	}
	if !sent {
		return encodeEmailJobResult(emailJobResult{Status: "skipped", Reason: "smtp_disabled"}), nil
	}
	return encodeEmailJobResult(emailJobResult{Status: "sent"}), nil
}
