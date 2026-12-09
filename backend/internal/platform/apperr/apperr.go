// Package apperr defines the sentinel domain errors shared by all modules.
//
// Wrap them with context (fmt.Errorf("course.Get: %w", apperr.ErrNotFound)) and
// match them with errors.Is. Only the HTTP layer translates them into status codes.
package apperr

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrNotFound reports that the requested resource does not exist.
	ErrNotFound = errors.New("resource not found")
	// ErrUnauthorized reports that authentication is missing or invalid.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrForbidden reports that the caller lacks permission for the action.
	ErrForbidden = errors.New("forbidden")
	// ErrConflict reports that the action clashes with the current resource state.
	ErrConflict = errors.New("resource conflict")
	// ErrValidation reports that the input is invalid.
	ErrValidation = errors.New("validation failed")
	// ErrRateLimited reports that the caller tried too often and must wait.
	ErrRateLimited = errors.New("rate limited")
)

// ValidationError is an ErrValidation that names the offending fields. Its
// reasons are shown to clients, so they must not contain internal details.
type ValidationError struct {
	Fields map[string]string
}

// Invalid returns a ValidationError for a single field.
func Invalid(field, reason string) error {
	return &ValidationError{Fields: map[string]string{field: reason}}
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%v: %v", ErrValidation, e.Fields)
}

func (e *ValidationError) Unwrap() error { return ErrValidation }

// ConflictError is an ErrConflict that tells clients which rule was broken. Code
// and Message are shown to them, so they must not contain internal details.
type ConflictError struct {
	Code    string
	Message string
}

// Conflict returns a ConflictError.
func Conflict(code, message string) error {
	return &ConflictError{Code: code, Message: message}
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("%v: %s", ErrConflict, e.Code)
}

func (e *ConflictError) Unwrap() error { return ErrConflict }

// RateLimitedError is an ErrRateLimited that tells clients how long to wait.
type RateLimitedError struct {
	RetryAfter time.Duration
}

// RateLimited returns a RateLimitedError.
func RateLimited(retryAfter time.Duration) error {
	return &RateLimitedError{RetryAfter: retryAfter}
}

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("%v: retry after %s", ErrRateLimited, e.RetryAfter)
}

func (e *RateLimitedError) Unwrap() error { return ErrRateLimited }
