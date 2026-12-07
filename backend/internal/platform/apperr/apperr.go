// Package apperr defines the sentinel domain errors shared by all modules.
//
// Wrap them with context (fmt.Errorf("course.Get: %w", apperr.ErrNotFound)) and
// match them with errors.Is. Only the HTTP layer translates them into status codes.
package apperr

import (
	"errors"
	"fmt"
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
