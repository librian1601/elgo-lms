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
	// ErrUnavailable reports that something the action needs is not set up or
	// does not respond, such as the mail server.
	ErrUnavailable = errors.New("unavailable")
)

// ValidationError is an ErrValidation that names the offending fields, and may
// carry a specific client-facing Code and Message (for example when a CSV upload
// exceeds the size or row limit). Its fields are shown to clients, so they must
// not contain internal details.
type ValidationError struct {
	Code    string
	Message string
	Fields  map[string]string
}

// Invalid returns a ValidationError for a single field.
func Invalid(field, reason string) error {
	return &ValidationError{Fields: map[string]string{field: reason}}
}

// InvalidCode returns a ValidationError with a specific client-facing error code
// and message, optionally naming offending fields.
func InvalidCode(code, message string, fields map[string]string) error {
	return &ValidationError{Code: code, Message: message, Fields: fields}
}

func (e *ValidationError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("%v: %s", ErrValidation, e.Code)
	}
	return fmt.Sprintf("%v: %v", ErrValidation, e.Fields)
}

func (e *ValidationError) Unwrap() error { return ErrValidation }

// ConflictError is an ErrConflict that tells clients which rule was broken. Code,
// Message, and optional Details are shown to them, so they must not contain
// internal details.
type ConflictError struct {
	Code    string
	Message string
	Details map[string]string
}

// Conflict returns a ConflictError.
func Conflict(code, message string) error {
	return &ConflictError{Code: code, Message: message}
}

// ConflictWithDetails returns a ConflictError with client-safe detail fields.
func ConflictWithDetails(code, message string, details map[string]string) error {
	return &ConflictError{Code: code, Message: message, Details: details}
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("%v: %s", ErrConflict, e.Code)
}

func (e *ConflictError) Unwrap() error { return ErrConflict }

// DeniedError is an ErrUnauthorized or ErrForbidden that tells clients why,
// such as a suspended account or unmet activity prerequisites. Code, Message,
// and optional Details are shown to them, so they must not contain internal details.
type DeniedError struct {
	Err     error
	Code    string
	Message string
	Details map[string]string
}

// Unauthorized returns an ErrUnauthorized with a code for clients.
func Unauthorized(code, message string) error {
	return &DeniedError{Err: ErrUnauthorized, Code: code, Message: message}
}

// Forbidden returns an ErrForbidden with a code for clients.
func Forbidden(code, message string) error {
	return &DeniedError{Err: ErrForbidden, Code: code, Message: message}
}

// ForbiddenWithDetails returns an ErrForbidden with a code, message, and
// client-safe detail fields.
func ForbiddenWithDetails(code, message string, details map[string]string) error {
	return &DeniedError{Err: ErrForbidden, Code: code, Message: message, Details: details}
}

func (e *DeniedError) Error() string {
	return fmt.Sprintf("%v: %s", e.Err, e.Code)
}

func (e *DeniedError) Unwrap() error { return e.Err }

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

// UnavailableError is an ErrUnavailable that tells clients what is missing. Code
// and Message are shown to them, so they must not contain internal details.
type UnavailableError struct {
	Code    string
	Message string
}

// Unavailable returns an UnavailableError.
func Unavailable(code, message string) error {
	return &UnavailableError{Code: code, Message: message}
}

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("%v: %s", ErrUnavailable, e.Code)
}

func (e *UnavailableError) Unwrap() error { return ErrUnavailable }
