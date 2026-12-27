package iam

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

const (
	importBlobPrefix = "elgo:import-blob:"
	importBlobTTL    = 15 * time.Minute
)

// AsyncImportEnqueuer enqueues background jobs (satisfied by *worker.Engine).
type AsyncImportEnqueuer interface {
	Enqueue(ctx context.Context, opts worker.EnqueueOptions) (worker.Job, error)
}

// EphemeralBlobStore stores short-lived encrypted CSV payloads outside
// PostgreSQL (satisfied by Redis) so plaintext passwords are never persisted in
// background_jobs.payload.
type EphemeralBlobStore interface {
	SetBlob(ctx context.Context, key string, value string, ttl time.Duration) error
	GetBlob(ctx context.Context, key string) (string, error)
	DeleteBlob(ctx context.Context, key string) error
}

type asyncImportPayload struct {
	ActorID uuid.UUID `json:"actor_id"`
	BlobKey string    `json:"blob_key"`
}

// AsyncImportResultRow omits GeneratedPassword so plaintext credentials are
// never persisted in background_jobs.result.
type AsyncImportResultRow struct {
	RowNumber         int        `json:"row_number"`
	Username          string     `json:"username"`
	Email             string     `json:"email"`
	Role              string     `json:"role"`
	Status            string     `json:"status"`
	UserID            *uuid.UUID `json:"user_id,omitempty"`
	PasswordGenerated bool       `json:"password_generated"`
	ErrorCode         string     `json:"error_code,omitempty"`
	Message           string     `json:"message,omitempty"`
}

// AsyncImportResult is the credential-free JSON summary stored in
// background_jobs.result when an async CSV import completes.
type AsyncImportResult struct {
	TotalRows   int                    `json:"total_rows"`
	CreatedRows int                    `json:"created_rows"`
	SkippedRows int                    `json:"skipped_rows"`
	FailedRows  int                    `json:"failed_rows"`
	Rows        []AsyncImportResultRow `json:"rows"`
}

// SetAsyncImport wires the Redis background worker, ephemeral encrypted blob
// store, and encryption secret for POST /api/v1/users/import/async.
func (s *Service) SetAsyncImport(enqueuer AsyncImportEnqueuer, blobs EphemeralBlobStore, secret string) {
	s.asyncEnqueuer = enqueuer
	s.importBlobs = blobs
	s.importSecret = secret
}

// EnqueueUserImport validates the upload size & CSV syntax, encrypts the CSV
// payload ephemerally in Redis (never writing plaintext passwords to
// background_jobs.payload), and enqueues a durable worker job.
func (s *Service) EnqueueUserImport(ctx context.Context, actorID uuid.UUID, r io.Reader) (worker.Job, error) {
	if err := s.AuthorizeUserImport(ctx, actorID); err != nil {
		return worker.Job{}, fmt.Errorf("iam.EnqueueUserImport: %w", err)
	}
	if s.asyncEnqueuer == nil || s.importBlobs == nil || s.importSecret == "" {
		return worker.Job{}, fmt.Errorf("iam.EnqueueUserImport: async import worker not configured: %w", apperr.ErrConflict)
	}
	raw, err := readImportBytes(r)
	if err != nil {
		return worker.Job{}, fmt.Errorf("iam.EnqueueUserImport: %w", err)
	}
	// Fail fast on empty/malformed CSV headers before queuing a job.
	if _, err = parseImportCSV(raw); err != nil {
		return worker.Job{}, fmt.Errorf("iam.EnqueueUserImport: %w", err)
	}

	encrypted, err := encryptImportBlob(s.importSecret, raw)
	if err != nil {
		return worker.Job{}, fmt.Errorf("iam.EnqueueUserImport: encrypt payload: %w", err)
	}
	blobKey := importBlobPrefix + uuid.NewString()
	if err = s.importBlobs.SetBlob(ctx, blobKey, encrypted, importBlobTTL); err != nil {
		return worker.Job{}, fmt.Errorf("iam.EnqueueUserImport: store blob: %w", err)
	}

	job, err := s.asyncEnqueuer.Enqueue(ctx, worker.EnqueueOptions{
		JobType:     worker.JobTypeIAMUserImport,
		Payload:     asyncImportPayload{ActorID: actorID, BlobKey: blobKey},
		MaxAttempts: 1, // CSV import is one-shot because the ephemeral credential blob is purged after execution.
		CreatedBy:   &actorID,
	})
	if err != nil {
		if delErr := s.importBlobs.DeleteBlob(ctx, blobKey); delErr != nil {
			s.logger.WarnContext(ctx, "cleanup ephemeral import blob after enqueue failure", "error", delErr)
		}
		return worker.Job{}, fmt.Errorf("iam.EnqueueUserImport: %w", err)
	}
	return job, nil
}

