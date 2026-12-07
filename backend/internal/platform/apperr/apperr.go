// Package apperr defines the sentinel domain errors shared by all modules.
//
// Wrap them with context (fmt.Errorf("course.Get: %w", apperr.ErrNotFound)) and
// match them with errors.Is. Only the HTTP layer translates them into status codes.
package apperr

import "errors"

var (
	// ErrNotFound reports that the requested resource does not exist.
	ErrNotFound = errors.New("resource not found")
	// ErrForbidden reports that the caller lacks permission for the action.
	ErrForbidden = errors.New("forbidden")
	// ErrConflict reports that the action clashes with the current resource state.
	ErrConflict = errors.New("resource conflict")
	// ErrValidation reports that the input is invalid.
	ErrValidation = errors.New("validation failed")
)
