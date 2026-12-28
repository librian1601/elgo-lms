package httpserver

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Problem is the JSON body of every error response.
type Problem struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`

	status int
	// retryAfter becomes the Retry-After header of a rate limited request.
	retryAfter time.Duration
}

var internalProblem = Problem{
	Code: "internal", Message: "internal server error", status: http.StatusInternalServerError,
}

// ProblemFor maps a domain error to a client-safe response. Error text is never
// forwarded, so SQL and internal details cannot leak. Only the field reasons of
// an apperr.ValidationError, the code and message of an apperr.ConflictError,
// apperr.DeniedError or apperr.UnavailableError, and the wait of an
// apperr.RateLimitedError are passed through.
func ProblemFor(err error) Problem {
	switch {
	case errors.Is(err, apperr.ErrValidation):
		problem := Problem{Code: "validation_failed", Message: "request is invalid", status: http.StatusBadRequest}
		var invalid *apperr.ValidationError
		if errors.As(err, &invalid) {
			if invalid.Code != "" {
				problem.Code = invalid.Code
			}
			if invalid.Message != "" {
				problem.Message = invalid.Message
			}
			problem.Details = invalid.Fields
		}
		return problem
	case errors.Is(err, apperr.ErrUnauthorized):
		return denied(err, Problem{Code: "unauthorized", Message: "authentication failed or is required", status: http.StatusUnauthorized})
	case errors.Is(err, apperr.ErrForbidden):
		return denied(err, Problem{Code: "forbidden", Message: "you are not allowed to do this", status: http.StatusForbidden})
	case errors.Is(err, apperr.ErrNotFound):
		return Problem{Code: "not_found", Message: "resource not found", status: http.StatusNotFound}
	case errors.Is(err, apperr.ErrConflict):
		problem := Problem{Code: "conflict", Message: "resource conflict", status: http.StatusConflict}
		var conflict *apperr.ConflictError
		if errors.As(err, &conflict) {
			problem.Code, problem.Message, problem.Details = conflict.Code, conflict.Message, conflict.Details
		}
		return problem
	case errors.Is(err, apperr.ErrRateLimited):
		problem := Problem{
			Code: "rate_limited", Message: "too many attempts, try again later",
			status: http.StatusTooManyRequests, retryAfter: time.Second,
		}
		var limited *apperr.RateLimitedError
		if errors.As(err, &limited) {
			problem.retryAfter = max(limited.RetryAfter, time.Second)
		}
		return problem
	case errors.Is(err, apperr.ErrUnavailable):
		problem := Problem{
			Code: "unavailable", Message: "the service is not available right now", status: http.StatusServiceUnavailable,
		}
		var unavailable *apperr.UnavailableError
		if errors.As(err, &unavailable) {
			problem.Code, problem.Message = unavailable.Code, unavailable.Message
		}
		return problem
	default:
		return internalProblem
	}
}

// denied takes the code, message, and details of an apperr.DeniedError, if err is one.
func denied(err error, problem Problem) Problem {
	var coded *apperr.DeniedError
	if errors.As(err, &coded) {
		problem.Code, problem.Message, problem.Details = coded.Code, coded.Message, coded.Details
	}
	return problem
}

// RequestErrorHandler responds to requests the generated code cannot decode.
func RequestErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		logger.InfoContext(r.Context(), "invalid request",
			slog.String("request_id", middleware.GetReqID(r.Context())), slog.Any("error", err))
		writeProblem(logger, w, r, ProblemFor(apperr.ErrValidation))
	}
}

// ResponseErrorHandler responds to errors returned by strict server handlers.
func ResponseErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		problem := ProblemFor(err)
		if problem.status >= http.StatusInternalServerError {
			logger.ErrorContext(r.Context(), "request failed",
				slog.String("request_id", middleware.GetReqID(r.Context())),
				slog.String("user_id", logUserID(r.Context())),
				slog.Any("error", err))
		}
		writeProblem(logger, w, r, problem)
	}
}

// NewProblem builds a response for a case that no domain error describes, such
// as a server that is not installed yet.
func NewProblem(status int, code, message string, details map[string]string) Problem {
	return Problem{Code: code, Message: message, Details: details, status: status}
}

// WithRetryAfter sets the Retry-After header of the response.
func (p Problem) WithRetryAfter(wait time.Duration) Problem {
	p.retryAfter = wait
	return p
}

// Status is the HTTP status of the response.
func (p Problem) Status() int { return p.status }

// NotFound answers routes the router does not know with a JSON 404, as the
// API answers its own missing resources.
func NotFound(logger *slog.Logger) http.HandlerFunc {
	problem := ProblemFor(apperr.ErrNotFound)
	return func(w http.ResponseWriter, r *http.Request) {
		writeProblem(logger, w, r, problem)
	}
}

// WriteProblem writes problem as an application/problem+json response.
func WriteProblem(logger *slog.Logger, w http.ResponseWriter, r *http.Request, problem Problem) {
	writeProblem(logger, w, r, problem)
}

func writeProblem(logger *slog.Logger, w http.ResponseWriter, r *http.Request, problem Problem) {
	if problem.retryAfter > 0 {
		// Whole seconds, rounded up, so that a client that waits as told is
		// not turned away again.
		seconds := (problem.retryAfter + time.Second - 1) / time.Second
		w.Header().Set("Retry-After", strconv.FormatInt(int64(seconds), 10))
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(problem.status)
	if err := json.NewEncoder(w).Encode(problem); err != nil {
		logger.WarnContext(r.Context(), "write problem response",
			slog.String("request_id", middleware.GetReqID(r.Context())), slog.Any("error", err))
	}
}