// HandleAsyncUserImportJob executes one queued iam.user_import job on the
// background worker, purging the ephemeral encrypted CSV blob immediately after
// reading it.
func (s *Service) HandleAsyncUserImportJob(ctx context.Context, job worker.Job) (json.RawMessage, error) {
	var payload asyncImportPayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return nil, fmt.Errorf("iam.HandleAsyncUserImportJob: decode payload: %w", err)
	}
	if s.importBlobs == nil || s.importSecret == "" {
		return nil, errors.New("iam.HandleAsyncUserImportJob: import blob store not configured")
	}
	defer func() {
		// If this worker lost its job lease mid-flight, leave the ephemeral
		// blob intact (bounded by importBlobTTL) so the replacement worker can
		// still execute the job.
		if errors.Is(context.Cause(ctx), worker.ErrLeaseLost) {
			return
		}
		if delErr := s.importBlobs.DeleteBlob(context.WithoutCancel(ctx), payload.BlobKey); delErr != nil {
			s.logger.Warn("purge ephemeral import blob", "error", delErr)
		}
	}()

	encrypted, err := s.importBlobs.GetBlob(ctx, payload.BlobKey)
	if err != nil {
		return nil, fmt.Errorf("iam.HandleAsyncUserImportJob: read blob: %w", err)
	}
	raw, err := decryptImportBlob(s.importSecret, encrypted)
	if err != nil {
		return nil, fmt.Errorf("iam.HandleAsyncUserImportJob: decrypt blob: %w", err)
	}

	res, err := s.ExecuteUserImport(ctx, payload.ActorID, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}

	safeRows := make([]AsyncImportResultRow, len(res.Rows))
	for i, row := range res.Rows {
		safeRows[i] = AsyncImportResultRow{
			RowNumber:         row.RowNumber,
			Username:          row.Username,
			Email:             row.Email,
			Role:              row.Role,
			Status:            row.Status,
			UserID:            row.UserID,
			PasswordGenerated: row.PasswordGenerated,
			ErrorCode:         row.ErrorCode,
			Message:           row.Message,
		}
	}
	encoded, err := json.Marshal(AsyncImportResult{
		TotalRows:   res.TotalRows,
		CreatedRows: res.CreatedRows,
		SkippedRows: res.SkippedRows,
		FailedRows:  res.FailedRows,
		Rows:        safeRows,
	})
	if err != nil {
		return nil, fmt.Errorf("iam.HandleAsyncUserImportJob: encode result: %w", err)
	}
	return encoded, nil
}

func deriveImportKey(secret string) []byte {
	sum := sha256.Sum256([]byte("elgo-lms:iam:async-import:v1:" + secret))
	return sum[:]
}

func encryptImportBlob(secret string, plaintext []byte) (string, error) {
	block, err := aes.NewCipher(deriveImportKey(secret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func decryptImportBlob(secret, encoded string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(deriveImportKey(secret))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(data) < gcm.NonceSize() {
		return nil, errors.New("ciphertext too short")
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ciphertext, nil)
}
